// Copyright 2026 Rafail Andreou. SPDX-License-Identifier: GPL-2.0-only
package com.mindful.android.modes

import org.junit.Assert.*
import org.junit.Test

class UsageMeasurementTest {
    @org.junit.Test fun activeIntervalsExcludePausesAndMergeOverlaps() {
        val events=listOf(UsagePoint(0,UsageMeasurementEngine.SCREEN_ON,null),UsagePoint(0,UsageMeasurementEngine.RESUME,"app"))
        val sample=UsageMeasurementEngine.measureIntervals(events,listOf(0L to 10000L,5000L to 15000L,25000L to 30000L))
        org.junit.Assert.assertEquals(20L,sample.appSeconds["app"])
        org.junit.Assert.assertEquals(20L,sample.screenSeconds)
    }

    @Test fun overlappingActivitiesAreNotDoubleCounted(){
        val events=listOf(UsagePoint(0,1,"a","one"),UsagePoint(1000,1,"a","two"),UsagePoint(2000,2,"a","one"),UsagePoint(3000,2,"a","two"))
        assertEquals(3L,UsageMeasurementEngine.measure(events,0,4000).appSeconds["a"])
    }
    @Test fun unknownScreenCoverageIsNullNotFabricatedZero(){
        assertNull(UsageMeasurementEngine.measure(listOf(UsagePoint(2000,1,"a")),0,4000).screenSeconds)
    }
    @Test fun screenOffClosesForegroundUsageAndClipsToWindow(){
        val events=listOf(UsagePoint(0,3,null),UsagePoint(1000,1,"a"),UsagePoint(5000,4,null))
        val x=UsageMeasurementEngine.measure(events,2000,8000)
        assertEquals(3L,x.appSeconds["a"]);assertEquals(3L,x.screenSeconds)
    }

    @Test fun cachedUsageRequiresSameDayAndExactOptInSet() {
        val allowed = setOf("app")
        assertTrue(isUsageCacheCurrent(1001, 0, allowed, 1000, 0, allowed))
        assertFalse(isUsageCacheCurrent(1001, 999, allowed, 1000, 0, allowed))
        assertFalse(isUsageCacheCurrent(1001, 0, emptySet(), 1000, 0, allowed))
        assertFalse(isUsageCacheCurrent(1001, 0, allowed + "new", 1000, 0, allowed))
        assertFalse(isUsageCacheCurrent(61000, 0, allowed, 1000, 0, allowed))
        assertFalse(isUsageCacheCurrent(999, 0, allowed, 1000, 0, allowed))
    }

    @Test fun completeRequiresKnownScreenBoundaryAndAllOptedInAppsFit() {
        val missingBoundary = UsageMeasurementEngine.measure(listOf(UsagePoint(1000, 1, "app")), 0, 2000)
        val knownBoundary = UsageMeasurementEngine.measure(listOf(UsagePoint(0, 4, null)), 0, 2000)
        assertFalse(isUsageWindowComplete(missingBoundary, 1))
        assertTrue(isUsageWindowComplete(knownBoundary, 50))
        assertFalse(isUsageWindowComplete(knownBoundary, 51))
    }

    @Test fun rollingUsageUsesExactWindowsAndCarriesEarlierForegroundState() {
        val minute = 60_000L
        val midnight = 24 * 60 * minute
        val end = midnight + 5 * minute
        val windows = recentUsageWindows(end)
        assertEquals(listOf(15, 30, 60), windows.map { it.first })
        assertEquals(listOf(midnight - 10 * minute, midnight - 25 * minute, midnight - 55 * minute),
            windows.map { it.second })
        val events = listOf(
            UsagePoint(midnight - 50 * minute, UsageMeasurementEngine.SCREEN_ON, null),
            UsagePoint(midnight - 25 * minute, UsageMeasurementEngine.RESUME, "app"),
            UsagePoint(midnight + 2 * minute, UsageMeasurementEngine.PAUSE, "app"),
        )
        val samples = windows.map { (_, start) -> UsageMeasurementEngine.measure(events, start, end) }
        assertEquals(listOf(12 * 60L, 27 * 60L, 27 * 60L), samples.map { it.appSeconds["app"] })
        assertTrue(isUsageWindowComplete(samples[0], 1))
        assertFalse(isUsageWindowComplete(samples[2], 1))
    }

    @Test fun skipsOnlyRollingWindowsThatWouldRunBeforeEpoch() {
        assertEquals(listOf(15 to 300_000L), recentUsageWindows(1_200_000L))
        assertTrue(recentUsageWindows(0).isEmpty())
    }

    @Test fun rollingWatchKeepsMeasuredDistractorWith199OptIns() {
        val youtube = "com.google.android.youtube"
        val reddit = "com.reddit.frontpage"
        val notOptedIn = "com.snapchat.android"
        val others = (1..197).map { "com.example.app$it" }
        val allowed = (others + youtube + reddit).toSet()
        val usage = others.associateWith { 1200L } + (youtube to 920L) + (notOptedIn to 25L)
        val measurement = UsageMeasurement(usage, 1800L)
        assertFalse(isUsageWindowComplete(measurement, allowed.size))
        assertFalse(reportedUsagePackages(allowed, measurement, false).contains(youtube))
        val reported = reportedUsagePackages(allowed, measurement, true)
        assertEquals(50, reported.size)
        assertTrue(reported.contains(youtube))
        assertTrue(reported.contains(reddit))
        assertFalse(reported.contains(notOptedIn))
        assertEquals(listOf(youtube), watchCoveredPackages(reported, measurement))
    }

    @Test fun missingScreenBoundaryNeverProvesWatchedApps() {
        val youtube = "com.google.android.youtube"
        val events = listOf(UsagePoint(1000, UsageMeasurementEngine.RESUME, youtube))
        val measurement = UsageMeasurementEngine.measure(events, 0, 1000000)
        assertTrue(measurement.appSeconds.getValue(youtube) > 0L)
        assertNull(measurement.screenSeconds)
        assertEquals(emptyList<String>(), watchCoveredPackages(listOf(youtube), measurement))
    }
}
