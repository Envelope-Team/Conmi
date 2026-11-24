import {rules} from './rules.mjs';
import {randomBytes, randomUUID} from 'node:crypto';
import http from 'node:http';
import {DatabaseSync} from 'node:sqlite';
const db=new DatabaseSync(process.env.CHAT_DB || 'chat.sqlite');
db.exec('PRAGMA journal_mode=WAL; CREATE TABLE IF NOT EXISTS rooms(id TEXT PRIMARY KEY, data TEXT NOT NULL)');
const read=db.prepare('SELECT data FROM rooms WHERE id=?');
const save=db.prepare('INSERT OR REPLACE INTO rooms VALUES(?,?)');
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
  if(!p || !Number.isInteger(p.days)||p.days<1||p.days>30)return false;
  if(['apps','block'].includes(p.kind))return groups.includes(p.group)&&Number.isInteger(p.minutes)&&p.minutes>=15&&p.minutes<=840&&p.minutes%15===0;
  if(p.kind==='device')return Number.isInteger(p.minutes)&&p.minutes>=15&&p.minutes<=840&&p.minutes%15===0;
  if(['text','connect'].includes(p.kind))return true;
  return ['internet','night'].includes(p.kind)&&[p.start,p.end].every(t=>typeof t==='string'&&/^([01][0-9]|2[0-3]):[0-5][0-9]$/.test(t))&&p.start!==p.end;
}
db.exec('CREATE TABLE IF NOT EXISTS media(room TEXT,id TEXT,mime TEXT,content BLOB,PRIMARY KEY(room,id))');
const mediaTypes=['image/jpeg','image/png','image/webp','video/mp4'];
function attachment(id,key,data){
  if(!data)return null;
  if(!mediaTypes.includes(data.mime)||typeof data.bytes!=='string'||data.bytes.length>4194304)throw new RangeError();
  const bytes=Buffer.from(data.bytes,'base64');
  if(!bytes.length||bytes.length>3145728||bytes.toString('base64')!==data.bytes)throw new RangeError();
  if(db.prepare('SELECT coalesce(sum(length(content)),0) AS n FROM media').get().n+bytes.length>268435456)throw new RangeError();
  db.prepare('INSERT OR REPLACE INTO media VALUES(?,?,?,?)').run(id,key,data.mime,bytes);
  return {id:key,mime:data.mime};
}
const preview=r=>({task:r.task,author:r.author||'',plan:r.plan||null,attachment:r.attachment||null});
function handle(id,action,token,body,reply){
  if (!uuid.test(token)) return reply({},403);
  const row=read.get(id);
  let r=row && JSON.parse(row.data);
  const text=typeof body?.text==='string'?body.text.trim():'';
  if(action==='create'){
    if(r && r.invite && r.owner===token && r.task===text && r.invite===body.invite && JSON.stringify(r.plan)===JSON.stringify(body.plan) && r.author===body.author)return reply({code:issue(id)});
    if(r || !text || text.length>1000 || !uuid.test(body.invite))return reply({},409);
    if(body.plan!==undefined && (!validPlan(body.plan)||typeof body.author!=='string'||!body.author.trim()||body.author.length>50))return reply({},400);
    const file=attachment(id,id,body.file);
    save.run(id,JSON.stringify({attachment:file,owner:token,invite:body.invite,task:text,author:body.author,plan:body.plan,messages:[]}));
    return reply({code:issue(id)});
  }
  if(!r)return reply({},404);
  if(action==='preview' && !r.guest && r.invite && token===r.invite)return reply(preview(r));
  if(action==='decline'){
    if(!r.invite || token!==r.invite || r.guest)return reply({},403);
    db.prepare('DELETE FROM media WHERE room=?').run(id);delete r.attachment;delete r.invite;r.declined=true;save.run(id,JSON.stringify(r));
    db.prepare('DELETE FROM invites WHERE room=?').run(id);return reply({});
  }
  if(action==='accept' && token===r.owner)return reply({},403);
  if(action==='accept' && !r.guest && r.invite && body?.invite===r.invite && token!==r.owner && token!==r.invite){
    if(r.plan){
      if(body.confirmPlan!==true)return reply({error:'upgrade'},409);
      const p=r.plan, now=Date.now();
      const duration=p.kind==='block'?p.minutes*60000:p.days*86400000;
      const rule={kind:p.kind,days:p.days,id:randomUUID(),note:r.task,state:'accepted',since:now,until:now+duration};
      if(['night','internet'].includes(p.kind))Object.assign(rule,{start:p.start,end:p.end});
      if(['apps','block'].includes(p.kind)){
        rule.minutes=p.minutes;
        const apps=body.apps;
        if(!Array.isArray(apps)||!apps.length||apps.length>500||apps.some(a=>!a||a.group!==p.group||!/^[a-zA-Z0-9_.]{1,180}$/.test(a.id)||typeof a.name!=='string'||!a.name||a.name.length>100)||new Set(apps.map(a=>a.id)).size!==apps.length)return reply({},400);
        rule.apps=apps.map(({id,name,group})=>({id,name,group}));
      }
      if(p.kind==='device')rule.minutes=p.minutes;
      if(p.kind!=='connect')r.rule=rule;
      if(r.attachment)r.messages.push({id,owner:true,text:r.task,attachment:r.attachment});
    }
    r.guestName=String(body.name||'').trim().slice(0,50);
    r.guest=token;delete r.invite;db.prepare('DELETE FROM invites WHERE room=?').run(id);save.run(id,JSON.stringify(r));
  }
  if(token!==r.owner && token!==r.guest)return reply({},403);
  if(action==='media'){
    if(!uuid.test(body.id))return reply({},400);
    const file=db.prepare('SELECT mime,content FROM media WHERE room=? AND id=?').get(id,body.id);
    return file?reply({mime:file.mime,bytes:Buffer.from(file.content).toString('base64')}):reply({},404);
  }
  if(action==='rename'){
    if(token!==r.owner || typeof body.name!=='string'||!body.name.trim()||body.name.length>50)return reply({},400);
    r.author=body.name.trim();save.run(id,JSON.stringify(r));
  }
  if(action==='meta')return reply({name:token===r.owner?r.guestName:r.author,accepted:!!r.guest,declined:!!r.declined});
  if(['catalog','propose','decide'].includes(action)){
    const code=rules(r,action,body,token===r.owner); if(code!==200)return reply({},code);
    save.run(id,JSON.stringify(r));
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
    save.run(id,JSON.stringify(r));
  }
  if(action==='send'){
    if(!r.guest || !text || text.length>500 || !uuid.test(body.id))return reply({},400);
    if(!r.messages.some(m=>m.id===body.id)){
      const file=attachment(id,body.id,body.file);
      r.messages.push({id:body.id,text,owner:token===r.owner,...(file?{attachment:file}:{})});
      if(r.messages.length>32){const old=r.messages.shift();if(old.attachment)db.prepare('DELETE FROM media WHERE room=? AND id=?').run(id,old.id);}
      save.run(id,JSON.stringify(r));
    }
  }
  return reply({...preview(r),guestName:r.guestName||'',declined:!!r.declined,code:r.invite&&token===r.owner?issue(id):undefined,accepted:!!r.guest,messages:r.messages,apps:r.apps||[],rule:r.rule||null});
}
const server=http.createServer(async(req,res)=>{
  const reply=(obj,status=200)=>{res.writeHead(status,{'Content-Type':'application/json','Cache-Control':'no-store'});res.end(JSON.stringify(obj));};
  if(req.method==='GET' && req.url==='/healthz')return reply({service:'conmi-chat',version:'0.8'});
  const [,id,action,...rest]=req.url.split('/');
  const resolve=req.url==='/invites/resolve';
  if(req.method!=='POST' || (!resolve && (rest.length || !uuid.test(id) || !['create','media','preview','accept','decline','meta','rename','read','send','catalog','propose','decide','extraAsk','extraDecide','extraAck'].includes(action))))return reply({},404);
  try{
    const chunks=[];let size=0;
    for await(const chunk of req){size+=chunk.length;if(size>((action==="catalog"||action==="accept")?131072:["send","create"].includes(action)?4220000:8192))return reply({},413);chunks.push(chunk);}
    let data;try{data=JSON.parse(Buffer.concat(chunks).toString());}catch{return reply({},400);}
    if(!data || typeof data!=='object' || Array.isArray(data))return reply({},400);
    if(resolve){
      const match=typeof data.code==='string' && lookup.get(data.code.toUpperCase());
      const row=match && read.get(match.room), r=row && JSON.parse(row.data);
      if(!r?.invite||r.guest)return reply({},404);
      return reply({...preview(r),room:match.room,invite:r.invite});
    }
    return handle(id,action,req.headers.authorization?.match(/^Bearer (.+)$/)?.[1],data,reply);
  }catch(e){return reply({},e instanceof RangeError?413:500);}
});
server.requestTimeout=15000;
server.listen(Number(process.env.PORT || 8787),'127.0.0.1');


