package com.dlddu.pocketaide.api

import com.dlddu.pocketaide.auth.TokenRefresher
import com.dlddu.pocketaide.auth.TokenStore
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.suspendCancellableCoroutine
import kotlinx.coroutines.withContext
import kotlinx.serialization.KSerializer
import kotlinx.serialization.SerializationException
import kotlinx.serialization.json.Json
import kotlinx.serialization.serializer
import okhttp3.Call
import okhttp3.HttpUrl
import okhttp3.HttpUrl.Companion.toHttpUrl
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody
import okhttp3.RequestBody.Companion.toRequestBody
import okhttp3.Response
import java.io.IOException

sealed class ApiException(message: String, cause: Throwable? = null) : Exception(message, cause) {
    class BadStatus(val status: Int, val body: String, cause: Throwable? = null) :
        ApiException("HTTP $status: $body", cause)
    class Decoding(cause: Throwable) : ApiException("decode: ${cause.message}", cause)
    class Transport(cause: Throwable) : ApiException("transport: ${cause.message}", cause)
}

/** The answer to a conditional GET. */
sealed interface Conditional<out T> {
    data object NotModified : Conditional<Nothing>
    data class Fresh<T>(val value: T, val etag: String?) : Conditional<T>
}

/** The backend's code for a 503 whose cause is exhausted session login slots, not a disabled platform. */
const val AUTH_POOL_EXHAUSTED = "auth_pool_exhausted"

fun Throwable.isAuthPoolExhausted(): Boolean =
    this is ApiException.BadStatus && status == 503 && body.contains(AUTH_POOL_EXHAUSTED)

