package com.dlddu.pocketaide.appupdate

import android.app.PendingIntent
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.pm.PackageInstaller
import android.content.pm.PackageManager
import android.os.Build
import androidx.core.content.IntentCompat
import androidx.core.content.pm.PackageInfoCompat
import com.dlddu.pocketaide.PocketAideApplication
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.flow.filter
import kotlinx.coroutines.flow.flowOn
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.flow.onSubscription
import kotlinx.coroutines.launch
import kotlinx.coroutines.withTimeout
import java.io.File
import java.util.UUID

/** Installs through [PackageInstaller], and always leaves the decision to the system's own confirmation. */
class SystemInstaller(private val context: Context) : ApkInstaller {
    private val packages = context.packageManager.packageInstaller
    private val events = MutableSharedFlow<Pair<Int, InstallEvent>>(extraBufferCapacity = 8)

    @Volatile
    private var confirmation: Intent? = null

    override fun permitted(): Boolean = context.packageManager.canRequestPackageInstalls()

    override fun install(apk: File): Flow<InstallEvent> {
        var session = NO_SESSION
        return events
            .onSubscription { session = commit(apk) }
            .filter { (id, _) -> id == session }
            .map { (_, event) -> event }
            .flowOn(Dispatchers.IO)
    }

    private fun commit(apk: File): Int {
        abandon()
        val params = PackageInstaller.SessionParams(PackageInstaller.SessionParams.MODE_FULL_INSTALL).apply {
            setAppPackageName(context.packageName)
            setSize(apk.length())
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) {
                setRequireUserAction(PackageInstaller.SessionParams.USER_ACTION_REQUIRED)
            }
        }
        val id = packages.createSession(params)
        try {
            packages.openSession(id).use { session ->
                session.openWrite("base.apk", 0, apk.length()).use { out ->
                    apk.inputStream().use { it.copyTo(out) }
                    session.fsync(out)
                }
                val status = Intent(context, InstallStatusReceiver::class.java).setPackage(context.packageName)
                // The system fills in the outcome, so this one has to be mutable; it names our own unexported receiver.
                val mutable = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) PendingIntent.FLAG_MUTABLE else 0
                session.commit(
                    PendingIntent.getBroadcast(context, id, status, PendingIntent.FLAG_UPDATE_CURRENT or mutable).intentSender,
                )
            }
        } catch (e: Exception) {
            runCatching { packages.abandonSession(id) }
            throw e
        }
        return id
    }

    fun receive(intent: Intent) {
        val session = intent.getIntExtra(PackageInstaller.EXTRA_SESSION_ID, NO_SESSION)
        val status = intent.getIntExtra(PackageInstaller.EXTRA_STATUS, PackageInstaller.STATUS_FAILURE)
        confirmation = null
        if (status == PackageInstaller.STATUS_PENDING_USER_ACTION) {
            confirmation = IntentCompat.getParcelableExtra(intent, Intent.EXTRA_INTENT, Intent::class.java)
            confirm()
        }
        events.tryEmit(session to installEvent(status))
    }

    override fun confirm() {
        val intent = confirmation ?: return
        runCatching { context.startActivity(Intent(intent).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)) }
    }

    override fun abandon() {
        confirmation = null
        packages.mySessions.forEach { runCatching { packages.abandonSession(it.sessionId) } }
    }

    private companion object {
        const val NO_SESSION = -1
    }
}

internal fun installEvent(status: Int): InstallEvent = when (status) {
    PackageInstaller.STATUS_PENDING_USER_ACTION -> InstallEvent.ConfirmationNeeded
    PackageInstaller.STATUS_SUCCESS -> InstallEvent.Installed
    PackageInstaller.STATUS_FAILURE_ABORTED -> InstallEvent.Declined
    PackageInstaller.STATUS_FAILURE_BLOCKED -> InstallEvent.Failed(UpdateFailure.Blocked)
    PackageInstaller.STATUS_FAILURE_CONFLICT -> InstallEvent.Failed(UpdateFailure.Conflict)
    PackageInstaller.STATUS_FAILURE_INCOMPATIBLE -> InstallEvent.Failed(UpdateFailure.Incompatible)
    PackageInstaller.STATUS_FAILURE_STORAGE -> InstallEvent.Failed(UpdateFailure.Storage)
    else -> InstallEvent.Failed(UpdateFailure.InstallFailed)
}

