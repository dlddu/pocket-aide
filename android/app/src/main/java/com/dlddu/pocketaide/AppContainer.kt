package com.dlddu.pocketaide

import android.content.Context
import com.dlddu.pocketaide.api.ApiClient
import com.dlddu.pocketaide.auth.AuthNotices
import com.dlddu.pocketaide.auth.KeystoreTokenStore
import com.dlddu.pocketaide.auth.OidcClient
import com.dlddu.pocketaide.auth.OidcRedirectBus
import com.dlddu.pocketaide.auth.PrefsSignOutReasonStore
import com.dlddu.pocketaide.auth.SignOutReasonStore
import com.dlddu.pocketaide.auth.TokenStore
import com.dlddu.pocketaide.chat.ChatTaskPinDiagnostics
import com.dlddu.pocketaide.chat.ChatTaskPinJournal
import com.dlddu.pocketaide.chat.StoredChatTaskPinDiagnostics
import com.dlddu.pocketaide.chat.chatTaskPinOwner
import com.dlddu.pocketaide.chat.postChatTaskPinEvents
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

    // One thread's worth of dispatcher: the recorder's order is its evidence.
    val taskPinDiagnostics: ChatTaskPinDiagnostics = StoredChatTaskPinDiagnostics(
        journal = ChatTaskPinJournal(File(context.noBackupFilesDir, "task-pin-diagnostics")),
        owner = { chatTaskPinOwner(tokenStore.load()?.accessToken) },
        send = api::postChatTaskPinEvents,
        scope = CoroutineScope(SupervisorJob() + Dispatchers.IO.limitedParallelism(1)),
    )

    private companion object {
        const val UNCONFIGURED_BASE_URL = "http://backend.invalid"
    }
}
