/* Conmi UI Kit 1.5 — standalone demo chat (no server) */
const demoChats = {};
const demoLocks = {};
const emojiSet = ['🥰','❤️','🥺','💙','💕','😂','😭','😘','🫶','✨','😴','😈','😊','🌸','💜','👍','🎀','🙈','💌','☁️'];
const initialChat = [
  {side:'them',text:'Привет! Как проходит твой день? ♡',time:'18:11'},
  {side:'me',text:'Всё хорошо, спасибо!',time:'18:12'},
  {side:'them',text:'Если нужно больше времени, напиши мне.',time:'18:13'},
  {side:'me',text:'Можно ещё 30 минут сегодня? 🥺',time:'18:14'}
];
function activeChatKey(){return state.role === 'controller' ? `controller-${state.person}` : 'participant-controller';}
function activeMessages(){const key=activeChatKey();return demoChats[key] ||= initialChat.map(m=>({...m}));}
function timeStamp(){return new Date().toLocaleTimeString('ru-RU',{hour:'2-digit',minute:'2-digit'});}
function lockSeconds(){return Math.max(0,Math.ceil(((demoLocks[activeChatKey()]||0)-Date.now())/1000));}
function lockTime(s){return `${String(Math.floor(s/60)).padStart(2,'0')}:${String(s%60).padStart(2,'0')}`;}
function chatOpen(){return state.page==='chat' && (state.role==='participant'?state.connected:state.chatPerson!==null);}
function renderChat(){
 if(state.role==='participant'&&!state.connected)return `<div class="page-label">ЧАТ</div><h1 class="page-title">Подключение</h1><section class="surface empty-state"><div class="empty-art">♡</div><h2>Пока нет управляющего</h2><p>Введите код приглашения, чтобы посмотреть условия и принять их.</p><button class="primary-btn" data-action="join">Ввести код приглашения</button></section>`;
 if(state.role==='controller'&&state.chatPerson===null)return `<div class="page-label">СООБЩЕНИЯ</div><h1 class="page-title">Ваши чаты</h1><section class="surface people-surface">${people.map((p,i)=>`<button class="person-row" data-chat-person="${i}"><span class="avatar">${p.initial}</span><span class="person-details"><strong>${p.name}</strong><small>${p.info}</small></span><span class="arrow">›</span></button>`).join('')}</section><p class="hint-text">Переписки в UI Kit демонстрационные и хранятся до обновления страницы.</p>`;
 const name=state.role==='controller'?people[state.person].name:'Управляющий';
 const initial=state.role==='controller'?people[state.person].initial:'♡';
 const seconds=lockSeconds();
 return `<div class="conversation">
 <div class="conversation-head"><button class="round-back" data-action="close-chat" aria-label="Назад"><svg viewBox="0 0 24 24"><path d="M19 12H5m7-7-7 7 7 7"/></svg></button><div class="conversation-person"><span class="avatar avatar-small">${initial}</span><span class="person-details"><strong>${escapeHTML(name)} <span class="little-heart">♡</span></strong><small>${state.role==='controller'?'Участник Conmi':'Ваш управляющий'}</small></span></div>${state.role==='controller'?`<button class="lock-btn" data-action="lockdown" aria-label="Демо Lockdown на 5 минут" title="Демо Lockdown на 5 минут"><svg viewBox="0 0 24 24"><rect x="5" y="10" width="14" height="11" rx="3"/><path d="M8 10V7a4 4 0 0 1 8 0v3"/></svg></button>`:''}</div>
 ${seconds?`<div class="lock-banner" id="lockBanner">🔒 Демонстрационный Lockdown · <strong id="lockCount">${lockTime(seconds)}</strong></div>`:''}
 <div class="messages" id="messages">${activeMessages().map(m=>bubbleHTML(m)).join('')}</div>
 <div class="emoji-panel" id="emojiPanel" ${state.emojiOpen?'':'hidden'}>${emojiSet.map(e=>`<button type="button" data-emoji="${e}" aria-label="Вставить ${e}">${e}</button>`).join('')}</div>
 <form class="composer" id="chatForm"><div class="input-pill"><button class="emoji-toggle" type="button" data-action="emoji-toggle" aria-label="Эмодзи"><svg viewBox="0 0 24 24"><circle cx="12" cy="12" r="9"/><path d="M8 14s1.5 2 4 2 4-2"/><circle cx="9" cy="9.5" r=".9" fill="currentColor" stroke="none"/><circle cx="15" cy="9.5" r=".9" fill="currentColor" stroke="none"/></svg></button><input id="chatInput" type="text" placeholder="Сообщение..." maxlength="1000" autocomplete="off" aria-label="Текст сообщения"></div><button class="send-btn" type="submit" aria-label="Отправить"><svg viewBox="0 0 24 24"><path d="M12 19V5m-7 7 7-7 7 7"/></svg></button></form>
 </div>`;
}
function bubbleHTML(m){return `<div class="message-row ${m.side}"><div class="bubble ${m.side}"><div class="bubble-text">${escapeHTML(m.text)}</div><div class="bubble-meta">${escapeHTML(m.time)}${m.side==='me'?' <span aria-label="Демо статус">✓✓</span>':''}</div></div></div>`;}
function sendChat(){const input=document.getElementById('chatInput');if(!input||!input.value.trim())return;const m={side:'me',text:input.value.trim(),time:timeStamp()};activeMessages().push(m);const list=document.getElementById('messages');list?.insertAdjacentHTML('beforeend',bubbleHTML(m));input.value='';if(list)list.scrollTop=list.scrollHeight;input.focus();}
function toggleEmoji(){state.emojiOpen=!state.emojiOpen;const panel=document.getElementById('emojiPanel');if(panel)panel.hidden=!state.emojiOpen;}
function appendEmoji(e){const input=document.getElementById('chatInput');if(!input)return;input.setRangeText(e,input.selectionStart??input.value.length,input.selectionEnd??input.value.length,'end');input.focus();}
function openLockdownDialog(){if(state.role!=='controller'||lockSeconds()>0)return;openModal(`<div class="modal-icon">🔒</div><h2>Lockdown · 5 минут</h2><p>Это <strong>только демонстрация интерфейса</strong>. Телефон участника не блокируется. В реальном приложении понадобится предварительное согласие и аварийный выход.</p><div class="modal-actions"><button class="secondary-btn" data-modal-close>Отмена</button><button class="primary-btn" data-modal-confirm-lock>Запустить демо</button></div>`);}
function confirmLockdown(){demoLocks[activeChatKey()]=Date.now()+5*60*1000;closeModal();render();}
function updateLockdownIndicator(){if(!chatOpen())return;const count=document.getElementById('lockCount');if(count){const seconds=lockSeconds();if(seconds)count.textContent=lockTime(seconds);else render();}const btn=document.querySelector('.lock-btn');if(btn)btn.disabled=lockSeconds()>0;}
setInterval(updateLockdownIndicator,1000);
