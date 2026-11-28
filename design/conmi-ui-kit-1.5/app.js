/* Conmi UI Kit 1.5 — app shell, role switching & demo views */
'use strict';
const screen=document.getElementById('screen');
const roleSelect=document.getElementById('roleSelect');
const themeSelect=document.getElementById('themeSelect');
const bottomNav=document.getElementById('bottomNav');
const appHeader=document.getElementById('appHeader');
const state={role:'controller',theme:'icy',page:'home',detail:null,person:0,chatPerson:null,connected:true,emojiOpen:false};
const people=[{name:'Ashley',initial:'A',info:'Активные правила · 2 ч/день'},{name:'Mika',initial:'M',info:'Запрос дополнительных 30 минут'},{name:'Sasha',initial:'S',info:'Ограничения активны'}];
function escapeHTML(value){return String(value).replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));}
function progress(used,total){const percent=total?Math.max(0,Math.min(100,used/total*100)):0;return `<div class="progress-track"><div class="progress-fill" style="width:${percent}%"></div></div>`;}
function heading(label,title){return `<div class="page-label">${label}</div><h1 class="page-title">${title}</h1>`;}
function renderController(){return `${heading('ПАНЕЛЬ УПРАВЛЯЮЩЕГО','Мои участники')}
 <section class="surface occupancy"><div class="occupancy-top"><span class="section-title">Ваши участники</span><strong>7 / 10</strong></div><div class="occupancy-main"><strong>7</strong><span>подключены</span></div>${progress(7,10)}</section>
 <div class="quick-grid"><button class="quick-card" data-action="requests"><span class="quick-symbol">♡</span><strong>Заявки</strong><small>3 ожидают</small></button><button class="quick-card" data-action="invite"><span class="quick-symbol">✧</span><strong>Код набора</strong><small>Создать приглашение</small></button></div>
 <div class="section-row"><h2>Мои участники</h2><span>7 из 10</span></div><section class="surface people-surface">${people.map((p,i)=>`<button class="person-row" data-person="${i}"><span class="avatar">${p.initial}</span><span class="person-details"><strong>${p.name}</strong><small>${p.info}</small></span><span class="arrow">›</span></button>`).join('')}</section><div class="demo-note">✦ Показаны демонстрационные участники.</div>`;}
function usageRow(name,used,total,icon){return `<div class="usage-row"><div class="usage-heading"><strong><span class="usage-icon">${icon}</span>${name}</strong><small>${used} из ${total} мин</small></div>${progress(used,total)}<div class="usage-meta"><span>Использовано ${used} мин</span><strong>Осталось ${Math.max(0,total-used)} мин</strong></div></div>`;}
function renderParticipant(){return `${heading('СЕГОДНЯ','Моё время')}<div class="time-grid"><section class="surface timer-card"><div class="timer-caption">Осталось сегодня</div><div class="timer-circle"><div class="timer-core"><strong>2:15</strong><span>из 4 ч</span></div></div><div class="timer-footer">Общее время устройства</div></section><section class="surface source-card"><div class="source-icon">${state.connected?'♙':'♡'}</div><h2>${state.connected?'Ограничения уже получены':'Настроить свои ограничения'}</h2><p>${state.connected?'Настроены управляющим':'Выберите время и правила'}</p>${state.connected?'<div class="active-label">✓ Активны</div>':'<button class="link-button" data-action="personal">Настроить →</button>'}</section></div>
 <section class="surface usage-card"><div class="section-row inside"><h2>Активные ограничения</h2><span class="tiny-tag">3 правила</span></div><div class="sleep-row"><span>☾ &nbsp;Время сна</span><span>23:00–07:00</span></div>${usageRow('Discord',18,30,'◌')}${usageRow('Соцсети',42,60,'◎')}${usageRow('Игры',24,120,'♧')}<div class="rule-expiry">${state.connected?'Правила действуют до 30 ноября':'Личные правила · можно изменить'}</div></section>`;}
