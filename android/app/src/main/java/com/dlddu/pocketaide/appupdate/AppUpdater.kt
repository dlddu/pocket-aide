package com.dlddu.pocketaide.appupdate

import com.dlddu.pocketaide.api.ApiException
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineDispatcher
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext
import java.io.File
import java.io.IOException
import java.security.MessageDigest

sealed interface UpdateState {
    data object Idle : UpdateState
    data class Available(val release: AppRelease) : UpdateState
    data class Downloading(val release: AppRelease, val received: Long, val requester: String) : UpdateState
    data class NeedsPermission(val release: AppRelease) : UpdateState
    data class AwaitingUser(val release: AppRelease) : UpdateState
    data class Failed(val release: AppRelease, val failure: UpdateFailure) : UpdateState
    data class Updated(val versionCode: Long) : UpdateState
}

/** What the system says about one install session. */
sealed interface InstallEvent {
    data object ConfirmationNeeded : InstallEvent
    data object Installed : InstallEvent
    data object Declined : InstallEvent
    data class Failed(val failure: UpdateFailure) : InstallEvent
}

interface ApkInstaller {
    fun permitted(): Boolean

    /** Hands [apk] to the system; the flow ends after an event other than [InstallEvent.ConfirmationNeeded]. */
    fun install(apk: File): Flow<InstallEvent>

    /** Opens the system's confirmation, when one is waiting. */
    fun confirm()
    fun abandon()
}

fun interface ApkVerifier {
    /** Null when [apk] is a newer build of this very app that this device can run. */
    fun check(apk: File, release: AppRelease): UpdateFailure?
}

/** Remembers which version was handed to the system, so the next start can say it arrived. */
interface PendingVersionStore {
    fun load(): Long?
    fun save(versionCode: Long?)
}

/**
 * Finds, fetches, checks and installs a newer build of this app, whether the person or a chat session asked for it.
 *
 * One update runs at a time, and the installed app stays as it is until the system has taken the new one.
 */
