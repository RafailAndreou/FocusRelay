// Copyright 2026 Rafail Andreou. SPDX-License-Identifier: GPL-2.0-only
import test from 'node:test';
import assert from 'node:assert/strict';
import {DatabaseSync} from 'node:sqlite';
import {readFileSync,readdirSync} from 'node:fs';
import worker,{sign,tools} from '../src/worker.mjs';
import {emptyModes,mutateModes,evaluateModes} from '../src/device-modes.mjs';
import {queryEvents,saveEvents,validateEvents,validateUsage,validateModeReport} from '../src/mode-protocol.mjs';
const now=Date.parse('2026-10-30T10:00:00Z');
const apps=[{packageName:'com.example.chat',label:'Chat'},{packageName:'com.example.video',label:'Video'},{packageName:'com.example.mail',label:'Mail'}];
const eligible=new Set(apps.map(x=>x.packageName));
const template=(s,extra={})=>mutateModes(s,'create_device_mode',{name:'Thesis',mode:'allow_list',allowedPackages:[apps[0].packageName],durationMinutes:90,...extra},apps,now).item;
const activate=(s,t,extra={})=>mutateModes(s,'activate_device_mode',{id:t.id,...extra},apps,now).item;
test('allow-list resolves a dynamic eligible complement, not a static stored blocked list',()=>{
 const s=emptyModes(),t=template(s),i=activate(s,t);assert.deepEqual(i.blockedPackages,[]);
 assert.deepEqual([...evaluateModes(s,eligible,now).blocks.keys()].sort(),[apps[1].packageName,apps[2].packageName].sort());
 const changed=new Set([apps[0].packageName,'com.new.optedin']);assert.deepEqual([...evaluateModes(s,changed,now).blocks.keys()],['com.new.optedin']);
});
test('block-list restricts only explicitly opted-in eligible packages; protected apps are absent',()=>{
 const s=emptyModes(),t=template(s,{mode:'block_list',allowedPackages:[],packages:[apps[1].packageName]});activate(s,t);
 assert.equal(evaluateModes(s,new Set([apps[0].packageName]),now).blocks.size,0);
 assert.equal(evaluateModes(s,eligible,now).blocks.size,1);
 assert.throws(()=>template(emptyModes(),{mode:'block_list',allowedPackages:[],packages:['com.android.settings']}));
});
test('activation can override access mode and remains independent of template edits/deletion',()=>{
 const s=emptyModes(),t=template(s),i=activate(s,t,{blockedPackages:[apps[2].packageName],durationMinutes:10});
 assert.equal(i.mode,'block_list');assert.equal(i.expiresAtMs,now+600000);
 mutateModes(s,'delete_device_mode',{id:t.id},apps,now);assert.equal(evaluateModes(s,eligible,now).states[0].phase,'active');
});
test('exceptions expire automatically and never release another overlapping mode',()=>{
 const s=emptyModes(),t=template(s),a=activate(s,t),b=activate(s,t);
 const ex=mutateModes(s,'grant_temporary_app_access',{instanceId:a.id,packageName:apps[1].packageName,durationMinutes:10},apps,now).item;
 assert.equal(evaluateModes(s,eligible,now+1000).blocks.has(apps[1].packageName),true);
 mutateModes(s,'stop_device_mode',{instanceId:b.id},apps,now+1000);
 assert.equal(evaluateModes(s,eligible,now+2000).blocks.has(apps[1].packageName),false);
 assert.equal(evaluateModes(s,eligible,ex.untilMs).blocks.has(apps[1].packageName),true);
 assert.equal(evaluateModes(s,eligible,now+2000).nextTransitionMs,ex.untilMs);
});
test('pause/resume never extends expiry and local tombstones defeat redelivery',()=>{
 const s=emptyModes(),i=activate(s,template(s));const end=i.expiresAtMs;
 mutateModes(s,'pause_device_mode',{instanceId:i.id},apps,now+1);assert.equal(evaluateModes(s,eligible,now+2).blocks.size,0);
 mutateModes(s,'resume_device_mode',{instanceId:i.id},apps,now+3);assert.equal(i.expiresAtMs,end);
 assert.equal(evaluateModes(s,eligible,now+4,new Set([i.id])).blocks.size,0);
 assert.equal(evaluateModes(s,eligible,end).blocks.size,0);
});
test('sequences are contiguous absolute snapshots and can transition offline after reboot',()=>{
 const s=emptyModes(),a=template(s),b=template(s,{name:'Programming',allowedPackages:[apps[2].packageName]});
 const result=mutateModes(s,'create_mode_sequence',{name:'Day',startAt:new Date(now).toISOString(),steps:[{modeId:a.id,durationMinutes:60},{modeId:b.id,durationMinutes:30}]},apps,now).item;
 assert.equal(result.instances[1].timing.startAtMs,result.instances[0].expiresAtMs);
 const persisted=JSON.parse(JSON.stringify(s));assert.equal(evaluateModes(persisted,eligible,now+3600000).states[1].phase,'active');
 assert.equal(evaluateModes(persisted,eligible,now+5400000).blocks.size,0);
});
test('recurring activations reuse DST-aware timing and expire their finite lease',()=>{
 const s=emptyModes(),t=template(s,{durationMinutes:undefined,timing:{type:'weekly',timeZone:'Europe/Helsinki',daysOfWeek:[1,2,3,4,5],startTime:'09:00',endTime:'14:00'}});const i=activate(s,t);
 assert.equal(evaluateModes(s,eligible,now).states[0].phase,'active');
 assert.equal(evaluateModes(s,eligible,i.expiresAtMs).blocks.size,0);
});
test('malformed commands, empty allow-lists, mixed modes and unsafe action values are rejected',()=>{
 for(const extra of [{allowedPackages:[]},{mode:'oops'},{brightness:0},{ringtoneVolume:0},{dnd:'yes'},{allowedPackages:['bad package']},{notificationPolicy:'read_notifications'},{durationMinutes:10081}])assert.throws(()=>template(emptyModes(),extra));
 const s=emptyModes(),t=template(s);
 assert.throws(()=>activate(s,t,{until:new Date(now+10000).toISOString(),durationMinutes:2}));
 assert.throws(()=>activate(s,t,{alarmTime:new Date(now+2*86400000).toISOString()}));
});
class D1{
 constructor(){this.db=new DatabaseSync(':memory:');for(const f of readdirSync(new URL('../migrations/',import.meta.url)).filter(f=>f.endsWith('.sql')).sort())this.db.exec(readFileSync(new URL('../migrations/'+f,import.meta.url),'utf8'));}
 prepare(sql){const stmt=this.db.prepare(sql);let v=[];const q={bind(...x){v=x;return q;},async first(){return stmt.get(...v)||null;},async run(){return {meta:{changes:Number(stmt.run(...v).changes)}};}};return q;}
 async batch(a){return Promise.all(a.map(q=>q.run()));}
}
const origin='https://focusrelay.example.workers.dev';
const env=()=>({DB:new D1(),OWNER_SECRET:'owner_'+ 'a'.repeat(40),DEVICE_TOKEN:'device_'+ 'b'.repeat(40),AUTH_SECRET:'auth_'+ 'c'.repeat(40)});
async function api(e,path,body,token=e.OWNER_SECRET){return worker.fetch(new Request(origin+path,{method:body===undefined?'GET':'POST',headers:{Authorization:'Bearer '+token,'Content-Type':'application/json'},body:body===undefined?undefined:JSON.stringify(body)}),e);}
const report=(extra={})=>({schemaVersion:3,enabled:true,usageAccess:true,overlay:true,trackerAvailable:true,serviceAvailable:true,schedulerReady:true,schedulerMode:'exact',nextTransitionMs:null,lastSuccessfulSyncMs:Date.now(),clockSkewMs:0,timeZone:'Europe/Helsinki',activeBlocks:[],scheduleErrors:[],enforcementErrors:[],deviceModes:{schemaVersion:1,enabled:true,actionsConsent:false,usageSharing:false,eligiblePackages:apps.map(a=>a.packageName),states:[],actionErrors:[]},...extra});
const sync=(e,appliedRevision=-1,status=report(),extra={})=>api(e,'/device/sync',{apps,appliedRevision,status,...extra},e.DEVICE_TOKEN);
const op=(e,name,args)=>api(e,'/api/remote/'+name,args);
test('relay mode commands require local consent and cannot be used with a bare phone token',async()=>{
 const e=env();let r=await op(e,'create_device_mode',{name:'Work',mode:'allow_list',allowedPackages:[apps[0].packageName]});assert.equal(r.status,409);
 await sync(e);r=await op(e,'create_device_mode',{name:'Work',mode:'allow_list',allowedPackages:[apps[0].packageName],durationMinutes:30});assert.equal(r.status,202);
 assert.equal((await api(e,'/api/remote/list_device_modes',{},e.DEVICE_TOKEN)).status,401);
 const local=await api(e,'/device/modes',{operation:'grant_permission',arguments:{}},e.DEVICE_TOKEN);assert.equal(local.status,400);
});
test('schema 3 desired/applied acknowledgement requires fresh phone observations, permissions and actual restrictions',async()=>{
 const e=env();await sync(e);const t=await (await op(e,'create_device_mode',{name:'Work',mode:'allow_list',allowedPackages:[apps[0].packageName],durationMinutes:30})).json();
 const accepted=await (await op(e,'activate_device_mode',{id:t.item.id})).json();assert.equal(accepted.acknowledged,false);
 const desired=await (await sync(e)).json();assert.equal(desired.schemaVersion,3);assert.equal(desired.deviceModes.instances.length,1);
 let status=await (await api(e,'/api/status')).json();assert.equal(status.currentMode,null);
 const dm={...report().deviceModes,states:[{id:accepted.item.id,phase:'active'}]};
 await sync(e,accepted.revision,report({deviceModes:dm}));status=await (await api(e,'/api/status')).json();assert.equal(status.acknowledged,true);assert.equal(status.currentMode,null);
 const activeBlocks=apps.slice(1).map(a=>({packageName:a.packageName,untilMs:accepted.item.expiresAtMs}));
 await sync(e,accepted.revision,report({deviceModes:dm,activeBlocks}));status=await (await api(e,'/api/status')).json();assert.equal(status.currentMode.id,accepted.item.id);assert.equal(status.activeRestrictions.length,2);
 await sync(e,accepted.revision,report({deviceModes:dm,activeBlocks,overlay:false}));assert.equal((await (await api(e,'/api/status')).json()).currentMode,null);
 e.DB.db.exec('UPDATE device SET last_seen=1');assert.equal((await (await api(e,'/api/status')).json()).currentMode,null);
});
test('old phone receives legacy envelope and cannot acknowledge mode-bearing revisions',async()=>{
 const e=env();await sync(e);await op(e,'create_device_mode',{name:'Work',mode:'allow_list',allowedPackages:[apps[0].packageName]});
 const r=await sync(e,1,{enabled:true,usageAccess:true,overlay:true});assert.equal((await r.json()).deviceModes,undefined);assert.equal((await (await api(e,'/api/status')).json()).acknowledged,false);
});
test('offline local stop tombstone is reconciled before snapshot redelivery',async()=>{
 const e=env();await sync(e);const t=await (await op(e,'create_device_mode',{name:'Work',mode:'allow_list',allowedPackages:[apps[0].packageName],durationMinutes:30})).json();
 const a=await (await op(e,'activate_device_mode',{id:t.item.id})).json();
 const desired=await (await sync(e,-1,report(),{stoppedInstanceIds:[a.item.id]})).json();assert.ok(desired.deviceModes.instances[0].stoppedAtMs);assert.ok(desired.revision>a.revision);
});
test('usage is unavailable without consent and never fabricates absent Android data',async()=>{
 const e=env();await sync(e);let x=await (await op(e,'get_device_usage_summary',{})).json();assert.equal(x.available,false);
 const d={...report().deviceModes,usageSharing:true};await sync(e,-1,report({deviceModes:d,usage:{available:false,reason:'permission_missing',collectedAtMs:Date.now()}}));
 x=await (await op(e,'get_app_usage',{packageName:apps[0].packageName})).json();assert.equal(x.available,false);assert.equal(x.seconds,undefined);
});
const rolling=(end,windowMinutes)=>({windowMinutes,startAtMs:end-windowMinutes*60000,endAtMs:end,apps:apps.map((a,i)=>({packageName:a.packageName,seconds:i*5})),screenTimeSeconds:15,complete:true});
const rollingReport=(end=Date.now(),opts={})=>{
 const u={available:true,collectedAtMs:end,today:rolling(end,60),modes:[],recent:[15,30,60].map(size=>rolling(end,size)),...opts.usage};
 return report({deviceModes:{...report().deviceModes,usageSharing:true,...opts.mode},usage:u,...opts.phone});
};
async function mcpResult(e,method,params,token){
 token??=await sign({kind:'access',aud:origin,scope:'mindful:control',exp:Date.now()+60000},e.AUTH_SECRET);
 return api(e,'/mcp',{jsonrpc:'2.0',id:1,method,params},token);
}
async function recentResult(e,windowMinutes){
 const res=await mcpResult(e,'tools/call',{name:'get_recent_usage',arguments:{windowMinutes}});
 return (await res.json()).result;
}
test('rolling usage is discoverable on authenticated MCP and cannot change phone or relay state',async()=>{
 const e=env(),end=Date.now();assert.equal((await sync(e,0,rollingReport(end))).status,200);
 const listing=await (await mcpResult(e,'tools/list',{})).json();
 const definition=listing.result.tools.find(t=>t.name==='get_recent_usage');
 assert.equal(definition.annotations.readOnlyHint,true);
 assert.deepEqual(definition.inputSchema.properties.windowMinutes.enum,[15,30,60]);
 assert.deepEqual(definition.inputSchema.required,['windowMinutes']);
 assert.equal((await mcpResult(e,'tools/list',{},e.OWNER_SECRET)).status,401);
 const dbState=()=>e.DB.db.prepare('SELECT * FROM device').get();
 const before=dbState();
 for(const size of [15,30,60]){
  const {structuredContent:v}=await recentResult(e,size);
  assert.equal(v.available,true);assert.equal(v.fresh,true);assert.equal(v.complete,true);
  assert.equal(v.deviceOnline,true);assert.ok(v.sampleAgeMs>=0);assert.equal(v.collectedAtMs,end);
  assert.equal(v.startAtMs,end-size*60000);assert.equal(v.endAtMs,end);assert.equal(v.windowMinutes,size);
  assert.equal(v.scope,'rolling_window');assert.equal(v.coverage,'estimated_from_android_events');
  assert.deepEqual(v.apps.map(x=>x.packageName),apps.map(x=>x.packageName));
 }
 assert.equal((await recentResult(e,10)).isError,true);
 assert.equal((await recentResult(e,'30')).isError,true);
 const status=await (await api(e,'/api/status')).json();
 assert.equal(status.phone.usage.recent,undefined);
 assert.deepEqual(dbState(),before);
});
test('recent usage does not infer a recent sample from old phones, missing windows, or daily totals',async()=>{
 const e=env(),end=Date.now(),r=rollingReport(end);
 delete r.usage.recent;
 assert.equal((await sync(e,0,r)).status,200);
 let v=(await recentResult(e,30)).structuredContent;
 assert.equal(v.available,false);assert.equal(v.reason,'rolling_sample_unavailable');assert.equal(v.apps,undefined);
 assert.equal((await (await op(e,'get_device_usage_summary',{})).json()).available,true);
 r.usage.recent=[rolling(end,60)];
 assert.equal((await sync(e,0,r)).status,200);
 assert.equal((await recentResult(e,60)).structuredContent.available,true);
 assert.equal((await recentResult(e,30)).structuredContent.available,false);
});
test('rolling usage returns no readings on stale sample, disconnect, permission loss, or consent revocation',async()=>{
 const e=env(),end=Date.now();
 for(const [sample,opts,offline,reason] of [
  [end-121000,{},false,'rolling_sample_stale'],
  [end+20000,{},false,'rolling_sample_stale'],
  [end,{},true,'rolling_sample_stale'],
  [end,{phone:{usageAccess:false}},false,'android_usage_unavailable'],
  [end,{mode:{usageSharing:false}},false,'usage_sharing_disabled'],
 ]){
  assert.equal((await sync(e,0,rollingReport(sample,opts))).status,200);
  if(offline)e.DB.db.exec('UPDATE device SET last_seen=1');
  const v=(await recentResult(e,30)).structuredContent;
  assert.equal(v.available,false);assert.equal(v.fresh,false);assert.equal(v.deviceOnline,!offline);assert.equal(v.reason,reason);
  assert.equal(v.apps,undefined);assert.equal(v.screenTimeSeconds,undefined);
 }
});
test('bad optional rolling telemetry never interrupts a block heartbeat or leaks non-opted-in apps',async()=>{
 const e=env(),end=Date.now(),r=rolling(end,30);
 for(const bad of [
  [{...r,windowMinutes:10}],[{...r,startAtMs:r.startAtMs+1}],[{...r,endAtMs:end-1}],[r,r],
  [{...r,apps:[{packageName:'com.example.notoptedin',seconds:10}]}],[{...r,apps:[r.apps[0],r.apps[0]]}],
  [{...r,apps:[{...r.apps[0],seconds:10000}]}],
 ]){
  assert.equal((await sync(e,0,rollingReport(end,{usage:{recent:bad}}))).status,200);
  assert.equal((await recentResult(e,30)).structuredContent.available,false);
  const old=await (await op(e,'get_device_usage_summary',{})).json();
  assert.equal(old.collectedAtMs,end);assert.equal(old.available,true);
 }
});
test('partial rolling data is marked incomplete and a newly withdrawn opt-in is rechecked at read time',async()=>{
 const e=env(),end=Date.now();
 const r=rolling(end,30);
 assert.equal((await sync(e,0,rollingReport(end,{usage:{recent:[{...r,apps:r.apps.slice(0,1),screenTimeSeconds:null}]}}))).status,200);
 let v=(await recentResult(e,30)).structuredContent;
 assert.equal(v.available,true);assert.equal(v.complete,false);assert.equal(v.screenTimeSeconds,null);assert.equal(v.apps.length,1);
 e.DB.db.prepare('UPDATE device SET apps=?').run(JSON.stringify(apps.slice(1)));
 v=(await recentResult(e,30)).structuredContent;
 assert.equal(v.available,true);assert.equal(v.complete,false);assert.deepEqual(v.apps,[]);
});
test('remote event log deduplicates, paginates and validates bounded queries',async()=>{
 const e=env(),time=Date.now();const events=Array.from({length:4},(_,n)=>({id:'e'+n,atMs:time-n,kind:'mode_activated',details:{instanceId:'session'}}));
 await saveEvents(e,events,'phone');await saveEvents(e,events,'phone');
 const args={from:new Date(time-1000).toISOString(),to:new Date(time+1000).toISOString(),limit:2};const first=await queryEvents(e,args),second=await queryEvents(e,{...args,cursor:first.nextCursor});assert.equal(first.items.length,2);assert.equal(second.items.length,2);assert.equal(new Set([...first.items,...second.items].map(x=>x.id)).size,4);
 await assert.rejects(()=>queryEvents(e,{...args,limit:1000}));
});
test('additive schema migration preserves old stored rules and credentials',()=>{
 const db=new DatabaseSync(':memory:');for(const name of ['0001_initial.sql','0002_remote_planning.sql'])db.exec(readFileSync(new URL('../migrations/'+name,import.meta.url),'utf8'));
 db.exec("UPDATE device SET revision=42,remote_state='{\"schemaVersion\":2,\"schedules\":[],\"presets\":[]}'");db.exec(readFileSync(new URL('../migrations/0003_device_modes.sql',import.meta.url),'utf8'));
 const row=db.prepare('SELECT * FROM device').get();assert.equal(row.revision,42);assert.equal(JSON.parse(row.remote_state).schemaVersion,2);assert.deepEqual(JSON.parse(row.assistant_state),emptyModes());
});
test('MCP schemas are explicit, uniquely named, and keep all legacy tools',()=>{
 assert.equal(new Set(tools.map(t=>t.name)).size,tools.length);for(const n of ['block_apps','create_schedule','activate_preset','create_device_mode','grant_temporary_app_access','get_remote_activity_log'])assert.ok(tools.some(t=>t.name===n));
});
test('updating a template clears omitted actions without altering existing activations',()=>{
 const s=emptyModes(),t=template(s,{dnd:true,brightness:30,mediaVolume:20}),active=activate(s,t);
 const revised=mutateModes(s,'update_device_mode',{id:t.id,name:'Thesis',mode:'allow_list',allowedPackages:[apps[0].packageName],durationMinutes:60},apps,now+1000).item;
 assert.equal(revised.dnd,undefined);assert.equal(revised.brightness,undefined);assert.equal(revised.mediaVolume,undefined);
 assert.equal(active.dnd,true);assert.equal(active.brightness,30);assert.equal(activate(s,revised).dnd,undefined);
});
test('explicit dnd false overrides inherited alarms-only policy',()=>{
 const s=emptyModes(),t=template(s,{notificationPolicy:'alarms_only'}),i=activate(s,t,{dnd:false});assert.equal(i.dnd,false);assert.equal(i.notificationPolicy,undefined);
});
test('malformed consent, unsupported telemetry and invasive event fields fail validation',()=>{
 assert.throws(()=>validateModeReport({...report().deviceModes,enabled:'yes'},apps));
 assert.throws(()=>validateModeReport({...report().deviceModes,eligiblePackages:['com.android.settings']},apps));
 assert.throws(()=>validateEvents([{id:'x',atMs:Date.now(),kind:'mode_activated',details:{messageContent:'private'}}]));
 assert.throws(()=>validateEvents([{id:'x',atMs:Date.now(),kind:'notification_content',details:{}}]));
 assert.throws(()=>validateUsage({available:true,collectedAtMs:now,today:{startAtMs:now,endAtMs:now+60000,apps:[{packageName:apps[0].packageName,seconds:100}],screenTimeSeconds:0},modes:[]},apps));
});
test('phone endpoint cannot change opt-in, permissions or owner authorization',async()=>{
 const e=env();await sync(e);
 for(const operation of ['grant_permission','set_allowed_apps','rotate_owner_secret','create_device_mode']){
  const args=operation==='create_device_mode'?{name:'Bad',mode:'block_list',packages:['com.android.settings']}:{enabled:true};
  assert.equal((await api(e,'/device/modes',{operation,arguments:args},e.DEVICE_TOKEN)).status,400);
 }
});
test('completed sessions and expired exceptions cannot permanently exhaust activation capacity',()=>{
 const s=emptyModes(),t=template(s);let time=now;
 for(let n=0;n<100;n++){
  const i=mutateModes(s,'activate_device_mode',{id:t.id,durationMinutes:1},apps,time).item;
  mutateModes(s,'grant_temporary_app_access',{instanceId:i.id,packageName:apps[1].packageName,durationMinutes:1},apps,time);
  time+=120000;
 }
 assert.ok(s.instances.length<=9);assert.ok(s.exceptions.length<=1);
 assert.ok(mutateModes(s,'activate_device_mode',{id:t.id,durationMinutes:1},apps,time).item);
});
test('history retention hides aged events even before the daily cleanup runs',async()=>{
 const e=env(),time=Date.now(),old=time-30*86400000-1000;
 e.DB.db.prepare('INSERT INTO remote_events VALUES(?,?,?,?,?)').run('old',old,'mode_ended','phone','{}');
 const range={from:new Date(old-1000).toISOString(),to:new Date(old+1000).toISOString()};
 assert.equal((await queryEvents(e,range)).items.length,0);
 await worker.scheduled({},e);assert.equal(e.DB.db.prepare('SELECT count(*) AS n FROM remote_events').get().n,0);
});

