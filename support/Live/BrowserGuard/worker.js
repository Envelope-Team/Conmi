importScripts('policy.js');
let serial=Promise.resolve();
function queue(fn){const p=serial.then(fn);serial=p.catch(()=>{});return p;}
async function reconcile(){const {policy}=await chrome.storage.local.get('policy');const old=await chrome.declarativeNetRequest.getSessionRules(),next=ConmiPolicy.rules(policy);if(JSON.stringify(old)!==JSON.stringify(next))await chrome.declarativeNetRequest.updateSessionRules({removeRuleIds:old.map(r=>r.id),addRules:next});await chrome.action.setBadgeText({text:ConmiPolicy.active(policy)?'ON':''});await chrome.action.setBadgeBackgroundColor({color:'#168dff'});return policy;}
async function stop(){// Remove blocking first, even if storage is unavailable.
 const old=await chrome.declarativeNetRequest.getSessionRules();await chrome.declarativeNetRequest.updateSessionRules({removeRuleIds:old.map(r=>r.id)});const {policy}=await chrome.storage.local.get('policy');await chrome.storage.local.set({policy:{...policy,enabled:false}});await chrome.action.setBadgeText({text:''});
}
chrome.runtime.onMessage.addListener((msg,sender,reply)=>{
 // Only our popup can change a policy. A page/content script cannot approve one.
 if(sender.id!==chrome.runtime.id||sender.url!==chrome.runtime.getURL('popup.html'))return;
 queue(async()=>{if(msg.op==='support')return await openTicket();if(msg.op==='save'){if(ConmiPolicy.active((await chrome.storage.local.get('policy')).policy))throw Error('Правила уже действуют');const policy=ConmiPolicy.start(msg.policy);await chrome.storage.local.set({policy});await reconcile();return{ok:true,policy};}if(msg.op==='stop'){await stop();return{ok:true};}if(msg.op==='state'){await reconcile();return{ok:true,...await chrome.storage.local.get(['policy','clientCode'])};}throw Error('Unknown action');}).then(reply,async e=>{reply({ok:false,error:e.message});});return true;
});
async function init(){const {clientCode}=await chrome.storage.local.get('clientCode');if(!clientCode)await chrome.storage.local.set({clientCode:Array.from(crypto.getRandomValues(new Uint8Array(8)),b=>b.toString(16).padStart(2,'0')).join('').toUpperCase()});await chrome.alarms.create('conmi-tick',{periodInMinutes:0.5});await reconcile();}
chrome.alarms.onAlarm.addListener(()=>queue(async()=>{await reconcile();await pollTicket()}).catch(console.error));
chrome.runtime.onStartup.addListener(()=>queue(init).catch(console.error));
chrome.runtime.onInstalled.addListener(()=>queue(init).catch(console.error));
queue(init).catch(console.error);

const endpoint='https://support.pleta.workers.dev/api/';
async function openTicket(){
 const {policy,clientCode,ticket}=await chrome.storage.local.get(['policy','clientCode','ticket']);
 if(!ConmiPolicy.active(policy))throw Error('Для общих вопросов откройте сайт поддержки. Код выдаётся для действующих правил.');
 if(ticket?.session===policy.startedAt)return {ok:true,key:ticket.id+'.'+ticket.reader};
 const res=await fetch(endpoint+'request',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({client:clientCode,session:policy.startedAt,expires:policy.until}),signal:AbortSignal.timeout(6000)});
 if(!res.ok)throw Error('Сайт временно недоступен');
 const t=await res.json();await chrome.storage.local.set({ticket:{...t,session:policy.startedAt}});
 return {ok:true,key:t.id+'.'+t.reader};
}
async function pollTicket(){
 const {policy,ticket}=await chrome.storage.local.get(['policy','ticket']);
 if(!ticket||ticket.session!==policy?.startedAt||Date.now()>=policy.until)return;
 const options={headers:{Authorization:'Bearer '+ticket.device},signal:AbortSignal.timeout(6000)};
 const query='?id='+encodeURIComponent(ticket.id);
 const res=await fetch(endpoint+'status'+query,options);if(!res.ok)return;
 const state=await res.json();if(state.state!=='requested'||state.session!==String(policy.startedAt))return;
 await stop();
 const ack=await fetch(endpoint+'ack'+query,{...options,method:'POST'});
 if(ack.ok)await chrome.storage.local.remove('ticket');
}
