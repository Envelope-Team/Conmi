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