test('automatic alarm API requires explicit phone consent, readiness and capability version 2',async()=>{
 const e=env();await sync(e);const args={triggerAt:new Date(Math.ceil((Date.now()+300000)/60000)*60000).toISOString(),requestId:'automatic-test',label:'Wake up'};
 assert.equal((await op(e,'set_alarm',args)).status,409);
 const dm={...report().deviceModes,alarmSupportVersion:2,automaticAlarmConsent:true,automaticAlarmReady:true};
 await sync(e,-1,report({deviceModes:dm}));const accepted=await (await op(e,'set_alarm',args)).json();assert.equal(accepted.acknowledged,false);assert.equal(accepted.item.delivery,'focusrelay');
 let v=await(await api(e,'/api/status')).json();assert.equal(v.alarms[0].systemConfirmed,false);
 await sync(e,accepted.revision,report({deviceModes:{...dm,alarms:[{id:accepted.item.id,state:'scheduled',updatedAt:Date.now()}]}}));
 v=await(await api(e,'/api/status')).json();assert.equal(v.alarms[0].systemConfirmed,true);
 const cancelled=await(await op(e,'cancel_alarm',{id:accepted.item.id})).json();assert.equal(cancelled.acknowledged,false);
 await sync(e,cancelled.revision,report({deviceModes:{...dm,alarms:[{id:accepted.item.id,state:'cancelled',updatedAt:Date.now()+1000}]}}));
 v=await(await api(e,'/api/status')).json();assert.equal(v.alarms[0].state,'cancelled');assert.equal(v.alarms[0].systemConfirmed,false);
});

