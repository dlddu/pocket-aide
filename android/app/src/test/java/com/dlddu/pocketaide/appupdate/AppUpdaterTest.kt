// 검증 시나리오: 없음 (스모크/인프라)
package com.dlddu.pocketaide.appupdate

import com.dlddu.pocketaide.api.ApiException
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.flow.onSubscription
import kotlinx.coroutines.test.TestScope
import kotlinx.coroutines.test.UnconfinedTestDispatcher
import kotlinx.coroutines.test.runTest
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder
import java.io.File
import java.io.IOException
import java.security.MessageDigest

@OptIn(ExperimentalCoroutinesApi::class)
class AppUpdaterTest {
    @get:Rule
    val folder = TemporaryFolder()

    private val bytes = "the new build".toByteArray()
    private val release = AppRelease(
        versionCode = 5,
        versionName = "1.0",
        sha256 = MessageDigest.getInstance("SHA-256").digest(bytes).joinToString("") { "%02x".format(it) },
        size = bytes.size.toLong(),
        minSdk = 26,
    )

    private inner class FakeBackend : UpdateBackend {
        var served = bytes
        var offline = false
        var downloadError: ApiException? = null
        var request: UpdateRequest? = null
        var downloads = 0
        var starts = 0
        val reports = mutableListOf<InstallationReport>()
        val progress = mutableListOf<Pair<String, Progress>>()

        fun ask(id: String = "r1", source: String = "agent") = UpdateRequest(id, release.versionCode, source, "채팅").also { request = it }

        private fun reach() {
            if (offline) throw ApiException.Transport(IOException("offline"))
        }

        override suspend fun report(report: InstallationReport): UpdateOffer {
            reach()
            reports += report
            if (report.versionCode >= release.versionCode) return UpdateOffer()
            return UpdateOffer(available = release, request = request, target = request?.let { release })
        }

        override suspend fun start(installationId: String, versionCode: Long): UpdateRequest {
            reach()
            starts += 1
            return request ?: ask("s$starts", "app")
        }

        override suspend fun progress(installationId: String, requestId: String, progress: Progress) {
            reach()
            this.progress += requestId to progress
            if (progress.state in setOf("FAILED", "CANCELLED") && request?.id == requestId) request = null
        }

        override suspend fun download(release: AppRelease, into: File, onProgress: (Long) -> Unit) {
            downloads += 1
            into.writeBytes(served.copyOf(served.size / 2))
            onProgress(served.size / 2L)
            downloadError?.let {
                offline = it is ApiException.Transport
                throw it
            }
            into.writeBytes(served)
        }
    }

    private class FakeInstaller : ApkInstaller {
        var allowed = true
        var installs = 0
        var abandoned = 0
        val events = MutableSharedFlow<InstallEvent>(extraBufferCapacity = 8)

        override fun permitted() = allowed
        override fun install(apk: File): Flow<InstallEvent> = events.onSubscription {
            installs += 1
            emit(InstallEvent.ConfirmationNeeded)
        }
        override fun confirm() = Unit
        override fun abandon() {
            abandoned += 1
        }
    }

    private class FakePending : PendingVersionStore {
        var value: Long? = null
        override fun load() = value
        override fun save(versionCode: Long?) {
            value = versionCode
        }
    }

    private val backend = FakeBackend()
    private val installer = FakeInstaller()
    private val pending = FakePending()
    private var refusal: UpdateFailure? = null

    private fun TestScope.updater(version: Long = 4, enabled: Boolean = true): AppUpdater {
        val dispatcher = UnconfinedTestDispatcher(testScheduler)
        return AppUpdater(
            enabled = enabled,
            installation = { InstallationReport("a".repeat(32), "phone", version, "1.0", 34, enabled) },
            backend = backend,
            installer = installer,
            verifier = { _, _ -> refusal },
            pendingVersion = pending,
            directory = File(folder.root, "app-update"),
            scope = TestScope(dispatcher),
            io = dispatcher,
        )
    }

    private fun sent() = backend.progress.map { it.second }

    @Test
    fun thePersonStartsAnUpdateAndTheSystemAsksBeforeInstalling() = runTest {
        val updater = updater()
        updater.check()
        assertEquals(UpdateState.Available(release), updater.state.value)
        assertEquals("nothing is fetched before the person asks", 0, backend.downloads)

        updater.start()
        assertEquals(UpdateState.AwaitingUser(release), updater.state.value)
        assertEquals(listOf(Progress.DOWNLOADING, Progress.AWAITING_USER), sent())
        assertEquals(5L, pending.value)
    }

    @Test
    fun aChatRequestRunsTheSameFlowOnceHoweverOftenItIsSeen() = runTest {
        backend.ask()
        val updater = updater()
        repeat(3) { updater.check() }
        updater.start()
        assertEquals(UpdateState.AwaitingUser(release), updater.state.value)
        assertEquals(1, backend.downloads)
        assertEquals(1, installer.installs)
        assertEquals(0, backend.starts)
    }

    @Test
    fun theNextStartReportsTheNewVersion() = runTest {
        pending.value = 5
        val updater = updater(version = 5)
        updater.check()
        assertEquals(UpdateState.Updated(5), updater.state.value)
        assertEquals(5L, backend.reports.single().versionCode)
        assertNull(pending.value)
    }

    @Test
    fun decliningKeepsTheAppAndAllowsAnotherTry() = runTest {
        backend.ask()
        val updater = updater()
        updater.check()
        installer.events.emit(InstallEvent.Declined)
        assertEquals(Progress.DECLINED, sent().last())
        assertEquals(UpdateState.Available(release), updater.state.value)
        assertNull(pending.value)

        updater.check()
        assertEquals("a declined request is not started again by itself", 1, installer.installs)
        updater.start()
        assertEquals(2, installer.installs)
        assertEquals("the checked file is reused", 1, backend.downloads)
    }

