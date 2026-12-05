
import {rules, validBundle, acceptBundle} from './rules.mjs';
import {randomBytes, randomUUID} from 'node:crypto';
import http from 'node:http';
import {DatabaseSync} from 'node:sqlite';

// ---------------------------------------------------------------------------
// Настройки защиты. Каждое значение можно переопределить переменной окружения,
// не меняя код. Тесты используют это, чтобы проверить ограничения на малых
// числах.
// ---------------------------------------------------------------------------
const setting=(name,fallback)=>{const v=Number(process.env[name]);return Number.isFinite(v)&&v>0?v:fallback;};
const MINUTE=60_000,HOUR=60*MINUTE,DAY=24*HOUR,MiB=1024*1024;
const LIMITS={
  // Общий лимит запросов с одного адреса. Открытый чат опрашивает сервер раз
  // в 5 секунд (12 запросов в минуту), экран заданий — раз в 10 секунд, так что
  // 300 в минуту хватит нескольким телефонам за одним NAT.
  general:{count:setting('LIMIT_GENERAL_PER_MIN',300),window:MINUTE},
  // Создание комнат. Раньше его ничто не ограничивало, и скрипт мог создавать
  // комнаты с вложениями без остановки.
  create:{count:setting('LIMIT_CREATE_PER_HOUR',20),window:HOUR},
  // Обмен кода CN-… на приглашение. Перебор 60-битного кода и так нереален,
  // но лимит не даёт даже пытаться и снижает нагрузку.
  resolve:{count:setting('LIMIT_RESOLVE_PER_10MIN',30),window:10*MINUTE},
  // Отправка сообщений.
  send:{count:setting('LIMIT_SEND_PER_MIN',60),window:MINUTE},
};
// Объём вложений, который один адрес может загрузить за сутки.
const UPLOAD_BYTES_PER_DAY=setting('UPLOAD_MIB_PER_DAY',40)*MiB;
// Предел вложений в одной комнате. Раньше был только общий предел на весь
// сервер, и одна комната могла занять его целиком.
const ROOM_MEDIA_BYTES=setting('ROOM_MEDIA_MIB',32)*MiB;
// Общий предел хранилища вложений (как и раньше, 256 МиБ).
const TOTAL_MEDIA_BYTES=setting('TOTAL_MEDIA_MIB',256)*MiB;
// Срок жизни комнат. Раньше комнаты и их вложения не удалялись никогда,
// и место на диске только росло.
const PENDING_ROOM_TTL=setting('ROOM_PENDING_DAYS',7)*DAY;   // приглашение не приняли или отклонили
const IDLE_ROOM_TTL=setting('ROOM_IDLE_DAYS',180)*DAY;       // принятая комната без активности и без действующего правила

