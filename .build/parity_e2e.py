"""Loopback-only feature acceptance: run the supplied build, not an upstream image.

A new directory and random test secrets are used on every run. The JSON report contains
check names, the build hash and the failure stage, never tokens or passwords.
"""
import argparse
import base64
import io
import zipfile
import hashlib
import json
import os
from pathlib import Path
import re
import secrets
import socket
import subprocess
import tempfile
import time
from urllib.error import HTTPError, URLError
from urllib.parse import urlencode, urlparse
from urllib.request import Request, build_opener, ProxyHandler

from relocation_checks import verify_relocation
from market_checks import verify_market
from market_ui import verify_market_ui
from playwright.sync_api import expect, sync_playwright


def run(exe, version, channel, output, market_only=False):
    expect.set_options(timeout=25000)
    exe = exe.resolve(strict=True)
    output.mkdir(parents=True, exist_ok=True)
    checks = []
    result = {'sha256': hashlib.sha256(exe.read_bytes()).hexdigest(), 'version': version, 'commit': None, 'checks': checks, 'passed': False}
    network = build_opener(ProxyHandler({}))
    request_timeout = float(os.environ.get("CLOUDREVEX_TEST_HTTP_TIMEOUT", "30"))
    def passed(name):
        checks.append(name)
        print('PASS', name, flush=True)
    with tempfile.TemporaryDirectory(prefix='cloudrevex-parity-') as tmp:
        root = Path(tmp)
        with socket.socket() as s:
            s.bind(('127.0.0.1', 0)); port = s.getsockname()[1]
        base = 'http://127.0.0.1:' + str(port)
        (root/'conf.ini').write_text(f'[System]\nMode=master\nListen=127.0.0.1:{port}\nSessionSecret={secrets.token_hex(32)}\n[Database]\nType=sqlite\nDBFile={root / "test.db"}\n', encoding='utf8')
        env = {k:v for k,v in os.environ.items() if not k.startswith(('CR_SETTING_', 'CR_CONF_'))}
        for k,v in {'siteURL':base,'register_enabled':'1','email_active':'0','reg_captcha':'0','login_captcha':'0','default_group':'2'}.items():
            env['CR_SETTING_' + k] = v
        # Never inherit an actual merchant key in the local fixture.
        settlement_key = secrets.token_hex(32)
        env['CLOUDREVEX_SETTLEMENT_KEY'] = settlement_key
        with (root/'server.log').open('w') as log:
            proc=subprocess.Popen([exe,'server','--use-working-dir','--conf',str(root/'conf.ini')],cwd=root,env=env,stdout=log,stderr=log,creationflags=getattr(subprocess,'CREATE_NO_WINDOW',0))
        def api(method, path, token=None, data=None, reject=False):
            headers = {'Content-Type':'application/json'}
            if token: headers['Authorization']='Bearer '+token
            if isinstance(data,bytes): headers['Content-Type']='application/octet-stream'
            elif data is not None: data=json.dumps(data).encode()
            r=Request(base+'/api/v4'+path,data=data,headers=headers,method=method)
            try:
                with network.open(r,timeout=request_timeout) as resp: res=json.load(resp)
            except HTTPError as exc:
                if reject and exc.code in (401,403): return exc.code
                raise
            if reject:
                assert res['code']!=0, f'{method} {path}: should have been rejected';return res['code']
            if res['code'] != 0: raise AssertionError(f"{method} {path}: {res['code']} {res.get('msg','')}")
            return res.get('data')
        def account(email,pw):
            api('POST','/user',data={'email':email,'password':pw,'language':'en-US'})
            res=api('POST','/session/token',data={'email':email,'password':pw})
            return res['user']['id'],res['token']['access_token']
        try:
            for _ in range(240):
                if proc.poll() is not None: raise AssertionError('Server exited during startup')
                try:
                    backend=api('GET','/site/ping');break
                except (URLError, TimeoutError): time.sleep(.25)
            else: raise AssertionError('Server did not start')
            with network.open(base+'/version.json') as resp: manifest=json.load(resp)
            assert manifest['name']=='cloudreve-frontend' and backend==manifest['version']==version
            passed('frontend and backend identity')
            passwordA=secrets.token_urlsafe(24);passwordB=secrets.token_urlsafe(24)
            owner='owner@example.net';member='member@example.net';uid,admin=account(owner,passwordA)
            build=api('GET','/admin/summary',admin)['version']
            actual=build['commit']
            assert re.fullmatch(r'[0-9a-f]{40}',actual) and manifest.get('commit')==actual, 'Frontend and backend commits differ or are missing'
            if os.environ.get('GITHUB_SHA'): assert os.environ['GITHUB_SHA']==actual, 'Running build does not match CI checkout'
            result['commit']=actual
            if market_only:
                verify_market(api,account,admin,network,root/'test.db',passed,base,settlement_key)
                with sync_playwright() as pw:
                    browser=pw.chromium.launch(channel=channel)
                    verify_market_ui(browser,base,api,account,network,root/'test.db',admin,owner,passwordA,passed,output)
                    browser.close()
                result['passed']=True
                return
            notice='Maintenance at 18:00 (acceptance fixture)' 
            folder='cloudreve://my/OwnerOnly'
            api('POST','/file/create',admin,{'uri':folder,'type':'folder'})
            share=api('PUT','/share',admin,{'uri':folder,'share_view':False})
            share_id=urlparse(share).path.rstrip('/').split('/')[-1]
            api('PATCH','/admin/settings',admin,{'settings':{'site_announcement':notice,'registration_email_allow':'example.net','registration_email_deny':'blocked.example.net','default_share_ids':share_id}})
            api('POST','/user',data={'email':'user@blocked.example.net','password':passwordB},reject=True)
            api('POST','/user',data={'email':'user@other.net','password':passwordB},reject=True)
            mid,token=account(member,passwordB)
            passed('registration allow and deny')
            listing='/file?'+urlencode({'uri':'cloudreve://my/'})
            names=[f['name'] for f in api('GET',listing,token)['files']]; assert 'Share-'+share_id in names and 'OwnerOnly' not in names
            passed('default share shortcut in new account')
            source=api('GET','/admin/policy/1',admin);source['id']=0;source['name']='Second local';source['edges']={};source['dir_name_rule']='second-local/{uid}/{path}'
            policy=api('PUT','/admin/policy',admin,{'policy':source})['id']
            source['id']=policy;assert api('PUT','/admin/policy/'+str(policy),admin,{'policy':source})['dir_name_rule']==source['dir_name_rule']
            group=api('GET','/admin/group/2',admin);group['settings']['extra_policies']=[policy];group['settings']['pinned_shares']=[share_id]
            api('PUT','/admin/group/2',admin,{'group':group}); options=api('GET','/file/policy-options',token);assert {p['id'] for p in options}=={policy,1}
            uri='cloudreve://my/MemberOnly';api('POST','/file/create',token,{'uri':uri,'type':'folder'});api('PUT','/file/mount',token,{'uri':uri,'policy':policy});api('POST','/file/create',token,{'uri':uri+'/child','type':'folder'})
            payload=b'folder-policy-verification';session=api('PUT','/file/upload',token,{'uri':uri+'/child/probe.txt','size':len(payload),'mime_type':'text/plain','last_modified':int(time.time()*1000)})
            assert session['storage_policy']['name']=='Second local';api('POST','/file/upload/'+session['session_id']+'/0',token,payload)
            api('PUT','/file/mount',token,{'uri':uri,'policy':99999},reject=True);api('PUT','/file/mount',token,{'uri':uri,'policy':0})
            listingChild=api('GET','/file?'+urlencode({'uri':uri+'/child'}),token);assert listingChild['storage_policy']['id']!=session['storage_policy']['id']
            passed('group policy selection; directory inheritance, upload and unmount')
            pool=api('PUT','/admin/policy',admin,{'policy':{'name':'Balanced','type':'load_balance','settings':{'members':[{'id':1,'weight':0},{'id':policy,'weight':7}]}}})['id']
            adminGroup=api('GET','/admin/group/1',admin);adminGroup['settings']['extra_policies']=[policy,pool];adminGroup['settings']['allowed_nodes']=[1];api('PUT','/admin/group/1',admin,{'group':adminGroup})
            api('PUT','/file/mount',admin,{'uri':folder,'policy':pool}); opts=api('GET','/file/policy-options',admin);pk=next(p['key'] for p in opts if p['id']==pool);members=api('GET','/file/policy-options/'+pk,admin)
            assert len(members)==1 and members[0]['policy']['name']=='Second local' and members[0]['weight']==7
            api('GET','/file/policy-options/'+pk,token,reject=True)
            api('PUT','/file/upload',admin,{'uri':folder+'/inactive.txt','size':1,'policy_id':next(p['key'] for p in opts if p['id']==1)},reject=True)
            passed('weighted pool resolution; zero-weight and unassigned members excluded')
            dav=api('PUT','/devices/dav',admin,{'name':'Acceptance DAV','uri':'cloudreve://my/','proxy':True});hdr={'Authorization':'Basic '+base64.b64encode((owner+':'+dav['password']).encode()).decode()}
            def dav_request(method,path,data=None):
                with network.open(Request(base+'/dav/'+path,data=data,headers=hdr,method=method),timeout=20) as resp: return resp.read()
            dav_request('PUT','OwnerOnly/dav.txt',payload);assert dav_request('GET','OwnerOnly/dav.txt')==payload
            info=api('GET','/file/info?'+urlencode({'uri':folder+'/dav.txt','extended':'true'}),admin); assert info['extended_info']['entities'][0]['storage_policy']['name']=='Second local'
            passed('WebDAV upload and download under an inherited weighted policy')
            archive={'src':[folder+'/dav.txt'],'dst':'cloudreve://my/archive.zip','node_id':1}
            api('POST','/workflow/archive',token,archive,reject=True);job=api('POST','/workflow/archive',admin,archive)
            for _ in range(180):
                jobs=api('GET','/workflow?category=general&page_size=10',admin)['tasks']; item=next((j for j in jobs if j['id']==job['id']),None)
                if item and item['status']=='completed': break
                if item and item['status'] in ('error','canceled'): raise AssertionError('archive task: '+str(item.get('error')))
                time.sleep(.25)
            else: raise AssertionError('archive task did not complete')
            assert item['node']['type']=='master';z=zipfile.ZipFile(io.BytesIO(dav_request('GET','archive.zip'))); assert any(z.read(entry)==payload for entry in z.namelist() if entry.endswith('dav.txt'))
            passed('chosen archive node, task completion and downloaded ZIP payload')
            api('GET','/admin/abuse',token,reject=True);api('GET','/activity',reject=True);api('POST','/abuse',data={'kind':'user','target':uid,'reason':'x'},reject=True)
            passed('moderator and signed-in access boundaries')
            verify_relocation(api, root, network, admin, token, policy, pk, passed)
            verify_market(api, account, admin, network, root/"test.db", passed, base, settlement_key)
            with sync_playwright() as pw:
                browser=pw.chromium.launch(channel=channel);ctx=browser.new_context(locale='en-US', viewport={'width':1366,'height':900}, service_workers='block');page=ctx.new_page();page.set_default_timeout(20000)
                # No external services, analytics or merchant traffic during acceptance.
                ctx.route('**/*', lambda route: route.continue_() if urlparse(route.request.url).hostname in ('127.0.0.1',None) else route.abort())
                def login(address,pwd):
                    page.locator('input[type=email]').fill(address);page.get_by_role('button',name='Next',exact=True).click()
                    page.locator('input[type=password]').fill(pwd);page.get_by_role('button',name='Sign in',exact=True).click()
                    expect(page.get_by_text(notice,exact=True)).to_be_visible();page.get_by_role('button',name='Dismiss',exact=True).click()
                page.goto(base+'/session?phase=email');login(owner,passwordA)
                expect(page.get_by_text('OwnerOnly',exact=True).first).to_be_visible()
                # The earlier API setup is not evidence that the admin form works. Change the saved
                # assignment using the form and re-read it from a fresh page each time.
                page.goto(base+'/admin/group/2')
                policies = page.get_by_role('group', name='Available storage policies (select multiple)')
                leaf = policies.get_by_role('checkbox', name='Second local', exact=True)
                expect(leaf).to_be_checked()
                def save_group():
                    with page.expect_response(lambda r: urlparse(r.url).path=='/api/v4/admin/group/2' and r.request.method=='PUT') as res:
                        page.get_by_role('button',name='Save',exact=True).click()
                    assert res.value.json()['code']==0
                    page.reload()
                leaf.uncheck(); save_group(); expect(leaf).not_to_be_checked()
                leaf.check(); save_group(); expect(leaf).to_be_checked()
                policies.get_by_role('button',name='Make default',exact=True).click()
                save_group(); expect(leaf).to_be_disabled()
                policies.get_by_role('button',name='Make default',exact=True).click()
                save_group(); expect(leaf).to_be_enabled(); expect(leaf).to_be_checked()
                assert {p['id'] for p in api('GET','/file/policy-options', token)}=={1,policy}
                passed('browser group multi-select, default swap and persistence')
                page.goto(base);page.get_by_role('button',name='Account menu').click();page.get_by_text('Add account',exact=True).click();login(member,passwordB)
                expect(page.get_by_text('MemberOnly',exact=True).first).to_be_visible();expect(page.get_by_text('OwnerOnly',exact=True)).to_have_count(0)
                page.reload();expect(page.get_by_text('MemberOnly',exact=True).first).to_be_visible();expect(page.get_by_text(notice,exact=True)).to_have_count(0)
                passed('browser login, announcement acknowledgement and account isolation')
                own_folder = page.get_by_text('MemberOnly',exact=True).last
                own_folder.click(button='right');page.get_by_role('menuitem',name='View details').click()
                details=page.get_by_role('tabpanel')
                expect(details.get_by_text('Created at',exact=True)).to_have_count(1)
                expect(details.get_by_text('Modified at',exact=True)).to_have_count(1)
                expect(details.get_by_text('Size',exact=True)).to_be_visible()
                timeline=page.get_by_role('region',name='File activity',exact=True)
                expect(timeline.get_by_text('Created',exact=True)).to_be_visible()
                timeline.get_by_role('button',name='File activity').click();expect(timeline.get_by_text('Created',exact=True)).not_to_be_visible()
                timeline.get_by_role('button',name='File activity').click();timeline.get_by_role('button',name='Refresh records').click()
                expect(timeline.get_by_text('Created',exact=True)).to_be_visible()
                page.get_by_role('button',name='Change folder storage policy').click()
                dialog=page.get_by_role('dialog',name='Folder storage policy')
                expect(dialog.get_by_role('radio',name='Inherit from parent')).to_be_checked()
                dialog.get_by_role('radio',name='Second local').check();dialog.get_by_role('button',name='Save policy').click()
                expect(dialog).to_have_count(0)
                expect(page.get_by_role('tabpanel').get_by_text('Second local',exact=True)).to_be_visible()
                passed('browser file details, localized timeline, refresh and folder policy editor')
                page.reload();own_folder.dblclick();expect(page.get_by_text('child',exact=True).last).to_be_visible()
                def toolbar_policy():
                    page.get_by_role('button',name='More actions',exact=True).click()
                    page.get_by_role('menuitem',name='Folder storage policy',exact=True).click()
                toolbar_policy();expect(dialog.get_by_role('radio',name='Second local')).to_be_checked()
                expect(dialog.get_by_role('radio',name='Balanced')).to_have_count(0)
                dialog.get_by_role('radio',name='Inherit from parent').check();dialog.get_by_role('button',name='Save policy').click()
                expect(dialog).to_have_count(0);page.reload();toolbar_policy()
                expect(dialog.get_by_role('radio',name='Inherit from parent')).to_be_checked()
                dialog.get_by_role('button',name='Cancel').click()
                passed('browser toolbar policy action, allowed choices and persisted inheritance')
                quick=page.get_by_role('button',name='Switch folder storage policy',exact=True)
                quick.click();policy_menu=page.get_by_role('menu',name='Switch folder storage policy',exact=True)
                expect(policy_menu.get_by_role('menuitemradio',checked=True)).to_have_count(1)
                expect(policy_menu.get_by_role('menuitemradio',name='Balanced',exact=True)).to_have_count(0)
                policy_menu.get_by_role('menuitemradio',name='Second local',exact=True).click()
                expect(policy_menu).to_have_count(0);page.reload();quick.click()
                expect(policy_menu.get_by_role('menuitemradio',name='Second local')).to_have_attribute('aria-checked','true');page.keyboard.press('Escape')
                # The old toolbar is still clickable until the child directory listing mounts.
                # Wait for a child-only file before inspecting the child's inherited policy.
                page.get_by_role('main').get_by_text('child',exact=True).dblclick()
                expect(page.get_by_role('main').get_by_role('button',name='probe.txt',exact=True)).to_be_visible()
                quick.click()
                expect(policy_menu.get_by_role('menuitemradio',name='Second local')).to_have_attribute('aria-checked','true');page.keyboard.press('Escape')
                passed('desktop quick switch shows assigned policies, persists and marks inherited effective policy')
                page.set_viewport_size({'width':390,'height':844})
                item=page.get_by_role('button',name='Actions for probe.txt',exact=True);expect(item).to_be_in_viewport();item.click()
                page.get_by_role('menuitem',name='Migrate storage policy',exact=True).click();mig=page.get_by_role('dialog',name='Migrate storage policy')
                source_name=next(p['name'] for p in options if p['id']==1);mig.get_by_role('radio',name=source_name,exact=True).check()
                with page.expect_response(lambda r: urlparse(r.url).path=='/api/v4/workflow/relocate' and r.request.method=='POST') as jr:
                    mig.get_by_role('button',name='Start background migration',exact=True).click()
                assert jr.value.json()['code']==0;expect(mig).to_have_count(0);expect(item).to_be_visible()
                for _ in range(180):
                    version=api('GET','/file/info?'+urlencode({'uri':uri+'/child/probe.txt','extended':'true'}),token)
                    if version['extended_info']['entities'][0]['storage_policy']['name']==source_name: break
                    time.sleep(.2)
                else: raise AssertionError('mobile submission did not migrate stored bytes')
                quick.click();policy_menu.get_by_role('menuitemradio',name=source_name,exact=True).click();expect(policy_menu).to_have_count(0);page.reload();quick.click()
                expect(policy_menu.get_by_role('menuitemradio',name=source_name,exact=True)).to_have_attribute('aria-checked','true');page.keyboard.press('Escape')
                page.goto(base);expect(page.get_by_text('MemberOnly',exact=True).last).to_be_visible();expect(quick).to_have_count(0)
                page.set_viewport_size({'width':1366,'height':900});expect(quick).to_have_count(0)
                passed('390px mobile tap actions and quick switch, real file migration and root toolbar hidden')
                page.goto(base+'/profile/'+uid);page.get_by_role('button',name='Report abuse').click();page.get_by_label('Reason for reporting').fill('Fixture: review this user');page.get_by_role('button',name='Submit report').click();expect(page.get_by_text(re.compile(r'Report #\d+ received'))).to_be_visible();page.get_by_role('button',name='Close',exact=True).click()
                page.get_by_role('button',name='Account menu').click();page.get_by_text('Switch to '+owner,exact=True).click();expect(page.get_by_text('OwnerOnly',exact=True).first).to_be_visible()
                passed('browser user complaint and switch back')
                page.goto(base+'/admin/home');page.get_by_role('button',name='Abuse reports').click();row=page.locator('article').filter(has_text='Fixture: review this user');row.get_by_label('Review notes').fill('Accepted in test');row.get_by_role('button',name='Resolved',exact=True).click();expect(row).to_have_count(0)
                reviewed=api('GET','/admin/abuse?status=resolved',admin);assert len(reviewed)==1 and reviewed[0]['resolution']=='Accepted in test'
                receipt=api('POST','/abuse',token,{'kind':'share','target':share_id,'reason':'Share fixture'});api('PATCH',f"/admin/abuse/{receipt['id']}",admin,{'status':'dismissed','resolution':'Reviewed'})
                passed('browser moderation persisted; share complaint and dismissal')
                page.get_by_role('button',name='Audit log').click()
                expect(page.get_by_text('user.login',exact=False).first).to_be_visible()
                def audit_write(response):
                    return urlparse(response.url).path=='/api/v4/admin/activity' and response.request.method=='PATCH'
                with page.expect_response(audit_write) as archived:
                    page.get_by_role('button',name='Archive',exact=True).first.click()
                assert archived.value.json().get('data')==1
                page.get_by_label('Show archived').check()
                expect(page.get_by_role('button',name='Delete',exact=True).first).to_be_visible()
                page.get_by_role('button',name='Delete',exact=True).first.click()
                with page.expect_response(audit_write) as deleted:
                    page.get_by_role('button',name='Confirm deletion',exact=True).click()
                assert deleted.value.json().get('data')==1
                assert not api('GET','/admin/activity?archived=true',admin)
                personal=api('GET','/activity',token)
                assert any(r['action']=='user.login' for r in personal)
                assert all(not r.get('address') and not r.get('agent') for r in personal)
                passed('browser audit archive/delete and personal feed redaction');ctx.close()
                verify_market_ui(browser,base,api,account,network,root/'test.db',admin,owner,passwordA,passed,output,announcement=notice)
                browser.close()
            result['passed']=True
        finally:
            # Capture only Go crash frames, never log raw HTTP requests or tokens.
            if not result['passed']:
                lines=(root/'server.log').read_text(encoding='utf8',errors='replace').splitlines()
                result['server_exit']=proc.poll()
                for n,line in enumerate(lines):
                    if line.startswith(('fatal error:', 'panic:', 'unexpected fault address')):
                        result['crash_frames']=[v.strip().split(' +0x')[0] for v in lines[n:n+120] if re.search(r'\.go:[0-9]+',v)][:28];break
            proc.terminate()
            try: proc.wait(timeout=10)
            except subprocess.TimeoutExpired: proc.kill();proc.wait()
            (output/'acceptance.json').write_text(json.dumps(result,indent=2)+'\n',encoding='utf8')

if __name__=='__main__':
    p=argparse.ArgumentParser();p.add_argument('executable',type=Path);p.add_argument('version');p.add_argument('--channel');p.add_argument('--output',type=Path,default=Path('tmp/parity-logs'));p.add_argument('--market-only',action='store_true');a=p.parse_args();run(a.executable,a.version,a.channel,a.output,a.market_only)