class AppUpdater(
    private val enabled: Boolean,
    private val installation: () -> InstallationReport,
    private val backend: UpdateBackend,
    private val installer: ApkInstaller,
    private val verifier: ApkVerifier,
    private val pendingVersion: PendingVersionStore,
    private val directory: File,
    private val scope: CoroutineScope,
    private val io: CoroutineDispatcher = Dispatchers.IO,
) {
    private val mutableState = MutableStateFlow<UpdateState>(UpdateState.Idle)
    val state: StateFlow<UpdateState> = mutableState.asStateFlow()

    private val checking = Mutex()
    private val permitted = MutableStateFlow(false)
    private var running: Pair<String, Job>? = null
    private var unsent: Pair<String, Progress>? = null
    private var dismissed: Long? = null

    /** Tells the backend what is installed and picks up what it offers. */
    suspend fun check() = checking.withLock {
        val current = installation()
        pendingVersion.load()?.let { expected ->
            if (current.versionCode >= expected) {
                pendingVersion.save(null)
                directory.deleteRecursively()
                mutableState.value = UpdateState.Updated(current.versionCode)
            }
        }
        val offer = try {
            unsent?.let { (id, progress) -> send(id, progress) }
            backend.report(current)
        } catch (_: ApiException) {
            return@withLock
        }
        if (!enabled) return@withLock
        val request = offer.request
        val target = offer.target
        running?.let { (id, job) ->
            if (job.isActive) {
                if (id == request?.id) return@withLock
                job.cancel()
                installer.abandon()
                mutableState.value = UpdateState.Idle
            }
        }
        if (request != null && target != null) {
            begin(request, target)
            return@withLock
        }
        val shown = mutableState.value
        if (shown is UpdateState.Failed || shown is UpdateState.Updated) return@withLock
        mutableState.value = offer.available?.takeIf { it.versionCode != dismissed }
            ?.let(UpdateState::Available) ?: UpdateState.Idle
    }

    /** Starts, or retries, the update on screen. */
    suspend fun start() = checking.withLock {
        val release = when (val shown = mutableState.value) {
            is UpdateState.Available -> shown.release
            is UpdateState.Failed -> shown.release
            else -> return@withLock
        }
        if (running?.second?.isActive == true) return@withLock
        try {
            unsent?.let { (id, progress) -> send(id, progress) }
            begin(backend.start(installation().installationId, release.versionCode), release)
        } catch (e: ApiException) {
            mutableState.value = UpdateState.Failed(release, e.asFailure())
        }
    }

    fun dismiss() {
        when (val shown = mutableState.value) {
            is UpdateState.Available -> dismissed = shown.release.versionCode
            is UpdateState.Failed -> dismissed = shown.release.versionCode
            is UpdateState.Updated -> Unit
            else -> return
        }
        mutableState.value = UpdateState.Idle
    }

    fun confirm() = installer.confirm()

    fun refreshPermission() {
        permitted.value = installer.permitted()
    }

    private fun begin(request: UpdateRequest, release: AppRelease) {
        mutableState.value = UpdateState.Downloading(release, 0, request.requester)
        running = request.id to scope.launch { run(request, release) }
    }

    private suspend fun run(request: UpdateRequest, release: AppRelease) {
        try {
            tell(request, Progress.DOWNLOADING)
            val apk = fetch(release) { received ->
                mutableState.value = UpdateState.Downloading(release, received, request.requester)
            }
            withContext(io) { verifier.check(apk, release) }?.let { throw Refused(it) }
            refreshPermission()
            if (!permitted.value) {
                mutableState.value = UpdateState.NeedsPermission(release)
                tell(request, Progress.AWAITING_PERMISSION)
                permitted.first { it }
            }
            pendingVersion.save(release.versionCode)
            val end = installer.install(apk).first { event ->
                if (event is InstallEvent.ConfirmationNeeded) {
                    mutableState.value = UpdateState.AwaitingUser(release)
                    tell(request, Progress.AWAITING_USER)
                }
                event !is InstallEvent.ConfirmationNeeded
            }
            when (end) {
                is InstallEvent.Failed -> throw Refused(end.failure)
                InstallEvent.Declined -> {
                    pendingVersion.save(null)
                    mutableState.value = UpdateState.Available(release)
                    tell(request, Progress.DECLINED)
                }
                else -> Unit
            }
        } catch (e: CancellationException) {
            pendingVersion.save(null)
            throw e
        } catch (e: Exception) {
            val failure = e.asFailure()
            pendingVersion.save(null)
            if (failure != UpdateFailure.Offline) directory.deleteRecursively()
            mutableState.value = UpdateState.Failed(release, failure)
            tell(request, Progress.failed(failure))
        }
    }

    private suspend fun fetch(release: AppRelease, onProgress: (Long) -> Unit): File = withContext(io) {
        val apk = File(directory, "${release.versionCode}.apk")
        if (apk.isFile && apk.sha256() == release.sha256) return@withContext apk
        directory.deleteRecursively()
        if (!directory.mkdirs()) throw Refused(UpdateFailure.Storage)
        if (directory.usableSpace < release.size * 2) throw Refused(UpdateFailure.Storage)
        val part = File(directory, "${release.versionCode}.part")
        backend.download(release, part, onProgress)
        if (part.length() != release.size || part.sha256() != release.sha256) throw Refused(UpdateFailure.IntegrityMismatch)
        if (!part.renameTo(apk)) throw Refused(UpdateFailure.Storage)
        apk
    }

    /** Progress that cannot be delivered now is kept, so the backend learns how the update ended before anything else starts. */
    private suspend fun tell(request: UpdateRequest, progress: Progress) {
        unsent = request.id to progress
        try {
            send(request.id, progress)
        } catch (_: ApiException) {
        }
    }

    private suspend fun send(requestId: String, progress: Progress) {
        try {
            backend.progress(installation().installationId, requestId, progress)
        } catch (e: ApiException.BadStatus) {
            if (e.status !in ENDED) throw e
        }
        unsent = null
    }

    private class Refused(val failure: UpdateFailure) : Exception(failure.reason)

    private fun Exception.asFailure(): UpdateFailure = when (this) {
        is Refused -> failure
        is ApiException.Transport -> UpdateFailure.Offline
        is ApiException -> UpdateFailure.DownloadFailed
        is IOException -> UpdateFailure.Storage
        else -> UpdateFailure.InstallFailed
    }

    private companion object {
        val ENDED = setOf(400, 404, 409)
    }
}

internal fun File.sha256(): String {
    val digest = MessageDigest.getInstance("SHA-256")
    inputStream().use { input ->
        val buffer = ByteArray(64 * 1024)
        while (true) {
            val read = input.read(buffer)
            if (read < 0) break
            digest.update(buffer, 0, read)
        }
    }
    return digest.digest().joinToString("") { "%02x".format(it) }
}