const db=new DatabaseSync(process.env.CHAT_DB || 'chat.sqlite');
db.exec('PRAGMA journal_mode=WAL; CREATE TABLE IF NOT EXISTS rooms(id TEXT PRIMARY KEY, data TEXT NOT NULL)');
const read=db.prepare('SELECT data FROM rooms WHERE id=?');
const save=db.prepare('INSERT OR REPLACE INTO rooms VALUES(?,?)');
// Любое сохранение комнаты отмечает время последней активности. По нему
// cleanup() решает, какие заброшенные комнаты удалить.
function store(id,r){r.touched=Date.now();save.run(id,JSON.stringify(r));}
const uuid=/^[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}$/;
// Codes are bearer invitations. Only unresolved invitations can be exchanged.
db.exec('CREATE TABLE IF NOT EXISTS invites(code TEXT PRIMARY KEY, room TEXT UNIQUE NOT NULL)');
const lookup=db.prepare('SELECT room FROM invites WHERE code=?');
const forRoom=db.prepare('SELECT code FROM invites WHERE room=?');
function issue(id){
  const saved=forRoom.get(id);
  if(saved)return saved.code;
  const alphabet='23456789ABCDEFGHJKLMNPQRSTUVWXYZ';
  for(;;){
    const raw=Array.from(randomBytes(12),byte=>alphabet[byte&31]).join('');
    const code='CN-'+raw.match(/.{4}/g).join('-');
    if(db.prepare('INSERT OR IGNORE INTO invites VALUES (?,?)').run(code,id).changes)return code;
  }
}
const groups=['Мессенджеры','Соцсети','Видео','Игры','Браузеры','Другие'];
function validPlan(p){
  if(p?.kind==='bundle')return validBundle(p);
  if(!p || !Number.isInteger(p.days)||p.days<1||p.days>30)return false;
  if(['apps','block'].includes(p.kind))return groups.includes(p.group)&&Number.isInteger(p.minutes)&&p.minutes>=15&&p.minutes<=840&&p.minutes%15===0;
  if(p.kind==='device')return Number.isInteger(p.minutes)&&p.minutes>=15&&p.minutes<=840&&p.minutes%15===0;
  if(['text','connect'].includes(p.kind))return true;
  return ['internet','night'].includes(p.kind)&&[p.start,p.end].every(t=>typeof t==='string'&&/^([01][0-9]|2[0-3]):[0-5][0-9]$/.test(t))&&p.start!==p.end;
}
// Имя автора или получателя: непустая строка до 50 символов. Раньше без plan
// поле author не проверялось вовсе. В комнату можно было записать строку до
// ~4 МБ или даже объект, который потом получал каждый участник.
const validName=v=>typeof v==='string'&&v.trim().length>0&&v.length<=50;

// ---------------------------------------------------------------------------
// Вложения
// ---------------------------------------------------------------------------
db.exec('CREATE TABLE IF NOT EXISTS media(room TEXT,id TEXT,mime TEXT,content BLOB,PRIMARY KEY(room,id))');
const mediaTypes=['image/jpeg','image/png','image/webp','video/mp4'];
// Проверка содержимого по «магическим» байтам. Раньше сервер верил полю mime
// от клиента, и под видом image/png можно было сохранить что угодно: HTML,
// исполняемый файл, специально испорченный файл для атаки на декодер Android.
// Теперь начало файла обязано соответствовать заявленному формату.
const signatures={
  'image/jpeg':b=>b.length>3&&b[0]===0xff&&b[1]===0xd8&&b[2]===0xff,
  'image/png':b=>b.length>8&&b.subarray(0,8).equals(Buffer.from([0x89,0x50,0x4e,0x47,0x0d,0x0a,0x1a,0x0a])),
  'image/webp':b=>b.length>12&&b.toString('latin1',0,4)==='RIFF'&&b.toString('latin1',8,12)==='WEBP',
  // MP4 (ISO BMFF): первый бокс — ftyp, его тип лежит в байтах 4–7.
  'video/mp4':b=>b.length>12&&b.toString('latin1',4,8)==='ftyp',
};
const mediaSize=db.prepare('SELECT length(content) AS n FROM media WHERE room=? AND id=?');
const roomMediaSize=db.prepare('SELECT coalesce(sum(length(content)),0) AS n FROM media WHERE room=?');
const totalMediaSize=db.prepare('SELECT coalesce(sum(length(content)),0) AS n FROM media');
// Общий объём вложений держим в памяти. Раньше при каждой загрузке выполнялся
// SUM по всей таблице, и чем больше файлов, тем дороже каждый запрос. Это
// удобный рычаг для нагрузки. Значение сверяется с базой при старте и при
// каждой уборке.
let mediaTotal=totalMediaSize.get().n;
// Ошибка превышения лимита: обработчик переводит её в HTTP 429.
class LimitError extends Error {}
function attachment(id,key,data,client){
  if(!data)return null;
  if(!mediaTypes.includes(data.mime)||typeof data.bytes!=='string'||data.bytes.length>4194304)throw new RangeError();
  const bytes=Buffer.from(data.bytes,'base64');
  if(!bytes.length||bytes.length>3145728||bytes.toString('base64')!==data.bytes)throw new RangeError();
  if(!signatures[data.mime](bytes))throw new RangeError();
  // При повторной отправке с тем же id старый файл заменяется, его размер не считаем дважды.
  const old=mediaSize.get(id,key)?.n||0;
  if(roomMediaSize.get(id).n-old+bytes.length>ROOM_MEDIA_BYTES)throw new RangeError();
  if(mediaTotal-old+bytes.length>TOTAL_MEDIA_BYTES)throw new RangeError();
  // Суточная квота адреса проверяется последней, чтобы отклонённый файл её не тратил.
  if(!uploads.take(client,bytes.length))throw new LimitError();
  db.prepare('INSERT OR REPLACE INTO media VALUES(?,?,?,?)').run(id,key,data.mime,bytes);
  mediaTotal+=bytes.length-old;
  return {id:key,mime:data.mime};
}
function dropRoomMedia(id){mediaTotal-=roomMediaSize.get(id).n;db.prepare('DELETE FROM media WHERE room=?').run(id);}
function dropMedia(id,key){mediaTotal-=mediaSize.get(id,key)?.n||0;db.prepare('DELETE FROM media WHERE room=? AND id=?').run(id,key);}

