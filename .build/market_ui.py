"""Browser acceptance for the store and shared folders. Only use a fresh loopback fixture.

API calls seed identities/files and read independent postconditions. Operations under test
are performed through the UI; each mutation must also produce a successful API response.
"""
from contextlib import closing, ExitStack
from urllib.parse import urlparse, urlencode
import json
import re
import secrets
import sqlite3
from playwright.sync_api import expect


def verify_market_ui(browser, base, api, account, network, dbfile, admin, admin_email, admin_pw, passed, out, announcement=None):
    assert urlparse(base).hostname == '127.0.0.1'
    tag = secrets.token_hex(3)
    pw = secrets.token_urlsafe(22)
    buyer_email = f'shopper-{tag}@example.net'
    author_email = f'publisher-{tag}@example.net'
    _, buyer = account(buyer_email, pw)
    _, author = account(author_email, pw)
    with closing(sqlite3.connect(dbfile)) as db:
        uid, default_group = db.execute('SELECT id,group_users FROM users WHERE email=?', (buyer_email,)).fetchone()
    group = api('GET', f'/admin/group/{default_group}', admin)
    group.update(id=0, name='Studio members', edges={})
    gid = api('PUT', '/admin/group', admin, {'group':group})['id']
    free_name, paid_name, child = 'Shared workspace', 'Members edition', 'Review notes'
    for name in (free_name + '/' + child, paid_name + '/Edition'):
        api('POST', '/file/create', author, {'uri':'cloudreve://my/' + name, 'type':'folder'})
    cards = {'capacity':'Studio storage', 'member':'Studio pass', 'points':'Studio credit'}
    trace = []

    def button(el, name): return el.get_by_role('button', name=name, exact=True)
    def dialog(p): return p.get_by_role('dialog').last
    def match(method, endpoint):
        return lambda r: r.request.method == method and urlparse(r.url).path == '/api/v4' + endpoint
    def checked(p, method, endpoint, click):
        with p.expect_response(match(method, endpoint)) as event: click()
        r = event.value; body = r.json()
        assert r.ok and body['code'] == 0, (method, endpoint, body.get('code'), body.get('msg'),body.get('error'))
        # No bearer tokens, voucher codes, signed URLs, request bodies or session IDs in artifacts.
        path = re.sub(r'/store/share/[^/]+', '/store/share/:id', endpoint)
        trace.append({'method':method,'path':path,'http':r.status,'code':body['code']})
        return body.get('data')
    def visit(p, url):
        p.goto(url, wait_until='domcontentloaded')
    def refresh(p):
        p.reload(wait_until='domcontentloaded')
    def open_tab(p, route, label):
        visit(p, base + route)
        expect(p.get_by_role('tab').first).to_be_visible()
        tab = p.get_by_role('tab', name=label, exact=True)
        if tab.is_visible(): tab.click()
        else:
            p.get_by_role('tab', name='More', exact=True).click()
            p.get_by_role('menuitem', name=label, exact=True).click()
    def snapshot(p, name):
        p.screenshot(path=str(out / (name + '.jpg')), type='jpeg', quality=78, animations='disabled')
    def menu(p, name, action, mobile=False):
        if mobile: button(p, 'Actions for '+name).click()
        else: p.get_by_text(name, exact=True).last.click(button='right')
        p.get_by_role('menuitem',name=action,exact=True).click()
    def bytes_as_owner(name):
        u = api('POST','/file/url',author,{'uris':['cloudreve://my/'+free_name+'/'+name]})['urls'][0]['url']
        with network.open(u,timeout=20) as r: return r.read()
    def wallet(t): return api('GET','/store',t)
    with ExitStack() as stack:
        def session(email=None,password=None,mobile=False):
            ctx = browser.new_context(locale='en-US',viewport={'width':390 if mobile else 1440,'height':844 if mobile else 960},service_workers='block')
            stack.callback(ctx.close)
            ctx.route('**/*',lambda route: route.continue_() if urlparse(route.request.url).hostname in ('127.0.0.1',None) else route.abort())
            p=ctx.new_page();p.set_default_timeout(20000)
            if email:
                p.goto(base+'/session?phase=email');p.locator('input[type=email]').fill(email);button(p,'Next').click()
                p.locator('input[type=password]').fill(password)
                checked(p,'POST','/session/token',button(p,'Sign in').click)
                p.wait_for_url(lambda u: '/session' not in urlparse(u).path)
                dismiss=button(p,'Dismiss')
                if announcement:
                    expect(p.get_by_text(announcement,exact=True)).to_be_visible(); dismiss.click()
                    expect(p.get_by_role('dialog',name='Site announcement')).to_have_count(0)
                expect(p.get_by_role('main')).to_be_visible()
            return p
        ops = session(admin_email,admin_pw)
        open_tab(ops,'/admin/settings','Store & sharing')
        expect(button(ops,'New product')).to_be_visible()
        def rules(allow):
            ops.get_by_label('Allow guests to write to shares').set_checked(allow)
            ops.get_by_label('Creator commission (%)').fill('65')
            checked(ops,'PUT','/admin/store/rules',button(ops,'Save').click)
            expect(ops.get_by_label('Creator commission (%)')).to_have_value('65')
            assert api('GET','/admin/store',admin)['rules']=={'commission':65,'anonymous_writes':allow}
        rules(False)
        for kind,label in cards.items():
            button(ops,'New product').click(); form=dialog(ops);form.get_by_label('Product name').fill(label)
            if kind!='capacity':
                form.get_by_role('combobox',name='Product type').click()
                ops.get_by_role('option',name='Membership' if kind=='member' else 'Top-up',exact=True).click()
            if kind=='member':
                form.get_by_role('combobox',name='User group').click();ops.get_by_role('option',name=re.compile('Studio members')).click()
            elif kind=='capacity': form.get_by_label('Storage (MiB)').fill('3')
            else: form.get_by_label('Number of points').fill('100')
            form.get_by_label('Amount due (CNY)' if kind=='points' else 'Price in points').fill('5' if kind=='points' else '10')
            product=checked(ops,'PUT','/admin/store/product',button(form,'Save').click)
            assert product['name']==label and product['kind']==kind
            expect(ops.get_by_role('group',name=label,exact=True)).to_be_visible()
        refresh(ops);expect(ops.get_by_role('group',name=cards['capacity'],exact=True)).to_be_visible()
        snapshot(ops,'admin-store');passed('browser: admin settings tab, three product types, publication and persisted commission')
        user=session(buyer_email,pw,True);open_tab(user,'/settings','Store & wallet')
        def buy(kind):
            button(user.get_by_role('article',name=cards[kind]),'Purchase').click()
            return checked(user,'POST','/store/buy',button(dialog(user),'Confirm').click)
        pending=buy('points');assert pending['state']=='pending' and wallet(buyer)['points']==0
        refresh(ops);button(ops,'Confirm funds received').click()
        order=checked(ops,'POST','/admin/store/confirm',button(dialog(ops),'Confirm').click)
        assert order['id']==pending['id'] and wallet(buyer)['points']==100
        # Refresh through the UI, not only via the fixture token: the ledger and balance must agree.
        checked(user,'GET','/store',button(user,'Refresh').click)
        expect(user.get_by_role('region', name='Store & wallet').locator('strong')).to_have_text('100')
        base_capacity=wallet(buyer)['capacity'];assert buy('capacity')['state']=='paid';assert buy('member')['state']=='paid'
        def voucher(kind):
            row=ops.get_by_role('group',name=cards[kind],exact=True)
            checked(ops,'POST','/admin/store/voucher',button(row,'Issue voucher').click)
            value=dialog(ops).get_by_label('Voucher code').input_value();assert re.fullmatch('[0-9A-F]{32}',value)
            button(dialog(ops),'Confirm').click();user.get_by_label('Voucher code').fill(value)
            return checked(user,'POST','/store/redeem',button(user,'Redeem').click)
        for kind in cards: assert voucher(kind)['kind']==kind
        after=wallet(buyer);assert after['points']==180 and after['capacity']==base_capacity+6*1048576 and after['group']=='Studio members'
        refresh(user);expect(user.get_by_role('region', name='Store & wallet').locator('strong')).to_have_text('180')
        snapshot(user,'mobile-wallet');passed('browser: mobile shop, pending top-up, admin settlement, storage and membership purchases, all three vouchers and balance')
        # Measure the content column, not the outer viewport: the file sidebar occupies 240px on tablets.
        # Seed one long localized product through the normal admin API, without creating another order.
        long_name = '团队年度扩容套餐 ' + 'VeryLongUnbrokenPlanName' * 3
        stress = {'kind': 'capacity', 'name': long_name, 'value': 3*1048576, 'days': 30, 'price': 10, 'active': True}
        long_id = api('PUT', '/admin/store/product', admin, stress)['id']
        checked(user, 'GET', '/store', button(user, 'Refresh').click)
        catalog = user.get_by_role('region', name='Available products')
        exact_title = catalog.get_by_role('heading', name=long_name, exact=True)
        expect(exact_title).to_be_visible()
        rows = []
        for width, height in [(320, 720), (352, 790), (390, 844), (768, 900), (1024, 768), (1440, 900)]:
            user.set_viewport_size({'width': width, 'height': height})
            user.get_by_role('main').get_by_role('heading').first.scroll_into_view_if_needed()
            user.keyboard.press('Control+Home')
            user.evaluate('() => document.fonts.ready')
            layout = catalog.evaluate("""section => {
                const grid = section.querySelector('article').parentElement;
                const rect = e => e.getBoundingClientRect();
                const cards = Array.from(grid.querySelectorAll('article'));
                const triplet = cards.slice(0, 3);
                return {content: Math.round(rect(grid).width), columns: getComputedStyle(grid).gridTemplateColumns.split(' ').length,
                  card: Math.round(rect(triplet[0]).height), thirdBottom: Math.round(rect(triplet[2]).bottom),
                  noHorizontalScroll: document.documentElement.scrollWidth <= document.documentElement.clientWidth + 1 &&
                    cards.every(card => Array.from(card.querySelectorAll('h3, button')).every(el =>
                      el.scrollWidth <= el.clientWidth + 1 && rect(el).left >= rect(card).left && rect(el).right <= rect(card).right+1)),
                  minAction: Math.min(...cards.map(c => rect(c.querySelector('button')).height))};
            }""")
            assert layout['noHorizontalScroll'] and layout['minAction'] >= 44, (width, layout)
            assert layout['columns'] == (1 if width <= 768 else 2 if width == 1024 else 3 if layout['content'] < 1112 else 4), (width, layout)
            if width in (352,390): assert layout['thirdBottom'] <= height and layout['card'] <= 115, (width, layout)
            if width == 352:
                user.get_by_role('tab', name='More', exact=True).click()
                expect(user.get_by_role('menuitem').first).to_be_visible()
                user.keyboard.press('Escape')
                expect(user.get_by_role('tab', name='Store & wallet', exact=True)).to_have_attribute('aria-selected','true')
            if width == 1440:
                expect(user.get_by_role('tab')).to_have_count(4)
                expect(user.get_by_role('tab', name='More', exact=True)).to_have_count(0)
            rows.append({'width': width, 'height': height, **layout})
        (out/'wallet-layout.json').write_text(json.dumps(rows, indent=2)+'\n', encoding='utf-8')
        user.set_viewport_size({'width': 740, 'height': 360})
        button(user.get_by_role('article',name=cards['points']), 'Purchase').click()
        expect(button(dialog(user),'Confirm')).to_be_in_viewport(ratio=1)
        expect(button(dialog(user),'Cancel')).to_be_in_viewport(ratio=1)
        button(dialog(user),'Cancel').click();expect(dialog(user)).to_have_count(0)
        api('PUT', '/admin/store/product', admin, {**stress, 'id': long_id, 'active': False})
        user.set_viewport_size({'width': 390, 'height': 844})
        passed('browser: responsive wallet at six widths, long product name, 44px actions and short landscape checkout')
        pub=session(author_email,pw);visit(pub, base)
        def share(name,price,guest):
            menu(pub,name,'Share');d=dialog(pub);button(d,'Share permissions & pricing').click()
            d.get_by_label('Price in points').fill(str(price))
            for subject in ['Signed-in users']+(['Guests'] if guest else []):
                for verb in ['Modify','Create','Delete']:d.get_by_role('group',name=subject,exact=True).get_by_label(verb, exact=True).check()
            url=checked(pub,'PUT','/share',button(d,'OK').click)
            button(d,'Close').click(); expect(d).to_have_count(0)
            return url
        paid_url = share(paid_name,20,False);free_url=share(free_name,0,True)
        visit(user, paid_url);expect(button(user,'Buy and open')).to_be_visible();snapshot(user,'mobile-checkout')
        sid=urlparse(paid_url).path.strip('/').split('/')[1];checked(user,'POST','/store/share/'+sid,button(user,'Buy and open').click)
        expect(user.get_by_text('Edition',exact=True).last).to_be_visible();refresh(user);expect(user.get_by_text('Edition',exact=True).last).to_be_visible()
        assert wallet(buyer)['points']==160 and wallet(author)['points']==13
        open_tab(pub,'/settings','Store & wallet');expect(pub.get_by_text('Share earnings',exact=True)).to_be_visible();expect(pub.get_by_text('+13',exact=True)).to_be_visible()
        passed('browser: author pricing, buyer paywall, purchase and reload, publisher commission visible in wallet')
        visit(pub, base);pub.get_by_text(free_name,exact=True).last.dblclick();menu(pub,child,'View details')
        button(pub,'File permissions').click();form=dialog(pub);form.get_by_label('Inherit parent permissions').uncheck()
        for sub in ('Signed-in users','Guests'):
            for bit in ('Read','List'):form.get_by_role('group',name=sub,exact=True).get_by_label(bit,exact=True).uncheck()
        for subject,identity in (('Specific user',uid),('Specific group',default_group)):
            form.get_by_role('combobox').click();pub.get_by_role('option',name=subject,exact=True).click()
            form.get_by_label('Subject ID').fill(str(identity));button(form,'Add rule').click()
            if subject=='Specific user':
                for bit in ('Create','Modify','Delete'):form.get_by_role('group',name=f'{subject} #{identity}').get_by_label(bit,exact=True).check()
        snapshot(pub,'file-permissions');acl=checked(pub,'PUT','/file/access',button(form,'Save').click)['access'];assert acl=={'members':0,'guests':0,'users':{str(uid):31},'groups':{str(default_group):17}}
        free_sid=urlparse(free_url).path.strip('/').split('/')[1];shared=f'cloudreve://{free_sid}@share/'
        guest=session(mobile=True);visit(guest, free_url)
        expect(guest.get_by_role('main').get_by_role('button',name=re.compile(free_name))).to_be_visible()
        def names(t):return [f['name'] for f in api('GET','/file?'+urlencode({'uri':shared}),t)['files']]
        assert child in names(buyer) and child not in names(None)
        expect(button(guest,'Upload files')).to_have_count(0)
        visit(user, free_url);expect(user.get_by_text(child,exact=True).last).to_be_visible()
        passed('browser: owner file permissions, explicit user and group masks, hidden guest folder and disabled guest upload')
        def collaborate(p,name):
            btn=button(p,'Upload files');expect(btn).to_be_in_viewport()
            with p.expect_file_chooser() as chooser:btn.click()
            with p.expect_response(lambda r: r.request.method=='POST' and re.fullmatch(r'/api/v4/file/upload/[^/]+/0',urlparse(r.url).path)) as chunk:
                chooser.value.set_files({'name':name,'mimeType':'text/plain','buffer':b'first version'})
            assert chunk.value.ok and chunk.value.json()['code']==0
            trace.append({'method':'POST','path':'/file/upload/:session/0','http':chunk.value.status,'code':0})
            # Mobile uploader stays open as a modal when the transfer finishes.
            panel=p.get_by_role('dialog').filter(has=p.get_by_text(name,exact=True))
            expect(panel.get_by_text('Uploaded',exact=True).first).to_be_visible();button(panel,'Close').click()
            expect(button(p,'Actions for '+name)).to_be_visible();assert bytes_as_owner(name)==b'first version'
            menu(p,name,'Edit text',True);field=dialog(p).get_by_label('File contents');expect(field).to_have_value('first version');field.fill('edited from this share')
            checked(p,'PUT','/file/content',button(dialog(p),'Save').click);assert bytes_as_owner(name)==b'edited from this share'
            menu(p,name,'Delete',True)
            expect(dialog(p).get_by_text("Deleted items go to the owner's trash and follow the owner's retention policy.",exact=True)).to_be_visible()
            expect(dialog(p).get_by_role('checkbox')).to_have_count(0)
            checked(p,'DELETE','/file',button(dialog(p),'OK').click)
            expect(button(p,'Actions for '+name)).to_have_count(0);assert name not in names(author)
        collaborate(user,'signed-note.txt');passed('browser: signed-in mobile upload, UTF-8 edit and trash, owner byte readback')
        rules(True);refresh(guest);expect(button(guest,'Upload files')).to_be_visible();snapshot(guest,'guest-toolbar')
        collaborate(guest,'guest-note.txt');rules(False);refresh(guest);expect(guest.get_by_role('main').get_by_role('button',name=re.compile(free_name))).to_be_visible();expect(button(guest,'Upload files')).to_have_count(0)
        api('POST','/file/create',None,{'uri':shared+'Revoked','type':'folder'},reject=True)
        passed('browser: turn guest writes on, guest upload/edit/delete on mobile, turn off and verify denial')
    (out/'market-ui-protocol.json').write_text(json.dumps(trace,indent=2)+'\n',encoding='utf-8')
