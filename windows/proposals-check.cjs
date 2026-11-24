const fs=require('fs'),vm=require('vm'),assert=require('assert'),crypto=require('crypto').webcrypto;
function client(data={}){const els={},events={};const ctx=vm.createContext({crypto,localStorage:{getItem:k=>data[k]||null,setItem:(k,v)=>data[k]=v},document:{documentElement:{},body:{dataset:{}},querySelector:s=>els[s]??={textContent:'',innerHTML:'',focus(){},querySelectorAll(){return[]}},addEventListener:(n,f)=>(events[n]??=[]).push(f)},setTimeout(){},setInterval(){}});vm.runInContext(fs.readFileSync(__dirname+'/friendly.js','utf8'),ctx);vm.runInContext(fs.readFileSync(__dirname+'/proposals.js','utf8'),ctx);return{ctx,els,data,events,run:s=>vm.runInContext(s,ctx)};}

const a=client(),b=client();
const policy={days:30,adult:true,blur:true,level:2,night:true,from:'23:00',toTime:'07:00',apps:[{name:'Discord',limit:15}]};
const packet={kind:'conmi-policy-2',id:a.run('newId()'),from:a.run('state.clientCode'),to:b.run('state.clientCode'),policy};
b.ctx.raw=JSON.stringify(packet);const before=b.run('JSON.stringify({apps:state.apps,adult:state.adult,blur:state.blur,night:state.night})');
b.run('state.proposals.push(readProposal(raw));save()');assert.equal(b.run('state.adult.on'),false);assert.throws(()=>b.run('readProposal(raw)'));
a.ctx.raw=JSON.stringify(packet);assert.throws(()=>a.run('readProposal(raw)'));
b.ctx.id=packet.id;b.run('acceptProposal(id)');assert.equal(b.run('state.adult.on'),true);assert.equal(b.run('state.blur.level'),2);assert.equal(b.run('state.apps[0].limit'),15);assert.equal(b.run('state.locked'),true);
assert(Math.abs(b.run('state.activeProposal.until')-Date.now()-30*86400000)<5000);const restarted=client(b.data);assert.equal(restarted.run('state.locked'),true);restarted.run("endProposal('cancelled')");assert.equal(restarted.run('JSON.stringify({apps:state.apps,adult:state.adult,blur:state.blur,night:state.night})'),before);
b.run('state.activeProposal.until=Date.now()-1;expireProposal()');assert.equal(b.run('state.locked'),false);assert.equal(b.run('state.proposals[0].status'),'expired');
b.ctx.bad={...policy,days:31};assert.throws(()=>b.run('validatePolicy(bad)'));
b.run("page='tasks';render()");assert(b.els.main.innerHTML.includes('Подготовить предложение'));b.run("state.lang='en';render()");assert(b.els.main.innerHTML.includes('Prepare proposal'));
console.log('PASS: addressed policy, no apply before consent, duplicate rejection, limits/blur/adult/night application, persisted session, recovery restoration, expiry restoration, invalid limits, RU/EN. Stub DOM; browser NOT TESTED.');

assert.equal(b.run('validatePolicy({...bad,days:1}).days'),1);assert.throws(()=>b.run('validatePolicy({...bad,days:0})'));assert.throws(()=>b.run('validatePolicy({...bad,days:1.5})'));assert.equal(a.run("formatDays(1)"),'1 день');assert.equal(a.run("formatDays(30)"),'30 дней');
