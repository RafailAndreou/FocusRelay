// Copyright 2026 Rafail Andreou. SPDX-License-Identifier: GPL-2.0-only
package com.mindful.android.alarms

import android.app.Activity
import android.app.PendingIntent
import android.content.Context
import android.content.Intent
import android.net.Uri
import android.os.Build
import android.os.Bundle
import android.os.Handler
import android.os.Looper
import android.view.Gravity
import android.view.WindowManager
import android.widget.Button
import android.widget.LinearLayout
import android.widget.TextView

/** An unexported lock-screen surface for a currently active FocusRelay alarm. */
class AlarmRingingActivity : Activity() {
    companion object {
        fun pendingIntent(c: Context, id: String, occurrence: Long): PendingIntent =
            PendingIntent.getActivity(c, 0,
                Intent(c, AlarmRingingActivity::class.java)
                    .setData(Uri.parse("focusrelay://ringing/$occurrence/$id"))
                    .putExtra("occurrenceAtMs", occurrence)
                    .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_CLEAR_TOP),
                PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT)
    }

    private val handler = Handler(Looper.getMainLooper())
    private var alarmId = ""
    private var occurrence = -1L
    private val checkActive = object : Runnable {
        override fun run() {
            if (!WakeAlarmService.isCurrent(alarmId, occurrence)) finish()
            else handler.postDelayed(this, 750)
        }
    }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        window.addFlags(WindowManager.LayoutParams.FLAG_SECURE)
        render(intent)
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        setIntent(intent)
        render(intent)
    }

    private fun render(intent: Intent) {
        alarmId = intent.data?.lastPathSegment.orEmpty()
        occurrence = intent.getLongExtra("occurrenceAtMs", -1)
        if (!WakeAlarmService.isCurrent(alarmId, occurrence)) {
            finish()
            return
        }
        if (Build.VERSION.SDK_INT >= 27) {
            setShowWhenLocked(true)
            setTurnScreenOn(true)
        } else {
            @Suppress("DEPRECATION")
            window.addFlags(WindowManager.LayoutParams.FLAG_SHOW_WHEN_LOCKED or WindowManager.LayoutParams.FLAG_TURN_SCREEN_ON)
        }
        val label = OwnedAlarms.get(this, alarmId)?.optString("label") ?: "Alarm"
        val padding = (24 * resources.displayMetrics.density).toInt()
        setContentView(LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
            gravity = Gravity.CENTER
            setPadding(padding, padding, padding, padding)
            addView(TextView(context).apply {
                text = "FocusRelay alarm"
                gravity = Gravity.CENTER
                textSize = 18f
            })
            addView(TextView(context).apply {
                text = label
                gravity = Gravity.CENTER
                textSize = 32f
                setPadding(0, padding, 0, padding)
            })
            addView(Button(context).apply {
                text = "Stop"
                minWidth = (160 * resources.displayMetrics.density).toInt()
                setOnClickListener {
                    WakeAlarmService.stopCurrent(this@AlarmRingingActivity, alarmId, occurrence)
                    finish()
                }
            })
        })
        handler.removeCallbacks(checkActive)
        handler.post(checkActive)
    }

    override fun onDestroy() {
        handler.removeCallbacks(checkActive)
        super.onDestroy()
    }
}
