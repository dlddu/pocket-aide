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
import com.dlddu.pocketaide.debug.AndroidDebugProbes
import com.dlddu.pocketaide.debug.DebugAppState
import com.dlddu.pocketaide.debug.DebugSessionPoller
import com.dlddu.pocketaide.push.DeviceNameStore
import com.dlddu.pocketaide.push.PrefsDeviceNameStore
import com.dlddu.pocketaide.push.PushRegistrar
import com.dlddu.pocketaide.ui.DeepLinkRouter
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.Dispatchers
import okhttp3.OkHttpClient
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

    /** What the screens can tell a debug session about the state they are in. */
    val debugAppState = DebugAppState()

    /**
     * Finds the debugging sessions an agent opens on this app. It lives here
     * rather than on a screen because what an agent asks about — which build,
     * what the display is doing, whether the backend answers — is the app's,
     * not one screen's. Nothing polls until a signed-in screen starts it.
     */
    val debugSessions = DebugSessionPoller(
        api = api,
        probes = AndroidDebugProbes(
            context = context,
            state = debugAppState,
            notificationsPermitted = pushRegistrar::notificationsPermitted,
        ),
    )

    private companion object {
        const val UNCONFIGURED_BASE_URL = "http://backend.invalid"
    }
}
