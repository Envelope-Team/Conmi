import {randomUUID} from 'node:crypto';
export function rules(room, action, body, owner) {
  if(!room.guest) return 409;
  if(action==='catalog') {
    if(owner || !Array.isArray(body.apps) || body.apps.length>500) return 400;
    const seen=new Set();
    if(body.apps.some(a=>!a || typeof a.id!=='string' || !/^[a-zA-Z0-9_.]{1,180}$/.test(a.id) || seen.has(a.id) || !seen.add(a.id) || typeof a.name!=='string' || !a.name.length || a.name.length>100 || !['Мессенджеры','Соцсети','Игры','Видео','Браузеры','Другие'].includes(a.group))) return 400;
    room.apps=body.apps.map(({id,name,group})=>({id,name,group}));
    if(room.rule?.state==='pending' && ['apps','block'].includes(room.rule.kind)) delete room.rule;
  } else if(action==='propose'){
    if(!owner || room.rule?.state==='pending' || room.rule?.until>Date.now())return 409;
    const {kind,days,minutes,start,end,note,ids}=body;
    if(!['text','apps','internet','night','block','device'].includes(kind)||!Number.isInteger(days)||days<1||days>30||typeof note!=='string'||note.length>500)return 400;
    let rule={kind,days,note,id:randomUUID(),state:'pending'};
    if(['apps','block'].includes(kind)){
      if(!Array.isArray(ids)||!ids.length||ids.length>100||!Number.isInteger(minutes)||minutes<15||minutes>840)return 400;
      rule.apps=(room.apps||[]).filter(a=>ids.includes(a.id));
      if(rule.apps.length!==ids.length)return 400;
      rule.minutes=minutes;
    }else if(kind==='device'){if(!Number.isInteger(minutes)||minutes<15||minutes>840)return 400;rule.minutes=minutes;}else if(kind!=='text'){
      if(![start,end].every(t=>typeof t==='string' && /^([01]\d|2[0-3]):[0-5]\d$/.test(t))||start===end)return 400;
      Object.assign(rule,{start,end});
    }else if(!note.trim())return 400;
    room.rule=rule;
  }else if(action==='decide'){
    const rule=room.rule;
    if(owner || !rule || rule.id!==body.id || rule.state!=='pending'||typeof body.accept!=='boolean')return 409;
    rule.state=body.accept?'accepted':'declined';
    if(body.accept){rule.since=Date.now();rule.until=rule.since+(rule.kind==='block'?rule.minutes*60000:rule.days*86400000);}
  }
  return 200;
}

// Version 1 of the invitation envelope. Single-plan clients retain their original contract.


const groups = ['Мессенджеры','Соцсети','Игры','Видео','Браузеры','Другие','Медиа','Шопинг','Все приложения'];
const validMinutes = n => Number.isInteger(n) && n >= 15 && n <= 840 && n % 15 === 0;
const validTime = t => typeof t === 'string' && /^([01]\d|2[0-3]):[0-5]\d$/.test(t);

export function validBundle(plan) {
  if (plan?.kind !== 'bundle' || plan.version !== 1 || !Number.isInteger(plan.days) ||
      plan.days < 1 || plan.days > 30 || !Array.isArray(plan.items) ||
      !plan.items.length || plan.items.length > groups.length+3) return false;
  const seen = new Set();
  return plan.items.every(item => {
    if (!item || typeof item !== 'object') return false;
    const key = item.kind === 'apps' ? 'apps:'+item.group : item.kind;
    if (seen.has(key)) return false;
    seen.add(key);
    if (item.kind === 'apps') return groups.includes(item.group) && validMinutes(item.minutes);
    if (item.kind === 'device') return validMinutes(item.minutes);
    if (item.kind === 'night') return validTime(item.start) && validTime(item.end) && item.start !== item.end;
    return item.kind === 'connect';
  });
}

export function acceptBundle(plan, body, note, now) {
  if (!validBundle(plan) || body.bundleVersion !== 1 || body.confirmPlan !== true) return null;
  const apps = body.apps;
  if (!Array.isArray(apps) || apps.length > 500) return null;
  const requested = plan.items.filter(i => i.kind === 'apps').map(i => i.group);
  const seen = new Set();
  for (const a of apps) {
    if (!a || typeof a.id !== 'string' || !/^[a-zA-Z0-9_.]{1,180}$/.test(a.id) || seen.has(a.id) ||
        typeof a.name !== 'string' || !a.name || a.name.length > 100 || !groups.slice(0,-1).includes(a.group) ||
        !(requested.includes(a.group) || requested.includes('Все приложения'))) return null;
    seen.add(a.id);
  }
  const timing={days:plan.days,since:now,until:now+plan.days*86400000,state:'accepted'};
  const items=[];
  for (const item of plan.items) {
    if (item.kind === 'connect') continue; // Catalog sharing is always a separate participant action.
    const rule={...timing,id:randomUUID(),kind:item.kind};
    if (item.kind === 'apps') {
      rule.group=item.group;
      rule.apps=apps.filter(a=>item.group==='Все приложения'||a.group===item.group).map(({id,name,group})=>({id,name,group}));
      if (!rule.apps.length) return null;
    }
    if (item.kind === 'apps' || item.kind === 'device') rule.minutes=item.minutes;
    if (item.kind === 'night') Object.assign(rule,{start:item.start,end:item.end});
    items.push(rule);
  }
  return {...timing,kind:'bundle',id:randomUUID(),note,items};
}