// Copyright 2026 Rafail Andreou. SPDX-License-Identifier: GPL-2.0-only
import test from 'node:test';
import assert from 'node:assert/strict';
import {addAlarm,mutateAlarm,alarmStatus,validateAlarmReports,alarmDefinition,nextAlarmOccurrence} from '../src/alarms.mjs';
import {emptyModes,mutateModes} from '../src/device-modes.mjs';
import {tools} from '../src/worker.mjs';
const now=Date.parse('2026-10-31T09:00:00Z');
const request={triggerAt:'2026-10-31T13:00:00+02:00',label:'Wake up',requestId:'test'};
test('absolute alarm timestamps persist as UTC and migrate old state additively',()=>{
 const s=emptyModes();const old=JSON.stringify(s.templates);const a=addAlarm(s,request,now);
 assert.equal(a.triggerAtMs,Date.parse('2026-10-31T11:00:00Z'));assert.equal(JSON.stringify(s.templates),old);assert.equal(JSON.parse(JSON.stringify(s)).alarms[0].id,a.id);
});
test('stable request ids suppress duplicates and reject conflicting retries',()=>{
 const s=emptyModes();addAlarm(s,request,now);addAlarm(s,request,now+1000);assert.equal(s.alarms.length,1);
 assert.throws(()=>addAlarm(s,{...request,label:'Different'},now));
});
test('invalid, expired, ambiguous or imprecise timestamps and incomplete recurrence rejected',()=>{
 for(const triggerAt of ['2026-10-31T13:00:00','2026-02-31T13:00:00Z','2026-10-31T08:00:00Z','2026-11-05T13:00:00Z','2026-10-31T13:00:01Z'])assert.throws(()=>addAlarm(emptyModes(),{...request,triggerAt},now));
 assert.throws(()=>addAlarm(emptyModes(),{...request,daysOfWeek:[1]},now));assert.throws(()=>alarmDefinition({enabled:true,time:'25:00'}));
});
test('Sleep mode creates a separately identified linked request',()=>{
 const s=emptyModes(),apps=[{packageName:'com.example.chat'}];const t=mutateModes(s,'create_device_mode',{name:'Sleep',mode:'allow_list',allowedPackages:['com.example.chat'],durationMinutes:120,alarm:{enabled:true,label:'Wake up'}},apps,now).item;
 const i=mutateModes(s,'activate_device_mode',{id:t.id},apps,now).item;
 assert.equal(s.alarms[0].associatedActivationId,i.id);assert.equal(s.alarms[0].associatedModeId,t.id);assert.equal(s.alarms[0].triggerAtMs,i.expiresAtMs);
});
test('offline desired state never reports local or system confirmation',()=>{
 const s=emptyModes(),a=addAlarm(s,request,now),phone={deviceModes:{alarms:[{id:a.id,state:'launched',updatedAt:now}]}};
 assert.equal(alarmStatus(s,phone,false,true,now).alarms[0].localAcknowledged,false);
 assert.equal(alarmStatus(s,phone,true,false,now).alarms[0].state,'requested');
 const v=alarmStatus(s,phone,true,true,now).alarms[0];assert.equal(v.state,'launched');assert.equal(v.systemConfirmed,false);
});
test('cancellation waits for a fresh matching phone observation',()=>{
 const s=emptyModes(),a=addAlarm(s,request,now);mutateAlarm(s,'cancel_alarm',{id:a.id},now+1000);
 const phone={deviceModes:{alarms:[{id:a.id,state:'launched',updatedAt:now}]}};
 assert.equal(alarmStatus(s,phone,true,true,now).alarms[0].state,'requested');
 phone.deviceModes.alarms[0]={id:a.id,state:'user_action_required',updatedAt:now+2000};
 assert.equal(alarmStatus(s,phone,true,true,now).alarms[0].userActionRequired,true);
 assert.throws(()=>mutateAlarm(s,'cancel_alarm',{id:'unknown'},now));
});
test('malformed observations rejected and tools preserve OAuth',()=>{
 assert.throws(()=>validateAlarmReports([{id:'a',state:'fabricated',updatedAt:now}]));
 for(const name of ['set_alarm','list_remote_alarms','cancel_alarm']){const t=tools.find(t=>t.name===name);assert.equal(t.securitySchemes[0].type,'oauth2');}
});