test('existing owned alarms can be cancelled after Device Modes are disabled locally',async()=>{
 const e=env();const dm={...report().deviceModes,alarmSupportVersion:2,automaticAlarmConsent:true,automaticAlarmReady:true};
 await sync(e,-1,report({deviceModes:dm}));const a=await(await op(e,'set_alarm',{triggerAt:new Date(Math.ceil((Date.now()+300000)/60000)*60000).toISOString(),requestId:'cancel-disabled'})).json();
 await sync(e,a.revision,report({deviceModes:{...dm,enabled:false}}));assert.equal((await op(e,'cancel_alarm',{id:a.item.id})).status,202);
});

test('mode messages are inherited, can be overridden, and survive JSON persistence',()=>{
  const s=emptyModes();
  const t=template(s,{message:'Work first\r\nTake a break later 🌿'});
  assert.equal(activate(s,t).message,'Work first\nTake a break later 🌿');
  assert.equal(activate(s,t,{message:'Just this session'}).message,'Just this session');
  assert.equal(activate(s,t,{message:'   '}).message,undefined);
  assert.equal(JSON.parse(JSON.stringify(s)).instances[0].message,'Work first\nTake a break later 🌿');
});

test('relay gates daily alarms on phone support without breaking existing confirmed one-shots',async()=>{
 const e=env(),legacy={...report().deviceModes,alarmSupportVersion:2,automaticAlarmConsent:true,automaticAlarmReady:true};
 await sync(e,-1,report({deviceModes:legacy}));
 const triggerAt=new Date(Math.ceil((Date.now()+300000)/60000)*60000).toISOString();
 const args={triggerAt,requestId:'rollout-one-shot'};
 const existing=await (await op(e,'set_alarm',args)).json();
 const observations=[{id:existing.item.id,state:'scheduled',updatedAt:Date.now()}];
 const oldReport=report({deviceModes:{...legacy,alarms:observations}});
 await sync(e,existing.revision,oldReport);
 const daily={...args,requestId:'daily-owned',daysOfWeek:[1,2,3,4,5,6,7],timeZone:'UTC'};
 assert.equal((await op(e,'set_alarm',daily)).status,409);
 assert.equal((await (await op(e,'list_remote_alarms',{})).json()).nextRemoteAlarm.systemConfirmed,true);

 const modern={...legacy,supportsRepeatingAlarms:true,alarms:observations};
 await sync(e,existing.revision,report({deviceModes:modern}));
 const rpc=async(name,args)=>(await (await mcpResult(e,'tools/call',{name,arguments:args})).json()).result;
 const r=await rpc('set_alarm',daily);assert.equal(r.isError,undefined);
 const added=r.structuredContent;assert.deepEqual(added.item.daysOfWeek,daily.daysOfWeek);
 const oldEnvelope=await (await sync(e,added.revision,oldReport)).json();
 assert.deepEqual(oldEnvelope.deviceModes.alarms.map(a=>a.id),[existing.item.id]);
 const observed=[...observations,{id:added.item.id,state:'scheduled',updatedAt:Date.now(),nextTriggerAtMs:Date.parse(triggerAt)}];
 const newEnvelope=await (await sync(e,added.revision,report({deviceModes:{...modern,alarms:observed}}))).json();
 assert.equal(newEnvelope.deviceModes.alarms.length,2);
 const alarms=(await (await op(e,'list_remote_alarms',{})).json()).alarms;
 assert.equal(alarms.find(a=>a.id===added.item.id).systemConfirmed,true);
 assert.equal(alarms.find(a=>a.id===existing.item.id).systemConfirmed,true);
 const cancel=(await rpc('cancel_alarm',{id:added.item.id})).structuredContent;
 assert.equal(cancel.item.id,added.item.id);
 const pending=(await rpc('list_remote_alarms',{})).structuredContent.alarms.find(a=>a.id===added.item.id);
 assert.equal(pending.nextTriggerAtMs,null);assert.equal(pending.localAcknowledged,false);
 const stopped=[...observations,{id:added.item.id,state:'cancelled',updatedAt:Date.now()}];
 await sync(e,cancel.revision,report({deviceModes:{...modern,alarms:stopped}}));
 const confirmed=await rpc('list_remote_alarms',{});
 assert.equal(confirmed.structuredContent.nextRemoteAlarm.id,existing.item.id);
 assert.equal(confirmed.structuredContent.alarms.find(a=>a.id===added.item.id).localAcknowledged,true);
});

