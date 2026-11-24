const fs=require('fs'),vm=require('vm'),assert=require('assert');
const fixture={apps:[{id:'exe:test',name:'Test app',protect:false,used:120,target:'exe:test',status:'Available',rule:{Enabled:true,Minutes:30,Schedule:false,Start:420,End:1380}}],history:[{day:'2026-11-17',seconds:120}],groups:[],total:120,enabled:false,today:'2026-11-17',current:''};
const els={},events={},saved={},commands=[],session={};const element=()=>({dataset:{},textContent:'',innerHTML:'',hidden:false,open:false,focus(){},insertAdjacentHTML(p,h){this.innerHTML+=h},querySelectorAll(){return[]},showModal(){this.open=true},close(){this.open=false}});
const document={documentElement:{},body:{dataset:{}},querySelector(s){return els[s]??=element()},querySelectorAll(){return[]},addEventListener(n,f){(events[n]??=[]).push(f)}};
const ctx=vm.createContext({document,crypto:require('crypto').webcrypto,localStorage:{getItem:k=>saved[k]||null,setItem:(k,v)=>saved[k]=v},sessionStorage:{getItem:k=>session[k],setItem:(k,v)=>session[k]=v},location:{hash:'#test-token',pathname:'/'},history:{replaceState(){}},setTimeout(){},setInterval(){},window:{},fetch:async(url,o)=>{if(url.includes('command')){commands.push(JSON.parse(o.body));return{ok:true,json:async()=>({ok:true})}}return{ok:true,json:async()=>structuredClone(fixture)}}});
const run=s=>vm.runInContext(s,ctx);
(async()=>{
for(const f of ['friendly.js','proposals.js','live.js'])run(fs.readFileSync(__dirname+'/'+f,'utf8'));
const liveClick=events.click.at(-1);await new Promise(r=>setImmediate(r));
assert.equal(session['conmi-live-token'],'test-token');assert.equal(run('durationText(0)'),'0 мин');assert.equal(run('durationText(30)'),'Меньше минуты');
run("page='limits';render()");assert(els.main.innerHTML.includes('Test app'));assert(els.main.innerHTML.includes('data-app-id="exe:test"'));assert(!els.main.innerHTML.includes('Discord'));
const fields={'.live-from':{value:'23:00'},'.live-to':{value:'07:00'},'.live-limit':{value:'30'},'.live-enabled':{checked:false},'.live-night':{checked:true}};
const row={dataset:{appId:'exe:test'},querySelector:s=>fields[s]},b={dataset:{live:'save-rule'},closest:()=>row,disabled:false};await liveClick({target:{closest:()=>b}});
assert.equal(commands[0].minutes,0,'schedule alone must not enable daily quota');assert.equal(commands[0].start,420);assert.equal(commands[0].end,1380);assert.equal(commands[0].id,'exe:test');
run(fs.readFileSync(__dirname+'/BrowserGuard/policy.js','utf8'));run(fs.readFileSync(__dirname+'/browser.js','utf8'));
for(const page of ['home','settings','limits','night','adult','blur','tasks','protect','browser']){run("page="+JSON.stringify(page)+";render()");assert(els.main.innerHTML.length>100,page)}
run("page='tasks';render()");assert(els.main.innerHTML.includes('data-browser="days"'));assert(els.main.innerHTML.includes('max="30"'));assert(els.main.innerHTML.includes('id="browser-recipient"'));run("state.lang='en';render()");assert(els.main.innerHTML.includes('Recipient code from extension'));
console.log('PASS: Live routes RU/EN, real app rendering, stable IDs, independent night schedule, 1-30 day browser tasks, token persistence. Stub DOM only, no visual/browser interaction verification.');
})().catch(e=>{console.error(e);process.exitCode=1});
