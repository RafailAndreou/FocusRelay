import React,{useState,useEffect,useRef} from "react";
import {createRoot} from "react-dom/client";
import {Schedules} from "./Schedules";
import {Settings} from "./Settings";
import {readPreferences} from "./preferences";
import {Picker} from "./Picker";
import {bridge} from "./bridge";
function Icon({type,size=20}){
 const paths={focus:<><circle cx="12" cy="12" r="8"/><circle cx="12" cy="12" r="3"/><path d="M12 2v3m0 14v3M2 12h3m14 0h3"/></>,settings:<><path d="m9 3 1-1h4l1 3 3 1 2 2-1 3 1 3-2 2-3 1-1 3h-4l-1-3-3-1-2-2 1-3-1-3 2-2 3-1z"/><circle cx="12" cy="11" r="3"/></>,shield:<><path d="m12 2 8 3v6c0 5-4 8-8 11-4-3-8-6-8-11V5z"/><path d="m8 11 3 3 5-6"/></>,link:<><path d="m9 15 6-6m-6 4-1 1a3 3 0 0 0 4 4l3-3m0-4 1-1a3 3 0 0 0-4-4l-3 3"/></>,check:<path d="m5 12 4 4 10-10"/>};
 return <svg width={size} height={size} viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.7" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">{paths[type]}</svg>
}
function Mark({name}){
 let art=<><circle cx="15" cy="15" r="14" fill="#24505a"/><path d="M12 9v12m6-12v12" stroke="#85e4cf" strokeWidth="3"/></>;
 if(name==="Steam")art=<><circle cx="15" cy="15" r="14" fill="#234564"/><g stroke="#e9f6ff" strokeWidth="2.5" fill="none"><circle cx="20" cy="10" r="4"/><circle cx="11" cy="19" r="3"/><path d="m2 16 8 4m3-3 6-5"/></g></>;
 if(name==="Spotify desktop")art=<><circle cx="15" cy="15" r="14" fill="#37d85d"/><g fill="none" stroke="#102b1b" strokeWidth="2" strokeLinecap="round"><path d="M6 11q10-4 19 2m-18 2q8-3 16 2m-15 2q7-3 13 1"/></g></>;
 if(name==="VLC media player")art=<><path fill="#ff983f" d="M13 3h4l8 21H5zM3 24h24v3H3z"/><path fill="#fff3df" d="M11 9h8l1 4h-10zm-3 9h14l1 3H7z"/></>;
 return <svg width="30" height="30" viewBox="0 0 30 30" aria-hidden="true">{art}</svg>
}
function Focus(){
 const [prefs,setPrefs]=useState(readPreferences),[prepared,setPrepared]=useState("");
 const refresh=()=>setPrefs(readPreferences());
 useEffect(()=>{window.addEventListener("storage",refresh);return()=>window.removeEventListener("storage",refresh)},[]);
 const [state,show]=useState(null),[minutes,duration]=useState(()=>String(prefs.minutes)),[selected,choose]=useState([]),[settings,edit]=useState(false),[web,expand]=useState(false),[error,report]=useState(""),[busy,wait]=useState(false);
 const [picker,setPicker]=useState(false),[added,setAdded]=useState([]);
 const acknowledged=useRef(false);
 useEffect(()=>{if(state&&!acknowledged.current){acknowledged.current=true;window.chrome?.webview?.postMessage(JSON.stringify({key:document.documentElement.dataset.key,ui:"ready"}))}},[state]);
 const locked=useRef(false),version=useRef(0);
 useEffect(()=>{let done=false,polling=false;async function poll(){if(polling||locked.current)return;polling=true;const id=++version.current;try{const s=await bridge.status();if(!done&&version.current===id)show(s)}catch(e){if(!done&&id===version.current){show(null);report(e.message)}}finally{polling=false}}poll();const timer=setInterval(poll,600);return()=>{done=true;clearInterval(timer)}},[]);
 const s=state?.status,active=!!s?.active,now=Date.now(),valid=Number.isInteger(+minutes)&&+minutes>=1&&+minutes<=120;
 const sec=active?Math.max(0,Math.ceil((s.end-now)/1000)):valid?+minutes*60:0;
 const fraction=active?Math.max(0,Math.min(1,(s.end-now)/(s.end-s.start))):1;
 async function act(){if(locked.current)return;locked.current=true;++version.current;wait(true);try{show(await(active?bridge.stop():bridge.start(+minutes,selected)));report("")}catch(e){report(e.message)}finally{locked.current=false;wait(false)}}
 function prepare(p){
  if(active||!s?.available)return;
  const safe=p.apps.filter(a=>state.apps.includes(a));
  duration(String(p.minutes));choose(safe);setAdded(safe);setPrepared(p.name+(safe.length<p.apps.length?" · Unavailable apps omitted":""));edit(false);
 }
 return <main><aside><div className="brand"><i><svg width="12" height="14" viewBox="0 0 12 14"><path d="M3 2v10m6-10v10" stroke="currentColor" strokeWidth="2.2" strokeLinecap="round"/></svg></i>FocusRelay</div><nav>{["Focus","Settings","Schedules"].map((v,i)=><button key={v} className={(active?!i:settings===[false,true,"schedules"][i])?"current":""} disabled={!!i&&(active||!s?.available)} onClick={()=>edit([false,true,"schedules"][i])}><Icon type={i?"settings":"focus"}/>{v}</button>)}</nav></aside>
 {settings==="schedules"&&!active?<Schedules refresh={refresh} state={state} show={show} prefs={prefs}/>:settings&&!active?<Settings prefs={prefs} refresh={refresh} minutes={minutes} selected={selected} available={state?.apps||[]} onDefault={v=>{duration(v);setPrepared("")}} onPrepare={prepare} onBack={()=>edit(false)}/>:<div className="work"><div className="panels"><section className="session"><h1>Focus session</h1><div className={"status "+(active?"live":"")}><b/>{!state?"Connecting":!s.available?"Timer unavailable":active?"Session active":"Ready to focus"}</div>
 {!active&&prepared&&<small className="prepared">{prepared}</small>}
 <div className="dial"><svg viewBox="0 0 240 240" role="img" aria-label={sec+" seconds remaining"}><circle cx="120" cy="120" r="105" fill="none" stroke="#394650" strokeWidth="9"/><circle cx="120" cy="120" r="105" fill="none" stroke={active?"#45dfb6":"#3d8a7a"} strokeWidth="9" strokeLinecap="round" strokeDasharray={fraction*2*Math.PI*105+" "+2*Math.PI*105} transform="rotate(-90 120 120)"/><text x="120" y="137" textAnchor="middle" fill="#f3f6fa" fontSize="49" fontWeight="600" letterSpacing="-2">{String(Math.floor(sec/60)).padStart(2,"0")}:{String(sec%60).padStart(2,"0")}</text></svg></div>
 {!active&&<label className="oneOff">Session duration <input aria-label="Session duration" type="number" min="1" max="120" value={minutes} onChange={e=>{duration(e.target.value);setPrepared("")}}/> min</label>}
 <div className="action"><button className={active?"stop":"start"} disabled={busy||(!active&&(!s?.available||!valid))} onClick={act}>{active?"Stop session":"Start session"}</button>{error&&<small role="alert">{error}</small>}</div></section>
 <section className="apps"><div className="appHeading"><h2>Pause apps</h2><button className="addApps" disabled={active||!s?.available} onClick={()=>setPicker(true)}>+ Add apps</button></div><p>{active?"Checked apps are paused during this session.":"Check the apps to pause when you start."}</p>
 {picker&&!active&&<Picker inventory={state?.inventory} show={show} windowSources={state?.windowSources||{}} visible={state?.visible||[]} apps={state?.apps||[]} unavailable={state?.unavailable||[]} added={added} Mark={Mark} onAdd={name=>setAdded(old=>old.includes(name)?old:[...old,name])} onClose={()=>setPicker(false)}/>}
 {added.length===0&&!active&&<div className="empty">No apps added yet.</div>}
 <div className="rows">{[...new Set([...added,...(active?state.selected:[])])].map(name=>{const picked=(active?state.selected:selected).includes(name);return <label className="row" key={name}><Mark name={name}/><span>{name}</span><input type="checkbox" checked={picked} disabled={active} onChange={()=>{setPrepared("");choose(v=>v.includes(name)?v.filter(a=>a!==name):[...v,name])}}/><i className={"box "+(picked?"on":"")}>{picked&&<Icon type="check" size={15}/>}</i></label>})}</div><button className="website" aria-expanded={web} onClick={()=>expand(!web)}><Icon type="link" size={24}/><span>Website blocking<small>Optional browser extension</small></span><em>{web?"⌃":"›"}</em></button>{web&&<p>Choose sites in the FocusRelay extension in Edge or Chrome. It follows this timer.</p>}</section></div><footer><Icon type="shield" size={17}/>System apps stay available</footer></div>}</main>
}
createRoot(document.getElementById("root")).render(<Focus/>);
