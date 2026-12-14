// Copyright 2026 Rafail Andreou. SPDX-License-Identifier: GPL-2.0-only
package com.mindful.android.alarms

import android.app.*
import android.content.*
import android.media.AudioManager
import android.net.Uri
import android.os.Build
import com.mindful.android.MainActivity
import com.mindful.android.remote.RemoteScheduler
import org.json.JSONObject
import org.json.JSONArray
import java.time.LocalTime
import java.time.ZoneId
import java.util.UUID

/** Owns only explicitly consented FocusRelay alarms, never another Clock app's alarms. */
object OwnedAlarms {
    const val CHANNEL="focusrelay_wake_alarm_v1"
    private const val OCCURRENCE = "occurrenceAtMs"
    private const val WEEK_MS = 7 * 86_400_000L
    private fun prefs(c: Context)=c.getSharedPreferences("focusrelay_owned_alarms_v1",Context.MODE_PRIVATE)
    fun enabled(c: Context)=prefs(c).getBoolean("enabled",false)
    private fun records(c: Context)=JSONObject(prefs(c).getString("records","{}")!!)
    private fun save(c: Context,all: JSONObject){check(prefs(c).edit().putString("records",all.toString()).commit()){"Cannot persist alarm schedule"}}
    fun channel(c: Context){if(Build.VERSION.SDK_INT>=26)(c.getSystemService(Context.NOTIFICATION_SERVICE) as NotificationManager).createNotificationChannel(NotificationChannel(CHANNEL,"FocusRelay wake-up alarms",NotificationManager.IMPORTANCE_HIGH).apply{description="FocusRelay alarm ringing and Stop controls";setSound(null,null)})}
    fun readiness(c: Context): String? {
        channel(c)
        if(!RemoteScheduler.exactAllowed(c))return "Grant Alarms & reminders access"
        val nm=c.getSystemService(Context.NOTIFICATION_SERVICE) as NotificationManager
        if(!nm.areNotificationsEnabled())return "Allow FocusRelay notifications for Stop controls"
        if(Build.VERSION.SDK_INT>=26&&nm.getNotificationChannel(CHANNEL)?.importance==NotificationManager.IMPORTANCE_NONE)return "Enable the FocusRelay wake-up alarms notification channel"
        if((c.getSystemService(Context.AUDIO_SERVICE) as AudioManager).getStreamVolume(AudioManager.STREAM_ALARM)==0)return "Alarm volume is muted; increase it locally"
        return null
    }
    private fun fire(c: Context,id: String)=PendingIntent.getBroadcast(c,0,Intent(c,OwnedAlarmReceiver::class.java).setAction("RING").setData(Uri.parse("focusrelay://alarm/"+id)),PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE)
    private fun manager(c: Context)=c.getSystemService(Context.ALARM_SERVICE) as AlarmManager
    fun show(c: Context)=PendingIntent.getActivity(c,3821,Intent(c,MainActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK),PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT)
    fun stopIntent(c: Context, id: String, occurrence: Long) =
        PendingIntent.getBroadcast(c, 0, Intent(c, OwnedAlarmReceiver::class.java).setAction("DISMISS")
            .setData(Uri.parse("focusrelay://stop/$occurrence/$id")).putExtra(OCCURRENCE, occurrence),
            PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT)

    fun occurrence(a: JSONObject): Long = if (a.optString("state")=="ringing" && a.has("ringingAtMs"))
        a.getLong("ringingAtMs")
    else a.optLong("nextTriggerAtMs", a.getLong("triggerAtMs"))

    private fun register(c: Context,id: String,trigger: Long) =
        manager(c).setAlarmClock(AlarmManager.AlarmClockInfo(trigger,show(c)),fire(c,id))
    private fun isRepeating(a: JSONObject): Boolean = (a.optJSONArray("daysOfWeek")?.length() ?: 0) > 0
    private fun nextOccurrence(a: JSONObject, now: Long): Long {
        val anchor = a.getLong("triggerAtMs")
        if (anchor > now) return anchor
        val zone = ZoneId.of(a.getString("timeZone"))
        val days = AlarmPolicy.days(a)
        return if (a.optBoolean("local")) {
            OwnedAlarmPolicy.nextWallTime(LocalTime.of(a.getInt("localHour"), a.getInt("localMinute")), now, zone, days)
        } else OwnedAlarmPolicy.nextOccurrence(anchor, now, zone, days)
    }