// ---------------------------------------------------------------------------
// Ограничение частоты запросов (token bucket)
// ---------------------------------------------------------------------------
// Раньше ограничений не было. Примерно 86 запросов create с вложением по 3 МБ
// исчерпывали общий лимит в 256 МиБ, и вложения переставали работать у всех.
// У каждого адреса есть «ведро» на capacity жетонов, которое равномерно
// пополняется за window миллисекунд. Запрос тратит жетоны; когда их нет,
// сервер отвечает 429. Состояние хранится в памяти процесса: сервер один, а
// после перезапуска лимиты просто начинаются заново.
const MAX_TRACKED=100_000;
class Limiter{
  constructor(capacity,window){this.capacity=capacity;this.rate=capacity/window;this.buckets=new Map();}
  take(key,cost=1,now=Date.now()){
    let b=this.buckets.get(key);
    if(!b){
      if(this.buckets.size>=MAX_TRACKED)this.prune(now);
      b={tokens:this.capacity,at:now};this.buckets.set(key,b);
    }
    b.tokens=Math.min(this.capacity,b.tokens+(now-b.at)*this.rate);b.at=now;
    if(b.tokens<cost)return false;
    b.tokens-=cost;return true;
  }
  // Удаляем полностью восстановившиеся вёдра, чтобы память не росла бесконечно.
  // Если после этого записей всё ещё слишком много (атака с огромного числа
  // адресов), сбрасываем таблицу: это лучше, чем падение процесса из-за нехватки памяти.
  prune(now=Date.now()){
    for(const [k,b] of this.buckets)if(b.tokens+(now-b.at)*this.rate>=this.capacity)this.buckets.delete(k);
    if(this.buckets.size>=MAX_TRACKED)this.buckets.clear();
  }
}
const limiters=Object.fromEntries(Object.entries(LIMITS).map(([k,v])=>[k,new Limiter(v.count,v.window)]));
const uploads=new Limiter(UPLOAD_BYTES_PER_DAY,DAY);
setInterval(()=>{for(const l of [...Object.values(limiters),uploads])l.prune();},10*MINUTE).unref();

