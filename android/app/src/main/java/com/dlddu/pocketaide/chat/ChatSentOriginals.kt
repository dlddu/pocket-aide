package com.dlddu.pocketaide.chat

import com.dlddu.pocketaide.api.ApiClient
import com.dlddu.pocketaide.api.ApiException
import java.security.MessageDigest
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Semaphore
import kotlinx.coroutines.sync.withPermit
import kotlinx.coroutines.withContext

/** One file of one sent message. The position tells two files of one name apart. */
data class SentOriginalKey(val messageId: Long, val position: Int)

/** Why a sent file cannot be shown or saved, in the words the chat shows. */
enum class SentOriginalError(
    val message: String,
    /** The file is not coming back, so neither showing nor saving it is offered again. */
    val isFinal: Boolean = false,
    val canRetry: Boolean = !isFinal,
) {
    EXPIRED("보관 기간이 지나 원본이 삭제됐어요. 파일 정보만 남아 있어요.", isFinal = true),
    GONE("서버에 원본이 남아 있지 않아요. 파일 정보만 남아 있어요.", isFinal = true),
    UNKNOWN("원본에 연결된 정보가 없어 열 수 없어요.", isFinal = true),
    NOT_FOUND("이 첨부를 열 수 없어요.", isFinal = true),
    NETWORK("연결이 끊겨 파일을 받지 못했어요."),
    FAILED("파일을 받지 못했어요. 잠시 뒤 다시 시도해 주세요."),
    DAMAGED("받은 파일이 보낸 파일과 달라 쓰지 않았어요."),
    UNREADABLE("사진을 화면에 표시할 수 없어요. 저장은 할 수 있어요.", canRetry = false),
    NOT_SAVED("기기에 저장하지 못했어요. 저장 위치와 남은 공간을 확인해 주세요."),
    NO_VIEWER("이 파일을 열 수 있는 앱이 없어요.", canRetry = false),
    ;

    companion object {
        fun from(e: ApiException): SentOriginalError = when (e) {
            is ApiException.Transport -> NETWORK
            is ApiException.BadStatus -> when {
                e.status == 410 && e.body.contains("\"attachment_expired\"") -> EXPIRED
                e.status == 410 -> GONE
                e.status == 404 -> NOT_FOUND
                else -> FAILED
            }
            is ApiException.Decoding -> FAILED
        }
    }
}

class SentOriginalException(val error: SentOriginalError) : Exception(error.name)

val SentAttachment.isPhoto: Boolean get() = kind == "jpeg" || kind == "png"

/** What the history already says about the original, or null when it can be read. */
val SentAttachment.unavailable: SentOriginalError?
    get() = when (original) {
        "available" -> null
        "expired" -> SentOriginalError.EXPIRED
        "gone" -> SentOriginalError.GONE
        else -> SentOriginalError.UNKNOWN
    }

/** Reads one sent file and hands it over only if it is byte for byte the one that was sent. */
suspend fun ApiClient.chatSentOriginal(key: SentOriginalKey, attachment: SentAttachment): ByteArray {
    val bytes = try {
        getBytes("/api/chat/messages/${key.messageId}/attachments/${key.position}/content")
    } catch (e: ApiException) {
        throw SentOriginalException(SentOriginalError.from(e))
    }
    val digest = withContext(Dispatchers.Default) {
        MessageDigest.getInstance("SHA-256").digest(bytes).joinToString("") { "%02x".format(it) }
    }
    if (digest != attachment.sha256) throw SentOriginalException(SentOriginalError.DAMAGED)
    return bytes
}

enum class SentSavePhase { READING, CHOOSING, WRITING, SAVED, FAILED }

/** The one save in progress, or how the last one ended. */
data class SentSaveUiState(
    val key: SentOriginalKey,
    val phase: SentSavePhase,
    val savedUri: String? = null,
    val error: SentOriginalError? = null,
)

/**
 * The originals of sent files, while the server still has them.
 *
 * Photos are kept in memory only. A copy on disk would outlive the server's
 * twenty-four hours, which is the retention this feature must not extend.
 */
