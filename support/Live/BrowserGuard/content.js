// No browsing history, page text, passwords or media are sent anywhere.
let conmiPolicy=null,conmiStyle=null,conmiCurtain=null;
function conmiApply(){
 if(!document.documentElement)return;
 const active=ConmiPolicy.active(conmiPolicy),night=active&&ConmiPolicy.atNight(conmiPolicy);
 if(!conmiStyle||!conmiStyle.isConnected){conmiStyle=document.createElement('style');document.documentElement.append(conmiStyle);}
 const css=active&&ConmiPolicy.blurActive(conmiPolicy)?'img,video { filter: blur('+[4,10,20][conmiPolicy.level]+'px) !important; }':'';
 if(conmiStyle.textContent!==css)conmiStyle.textContent=css;
 if(night){if(!conmiCurtain||!conmiCurtain.isConnected){conmiCurtain=document.createElement('div');conmiCurtain.style.cssText='position:fixed!important;inset:0!important;z-index:2147483647!important;display:grid!important;place-items:center!important;background:#eef7ff!important;color:#12386c!important;font:20px system-ui!important;text-align:center!important;padding:32px!important;';const text=document.createElement('div');text.textContent='Conmi · Время отдыха. Настройки и аварийный выход — через значок Conmi в панели расширений.';conmiCurtain.attachShadow({mode:'closed'}).append(text);document.documentElement.append(conmiCurtain);}}
 else if(conmiCurtain){conmiCurtain.remove();conmiCurtain=null;}
}
chrome.storage.local.get('policy').then(({policy})=>{conmiPolicy=policy;conmiApply();});
chrome.storage.onChanged.addListener((changes,area)=>{if(area==='local'&&changes.policy){conmiPolicy=changes.policy.newValue;conmiApply();}});
document.addEventListener('DOMContentLoaded',conmiApply);setInterval(conmiApply,1000);