class ApiClient(
    baseUrl: String,
    private val tokenStore: TokenStore,
    private val http: OkHttpClient = OkHttpClient(),
    private val clock: () -> Long = System::currentTimeMillis,
) {
    val baseUrl: HttpUrl = baseUrl.trimEnd('/').toHttpUrl()

    @Volatile
    var tokenRefresher: TokenRefresher? = null

    @Volatile
    var onUnauthorized: ((request: String, body: String) -> Unit)? = null

    suspend fun health() {
        get("/healthz", HealthResponse.serializer(), authenticated = false)
    }

    suspend fun authConfig(): AuthConfig = get("/api/auth/config", AuthConfig.serializer(), authenticated = false)

    suspend fun me(): MeResponse = get("/api/me", MeResponse.serializer())

    suspend fun registerDeviceToken(token: String, name: String? = null) {
        post(
            "/api/device-tokens",
            DeviceTokenRegistration(token = token, platform = DeviceTokenRegistration.ANDROID, name = name),
            DeviceTokenRegistration.serializer(),
            EmptyResponse.serializer(),
        )
    }

    suspend fun <T> get(path: String, response: KSerializer<T>, authenticated: Boolean = true): T =
        decode(response, send("GET", path, null, authenticated))

    /** A GET that answers [Conditional.NotModified] when the server's copy still matches [etag]. */
    suspend fun <T> getConditional(
        path: String,
        response: KSerializer<T>,
        etag: String?,
        authenticated: Boolean = true,
    ): Conditional<T> {
        if (authenticated) refreshIfExpired()
        val reply = perform("GET", path, null, authenticated, retriedAfterRefresh = false, ifNoneMatch = etag)
        if (reply.status == 304) return Conditional.NotModified
        return Conditional.Fresh(decode(response, reply.text), reply.etag)
    }

    /** A GET whose answer is a file. Cancelling the caller drops the connection. */
    suspend fun getBytes(path: String): ByteArray {
        refreshIfExpired()
        return perform("GET", path, null, authenticated = true, retriedAfterRefresh = false, binary = true).bytes
    }

    suspend fun <I, O> post(
        path: String,
        body: I,
        request: KSerializer<I>,
        response: KSerializer<O>,
        authenticated: Boolean = true,
    ): O = decode(response, send("POST", path, encode(request, body), authenticated))

    suspend fun <I, O> patch(
        path: String,
        body: I,
        request: KSerializer<I>,
        response: KSerializer<O>,
        authenticated: Boolean = true,
    ): O = decode(response, send("PATCH", path, encode(request, body), authenticated))

    // PUT states what the caller wants, so repeating it is safe. It is here for
    // switches whose press must not toggle on a retry (the monitor's regular
    // round), where POST would make a second press a second change.
    suspend fun <I, O> put(
        path: String,
        body: I,
        request: KSerializer<I>,
        response: KSerializer<O>,
        authenticated: Boolean = true,
    ): O = decode(response, send("PUT", path, encode(request, body), authenticated))

    suspend fun delete(path: String, authenticated: Boolean = true) {
        send("DELETE", path, null, authenticated)
    }

    /**
     * POSTs raw bytes — one chat photo — and decodes the answer.
     *
     * Separate from [post] because that one serializes a body to JSON. The
     * bytes go up as an octet-stream, which is what the backend's attachment
     * route reads, and the answer is metadata rather than the file.
     */
    suspend fun <O> postBytes(
        path: String,
        bytes: ByteArray,
        response: KSerializer<O>,
        authenticated: Boolean = true,
    ): O = decode(response, send("POST", path, bytes.toRequestBody(OCTET_STREAM_MEDIA_TYPE), authenticated))

    suspend inline fun <reified T> get(path: String, authenticated: Boolean = true): T =
        get(path, serializer<T>(), authenticated)

    suspend inline fun <reified I, reified O> post(path: String, body: I, authenticated: Boolean = true): O =
        post(path, body, serializer<I>(), serializer<O>(), authenticated)

    suspend inline fun <reified I, reified O> patch(path: String, body: I, authenticated: Boolean = true): O =
        patch(path, body, serializer<I>(), serializer<O>(), authenticated)

    fun url(path: String): HttpUrl {
        val parts = path.split("?", limit = 2)
        val builder = baseUrl.newBuilder()
        parts[0].trim('/').split('/').filter { it.isNotEmpty() }.forEach { builder.addPathSegment(it) }
        if (parts.size == 2) builder.encodedQuery(parts[1])
        return builder.build()
    }

    private fun <I> encode(serializer: KSerializer<I>, body: I): RequestBody =
        json.encodeToString(serializer, body).toRequestBody(JSON_MEDIA_TYPE)

    private fun <T> decode(serializer: KSerializer<T>, raw: String): T {
        if (raw.isBlank() && serializer.descriptor == EmptyResponse.serializer().descriptor) {
            @Suppress("UNCHECKED_CAST")
            return EmptyResponse() as T
        }
        return try {
            json.decodeFromString(serializer, raw)
        } catch (e: SerializationException) {
            throw ApiException.Decoding(e)
        } catch (e: IllegalArgumentException) {
            throw ApiException.Decoding(e)
        }
    }

    private suspend fun send(method: String, path: String, body: RequestBody?, authenticated: Boolean): String {
        if (authenticated) refreshIfExpired()
        return perform(method, path, body, authenticated, retriedAfterRefresh = false).text
    }

    private class Reply(val status: Int, val text: String, val etag: String?, val bytes: ByteArray = ByteArray(0))

    private fun read(response: Response, binary: Boolean): Reply = response.use {
        if (binary && it.isSuccessful) {
            Reply(it.code, "", null, it.body?.bytes() ?: ByteArray(0))
        } else {
            Reply(it.code, it.body?.string() ?: "", it.header("ETag"))
        }
    }

    private suspend fun Call.executeCancellable(binary: Boolean): Reply = suspendCancellableCoroutine { waiting ->
        waiting.invokeOnCancellation { cancel() }
        waiting.resumeWith(runCatching { read(execute(), binary) })
    }

    private suspend fun perform(
        method: String,
        path: String,
        body: RequestBody?,
        authenticated: Boolean,
        retriedAfterRefresh: Boolean,
        ifNoneMatch: String? = null,
        binary: Boolean = false,
    ): Reply {
        val builder = Request.Builder().url(url(path)).method(method, body)
        if (authenticated) {
            tokenStore.load()?.accessToken?.let { builder.header("Authorization", "Bearer $it") }
        }
        ifNoneMatch?.let { builder.header("If-None-Match", it) }
        val reply = withContext(Dispatchers.IO) {
            try {
                val call = http.newCall(builder.build())
                if (binary) call.executeCancellable(binary = true) else read(call.execute(), binary = false)
            } catch (e: IOException) {
                throw ApiException.Transport(e)
            }
        }
        val status = reply.status
        val text = reply.text
        val refresher = tokenRefresher
        if (authenticated && status == 401 && !retriedAfterRefresh && refresher != null &&
            tokenStore.load()?.refreshToken != null
        ) {
            try {
                refresher.refresh()
            } catch (e: Exception) {
                if (e !is CancellationException) reportUnauthorized(method, path, text)
                throw ApiException.BadStatus(status, text, cause = e)
            }
            return perform(
                method, path, body, authenticated,
                retriedAfterRefresh = true, ifNoneMatch = ifNoneMatch, binary = binary,
            )
        }
        if (authenticated && status == 401) reportUnauthorized(method, path, text)
        if (ifNoneMatch != null && status == 304) return reply
        if (status !in 200..299) throw ApiException.BadStatus(status, text)
        return reply
    }

    private fun reportUnauthorized(method: String, path: String, body: String) {
        onUnauthorized?.invoke("$method ${path.substringBefore('?')}", body)
    }

    private suspend fun refreshIfExpired() {
        val refresher = tokenRefresher ?: return
        val bundle = tokenStore.load() ?: return
        if (bundle.refreshToken == null) return
        if (bundle.expiresAtMillis - clock() < REFRESH_LEEWAY_MILLIS) {
            runCatching { refresher.refresh() }
        }
    }

    companion object {
        private const val REFRESH_LEEWAY_MILLIS = 30_000L
        private val JSON_MEDIA_TYPE = "application/json".toMediaType()
        private val OCTET_STREAM_MEDIA_TYPE = "application/octet-stream".toMediaType()

        val json = Json {
            ignoreUnknownKeys = true
            encodeDefaults = true
            explicitNulls = false
        }
    }
}