class SentOriginals(
    private val scope: CoroutineScope,
    private val fetch: suspend (SentOriginalKey, SentAttachment) -> ByteArray,
    private val nowSeconds: () -> Long = { System.currentTimeMillis() / 1000 },
) {
    private val held = LinkedHashMap<SentOriginalKey, ByteArray>(16, 0.75f, true)

    // Each file may be 10 MiB, so a message of twenty must not be read at once.
    private val reads = Semaphore(MAX_PARALLEL_READS)

    private val _save = MutableStateFlow<SentSaveUiState?>(null)
    val save: StateFlow<SentSaveUiState?> = _save.asStateFlow()

    private var saving: Job? = null
    private var toWrite: ByteArray? = null
    private var promptDue = false

    suspend fun read(key: SentOriginalKey, attachment: SentAttachment): ByteArray {
        recall(key, attachment)?.let { return it }
        return reads.withPermit {
            recall(key, attachment) ?: fetch(key, attachment).also { if (attachment.isPhoto) hold(key, it) }
        }
    }

    /** Reads the file first and asks where to put it second, so a failed read leaves no empty file behind. */
    fun startSave(key: SentOriginalKey, attachment: SentAttachment) {
        cancelSave()
        _save.value = SentSaveUiState(key, SentSavePhase.READING)
        saving = scope.launch {
            try {
                toWrite = read(key, attachment)
                promptDue = true
                _save.value = SentSaveUiState(key, SentSavePhase.CHOOSING)
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                fail(key, (e as? SentOriginalException)?.error ?: SentOriginalError.FAILED)
            }
        }
    }

    fun cancelSave() {
        saving?.cancel()
        saving = null
        toWrite = null
        promptDue = false
        _save.value = null
    }

    /** True once per save: a rotation behind the open picker must not open a second one. */
    fun takePrompt(): Boolean = promptDue.also { promptDue = false }

    /**
     * Writes the file to the place that was picked; null is the picker being
     * cancelled. [discard] removes the document the picker created when it could
     * not be filled, including after the process died behind the picker and
     * took the bytes with it.
     */
    fun finishSave(
        key: SentOriginalKey,
        uri: String?,
        write: suspend (ByteArray) -> Boolean,
        discard: suspend () -> Unit,
    ) {
        if (uri == null) {
            cancelSave()
            return
        }
        val bytes = toWrite
        toWrite = null
        _save.value = SentSaveUiState(key, SentSavePhase.WRITING)
        saving = scope.launch {
            if (bytes != null && write(bytes)) {
                _save.value = SentSaveUiState(key, SentSavePhase.SAVED, savedUri = uri)
            } else {
                discard()
                fail(key, SentOriginalError.NOT_SAVED)
            }
        }
    }

    fun failSave(key: SentOriginalKey) {
        toWrite = null
        fail(key, SentOriginalError.NOT_SAVED)
    }

    fun reportNoViewer() {
        _save.value = _save.value?.copy(error = SentOriginalError.NO_VIEWER)
    }

    private fun fail(key: SentOriginalKey, error: SentOriginalError) {
        _save.value = SentSaveUiState(key, SentSavePhase.FAILED, error = error)
    }

    private fun recall(key: SentOriginalKey, attachment: SentAttachment): ByteArray? = synchronized(held) {
        if (attachment.originalUntil in 1..nowSeconds()) held.remove(key)
        held[key]
    }

    private fun hold(key: SentOriginalKey, bytes: ByteArray) = synchronized(held) {
        held[key] = bytes
        val oldest = held.entries.iterator()
        var total = held.values.sumOf { it.size.toLong() }
        while (total > MAX_HELD_BYTES && oldest.hasNext()) {
            total -= oldest.next().value.size
            oldest.remove()
        }
    }

    private companion object {
        const val MAX_PARALLEL_READS = 2
        const val MAX_HELD_BYTES = 24L * 1024 * 1024
    }
}
