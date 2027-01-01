package com.dlddu.pocketaide.appupdate

import com.dlddu.pocketaide.api.ApiClient
import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable
import java.io.File

@Serializable
data class AppRelease(
    @SerialName("version_code") val versionCode: Long,
    @SerialName("version_name") val versionName: String,
    val sha256: String,
    val size: Long,
    @SerialName("min_sdk") val minSdk: Int,
)

@Serializable
data class UpdateRequest(
    val id: String,
    @SerialName("target_version") val targetVersion: Long,
    val source: String = "",
    val requester: String = "",
    val state: String = "",
)

@Serializable
data class InstallationReport(
    @SerialName("installation_id") val installationId: String,
    val name: String,
    @SerialName("version_code") val versionCode: Long,
    @SerialName("version_name") val versionName: String,
    @SerialName("sdk_int") val sdkInt: Int,
    @SerialName("direct_update") val directUpdate: Boolean,
)

@Serializable
data class UpdateOffer(
    val available: AppRelease? = null,
    val request: UpdateRequest? = null,
    val target: AppRelease? = null,
)

@Serializable
private data class StartBody(
    @SerialName("installation_id") val installationId: String,
    @SerialName("version_code") val versionCode: Long,
)

@Serializable
private data class StartAnswer(val request: UpdateRequest)

@Serializable
private data class ProgressBody(
    @SerialName("installation_id") val installationId: String,
    val state: String,
    val reason: String,
)

/** Where an update stands, in the words the backend accepts from the app. */
data class Progress(val state: String, val reason: String = "") {
    companion object {
        val DOWNLOADING = Progress("DOWNLOADING")
        val AWAITING_USER = Progress("AWAITING_USER")
        val AWAITING_PERMISSION = Progress("AWAITING_USER", "install_permission")
        val DECLINED = Progress("CANCELLED", "user_declined")
        fun failed(failure: UpdateFailure) = Progress("FAILED", failure.reason)
    }
}

enum class UpdateFailure(val reason: String, val message: String) {
    Offline("offline", "네트워크에 연결할 수 없어 업데이트하지 못했습니다."),
    DownloadFailed("download_failed", "새 버전을 내려받지 못했습니다."),
    IntegrityMismatch("integrity_mismatch", "받은 파일이 게시된 버전과 달라 설치하지 않았습니다."),
    SignatureMismatch("signature_mismatch", "받은 파일의 서명이 이 앱과 달라 설치하지 않았습니다."),
    WrongPackage("wrong_package", "받은 파일이 이 앱이 아니어서 설치하지 않았습니다."),
    NotNewer("not_newer", "받은 파일이 지금 버전보다 새롭지 않아 설치하지 않았습니다."),
    Incompatible("incompatible", "이 기기에서 쓸 수 없는 버전입니다."),
    Storage("storage", "저장 공간이 부족해 업데이트하지 못했습니다."),
    Blocked("blocked", "이 기기의 정책이 설치를 막았습니다."),
    Conflict("conflict", "설치된 앱과 충돌해 업데이트하지 못했습니다."),
    InstallFailed("install_failed", "설치하지 못했습니다."),
}

interface UpdateBackend {
    suspend fun report(report: InstallationReport): UpdateOffer
    suspend fun start(installationId: String, versionCode: Long): UpdateRequest
    suspend fun progress(installationId: String, requestId: String, progress: Progress)
    suspend fun download(release: AppRelease, into: File, onProgress: (Long) -> Unit)
}

class ApiUpdateBackend(private val api: ApiClient) : UpdateBackend {
    override suspend fun report(report: InstallationReport): UpdateOffer =
        api.put("/api/app-update/installation", report, InstallationReport.serializer(), UpdateOffer.serializer())

    override suspend fun start(installationId: String, versionCode: Long): UpdateRequest =
        api.post(
            "/api/app-update/requests",
            StartBody(installationId, versionCode),
            StartBody.serializer(),
            StartAnswer.serializer(),
        ).request

    override suspend fun progress(installationId: String, requestId: String, progress: Progress) {
        api.post(
            "/api/app-update/requests/$requestId/progress",
            ProgressBody(installationId, progress.state, progress.reason),
            ProgressBody.serializer(),
            UpdateRequest.serializer(),
        )
    }

    override suspend fun download(release: AppRelease, into: File, onProgress: (Long) -> Unit) =
        api.download("/api/app-update/releases/${release.versionCode}/apk", into, release.size, onProgress)
}
