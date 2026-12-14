import React,{useState} from "react";
import {clockTime,endTime} from "./timeRange";
import {savePreset} from "./preferences";
import {bridge} from "./bridge";
const days=["Sun","Mon","Tue","Wed","Thu","Fri","Sat"];
export function Schedules({prefs,state,show,refresh}){
 const [name,pick]=useState(prefs.presets[0]?.name||""),[at,time]=useState("09:00"),[mask,daysMask]=useState(127),[busy,wait]=useState(false),[error,report]=useState(""),[confirm,ask]=useState(null);
 const preset=prefs.presets.find(p=>p.name===name);
 const start=clockTime(at), end=endTime(start,preset?.minutes,mask);
 const missing=preset?.apps.filter(a=>!state?.apps?.includes(a))||[];
 const hint=state?.scheduleError||(!preset?"Choose a saved preset, or create a timer-only preset below.":!start?"Enter a time such as 21:30 or 9:30 PM.":!mask?"Select at least one day.":missing.length?"Unavailable preset apps: "+missing.join(", "):"");
 function starter(){try{savePreset("Timer only",prefs.minutes,[]);refresh();pick("Timer only");report("")}catch(e){report(e.message)}}
 async function change(edit){if(busy)return;wait(true);try{show(await bridge.schedule(edit));report(edit.action==="create"?"Schedule saved. It is off.":"");ask(null)}catch(e){report(e.message)}finally{wait(false)}}
 return <div className="work configs"><header><h1>Schedules</h1><p>Start a saved focus session at a local time while FocusRelay is open.</p></header><div className="configGrid">
 <section className="configCard"><h2>Recurring schedule</h2><label>Saved preset<select value={name} onChange={e=>pick(e.target.value)}>{!prefs.presets.length&&<option value="">Create a preset in Settings</option>}{prefs.presets.map(p=><option key={p.name}>{p.name}</option>)}</select></label>
 {preset&&<small>{preset.minutes} min · {preset.apps.join(", ")||"Timer only"}</small>}
 {!prefs.presets.length&&<button onClick={starter}>Create {prefs.minutes}-minute timer preset</button>}
 <div className="clockRange"><label>Start time<input type="text" maxLength={12} value={at} onChange={e=>time(e.target.value)} onBlur={()=>{if(start)time(start)}}/></label><div><span>End time</span><output>{end||"—"}</output></div></div>
 <div className="appField"><span>Repeat on</span><button onClick={()=>daysMask(127)}>Daily</button></div>
 <div className="dayGrid">{days.map((d,i)=><button key={d} aria-pressed={!!(mask&(1<<i))} onClick={()=>daysMask(mask^(1<<i))}>{d}</button>)}</div>
 <small>{hint||"Each schedule keeps a copy of the preset and starts off."}</small>
 <button className="primary" disabled={busy||!!hint} onClick={()=>change({action:"create",name:preset.name,minutes:preset.minutes,apps:preset.apps,at:start,days:mask})}>Save schedule</button></section>
 <section className="configCard planned"><h2>Your schedules</h2>{!state?.schedules?.length&&<p>No schedules saved.</p>}{state?.schedules?.map(r=><article key={r.id}><div className="scheduleHeading"><b>{r.name}</b><span className={r.enabled?"enabled":""}>{r.enabled?"Enabled":"Off"}</span></div><strong>{r.at} – {endTime(r.at,r.minutes,r.days)} · {r.days===127?"Daily":days.filter((_,i)=>r.days&(1<<i)).join(", ")}</strong><small>{r.minutes} min · {r.apps?.join(", ")||"Timer only"}</small>{r.enabled&&r.next>0&&<p>Next run · {r.nextLabel}</p>}
 <div className="presetActions">{confirm===r.id?<><button onClick={()=>ask(null)}>Cancel</button><button disabled={busy} onClick={()=>change({action:"remove",id:r.id})}>Confirm removal</button></>:<><button disabled={busy} onClick={()=>change({action:r.enabled?"disable":"enable",id:r.id})}>{r.enabled?"Disable":"Enable"}</button><button onClick={()=>ask(r.id)}>Remove</button></>}</div></article>)}</section>
 </div><p role="status">{error||state?.scheduleError}</p></div>
}
