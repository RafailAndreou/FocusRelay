package com.mindful.android.remote

import android.content.Context
import com.mindful.android.helpers.storage.SharedPrefsHelper
import org.json.JSONObject
import java.util.UUID

object AdultFilter {
    const val VALUE = "adultFilterValue"
    private const val GRANT = "adultFilterGrant"
    private const val REVISION = "adultFilterRevision"
    @Volatile var accessibilityValue: Boolean? = null
    private fun prefs(c: Context) = c.getSharedPreferences("UniquePrefs", Context.MODE_PRIVATE)
    fun savedValue(c: Context): Boolean? = prefs(c).let { if (it.contains(VALUE)) it.getBoolean(VALUE, false) else null }
    fun allowed(c: Context) = prefs(c).contains(GRANT)

    @Synchronized fun consent(c: Context, allow: Boolean) {
        require(!allow || RemoteStore.enabled(c))
        if (allowed(c) == allow) return
        val editor = prefs(c).edit().remove(REVISION)
        if (allow) editor.putString(GRANT, UUID.randomUUID().toString()) else editor.remove(GRANT)
        check(editor.commit())
    }

    @Synchronized fun local(c: Context, enabled: Boolean) {
        check(prefs(c).edit().putBoolean(VALUE, enabled).commit())
    }

    @Synchronized fun report(c: Context): JSONObject {
        val p = prefs(c)
        val epoch = p.getString(GRANT, null)
        val result = JSONObject().put("epoch", epoch ?: JSONObject.NULL)
        if (epoch != null) {
            val value = SharedPrefsHelper.getSetWellBeingSettings(c, null).blockNsfwSites
            result.put("enabled", value).put("revision", p.getLong(REVISION, 0))
                .put("accessibilityReady", accessibilityValue == value)
        }
        return result
    }

    @Synchronized fun receive(c: Context, command: JSONObject?) {
        if (command == null || !RemoteStore.enabled(c)) return
        val p = prefs(c)
        val grant = p.getString(GRANT, null) ?: return
        if (command.opt("epoch") != grant) return
        val revision = command.opt("revision") as? Number ?: return
        val value = command.opt("enabled") as? Boolean ?: return
        if (revision !is Int && revision !is Long || revision.toLong() <= p.getLong(REVISION, 0)) return
        check(p.edit().putBoolean(VALUE, value).putLong(REVISION, revision.toLong()).commit())
    }
}
