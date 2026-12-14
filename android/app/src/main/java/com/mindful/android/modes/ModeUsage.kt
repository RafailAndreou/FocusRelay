// Copyright 2026 Rafail Andreou. SPDX-License-Identifier: GPL-2.0-only
package com.mindful.android.modes

import android.app.usage.UsageEvents
import android.app.usage.UsageStatsManager
import android.content.Context
import com.mindful.android.helpers.device.PermissionsHelper
import com.mindful.android.remote.RemoteStore
import org.json.JSONObject
import org.json.JSONArray
import java.time.Instant
import java.time.ZoneId

/** Event-derived estimates, not exact launch counters or an invasive activity stream. */
data class UsagePoint(val at: Long,val kind: Int,val packageName: String?,val activity: String? = null)
data class UsageMeasurement(val appSeconds: Map<String,Long>,val screenSeconds: Long?)
object UsageMeasurementEngine {
    // Kinds are independent of Android constants so edge cases can be tested on the JVM.
    const val RESUME=1;const val PAUSE=2;const val SCREEN_ON=3;const val SCREEN_OFF=4
    fun measureIntervals(events: List<UsagePoint>, intervals: List<Pair<Long,Long>>): UsageMeasurement {
        val merged=mutableListOf<Pair<Long,Long>>()
        for(w in intervals.filter{it.second>it.first}.sortedBy{it.first}) {
            val last=merged.lastOrNull();if(last!=null&&w.first<=last.second)merged[merged.lastIndex]=last.first to maxOf(last.second,w.second)else merged.add(w)
        }
        val samples=merged.map{measure(events,it.first,it.second)};val apps=mutableMapOf<String,Long>()
        for(s in samples)for((pkg,seconds)in s.appSeconds)apps[pkg]=(apps[pkg]?:0L)+seconds
        return UsageMeasurement(apps,if(samples.any{it.screenSeconds==null})null else samples.sumOf{it.screenSeconds?:0L})
    }
    fun measure(events: List<UsagePoint>,start: Long,end: Long): UsageMeasurement {
        require(end>=start)
        val opened=mutableMapOf<String,MutableSet<String>>();val since=mutableMapOf<String,Long>();val total=mutableMapOf<String,Long>()
        var screen: Boolean?=null;var screenSince=start;var screenMs=0L;var screenKnownAtStart=false
        fun close(pkg: String,time: Long){since.remove(pkg)?.let{total[pkg]=(total[pkg]?:0)+maxOf(0,time-maxOf(start,it))};opened.remove(pkg)}
        for(e in events.sortedBy{it.at}){
            if(e.at>end)break
            if(e.at<=start&&(e.kind==SCREEN_ON||e.kind==SCREEN_OFF))screenKnownAtStart=true
            when(e.kind){
                SCREEN_ON->{if(screen!=true)screenSince=maxOf(start,e.at);screen=true}
                SCREEN_OFF->{if(screen==true)screenMs+=maxOf(0,e.at-maxOf(start,screenSince));screen=false;opened.keys.toList().forEach{close(it,e.at)}}
                RESUME->{val pkg=e.packageName?:continue;val acts=opened.getOrPut(pkg){mutableSetOf()};if(acts.isEmpty())since[pkg]=e.at;acts.add(e.activity?:"")}
                PAUSE->{val pkg=e.packageName?:continue;opened[pkg]?.let{it.remove(e.activity?:"");if(it.isEmpty())close(pkg,e.at)}}
            }
        }
        for(pkg in opened.keys.toList())close(pkg,end)
        if(screen==true)screenMs+=maxOf(0,end-maxOf(start,screenSince))
        return UsageMeasurement(total.mapValues{minOf((end-start)/1000,it.value/1000)},if(screenKnownAtStart)minOf((end-start)/1000,screenMs/1000)else null)
    }
}
object ModeUsage {
    private data class CachedSample(
        val collectedAt: Long,
        val dayStart: Long,
        val allowedPackages: Set<String>,
        val payload: JSONObject,
    )

    @Volatile private var cached: CachedSample? = null