/** Reads the APK's own manifest and certificates and compares them with the installed app. */
class PackageVerifier(private val context: Context) : ApkVerifier {
    @Suppress("DEPRECATION")
    override fun check(apk: File, release: AppRelease): UpdateFailure? {
        val packages = context.packageManager
        // GET_SIGNING_CERTIFICATES leaves an archive's signingInfo empty on older versions; the system repeats this check when it installs.
        val candidate = packages.getPackageArchiveInfo(apk.path, PackageManager.GET_SIGNATURES)
            ?: return UpdateFailure.IntegrityMismatch
        val installed = packages.getPackageInfo(context.packageName, PackageManager.GET_SIGNATURES)
        return compareBuilds(
            candidate = BuildIdentity(
                candidate.packageName,
                PackageInfoCompat.getLongVersionCode(candidate),
                candidate.signatures.orEmpty().map { it.toCharsString() }.toSet(),
            ),
            installed = BuildIdentity(
                installed.packageName,
                PackageInfoCompat.getLongVersionCode(installed),
                installed.signatures.orEmpty().map { it.toCharsString() }.toSet(),
            ),
            release = release,
            candidateMinSdk = candidate.applicationInfo?.minSdkVersion ?: Int.MAX_VALUE,
            deviceSdk = Build.VERSION.SDK_INT,
        )
    }
}

data class BuildIdentity(val packageName: String, val versionCode: Long, val signers: Set<String>)

internal fun compareBuilds(
    candidate: BuildIdentity,
    installed: BuildIdentity,
    release: AppRelease,
    candidateMinSdk: Int,
    deviceSdk: Int,
): UpdateFailure? = when {
    candidate.packageName != installed.packageName -> UpdateFailure.WrongPackage
    candidate.signers.isEmpty() || candidate.signers != installed.signers -> UpdateFailure.SignatureMismatch
    candidate.versionCode != release.versionCode -> UpdateFailure.IntegrityMismatch
    candidate.versionCode <= installed.versionCode -> UpdateFailure.NotNewer
    candidateMinSdk > deviceSdk -> UpdateFailure.Incompatible
    else -> null
}

class PrefsInstallation(context: Context) : PendingVersionStore {
    private val prefs = context.getSharedPreferences("pocketaide.app-update", Context.MODE_PRIVATE)

    val id: String
        @Synchronized get() = prefs.getString(KEY_ID, null)
            ?: UUID.randomUUID().toString().replace("-", "").also { prefs.edit().putString(KEY_ID, it).apply() }

    override fun load(): Long? = prefs.getLong(KEY_PENDING, 0).takeIf { it > 0 }

    // Written through at once: the system may replace the app right after this.
    override fun save(versionCode: Long?) {
        prefs.edit().apply { if (versionCode == null) remove(KEY_PENDING) else putLong(KEY_PENDING, versionCode) }.commit()
    }

    private companion object {
        const val KEY_ID = "installation_id"
        const val KEY_PENDING = "pending_version"
    }
}

class InstallStatusReceiver : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) {
        (context.applicationContext as PocketAideApplication).container.systemInstaller.receive(intent)
    }
}

/** Reports the new version as soon as the system has replaced the app, without waiting for it to be opened. */
class PackageReplacedReceiver : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) {
        if (intent.action != Intent.ACTION_MY_PACKAGE_REPLACED) return
        val container = (context.applicationContext as PocketAideApplication).container
        if (container.tokenStore.load() == null) return
        val pending = goAsync()
        container.appScope.launch {
            try {
                withTimeout(REPORT_TIMEOUT_MILLIS) { container.appUpdater.check() }
            } catch (_: CancellationException) {
            } finally {
                pending.finish()
            }
        }
    }

    private companion object {
        const val REPORT_TIMEOUT_MILLIS = 9_000L
    }
}
