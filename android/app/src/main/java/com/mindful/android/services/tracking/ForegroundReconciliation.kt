// SPDX-License-Identifier: GPL-2.0-only
package com.mindful.android.services.tracking

/** A repeat observation is a state check, never an additional launch. */
internal class ForegroundReconciliation(
    private val requests: OverlayRequestGate,
    private val restricted: (String) -> Boolean,
    private val protected: (String) -> Boolean,
    private val alreadyOwned: (String) -> Boolean,
    private val show: (String, Long) -> Unit,
) {
    fun reconcile(app: String, observation: Long) {
        if (app.isEmpty() || !requests.isCurrent(observation) || alreadyOwned(app)) return
        if (!restricted(app) || protected(app)) return
        val request = requests.claim(observation) ?: return
        show(app, request)
    }
}
