// Проверки Worker поддержки без Cloudflare и wrangler.
// D1 эмулируется на встроенном node:sqlite, ASSETS — заглушкой.
// Запуск из папки support:  node qa/worker.mjs
import assert from 'node:assert/strict';
import {DatabaseSync} from 'node:sqlite';
import {readFileSync} from 'node:fs';
import worker from '../worker.mjs';

const sqlite=new DatabaseSync(':memory:');
sqlite.exec(readFileSync(new URL('../schema.sql',import.meta.url),'utf8'));
// Минимальная реализация интерфейса D1 поверх node:sqlite.
class Statement{
  constructor(sql,args=[]){this.sql=sql;this.args=args;}
  bind(...args){return new Statement(this.sql,args);}
  async first(){return sqlite.prepare(this.sql).get(...this.args)??null;}
  async all(){return {results:sqlite.prepare(this.sql).all(...this.args)};}
  async run(){sqlite.prepare(this.sql).run(...this.args);return {};}
}
const DB={prepare:sql=>new Statement(sql),async batch(list){sqlite.exec('BEGIN');try{for(const s of list)await s.run();sqlite.exec('COMMIT');}catch(e){sqlite.exec('ROLLBACK');throw e;}}};
const env={DB,STAFF_PASSWORD:'correct-horse-battery-staple',ASSETS:{fetch:()=>new Response('asset')}};
const origin='https://support.test';
const staffAuth='Basic '+btoa('support:'+env.STAFF_PASSWORD);
let checks=0;
async function call(path,{method='GET',ip='192.0.2.1',headers={},form,json,raw}={}){
  const h={'CF-Connecting-IP':ip,...headers};let body;
  if(form){body=new URLSearchParams(form);h['Content-Type']='application/x-www-form-urlencoded';h.Origin??=origin;}
  if(json!==undefined||raw!==undefined){body=raw??JSON.stringify(json);h['Content-Type']='application/json';}
  const res=await worker.fetch(new Request(origin+path,{method,headers:h,body,redirect:'manual'}),env);
  checks++;return res;
}
const expect=async(promise,status,label)=>{const r=await promise;assert.equal(r.status,status,label);return r;};

// Статические страницы отдаются из ASSETS.
assert.equal(await (await call('/')).text(),'asset');

// /api/request: битое тело теперь 400, а не 500.
await expect(call('/api/request',{method:'POST',raw:'null'}),400,'null body');
await expect(call('/api/request',{method:'POST',raw:'{oops'}),400,'bad json');
await expect(call('/api/request',{method:'POST',json:[1]}),400,'array');
const device={client:'A1B2C3D4E5F60708',session:Date.now(),expires:Date.now()+86400000};
const ticket=await (await expect(call('/api/request',{method:'POST',json:device}),200,'request')).json();
// Лимит: 10 обращений устройства в час с одного адреса.
for(let i=1;i<10;i++)await expect(call('/api/request',{method:'POST',json:device}),200,'request '+i);
await expect(call('/api/request',{method:'POST',json:device}),429,'request limit');
await expect(call('/api/request',{method:'POST',json:device,ip:'192.0.2.2'}),200,'other ip');

// Форма без Origin (CSRF с чужого сайта) отклоняется.
await expect(call('/ticket/open',{method:'POST',form:{message:'hi'},headers:{Origin:'https://evil.test'}}),403,'csrf');
// Новые обращения с сайта: 5 в час с адреса.
let cookie='';
for(let i=0;i<5;i++){const r=await expect(call('/ticket/open',{method:'POST',form:{message:'<script>alert(1)</script> '+i},ip:'198.51.100.5'}),303,'ticket '+i);cookie=r.headers.get('Set-Cookie');}
await expect(call('/ticket/open',{method:'POST',form:{message:'spam'},ip:'198.51.100.5'}),429,'ticket limit');
assert.match(cookie,/__Host-case=.*HttpOnly.*SameSite=Strict/);
const caseCookie=cookie.split(';')[0];
// Вывод экранируется: в странице нет исполняемого <script>.
const own=await (await call('/ticket',{headers:{Cookie:caseCookie}})).text();
assert.ok(own.includes('&lt;script&gt;')&&!own.includes('<script>'),'escaping');
// Сообщения пользователя: 30 в час.
for(let i=0;i<30;i++)await expect(call('/ticket',{method:'POST',form:{message:'m'+i},headers:{Cookie:caseCookie},ip:'198.51.100.6'}),303,'message '+i);
await expect(call('/ticket',{method:'POST',form:{message:'over'},headers:{Cookie:caseCookie},ip:'198.51.100.6'}),429,'message limit');

// Подбор кода обращения: 20 попыток в час.
for(let i=0;i<20;i++)await expect(call('/ticket/open',{method:'POST',form:{key:'x'},ip:'198.51.100.9'}),200,'key '+i);
await expect(call('/ticket/open',{method:'POST',form:{key:'x'},ip:'198.51.100.9'}),429,'key limit');

// Кабинет: без пароля 401, и это не считается неверной попыткой.
for(let i=0;i<15;i++)await expect(call('/desk',{ip:'203.0.113.4'}),401,'no auth');
await expect(call('/desk',{ip:'203.0.113.4',headers:{Authorization:staffAuth}}),200,'desk ok');
// 10 неверных паролей, затем кабинет закрыт для адреса, даже с верным паролем.
for(let i=0;i<10;i++)await expect(call('/desk',{ip:'203.0.113.5',headers:{Authorization:'Basic '+btoa('support:guess'+i)}}),401,'wrong '+i);
await expect(call('/desk',{ip:'203.0.113.5',headers:{Authorization:staffAuth}}),429,'desk locked');
await expect(call('/desk',{ip:'203.0.113.6',headers:{Authorization:staffAuth}}),200,'desk other ip');

// Полный цикл снятия: оператор одобряет, устройство видит requested и подтверждает.
const status=()=>call('/api/status?id='+ticket.id,{headers:{Authorization:'Bearer '+ticket.device}});
assert.equal((await (await status()).json()).state,'open');
await expect(call('/api/status?id='+ticket.id,{headers:{Authorization:'Bearer wrong'}}),403,'device secret');
await expect(call('/desk/'+ticket.id,{method:'POST',form:{release:'yes'},ip:'203.0.113.6',headers:{Authorization:staffAuth}}),303,'release');
assert.equal((await (await status()).json()).state,'requested');
assert.equal((await (await call('/api/ack?id='+ticket.id,{method:'POST',json:{},headers:{Authorization:'Bearer '+ticket.device}})).json()).state,'applied');

// Срок хранения: обращение, истёкшее больше 60 дней назад, удаляется вместе с перепиской.
sqlite.prepare("INSERT INTO tickets(id,client,session,expires,reader,device) VALUES('old','Web','web',?,'r','d')").run(Date.now()-61*86400000);
sqlite.prepare("INSERT INTO messages(ticket,author,body) VALUES('old','User','старое')").run();
const pending=[];await worker.scheduled({},env,{waitUntil:p=>pending.push(p)});await Promise.all(pending);
assert.equal(sqlite.prepare("SELECT count(*) n FROM tickets WHERE id='old'").get().n,0);
assert.equal(sqlite.prepare("SELECT count(*) n FROM messages WHERE ticket='old'").get().n,0);
assert.ok(sqlite.prepare('SELECT count(*) n FROM tickets').get().n>0,'fresh tickets kept');
// В таблице лимитов нет IP-адресов в открытом виде.
assert.ok(sqlite.prepare("SELECT count(*) n FROM rate WHERE key LIKE '%192.0.2%'").get().n===0);

console.log(checks+' support worker checks passed');
