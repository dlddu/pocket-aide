package com.dlddu.pocketaide

import android.content.Context
import android.os.Build
import com.dlddu.pocketaide.api.ApiClient
import com.dlddu.pocketaide.appupdate.ApiUpdateBackend
import com.dlddu.pocketaide.appupdate.AppUpdater
import com.dlddu.pocketaide.appupdate.InstallationReport
import com.dlddu.pocketaide.appupdate.PackageVerifier
import com.dlddu.pocketaide.appupdate.PrefsInstallation
import com.dlddu.pocketaide.appupdate.SystemInstaller
import com.dlddu.pocketaide.auth.AuthNotices
import com.dlddu.pocketaide.auth.KeystoreTokenStore
import com.dlddu.pocketaide.auth.OidcClient
import com.dlddu.pocketaide.auth.OidcRedirectBus
import com.dlddu.pocketaide.auth.PrefsSignOutReasonStore
import com.dlddu.pocketaide.auth.SignOutReasonStore
import com.dlddu.pocketaide.auth.TokenStore
import com.dlddu.pocketaide.push.DeviceName
import com.dlddu.pocketaide.push.DeviceNameStore
import com.dlddu.pocketaide.push.PrefsDeviceNameStore
import com.dlddu.pocketaide.push.PushRegistrar
import com.dlddu.pocketaide.ui.DeepLinkRouter
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.Dispatchers
import okhttp3.OkHttpClient
import java.io.File
import java.util.concurrent.TimeUnit

class AppContainer(context: Context) {
    val appScope = CoroutineScope(SupervisorJob() + Dispatchers.Main.immediate)
    val signOutReasons: SignOutReasonStore = PrefsSignOutReasonStore(context)
    val authNotices = AuthNotices(signOutReasons)
    val tokenStore: TokenStore = KeystoreTokenStore(context, signOutReasons)
    val redirectBus = OidcRedirectBus()
    val deepLinks = DeepLinkRouter()
    val pushRegistrar = PushRegistrar(context)
    val deviceNames: DeviceNameStore = PrefsDeviceNameStore(context)

    private val http = OkHttpClient.Builder()
        .connectTimeout(15, TimeUnit.SECONDS)
        .readTimeout(60, TimeUnit.SECONDS)
        .build()

    val backendConfigured: Boolean = BuildConfig.BACKEND_BASE_URL.isNotBlank()

    val api: ApiClient = ApiClient(
        baseUrl = BuildConfig.BACKEND_BASE_URL.ifBlank { UNCONFIGURED_BASE_URL },
        tokenStore = tokenStore,
        http = http,
    ).also { it.onUnauthorized = authNotices::onUnauthorized }

    val oidc: OidcClient = OidcClient(api, tokenStore, redirectBus, signOutReasons, http).also { api.tokenRefresher = it }

    val systemInstaller = SystemInstaller(context)
    private val installation = PrefsInstallation(context)
    val appUpdater = AppUpdater(
        enabled = BuildConfig.DIRECT_UPDATE,
        installation = {
            InstallationReport(
                installationId = installation.id,
                name = deviceNames.load()?.takeIf { it.isNotEmpty() } ?: Build.MODEL.take(DeviceName.MAX_LENGTH),
                versionCode = BuildConfig.VERSION_CODE.toLong(),
                versionName = BuildConfig.VERSION_NAME,
                sdkInt = Build.VERSION.SDK_INT,
                directUpdate = BuildConfig.DIRECT_UPDATE,
            )
        },
        backend = ApiUpdateBackend(api),
        installer = systemInstaller,
        verifier = PackageVerifier(context),
        pendingVersion = installation,
        directory = File(context.cacheDir, "app-update"),
        scope = appScope,
    )

    private companion object {
        const val UNCONFIGURED_BASE_URL = "http://backend.invalid"
    }
}
