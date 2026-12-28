package com.dlddu.pocketaide.chat

import com.dlddu.pocketaide.api.ApiClient
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.contentOrNull
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import java.io.File
import java.security.MessageDigest
import java.security.SecureRandom
import java.util.Base64

// Diagnostics for one reported fault: pins that disappear without anybody
// taking them off. The history says what was tapped, written, read and shown,
// in order, so the step where the pins stopped agreeing can be named.
//
// It watches and never repairs. The pins stay in this device's settings; what
// leaves the device is digests of ids and words from a list the backend owns.

/**
 * One step in the life of this device's pins. Mirrors backend
 * chat.TaskPinEvent.
 *
 * A null list says nothing about it and an empty one says "none": the backend
 * draws conclusions from the second and never from the first.
 */
@Serializable
data class ChatTaskPinEvent(
    val vm: String,
    val kind: String,
    val install: String = "",
    val seq: Long = 0,
    val at: Long = 0,
    val process: String = "",
    val source: String? = null,
    val action: String? = null,
    val target: String? = null,
    val session: String? = null,
    @SerialName("previous_session") val previousSession: String? = null,
    val before: List<String>? = null,
    val after: List<String>? = null,
    val stored: List<String>? = null,
    val shown: List<String>? = null,
    val hidden: List<String>? = null,
    val absent: List<String>? = null,
    val carried: List<String>? = null,
    val evicted: List<String>? = null,
    val ok: Boolean? = null,
    val reason: String? = null,
    val truncated: Boolean = false,
)

@Serializable
internal data class ChatTaskPinEventsPayload(val events: List<ChatTaskPinEvent>)

@Serializable
internal data class ChatTaskPinEventsReceipt(val kept: Int = 0, val dropped: Int = 0)

suspend fun ApiClient.postChatTaskPinEvents(events: List<ChatTaskPinEvent>) {
    post(
        "/api/chat/task-pin-diagnostics",
        ChatTaskPinEventsPayload(events),
        ChatTaskPinEventsPayload.serializer(),
        ChatTaskPinEventsReceipt.serializer(),
    )
}

/**
 * The name an id goes by in the history. Unsalted, so whoever holds a task id
 * can find it: `printf %s <id> | sha256sum | cut -c1-12`.
 */
fun chatTaskPinDigest(id: String): String = sha256Hex(id).take(12)

private fun sha256Hex(text: String): String = hex(MessageDigest.getInstance("SHA-256").digest(text.encodeToByteArray()))

private fun hex(bytes: ByteArray): String = bytes.joinToString("") { "%02x".format(it) }

internal fun randomHex(bytes: Int): String = hex(ByteArray(bytes).also { SecureRandom().nextBytes(it) })

/**
 * Whose history this is, from the token's own claims. Nothing is authorised by
 * it — the backend verifies the token — it only keeps two accounts that used
 * one phone from being written into one file.
 */
fun chatTaskPinOwner(accessToken: String?): String? = runCatching {
    val payload = accessToken!!.split('.')[1]
    val claims = Json.parseToJsonElement(Base64.getUrlDecoder().decode(payload).decodeToString()).jsonObject
    claims["sub"]?.jsonPrimitive?.contentOrNull?.takeIf { it.isNotEmpty() }
        ?.let { "${claims["iss"]?.jsonPrimitive?.contentOrNull}|$it" }
}.getOrNull()

/**
 * The events this device has not delivered yet, one file per account.
 *
 * It is a file of its own, apart from the settings the pins are in, so nothing
 * here can damage them. Not thread safe: one coroutine dispatcher owns it.
 */