    fun summary(c: Context): JSONObject {
        val now = System.currentTimeMillis()
        if (!DeviceModeStore.usageSharing(c)) {
            cached = null
            return JSONObject().put("available", false).put("reason", "local_consent_missing").put("collectedAtMs", now)
        }
        if (!PermissionsHelper.getAndAskUsageAccessPermission(c, false)) {
            cached = null
            return JSONObject().put("available", false).put("reason", "usage_permission_missing").put("collectedAtMs", now)
        }
        val allowed = RemoteStore.allowedPackages(c).toSet()
        val zone = ZoneId.systemDefault()
        val day = Instant.ofEpochMilli(now).atZone(zone).toLocalDate().atStartOfDay(zone).toInstant().toEpochMilli()
        val cache = cached
        // Recompute after local midnight or an opt-in change. Never turn a
        // cached estimate into an incomplete one merely because it was reused.
        if (cache != null && isUsageCacheCurrent(now, day, allowed, cache.collectedAt, cache.dayStart, cache.allowedPackages)) {
            return JSONObject(cache.payload.toString())
        }
        return try{
            val raw=RemoteStore.modeJson(c).optJSONArray("instances")?:JSONArray()
            val modes=JSONArray()
            val recent=(0 until raw.length()).map{raw.getJSONObject(it)}.filter{it.getJSONObject("timing").optString("type")=="once"&&it.getJSONObject("timing").getLong("startAtMs")<=now&&it.getLong("expiresAtMs")>now-7*MODE_DAY}.sortedByDescending{it.getLong("createdAtMs")}.take(4)
            val histories=JSONObject(DeviceModeStore.prefs(c).getString("usage_intervals","{}")!!)
            for(i in recent){
                val history=histories.optJSONArray(i.getString("id"))?:continue
                val intervals=(0 until history.length()).map{history.getJSONObject(it)}.map{it.getLong("startAtMs") to minOf(now,it.optLong("endAtMs",it.getLong("windowEnd")))}.filter{it.second>it.first}
                if(intervals.isEmpty())continue
                val start=intervals.minOf{it.first};val end=intervals.maxOf{it.second}
                modes.put(sample(c,start,end,allowed,intervals).put("instanceId",i.getString("id")).put("scope","observed_active_intervals").put("complete",false))
            }
            // Query once for today's and the rolling windows' common event history.
            // A recent window may span midnight; give that window the same boundary
            // lookback as today, without changing today's historical query range.
            val windows = recentUsageWindows(now)
            val points = queryPoints(c, minOf(day, windows.lastOrNull()?.second ?: day), now)
            val todayPoints = points.filter { it.at >= maxOf(0, day - MODE_DAY) }
            check(todayPoints.isNotEmpty()) { "No Android event coverage for today" }
            val recentSamples = JSONArray()
            for ((minutes, start) in windows) {
                val windowPoints = points.filter { it.at >= maxOf(0, start - MODE_DAY) }
                if (windowPoints.isEmpty()) continue
                recentSamples.put(
                    usageWindow(windowPoints, start, now, allowed, includeWatchCoverage = true)
                        .put("windowMinutes", minutes)
                )
            }
            JSONObject().put("available",true).put("collectedAtMs",now)
                .put("today",usageWindow(todayPoints,day,now,allowed)).put("modes",modes)
                .put("recent", recentSamples)
                .also { cached = CachedSample(now, day, allowed, JSONObject(it.toString())) }
        }catch(_: Exception){JSONObject().put("available",false).put("reason","android_usage_unavailable").put("collectedAtMs",now)}
    }
    private fun sample(c: Context, start: Long, end: Long, allowed: Set<String>, intervals: List<Pair<Long, Long>>): JSONObject =
        usageWindow(queryPoints(c, start, end), start, end, allowed, intervals)