test('observer exposes only a coarse recent summary and rejects every control route',async()=>{
 const e=env(), end=Date.now();
 e.MUSE_OBSERVER_TOKEN='fr_observe_'+'d'.repeat(64);
 e.MUSE_OBSERVER_EXPIRES_AT=new Date(end+60000).toISOString();
 assert.equal((await sync(e,0,rollingReport(end))).status,200);
 const snapshot=JSON.stringify(e.DB.db.prepare('select * from device').get());
 const url='/muse/mcp';
 const rpc=(method,params)=>api(e,url,{jsonrpc:'2.0',id:1,method,params},e.MUSE_OBSERVER_TOKEN);
 assert.equal((await api(e,'/muse/summary',undefined,e.OWNER_SECRET)).status,401);
 const listing=await (await rpc('tools/list')).json();
 assert.deepEqual(listing.result.tools.map(t=>t.name),['get_focus_summary']);
 const read=await (await rpc('tools/call',{name:'get_focus_summary'})).json();
 assert.deepEqual(read.result.structuredContent,{available:true,windowMinutes:30,minutes:0});
 for(const name of ['get_status','get_recent_usage','block_apps','unblock_apps','set_alarm','activate_device_mode']){
  const denied=await (await rpc('tools/call',{name,arguments:{}})).json();
  assert.equal(denied.error.code,-32602);
 }
 for(const route of ['/api/blocks','/api/unblock','/api/remote/set_alarm','/device/modes','/device/sync','/mcp'])
   assert.equal((await api(e,route,{},e.MUSE_OBSERVER_TOKEN)).status,401);
 assert.equal(JSON.stringify(e.DB.db.prepare('select * from device').get()),snapshot);
 e.MUSE_OBSERVER_EXPIRES_AT=new Date(end-100).toISOString();
 assert.equal((await api(e,'/muse/summary',undefined,e.MUSE_OBSERVER_TOKEN)).status,404);
});

