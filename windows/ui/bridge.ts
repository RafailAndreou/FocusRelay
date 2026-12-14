export type FocusState={status:{available:boolean;active:boolean;start?:number;end?:number};apps:string[];visible?:{name:string;source:string;protected:boolean}[];unavailable?:{name:string;reason:string}[];selected:string[]};
type ScheduleEdit={action:"create";name:string;minutes:number;apps:string[];at:string;days:number}|{action:"disable"|"enable"|"remove";id:string};
export type WindowOption={name:string;path?:string;token?:string;reason?:string};
type Op={window:"list"|"bind";token?:string}|{schedule:ScheduleEdit}|{op:"status"}|{op:"stop"}|{op:"start";minutes:number;apps:string[]};
type Reply={seq:number;state:FocusState;error?:string;windows?:WindowOption[];bound?:string};
const pending=new Map<number,{resolve:(s:Reply)=>void;reject:(e:Error)=>void;timer:number}>();let sequence=0;
window.addEventListener("focusreply",e=>{const r=(e as CustomEvent<Reply>).detail;const item=pending.get(r.seq);if(!item)return;pending.delete(r.seq);clearTimeout(item.timer);if(r.error)item.reject(Error(r.error));else item.resolve(r)});
function send(op:Op):Promise<Reply>{
 const port=(window as Window&{chrome?:{webview?:{postMessage:(s:string)=>void}}}).chrome?.webview;
 if(!port)return Promise.reject(Error("Open FocusRelayWeb.exe to connect to the timer."));
 const seq=++sequence;return new Promise((resolve,reject)=>{const timer=window.setTimeout(()=>{pending.delete(seq);reject(Error("Local timer did not respond."))},3500);pending.set(seq,{resolve,reject,timer});port.postMessage(JSON.stringify({key:document.documentElement.dataset.key,seq,...op}))});
}
const request=async(op:Op)=>(await send(op)).state;
export const bridge={windowList:()=>send({window:"list"}),windowBind:(token:string)=>send({window:"bind",token}),schedule:(schedule:ScheduleEdit)=>request({schedule}),status:()=>request({op:"status"}),start:(minutes:number,apps:string[])=>request({op:"start",minutes,apps}),stop:()=>request({op:"stop"})};