class ChatTaskPinJournal(
    private val dir: File,
    private val clock: () -> Long = System::currentTimeMillis,
) {
    @Serializable
    private data class Header(val next: Long)

    private class Book(val install: String, val file: File, var next: Long, val events: ArrayDeque<ChatTaskPinEvent>)

    private val books = HashMap<String, Book>()

    fun append(owner: String, event: ChatTaskPinEvent) {
        val book = book(installOf(owner))
        val numbered = event.copy(install = book.install, seq = book.next)
        book.next++
        book.events.addLast(numbered)
        if (book.events.size > MAX_EVENTS || !book.file.exists()) {
            // A quarter at a time, so a phone that stays offline does not
            // rewrite the whole file for every event.
            if (book.events.size > MAX_EVENTS) repeat(MAX_EVENTS / 4) { book.events.removeFirst() }
            rewrite(book)
        } else {
            book.file.appendText(json.encodeToString(ChatTaskPinEvent.serializer(), numbered) + "\n")
        }
    }

    fun pending(owner: String, limit: Int): List<ChatTaskPinEvent> = book(installOf(owner)).events.take(limit)

    fun delivered(owner: String, throughSeq: Long) = drop(book(installOf(owner))) { it.seq <= throughSeq }

    /** Drops every account's expired events, including ones nobody signs in to again. */
    fun prune() {
        val oldest = clock() - RETENTION_MILLIS
        dir.listFiles().orEmpty().filter { it.name.endsWith(SUFFIX) }.forEach { file ->
            drop(book(file.name.removeSuffix(SUFFIX))) { it.at <= oldest }
        }
    }

    private fun drop(book: Book, gone: (ChatTaskPinEvent) -> Boolean) {
        if (book.events.removeAll(gone)) rewrite(book)
    }

    private fun installOf(owner: String): String {
        val seed = File(dir, "seed")
        if (!seed.exists()) {
            dir.mkdirs()
            seed.writeText(randomHex(16))
        }
        return sha256Hex(seed.readText() + owner).take(16)
    }

    private fun book(install: String): Book = books.getOrPut(install) {
        val file = File(dir, install + SUFFIX)
        if (!file.exists()) return@getOrPut Book(install, file, 1, ArrayDeque())
        val lines = file.readLines()
        val next = runCatching { json.decodeFromString(Header.serializer(), lines.first()).next }.getOrNull()
        val events = lines.drop(1).mapNotNull {
            runCatching { json.decodeFromString(ChatTaskPinEvent.serializer(), it) }.getOrNull()
        }
        // The backend ignores a number it has already seen, so a file that lost
        // its header restarts far above any it can have used.
        val from = maxOf(next ?: clock(), (events.lastOrNull()?.seq ?: 0) + 1)
        // Written back whole: a process that died mid-line left a fragment the
        // next append would otherwise be glued to.
        Book(install, file, from, ArrayDeque(events)).also(::rewrite)
    }

    private fun rewrite(book: Book) {
        dir.mkdirs()
        val draft = File(dir, book.file.name + ".tmp")
        draft.bufferedWriter().use { out ->
            out.appendLine(json.encodeToString(Header.serializer(), Header(book.next)))
            book.events.forEach { out.appendLine(json.encodeToString(ChatTaskPinEvent.serializer(), it)) }
        }
        check(draft.renameTo(book.file)) { "could not replace the pin journal" }
    }

    companion object {
        const val RETENTION_MILLIS = 30L * 24 * 60 * 60 * 1000
        const val MAX_EVENTS = 2000
        private const val SUFFIX = ".jsonl"
        private val json = Json { ignoreUnknownKeys = true; explicitNulls = false }
    }
}

/** Where the pin code reports to. Nothing it does can fail the caller. */
interface ChatTaskPinDiagnostics {
    fun record(event: ChatTaskPinEvent)
}

/** Records nothing — the default, so a view model without a recorder still runs. */
object NoChatTaskPinDiagnostics : ChatTaskPinDiagnostics {
    override fun record(event: ChatTaskPinEvent) = Unit
}

/**
 * Keeps each event on the device first and delivers it when it can.
 *
 * [scope] must run one coroutine at a time: the order events are recorded in is
 * the evidence, and the journal is not shared between threads.
 */
