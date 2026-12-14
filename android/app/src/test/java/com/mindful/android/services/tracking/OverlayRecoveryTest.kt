// SPDX-License-Identifier: GPL-2.0-only
package com.mindful.android.services.tracking

import org.junit.Assert.*
import org.junit.Test

class OverlayRecoveryTest {
    private class Screen(var attached: Boolean = false)
    private val stages = mutableListOf<String>()
    private val registered = mutableSetOf<Screen>()
    private val window = RegisteredOverlay<Screen, String>(
        add = { check(registered.add(it)) },
        remove = { registered.remove(it) },
    )
    private var checks = 0
    private val recovery = OverlayRecovery(
        current = { window.view },
        attached = { it.attached },
        release = { window.clear() },
        retry = { checks++ },
        report = { stages.add(it) },
    )
    private fun show(app: String = "example.fixture") =
        window.show(app) { recovery.started(); Screen() }!!

    @Test fun registrationWaitsForRealAttachment() {
        val screen = show()
        recovery.confirm(screen)
        assertEquals(listOf("Attempted"), stages)
        screen.attached = true
        recovery.confirm(screen)
        recovery.checkWindow(screen)
        assertEquals(listOf("Attempted", "Attached"), stages)
        assertEquals(0, checks)
    }

    @Test fun lostWindowReleasesStaleRegistrationAndRequestsFreshEvaluation() {
        val screen = show()
        screen.attached = true
        recovery.confirm(screen)
        screen.attached = false
        recovery.checkWindow(screen)
        recovery.checkWindow(screen)
        assertEquals("Attachment lost", stages.last())
        assertEquals(1, checks)
        assertTrue(registered.isEmpty())
        assertNotSame(screen, show())
    }

    @Test fun deliberateRemovalAndReplacementIgnoreLateCallbacks() {
        val first = show()
        window.clear()
        recovery.checkWindow(first)
        val second = show("example.second")
        recovery.checkWindow(first)
        assertSame(second, window.view)
        window.close()
        recovery.checkWindow(second)
        assertEquals(0, checks)
    }

    @Test fun missingAttachmentAndRegistrationErrorsHaveBoundedRetries() {
        repeat(4) { recovery.checkWindow(show()) }
        assertEquals("Attachment timed out", stages.last())
        assertEquals(3, checks)
        recovery.reset()
        recovery.failed("Registration failed")
        assertEquals(4, checks)
        assertTrue(registered.isEmpty())
    }

    @Test fun expiredOrRevokedRuleDoesNotRecreateWindow() {
        recovery.checkWindow(show())
        assertEquals(1, checks)
        assertNull(window.show("example.fixture", allowed = { false }) { error("revoked") })
        assertTrue(registered.isEmpty())
    }
}