test('owned alarms require a fresh phone scheduling receipt before confirmation',()=>{
 const s=emptyModes(),a=addAlarm(s,request,now);assert.equal(a.delivery,'focusrelay');
 const phone={deviceModes:{alarms:[{id:a.id,state:'scheduled',updatedAt:now}]}};
 assert.equal(alarmStatus(s,phone,false,true,now).alarms[0].systemConfirmed,false);
 assert.equal(alarmStatus(s,phone,true,true,now).alarms[0].systemConfirmed,true);
 assert.equal(alarmStatus(s,phone,true,false,now).alarms[0].systemConfirmed,false);
});
test('Clock fallback is explicit and does not confirm a system alarm',()=>{
 const s=emptyModes(),a=addAlarm(s,{...request,delivery:'system_clock'},now);
 const phone={deviceModes:{alarms:[{id:a.id,state:'launched',updatedAt:now}]}};
 assert.equal(alarmStatus(s,phone,true,true,now).alarms[0].systemConfirmed,false);
});

const daily=[1,2,3,4,5,6,7];
const repeating={...request,daysOfWeek:daily,timeZone:'Europe/Helsinki'};
test('daily repeats preserve the saved local clock and stable ID through DST',()=>{
 const state=emptyModes(), first=addAlarm(state,{...repeating,triggerAt:'2026-03-28T10:30:00+02:00'},Date.parse('2026-03-27T13:00:00Z'));
 assert.equal(nextAlarmOccurrence(first,Date.parse('2026-03-28T09:00:00Z')),Date.parse('2026-03-29T10:30:00+03:00'));
 const retries={...repeating,daysOfWeek:[...daily].reverse(),triggerAt:'2026-03-28T10:30:00+02:00'};
 assert.equal(addAlarm(state,retries,Date.parse('2026-04-04T11:00:00Z')).id,first.id);
 assert.throws(()=>addAlarm(state,{...retries,daysOfWeek:[6]},Date.parse('2026-03-27T13:00:00Z')),/requestId/);
 assert.equal(state.alarms.length,1);
});
test('recurring alarms validate weekday, local offset, zone, minute and delivery',()=>{
 for(const bad of [{daysOfWeek:[1,1]},{daysOfWeek:[]},{daysOfWeek:[1]},{timeZone:'Etc/Nonexistent'},{timeZone:undefined},{daysOfWeek:undefined},{timeZone:'America/New_York'},{delivery:'system_clock'},{triggerAt:'2026-10-31T13:00:01+02:00'}])
  assert.throws(()=>addAlarm(emptyModes(),{...repeating,...bad},now));
});
test('daily alarms survive pruning and cancellations cannot be forgotten offline',()=>{
 const state=emptyModes(),item=addAlarm(state,repeating,now),later=now+9*86400000;
 const oneShot={...request,requestId:'temporary',triggerAt:new Date(later+3600000).toISOString()};
 addAlarm(state,oneShot,later);
 assert.ok(state.alarms.find(a=>a.id===item.id));
 mutateAlarm(state,'cancel_alarm',{id:item.id},later);
 const after=later+9*86400000;
 addAlarm(state,{...oneShot,requestId:'offline',triggerAt:new Date(after+3600000).toISOString()},after);
 assert.ok(state.alarms.find(a=>a.id===item.id));
 addAlarm(state,{...oneShot,requestId:'synced',triggerAt:new Date(after+3600000).toISOString()},after,{},new Set([item.id]));
 assert.ok(!state.alarms.find(a=>a.id===item.id));
});
test('recurring receipts distinguish current phone scheduling from computed next time',()=>{
 const state=emptyModes(),alarm=addAlarm(state,repeating,now),next=alarm.triggerAtMs;
 const report={id:alarm.id,state:'scheduled',updatedAt:now,nextTriggerAtMs:next};
 const phone={deviceModes:{supportsRepeatingAlarms:true,alarms:validateAlarmReports([report])}};
 assert.equal(alarmStatus(state,phone,true,true,now).nextRemoteAlarm.systemConfirmed,true);
 assert.equal(alarmStatus(state,phone,true,true,next+1).nextRemoteAlarm.systemConfirmed,false);
 assert.equal(alarmStatus(state,phone,true,true,next+1).nextRemoteAlarm.nextTriggerAtMs,Date.parse('2026-11-01T13:00:00+02:00'));
 phone.deviceModes.supportsRepeatingAlarms=false;
 assert.equal(alarmStatus(state,phone,true,true,now).nextRemoteAlarm.systemConfirmed,false);
 assert.throws(()=>validateAlarmReports([{...report,nextTriggerAtMs:next+1}]));
});
