export function clockTime(value) {
 const match=/^(\d{1,2}):(\d{2})\s*(am|pm)?$/i.exec(value.trim());
 if(!match)return "";
 let hour=Number(match[1]);const minute=Number(match[2]);
 if(minute>59)return "";
 if(match[3]){
  if(hour<1||hour>12)return "";
  hour=hour%12+(match[3].toLowerCase()==="pm"?12:0);
 }else if(hour>23)return "";
 return String(hour).padStart(2,"0")+":"+match[2];
}
export function endTime(start,duration,days=127,now=new Date()){
 const normal=clockTime(start);
 if(!normal||!Number.isInteger(duration)||duration<1||duration>120)return "";
 const [hours,minutes]=normal.split(":").map(Number);
 for(let offset=0;offset<=14;offset++){
  const begin=new Date(now.getFullYear(),now.getMonth(),now.getDate()+offset,hours,minutes);
  if(begin<=now || !(days&(1<<begin.getDay())) || begin.getHours()!==hours || begin.getMinutes()!==minutes)continue;
  const finish=new Date(begin.getTime()+duration*60000);
  return String(finish.getHours()).padStart(2,"0")+":"+String(finish.getMinutes()).padStart(2,"0")+(finish.toDateString()!==begin.toDateString()?" next day":"");
 }
 const total=hours*60+minutes+duration;
 return String(Math.floor(total/60)%24).padStart(2,"0")+":"+String(total%60).padStart(2,"0")+(total>=1440?" next day":"");
}