// Адрес клиента для лимитов. Сервер слушает только 127.0.0.1, и снаружи
// запросы приходят через Caddy. Поэтому адрес сокета всегда локальный, а
// настоящий адрес клиента Caddy пишет в X-Forwarded-For. Берём ПОСЛЕДНИЙ элемент
// списка: его добавил наш Caddy, а всё левее мог подставить сам клиент.
// Заголовку верим только для запросов с loopback, то есть от нашего Caddy.
function clientKey(req){
  let ip=req.socket.remoteAddress||'';
  const loopback=ip==='127.0.0.1'||ip==='::1'||ip==='::ffff:127.0.0.1';
  const forwarded=req.headers['x-forwarded-for'];
  if(loopback&&typeof forwarded==='string'&&forwarded.trim())ip=forwarded.split(',').pop().trim();
  ip=ip.replace(/%.*$/,'');                                // зона IPv6 (fe80::1%eth0)
  const mapped=ip.match(/^::ffff:(\d+\.\d+\.\d+\.\d+)$/i);  // IPv4, записанный как IPv6
  if(mapped)return mapped[1];
  if(!ip.includes(':'))return ip;
  // У одного абонента IPv6 обычно целая сеть /64, то есть миллиарды адресов.
  // Лимит по отдельному адресу легко обойти, поэтому считаем по префиксу /64.
  const [head,tail='']=ip.split('::');
  const h=head?head.split(':'):[],t=tail?tail.split(':'):[];
  const parts=ip.includes('::')?[...h,...Array(Math.max(0,8-h.length-t.length)).fill('0'),...t]:h;
  return parts.slice(0,4).map(p=>(parseInt(p,16)||0).toString(16)).join(':')+'::/64';
}

// ---------------------------------------------------------------------------
// Уборка заброшенных комнат
// ---------------------------------------------------------------------------
const allRooms=db.prepare('SELECT id,data FROM rooms');
function removeRoom(id){
  db.exec('BEGIN');
  try{
    dropRoomMedia(id);
    db.prepare('DELETE FROM invites WHERE room=?').run(id);
    db.prepare("UPDATE applications SET state='archived',room=NULL WHERE room=?").run(id);
    db.prepare('DELETE FROM rooms WHERE id=?').run(id);
    db.exec('COMMIT');
  }catch(e){db.exec('ROLLBACK');mediaTotal=totalMediaSize.get().n;throw e;}
}
function cleanup(now=Date.now()){
  for(const {id,data} of allRooms.all()){
    let r;try{r=JSON.parse(data);}catch{continue;}
    // Комнаты, созданные до этой версии, не знают даты создания. Даём им
    // полный срок с текущего момента, а не удаляем сразу.
    if(!r.created){r.created=now;store(id,r);continue;}
    const accepted=!!r.guest, ruleActive=!!(r.rule&&r.rule.until>now);
    const expiredInvite=!accepted&&now-r.created>PENDING_ROOM_TTL;
    const abandoned=accepted&&!ruleActive&&now-(r.touched||r.created)>IDLE_ROOM_TTL;
    if(expiredInvite||abandoned)removeRoom(id);
  }
  mediaTotal=totalMediaSize.get().n;
}

// A reusable code identifies immutable terms, never a room credential.
db.exec(`
  BEGIN IMMEDIATE;
  CREATE TABLE IF NOT EXISTS recruitment (
    id TEXT PRIMARY KEY, code TEXT NOT NULL UNIQUE, owner TEXT NOT NULL,
    title TEXT NOT NULL, author TEXT NOT NULL, task TEXT NOT NULL, plan TEXT NOT NULL,
    enabled INTEGER NOT NULL DEFAULT 1
  );
  CREATE INDEX IF NOT EXISTS recruitment_owner ON recruitment(owner);
  CREATE TABLE IF NOT EXISTS applications (
    id TEXT PRIMARY KEY, recruitment TEXT NOT NULL REFERENCES recruitment(id),
    guest TEXT NOT NULL, name TEXT NOT NULL, state TEXT NOT NULL DEFAULT 'pending',
    room TEXT UNIQUE, UNIQUE(recruitment,guest)
  );
  CREATE INDEX IF NOT EXISTS applications_queue ON applications(recruitment,state);
  COMMIT;
`);
const occupied=db.prepare(`SELECT
  (SELECT count(*) FROM rooms WHERE json_extract(data,'$.owner')=? AND json_extract(data,'$.guest') IS NOT NULL)
  + (SELECT count(*) FROM applications a JOIN recruitment r ON r.id=a.recruitment
     WHERE r.owner=? AND a.state='approved') AS n`);
