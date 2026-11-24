const digest = async value => Array.from(new Uint8Array(await crypto.subtle.digest('SHA-256',new TextEncoder().encode(value))),b=>b.toString(16).padStart(2,'0')).join('');
const escape = value => String(value).replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));
const field = '<label>Сообщение / Message<textarea name="message" required maxlength="2000"></textarea></label><button>Отправить / Send</button>';
const headers={'Cache-Control':'no-store','Referrer-Policy':'same-origin','X-Content-Type-Options':'nosniff','Content-Security-Policy':"default-src 'none'; style-src 'self'; form-action 'self'; frame-ancestors 'none'; base-uri 'none'"};
function page(body){return new Response('<!doctype html><html lang="ru"><meta charset=utf-8><meta name=viewport content="width=device-width,initial-scale=1"><title>Conmi Support</title><link rel=stylesheet href="/assets/site.css"><main class="shell support-chat"><a href="/">♡ Conmi</a><h1>Поддержка / Support</h1>'+body+'</main></html>',{headers:{...headers,'Content-Type':'text/html;charset=utf-8'}})}
function deny(status){return new Response(null,{status,headers})}
function deskNotice(message){return page('<p>'+escape(message)+'</p><a href="/desk">Вернуться в кабинет</a>')}
function enterCase(key){
 return new Response(null,{status:303,headers:{...headers,Location:'/ticket','Set-Cookie':'__Host-case='+key+'; Path=/; Secure; HttpOnly; SameSite=Strict; Max-Age=2592000'}});
}
function contactForm(english,previous,error='',quick=null){
 const say=(ru,en)=>english?en:ru;
 const body='<h1>'+say('Написать в поддержку','Contact support')+'</h1>'+
 (previous?'<p><a href="/ticket">'+say('Вернуться к переписке','Return to conversation')+'</a></p>':'')+
 (error?'<p role="alert">'+escape(error)+'</p>':'')+
 '<form class="panel" method="post"><label for="msg">'+say('Чем помочь?','How can we help?')+'</label><textarea id="msg" name="message" required maxlength="2000" placeholder="'+say('Опишите, что произошло…','Tell us what happened…')+'"></textarea><button>'+say('Отправить сообщение','Send message')+'</button></form>'+
 '<details><summary>'+say('У меня есть код обращения','I have a case key')+'</summary><form class="body" method="post"><p>'+say('Для снятия ограничений откройте Conmi → Настроить лимиты → Запросить снятие ограничений. Вставьте полученный код сюда.','To request an unlock, open Conmi → Set limits → Request an unlock. Paste the case key here.')+'</p><label>'+say('Код обращения','Case key')+'<input name=key required></label><button>'+say('Открыть переписку','Open conversation')+'</button></form></details>';
 const quickPanel=`<section class="panel quick-unlock"><h2>${say('Быстрая разблокировка Conmi','Conmi quick unlock')}</h2>
 <form method="post"><label>${say('ID приложения','App ID')}<input name="appId" required pattern="[0-9A-Fa-f]{16}" maxlength="16" spellcheck="false" placeholder="A1B2C3D4E5F60708" value="${escape(quick?.id||'')}"></label><small>${say('16 символов из настроек Conmi','16 characters from Conmi settings')}</small>
 <button>${say('Показать стоимость','Show price')}</button></form>
 ${quick?.valid?'<p role="status"><strong>'+say('Разблокировка без ожидания — 3 $','Unlock without waiting — $3')+'</strong></p><p>'+say('Оплата появится позже. Пока снятие ограничений можно запросить в приложении.','Payments are coming later. For now, request an unlock in the app.')+'</p>':''}</section>`; return new Response('<!doctype html><html lang="'+(english?'en':'ru')+'"><meta charset=utf-8><meta name=viewport content="width=device-width,initial-scale=1"><title>'+say('Поддержка Conmi','Conmi Support')+'</title><link rel=stylesheet href="/assets/site.css"><main class="shell support-chat"><a href="/">♡ Conmi</a><a class="chat-lang" href="?lang='+(english?'ru':'en')+'">'+(english?'RU':'EN')+'</a>'+body+quickPanel+'</main></html>',{headers:{...headers,'Content-Type':'text/html;charset=utf-8'}});
}
export default {async fetch(req,env){
 const url=new URL(req.url),path=url.pathname;
 const staff=path==='/desk'||path.startsWith('/desk/');
 if(!staff && !['/ticket','/ticket/open','/api/request','/api/status','/api/ack'].includes(path))return env.ASSETS.fetch(req);
 if(staff){
   const expected=env.STAFF_PASSWORD && 'Basic '+btoa('support:'+env.STAFF_PASSWORD);
   if(!expected || await digest(req.headers.get('Authorization')||'')!==await digest(expected))return new Response(null,{status:401,headers:{...headers,'WWW-Authenticate':'Basic realm="Conmi Support"'}});
 }
 const post=req.method==='POST';
 if(!post && req.method!=='GET')return deny(405);
 if(post && !path.startsWith('/api/')){
   const origin=req.headers.get('Origin');
   const sameSiteForm=(origin===null||origin==='null')&&req.headers.get('Sec-Fetch-Site')==='same-origin';
   if(origin!==url.origin&&!sameSiteForm)return new Response(page('<p>Откройте форму на сайте Conmi и повторите отправку.</p><a href="/ticket/open">Написать в поддержку / Contact support</a>').body,{status:403,headers:{...headers,'Content-Type':'text/html;charset=utf-8'}});
 }
 const db=env.DB;
 if(path==='/api/request'){
   if(!post || !req.headers.get('Content-Type')?.startsWith('application/json'))return deny(405);
   const b=await req.json();
   if(!/^[A-F0-9]{16}$/.test(b.client)||!/^\d{13}$/.test(b.session)||!Number.isSafeInteger(b.expires)||b.expires<=Date.now()||b.expires>Date.now()+31*86400000)return deny(400);
   const id=crypto.randomUUID(),reader=crypto.randomUUID(),device=crypto.randomUUID();
   await db.prepare('INSERT INTO tickets(id,client,session,expires,reader,device) VALUES(?,?,?,?,?,?)').bind(id,b.client,String(b.session),b.expires,await digest(reader),await digest(device)).run();
   return Response.json({id,reader,device},{headers});
 }
 if(path.startsWith('/api/')){
   const t=await db.prepare('SELECT * FROM tickets WHERE id=? AND device=?').bind(url.searchParams.get('id')||'',await digest((req.headers.get('Authorization')||'').replace(/^Bearer /,''))).first();
   if(!t)return deny(403);
   if(path==='/api/ack' && post){
     await db.prepare("UPDATE tickets SET state='applied' WHERE id=? AND state='requested'").bind(t.id).run();
     const current=await db.prepare('SELECT state FROM tickets WHERE id=?').bind(t.id).first();
     return Response.json({session:t.session,state:current.state},{headers});
   }
   return Response.json({session:t.session,state:t.state},{headers});
 }
 if(path==='/ticket/open'){
   const english=url.searchParams.get('lang')==='en'||(!url.searchParams.has('lang')&&/^en/i.test(req.headers.get('Accept-Language')||''));
   const previous=(req.headers.get('Cookie')||'').includes('__Host-case=');
   if(!post)return contactForm(english,previous);
   const data=await req.formData();
   if(data.has('appId')){
     const id=String(data.get('appId')).trim().toUpperCase();
     if(!/^[A-F0-9]{16}$/.test(id))return contactForm(english,previous,english?'Enter the 16-character app ID.':'Введите ID из 16 символов.');
     return contactForm(english,previous,'',{id,valid:true});
   }
   if(data.has('message')){
     const msg=String(data.get('message')).trim();
     if(!msg||msg.length>2000)return contactForm(english,previous,english?'Enter a message (up to 2000 characters).':'Введите сообщение до 2000 символов.');
     const id=crypto.randomUUID(),reader=crypto.randomUUID();
     await db.batch([
       db.prepare('INSERT INTO tickets(id,client,session,expires,reader,device) VALUES(?,?,?,?,?,?)').bind(id,'Web','web',Date.now()+30*86400000,await digest(reader),await digest(crypto.randomUUID())),
       db.prepare('INSERT INTO messages(ticket,author,body) VALUES(?,?,?)').bind(id,'User',msg)
     ]);
     return enterCase(id+'.'+reader);
   }
   const key=String(data.get('key')||'').trim();
   const [id,secret]=key.split('.');
   if(!/^[a-f0-9-]{36}\.[a-f0-9-]{36}$/i.test(key)||!await db.prepare('SELECT id FROM tickets WHERE id=? AND reader=?').bind(id,await digest(secret)).first())
     return contactForm(english,previous,english?'Check the case key and try again.':'Проверьте код обращения и попробуйте ещё раз.');
   return enterCase(key);
 }
 if(path==='/desk/unlock'){
   if(!post)return Response.redirect(url.origin+'/desk',303);
   const form=await req.formData();
   const input=String(form.get('client')||'').trim();
   const caseId=/^[a-f\d]{8}(?:-[a-f\d]{4}){3}-[a-f\d]{12}$/i.test(input);
   if(!caseId&&!/^[a-f\d]{16}$/i.test(input))return deskNotice('Введите ID из обращения Conmi.');
   const column=caseId?'id':'client';
   const value=caseId?input.toLowerCase():input.toUpperCase();
   const matches=await db.prepare("SELECT id,state FROM tickets WHERE "+column+"=? AND session!='web' AND expires>? ORDER BY rowid DESC").bind(value,Date.now()).all();
   if(!matches.results.length)return deskNotice('Действующих обращений с таким ID нет. Попросите пользователя создать запрос на снятие ограничений в Conmi.');
   if(matches.results.length===1)return Response.redirect(url.origin+'/desk/'+matches.results[0].id,303);
   return page('<h2>Выберите обращение</h2>'+matches.results.map(t=>'<p><a href="/desk/'+escape(t.id)+'">'+escape(t.id)+'</a> · '+escape(t.state)+'</p>').join(''));
 }
 if(path==='/desk'){
   const rows=await db.prepare('SELECT id,client,state FROM tickets ORDER BY rowid DESC LIMIT 200').all();
   const lookup='<form class="panel" action="/desk/unlock" method="post"><label>ID из обращения Conmi<input name="client" required maxlength="36" autocomplete="off" spellcheck="false"></label><button>Разблокировать по ID</button></form>';
   return page(lookup+(rows.results.map(t=>'<p><a href="/desk/'+escape(t.id)+'">'+escape(t.client==='Web'?'Вопрос с сайта · '+t.id.slice(0,8):t.client)+'</a> · '+escape(t.state)+'</p>').join('')||'<p>Пока нет обращений.</p>'));
 } const cookie=(req.headers.get('Cookie')||'').match(/(?:^|; )__Host-case=([\w.-]+)/)?.[1]||'';
 const [id,secret]=cookie.split('.');
 const t=staff?await db.prepare('SELECT * FROM tickets WHERE id=?').bind(path.slice(6)).first():await db.prepare('SELECT * FROM tickets WHERE id=? AND reader=?').bind(id||'',await digest(secret||'')).first();
 if(!t)return staff?deny(404):Response.redirect(url.origin+'/ticket/open',303);
 if(post){
   const f=await req.formData();
   if(f.get('release')==='yes'&&(!staff||t.session==='web'))return deny(403);
   if(staff&&f.get('release')==='yes')await db.prepare("UPDATE tickets SET state='requested' WHERE id=? AND state='open' AND expires>?").bind(t.id,Date.now()).run();
   else {
     const msg=String(f.get('message')||'').trim();
     if(!msg||msg.length>2000)return deny(400);
     await db.prepare('INSERT INTO messages(ticket,author,body) VALUES(?,?,?)').bind(t.id,staff?'Conmi':'User',msg).run();
   }
   return Response.redirect(url.href,303);
 }
 const rows=await db.prepare('SELECT author,body FROM messages WHERE ticket=? ORDER BY id').bind(t.id).all();
 const state=t.state==='applied'?'Снято / Released':t.expires<=Date.now()?'Срок истёк / Expired':t.state==='requested'?'Ожидаем устройство / Waiting for device':'Открыто / Open';
 return page((!staff&&t.session==='web'?'<details><summary>Как вернуться в чат / Return to chat</summary><p class=body>Сохраните личный код / Save your private case key<br><code>'+escape(cookie)+'</code></p></details>':'')+'<p>ID '+escape(t.client)+' · '+state+'</p>'+rows.results.map(m=>'<article class=panel><strong>'+escape(m.author)+'</strong><p>'+escape(m.body)+'</p></article>').join('')+'<form method=post>'+field+'</form><p><a href="'+escape(path)+'">Обновить / Refresh</a></p>'+(staff&&t.session!=='web'&&t.state==='open'&&t.expires>Date.now()?'<form method=post><button name=release value=yes>Снять ограничения по этому обращению / Approve unlock</button></form>':''));
}};
