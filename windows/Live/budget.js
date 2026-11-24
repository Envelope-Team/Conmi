const renderWithAppRules = render;
render = function () {
  renderWithAppRules();
  const strict = live.strict;
  const budget = strict ? {Minutes:strict.Minutes,UsedSeconds:strict.Seconds,Day:strict.Day,ReleasedDay:null} : live.budget;
  if (!budget) return;
  const left = Math.max(0, Math.ceil(budget.Minutes - budget.UsedSeconds / 60));
  if (page === 'home' && budget.Minutes) {
    const ring = document.querySelector('main .ring');
    const heading = document.querySelector('main h1');
    if (ring && heading) {
      heading.textContent = L('Осталось за компьютером сегодня', 'Computer time remaining today');
      ring.querySelector('strong').textContent = formatMinutes(left) || '0';
      ring.querySelector('.arc').style.strokeDasharray = (654 * left / budget.Minutes) + ' 654';
      const note = ring.parentElement.querySelector('p.muted');
      if (note) note.textContent = budget.ReleasedDay === budget.Day
        ? L('Перерыв снят до завтра', 'Break released until tomorrow')
        : L('Дневной лимит', 'Daily limit') + ' · ' + formatMinutes(budget.Minutes);
    }
  }
  if (page !== 'limits') return;
  if (strict) {
    document.querySelector('.heading').insertAdjacentHTML('afterend', '<section class="card"><strong>'+L('Строгий дневной лимит','Strict daily limit')+'</strong><p>'+formatMinutes(strict.Minutes)+'</p><p>'+L('За 5 минут Windows напомнит сохранить документы.','Windows will remind you to save five minutes before sign-out.')+'</p></section>');
    return;
  }
  if (budget.Frozen) {
    const until = new Date(budget.PeriodEnd).toLocaleString();
    document.querySelector('.heading').insertAdjacentHTML('afterend', '<section class="card"><strong>'+L('Настройки закрыты до ','Settings locked until ')+until+'</strong><p>'+L('Лимит на день','Daily limit')+' · '+formatMinutes(budget.Minutes)+'</p></section>');
    document.querySelectorAll('.live-app input,.live-app button,[data-live="group"],[data-live="ungroup"]').forEach(el=>el.disabled=true);
    return;
  }
  const minutes = budget.Minutes || 480;
  document.querySelector('.heading').insertAdjacentHTML('afterend', `<section class="card live-app">
    <strong>${L('Весь компьютер','Whole computer')}</strong>
    <label><input id="pc-on" type="checkbox" ${budget.Minutes?'checked':''}> ${L('Дневной лимит','Daily limit')}</label>
    <input aria-label="${L('Время за компьютером','Computer time')}" type="range" id="pc-time" min="15" max="480" step="15" value="${minutes}">
    <output id="pc-value">${formatMinutes(minutes)}</output>
    <label><input type="checkbox" id="pc-idle" ${budget.SkipIdle?'checked':''}> ${L('Пропускать простой, учитывать воспроизведение','Skip idle time, count media playback')}</label><small>${L('Считаем время разблокированного сеанса, включая видео и чтение. В конце откроется экран перерыва.','Counts unlocked time including playback and reading. A break screen opens at the limit.')}</small>
    <label for="pc-days">${L('На какой срок закрыть настройки?','How long should settings stay locked?')}</label>
    <input id="pc-days" type="range" min="1" max="30" step="1" value="1">
    <output id="pc-length" for="pc-days">${L('1 день','1 day')}</output>
    <button id="pc-save">${t('Сохранить')}</button></section>`);
};
document.addEventListener('input', e => {
  if (e.target.id === 'pc-days') document.querySelector('#pc-length').textContent=L('Дней: ','Days: ')+e.target.value;
  if (e.target.id === 'pc-time') document.querySelector('#pc-value').textContent = formatMinutes(+e.target.value);
});
document.addEventListener('click', async e => {
  if (e.target.id !== 'pc-save') return;
  try {
    const days=+document.querySelector('#pc-days').value;
    if(document.querySelector('#pc-on').checked && !confirm(L('Сохранить правила и закрыть их изменение до ','Save rules and lock changes until ')+new Date(Date.now()+days*86400000).toLocaleString()+'?'))return;
    await liveCommand({op:'budget',days, skipIdle:document.querySelector('#pc-idle').checked, minutes:document.querySelector('#pc-on').checked ? +document.querySelector('#pc-time').value : 0});
    render();
    notify(t('Настройки сохранены'));
  } catch (error) { notify(error.message); }
});
render();

