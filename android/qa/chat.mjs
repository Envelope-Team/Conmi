import {DatabaseSync} from 'node:sqlite';
import assert from 'node:assert/strict';
import {randomUUID as id} from 'node:crypto';
import {spawn} from 'node:child_process';
import {once} from 'node:events';
import {fileURLToPath} from 'node:url';
import {tmpdir} from 'node:os';
import {join} from 'node:path';
import {mkdtempSync} from 'node:fs';
import {setTimeout as sleep} from 'node:timers/promises';
const db=mkdtempSync(join(tmpdir(),'conmi-'))+'/qa.db',port=19873,base='http://127.0.0.1:'+port;
let proc;
// Настоящие заголовки форматов: сервер теперь проверяет «магические» байты.
const pngBytes=Buffer.concat([Buffer.from([0x89,0x50,0x4e,0x47,0x0d,0x0a,0x1a,0x0a]),Buffer.from('0000000dIHDR','latin1')]).toString('base64');
const mp4Bytes=Buffer.concat([Buffer.from([0,0,0,0x18]),Buffer.from('ftypmp42isom','latin1')]).toString('base64');
async function start(){proc=spawn(process.execPath,[fileURLToPath(new URL('../chat-server/server.mjs',import.meta.url))],{env:{...process.env,PORT:String(port),CHAT_DB:db}});for(let i=0;i<100;i++){try{await fetch(base);return}catch{await sleep(25)}}throw Error('startup')}
async function stop(){let wait=once(proc,'exit');proc.kill();await wait}
const owner=id(),guest=id(),invite=id(),room=id();let count=0;
async function call(action,token,data={},status=200){let r=await fetch(base+'/'+room+'/'+action,{method:'POST',headers:{Authorization:'Bearer '+token},body:JSON.stringify(data)});assert.equal(r.status,status,action);count++;return r.json()}
const legacyId=id(), legacyToken=id(),legacyOwner=id();
const before=new DatabaseSync(db);
before.exec('CREATE TABLE rooms(id TEXT PRIMARY KEY,data TEXT NOT NULL)');
const legacyLog=[{id:id(),text:'До обновления',owner:true}];
const unfinished=id(),oldInvite=id();
const insert=before.prepare('INSERT INTO rooms VALUES(?,?)');
insert.run(legacyId,JSON.stringify({owner:legacyOwner,guest:legacyToken,task:'Старое задание',messages:legacyLog}));
insert.run(unfinished,JSON.stringify({owner:legacyOwner,invite:oldInvite,task:'Открытое приглашение',messages:[]}));
before.close();
try{
await start();
async function post(path,token,data,status=200){
  const res=await fetch(base+path,{method:'POST',headers:{Authorization:'Bearer '+token},body:JSON.stringify(data)});
  assert.equal(res.status,status,path);count++;return res.json();
}
assert.deepEqual((await post('/'+legacyId+'/read',legacyToken,{})).messages,legacyLog);
assert.equal((await post('/'+unfinished+'/preview',oldInvite,{})).task,'Открытое приглашение');
const migratedCode=(await post('/'+unfinished+'/read',legacyOwner,{})).code;
assert.equal((await post('/invites/resolve','',{code:migratedCode})).invite,oldInvite);
const template={author:'Ира',text:'Тихий вечер',plan:{kind:'apps',group:'Видео',days:3,minutes:45}};
const rid=id(), secret=id(), create={...template,invite:secret};
const {code}=await post('/'+rid+'/create',owner,create);
assert.match(code,/^CN-(?:[2-9A-HJ-NP-Z]{4}-){2}[2-9A-HJ-NP-Z]{4}$/);
assert.equal((await post('/'+rid+'/create',owner,create)).code,code);
await stop();await start();
let pv=await post('/invites/resolve','',{code:code.toLowerCase()});
assert.equal(pv.invite,secret);assert.equal(pv.author,'Ира');assert.deepEqual(pv.plan,template.plan);
await post('/invites/resolve','',{code:'invalid'},404);
await post('/'+rid+'/accept',guest,{invite:secret},409);
const terms={invite:secret,confirmPlan:true,name:'Алекс',apps:[{id:'org.example.video',group:'Видео',name:'Кино'}]};
await post('/'+rid+'/accept',guest,{...terms,apps:[]},400);
await post('/'+rid+'/accept',owner,terms,403);
let first=await post('/'+rid+'/accept',guest,terms);
assert.equal(first.rule.minutes,45);assert.equal(first.rule.state,'accepted');assert.deepEqual(first.rule.apps,terms.apps);
assert.equal((await post('/'+rid+'/accept',guest,terms)).rule.id,first.rule.id);
await post('/invites/resolve','',{code},404);
assert.equal((await post('/'+rid+'/meta',owner,{})).name,'Алекс');
await post('/'+rid+'/rename',owner,{name:'Ирина'});
assert.equal((await post('/'+rid+'/meta',guest,{})).name,'Ирина');
const other=id(), second=id(), next=await post('/'+other+'/create',owner,{...create,invite:second});
assert.notEqual(code,next.code);
await post('/'+other+'/decline',second,{});
await post('/invites/resolve','',{code:next.code},404);
assert.equal((await post('/'+other+'/read',owner,{})).declined,true);
await post('/'+other+'/accept',id(),{invite:second,confirmPlan:true},403);
for(const kind of ['night','internet','text']){
  const room=id(),invite=id(),plan={kind,days:1,start:'23:00',end:'07:00'};
  await post('/'+room+'/create',owner,{...template,plan,invite});
  const accepted=await post('/'+room+'/accept',guest,{invite,confirmPlan:true});
  assert.equal(accepted.rule.kind,kind);assert.equal(accepted.rule.until-accepted.rule.since,86400000);
}
const timed=id(), pin=id();
await post('/'+timed+'/create',owner,{...create,invite:pin,plan:{...template.plan,kind:'block'}});
const block=(await post('/'+timed+'/accept',guest,{...terms,invite:pin})).rule;
assert.equal(block.kind,'block');assert.equal(block.until-block.since,45*60000);
{
  const multi=id(), key=id(), host=id(), peer=id(), path='/'+multi+'/';
  const parts=[{kind:'apps',group:'Игры',minutes:30},{kind:'apps',group:'Медиа',minutes:45},
    {kind:'device',minutes:120},{kind:'night',start:'23:00',end:'07:00'},{kind:'connect'}];
  const plan={kind:'bundle',version:1,days:7,items:parts};
  const apps=[{id:'qa.game',name:'Game',group:'Игры'},{id:'qa.media',name:'Media',group:'Медиа'}];
  await post(path+'create',host,{...template,invite:key,plan:{...plan,items:[parts[0],parts[0]]}},400);
  await post(path+'create',host,{...template,invite:key,plan});
  assert.deepEqual((await post(path+'preview',key,{})).plan,plan);
  const consent={invite:key,confirmPlan:true,apps};
  await post(path+'accept',peer,consent,409);
  await post(path+'accept',peer,{...consent,bundleVersion:1,confirmPlan:false},409);
  await post(path+'accept',peer,{...consent,bundleVersion:1,apps:apps.slice(0,1)},400);
  assert.equal((await post(path+'read',host,{})).rule,null);
  const accepted=await post(path+'accept',peer,{...consent,bundleVersion:1});
  assert.deepEqual(accepted.rule.items.map(x=>x.kind),['apps','apps','device','night']);
  assert.deepEqual(accepted.rule.items[1].apps,[apps[1]]);
  assert.equal(accepted.rule.items[2].until-accepted.rule.since,7*86400000);
  assert.deepEqual((await post(path+'read',host,{})).rule,accepted.rule);
  assert.deepEqual((await post(path+'accept',peer,{...consent,bundleVersion:1})).rule,accepted.rule);
}
const connected=id(), pass=id();
await post('/'+connected+'/create',owner,{...template,invite:pass,plan:{kind:'connect',days:1}});
assert.equal((await post('/'+connected+'/accept',guest,{invite:pass,confirmPlan:true})).rule,null);
await post('/'+connected+'/catalog',guest,{apps:terms.apps});
const proposed=(await post('/'+connected+'/propose',owner,{kind:'block',days:1,minutes:15,note:'',ids:[terms.apps[0].id]})).rule;
assert.equal(proposed.state,'pending');
const fixed=(await post('/'+connected+'/decide',guest,{id:proposed.id,accept:true})).rule;
assert.equal(fixed.until-fixed.since,15*60000);
await call('create',owner,{invite,text:'Прогулка'});await call('create',owner,{invite,text:'Прогулка'});assert.equal((await call('preview',invite)).task,'Прогулка');await call('send',owner,{id:id(),text:'рано'},400);
await call('accept',guest,{invite});await call('accept',guest,{invite});await call('read',id(),{},403);
let m={id:id(),text:'Принято'};await call('send',guest,m);await call('send',guest,m);let log=(await call('send',owner,{id:id(),text:'Отлично'})).messages;assert.deepEqual(log.map(m=>m.owner),[false,true]);
await call('catalog',guest,{apps:[{id:'qa.demo',name:'Demo',group:'Игры'}]});
let rule=(await call('propose',owner,{kind:'apps',ids:['qa.demo'],minutes:20,days:1,note:''})).rule;
await call('decide',owner,{id:rule.id,accept:true},409);await call('decide',guest,{id:rule.id,accept:false});
rule=(await call('propose',owner,{kind:'apps',minutes:30,ids:['qa.demo'],days:1,note:''})).rule;await call('decide',guest,{id:rule.id,accept:true});
const x={rule:rule.id,id:id(),end:String(Date.now()+60000)};
await call('extraAsk',guest,{...x,end:'1'},409);await call('extraAsk',owner,x,403);await call('extraAsk',guest,x);await call('extraAsk',guest,x);
await call('extraDecide',guest,{...x,choice:'approved'},403);
await call('extraDecide',owner,{...x,choice:'approved'});await call('extraDecide',owner,{...x,choice:'approved'});
await call('extraAck',guest,x);await call('extraAck',guest,x);
await call('extraAsk',guest,{...x,id:id()},409);
await stop();await start();let state=await call('read',guest);assert.equal(state.rule.state,'accepted');assert.deepEqual(state.messages,log);assert.equal(state.rule.extra.state,'applied');assert.equal(state.rule.minutes,30);await call('send',guest,null,400);
const mediaRoom=id(),mediaInvite=id(),path='/'+mediaRoom+'/';
const file={mime:'image/png',bytes:pngBytes};
await post(path+'create',owner,{...template,invite:mediaInvite,plan:{kind:'device',days:1,minutes:60},file});
await post(path+'media',mediaInvite,{id:mediaRoom},403);
const joined=await post(path+'accept',guest,{invite:mediaInvite,confirmPlan:true});
assert.equal(joined.rule.minutes,60);assert.equal(joined.messages[0].attachment.mime,file.mime);
assert.deepEqual(await post(path+'media',guest,{id:mediaRoom}),file);
const video={mime:'video/mp4',bytes:mp4Bytes}, mid=id();
await post(path+'send',guest,{text:'Клип',file:video,id:mid});
assert.deepEqual(await post(path+'media',owner,{id:mid}),video);
assert.equal((await post(path+'send',guest,{text:'Клип',file:video,id:mid})).messages.length,2);
await post(path+'send',owner,{id:id(),text:'bad',file:{mime:'text/html',bytes:file.bytes}},413);
await post(path+'media',id(),{id:mid},403);
// Содержимое должно соответствовать заявленному типу: «hello» под видом PNG отклоняется.
await post(path+'send',owner,{id:id(),text:'fake',file:{mime:'image/png',bytes:'aGVsbG8='}},413);
// PNG, объявленный как MP4, тоже отклоняется.
await post(path+'send',owner,{id:id(),text:'fake',file:{mime:'video/mp4',bytes:pngBytes}},413);
// author без plan теперь проверяется: объект и слишком длинная строка не принимаются.
await post('/'+id()+'/create',owner,{text:'x',invite:id(),author:{a:1}},400);
await post('/'+id()+'/create',owner,{text:'x',invite:id(),author:'я'.repeat(51)},400);
await post('/'+id()+'/create',owner,{text:'без имени',invite:id()});
// Заголовки безопасности.
const h=await fetch(base+'/healthz');count++;
assert.equal(h.headers.get('x-content-type-options'),'nosniff');
assert.match(h.headers.get('content-security-policy'),/default-src 'none'/);
console.log(count+' HTTP checks passed, SQLite restart verified');
}finally{await stop()}