    @Synchronized fun setup(c: Context,value: Boolean){
        if(value)require(readiness(c)==null){readiness(c)?:"Alarm permissions missing"}
        check(prefs(c).edit().putBoolean("enabled",value).commit())
        if(!value){val all=records(c);for(id in all.keys().asSequence().toList()){
            val a=all.getJSONObject(id);manager(c).cancel(fire(c,id));if(a.optString("state") !in OwnedAlarmPolicy.terminal)a.put("state","cancelled").put("updatedAt",System.currentTimeMillis())
            a.remove("nextTriggerAtMs")
            if(a.optBoolean("local"))all.remove(id)
        };save(c,all);c.stopService(Intent(c,WakeAlarmService::class.java))}
    }
    @Synchronized fun createLocalDaily(c: Context, hour: Int, minute: Int, name: String): JSONObject {
        require(enabled(c)) { "Enable FocusRelay alarms first" }
        readiness(c)?.let { error(it) }
        val time = LocalTime.of(hour, minute)
        val label = name.trim().ifEmpty { "Wake up" }
        require(label.length <= 80 && label.none { it < ' ' }) { "Enter a short, single-line alarm name" }
        require(localAlarms(c).count { it.optString("state") != "cancelled" } < 16) { "Remove an existing local alarm first" }
        val now = System.currentTimeMillis()
        val zone = ZoneId.systemDefault()
        val days = (1..7).toSet()
        val anchor = OwnedAlarmPolicy.nextWallTime(time, now, zone, days)
        val d = JSONObject().put("id", "alarm-local-" + UUID.randomUUID().toString()).put("label", label)
            .put("delivery", "focusrelay").put("local", true).put("localHour", hour).put("localMinute", minute)
            .put("daysOfWeek", JSONArray(days.toList())).put("timeZone", zone.id).put("skipUi", false)
            .put("createdAt", now).put("updatedAt", now).put("triggerAtMs", anchor)
        return reconcile(c, d).also { if (it.optString("state") != "scheduled") error(it.optString("error","Could not schedule alarm")) }
    }
    @Synchronized fun localAlarms(c: Context): List<JSONObject> {
        val all = records(c)
        return all.keys().asSequence().map { all.getJSONObject(it) }.filter { it.optBoolean("local") }.toList()
    }
    @Synchronized fun deleteLocal(c: Context,id: String) {
        val all=records(c);val a=all.optJSONObject(id)?:return
        require(a.optBoolean("local")) { "This alarm is managed by the relay" }
        manager(c).cancel(fire(c,id));all.remove(id);save(c,all);WakeAlarmService.stopIfRinging(c,id)
    }