const ownedCodes=db.prepare('SELECT id,code,title,enabled FROM recruitment WHERE owner=? ORDER BY rowid DESC');
const findCode=db.prepare('SELECT * FROM recruitment WHERE code=?');
const findApplication=db.prepare('SELECT * FROM applications WHERE recruitment=? AND guest=?');
const roster=db.prepare('SELECT id,name,state,room FROM applications WHERE recruitment=? ORDER BY rowid');
const enrollmentActions=['create','list','detail','disable','resolve','apply','status','approve','reject','confirm'];
function enrollment(action,token,b){
  const fail=(status,error)=>[status,{error}];
  const ok=value=>[200,value];
  if(!uuid.test(token))return fail(403,'auth');
  if(action==='list')return ok({codes:ownedCodes.all(token)});
  if(action==='create'){
    if(typeof b.id!=='string'||!uuid.test(b.id)||!validName(b.title)||!validName(b.author)||typeof b.text!=='string'||
       b.text.length>1000||!validPlan(b.plan)||b.file!=null)return fail(400,'terms');
    const prior=db.prepare('SELECT * FROM recruitment WHERE id=?').get(b.id);
    const plan=JSON.stringify(b.plan);
    if(prior){
      if(prior.owner!==token||prior.title!==b.title||prior.author!==b.author||prior.task!==b.text||prior.plan!==plan)return fail(409,'conflict');
      return ok({code:prior.code});
    }
    const code='CM-'+randomBytes(12).toString('hex').toUpperCase();
    db.prepare('INSERT INTO recruitment(id,code,owner,title,author,task,plan) VALUES(?,?,?,?,?,?,?)')
      .run(b.id,code,token,b.title,b.author,b.text,plan);
    return ok({code});
  }
  const r=typeof b.code==='string' && findCode.get(b.code.toUpperCase());
  if(!r)return fail(404,'code');
  const terms={author:r.author,text:r.task,plan:JSON.parse(r.plan)};
  if(['detail','disable','approve','reject'].includes(action)){
    if(r.owner!==token)return fail(403,'owner');
    if(action==='detail')return ok({title:r.title,enabled:!!r.enabled,...terms,applications:roster.all(r.id)});
    if(action==='disable'){
      db.prepare('UPDATE recruitment SET enabled=0 WHERE id=?').run(r.id);
      return ok({enabled:false});
    }
    if(typeof b.application!=='string'||!uuid.test(b.application))return fail(400,'application');
    const a=db.prepare('SELECT id,state FROM applications WHERE id=? AND recruitment=?').get(b.application,r.id);
    if(!a)return fail(404,'application');
    const next=action==='approve'?'approved':'rejected';
    if(a.state===next || (action==='approve' && a.state==='active'))return ok({state:a.state});
    if(a.state!=='pending' && !(action==='reject' && a.state==='approved'))return fail(409,'decision');
    if(action==='approve' && occupied.get(token,token).n>=10)return fail(409,'capacity');
    db.prepare('UPDATE applications SET state=? WHERE id=?').run(next,a.id);
    return ok({state:next});
  }
  if(r.owner===token)return fail(403,'self');
  let a=findApplication.get(r.id,token);
  if(!r.enabled && !a)return fail(410,'disabled');
  if(action==='resolve')return ok(terms);
  if(action==='apply' && (!a || a.state==='archived')){
    if(!r.enabled)return fail(410,'disabled');
    if(!validName(b.name))return fail(400,'name');
    // A fresh ID and queue position prevent stale decisions from approving a new application.
    if(a)db.prepare("DELETE FROM applications WHERE id=? AND state='archived'").run(a.id);
    db.prepare('INSERT INTO applications(id,recruitment,guest,name) VALUES(?,?,?,?)')
      .run(randomUUID(),r.id,token,b.name.trim());
    a=findApplication.get(r.id,token);
  }
  if(!a)return fail(404,'application');
  if(action==='confirm' && a.state!=='active'){
    if(a.state!=='approved')return fail(409,'approval');
    const room=randomUUID();
    const data={owner:r.owner,guest:token,guestName:a.name,task:r.task,author:r.author,plan:terms.plan,messages:[],created:Date.now()};
    const error=confirmTerms(data,b);
    if(error)return fail(error,'terms');
    store(room,data);
    db.prepare("UPDATE applications SET state='active',room=? WHERE id=?").run(room,a.id);
    return ok({state:'active',room});
  }
  return ok({state:a.state,room:a.room,...terms});
}

