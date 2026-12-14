// Copyright 2026 Rafail Andreou. SPDX-License-Identifier: GPL-2.0-only
package com.mindful.android.alarms

import java.time.Instant
import java.time.LocalTime
import java.time.ZoneId

/** Wall-clock recurrences and bounded one-shot playback; missed occurrences never replay. */
object OwnedAlarmPolicy {
    val terminal=setOf("cancelled","dismissed","expired","missed")
    fun decision(state: String,cancel: Boolean,enabled: Boolean,ready: Boolean,trigger: Long,now: Long): String=when {
        cancel->"cancelled"
        state in terminal->state
        !enabled->"user_action_required"
        trigger<=now->if(state=="ringing"&&now-trigger<10*60000L)"ringing" else "missed"
        !ready->"failed"
        else->"scheduled"
    }
    fun nextOccurrence(anchorMs: Long, afterMs: Long, zone: ZoneId, days: Set<Int>): Long {
        require(days.isNotEmpty() && days.all { it in 1..7 })
        if (anchorMs > afterMs) return anchorMs
        val time = Instant.ofEpochMilli(anchorMs).atZone(zone).toLocalTime()
        return nextWallTime(time, afterMs, zone, days)
    }

    fun nextWallTime(time: LocalTime, afterMs: Long, zone: ZoneId, days: Set<Int>): Long {
        require(days.isNotEmpty() && days.all { it in 1..7 })
        val date = Instant.ofEpochMilli(afterMs).atZone(zone).toLocalDate()
        for (offset in 0L..7L) {
            val day = date.plusDays(offset)
            if (day.dayOfWeek.value !in days) continue
            // At a spring gap use Java's shift forward; at a fall overlap ring only
            // once, at the earlier offset (except the explicitly scheduled anchor).
            val candidate = day.atTime(time).atZone(zone).toInstant().toEpochMilli()
            if (candidate > afterMs) return candidate
        }
        error("Unable to find the next alarm occurrence")
    }

    fun mayRing(state: String,trigger: Long,now: Long)=state=="scheduled"&&now>=trigger&&now-trigger<=60000
}
