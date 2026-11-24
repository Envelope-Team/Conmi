// Addressed, consensual settings proposals. No network or system enforcement.
const L=(ru,en)=>state.lang==='en'?en:ru;
const clone=x=>JSON.parse(JSON.stringify(x));
if(!Array.isArray(state.proposals))state.proposals=[];
let proposalDraft={to:'',days:1,adult:false,blur:false,level:1,night:false,from:'23:00',toTime:'07:00',apps:[]};
const timeOK=s=>typeof s==='string'&&/^([01]\d|2[0-3]):[0-5]\d$/.test(s);
const minutesOK=n=>Number.isInteger(n)&&n>=15&&n<=480&&n%15===0;
function validatePolicy(p){
 if(!p||!(Number.isInteger(p.days)&&p.days>=1&&p.days<=30)||typeof p.adult!=='boolean'||typeof p.blur!=='boolean'||typeof p.night!=='boolean'||![0,1,2].includes(p.level)||!timeOK(p.from)||!timeOK(p.toTime)||p.from===p.toTime||!Array.isArray(p.apps)||p.apps.length>3)throw Error(L('Некорректные условия','Invalid conditions'));
 const seen=new Set();for(const a of p.apps){if(!a||!['Discord','Telegram','Chrome'].includes(a.name)||seen.has(a.name)||!minutesOK(a.limit))throw Error(L('Некорректный лимит','Invalid limit'));seen.add(a.name);}
 if(!p.adult&&!p.blur&&!p.night&&!p.apps.length)throw Error(L('Выберите хотя бы одно ограничение','Select at least one restriction'));
 if(p.night&&!p.apps.length)throw Error(L('Для ночного блока выберите приложения','Select apps for the night block'));
 return {days:p.days,adult:p.adult,blur:p.blur,level:p.level,night:p.night,from:p.from,toTime:p.toTime,apps:p.apps.map(a=>({name:a.name,limit:a.limit}))};
}
function readProposal(raw){
 if(raw.length>12000)throw Error(L('Сообщение слишком длинное','Message is too long'));
 let v;try{v=JSON.parse(raw)}catch{throw Error(L('Некорректное сообщение','Invalid message'))}
 if(!v||v.kind!=='conmi-policy-2'||!validCode(v.id)||!validCode(v.from)||!validCode(v.to))throw Error(L('Это не предложение ограничений','This is not a restriction proposal'));
 if(v.to!==state.clientCode)throw Error(L('Предложение для другого клиента','Proposal addressed to another client'));
 if(state.proposals.some(p=>p.id===v.id))throw Error(L('Предложение уже добавлено','Proposal already imported'));
 return {id:v.id,from:v.from,to:v.to,policy:validatePolicy(v.policy),status:'pending'};
}
const formatDays=n=>state.lang==='en'?n+(n===1?' day':' days'):n+' '+(n%10===1&&n!==11?'день':n%10>=2&&n%10<=4&&(n<12||n>14)?'дня':'дней');
function policySummary(p){return `<ul class="policy-list"><li>${L('Срок после принятия','Duration after acceptance')}: <b>${p.days?formatDays(p.days):formatMinutes(p.minutes)}</b></li>${p.apps.map(a=>`<li>${esc(a.name)}: ${formatMinutes(a.limit)} ${L('в день','per day')}</li>`).join('')}${p.adult?`<li>${L('Блокировка контента 18+','Block adult content')}</li>`:''}${p.blur?`<li>${L('Блюр всех медиа','Blur all media')}: ${['Лёгкий / Light','Средний / Medium','Сильный / Strong'][p.level]}</li>`:''}${p.night?`<li>${L('Ночной блок выбранных приложений','Night block for selected apps')}: ${p.from}–${p.toTime}</li>`:''}</ul>`;}
function commitProposalChange(fn){const previous=clone(state);fn();if(!save()){state=previous;throw Error(L('Не удалось сохранить изменения','Could not save changes'));}}
function acceptProposal(id){
 const p=state.proposals.find(x=>x.id===id);if(!p||p.status!=='pending')return;
 if(state.locked||state.activeProposal)throw Error(L('Сначала завершите текущую сессию через аварийный выход','End the current session using emergency exit first'));
 const policy=validatePolicy(p.policy);
 commitProposalChange(()=>{state.activeProposal={id,until:Date.now()+policy.days*86400000,before:{apps:clone(state.apps),adult:clone(state.adult),blur:clone(state.blur),night:clone(state.night)}};
 for(const a of policy.apps){const target=state.apps.find(x=>x.name===a.name);target.on=true;target.limit=a.limit;}
 if(policy.adult)state.adult={...state.adult,on:true,mode:'temporary',minutes:policy.days*1440};
 if(policy.blur)state.blur={...state.blur,on:true,mode:'temporary',minutes:policy.days*1440,level:policy.level};
 if(policy.night)state.night={on:true,from:policy.from,to:policy.toTime};
 state.locked=true;p.status='accepted';p.until=state.activeProposal.until;});
}
function endProposal(reason){if(!state.activeProposal)return;commitProposalChange(()=>{const a=state.activeProposal,p=state.proposals.find(x=>x.id===a.id);Object.assign(state,clone(a.before));state.activeProposal=null;state.locked=false;if(p)p.status=reason;});}
function proposalScreen(){const d=proposalDraft;return `<div class="heading">${button('‹','settings','back')}<h1>${t('Дать задание')}</h1></div><p class="muted">${L('Предложите ограничения другому человеку. Они применятся в Demo только после его согласия.','Propose restrictions to another person. Demo settings change only after their consent.')}</p><div class="card task-form"><label>${t('Код получателя')}<input data-draft="to" maxlength="16" value="${esc(d.to)}" placeholder="A1B2C3D4E5F60708"></label><h3>${L('Выберите ограничения','Choose restrictions')}</h3><label class="proposal-option"><input type="checkbox" data-draft="adult" ${d.adult?'checked':''}>${L('Блокировать контент 18+','Block adult content')}</label><label class="proposal-option"><input type="checkbox" data-draft="blur" ${d.blur?'checked':''}>${L('Размывать все медиа','Blur all media')}</label><div class="proposal-detail"><label>${L('Сила блюра','Blur strength')}<select data-draft="level">${[0,1,2].map(n=>`<option value="${n}" ${d.level===n?'selected':''}>${[t('Лёгкий'),t('Средний'),t('Сильный')][n]}</option>`).join('')}</select></label></div><label class="proposal-option"><input type="checkbox" data-draft="night" ${d.night?'checked':''}>${L('Блок на ночь','Night block')}</label><div class="proposal-detail schedule"><label>${t('с')}<input type="time" data-draft="from" value="${d.from}"></label><label>${t('до')}<input type="time" data-draft="toTime" value="${d.toTime}"></label></div><h3>${L('Лимиты приложений — пример списка','App limits — sample list')}</h3>${state.apps.map(a=>{const x=d.apps.find(x=>x.name===a.name);return `<div class="proposal-app"><label><input type="checkbox" data-papp="${a.name}" ${x?'checked':''}>${a.name}</label><input type="range" min="15" max="480" step="15" aria-label="${a.name}" data-plimit="${a.name}" value="${x?.limit||60}"><output id="p-${a.name}">${formatMinutes(x?.limit||60)}</output></div>`}).join('')}<label>${L('Срок действия правил','Rules stay in effect for')}<small>${L('После принятия · от 1 до 30 дней','After acceptance · 1 to 30 days')}</small><input type="range" min="1" max="30" step="1" data-draft="days" value="${d.days}"><output id="proposalDays">${formatDays(d.days)}</output></label><button class="primary" data-policy="prepare">${L('Подготовить предложение','Prepare proposal')}</button><div id="policyExport" hidden><div id="exportSummary"></div><p class="muted">${L('Передайте сообщение получателю. Автоматическая доставка не подключена.','Share the message with the recipient. Automatic delivery is not connected.')}</p><textarea id="policyPacket" readonly rows="4"></textarea><button data-policy="copy">${t('Копировать')}</button></div></div><details class="task-receive"><summary>${L('Получить предложение','Receive a proposal')}</summary><textarea id="policyImport" rows="4" maxlength="12000" aria-label="${L('Сообщение','Message')}"></textarea><button data-policy="import">${L('Посмотреть условия','Review conditions')}</button></details><p class="muted">${L('Код не подтверждает личность отправителя. Блокировка сайтов и блюр Windows в Demo недоступны.','Codes do not verify sender identity. Site blocking and Windows blur are unavailable in Demo.')}</p>${state.proposals.map(p=>`<article class="task-item"><small>${t('Отправитель')}: ${esc(p.from)}</small>${policySummary(p.policy)}<p>${esc(({pending:L('Ожидает вашего решения','Awaiting your decision'),accepted:L('Принято · настройки Demo','Accepted · Demo settings'),declined:L('Отклонено','Declined'),expired:L('Срок завершён','Expired'),cancelled:L('Завершено через аварийный выход','Ended through emergency exit')})[p.status]||p.status)}</p>${p.status==='pending'?`<button data-policy="accept" data-id="${p.id}">${L('Принять условия','Accept conditions')}</button> <button data-policy="decline" data-id="${p.id}">${t('Отклонить')}</button>`:''}</article>`).join('')}`;}
const baseRender=render;
render=function(){baseRender();if(page==='tasks')document.querySelector('main').innerHTML=proposalScreen();};
document.addEventListener('input',e=>{const a=e.target,k=a.dataset.draft;
 if(k){proposalDraft[k]=a.type==='checkbox'?a.checked:['days','level'].includes(k)?Number(a.value):a.value;if(k==='days')document.querySelector('#proposalDays').textContent=formatDays(proposalDraft.days);}
 if(a.dataset.plimit){const name=a.dataset.plimit,x=proposalDraft.apps.find(x=>x.name===name);if(x)x.limit=Number(a.value);document.querySelector('#p-'+name).textContent=formatMinutes(Number(a.value));}
});
document.addEventListener('change',e=>{const a=e.target;if(a.dataset.papp){const name=a.dataset.papp;proposalDraft.apps=proposalDraft.apps.filter(x=>x.name!==name);if(a.checked)proposalDraft.apps.push({name,limit:Number(document.querySelector(`[data-plimit="${name}"]`).value)});}});
document.addEventListener('click',e=>{const b=e.target.closest('[data-policy]');if(!b)return;try{
 switch(b.dataset.policy){case 'prepare':{const to=proposalDraft.to.trim().toUpperCase();if(!validCode(to)||to===state.clientCode)throw Error(L('Укажите код другого клиента','Enter another client’s code'));const policy=validatePolicy(proposalDraft);document.querySelector('#policyPacket').value=JSON.stringify({kind:'conmi-policy-2',id:newId(),from:state.clientCode,to,policy});document.querySelector('#exportSummary').innerHTML=policySummary(policy);document.querySelector('#policyExport').hidden=false;break;}
 case 'copy':document.querySelector('#policyPacket').select();copyText(document.querySelector('#policyPacket').value);break;
 case 'import':{const p=readProposal(document.querySelector('#policyImport').value);commitProposalChange(()=>state.proposals.push(p));render();break;}
 case 'accept':acceptProposal(b.dataset.id);render();break;
 case 'decline':{const p=state.proposals.find(x=>x.id===b.dataset.id);if(p?.status==='pending')commitProposalChange(()=>p.status='declined');render();break;}
 }
 }catch(err){notify(err.message);}});
const oldYes=document.querySelector('#yes').onclick;
document.querySelector('#yes').onclick=()=>{try{endProposal('cancelled');oldYes();}catch(err){notify(err.message);}};
function expireProposal(){if(state.activeProposal&&Date.now()>=state.activeProposal.until){try{endProposal('expired');render();}catch{notify(L('Не удалось сохранить завершение','Could not save session completion'));}}}
expireProposal();setInterval(expireProposal,1000);render();
