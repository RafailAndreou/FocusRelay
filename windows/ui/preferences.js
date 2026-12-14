const prefix = "focusrelay.presets.v1.";
const defaultKey = "focusrelay.defaultMinutes.v1";
export const validMinutes = n => Number.isInteger(n) && n >= 1 && n <= 120;
export const presetKey = name => prefix + name.trim().normalize("NFC").toLowerCase();

export function readPreferences() {
 const result = {minutes:25, presets:[], warning:""};
 try {
  const value = localStorage.getItem(defaultKey);
  if (value !== null && validMinutes(Number(value))) result.minutes = Number(value);
  else if (value !== null) result.warning = "The saved timer default could not be read.";
  for (const key of Object.keys(localStorage).filter(k => k.startsWith(prefix))) {
   try {
    const p = JSON.parse(localStorage.getItem(key));
    if (!p || typeof p.name !== "string" || !p.name.trim() || p.name.length>48 || presetKey(p.name)!==key || !validMinutes(p.minutes) || !Array.isArray(p.apps) || !p.apps.every(a=>typeof a==="string")) throw Error();
    result.presets.push(p);
   } catch { result.warning = "A damaged preset could not be loaded."; }
  }
  result.presets.sort((a,b)=>a.name.localeCompare(b.name));
 } catch { result.warning = "Local settings storage is unavailable."; }
 return result;
}
export function saveDefault(minutes) {
 if (!validMinutes(minutes)) throw Error("Enter a whole number from 1 to 120.");
 localStorage.setItem(defaultKey,String(minutes));
}
export function savePreset(name,minutes,apps) {
 name = name.trim().normalize("NFC");
 if (!name || name.length>48 || /[\x00-\x1f]/.test(name)) throw Error("Enter a preset name of 1–48 characters.");
 if (!validMinutes(minutes)) throw Error("Enter a whole number from 1 to 120.");
 if (localStorage.getItem(presetKey(name))!==null) throw Error("A preset with that name already exists.");
 localStorage.setItem(presetKey(name),JSON.stringify({name,minutes,apps:[...new Set(apps)]}));
}
export function deletePreset(name) { localStorage.removeItem(presetKey(name)); }
