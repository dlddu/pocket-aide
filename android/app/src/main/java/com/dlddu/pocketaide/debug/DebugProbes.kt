package com.dlddu.pocketaide.debug

import android.content.Context
import android.content.res.Configuration
import android.os.Build
import android.os.PowerManager
import com.dlddu.pocketaide.BuildConfig
import java.util.Locale

/**
 * What the app can say about itself when an agent asks.
 *
 * Reachability is passed in rather than probed: the poll that found the session
 * is itself the measurement, and asking the radio instead would mean holding a
 * permission the app does not otherwise need to answer the question an agent is
 * actually asking.
 */
interface DebugProbes {
    fun observe(aspects: Set<String>, reach: DebugReachability): List<DebugObservation>
}

/** How the poll that found the session went. */
data class DebugReachability(val reachable: Boolean, val latencyMillis: Long)

/** Probes nothing — the default, so a poller without probes still runs. */
object NoDebugProbes : DebugProbes {
    override fun observe(aspects: Set<String>, reach: DebugReachability): List<DebugObservation> = emptyList()
}

/**
 * What the screens know, kept where the poller can read it.
 *
 * Flags only — never a message, an address or a draft — because a debug session
 * has no field those could be written into anyway.
 */
class DebugAppState {
    @Volatile var signedIn: Boolean = false
    @Volatile var chatTabVisible: Boolean = false
}

/**
 * The real probes, reading the phone through [context].
 *
 * Every value is a word, a number or a bucket that fits what the backend will
 * accept; a reading that cannot be taken on this platform is left out rather
 * than filled in with a guess, so a missing item means "not answerable here"
 * and never "false".
 */
class AndroidDebugProbes(
    context: Context,
    private val state: DebugAppState,
    private val notificationsPermitted: () -> Boolean,
    private val clock: () -> Long = System::currentTimeMillis,
) : DebugProbes {
    private val appContext = context.applicationContext

    override fun observe(aspects: Set<String>, reach: DebugReachability): List<DebugObservation> {
        val at = clock()
        val out = mutableListOf<DebugObservation>()
        fun put(item: String, value: String?) {
            if (!value.isNullOrBlank()) out += DebugObservation(at = at, item = item, value = value)
        }

        if (DebugAspect.APP_BUILD in aspects) {
            put("platform", "android")
            put("app_version", BuildConfig.VERSION_NAME)
            put("app_build", BuildConfig.VERSION_CODE.toString())
            put("debuggable", BuildConfig.DEBUG.toString())
            put("build_source", BuildConfig.BUILD_TYPE)
        }
        if (DebugAspect.DEVICE in aspects) {
            put("os_version", Build.VERSION.SDK_INT.toString())
            put("device_model", sanitize(Build.MODEL))
            put("manufacturer", sanitize(Build.MANUFACTURER))
            put("locale", Locale.getDefault().toLanguageTag())
        }
        if (DebugAspect.DISPLAY in aspects) {
            val config = appContext.resources.configuration
            val metrics = appContext.resources.displayMetrics
            put("screen_width_dp", config.screenWidthDp.toString())
            put("screen_height_dp", config.screenHeightDp.toString())
            put("density", "%.2f".format(Locale.ROOT, metrics.density))
            put("font_scale", "%.2f".format(Locale.ROOT, config.fontScale))
            put("dark_mode", darkMode(config.uiMode).toString())
        }
        if (DebugAspect.CONNECTIVITY in aspects) {
            put("backend_reachable", reach.reachable.toString())
            if (reach.reachable) put("backend_latency_ms", reach.latencyMillis.toString())
        }
        if (DebugAspect.PERMISSIONS in aspects) {
            put("notifications", notificationsPermitted().toString())
            put("battery_optimized", batteryOptimized()?.toString())
        }
        if (DebugAspect.CHAT_STATE in aspects) {
            put("signed_in", state.signedIn.toString())
            put("chat_tab_visible", state.chatTabVisible.toString())
        }
        return out
    }

    private fun darkMode(uiMode: Int): Boolean =
        uiMode and Configuration.UI_MODE_NIGHT_MASK == Configuration.UI_MODE_NIGHT_YES

    /** Null when the system will not say — a guess here would read as an answer. */
    private fun batteryOptimized(): Boolean? {
        val power = appContext.getSystemService(Context.POWER_SERVICE) as? PowerManager ?: return null
        return !power.isIgnoringBatteryOptimizations(appContext.packageName)
    }
}

/**
 * Keeps a value inside what the backend accepts: letters, digits and a few
 * separators, up to the backend's own cap. A model name with a character
 * outside that set would be dropped whole, which would read as "this phone did
 * not answer" instead of "its name has a comma in it".
 */
internal fun sanitize(raw: String): String {
    val cleaned = buildString(raw.length) {
        for (c in raw) {
            when {
                c.isLetterOrDigit() && c.code < 128 -> append(c)
                c in ALLOWED -> append(c)
                else -> append('-')
            }
        }
    }
    return cleaned.take(VALUE_MAX).trim('-', ' ')
}

private const val ALLOWED = "._-+:/ "
private const val VALUE_MAX = 64
