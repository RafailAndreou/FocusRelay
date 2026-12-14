// Copyright 2026 Rafail Andreou. SPDX-License-Identifier: GPL-2.0-only
package com.mindful.android.alarms

import android.app.*
import android.content.*
import android.content.pm.ServiceInfo
import android.media.*
import android.os.*
import com.mindful.android.R
import androidx.core.app.NotificationCompat

/** Bounded alarm playback with a ringing screen and an independent notification Stop action. */
class WakeAlarmService: Service(){
    companion object {
        @Volatile private var active: WakeAlarmService?=null
        fun isRinging(id: String)=active?.let{it.alarmId==id && runCatching{it.player?.isPlaying==true}.getOrDefault(false)}?:false
        fun isCurrent(id: String, occurrence: Long)=active?.let{it.alarmId==id && it.occurrenceAtMs==occurrence}==true
        fun stopIfRinging(c: Context,id: String,occurrence: Long?=null){
            val s=active
            if(s?.alarmId==id)s.handler.post{
                if(s.alarmId==id&&(occurrence==null||s.occurrenceAtMs==occurrence))s.stopSelf()
            }
        }
        fun stopCurrent(c: Context,id: String,occurrence: Long){
            if(!isCurrent(id,occurrence))return
            try { OwnedAlarms.mark(c,id,"dismissed",expected=occurrence) }
            finally { stopIfRinging(c,id,occurrence) }
        }
    }
    private val handler=Handler(Looper.getMainLooper())
    private var player: MediaPlayer?=null
    private var focus: AudioFocusRequest?=null
    @Volatile private var alarmId: String?=null
    @Volatile private var occurrenceAtMs: Long=0
    private val listener=AudioManager.OnAudioFocusChangeListener{change->if(change<0){alarmId?.let{OwnedAlarms.mark(this,it,"failed","Alarm interrupted by audio focus loss",occurrenceAtMs)};stopSelf()}}
    override fun onBind(i: Intent?)=null
    override fun onStartCommand(i: Intent?,flags: Int,startId: Int): Int {
        val id=i?.getStringExtra("id")?:return START_NOT_STICKY.also{if(alarmId==null)stopSelf()}
        val occurrence=i.getLongExtra("occurrenceAtMs",-1)
        val a=OwnedAlarms.get(this,id)?:return START_NOT_STICKY.also{if(alarmId==null)stopSelf()}
        if(isCurrent(id,occurrence))return START_NOT_STICKY
        if(occurrence!=OwnedAlarms.occurrence(a)||!OwnedAlarms.enabled(this)||!OwnedAlarmPolicy.mayRing(a.optString("state"),occurrence,System.currentTimeMillis()))return START_NOT_STICKY.also{if(alarmId==null)stopSelf()}
        // Overlapping alarms share one player; never leave a superseded notification ringing.
        alarmId?.let{OwnedAlarms.mark(this,it,"dismissed","Superseded by another alarm",occurrenceAtMs)};releaseAudio()
        alarmId=id;occurrenceAtMs=occurrence;active=this;OwnedAlarms.channel(this)
        val dismiss=OwnedAlarms.stopIntent(this,id,occurrence)
        val ringing=AlarmRingingActivity.pendingIntent(this,id,occurrence)
        val nm=getSystemService(Context.NOTIFICATION_SERVICE) as NotificationManager
        val builder=NotificationCompat.Builder(this,OwnedAlarms.CHANNEL)
            .setSmallIcon(R.drawable.ic_focus_mode).setContentTitle(a.getString("label"))
            .setContentText("FocusRelay alarm · Tap Stop to silence").setCategory(NotificationCompat.CATEGORY_ALARM)
            .setPriority(NotificationCompat.PRIORITY_MAX).setVisibility(NotificationCompat.VISIBILITY_PUBLIC)
            .setOngoing(true).setContentIntent(ringing).addAction(0,"Stop",dismiss)
        if(Build.VERSION.SDK_INT<34||nm.canUseFullScreenIntent())builder.setFullScreenIntent(ringing,true)
        val n=builder.build()
        try{
            if(Build.VERSION.SDK_INT>=29)startForeground(9321,n,ServiceInfo.FOREGROUND_SERVICE_TYPE_MEDIA_PLAYBACK)else startForeground(9321,n)
            val audio=getSystemService(Context.AUDIO_SERVICE) as AudioManager
            val attrs=AudioAttributes.Builder().setUsage(AudioAttributes.USAGE_ALARM).setContentType(AudioAttributes.CONTENT_TYPE_SONIFICATION).build()
            val granted=if(Build.VERSION.SDK_INT>=26){val req=AudioFocusRequest.Builder(AudioManager.AUDIOFOCUS_GAIN_TRANSIENT).setAudioAttributes(attrs).setOnAudioFocusChangeListener(listener).build();focus=req;audio.requestAudioFocus(req)}else audio.requestAudioFocus(listener,AudioManager.STREAM_ALARM,AudioManager.AUDIOFOCUS_GAIN_TRANSIENT)
            check(granted==AudioManager.AUDIOFOCUS_REQUEST_GRANTED){"Alarm audio focus unavailable"}
            val uri=RingtoneManager.getDefaultUri(RingtoneManager.TYPE_ALARM)?:RingtoneManager.getDefaultUri(RingtoneManager.TYPE_NOTIFICATION)
            check(uri!=null){"No alarm sound configured"}
            player=MediaPlayer().also{it.setAudioAttributes(attrs);it.setDataSource(this@WakeAlarmService,uri);it.isLooping=true;it.setWakeMode(this@WakeAlarmService,PowerManager.PARTIAL_WAKE_LOCK);it.prepare();it.start()}
            OwnedAlarms.mark(this,id,"ringing",expected=occurrence)
            handler.removeCallbacksAndMessages(null);handler.postDelayed({OwnedAlarms.mark(this,id,"missed","Stopped after ten minutes",occurrence);stopSelf()},10*60000L)
        }catch(e:Exception){OwnedAlarms.mark(this,id,"failed",e.message?:"Alarm playback failed",occurrence);stopSelf()}
        return START_NOT_STICKY
    }
    private fun releaseAudio(){runCatching{player?.release()};player=null;val audio=getSystemService(Context.AUDIO_SERVICE) as AudioManager;if(Build.VERSION.SDK_INT>=26)focus?.let{audio.abandonAudioFocusRequest(it)}else audio.abandonAudioFocus(listener);focus=null}
    override fun onDestroy(){handler.removeCallbacksAndMessages(null);releaseAudio();alarmId?.let{if(OwnedAlarms.get(this,it)?.optString("state")=="ringing")OwnedAlarms.mark(this,it,"missed","Playback stopped",occurrenceAtMs)};if(active===this)active=null;stopForeground(STOP_FOREGROUND_REMOVE);super.onDestroy()}
}