    @Test
    fun aTamperedFileNeverReachesTheInstaller() = runTest {
        backend.ask()
        backend.served = "the bad build".toByteArray()
        val updater = updater()
        updater.check()
        assertEquals(UpdateState.Failed(release, UpdateFailure.IntegrityMismatch), updater.state.value)
        assertEquals(Progress.failed(UpdateFailure.IntegrityMismatch), sent().last())
        assertEquals(0, installer.installs)
        assertFalse(File(folder.root, "app-update").exists())
    }

    @Test
    fun aRefusedPackageNeverReachesTheInstaller() = runTest {
        for (failure in listOf(UpdateFailure.SignatureMismatch, UpdateFailure.WrongPackage, UpdateFailure.NotNewer)) {
            refusal = failure
            backend.ask("r-${failure.reason}")
            val updater = updater()
            updater.check()
            assertEquals(UpdateState.Failed(release, failure), updater.state.value)
            assertEquals(Progress.failed(failure), sent().last())
        }
        assertEquals(0, installer.installs)
    }

    @Test
    fun losingTheNetworkEndsTheUpdateAndIsReportedOnceItIsBack() = runTest {
        backend.ask()
        backend.downloadError = ApiException.Transport(IOException("cut"))
        val updater = updater()
        updater.check()
        assertEquals(UpdateState.Failed(release, UpdateFailure.Offline), updater.state.value)
        assertEquals(listOf(Progress.DOWNLOADING), sent())
        updater.check()
        updater.start()
        assertEquals(UpdateState.Failed(release, UpdateFailure.Offline), updater.state.value)

        backend.offline = false
        backend.downloadError = null
        updater.check()
        assertEquals("r1" to Progress.failed(UpdateFailure.Offline), backend.progress.last())
        assertEquals(1, backend.downloads)
        updater.start()
        assertEquals(UpdateState.AwaitingUser(release), updater.state.value)
        assertEquals("s1" to Progress.AWAITING_USER, backend.progress.last())
    }

    @Test
    fun aMissingPermissionWaitsForThePerson() = runTest {
        installer.allowed = false
        backend.ask()
        val updater = updater()
        updater.check()
        assertEquals(UpdateState.NeedsPermission(release), updater.state.value)
        assertEquals(Progress.AWAITING_PERMISSION, sent().last())
        assertEquals(0, installer.installs)

        installer.allowed = true
        updater.refreshPermission()
        assertEquals(UpdateState.AwaitingUser(release), updater.state.value)
    }

    @Test
    fun aRequestThatEndedElsewhereWithdrawsTheInstall() = runTest {
        backend.ask()
        val updater = updater()
        updater.check()
        backend.request = null
        updater.check()
        assertEquals(1, installer.abandoned)
        assertEquals(UpdateState.Available(release), updater.state.value)
        assertNull(pending.value)
    }

    @Test
    fun anInstallErrorIsReportedWithItsReason() = runTest {
        backend.ask()
        val updater = updater()
        updater.check()
        installer.events.emit(InstallEvent.Failed(UpdateFailure.Conflict))
        assertEquals(UpdateState.Failed(release, UpdateFailure.Conflict), updater.state.value)
        assertEquals(Progress.failed(UpdateFailure.Conflict), sent().last())
    }

    @Test
    fun aBuildWithoutDirectUpdateOnlyReportsItsVersion() = runTest {
        backend.ask()
        val updater = updater(enabled = false)
        updater.check()
        updater.start()
        assertEquals(UpdateState.Idle, updater.state.value)
        assertFalse(backend.reports.single().directUpdate)
        assertEquals(0, backend.downloads)
    }

    @Test
    fun onlyANewerBuildOfThisAppBySameSignerPasses() {
        val installed = BuildIdentity("app", 4, setOf("key"))
        fun check(candidate: BuildIdentity, minSdk: Int = 26) = compareBuilds(candidate, installed, release, minSdk, deviceSdk = 34)
        assertNull(check(BuildIdentity("app", 5, setOf("key"))))
        assertEquals(UpdateFailure.WrongPackage, check(BuildIdentity("other", 5, setOf("key"))))
        assertEquals(UpdateFailure.SignatureMismatch, check(BuildIdentity("app", 5, setOf("other"))))
        assertEquals(UpdateFailure.SignatureMismatch, check(BuildIdentity("app", 5, emptySet())))
        assertEquals(UpdateFailure.IntegrityMismatch, check(BuildIdentity("app", 6, setOf("key"))))
        assertEquals(UpdateFailure.Incompatible, check(BuildIdentity("app", 5, setOf("key")), minSdk = 35))
        assertEquals(
            UpdateFailure.NotNewer,
            compareBuilds(BuildIdentity("app", 5, setOf("key")), installed.copy(versionCode = 5), release, 26, 34),
        )
    }

    @Test
    fun everyStateButIdleTellsThePersonSomething() {
        val states = listOf(
            UpdateState.Available(release), UpdateState.Downloading(release, 1, "채팅"), UpdateState.NeedsPermission(release),
            UpdateState.AwaitingUser(release), UpdateState.Updated(5),
        ) + UpdateFailure.entries.map { UpdateState.Failed(release, it) }
        assertTrue(states.all { !it.bannerText()?.message.isNullOrBlank() })
        assertNull(UpdateState.Idle.bannerText())
    }
}
