// Copyright 2026 Rafail Andreou. SPDX-License-Identifier: GPL-2.0-only
package com.mindful.android.modes

import android.app.Activity
import android.content.Context
import android.content.Intent
import android.net.Uri
import android.os.Handler
import android.os.Looper
import android.provider.Settings
import com.mindful.android.MainActivity
import com.mindful.android.remote.RemoteStore
import com.mindful.android.remote.RemoteScheduler
import com.mindful.android.remote.RemoteControlService
import com.mindful.android.services.tracking.MindfulTrackerService
import com.mindful.android.generics.SafeServiceConnection
import io.flutter.plugin.common.MethodCall
import io.flutter.plugin.common.MethodChannel
import org.json.JSONObject
import org.json.JSONArray
import java.net.URL
import java.time.ZoneId
import javax.net.ssl.HttpsURLConnection

class DeviceModeMethodHandler(private val activity: Activity) {
    private val main=Handler(Looper.getMainLooper())
    private fun value(v: Any?): Any?=when(v){null,JSONObject.NULL->null;is JSONObject->v.keys().asSequence().associateWith{value(v.get(it))};is JSONArray->(0 until v.length()).map{value(v.get(it))};else->v}
    private fun refresh(){
        RemoteScheduler.restore(activity)
        main.post{val tracker=SafeServiceConnection(activity,MindfulTrackerService::class.java);tracker.setOnConnectedCallback{it.refreshRemoteBlocks();tracker.unBindService()};tracker.bindService()}
    }
    fun handle(call: MethodCall,result: MethodChannel.Result) {
        try{
            when(call.method){
                "modeState"->{
                    val e=RemoteStore.evaluation(activity);val o=JSONObject().put("timeZone",ZoneId.systemDefault().id).put("connected",RemoteStore.enabled(activity)).put("enabled",DeviceModeStore.enabled(activity)).put("actionsConsent",DeviceModeStore.actionsConsent(activity)).put("usageSharing",DeviceModeStore.usageSharing(activity))
                        .put("automaticAlarmConsent",com.mindful.android.alarms.OwnedAlarms.enabled(activity)).put("automaticAlarmError",com.mindful.android.alarms.OwnedAlarms.readiness(activity)?:JSONObject.NULL).put("alarmScreenAllowed",android.os.Build.VERSION.SDK_INT<34||(activity.getSystemService(Context.NOTIFICATION_SERVICE) as android.app.NotificationManager).canUseFullScreenIntent())
                        .put("localAlarms",JSONArray(com.mindful.android.alarms.OwnedAlarms.localAlarms(activity)))
                        .put("alarmConsent",com.mindful.android.alarms.RemoteAlarms.consent(activity)).put("alarms",com.mindful.android.alarms.RemoteAlarms.reconcile(activity))
                        .put("exclusions",JSONArray(DeviceModeStore.excluded(activity).toList())).put("eligiblePackages",JSONArray(DeviceModeStore.eligible(activity).toList())).put("apps",JSONArray(RemoteStore.sharedApps(activity))).put("deviceModes",RemoteStore.modeJson(activity)).put("nextTransitionMs",e.nextTransitionMs?:JSONObject.NULL)
                        .put("permissions",JSONObject(DeviceModeActions.permissions(activity))).put("errors",JSONArray(DeviceModeActions.errors(activity)))
                        .put("instances",JSONArray((e.modes?.states?:emptyList()).map{s->JSONObject().put("id",s.instance.id).put("name",s.instance.name).put("mode",s.instance.mode).put("phase",s.phase).put("endAtMs",s.window?.endAtMs?:s.instance.expiresAtMs).put("allowedPackages",JSONArray(s.instance.allowedPackages.toList())).put("blockedPackages",JSONArray(s.blocked.toList())).put("alarmAtMs",s.instance.alarmAtMs?:JSONObject.NULL)}))
                        .put("exceptions",JSONArray((e.modes?.exceptions?:emptyList()).map{x->JSONObject().put("id",x.id).put("instanceId",x.instanceId).put("packageName",x.packageName).put("untilMs",x.untilMs)}))
                    result.success(value(o));return
                }
                "modeSetup"->{DeviceModeStore.setup(activity,call.argument<Boolean>("enabled")==true,call.argument<Boolean>("actionsConsent")==true,call.argument<Boolean>("usageSharing")==true,(call.argument<List<String>>("exclusions")?:emptyList()).toSet());refresh()}
                "endModeLocally"->{DeviceModeStore.stop(activity,call.argument<String>("instanceId")?:"");DeviceModeRuntime.reconcile(activity,RemoteStore.evaluation(activity));refresh()}
                "emergencyEndModes"->{DeviceModeStore.emergencyStop(activity);DeviceModeRuntime.reconcile(activity,RemoteStore.evaluation(activity));refresh()}
                "modePermission"->{
                    val name=call.argument<String>("name");require(name in setOf("dnd","brightness"))
                    main.post{try{activity.startActivity(if(name=="dnd")Intent(Settings.ACTION_NOTIFICATION_POLICY_ACCESS_SETTINGS)else Intent(Settings.ACTION_MANAGE_WRITE_SETTINGS,Uri.parse("package:${activity.packageName}")));result.success(true)}catch(e:Exception){result.error("MODE_PERMISSION",e.message,null)}};return
                }
                "automaticAlarmConsent"->{com.mindful.android.alarms.OwnedAlarms.setup(activity,call.argument<Boolean>("enabled")==true);refresh()}
                "alarmPermissions"->{main.post{try{
                    if(android.os.Build.VERSION.SDK_INT>=31&&!com.mindful.android.remote.RemoteScheduler.exactAllowed(activity))activity.startActivity(Intent(Settings.ACTION_REQUEST_SCHEDULE_EXACT_ALARM,Uri.parse("package:${activity.packageName}")))
                    else activity.startActivity(Intent(Settings.ACTION_APP_NOTIFICATION_SETTINGS).putExtra(Settings.EXTRA_APP_PACKAGE,activity.packageName))
                    result.success(true)
                }catch(e:Exception){result.error("ALARM_PERMISSION",e.message,null)}};return}
                "alarmScreenPermission"->{main.post{try{
                    if(android.os.Build.VERSION.SDK_INT>=34)
                        activity.startActivity(Intent(Settings.ACTION_MANAGE_APP_USE_FULL_SCREEN_INTENT,Uri.parse("package:${activity.packageName}")))
                    result.success(true)
                }catch(e:Exception){result.error("ALARM_PERMISSION",e.message,null)}};return}
                "createLocalDailyAlarm"->{com.mindful.android.alarms.OwnedAlarms.createLocalDaily(
                    activity,requireNotNull(call.argument<Int>("hour")),requireNotNull(call.argument<Int>("minute")),call.argument<String>("label").orEmpty())}
                "deleteLocalAlarm"->{com.mindful.android.alarms.OwnedAlarms.deleteLocal(activity,requireNotNull(call.argument<String>("id")))}
                "dismissOwnedAlarm"->{
                    val id=requireNotNull(call.argument<String>("id"))
                    val a=com.mindful.android.alarms.OwnedAlarms.get(activity,id)
                    if(a!=null) {
                        val occurrence=com.mindful.android.alarms.OwnedAlarms.occurrence(a)
                        if(com.mindful.android.alarms.WakeAlarmService.isCurrent(id,occurrence))
                            com.mindful.android.alarms.WakeAlarmService.stopCurrent(activity,id,occurrence)
                        else if((a.optJSONArray("daysOfWeek")?.length()?:0)==0)
                            com.mindful.android.alarms.OwnedAlarms.mark(activity,id,"dismissed",expected=occurrence)
                    }
                    refresh()
                }
                "alarmConsent"->{com.mindful.android.alarms.RemoteAlarms.consent(activity,call.argument<Boolean>("enabled")==true);refresh()}
                "launchRemoteAlarm","manageRemoteAlarm"->{
                    val id=call.argument<String>("id")?:""
                    main.post{try{com.mindful.android.alarms.RemoteAlarms.launch(activity,id,call.method=="manageRemoteAlarm");result.success(true)}catch(e:Exception){result.error("REMOTE_ALARM",e.message,null)}};return
                }
                "modeCommand"->{
                    require(RemoteStore.enabled(activity)&&DeviceModeStore.enabled(activity)){"Enable Device Modes locally first"}
                    val operation=call.argument<String>("operation")?:""
                    require(operation in setOf("create_device_mode","update_device_mode","delete_device_mode","activate_device_mode","pause_device_mode","resume_device_mode","stop_device_mode","grant_temporary_app_access","revoke_temporary_app_access","create_mode_sequence","set_alarm","cancel_alarm")){"Unsupported mode operation"}
                    val args=call.argument<Map<String,Any?>>("arguments")?:emptyMap()
                    val connection=URL(RemoteStore.baseUrl(activity)+"/device/modes").openConnection() as HttpsURLConnection
                    try{
                        connection.connectTimeout=10000;connection.readTimeout=10000;connection.instanceFollowRedirects=false;connection.requestMethod="POST";connection.doOutput=true
                        connection.setRequestProperty("Authorization","Bearer "+RemoteStore.token(activity));connection.setRequestProperty("Content-Type","application/json")
                        val bytes=JSONObject().put("operation",operation).put("arguments",JSONObject(args)).toString().toByteArray(Charsets.UTF_8);require(bytes.size<=131072)
                        connection.outputStream.use{it.write(bytes)}
                        if(connection.responseCode!=202)throw IllegalStateException("Mode command was not accepted (HTTP ${connection.responseCode}); local setup may not have synced yet")
                    }finally{connection.disconnect()}
                    main.post{runCatching{RemoteControlService.requestSync(activity)}}
                }
                else->{result.notImplemented();return}
            }
            result.success(true)
        }catch(e:Exception){result.error("DEVICE_MODE",e.message?:"Device mode action failed",null)}
    }
}