test('observer withholds expired, partial or nonconsented readings',async()=>{
 const e=env(), end=Date.now();
 e.MUSE_OBSERVER_TOKEN='fr_observe_'+'d'.repeat(64);
 e.MUSE_OBSERVER_EXPIRES_AT=new Date(end+60000).toISOString();
 for(const r of [
   rollingReport(end-121000),
   rollingReport(end,{mode:{usageSharing:false}}),
   rollingReport(end,{usage:{recent:[{...rolling(end,30),complete:false}]}}),
 ]){
  assert.equal((await sync(e,0,r)).status,200);
  const read=await (await api(e,'/muse/summary',undefined,e.MUSE_OBSERVER_TOKEN)).json();
  assert.deepEqual(read,{available:false,windowMinutes:30});
 }
});

test('only Muse origin can use browser transport on the observer routes',async()=>{
 const e=env(), end=Date.now();
 e.MUSE_OBSERVER_TOKEN='fr_observe_'+'d'.repeat(64);
 e.MUSE_OBSERVER_EXPIRES_AT=new Date(end+60000).toISOString();
 const req=(path,headers,method='GET',body)=>worker.fetch(new Request(origin+path,{method,headers,body}),e);
 const muse='https://muse.ai',other='https://unrelated.example';
 const pre=await req('/muse/mcp',{Origin:muse,'Access-Control-Request-Method':'POST'},'OPTIONS');
 assert.equal(pre.status,204);assert.equal(pre.headers.get('Access-Control-Allow-Origin'),muse);
 assert.equal((await req('/muse/mcp',{Origin:other,'Access-Control-Request-Method':'POST'},'OPTIONS')).status,403);
 assert.equal((await req('/api/status',{Origin:muse,Authorization:'Bearer '+e.OWNER_SECRET})).status,403);
 const missing=await req('/muse/summary',{Origin:muse});
 assert.equal(missing.status,401);assert.equal(missing.headers.get('Access-Control-Allow-Origin'),muse);
 const list=await req('/muse/mcp',{Origin:muse,Authorization:'Bearer '+e.MUSE_OBSERVER_TOKEN,'Content-Type':'application/json'},'POST',JSON.stringify({jsonrpc:'2.0',id:1,method:'tools/list'}));
 assert.deepEqual((await list.json()).result.tools.map(t=>t.name),['get_focus_summary']);
});

