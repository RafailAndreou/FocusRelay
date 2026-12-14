// SPDX-License-Identifier: GPL-2.0-only
package com.mindful.android.services.tracking

/** Main-thread ownership check for asynchronous Android window callbacks. */
internal class OverlayRecovery<V : Any>(
    private val current: () -> V?,
    private val attached: (V) -> Boolean,
    private val release: () -> Unit,
    private val retry: () -> Unit,
    private val report: (String) -> Unit,
) {
    private var confirmed = false
    private var attempts = 0

    fun started() {
        confirmed = false
        report("Attempted")
    }

    fun reset() {
        confirmed = false
        attempts = 0
    }

    fun confirm(view: V) {
        if (current() !== view || confirmed || !attached(view)) return
        confirmed = true
        attempts = 0
        report("Attached")
    }

    fun checkWindow(view: V) {
        if (current() !== view) return
        if (attached(view)) return confirm(view)
        val reason = if (confirmed) "Attachment lost" else "Attachment timed out"
        try {
            release()
        } catch (_: RuntimeException) {
            report("Removal failed")
            return
        }
        failed(reason)
    }

    fun failed(reason: String) {
        confirmed = false
        report(reason)
        if (attempts < 3) {
            attempts++
            retry()
        }
    }
}

/** Process-local totals only. No targets, names, content or event history. */
internal object OverlayDiagnostics {
    private val counts = linkedMapOf<String, Long>()
    @Synchronized fun record(stage: String) {
        counts[stage] = (counts[stage] ?: 0L) + 1
    }
    @Synchronized fun summary() = counts.entries.joinToString(" · ") { "${it.key} ${it.value}" }
}