    private fun queryPoints(c: Context, start: Long, end: Long): List<UsagePoint> {
        val manager=c.getSystemService(Context.USAGE_STATS_SERVICE) as UsageStatsManager
        val data=manager.queryEvents(maxOf(0,start-MODE_DAY),end)?:throw IllegalStateException("No Android events")
        val points=mutableListOf<UsagePoint>()
        while(data.hasNextEvent()){
            require(points.size<100000){"Usage interval too large"};val e=UsageEvents.Event();data.getNextEvent(e)
            val kind=when(e.eventType){UsageEvents.Event.ACTIVITY_RESUMED->UsageMeasurementEngine.RESUME;UsageEvents.Event.ACTIVITY_PAUSED,UsageEvents.Event.ACTIVITY_STOPPED->UsageMeasurementEngine.PAUSE;UsageEvents.Event.SCREEN_INTERACTIVE->UsageMeasurementEngine.SCREEN_ON;UsageEvents.Event.SCREEN_NON_INTERACTIVE->UsageMeasurementEngine.SCREEN_OFF;else->0}
            if(kind!=0)points.add(UsagePoint(e.timeStamp,kind,e.packageName,e.className))
        }
        if(points.isEmpty())throw IllegalStateException("No Android event coverage")
        return points
    }

    private fun usageWindow(
        points: List<UsagePoint>,
        start: Long,
        end: Long,
        allowed: Set<String>,
        intervals: List<Pair<Long, Long>> = listOf(start to end),
        includeWatchCoverage: Boolean = false,
    ): JSONObject {
        val measurement = UsageMeasurementEngine.measureIntervals(points, intervals)
        val selected = reportedUsagePackages(allowed, measurement, includeWatchCoverage)
        val apps = selected.map { JSONObject().put("packageName", it).put("seconds", measurement.appSeconds[it] ?: 0L) }
        return JSONObject().put("startAtMs",start).put("endAtMs",end)
            .put("screenTimeSeconds",measurement.screenSeconds ?: JSONObject.NULL)
            .put("complete", isUsageWindowComplete(measurement, allowed.size))
            .put("apps",JSONArray(apps)).also {
                if (includeWatchCoverage) it.put("watchCoveredPackages", JSONArray(watchCoveredPackages(selected, measurement)))
            }
    }
}

internal fun isUsageCacheCurrent(
    now: Long, dayStart: Long, allowed: Set<String>,
    cachedAt: Long, cachedDayStart: Long, cachedAllowed: Set<String>,
): Boolean = now >= cachedAt && now - cachedAt < 60_000L &&
    dayStart == cachedDayStart && allowed == cachedAllowed

// Only prioritize the already opt-in distraction packages used by the focus
// watch. This is report ordering, not an opt-in, block, or scheduling rule.
internal val watchedUsagePackages = setOf(
    "app.morphe.android.youtube", "com.google.android.youtube", "com.zhiliaoapp.musically",
    "com.reddit.frontpage", "com.instagram.android", "com.instagram.barcelona",
    "com.facebook.katana", "com.twitter.android", "com.snapchat.android", "tv.twitch.android.app",
)

internal fun reportedUsagePackages(
    allowed: Set<String>, measurement: UsageMeasurement, prioritizeWatch: Boolean,
): List<String> = allowed.sortedWith(
    compareByDescending<String> { prioritizeWatch && it in watchedUsagePackages }
        .thenByDescending { measurement.appSeconds[it] ?: 0L }
).take(50)

// A legacy display row may contain a fallback zero. Only advertise evidence
// when the window has a known screen boundary and Android observed the app.
internal fun watchCoveredPackages(reported: List<String>, measurement: UsageMeasurement): List<String> =
    if (measurement.screenSeconds == null) emptyList() else
        reported.filter { it in watchedUsagePackages && measurement.appSeconds.containsKey(it) }

internal fun isUsageWindowComplete(measurement: UsageMeasurement, allowedCount: Int): Boolean =
    measurement.screenSeconds != null && allowedCount <= 50

/** Longest window last; do not manufacture a partial window near the Unix epoch. */
internal fun recentUsageWindows(end: Long): List<Pair<Int, Long>> =
    listOf(15, 30, 60).mapNotNull { minutes ->
        val duration = minutes * 60_000L
        if (end < duration) null else minutes to (end - duration)
    }