    @Synchronized fun reconcile(c: Context,d: JSONObject,recovering: Boolean=false): JSONObject {
        val all=records(c);val id=d.getString("id");val a=all.optJSONObject(id)?:JSONObject(d.toString()).put("state","requested")
        val now=System.currentTimeMillis();val issue=readiness(c)
        val previous=a.optString("state")
        val repeating=isRepeating(a)
        val running=previous=="ringing"&&WakeAlarmService.isRinging(id)
        val oldTrigger=occurrence(a)
        if (d.has("cancelRequestedAt")) a.put("cancelRequestedAt",d.getLong("cancelRequestedAt"))
        // During the broadcast delivery window do not let a heartbeat erase the firing
        // occurrence or re-register Android's already-due PendingIntent.
        val due=!recovering&&enabled(c)&&!a.has("cancelRequestedAt")&&OwnedAlarmPolicy.mayRing(previous,oldTrigger,now)
        if (due) return JSONObject(a.toString())
        if (!recovering && enabled(c) && !a.has("cancelRequestedAt") && previous=="ringing" && !running &&
            a.has("nextTriggerAtMs") && OwnedAlarmPolicy.mayRing("scheduled",a.getLong("nextTriggerAtMs"),now)) {
            a.put("state","scheduled").put("updatedAt",now).remove("ringingAtMs")
            all.put(id,a);save(c,all)
            return JSONObject(a.toString())
        }
        val next = when {
            a.has("cancelRequestedAt") -> "cancelled"
            running && enabled(c) -> "ringing"
            repeating && previous != "cancelled" && enabled(c) -> {
                a.put("nextTriggerAtMs", nextOccurrence(a, now))
                if (issue==null) "scheduled" else "failed"
            }
            else -> OwnedAlarmPolicy.decision(
                if(previous=="ringing") "missed" else previous,
                false,enabled(c),issue==null,oldTrigger,now)
        }
        if(next!="scheduled"&&next!="ringing")manager(c).cancel(fire(c,id))
        if(next=="cancelled"){
            a.remove("nextTriggerAtMs")
            a.remove("ringingAtMs")
            WakeAlarmService.stopIfRinging(c,id)
        }
        if(next=="scheduled")try{
            // Persist intent before registration; replaying this stable PendingIntent replaces it.
            a.put("state","requested");all.put(id,a);save(c,all)
            a.remove("ringingAtMs")
            register(c,id,occurrence(a))
            a.put("state","scheduled").remove("error")
        }catch(e:Exception){a.put("state","failed").put("error",(e.message?:"Exact alarm scheduling failed").take(160))}
        else {a.put("state",next);if(next=="failed"||next=="user_action_required")a.put("error",issue?:"Enable FocusRelay alarms locally")else a.remove("error")}
        a.put("updatedAt",maxOf(now,d.optLong("cancelRequestedAt")))
        all.put(id,a)
        val stale=all.keys().asSequence().toList().filter{ key->
            val old=all.getJSONObject(key)
            key!=id && (!isRepeating(old)||old.optString("state")=="cancelled") &&
                maxOf(old.optLong("triggerAtMs"), old.optLong("cancelRequestedAt"))<now-WEEK_MS
        };stale.forEach{all.remove(it)}
        require(all.length()<=64){"Local alarm metadata limit reached"};save(c,all);return JSONObject(a.toString())
    }
    @Synchronized fun get(c: Context,id: String): JSONObject?=records(c).optJSONObject(id)?.let{JSONObject(it.toString())}
    @Synchronized fun mark(c: Context,id: String,state: String,error: String?=null,expected: Long?=null){
        val all=records(c);val a=all.optJSONObject(id)?:return
        val trigger=occurrence(a)
        if(expected!=null&&expected!=trigger)return
        if(a.optString("state")=="cancelled")return
        val now=System.currentTimeMillis()
        if(isRepeating(a)&&state=="ringing"){
            // Arm the following occurrence now, not only after Stop. Android
            // can then still fire it if this process dies while playing audio.
            a.put("ringingAtMs",trigger).put("state","ringing").put("updatedAt",now)
            a.remove("nextTriggerAtMs")
            val next=nextOccurrence(a,maxOf(now,trigger))
            try { register(c,id,next); a.put("nextTriggerAtMs",next); a.remove("error") }
            catch(e: Exception){a.put("error",(e.message?:"Could not pre-arm next occurrence").take(160))}
            save(c,all)
            return
        }
        if(isRepeating(a) && state in setOf("dismissed","missed","failed")){
            a.remove("ringingAtMs")
            // If the upcoming occurrence was pre-armed, keep its PendingIntent
            // until the refreshed registration succeeds.
            a.put("nextTriggerAtMs",nextOccurrence(a,maxOf(now,trigger)))
                .put("lastOccurrenceState",state).put("state","requested").put("updatedAt",now)
            if(error!=null)a.put("lastOccurrenceError",error.take(160))else a.remove("lastOccurrenceError")
            save(c,all)
            reconcile(c,a)
            return
        }
        if(state in OwnedAlarmPolicy.terminal)manager(c).cancel(fire(c,id))
        a.put("state",state).put("updatedAt",now)
        if(error!=null)a.put("error",error.take(160))else a.remove("error")
        save(c,all)
    }
    @Synchronized fun forBroadcast(c: Context,id: String,now: Long): JSONObject? {
        val all=records(c)
        val a=all.optJSONObject(id)?:return null
        // A pre-armed alarm can be delivered after the previous player died
        // without onDestroy. Adopt the due occurrence instead of replaying the old one.
        if(a.optString("state")=="ringing"&&!WakeAlarmService.isRinging(id)&&a.has("nextTriggerAtMs")){
            val next=a.getLong("nextTriggerAtMs")
            if(OwnedAlarmPolicy.mayRing("scheduled",next,now)){
                a.put("state","scheduled").put("updatedAt",now).remove("ringingAtMs")
                save(c,all)
            }
        }
        return a
    }
    @Synchronized fun restore(c: Context){val all=records(c);for(id in all.keys().asSequence().toList())reconcile(c,all.getJSONObject(id),recovering=true)}
}

class OwnedAlarmReceiver: BroadcastReceiver(){
    override fun onReceive(c: Context,i: Intent){
        val id=i.data?.lastPathSegment?:return
        if(i.action=="DISMISS"){
            WakeAlarmService.stopCurrent(c,id,i.getLongExtra("occurrenceAtMs",-1L));return
        }
        if(i.action!="RING"||!OwnedAlarms.enabled(c))return
        val now=System.currentTimeMillis()
        val a=OwnedAlarms.forBroadcast(c,id,now)?:return
        val occurrence=OwnedAlarms.occurrence(a)
        if(!OwnedAlarmPolicy.mayRing(a.optString("state"),occurrence,now))return
        try{val s=Intent(c,WakeAlarmService::class.java).putExtra("id",id).putExtra("occurrenceAtMs",occurrence);if(Build.VERSION.SDK_INT>=26)c.startForegroundService(s)else c.startService(s)}
        catch(e:Exception){OwnedAlarms.mark(c,id,"failed","Android refused alarm playback: ${e.javaClass.simpleName}",occurrence)}
    }
}

class OwnedAlarmRecoveryReceiver: BroadcastReceiver(){
    override fun onReceive(c: Context,i: Intent){val p=goAsync();Thread{try{OwnedAlarms.restore(c)}finally{p.finish()}}.start()}
}