test('full observer exposes every existing read and refuses every other tool without side effects',async()=>{
 const e=env(), end=Date.now();
 e.MUSE_OBSERVER_TOKEN='fr_observe_'+'d'.repeat(64);
 e.MUSE_OBSERVER_EXPIRES_AT=new Date(end+60000).toISOString();
 assert.equal((await sync(e,0,rollingReport(end))).status,200);
 const snapshot=JSON.stringify(e.DB.db.prepare('select * from device').get());
 const url='/muse/read/mcp';
 const rpc=(method,params)=>api(e,url,{jsonrpc:'2.0',id:1,method,params},e.MUSE_OBSERVER_TOKEN);
 const control=await (await mcpResult(e,'tools/list',{})).json();
 const listing=await (await rpc('tools/list')).json();
 assert.deepEqual(listing.result.tools.map(t=>t.name),control.result.tools.filter(t=>t.annotations?.readOnlyHint===true).map(t=>t.name));
 assert.equal(listing.result.tools.length,12);
 const tests=await Promise.all(control.result.tools.filter(t=>t.annotations?.readOnlyHint!==true).map(t=>rpc('tools/call',{name:t.name,arguments:{}})));
 for (const result of tests) assert.equal((await result.json()).error.code,-32602);
 const reads=await (await rpc('tools/call',{name:'get_recent_usage',arguments:{windowMinutes:30}})).json();
 assert.equal(reads.result.structuredContent.fresh,true);
 assert.equal(JSON.stringify(e.DB.db.prepare('select * from device').get()),snapshot);
});

