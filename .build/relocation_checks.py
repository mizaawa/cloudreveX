"""Black-box storage relocation checks. Run only against the throwaway parity_e2e instance."""
from contextlib import closing
import json
import sqlite3
import time
import threading
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from urllib.parse import urlencode, urlsplit


def verify_relocation(api, root, net, admin, member, policy, member_key, passed):
    prefix = 'cloudreve://my/Migration'
    def make(path): api('POST','/file/create',admin,{'uri':path,'type':'folder'})
    def info(path): return api('GET','/file/info?'+urlencode({'uri':path,'extended':'true'}),admin)
    def upload(path, data):
        s = api('PUT','/file/upload',admin,{'uri':path,'size':len(data),'mime_type':'application/octet-stream','last_modified':int(time.time()*1000)})
        api('POST','/file/upload/'+s['session_id']+'/0',admin,data)
    def read(path, entity=None):
        data={'uris':[path]}
        if entity: data['entity']=entity
        url=api('POST','/file/url',admin,data)['urls'][0]['url']
        with net.open(url,timeout=10) as f: return f.read()
    def start(src, key, bind=False):
        return api('POST','/workflow/relocate',admin,{'src':src,'dst_policy_id':key,'bind_folders':bind})['id']
    def wait(job, expected='completed'):
        for _ in range(240):
            rows=api('GET','/workflow?category=general&page_size=100',admin)['tasks']; row=next(r for r in rows if r['id']==job)
            if row['status'] in ('error','completed','canceled'):
                assert row['status']==expected,(row['status'],row.get('error'));return row
            time.sleep(.15)
        raise AssertionError('migration did not finish')
    getkeys=lambda: {p['id']:p['key'] for p in api('GET','/file/policy-options',admin)}
    a,b=getkeys()[1],getkeys()[policy]
    for p in (prefix,prefix+'/nested','cloudreve://my/Outside'):make(p)
    path=prefix+'/nested/history.txt'; current=b'new content'; preceding=b'original bytes'; shared=prefix+'/shared.txt';outside='cloudreve://my/Outside/shared.txt'
    api('PATCH','/user/setting',admin,{'version_retention_enabled':True,'version_retention_max':4})
    upload(path,preceding);api('PUT','/file/content?'+urlencode({'uri':path,'previous':info(path)['primary_entity']}),admin,current)
    upload(shared,b'shared bytes');api('POST','/file/move',admin,{'uris':[shared],'dst':'cloudreve://my/Outside','copy':True})
    old=info(path);ids={e['id']:read(path,e['id']) for e in old['extended_info']['entities']};assert set(ids.values())=={current,preceding}
    sh=info(outside)['primary_entity'];assert sh==info(shared)['primary_entity'];make(prefix+'/empty');api('POST','/file/create',admin,{'uri':prefix+'/blank.txt','type':'file'})
    api('POST','/workflow/relocate',member,{'src':['cloudreve://my/MemberOnly'],'dst_policy_id':member_key},reject=True)
    for uri in ('cloudreve://my/','cloudreve://trash/Other','cloudreve://shared/','cloudreve://my/Missing'):
        api('POST','/workflow/relocate',admin,{'src':[uri],'dst_policy_id':b},reject=True)
    passed('migration scope: only assigned policies and explicit owned non-root items')
    before=info(shared);j1=start([shared],b);j2=start([shared],b);wait(j1);wait(j2)
    assert info(shared)['primary_entity']!=sh and info(outside)['primary_entity']==sh and read(outside)==read(shared)==b'shared bytes'
    assert info(outside)['extended_info']['entities'][0]['storage_policy']['id']==a
    with closing(sqlite3.connect(root/'test.db')) as db:
        dest=db.execute('select source from entities where storage_policy_entities=? and reference_count>0 and source like ?', (policy,'%relocate-%')).fetchall()
    assert len(dest)==1 and dest[0][0].startswith('second-local/') and (root/dest[0][0]).read_bytes()==b'shared bytes';assert info(shared)['id']==before['id']
    passed('single file: physical copy, shared reference isolation and duplicate submissions')
    job=wait(start([prefix,prefix+'/nested'],b,True));s=job['summary']['props'];assert s['done']==s['total']==3
    new=info(path);assert old['primary_entity']==new['primary_entity'];assert new['updated_at']==old['updated_at'];assert {e['id'] for e in new['extended_info']['entities']}==set(ids)
    for e in new['extended_info']['entities']:assert e['storage_policy']['id']==b and read(path,e['id'])==ids[e['id']]
    assert info(prefix)['extended_info']['storage_policy']['id']==b and info(prefix+'/blank.txt')['extended_info']['storage_policy']['id']==b
    passed('nested folder: actual bytes, all retained versions, empty file, stable timestamps and upload binding')
    def new_policy(name,directory,**extra):
        p=api('GET','/admin/policy/1',admin);p.update(id=0,name=name,edges={},dir_name_rule=directory,**extra);created=api('PUT','/admin/policy',admin,{'policy':p})['id']
        p['id']=created; reloaded=api('PUT','/admin/policy/'+str(created),admin,{'policy':p});assert reloaded['dir_name_rule']==directory;return created
    (root/'not-a-directory').write_bytes(b'fixture');bad=new_policy('Blocked output','not-a-directory/sub');enc=new_policy('Encrypted local','cipher-copy',settings={'encryption':True})
    g=api('GET','/admin/group/1',admin);g['settings']['extra_policies'] += [bad,enc];api('PUT','/admin/group/1',admin,{'group':g});keys=getkeys()
    wait(start([prefix],keys[bad],True),'error');assert read(path)==current and info(prefix)['extended_info']['storage_policy']['id']==b
    with closing(sqlite3.connect(root/'test.db')) as db: assert db.execute('select count(*) from entities where storage_policy_entities=? and reference_count>0',(bad,)).fetchone()[0]==0
    passed('failed destination write keeps live versions and folder binding, releases staging reservation')
    wait(start([path],keys[enc]));assert read(path)==current
    with closing(sqlite3.connect(root/'test.db')) as db: cipher=db.execute('select source,recycle_options from entities where storage_policy_entities=? and reference_count>0',(enc,)).fetchall()
    assert len(cipher)==2 and all('key_plain_text' not in json.loads(props)['encrypt_metadata'] for _,props in cipher) and all((root/key).read_bytes() not in ids.values() for key,_ in cipher)
    wait(start([path],a));assert {e['id']:read(path,e['id']) for e in info(path)['extended_info']['entities']}==ids
    passed('encrypted destination and return migration retain plaintext bytes for every version')
    # Pause a synthetic origin after it sends headers. No time-based guesses about
    # whether the backend is still copying when the separate browser request arrives.
    entered,release,expired=threading.Event(),threading.Event(),threading.Event(); payload=b'slow-origin fixture'
    class Origin(BaseHTTPRequestHandler):
        def log_message(self,*args): pass
        def do_GET(self):
            if urlsplit(self.path).path != '/fixture.bin':
                self.send_error(404); return
            self.send_response(200); self.send_header('Content-Length',str(len(payload))); self.end_headers()
            if not entered.is_set():
                entered.set()
                if not release.wait(90):
                    expired.set(); return   # never let a timeout masquerade as non-blocking I/O
            self.wfile.write(payload)
    with ThreadingHTTPServer(('127.0.0.1',0),Origin) as server:
        threading.Thread(target=server.serve_forever,daemon=True).start()
        try:
            slow=new_policy('Test origin','slow',type='upyun',is_private=False,settings={'proxy_server':f'http://127.0.0.1:{server.server_port}/'}); slowfile=prefix+'/slow.bin';upload(slowfile,payload)
            with closing(sqlite3.connect(root/'test.db')) as db:
                changed=db.execute('update entities set storage_policy_entities=?,source=?,recycle_options=? where id=(select primary_entity from files where name=?)',(slow,'fixture.bin',json.dumps({'unlink_only':True}),'slow.bin'))
                assert changed.rowcount==1
                db.commit()
            assert info(slowfile)['extended_info']['entities'][0]['storage_policy']['name']=='Test origin'
            start_time=time.monotonic();job=start([slowfile],b);queue_ms=(time.monotonic()-start_time)*1000
            if not entered.wait(45):
                row=next(r for r in api('GET','/workflow?category=general&page_size=100',admin)['tasks'] if r['id']==job)
                raise AssertionError(('copy never reached controlled origin',row['status'],row.get('error')))
            t=time.monotonic();lst=api('GET','/file?'+urlencode({'uri':prefix}),admin);browse_ms=(time.monotonic()-t)*1000
            assert 'slow.bin' in [i['name'] for i in lst['files']] and info(slowfile)['extended_info']['entities'][0]['storage_policy']['name']=='Test origin' and read(slowfile)==payload
            assert api('GET','/workflow/progress/'+job,admin)['relocate']['total']==1
            make(prefix+'/created-while-copying')
            assert not expired.is_set(), 'source timed out before foreground operations completed'
            release.set();wait(job);assert read(slowfile)==payload and info(slowfile)['extended_info']['entities'][0]['storage_policy']['id']==b
            passed(f'blocked origin: queue {queue_ms:.0f} ms, list {browse_ms:.0f} ms, old bytes readable, folder creation and task progress succeeded')
        finally: release.set();server.shutdown()