class StoredChatTaskPinDiagnostics(
    private val journal: ChatTaskPinJournal,
    private val owner: () -> String?,
    private val send: suspend (List<ChatTaskPinEvent>) -> Unit,
    scope: CoroutineScope,
    private val clock: () -> Long = System::currentTimeMillis,
) : ChatTaskPinDiagnostics {
    private val process = randomHex(4)
    private val recorded = Channel<ChatTaskPinEvent>(Channel.UNLIMITED)
    private val undelivered = Channel<Unit>(Channel.CONFLATED)

    init {
        scope.launch {
            quietly { journal.prune() }
            for (event in recorded) {
                quietly {
                    val account = owner() ?: return@quietly
                    journal.append(account, event)
                    undelivered.trySend(Unit)
                }
            }
        }
        scope.launch {
            var wait = FIRST_RETRY_MILLIS
            for (signal in undelivered) {
                delay(SETTLE_MILLIS)
                while (!deliver()) {
                    delay(wait)
                    wait = minOf(wait * 2, LAST_RETRY_MILLIS)
                }
                wait = FIRST_RETRY_MILLIS
            }
        }
    }

    override fun record(event: ChatTaskPinEvent) {
        recorded.trySend(event.copy(at = clock(), process = process))
    }

    /** False when something is still waiting and is worth another try. */
    private suspend fun deliver(): Boolean = try {
        journal.prune()
        while (true) {
            val account = owner() ?: break
            val batch = journal.pending(account, BATCH)
            if (batch.isEmpty()) break
            send(batch)
            journal.delivered(account, batch.last().seq)
        }
        true
    } catch (e: CancellationException) {
        throw e
    } catch (_: Exception) {
        false
    }

    companion object {
        // The backend's own per-request cap; more would be cut without a word.
        const val BATCH = 50
        const val SETTLE_MILLIS = 2_000L
        const val FIRST_RETRY_MILLIS = 60_000L
        const val LAST_RETRY_MILLIS = 900_000L
    }
}

private inline fun quietly(block: () -> Unit) {
    try {
        block()
    } catch (_: Exception) {
        // A note about the pins is never worth failing the pins for.
    }
}

/**
 * Turns what one view model does with the pins into events.
 *
 * It re-reads the settings to say what they hold, and records a list again only
 * when something about the pins changed — the panel polls every few seconds.
 */