function confirmTerms(r,body){
  if(body.confirmPlan!==true)return 409;
  const p=r.plan, now=Date.now();
  if(p.kind==='bundle'){
    if(body.bundleVersion!==1)return 409;
    const bundle=acceptBundle(p,body,r.task,now);
    if(!bundle)return 400;
    if(bundle.items.length)r.rule=bundle;
  }else{
    const duration=p.kind==='block'?p.minutes*60000:p.days*86400000;
    const rule={kind:p.kind,days:p.days,id:randomUUID(),note:r.task,state:'accepted',since:now,until:now+duration};
    if(['night','internet'].includes(p.kind))Object.assign(rule,{start:p.start,end:p.end});
    if(['apps','block'].includes(p.kind)){
      rule.minutes=p.minutes;
      const apps=body.apps;
      if(!Array.isArray(apps)||!apps.length||apps.length>500||apps.some(a=>!a||a.group!==p.group||!/^[a-zA-Z0-9_.]{1,180}$/.test(a.id)||typeof a.name!=='string'||!a.name||a.name.length>100)||new Set(apps.map(a=>a.id)).size!==apps.length)return 400;
      rule.apps=apps.map(({id,name,group})=>({id,name,group}));
    }
    if(p.kind==='device')rule.minutes=p.minutes;
    if(p.kind!=='connect')r.rule=rule;
  }
  return 0;
}
const preview=r=>({task:r.task,author:r.author||'',plan:r.plan||null,attachment:r.attachment||null});
function handle(id,action,token,body,reply,client){
  if (!uuid.test(token)) return reply({},403);
  const row=read.get(id);
  let r=row && JSON.parse(row.data);
  const text=typeof body?.text==='string'?body.text.trim():'';
  if(action==='create'){
    if(r && r.invite && r.owner===token && r.task===text && r.invite===body.invite && JSON.stringify(r.plan)===JSON.stringify(body.plan) && r.author===body.author)return reply({code:issue(id)});
    if(r || !text || text.length>1000 || !uuid.test(body.invite))return reply({},409);
    // author проверяем всегда, если он передан. Если есть plan, author обязателен (как и раньше).
    if(body.author!==undefined&&!validName(body.author))return reply({},400);
    if(body.plan!==undefined && (!validPlan(body.plan)||!validName(body.author)))return reply({},400);
    const file=attachment(id,id,body.file,client);
    const now=Date.now();
    store(id,{attachment:file,owner:token,invite:body.invite,task:text,author:body.author,plan:body.plan,messages:[],created:now});
    return reply({code:issue(id)});
  }
  if(!r)return reply({},404);
  if(action==='preview' && !r.guest && r.invite && token===r.invite)return reply(preview(r));
  if(action==='revoke'){
    if(token!==r.owner)return reply({},403);
    if(!r.invite || r.guest || r.declined)return reply({},409);
    removeRoom(id);
    return reply({revoked:true});
  }
  if(action==='decline'){
    if(!r.invite || token!==r.invite || r.guest)return reply({},403);
    dropRoomMedia(id);delete r.attachment;delete r.invite;r.declined=true;store(id,r);
    db.prepare('DELETE FROM invites WHERE room=?').run(id);return reply({});
  }
  if(action==='accept' && token===r.owner)return reply({},403);
  if(action==='accept' && !r.guest && r.invite && body?.invite===r.invite && token!==r.owner && token!==r.invite){
    if(db.prepare('SELECT 1 FROM recruitment WHERE owner=? LIMIT 1').get(r.owner) && occupied.get(r.owner,r.owner).n>=10)return reply({error:'capacity'},409);
    if(r.plan){
      const error=confirmTerms(r,body);
      if(error)return reply(error===409?{error:'upgrade'}:{},error);
      if(r.attachment)r.messages.push({id,owner:true,text:r.task,attachment:r.attachment});
    }
    r.guestName=String(body.name||'').trim().slice(0,50);
    r.guest=token;delete r.invite;db.prepare('DELETE FROM invites WHERE room=?').run(id);store(id,r);
  }
  if(token!==r.owner && token!==r.guest)return reply({},403);
  if(action==='media'){
    if(!uuid.test(body.id))return reply({},400);
    const file=db.prepare('SELECT mime,content FROM media WHERE room=? AND id=?').get(id,body.id);
    return file?reply({mime:file.mime,bytes:Buffer.from(file.content).toString('base64')}):reply({},404);
  }
  if(action==='rename'){
    if(token!==r.owner || !validName(body.name))return reply({},400);
    r.author=body.name.trim();store(id,r);
  }
  if(action==='meta')return reply({name:token===r.owner?r.guestName:r.author,accepted:!!r.guest,declined:!!r.declined});
  if(['catalog','propose','decide'].includes(action)){
    const code=rules(r,action,body,token===r.owner); if(code!==200)return reply({},code);
    store(id,r);
  }
  if(['extraAsk','extraDecide','extraAck'].includes(action)){
    const rule=r.rule, now=Date.now(), owner=token===r.owner;
    if(!rule || rule.id!==body.rule || rule.kind!=='apps' || rule.state!=='accepted' || rule.until<=now)return reply({},409);
    const x=rule.extra;
    if(action==='extraAsk'){
      if(owner || !uuid.test(body.id))return reply({},403);
      const end=Number(body.end);
      if(!Number.isSafeInteger(end)||end<=now||end>now+26*3600000)return reply({},409);
      if(!x || x.end<=now)rule.extra={id:body.id,end:Math.min(end,rule.until),state:'pending'};
      else if(x.id!==body.id)return reply({},409);
    }else{
      if(!x || x.id!==body.id || x.end<=now)return reply({},409);
      if(action==='extraDecide'){
        if(!owner || !['approved','declined'].includes(body.choice))return reply({},403);
        if(x.state==='pending')x.state=body.choice;
        else if(x.state!==body.choice && !(body.choice==='approved'&&x.state==='applied'))return reply({},409);
      }else{
        if(owner || !['approved','applied'].includes(x.state))return reply({},403);
        x.state='applied';
      }
    }
    store(id,r);
  }
  if(action==='send'){
    if(!r.guest || !text || text.length>500 || !uuid.test(body.id))return reply({},400);
    if(!r.messages.some(m=>m.id===body.id)){
      const file=attachment(id,body.id,body.file,client);
      r.messages.push({id:body.id,text,owner:token===r.owner,...(file?{attachment:file}:{})});
      if(r.messages.length>32){const old=r.messages.shift();if(old.attachment)dropMedia(id,old.id);}
      store(id,r);
    }
  }
  return reply({...preview(r),guestName:r.guestName||'',declined:!!r.declined,code:r.invite&&token===r.owner?issue(id):undefined,accepted:!!r.guest,messages:r.messages,apps:r.apps||[],rule:r.rule||null});
}