function renderProfile(){const p=people[state.person];return `${heading('ПРОФИЛЬ УЧАСТНИКА',escapeHTML(p.name))}<section class="surface profile-card"><div class="profile-head"><span class="avatar avatar-large">${p.initial}</span><div><h2>${p.name}</h2><div class="active-label">✓ Ограничения активны</div></div></div><div class="section-title space-top">Текущие ограничения</div><div class="detail-line"><span>Весь телефон</span><strong>120 мин/день</strong></div><div class="detail-line"><span>Время сна</span><strong>23:00–07:00</strong></div><div class="detail-line"><span>Discord</span><strong>30 мин/день</strong></div><div class="detail-line"><span>Срок действия</span><strong>До 30 ноября</strong></div><button class="primary-btn" data-action="rules">Предложить изменение правил</button><button class="secondary-btn wide" data-action="profile-chat">Перейти в чат</button><button class="text-btn" data-action="home">← На главную</button></section>`;}
function renderSettings(){return `${heading('ПЕРСОНАЛИЗАЦИЯ','Настройки')}<section class="surface settings-card"><button class="settings-row" data-action="switch-role"><span>Изменить роль</span><span>›</span></button><button class="settings-row" data-action="cycle-theme"><span>Оформление</span><span>${{icy:'Ледяная',light:'Светлая',graphite:'Графитовая'}[state.theme]} ›</span></button><button class="settings-row" data-action="language"><span>Язык</span><span>Русский ›</span></button><button class="settings-row" data-action="permissions"><span>Разрешения Android</span><span>›</span></button><button class="settings-row" data-action="help"><span>Помощь</span><span>›</span></button></section><section class="surface demo-settings"><div class="section-title">Деморежим ♡</div><p>Здесь можно проверять состояния интерфейса без Android и сервера.</p><button class="secondary-btn wide" data-action="connection">${state.connected?'Показать режим без управляющего':'Показать полученные правила'}</button></section>`;}
function renderPlaceholder(){const pages={requests:['Заявки','В следующей версии UI Kit здесь будет список входящих заявок.'],rules:['Изменение правил','Интерфейс редактирования правил проектируется отдельно.'],personal:['Личные ограничения','Здесь участник сможет выбирать свои лимиты.'],join:['Код приглашения','Здесь будет безопасное добровольное подключение по коду.'],language:['Язык','В настоящем Android Conmi запланированы 10 языков.'],permissions:['Разрешения Android','В браузере системные разрешения Android недоступны.'],help:['Помощь','Адрес поддержки будет подключён к настоящему приложению.']};const p=pages[state.detail]||['Conmi','Демонстрационный экран'];return `${heading('ПРОТОТИП',p[0])}<section class="surface empty-state"><div class="empty-art">♡</div><p>${p[1]}</p><button class="secondary-btn wide" data-action="home">Вернуться</button></section>`;}
function render(){let html;if(state.page==='chat')html=renderChat();else if(state.detail==='invite')html=renderInvitation();else if(state.detail==='profile')html=renderProfile();else if(state.detail)html=renderPlaceholder();else if(state.page==='settings')html=renderSettings();else html=state.role==='controller'?renderController():renderParticipant();screen.innerHTML=html;const isChat=chatOpen();appHeader.hidden=isChat;bottomNav.hidden=isChat;document.querySelectorAll('[data-tab]').forEach(b=>b.classList.toggle('active',b.dataset.tab===state.page));screen.classList.remove('fade-in');void screen.offsetWidth;screen.classList.add('fade-in');const messages=document.getElementById('messages');if(messages)messages.scrollTop=messages.scrollHeight;}
function navigate(page){state.page=page;state.detail=null;state.emojiOpen=false;state.chatPerson=null;screen.scrollTop=0;render();}
function setRole(role){state.role=role;state.person=0;roleSelect.value=role;navigate('home');}
function setTheme(theme){state.theme=theme;document.body.dataset.theme=theme;themeSelect.value=theme;}
function openModal(html){document.getElementById('modalRoot').innerHTML=`<div class="modal-backdrop" data-modal-backdrop><div class="modal" role="dialog" aria-modal="true">${html}</div></div>`;}
function closeModal(){document.getElementById('modalRoot').innerHTML='';}
roleSelect.addEventListener('change',e=>setRole(e.target.value));themeSelect.addEventListener('change',e=>setTheme(e.target.value));
bottomNav.addEventListener('click',e=>{const b=e.target.closest('[data-tab]');if(b)navigate(b.dataset.tab);});
document.querySelector('[data-top-settings]').addEventListener('click',()=>navigate('settings'));
screen.addEventListener('submit',e=>{if(e.target.id==='chatForm'){e.preventDefault();sendChat();}});
screen.addEventListener('click',e=>{
 const person=e.target.closest('[data-person]');if(person){state.person=Number(person.dataset.person);state.detail='profile';render();return;}
 const chat=e.target.closest('[data-chat-person]');if(chat){state.person=Number(chat.dataset.chatPerson);state.chatPerson=state.person;state.page='chat';render();return;}
 const emoji=e.target.closest('[data-emoji]');if(emoji){appendEmoji(emoji.dataset.emoji);return;}
 const action=e.target.closest('[data-action]')?.dataset.action;if(!action)return;
 switch(action){case 'invite':state.page='home';state.detail='invite';screen.scrollTop=0;render();break;
 case 'close-chat':if(state.role==='controller'){state.chatPerson=null;render();}else navigate('home');break;
 case 'profile-chat':state.page='chat';state.chatPerson=state.person;state.detail=null;render();break;
 case 'emoji-toggle':toggleEmoji();break;
 case 'lockdown':openLockdownDialog();break;
 case 'invite-preview':invite.preview=true;render();break;
 case 'switch-role':setRole(state.role==='controller'?'participant':'controller');break;
 case 'cycle-theme':{const themes=['icy','light','graphite'];setTheme(themes[(themes.indexOf(state.theme)+1)%themes.length]);render();break;}
 case 'connection':state.connected=!state.connected;render();break;
 case 'home':navigate('home');break;
 default:state.detail=action;screen.scrollTop=0;render();}
});
screen.addEventListener('change',e=>onInviteChange(e.target));
screen.addEventListener('input',e=>{const k=e.target.dataset.inviteText;if(k){invite[k]=e.target.value;invite.preview=false;}});
screen.addEventListener('keydown',e=>{if((e.key==='Enter'||e.key===' ')&&e.target.matches('.quick-card')){e.preventDefault();e.target.click();}});
document.getElementById('modalRoot').addEventListener('click',e=>{if(e.target.matches('[data-modal-close],[data-modal-backdrop]'))closeModal();if(e.target.matches('[data-modal-confirm-lock]'))confirmLockdown();});
document.addEventListener('keydown',e=>{if(e.key==='Escape'&&document.querySelector('.modal-backdrop'))closeModal();});
render();
