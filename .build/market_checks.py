"""Paid shares and collaboration checks for an isolated CloudreveX test database."""
from concurrent.futures import ThreadPoolExecutor, TimeoutError as FutureTimeout
from contextlib import closing
from urllib.parse import urlencode,urlparse
import hashlib, hmac, json, secrets, sqlite3, time
from urllib.request import Request

def verify_market(api, account, admin, net, dbfile, passed, site_url=None, settlement_key=None):
    tag=secrets.token_hex(4);pw=secrets.token_urlsafe(24)
    people=['buyer','author','reader']; emails=[f'{p}-{tag}@example.net' for p in people]
    buyer,author,reader=[account(email,pw)[1] for email in emails]
    def db_read(sql,params=()):
        with closing(sqlite3.connect(dbfile)) as c:return c.execute(sql,params).fetchall()
    def age(sql,params):
        with closing(sqlite3.connect(dbfile)) as c:c.execute(sql,params);c.commit()
    buyer_id,base_gid=db_read('select id,group_users from users where email=?',(emails[0],))[0]
    group=api('GET',f'/admin/group/{base_gid}',admin);group.update(id=0,name='Market '+tag,edges={});gid=api('PUT','/admin/group',admin,{'group':group})['id']
    def product(k,v,days,price,name):return api('PUT','/admin/store/product',admin,{'kind':k,'value':v,'days':days,'price':price,'name':name,'active':True})['id']
    recharge=product('points',100,0,500,'Points'); pack=product('capacity',8192,2,15,'Capacity');member=product('member',gid,2,20,'Membership')
    def wallet(t):return api('GET','/store',t)
    def buy(p,key=None,reject=False):return api('POST','/store/buy',buyer,{'product':p,'key':key or secrets.token_hex(12)},reject=reject)
    def redeem(p,t):
        code=api('POST','/admin/store/voucher',admin,{'product':p})['code'];o=api('POST','/store/redeem',t,{'code':code});api('POST','/store/redeem',t,{'code':code},reject=True);return o
    api('GET','/admin/store',buyer,reject=True);buy(pack,reject=True);assert not wallet(buyer)['orders'];pend=buy(recharge);assert pend['state']=='pending' and wallet(buyer)['points']==0
    api('POST','/admin/store/confirm',buyer,{'order':pend['id'],'amount':500},reject=True);api('POST','/admin/store/confirm',admin,{'order':pend['id'],'amount':499},reject=True)
    for _ in range(2):api('POST','/admin/store/confirm',admin,{'order':pend['id'],'amount':500})
    assert wallet(buyer)['points']==100 and len(wallet(buyer)['ledger'])==1;passed('top-up amount validation, admin confirmation, replay and ledger')
    redeem(recharge,buyer);assert wallet(buyer)['points']==200
    cap=lambda t:api('GET','/user/capacity',t)['total'];base=cap(buyer);key=secrets.token_hex(12);pack_order=buy(pack,key);assert buy(pack,key)['id']==pack_order['id'] and cap(buyer)==base+8192;redeem(pack,buyer);assert cap(buyer)==base+16384
    # Prove upload validation uses the purchased entitlement, not just a UI total.
    g=api('GET',f'/admin/group/{base_gid}',admin);old=g['max_storage'];g['max_storage']=2;api('PUT',f'/admin/group/{base_gid}',admin,{'group':g})
    def upload(t,u,b):
        s=api('PUT','/file/upload',t,{'uri':u,'size':len(b)});api('POST','/file/upload/'+s['session_id']+'/0',t,b)
    try:
        req={'uri':'cloudreve://my/quota.txt','size':10};api('PUT','/file/upload',reader,req,reject=True);upload(buyer,req['uri'],b'0123456789')
    finally:
        g['max_storage']=old;api('PUT',f'/admin/group/{base_gid}',admin,{'group':g})
    buy(member);assert wallet(buyer)['group']==group['name'];renew=redeem(member,buyer);assert renew['ends_at'];age("update users set membership_until='2001'||substr(membership_until,5) where id=?",(buyer_id,));assert wallet(buyer)['group']!=group['name'] and db_read('select group_users from users where id=?',(buyer_id,))[0][0]==base_gid
    age("update store_orders set ends_at='2001'||substr(ends_at,5) where buyer=? and kind='capacity'",(buyer_id,));assert cap(buyer)==base;passed('three voucher types, duplicate refusal, upload quota, expiring packs and membership restoration')
    src='cloudreve://my/Market';api('POST','/file/create',author,{'uri':src+'/Restricted','type':'folder'});upload(author,src+'/original.txt',b'original')
    def make_share(price,rules):
        link=api('PUT','/share',author,{'uri':src,'price':price,'access':rules});sid=urlparse(link).path.rstrip('/').split('/')[-1];return sid,'cloudreve://'+sid+'@share/'
    writes={'members':31,'guests':31};sid,paid=make_share(10,writes);free_id,free=make_share(0,writes)
    def ls(t,u,reject=False):return api('GET','/file?'+urlencode({'uri':u}),t,reject=reject)
    def get(t,u):
        link=api('POST','/file/url',t,{'uris':[u]})['urls'][0]['url'];return net.open(link,timeout=15).read()
    assert ls(buyer,paid,True)==40083;api('POST','/file/url',buyer,{'uris':[paid+'original.txt']},reject=True);assert wallet(author)['points']==0
    api('PUT','/admin/store/rules',admin,{'commission':70,'anonymous_writes':False});before=wallet(buyer)['points'];o=api('POST','/store/share/'+sid,buyer,{'price':10});again=api('POST','/store/share/'+sid,buyer,{'price':10});assert again['id']==o['id'] and wallet(buyer)['points']==before-10 and wallet(author)['points']==7 and get(buyer,paid+'original.txt')==b'original';passed('paid gate, purchase, buyer debit, author commission, byte delivery and idempotency')
    def create(t,u,reject=False):return api('POST','/file/create',t,{'uri':u,'type':'folder'},reject=reject)
    def access(u,r):return api('PUT','/file/access?'+urlencode({'uri':u}),author,{'access':r,'inherit':r is None})
    create(None,free+'Guest',True);upload(buyer,free+'collab.txt',b'version one');assert get(author,src+'/collab.txt')==b'version one';api('PUT','/file/content?'+urlencode({'uri':free+'collab.txt'}),buyer,b'version two');api('POST','/file/rename',buyer,{'uri':free+'collab.txt','new_name':'renamed.txt'});assert get(author,src+'/renamed.txt')==b'version two';api('DELETE','/file',buyer,{'uris':[free+'renamed.txt']});assert 'renamed.txt' not in [f['name'] for f in ls(author,src)['files']];passed('signed-in share upload, edit, rename, trash; verified bytes as owner')
    rule={'members':0,'guests':0,'groups':{str(base_gid):17},'users':{str(buyer_id):31}};access(src+'/Restricted',rule);create(buyer,free+'Restricted/child');create(reader,free+'Restricted/denied',True);assert 'child' in [f['name'] for f in ls(reader,free+'Restricted')['files']];assert 'Restricted' not in [f['name'] for f in ls(None,free)['files']];ls(None,free+'Restricted',True);api('DELETE','/file',reader,{'uris':[free+'Restricted']},reject=True);access(src+'/Restricted',None);ls(None,free+'Restricted');passed('nearest file ACL; specific user, group and guest; per-child listing and reset')
    api('PUT','/admin/store/rules',admin,{'commission':70,'anonymous_writes':True});upload(None,free+'guest.txt',b'guest');assert get(author,src+'/guest.txt')==b'guest';api('PUT','/file/content?'+urlencode({'uri':free+'guest.txt'}),None,b'changed');assert get(author,src+'/guest.txt')==b'changed';api('DELETE','/file',None,{'uris':[free+'guest.txt']});api('PUT','/admin/store/rules',admin,{'commission':80,'anonymous_writes':False});create(None,free+'NoLongerAllowed',True);passed('guest write switch, actual upload/edit/delete and immediate revocation')

    # A short SQLite backup read must not drop a concurrent owner's permission save.
    target = src + '/Restricted'
    with ThreadPoolExecutor(max_workers=1) as pool:
        with closing(sqlite3.connect(dbfile)) as snapshot:
            snapshot.execute('BEGIN')
            snapshot.execute('SELECT id FROM files LIMIT 1').fetchall()
            write = pool.submit(access, target, rule)
            try:
                write.result(timeout=0.4)
            except FutureTimeout:
                pass  # Release the reader, then check the result of the *same* request.
        assert write.result(timeout=15)['access'] == rule
    assert api('GET', '/file/access?' + urlencode({'uri': target}), author)['access'] == rule
    access(target, None)
    passed('owner ACL save and persisted readback during a brief SQLite backup read')

    # The ACL on the shared object itself and its containing directory constrain the link.
    access(src, {'members': 17, 'guests': 0})
    create(buyer, free+'blocked-at-root', True)
    ls(None, free, True)
    one_link=api('PUT','/share',author,{'uri':src+'/original.txt','access':writes})
    one='cloudreve://'+urlparse(one_link).path.rstrip('/').split('/')[-1]+'@share/'
    assert get(reader,one+'original.txt')==b'original'
    ls(None,one,True)
    api('PUT','/file/content?'+urlencode({'uri':one+'original.txt'}),reader,b'read-only',reject=True)
    access(src,None)
    assert [f['name'] for f in ls(reader,one)['files']]==['original.txt']
    create(reader,one+'unrelated',True)
    api('PUT','/file/content?'+urlencode({'uri':one+'original.txt'}),buyer,b'single-file update')
    assert get(author,src+'/original.txt')==b'single-file update'
    passed('link and root/ancestor ACL intersection, single-file collaboration stays within the shared file')
    # Hold an unfinished chunk across a legitimate settings change.
    api('PUT','/admin/store/rules',admin,{'commission':80,'anonymous_writes':True})
    pending=api('PUT','/file/upload',None,{'uri':free+'in-flight.txt','size':6})
    api('PUT','/admin/store/rules',admin,{'commission':80,'anonymous_writes':False})
    api('POST','/file/upload/'+pending['session_id']+'/0',None,b'upload',reject=True)
    passed('turning off anonymous writes also blocks an already-open local upload session')
    if settlement_key:
        order=buy(recharge); before=wallet(buyer)['points']; ledger=len(wallet(buyer)['ledger'])
        def callback(amount,stamp,sign=True):
            data={'order':order['id'],'amount':amount,'timestamp':stamp}
            sig=hmac.new(settlement_key.encode(),f"v1:{order['id']}:{amount}:{stamp}".encode(),hashlib.sha256).hexdigest()
            req=Request(site_url+'/api/v4/store/settlement',data=json.dumps(data).encode(),headers={'Content-Type':'application/json','X-Settlement-Signature':sig if sign else ''})
            with net.open(req,timeout=15) as r:return json.load(r)['code']
        now=int(time.time());assert callback(500,now,False)!=0 and callback(500,now-600)!=0 and callback(499,now)!=0
        assert wallet(buyer)['points']==before and callback(500,now)==0 and callback(500,now)==0
        assert wallet(buyer)['points']==before+100 and len(wallet(buyer)['ledger'])==ledger+1
        passed('loopback merchant adapter: signed amount, time window, replay and exactly one posted credit')
