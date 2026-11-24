const assert=require('assert'),fs=require('fs'),vm=require('vm'),p=require('./BrowserGuard/policy.js');
let count=0;function check(name,fn){fn();console.log('PASS '+name);count++;}
const now=new Date(2026,0,1,23,0).getTime(),input={...p.defaults,adult:true,blur:true,night:true,days:30};
check('bounds 1 to 30 days',()=>{assert.throws(()=>p.start({...input,days:0}));assert.throws(()=>p.start({...input,days:31}));assert.throws(()=>p.start({...input,days:1.5}));assert.equal(p.start(input,now).until-now,30*p.DAY);});
check('no activation from draft/import',()=>{assert(!p.active(input,now));assert.deepEqual(p.rules(input,now),[])});
check('midnight schedule',()=>{const s=p.start(input,now);assert(p.atNight(s,now));assert(p.atNight(s,now+7*3600000));assert(!p.atNight(s,now+8*3600000));assert.equal(p.rules(s,now).length,2);assert.equal(p.rules(s,now+8*3600000).length,1)});
check('independent media window and legacy policy',()=>{
 const scheduled=p.start({...input,blurSchedule:true,blurFrom:'22:00',blurTo:'06:00'},now);
 assert(p.blurActive(scheduled,now));assert(!p.blurActive(scheduled,now+7*3600000));
 assert(p.blurActive(p.start(input,now),now+7*3600000));assert(!p.blurActive(scheduled,scheduled.until));
});
check('daytime schedule',()=>{const n=new Date(2026,0,2,12,0).getTime(),s=p.start({...input,from:'12:00',to:'14:00'},n);assert(p.atNight(s,n));assert(!p.atNight(s,n+2*3600000))});
check('expiry and backward clock fail open',()=>{const s=p.start(input,now);assert(!p.active(s,s.until));assert.deepEqual(p.rules(s,s.until),[]);assert(!p.active(s,now-1))});
check('domain validation and deduplication',()=>{assert.throws(()=>p.validate({...input,domains:['https://example.com/x']}));assert.throws(()=>p.validate({...input,domains:['127.0.0.1']}));assert.throws(()=>p.validate({...input,domains:[]}));assert.deepEqual(p.validate({...input,domains:['Example.COM','example.com']}).domains,['example.com']);});
check('loopback excluded from night blocking',()=>{assert(p.rules(p.start(input,now),now)[1].condition.excludedRequestDomains.includes('127.0.0.1'))});
check('emergency stop disables all rules',()=>{assert.deepEqual(p.rules({...p.start(input,now),enabled:false},now),[])});
// Execute real worker logic against a simulated extension API, never a browser profile.
(async()=>{let data={},rules=[],listener,badge='';const chrome={runtime:{id:'test',getURL:s=>'chrome-extension://test/'+s,onMessage:{addListener:f=>listener=f},onStartup:{addListener(){}},onInstalled:{addListener(){}}},storage:{local:{async get(){return structuredClone(data)},async set(x){Object.assign(data,structuredClone(x))}}},declarativeNetRequest:{async getSessionRules(){return rules},async updateSessionRules(x){rules=x.addRules||[]}},action:{async setBadgeText(x){badge=x.text},async setBadgeBackgroundColor(){}},alarms:{async create(){},onAlarm:{addListener(){}}}};
const ctx=vm.createContext({chrome,crypto:require('crypto').webcrypto,ConmiPolicy:p,importScripts(){},console});vm.runInContext(fs.readFileSync(__dirname+'/BrowserGuard/worker.js','utf8'),ctx);await vm.runInContext('serial',ctx);
const call=m=>new Promise(resolve=>listener(m,{id:'test',url:'chrome-extension://test/popup.html'},resolve));
check('client code persisted on initialization',()=>assert(/^[A-F0-9]{16}$/.test(data.clientCode)));
let pageReply=false;listener({op:'save',policy:input},{id:'test',url:'https://example.com'},()=>pageReply=true);await vm.runInContext('serial',ctx);check('page cannot accept rules',()=>{assert(!pageReply);assert(!data.policy)});
assert((await call({op:'save',policy:input})).ok);check('popup consent applies policy',()=>{assert(data.policy.enabled);assert(rules.length>0);assert.equal(badge,'ON')});
assert((await call({op:'stop'})).ok);check('emergency removes browser rules and disables saved policy',()=>{assert(!data.policy.enabled);assert.equal(rules.length,0);assert.equal(badge,'')});
const r=await call({op:'save',policy:{...input,days:999}});check('invalid task rejected',()=>assert(!r.ok));
console.log(count+' Browser Guard checks PASS. Chrome/Edge installation, real blocking, and visuals NOT tested.');
})().catch(e=>{console.error(e);process.exitCode=1});