// Заголовки безопасности для всех ответов. API отдаёт только JSON, но если
// ответ откроют в браузере напрямую, nosniff запрещает угадывать тип, а CSP
// запрещает выполнять в нём что-либо и встраивать его во фреймы.
const SECURITY_HEADERS={'Content-Type':'application/json; charset=utf-8','Cache-Control':'no-store','X-Content-Type-Options':'nosniff',
  'Content-Security-Policy':"default-src 'none'; frame-ancestors 'none'",'Referrer-Policy':'no-referrer'};
const ACTIONS=['create','revoke','media','preview','accept','decline','meta','rename','read','send','catalog','propose','decide','extraAsk','extraDecide','extraAck'];
const server=http.createServer(async(req,res)=>{
  const reply=(obj,status=200,extra={})=>{if(res.headersSent)return;res.writeHead(status,{...SECURITY_HEADERS,...extra});res.end(JSON.stringify(obj));};
  if(req.method==='GET' && req.url==='/healthz')return reply({service:'conmi-chat',version:'0.8',enrollment:1});
  const [,id,action,...rest]=req.url.split('/');
  const resolve=req.url==='/invites/resolve';
  const multi=id==='enrollment' && !rest.length && enrollmentActions.includes(action);
  if(req.method!=='POST' || (!resolve && !multi && (rest.length || !uuid.test(id) || !ACTIONS.includes(action))))return reply({},404);
  // Лимиты проверяем ДО чтения тела: иначе каждый лишний запрос заставлял бы
  // сервер принимать и разбирать до 4 МБ.
  const client=clientKey(req);
  const kind=resolve || (multi && action==='apply')?'resolve':action;
  if(!limiters.general.take(client)||(limiters[kind]&&!limiters[kind].take(client)))return reply({error:'rate'},429,{'Retry-After':'60'});
  try{
    const chunks=[];let size=0;
    for await(const chunk of req){size+=chunk.length;if(size>(multi?(action==="confirm"?131072:8192):((action==="catalog"||action==="accept")?131072:["send","create"].includes(action)?4220000:8192)))return reply({},413);chunks.push(chunk);}
    let data;try{data=JSON.parse(Buffer.concat(chunks).toString());}catch{return reply({},400);}
    if(!data || typeof data!=='object' || Array.isArray(data))return reply({},400);
    if(multi){
      db.exec('BEGIN IMMEDIATE');
      try{
        const [status,result]=enrollment(action,req.headers.authorization?.match(/^Bearer (.+)$/)?.[1],data);
        db.exec(status===200?'COMMIT':'ROLLBACK');
        return reply(result,status);
      }catch(e){if(db.isTransaction)db.exec('ROLLBACK');throw e;}
    }
    if(resolve){
      const match=typeof data.code==='string' && lookup.get(data.code.toUpperCase());
      const row=match && read.get(match.room), r=row && JSON.parse(row.data);
      if(!r?.invite||r.guest)return reply({},404);
      return reply({...preview(r),room:match.room,invite:r.invite});
    }
    return handle(id,action,req.headers.authorization?.match(/^Bearer (.+)$/)?.[1],data,reply,client);
  }catch(e){
    if(e instanceof LimitError)return reply({error:'rate'},429,{'Retry-After':'3600'});
    if(e instanceof RangeError)return reply({},413);
    // Неожиданные ошибки пишем в лог (без тела запроса), чтобы их было видно в docker logs.
    console.error(new Date().toISOString(),action,e);
    return reply({},500);
  }
});
server.requestTimeout=15000;
// Заголовки запроса должны прийти за 10 с: защита от медленных соединений (slowloris).
server.headersTimeout=10000;
server.listen(Number(process.env.PORT || 8787),'127.0.0.1');
// Уборка раз в час, первая — через минуту после старта. Интервал можно
// уменьшить переменной CLEANUP_INTERVAL_MS (так делают тесты). unref() не
// держит процесс живым ради таймера.
const CLEANUP_INTERVAL=setting('CLEANUP_INTERVAL_MS',HOUR);
const runCleanup=()=>{try{cleanup();}catch(e){console.error('cleanup',e);}};
setTimeout(runCleanup,Math.min(MINUTE,CLEANUP_INTERVAL)).unref();
setInterval(runCleanup,CLEANUP_INTERVAL).unref();