test('phone heartbeat publishes only the authorized one-record observer copy',async()=>{
 const e=env(), end=Date.now();
 e.MUSE_OBSERVER_TOKEN='fr_observe_'+'d'.repeat(64);
 e.MUSE_OBSERVER_EXPIRES_AT=new Date(end+60000).toISOString();
 e.MUSE_SNAPSHOT_AWS_URL='https://example.lambda-url.eu-central-1.on.aws/snapshot';
 e.MUSE_SNAPSHOT_INGEST='e'.repeat(64);
 const old=globalThis.fetch;
 const work=[];
 const captures=[];
 globalThis.fetch=async (url,args)=>{
   assert.equal(url,e.MUSE_SNAPSHOT_AWS_URL);
   let body=await new Response(new Blob([args.body]).stream().pipeThrough(new DecompressionStream('gzip'))).json();
   captures.push(body);
   return new Response(null,{status:204});
 };
 try{
 const request=new Request(origin+'/device/sync',{method:'POST',headers:{Authorization:'Bearer '+e.DEVICE_TOKEN,'Content-Type':'application/json'},body:JSON.stringify({apps,status:rollingReport(end),appliedRevision:0})});
 const response=await worker.fetch(request,e,{waitUntil(p){work.push(p);}});
 assert.equal(response.status,200);
 await Promise.all(work);
 assert.equal(captures.length,1);
 assert.deepEqual(Object.keys(captures[0]).sort(),['captured','device','events','sunset','verifier']);
 assert.equal(captures[0].device.id,1);
 assert.ok(!JSON.stringify(captures[0]).includes(e.MUSE_OBSERVER_TOKEN));
 } finally {globalThis.fetch=old;}
});