class ChatTaskPinProbe(
    private val store: ChatTaskPinStore,
    private val diagnostics: ChatTaskPinDiagnostics,
) {
    private val vm = randomHex(4)
    private var lastRefreshed: ChatTaskPinEvent? = null
    private var lastDrawn: ChatTaskPinEvent? = null
    private var unavailable = false

    fun created(initial: Set<String>) = quietly {
        diagnostics.record(ChatTaskPinEvent(vm, "view_model_created", after = initial.digests()))
    }

    fun cleared() = quietly { diagnostics.record(ChatTaskPinEvent(vm, "view_model_cleared")) }

    /** The screen came into composition — opened, restored, or back from another tab. */
    fun screenEntered(state: ChatTasksUiState) = quietly {
        diagnostics.record(
            ChatTaskPinEvent(vm, "screen_entered", session = state.sessionId.digest(), after = state.pinned.digests()),
        )
    }

    fun sessionChanged(previous: ChatTasksUiState, sessionId: String, tasks: List<ChatTask>, loaded: Set<String>) = quietly {
        val reading = store.inspect()
        if (sessionId.isNotEmpty()) {
            record(
                ChatTaskPinEvent(
                    vm, "store_read", source = "load_tasks", session = sessionId.digest(),
                    after = loaded.digests(), ok = reading.readable, reason = reading.problem,
                ),
                loaded,
            )
        }
        // Tasks on screen that were pinned under another session and are not
        // under this one: still listed, mark gone, nothing written.
        val elsewhere = reading.book.sessions.filter { it.sessionId != sessionId }.flatMap { it.taskIds }.toSet()
        val carried = tasks.map { it.id }.filter { it in elsewhere && it !in loaded }
        record(
            ChatTaskPinEvent(
                vm, "session_changed", session = sessionId.digest(), previousSession = previous.sessionId.digest(),
                before = previous.pinned.digests().takeIf { previous.sessionId.isNotEmpty() },
                after = loaded.digests(), carried = carried.digests(),
            ),
            loaded, previous.pinned, carried,
        )
    }

    /** Records the tap, runs [save] exactly once, and records what it left behind. */
    fun toggle(sessionId: String, taskId: String, before: Set<String>, after: Set<String>, save: () -> Unit) {
        val action = if (taskId in after) "pin" else "unpin"
        var held: ChatTaskPinReading? = null
        quietly {
            record(
                ChatTaskPinEvent(
                    vm, "pin_toggled", action = action, target = taskId.digest(), session = sessionId.digest(),
                    before = before.digests(), after = after.digests(),
                ),
                before, after,
            )
            held = store.inspect()
        }
        var saved = false
        try {
            save()
            saved = true
        } finally {
            quietly {
                val was = held?.takeIf { it.readable }?.book
                val now = store.inspect().takeIf { it.readable }?.book
                val evicted = was?.sessions.orEmpty().map { it.sessionId }
                    .filter { id -> id != sessionId && now != null && now.sessions.none { it.sessionId == id } }
                record(
                    ChatTaskPinEvent(
                        vm, "store_write", source = "toggle_task_pin", action = action, target = taskId.digest(),
                        session = sessionId.digest(), before = was?.pins(sessionId)?.digests(), after = after.digests(),
                        stored = now?.pins(sessionId)?.digests(), evicted = evicted.digests(), ok = saved,
                        reason = if (saved) held?.problem else "error",
                    ),
                    was?.pins(sessionId).orEmpty(), after, now?.pins(sessionId).orEmpty(),
                )
            }
        }
    }

    fun refreshed(state: ChatTasksUiState, filter: ChatTaskFilter, source: String) = quietly {
        if (!state.hasLoaded || state.error != null || state.sessionId.isEmpty()) return@quietly
        unavailable = false
        val event = compared("list_refreshed", source, state, filter, state.pinned)
        // Which call asked is not a change in the pins.
        if (event.copy(source = null) == lastRefreshed) return@quietly
        lastRefreshed = event.copy(source = null)
        diagnostics.record(event)
    }

    /** What the panel put on screen: [marked] are the rows it drew as pinned. */
    fun drawn(state: ChatTasksUiState, filter: ChatTaskFilter, marked: Set<String>) = quietly {
        if (state.sessionId.isEmpty()) return@quietly
        val event = compared("list_drawn", "task_panel", state, filter, marked)
        if (event == lastDrawn) return@quietly
        lastDrawn = event
        diagnostics.record(event)
    }

    /** The list could not be read, so no pinned row is on screen either. */
    fun listUnavailable(state: ChatTasksUiState) = quietly {
        if (unavailable) return@quietly
        unavailable = true
        lastRefreshed = null
        lastDrawn = null
        diagnostics.record(ChatTaskPinEvent(vm, "list_unavailable", source = "load_tasks", session = state.sessionId.digest()))
    }

    private fun compared(
        kind: String,
        source: String,
        state: ChatTasksUiState,
        filter: ChatTaskFilter,
        shown: Set<String>,
    ): ChatTaskPinEvent {
        val reading = store.inspect()
        val stored = reading.book.pins(state.sessionId)
        val known = stored + state.pinned
        val listed = state.tasks.map { it.id }.toSet()
        val hidden = state.tasks.filter { it.id in known && !filter.shows(it) }.map { it.id }
        val absent = known - listed
        return ChatTaskPinEvent(
            vm, kind, source = source, session = state.sessionId.digest(),
            stored = stored.digests().takeIf { reading.readable }, shown = shown.digests(),
            hidden = hidden.digests(), absent = absent.digests(), reason = reading.problem,
            truncated = maxOf(known.size, shown.size) > MAX_IDS,
        )
    }

    private fun record(event: ChatTaskPinEvent, vararg lists: Collection<String>) =
        diagnostics.record(event.copy(truncated = lists.any { it.size > MAX_IDS }))

    private fun String.digest(): String? = takeIf { it.isNotEmpty() }?.let(::chatTaskPinDigest)

    // Sorted, so two lists holding the same pins are the same evidence.
    private fun Collection<String>.digests(): List<String> = map(::chatTaskPinDigest).sorted().take(MAX_IDS)

    private companion object {
        const val MAX_IDS = 64
    }
}