// ---------------------------------------------------------------------------
// Ограничения частоты, квоты вложений и уборка комнат. Отдельный экземпляр
// сервера с малыми лимитами, чтобы проверить их за секунды.
// ---------------------------------------------------------------------------
const limitsDb=mkdtempSync(join(tmpdir(),'conmi-limits-'))+'/qa.db',limitsPort=19874,limitsBase='http://127.0.0.1:'+limitsPort;
const limited=spawn(process.execPath,[fileURLToPath(new URL('../chat-server/server.mjs',import.meta.url))],{env:{...process.env,PORT:String(limitsPort),CHAT_DB:limitsDb,
  LIMIT_CREATE_PER_HOUR:'3',LIMIT_RESOLVE_PER_10MIN:'2',ROOM_MEDIA_MIB:String(40/1048576),UPLOAD_MIB_PER_DAY:String(60/1048576),
  ROOM_PENDING_DAYS:String(1/86400),CLEANUP_INTERVAL_MS:'300'}});
try{
  for(let i=0;i<100;i++){try{await fetch(limitsBase+'/healthz');break}catch{await sleep(25)}}
  let checks=0;
  const send=async(path,token,data,status,ip)=>{
    const headers={Authorization:'Bearer '+token};if(ip)headers['X-Forwarded-For']=ip;
    const r=await fetch(limitsBase+path,{method:'POST',headers,body:JSON.stringify(data)});
    assert.equal(r.status,status,path+' '+JSON.stringify(data).slice(0,40));checks++;return r;
  };
  // resolve: 2 запроса за 10 минут с одного адреса, третий получает 429.
  await send('/invites/resolve','',{code:'CN-AAAA-AAAA-AAAA'},404,'203.0.113.1');
  await send('/invites/resolve','',{code:'CN-AAAA-AAAA-AAAA'},404,'203.0.113.1');
  const limitedReply=await send('/invites/resolve','',{code:'CN-AAAA-AAAA-AAAA'},429,'203.0.113.1');
  assert.ok(limitedReply.headers.get('retry-after'));
  // Другой адрес считается отдельно. Используется последний элемент X-Forwarded-For
  // (его добавляет Caddy): подставленный клиентом левый элемент не помогает.
  await send('/invites/resolve','',{code:'CN-AAAA-AAAA-AAAA'},404,'203.0.113.2');
  await send('/invites/resolve','',{code:'CN-AAAA-AAAA-AAAA'},429,'203.0.113.9, 203.0.113.1');
  // IPv6 считается по сети /64: соседний адрес из той же сети делит лимит.
  await send('/invites/resolve','',{code:'CN-AAAA-AAAA-AAAA'},404,'2001:db8:1:2::1');
  await send('/invites/resolve','',{code:'CN-AAAA-AAAA-AAAA'},404,'2001:db8:1:2::ffff');
  await send('/invites/resolve','',{code:'CN-AAAA-AAAA-AAAA'},429,'2001:db8:1:2:aaaa::1');
  // Вложения в одной комнате ограничены (здесь 40 байт): второй файл не помещается.
  const ownerT=id(),roomA=id(),inviteA=id(),guestT=id();
  const png={mime:'image/png',bytes:pngBytes};   // 20 байт
  await send('/'+roomA+'/create',ownerT,{text:'квоты',invite:inviteA,author:'Аня',file:png},200,'198.51.100.1');
  await send('/'+roomA+'/accept',guestT,{invite:inviteA},200,'198.51.100.1');
  await send('/'+roomA+'/send',guestT,{text:'1',id:id(),file:png},200,'198.51.100.1');
  await send('/'+roomA+'/send',guestT,{text:'2',id:id(),file:png},413,'198.51.100.1');
  // Суточная квота адреса (здесь 60 байт): после 40 загруженных байт ещё 20 проходят, дальше 429.
  await send('/'+id()+'/create',ownerT,{text:'q',invite:id(),author:'Аня',file:png},200,'198.51.100.1');
  await send('/'+id()+'/create',ownerT,{text:'q',invite:id(),author:'Аня',file:png},429,'198.51.100.1');
  // create: 3 в час с адреса (три уже потрачены выше), четвёртый получает 429.
  await send('/'+id()+'/create',ownerT,{text:'q',invite:id(),author:'Аня'},429,'198.51.100.1');
  // Уборка: непринятое приглашение старше срока (здесь 1 секунда) удаляется вместе с кодом.
  const stale=id(),staleInvite=id();
  const created=await (await send('/'+stale+'/create',ownerT,{text:'старое',invite:staleInvite,author:'Аня'},200,'198.51.100.7')).json();
  await sleep(1600);
  await send('/invites/resolve','',{code:created.code},404,'198.51.100.8');
  await send('/'+stale+'/read',ownerT,{},404,'198.51.100.8');
  // Принятая комната с недавней активностью остаётся.
  await send('/'+roomA+'/read',guestT,{},200,'198.51.100.8');
  console.log(checks+' limit, quota and cleanup checks passed');
}finally{let wait=once(limited,'exit');limited.kill();await wait}