test('watch scope reads an observed app when 199 opted-in apps overflow the 50-row cap',async()=>{
 const youtube='com.google.android.youtube', reddit='com.reddit.frontpage', instagram='com.instagram.android', unauthorized='com.snapchat.android';
 const distractors=[youtube,reddit,instagram];
 const all=[...distractors,...Array.from({length:196},(_,i)=>'com.example.synth'+i)].map(packageName=>({packageName,label:packageName}));
 const rows=[{packageName:youtube,seconds:920},{packageName:reddit,seconds:0},...all.slice(3,51).map(a=>({packageName:a.packageName,seconds:1200}))];
 const e=env(), end=Date.now();
 async function seed(markers,screen=1700,when=end) {
  const window={...rolling(when,30),apps:rows,screenTimeSeconds:screen,complete:false};
  if(markers!==undefined) window.watchCoveredPackages=markers;
  const status=report({deviceModes:{...report().deviceModes,usageSharing:true,eligiblePackages:all.map(a=>a.packageName)},
    usage:{available:true,collectedAtMs:when,today:window,modes:[],recent:[window]}});
  const response=await sync(e,0,status,{apps:all});
  assert.equal(response.status,200);
 }
 await seed([youtube]);
 let v=(await recentResult(e,30)).structuredContent;
 assert.equal(v.available,true);assert.equal(v.fresh,true);assert.equal(v.complete,false);
 assert.equal(v.apps.length,50);assert.equal(v.apps.find(a=>a.packageName===youtube).seconds,920);
 assert.deepEqual(v.watchCoverage,{coveredPackages:[youtube],unknownPackages:[reddit,instagram]});
 assert.equal(v.watchCoveredPackages,undefined);
 // Simulate user withdrawal between saving the allow-list and saving the next phone report.
 e.DB.db.prepare('UPDATE device SET apps=? WHERE id=1').run(JSON.stringify(all.filter(a=>a.packageName!==youtube)));
 v=(await recentResult(e,30)).structuredContent;
 assert.equal(v.apps.some(a=>a.packageName===youtube),false);
 assert.deepEqual(v.watchCoverage,{coveredPackages:[],unknownPackages:[reddit,instagram]});
 for(const [markers,screen] of [[[youtube,unauthorized],1700],[[instagram],1700],[[youtube,youtube],1700],[[youtube],null],[undefined,1700]]) {
   await seed(markers,screen);v=(await recentResult(e,30)).structuredContent;
   assert.equal(v.available,true);
   assert.deepEqual(v.watchCoverage.coveredPackages,[]);
   assert.deepEqual(v.watchCoverage.unknownPackages,distractors);
 }
 await seed([youtube],1700,end-121000);
 v=(await recentResult(e,30)).structuredContent;
 assert.equal(v.available,false);assert.equal(v.watchCoverage,undefined);
});

test('the watch list agrees across Android and the relay',async()=>{
 const {watchedUsagePackages}=await import('../src/mode-protocol.mjs');
 const kotlin=readFileSync(new URL('../../android/app/src/main/java/com/mindful/android/modes/ModeUsage.kt',import.meta.url),'utf8');
 const block=kotlin.match(/val watchedUsagePackages = setOf\(([\s\S]*?)\n\)/)[1];
 assert.deepEqual([...block.matchAll(/"([^"]+)"/g)].map(m=>m[1]).sort(),[...watchedUsagePackages].sort());
});

test('owner filter requires fresh consent, retains local changes and rejects stale grants',async()=>{
  const e=env(),name='set_adult_site_filter';
  const token=await sign({kind:'access',aud:origin,scope:'mindful:control',exp:Date.now()+60000},e.AUTH_SECRET);
  const rpc=async(method,params,credential=token,path='/mcp')=>(await api(e,path,{jsonrpc:'2.0',id:1,method,params},credential)).json();
  const call=async enabled=>(await rpc('tools/call',{name,arguments:{enabled}})).result;
  const status=async()=>(await rpc('tools/call',{name:'get_status',arguments:{}})).result.structuredContent.adultFilter;
  const epoch=crypto.randomUUID();
  const phone=async value=>(await sync(e,-1,report({adultFilter:value}))).json();
  const initial={epoch,revision:0,enabled:false,accessibilityReady:true};
  assert.ok((await rpc('tools/list',{})).result.tools.some(tool=>tool.name===name));
  await sync(e); assert.equal((await call(true)).isError,true);
  await phone({epoch:null}); assert.equal((await call(false)).isError,true);
  await phone(initial);
  e.MUSE_OBSERVER_TOKEN='o'.repeat(56);e.MUSE_OBSERVER_EXPIRES_AT=new Date(Date.now()+60000).toISOString();
  for(const path of ['/muse/mcp','/muse/read/mcp']){
    const list=await rpc('tools/list',{},e.MUSE_OBSERVER_TOKEN,path);
    assert.ok(list.result.tools.every(tool=>tool.name!==name));
    const denied=await rpc('tools/call',{name,arguments:{enabled:true}},e.MUSE_OBSERVER_TOKEN,path);
    assert.ok(denied.error || denied.result?.isError);
  }
  assert.equal((await call('on')).isError,true);
  for(const [index,enabled] of [true,false].entries()){
    const revision=index+1;
    assert.deepEqual((await call(enabled)).structuredContent,{requested:enabled,requestedRevision:revision,acknowledged:false});
    assert.equal((await status()).acknowledged,false);
    assert.deepEqual((await phone({...initial,enabled:!enabled,revision:index})).adultFilterCommand,{epoch,enabled,revision});
    assert.equal((await phone({...initial,enabled,revision,accessibilityReady:false})).adultFilterCommand,undefined);
    assert.equal((await status()).acknowledged,true);
    assert.equal((await status()).accessibilityReady,false);
  }
  assert.equal((await phone({...initial,enabled:true,revision:2})).adultFilterCommand,undefined);
  assert.equal((await status()).acknowledged,false);
  await call(true); await phone({epoch:null}); assert.equal((await call(true)).isError,true);
  await phone(initial); assert.equal((await call(false)).isError,true);
  assert.equal((await phone({...initial,epoch:crypto.randomUUID()})).adultFilterCommand,undefined);
  assert.equal((await status()).requested,null);
  e.DB.db.exec('UPDATE device SET last_seen=1');assert.equal((await call(false)).isError,true);
});
