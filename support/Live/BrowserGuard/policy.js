(function(root){
'use strict';
const DAY=86400000;
const defaults={adult:false,blur:false,level:1,night:false,from:'23:00',to:'07:00',days:1,domains:['pornhub.com','xvideos.com','xnxx.com','xhamster.com','redtube.com','youporn.com']};
const time=s=>typeof s==='string'&&/^([01]\d|2[0-3]):[0-5]\d$/.test(s);
function domain(s){if(typeof s!=='string')throw Error('Неверный домен');s=s.trim().toLowerCase();if(s.length>253||!s.includes('.')||!s.split('.').every(p=>/^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$/.test(p))||/^\d+(\.\d+){3}$/.test(s)||s.endsWith('.localhost'))throw Error('Нужен домен без https:// и пути: '+s);return s;}
function validate(p){if(!p||typeof p.adult!=='boolean'||typeof p.blur!=='boolean'||typeof p.night!=='boolean'||![0,1,2].includes(p.level)||!Number.isInteger(p.days)||p.days<1||p.days>30||!time(p.from)||!time(p.to)||p.from===p.to||!Array.isArray(p.domains)||p.domains.length>500)throw Error('Проверьте срок, время и силу размытия');const domains=[...new Set(p.domains.map(domain))];if(p.adult&&!domains.length)throw Error('Добавьте хотя бы один домен');if(p.blurSchedule&&(!time(p.blurFrom)||!time(p.blurTo)||p.blurFrom===p.blurTo))throw Error("Проверьте время размытия");return{blurSchedule:!!p.blurSchedule,blurFrom:p.blurFrom||"21:00",blurTo:p.blurTo||"07:00",adult:p.adult,blur:p.blur,level:p.level,night:p.night,from:p.from,to:p.to,days:p.days,domains};}
function start(p,now=Date.now()){return{...validate(p),startedAt:now,until:now+p.days*DAY,enabled:true};}
function active(p,now=Date.now()){return !!(p&&p.enabled&&Number.isFinite(p.until)&&Number.isFinite(p.startedAt)&&now>=p.startedAt&&now<p.until);}
function atNight(p,now=Date.now()){if(!active(p,now)||!p.night)return false;const d=new Date(now),m=d.getHours()*60+d.getMinutes(),n=s=>Number(s.slice(0,2))*60+Number(s.slice(3)),from=n(p.from),to=n(p.to);return from<to?m>=from&&m<to:m>=from||m<to;}
function blurActive(p,now=Date.now()){
 if(!active(p,now)||!p.blur)return false;
 if(!p.blurSchedule)return true;
 const d=new Date(now), local=String(d.getHours()).padStart(2,'0')+':'+String(d.getMinutes()).padStart(2,'0');
 return p.blurFrom<p.blurTo ? local>=p.blurFrom&&local<p.blurTo : local>=p.blurFrom||local<p.blurTo;
}
function rules(p,now=Date.now()){if(!active(p,now))return[];const list=[];if(p.adult)list.push({id:1,priority:1,action:{type:'block'},condition:{requestDomains:p.domains,excludedRequestDomains:['support.pleta.workers.dev']}});if(atNight(p,now))list.push({id:2,priority:1,action:{type:'block'},condition:{regexFilter:'^https?://',excludedRequestDomains:['localhost','127.0.0.1','support.pleta.workers.dev']}});return list;}
const api={blurActive,defaults,validate,start,active,atNight,rules,DAY};if(typeof module!=='undefined')module.exports=api;else root.ConmiPolicy=api;
})(globalThis);
