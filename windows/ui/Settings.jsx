import React,{useState} from "react";
import {savePreset,saveDefault,deletePreset} from "./preferences";

export function Settings({prefs,refresh,minutes,selected,available,onDefault,onPrepare,onBack}){
 const [name,setName]=useState(""),[length,setLength]=useState(minutes),[apps,setApps]=useState(selected);
 const [def,setDef]=useState(String(prefs.minutes)),[pick,setPick]=useState(false),[remove,setRemove]=useState(null);
 const [message,setMessage]=useState(""),[error,setError]=useState("");
 function commit(work,success){
  try {work();refresh();setError("");setMessage(success);}
  catch(e){setMessage("");setError(e instanceof DOMException?"Windows could not save this change in the local profile.":e.message);}
 }
 function toggle(app){setApps(old=>old.includes(app)?old.filter(x=>x!==app):[...old,app]);}
 return <div className="work configs"><header><h1>Focus settings</h1><p>Set your timer default and prepare named sessions.</p></header>
 <div className="configGrid"><section className="configCard"><h2>Create preset</h2>
 <label>Preset name<input autoComplete="off" maxLength={48} placeholder="e.g. Study" value={name} onChange={e=>setName(e.target.value)}/></label>
 <label>Preset duration<div className="unit"><input aria-label="Preset duration" type="number" min="1" max="120" value={length} onChange={e=>setLength(e.target.value)}/><span>minutes</span></div></label>
 <div className="appField"><span>Apps to pause</span><button onClick={()=>setPick(!pick)} aria-expanded={pick}>{pick?"Done choosing":"Choose apps"}</button></div>
 {pick?<div className="configChoices">{available.map(a=><label key={a}><input type="checkbox" checked={apps.includes(a)} onChange={()=>toggle(a)}/>{a}</label>)}</div>:<div className="chips">{apps.length?apps.map(a=><span key={a}>{a}</span>):<small>Timer only</small>}</div>}
 <button className="primary" onClick={()=>commit(()=>{savePreset(name,Number(length),apps.filter(a=>available.includes(a)));setName("");setPick(false);},"Preset saved.")}>Save preset</button></section>
 <div className="settingsStack"><section className="configCard"><h2>Timer default</h2><label>Default duration<div className="unit"><input aria-label="Default duration" type="number" min="1" max="120" value={def} onChange={e=>setDef(e.target.value)}/><span>minutes</span><button onClick={()=>commit(()=>{saveDefault(Number(def));onDefault(String(Number(def)));},"Timer default saved.")}>Save default</button></div></label></section>
 <section className="configCard"><h2>Saved presets</h2>{prefs.presets.length===0?<p>Your saved presets will appear here.</p>:prefs.presets.map(p=><div className="savedPreset" key={p.name}><div><b>{p.name}</b><small>{p.minutes} min · {p.apps.length?p.apps.join(", "):"Timer only"}</small></div><div className="presetActions">{remove===p.name?<><button onClick={()=>setRemove(null)}>Cancel</button><button onClick={()=>commit(()=>{deletePreset(p.name);setRemove(null);},"Preset deleted.")}>Confirm delete</button></>:<><button onClick={()=>onPrepare(p)}>Prepare</button><button aria-label={"Delete "+p.name} onClick={()=>setRemove(p.name)}>×</button></>}</div></div>)}</section></div></div>
 <p role="status">{error||message||prefs.warning}</p><button className="back" onClick={onBack}>Back to Focus</button></div>
}
