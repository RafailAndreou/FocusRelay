import assert from "node:assert/strict";
import {readFileSync} from "node:fs";
const {clockTime,endTime}=await import("data:text/javascript;base64,"+readFileSync(new URL("./timeRange.js",import.meta.url)).toString("base64"));
assert.equal(clockTime("12:00 AM"),"00:00");assert.equal(clockTime("12:00 pm"),"12:00");
assert.equal(clockTime("21:00 PM"),"");assert.equal(clockTime("24:05"),"");
assert.equal(endTime("23:50",25,127,new Date(2026,0,1)),"00:15 next day");
assert.equal(endTime("09:15",45,127,new Date(2026,0,1)),"10:00");
if (process.env.TZ==="America/New_York"){
 assert.equal(endTime("01:50",25,1,new Date(2026,2,7)),"03:15");
 assert.equal(endTime("01:50",25,1,new Date(2026,9,31)),"01:15");
}
