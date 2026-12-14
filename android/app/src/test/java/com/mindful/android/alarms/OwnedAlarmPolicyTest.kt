// Copyright 2026 Rafail Andreou. SPDX-License-Identifier: GPL-2.0-only
package com.mindful.android.alarms
import org.junit.Assert.*
import org.junit.Test
import java.time.Instant
import java.time.LocalTime
import java.time.ZoneId

class OwnedAlarmPolicyTest {
    @Test fun syncedRequestSchedulesWithoutUi(){assertEquals("scheduled",OwnedAlarmPolicy.decision("requested",false,true,true,10000,1000))}
    @Test fun permissionMissingFailsExplicitly(){assertEquals("failed",OwnedAlarmPolicy.decision("requested",false,true,false,10000,1000))}
    @Test fun noConsentRequiresLocalAction(){assertEquals("user_action_required",OwnedAlarmPolicy.decision("requested",false,false,true,10000,1000))}
    @Test fun futureAlarmSurvivesReboot(){assertEquals("scheduled",OwnedAlarmPolicy.decision("scheduled",false,true,true,10000,1000))}
    @Test fun overdueRebootNeverReplaysAlarm(){assertEquals("missed",OwnedAlarmPolicy.decision("scheduled",false,true,true,1000,10000))}
    @Test fun duplicateReceiverNeverStartsRingingTwice(){assertTrue(OwnedAlarmPolicy.mayRing("scheduled",1000,1001));assertFalse(OwnedAlarmPolicy.mayRing("ringing",1000,1001))}
    @Test fun staleBroadcastIsIgnored(){assertFalse(OwnedAlarmPolicy.mayRing("scheduled",1000,62000))}
    @Test fun earlyBroadcastIsIgnored(){assertFalse(OwnedAlarmPolicy.mayRing("scheduled",1000,999))}
    @Test fun cancelBeforeAndDuringRinging(){for(s in listOf("scheduled","ringing"))assertEquals("cancelled",OwnedAlarmPolicy.decision(s,true,true,true,1000,1001))}
    @Test fun dismissAndCancelAreDurableTombstones(){for(s in listOf("dismissed","cancelled"))assertEquals(s,OwnedAlarmPolicy.decision(s,false,true,true,10000,1000))}
    @Test fun ringingHasBoundedLifetime(){assertEquals("missed",OwnedAlarmPolicy.decision("ringing",false,true,true,1000,601001))}

    private fun ms(s: String) = Instant.parse(s).toEpochMilli()
    private val zone = ZoneId.of("Europe/Athens")
    private val allDays = (1..7).toSet()
    @Test fun dailyKeepsWallTimeAcrossSpringClockChange() {
        val anchor = ms("2026-03-28T05:30:00Z")
        assertEquals(ms("2026-03-29T04:30:00Z"), OwnedAlarmPolicy.nextOccurrence(anchor, anchor, zone, allDays))
    }
    @Test fun nonexistentLocalTimeShiftsByGapOnlyForThatOccurrence() {
        val wall = LocalTime.of(3,30)
        val before = ms("2026-03-28T23:00:00Z")
        val shifted = OwnedAlarmPolicy.nextWallTime(wall,before,zone,allDays)
        assertEquals(ms("2026-03-29T01:30:00Z"),shifted)
        assertEquals(ms("2026-03-30T00:30:00Z"),OwnedAlarmPolicy.nextWallTime(wall,shifted,zone,allDays))
    }
    @Test fun repeatedLocalTimeDoesNotRingTwiceOnFallBack() {
        val wall = LocalTime.of(3,30)
        val first = OwnedAlarmPolicy.nextWallTime(wall,ms("2026-10-24T22:00:00Z"),zone,allDays)
        assertEquals(ms("2026-10-25T00:30:00Z"),first)
        assertEquals(ms("2026-10-26T01:30:00Z"),OwnedAlarmPolicy.nextWallTime(wall,first,zone,allDays))
    }
    @Test fun overdueRecurrenceSkipsMissedDaysAndHonorsWeekdays() {
        val anchor = ms("2026-11-02T05:30:00Z")
        assertEquals(anchor,OwnedAlarmPolicy.nextOccurrence(anchor,anchor-60_000,zone,setOf(1)))
        assertEquals(ms("2026-11-16T05:30:00Z"),OwnedAlarmPolicy.nextOccurrence(anchor,ms("2026-11-10T07:30:00Z"),zone,setOf(1)))
    }
}
