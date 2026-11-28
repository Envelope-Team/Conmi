/* Conmi UI Kit 1.5 — invitation designer: browser-only demo */
const invite = {name:'',comment:'',days:'7',requestAppLimits:false,preview:false,types:{category:true,device:false,sleep:false},categories:{messengers:true,social:false,games:false,media:false,shopping:false,allApps:false},limits:{messengers:'30',social:'60',games:'120',media:'60',shopping:'60',allApps:'120',device:'240'},start:'23:00',end:'07:00'};
const categoryNames = {
    messengers: 'Мессенджеры',
    social: 'Социальные сети',
    games: 'Игры',
    media: 'Медиа',
    shopping: 'Шопинг',
    allApps: 'Все приложения'
};
const limitOptions=[['15','15 минут'],['30','30 минут'],['60','1 час'],['90','1,5 часа'],['120','2 часа'],['180','3 часа'],['240','4 часа'],['480','8 часов']];
function limitSelect(id){return `<select class="field-select compact-select" data-limit="${id}" aria-label="Лимит: ${escapeHTML(categoryNames[id]||'устройства')}">${limitOptions.map(([v,label])=>`<option value="${v}" ${invite.limits[id]===v?'selected':''}>${label}</option>`).join('')}</select>`;}
function invitationRules(){let items=[];if(invite.types.category)Object.entries(invite.categories).forEach(([id,on])=>{if(on)items.push(`${categoryNames[id]} — ${invite.limits[id]} мин/день`);});if(invite.types.device)items.push(`Общее время устройства — ${invite.limits.device} мин/день`);if(invite.types.sleep)items.push(`Пауза интернета — ${invite.start}–${invite.end}`);return items;}
function renderInvitation(){const rules=invitationRules();return `<div class="page-label">НОВОЕ ПОДКЛЮЧЕНИЕ</div><h1 class="page-title">Создать приглашение <span class="heading-heart">♡</span></h1>
 <section class="surface invitation-form"><div class="section-title">Условия приглашения</div><label class="field-label" for="inviteName">Ваше имя для участника</label><input class="field-input" id="inviteName" data-invite-text="name" value="${escapeHTML(invite.name)}" maxlength="60" placeholder="Например, Alex">
 <div class="section-title section-spaced">Виды ограничений</div><p class="hint-text tight">Отметьте нужные виды. Каждый раскрывает свои настройки.</p>
 <div class="rule-option"><label class="option-label"><input type="checkbox" data-rule="category" ${invite.types.category?'checked':''}><span>Лимит категории приложений</span></label>${invite.types.category?`<div class="rule-detail"><p class="hint-text tight">Можно выбрать несколько категорий</p>${Object.entries(categoryNames).map(([id,label])=>`<div class="category-row"><label class="category-label"><input type="checkbox" data-category="${id}" ${invite.categories[id]?'checked':''}><span>${label}</span></label>${invite.categories[id]?limitSelect(id):''}</div>`).join('')}</div>`:''}</div>
 <div class="rule-option"><label class="option-label"><input type="checkbox" data-rule="device" ${invite.types.device?'checked':''}><span>Общий дневной лимит устройства</span></label>${invite.types.device?`<div class="rule-detail"><div class="field-label">Время использования в день</div>${limitSelect('device')}</div>`:''}</div>
 <div class="rule-option"><label class="option-label"><input type="checkbox" data-rule="sleep" ${invite.types.sleep?'checked':''}><span>Время сна</span></label>${invite.types.sleep?`<div class="rule-detail"><p class="hint-text tight">Пауза интернета по расписанию</p><div class="time-fields"><label>Начало<input type="time" class="field-input" data-time="start" value="${invite.start}"></label><label>Конец<input type="time" class="field-input" data-time="end" value="${invite.end}"></label></div></div>`:''}</div>
 <div class="rule-option disabled"><label class="option-label"><input type="checkbox" disabled><span>Block Adult <small>скоро</small></span></label><p class="hint-text tight">Пока нет работающей блокировки взрослых сайтов на Android.</p></div>
 <div class="rule-option">
  <label class="option-label invite-app-request">
    <input type="checkbox" data-invite-request
      ${invite.requestAppLimits?'checked':''}>
    <span>Запросить лимит приложений</span>
  </label>
</div>
<div class="section-title section-spaced">Дополнительно</div><label class="field-label" for="inviteDays">Срок после принятия</label><select id="inviteDays" class="field-select" data-invite-select="days">${[['1','1 день'],['3','3 дня'],['7','7 дней'],["14", "14 дней"],["21", "21 день"],['30','30 дней']].map(([v,l])=>`<option value="${v}" ${invite.days===v?'selected':''}>${l}</option>`).join('')}</select>

<label class="field-label" for="inviteComment">Комментарий</label><textarea id="inviteComment" class="field-input" rows="3" data-invite-text="comment" maxlength="500" placeholder="Необязательное сообщение...">${escapeHTML(invite.comment)}</textarea>
 <button class="primary-btn" data-action="invite-preview">Просмотреть ${rules.length?`${rules.length} ${rules.length===1?'правило':rules.length<5?'правила':'правил'}`:'правила'}</button>
 ${invite.preview?renderInvitePreview(rules):''}<p class="hint-text invite-footnote">Демонстрация UI: код не создаётся, сервер не вызывается. Текущий API Conmi принимает только один план на приглашение.</p></section>`;}
function renderInvitePreview(rules){return `<div class="preview-box"><div class="section-title">Выбранные правила ♡</div>${rules.length?`<ul>${rules.map(r=>`<li>${escapeHTML(r)}</li>`).join('')}</ul>`:'<p>Пока нет выбранных ограничений.</p>'}<p>Срок: ${escapeHTML(invite.days)} дн.</p><p>Запросить лимит приложений: ${invite.requestAppLimits?"Да":"Нет"}</p><span class="tag">Только предварительный просмотр</span></div>`;}
function onInviteChange(el){let changed=false;if(el.hasAttribute('data-invite-request')){invite.requestAppLimits=el.checked;changed=true;}else if(el.dataset.rule){invite.types[el.dataset.rule]=el.checked;changed=true;}else if(el.dataset.category){invite.categories[el.dataset.category]=el.checked;changed=true;}else if(el.dataset.limit){invite.limits[el.dataset.limit]=el.value;changed=true;}else if(el.dataset.time){invite[el.dataset.time]=el.value;changed=true;}else if(el.dataset.inviteSelect){invite[el.dataset.inviteSelect]=el.value;changed=true;}if(changed){invite.preview=false;const y=screen.scrollTop;render();screen.scrollTop=y;}return changed;}
