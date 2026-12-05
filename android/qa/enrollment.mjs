import assert from 'node:assert/strict';
import {randomUUID} from 'node:crypto';
import {spawn} from 'node:child_process';
import {once} from 'node:events';
import {mkdtemp,rm} from 'node:fs/promises';
import {tmpdir} from 'node:os';
import {join} from 'node:path';
import {fileURLToPath} from 'node:url';
import {setTimeout as sleep} from 'node:timers/promises';
import net from 'node:net';
import {DatabaseSync} from 'node:sqlite';

const dir=await mkdtemp(join(tmpdir(),'conmi-enrollment-'));
const probe=net.createServer().listen(0,'127.0.0.1');
await once(probe,'listening');
const port=probe.address().port;
await new Promise(resolve=>probe.close(resolve));
const base='http://127.0.0.1:'+port;
let proc;
async function start(extraEnv={}){
  proc=spawn(process.execPath,[fileURLToPath(new URL('../chat-server/server.mjs',import.meta.url))],{
    env:{...process.env,...extraEnv,PORT:String(port),CHAT_DB:join(dir,'chat.sqlite')},stdio:'inherit'});
  for(let i=0;i<100;i++){
    if(proc.exitCode!==null)throw Error('server exited');
    try{if((await fetch(base+'/healthz')).ok)return;}catch{}
    await sleep(30);
  }
  throw Error('server startup timeout');
}
async function stop(){
  if(proc && proc.exitCode===null){const exited=once(proc,'exit');proc.kill();await exited;}
  proc=null;
}
let checks=0;
async function post(path,token,body,status=200){
  const res=await fetch(base+path,{method:'POST',headers:{Authorization:'Bearer '+token},body:JSON.stringify(body)});
  assert.equal(res.status,status,path);
  checks++;
  return res.json();
}
const request=(action,...args)=>post('/enrollment/'+action,...args);
try{
  await start();
  assert.equal((await (await fetch(base+'/healthz')).json()).enrollment,1);
  const host=randomUUID(), strangers=Array.from({length:11},()=>randomUUID());
  const draft={id:randomUUID(),title:'Private title',author:'Host',text:'Terms',plan:{kind:'device',minutes:30,days:1}};
  const {code}=await request('create',host,draft);
  assert.equal((await request('create',host,draft)).code,code);
  assert.deepEqual((await request('list',host,{})).codes,[{id:draft.id,code,title:draft.title,enabled:1}]);
  assert.deepEqual((await request('list',strangers[0],{})).codes,[]);
  const preview=await request('resolve',strangers[0],{code});
  assert.deepEqual(preview,{author:draft.author,text:draft.text,plan:draft.plan});
  const apply=(guest,i)=>request('apply',guest,{code,name:'Participant '+i});
  await Promise.all([...strangers.map(apply),apply(strangers[0],0)]);
  const detail=()=>request('detail',host,{code});
  const rows=(await detail()).applications;
  assert.equal(rows.length,11);
  const ids=strangers.map((_,i)=>rows.find(row=>row.name==='Participant '+i).id);
  const decide=(action,i,status)=>request(action,host,{code,application:ids[i]},status);
  const confirm=(i,status)=>request('confirm',strangers[i],{code,confirmPlan:true},status);
  await confirm(0,409);
  await request('detail',strangers[0],{code},403);
  await request('approve',strangers[0],{code,application:ids[0]},403);
  await Promise.all(ids.slice(0,10).map((_,i)=>decide('approve',i)));
  await decide('approve',10,409);
  assert.equal((await request('status',strangers[10],{code})).state,'pending');
  await decide('reject',9);
  await decide('reject',9);
  await confirm(9,409);
  await decide('approve',10);
  await request('confirm',strangers[0],{code},409);
  await request('disable',strangers[2],{code},403);
  await request('disable',host,{code});
  assert.equal((await detail()).enabled,false);
  assert.equal((await request('list',host,{})).codes[0].enabled,0);
  await request('apply',randomUUID(),{code,name:'Late'},410);
  const [first,retry,second]=await Promise.all([confirm(0),confirm(0),confirm(1)]);
  assert.equal(first.room,retry.room);
  assert.notEqual(first.room,second.room);
  await post('/'+first.room+'/read',strangers[1],{},403);
  await post('/'+second.room+'/send',strangers[0],{id:randomUUID(),text:'private'},403);
  await post('/'+first.room+'/send',host,{id:randomUUID(),text:'Private'});
  await stop();
  await start();
  assert.deepEqual((await post('/'+second.room+'/read',strangers[1],{})).messages,[]);
  assert.equal((await request('status',strangers[1],{code})).room,second.room);
  assert.equal((await request('status',strangers[10],{code})).state,'approved');
  assert.equal((await confirm(0)).room,first.room);
  const chat=await post('/'+first.room+'/read',strangers[0],{});
  assert.equal(chat.messages[0].text,'Private');
  assert.equal(chat.rule.minutes,30);
  assert.equal((await detail()).applications.filter(a=>a.state==='active').length,2);
  // Age just the two target rooms. The normal server cleanup must archive their applications.
  const owner=randomUUID(), guest=randomUUID();
  const fresh=await request('create',owner,{...draft,id:randomUUID()});
  const body={code:fresh.code,name:'Returning participant'};
  const roster=async()=> (await request('detail',owner,body)).applications;
  await request('apply',guest,body);
  const original=(await roster())[0].id;
  await request('approve',owner,{...body,application:original});
  const consent={...body,confirmPlan:true};
  const old=(await request('confirm',guest,consent)).room;
  const peerBefore=await post('/'+second.room+'/read',strangers[1],{});
  await stop();
  const db=new DatabaseSync(join(dir,'chat.sqlite'));
  const stale=Date.now()-365*86400000;
  try{
    db.prepare("UPDATE rooms SET data=json_set(data,'$.touched',?,'$.rule.until',?) WHERE id IN (?,?)")
      .run(stale,stale,old,first.room);
  }finally{db.close();}
  await start({CLEANUP_INTERVAL_MS:'25'});
  for(let i=0;i<80;i++){
    if((await request('status',guest,body)).state==='archived')break;
    await sleep(25);
  }
  assert.equal((await request('status',guest,body)).state,'archived');
  await post('/'+old+'/read',guest,{},404);
  await request('apply',guest,{...body,name:''},400);
  await request('apply',strangers[0],{code,name:'Disabled'},410);
  const retries=await Promise.all([request('apply',guest,body),request('apply',guest,body)]);
  assert.ok(retries.every(a=>a.state==='pending' && a.room===null));
  const pending=await roster();
  assert.equal(pending.length,1);
  assert.notEqual(pending[0].id,original);
  await request('approve',owner,{...body,application:original},404);
  await request('confirm',guest,consent,409);
  await request('approve',owner,{...body,application:pending[0].id});
  const renewed=(await request('confirm',guest,consent)).room;
  assert.notEqual(renewed,old);
  assert.equal((await request('apply',guest,body)).room,renewed);
  assert.equal((await roster()).length,1);
  assert.deepEqual(await post('/'+second.room+'/read',strangers[1],{}),peerBefore);
  console.log(checks+' enrollment HTTP checks passed, including archived reapplication');
}finally{await stop();await rm(dir,{recursive:true,force:true});}
