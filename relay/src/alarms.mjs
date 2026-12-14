// Copyright 2026 Rafail Andreou. SPDX-License-Identifier: GPL-2.0-only
import {PlanningError,exactKeys,instant} from './planning.mjs';
import {DAY,dateInZone,localParts,shiftDate,zonedInstant} from './schedule-time.mjs';
const bad=m=>{throw new PlanningError(400,m);};
const obj=(properties,required=[])=>({type:'object',properties,required,additionalProperties:false});
export const alarmSchema=obj({enabled:{type:'boolean'},triggerAt:{type:'string',format:'date-time'},delivery:{type:'string',enum:['focusrelay','system_clock']},time:{type:'string',pattern:'^(?:[01][0-9]|2[0-3]):[0-5][0-9]$'},label:{type:'string',maxLength:80},skipUi:{type:'boolean'}},['enabled']);
export function alarmDefinition(a){
 exactKeys(a,['enabled','triggerAt','time','label','skipUi','delivery']);
 if(typeof a.enabled!=='boolean')bad('alarm.enabled must be boolean');
 if(!a.enabled)return {enabled:false};
 if(a.triggerAt!==undefined&&a.time!==undefined)bad('Choose alarm.triggerAt or time');
 if(a.triggerAt!==undefined)instant(a.triggerAt,'alarm.triggerAt');
 if(a.time!==undefined&&!/^(?:[01]\d|2[0-3]):[0-5]\d$/.test(a.time))bad('Invalid alarm time');
 if(a.label!==undefined&&(typeof a.label!=='string'||!a.label.trim()||a.label.length>80||/[\x00-\x1f]/.test(a.label)))bad('Invalid alarm label');
 if(a.skipUi!==undefined&&typeof a.skipUi!=='boolean')bad('Invalid skipUi');
 if(a.delivery!==undefined&&!['focusrelay','system_clock'].includes(a.delivery))bad('Invalid alarm delivery');
 return {...a,delivery:a.delivery??'focusrelay',label:a.label||'Wake up',skipUi:a.skipUi===true};
}
const daysSchema={type:'array',minItems:1,maxItems:7,uniqueItems:true,items:{type:'integer',minimum:1,maximum:7}};
export const alarmTools=[
 {name:'set_alarm',description:'Schedule a phone-owned FocusRelay wake-up alarm after sync, with local consent and exact-alarm/notification access. For a one-time alarm give absolute triggerAt with explicit offset, minute precision, within 24 hours. For a recurring alarm give the first such local occurrence within 8 days, matching IANA timeZone and daysOfWeek (ISO Monday=1 to Sunday=7; all seven for daily). Recurrence stays at the same local time in that time zone. delivery system_clock allows one-shot foreground Clock handoff only; it cannot confirm Clock creation. Retry with the same requestId.',inputSchema:obj({triggerAt:{type:'string',format:'date-time'},label:{type:'string',maxLength:80},delivery:{type:'string',enum:['focusrelay','system_clock']},skipUi:{type:'boolean'},requestId:{type:'string',pattern:'^[A-Za-z0-9_-]{1,64}$'},daysOfWeek:daysSchema,timeZone:{type:'string',maxLength:80}},['triggerAt','requestId']),annotations:{readOnlyHint:false,destructiveHint:false,openWorldHint:false}},
 {name:'list_remote_alarms',description:'List only FocusRelay-requested alarm metadata and latest phone observations. Launched is unverified; Android does not expose a creation receipt or arbitrary Clock state.',inputSchema:obj({}),annotations:{readOnlyHint:true,destructiveHint:false,openWorldHint:false}},
 {name:'cancel_alarm',description:'Cancel a FocusRelay-owned alarm (including ringing and all future occurrences) after phone sync, or an unlaunched Clock request. Clock handoffs need user cancellation. Wait for phone acknowledgement; no internet means cancellation is pending.',inputSchema:obj({id:{type:'string',maxLength:80}},['id']),annotations:{readOnlyHint:false,destructiveHint:false,openWorldHint:false}},
];
export const alarmOperations=new Set(['set_alarm','cancel_alarm']);
export const isRecurringAlarm=a=>Array.isArray(a?.daysOfWeek)&&a.daysOfWeek.length>0&&typeof a.timeZone==='string';
const wallTime=(ms,zone)=>{const p=localParts(ms,zone);return [p.hour,p.minute].map(x=>String(x).padStart(2,'0')).join(':');};
const isoWeekday=date=>(new Date(date+'T00:00:00Z').getUTCDay()+6)%7+1;
function recurrence(args,triggerAtMs,delivery){
 if(args.daysOfWeek===undefined&&args.timeZone===undefined)return {daysOfWeek:[]};
 if(!Array.isArray(args.daysOfWeek)||args.daysOfWeek.length<1||args.daysOfWeek.length>7||
    new Set(args.daysOfWeek).size!==args.daysOfWeek.length||args.daysOfWeek.some(d=>!Number.isInteger(d)||d<1||d>7))bad('daysOfWeek must contain distinct ISO weekdays from 1 to 7');
 if(delivery!=='focusrelay')bad('Recurring alarms require FocusRelay delivery');
 const zone=args.timeZone;
 if(typeof zone!=='string'||zone.length>80||!/^(?:UTC|[A-Za-z_+-]+(?:\/[A-Za-z0-9_+.-]+)+)$/.test(zone))bad('Recurring alarm requires an IANA timeZone');
 let day,clock;
 try{day=dateInZone(triggerAtMs,zone);clock=wallTime(triggerAtMs,zone);}catch{bad('Unknown timeZone');}
 if(args.triggerAt.slice(0,16)!==day+'T'+clock)bad('triggerAt local time and offset must match timeZone');
 if(!args.daysOfWeek.includes(isoWeekday(day)))bad('triggerAt must be on one of daysOfWeek');
 return {daysOfWeek:[...args.daysOfWeek].sort(),timeZone:zone};
}
export function nextAlarmOccurrence(alarm,now){
 if(alarm.cancelRequestedAt)return null;
 if(alarm.triggerAtMs>now)return alarm.triggerAtMs;
 if(!isRecurringAlarm(alarm))return null;
 const zone=alarm.timeZone,clock=wallTime(alarm.triggerAtMs,zone),today=dateInZone(now,zone);
 for(let i=0;i<8;i++){
  const day=shiftDate(today,i);
  if(!alarm.daysOfWeek.includes(isoWeekday(day)))continue;
  const time=zonedInstant(day,clock,zone);
  if(time>now)return time;
 }
 return null;
}
export function addAlarm(state,args,now=Date.now(),links={},observedCancellationIds=new Set()){
 exactKeys(args,['triggerAt','label','skipUi','requestId','delivery','daysOfWeek','timeZone']);
 if(typeof args.requestId!=='string'||!/^[-A-Za-z0-9_]{1,64}$/.test(args.requestId))bad('Provide a stable requestId');
 state.alarms??=[];
 const id='alarm-'+args.requestId,old=state.alarms.find(x=>x.id===id);
 const definition=alarmDefinition({enabled:true,triggerAt:args.triggerAt,label:args.label,skipUi:args.skipUi,delivery:args.delivery});
 const triggerAtMs=instant(args.triggerAt,'triggerAt');
 if(triggerAtMs%60000)bad('Alarm must have minute precision');
 const repeating=recurrence(args,triggerAtMs,definition.delivery),limit=repeating.daysOfWeek.length?8:1;
 if(old){
  if(old.triggerAtMs!==triggerAtMs||old.label!==definition.label||old.skipUi!==definition.skipUi||
     (old.delivery??'system_clock')!==definition.delivery||old.timeZone!==repeating.timeZone||
     JSON.stringify(old.daysOfWeek??[])!==JSON.stringify(repeating.daysOfWeek))bad('requestId already used with different parameters');
  return old;
 }
 if(triggerAtMs<=now||triggerAtMs>now+limit*DAY)bad('Alarm must be in the next '+(limit===1?'24 hours':'8 days'));
 state.alarms=state.alarms.filter(x=>isRecurringAlarm(x)?!x.cancelRequestedAt||x.cancelRequestedAt>now-7*DAY||!observedCancellationIds.has(x.id):x.triggerAtMs>now-7*DAY);
 if(state.alarms.length>=32)bad('Alarm metadata limit reached');
 const item={id,delivery:definition.delivery,triggerAtMs,label:definition.label,skipUi:definition.skipUi,...repeating,createdAt:now,updatedAt:now,state:'requested',...links};state.alarms.push(item);return item;
}
export function mutateAlarm(state,name,args,now=Date.now(),observedCancellationIds=new Set()){
 if(name==='set_alarm')return {item:addAlarm(state,args,now,{},observedCancellationIds)};
 exactKeys(args,['id']);const item=(state.alarms||[]).find(x=>x.id===args.id);if(!item)throw new PlanningError(404,'Alarm not_found');
 if(!item.cancelRequestedAt){item.cancelRequestedAt=now;item.updatedAt=now;}
 return {item,status:'requested',message:'Cancellation pending phone observation. If already handed to Clock, user action is required.'};
}
export function alarmStatus(state,phone,acknowledged,online,now=Date.now()){
 const reports=new Map((phone.deviceModes?.alarms||[]).map(a=>[a.id,a]));
 const alarms=(state.alarms||[]).map(a=>{
  const observed=reports.get(a.id),repeating=isRecurringAlarm(a);
  const fresh=acknowledged&&online&&observed&&(!repeating||phone.deviceModes?.supportsRepeatingAlarms===true)&&(!a.cancelRequestedAt||observed.updatedAt>=a.cancelRequestedAt);
  const next=nextAlarmOccurrence(a,now);
  const nextOccurrenceConfirmed=!!fresh&&observed.state==='scheduled'&&observed.nextTriggerAtMs===next&&next!==null;
  const systemConfirmed=!!fresh&&a.delivery==='focusrelay'&&(!repeating
    ?['scheduled','ringing'].includes(observed.state)
    :!a.cancelRequestedAt&&(observed.state==='ringing'||nextOccurrenceConfirmed));
  return {...a,state:fresh?observed.state:'requested',localAcknowledged:!!fresh,observationFresh:!!fresh,observed:observed||null,systemConfirmed,userActionRequired:fresh?observed.state==='user_action_required':false,...(repeating?{nextTriggerAtMs:next,nextOccurrenceConfirmed}:{})};
 });
 const nextTime=a=>isRecurringAlarm(a)?a.nextTriggerAtMs:a.triggerAtMs;
 return {alarms,nextRemoteAlarm:alarms.filter(a=>!a.cancelRequestedAt&&nextTime(a)>now&&(isRecurringAlarm(a)?a.state!=='cancelled':!['dismissed','cancelled','missed','failed'].includes(a.state))).sort((a,b)=>nextTime(a)-nextTime(b))[0]||null};
}

export function validateAlarmReports(v){
 if(v===undefined)return [];
 if(!Array.isArray(v)||v.length>32)bad('Invalid alarm report');
 const states=['requested','user_action_required','launched','cancelled','failed','expired','scheduled','ringing','dismissed','missed'];
 return v.map(a=>{if(!a||typeof a.id!=='string'||a.id.length>80||!states.includes(a.state)||!Number.isSafeInteger(a.updatedAt)||a.updatedAt<0)bad('Invalid alarm observation');if(a.nextTriggerAtMs!==undefined&&(!Number.isSafeInteger(a.nextTriggerAtMs)||a.nextTriggerAtMs<=0||a.nextTriggerAtMs%60000))bad('Invalid observed next alarm occurrence');return {id:a.id,state:a.state,updatedAt:a.updatedAt,error:typeof a.error==='string'?a.error.slice(0,160):null,...(a.nextTriggerAtMs!==undefined?{nextTriggerAtMs:a.nextTriggerAtMs}:{})};});
}
