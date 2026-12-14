// SPDX-License-Identifier: GPL-2.0-only
package com.mindful.android.services.tracking

import org.junit.Assert.*
import org.junit.Test

class ForegroundReconciliationTest {
    private val gate = OverlayRequestGate()
    private val protectedApp = "fixture.system"
    private val app = "fixture.restricted"
    private val active = mutableSetOf(app, protectedApp)
    private val registrations = mutableListOf<String>()
    private val window = RegisteredOverlay<String, String>(
        add = { registrations.add(it) },
        remove = { registrations.remove(it) },
    )
    private val foreground = ForegroundReconciliation(
        requests = gate,
        restricted = { it in active },
        protected = { it == protectedApp },
        alreadyOwned = { window.target == it },
        show = { target, ticket ->
            window.show(target, allowed = { gate.isCurrent(ticket) && target in active }) { target }
        },
    )

    @Test fun repeatedObservationReconcilesMissingWindowAndKeepsOneRegistration() {
        repeat(3) { foreground.reconcile(app, gate.snapshot()) }
        assertEquals(listOf(app), registrations)
        window.clear()
        foreground.reconcile(app, gate.snapshot())
        assertEquals(listOf(app), registrations)
    }

    @Test fun staleWorkCannotReplaceANewerDecision() {
        val stale = gate.snapshot()
        gate.next()
        foreground.reconcile(app, stale)
        assertTrue(registrations.isEmpty())
        assertNull(gate.claim(stale))
        gate.close()
        foreground.reconcile(app, gate.snapshot())
        assertTrue(registrations.isEmpty())
    }

    @Test fun revokedAndExpiredRulesReleaseAndStayReleased() {
        foreground.reconcile(app, gate.snapshot())
        assertEquals(app, window.target)
        val queued = gate.snapshot()
        active.remove(app)
        window.clearIf { it !in active }
        foreground.reconcile(app, queued)
        foreground.reconcile(app, gate.snapshot())
        assertTrue(registrations.isEmpty())
    }

    @Test fun protectedAndUnrestrictedAppsAreExcluded() {
        for (target in listOf("", protectedApp, "fixture.ordinary")) {
            foreground.reconcile(target, gate.snapshot())
        }
        assertTrue(registrations.isEmpty())
    }
}
