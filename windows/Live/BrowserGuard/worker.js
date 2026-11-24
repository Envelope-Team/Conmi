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
 queue(async()=>{if(msg.op==='save'){const policy=ConmiPolicy.start(msg.policy);await chrome.storage.local.set({policy});await reconcile();return{ok:true,policy};}if(msg.op==='stop'){await stop();return{ok:true};}if(msg.op==='state'){await reconcile();return{ok:true,...await chrome.storage.local.get(['policy','clientCode'])};}throw Error('Unknown action');}).then(reply,async e=>{if(msg.op==='save')try{await stop();}catch{}reply({ok:false,error:e.message});});return true;
});
async function init(){const {clientCode}=await chrome.storage.local.get('clientCode');if(!clientCode)await chrome.storage.local.set({clientCode:Array.from(crypto.getRandomValues(new Uint8Array(8)),b=>b.toString(16).padStart(2,'0')).join('').toUpperCase()});await chrome.alarms.create('conmi-tick',{periodInMinutes:0.5});await reconcile();}
chrome.alarms.onAlarm.addListener(()=>queue(reconcile).catch(console.error));
chrome.runtime.onStartup.addListener(()=>queue(init).catch(console.error));
chrome.runtime.onInstalled.addListener(()=>queue(init).catch(console.error));
queue(init).catch(console.error);
