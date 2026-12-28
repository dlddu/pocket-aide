package com.dlddu.pocketaide.chat

import android.content.Context
import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.Json

// Which tasks this device keeps at the top of the chat tab's task panel.
//
// A pin is this phone's own note about how to read the list, and that is the
// whole of it (user decision, 2026-11-25): nothing is written to the session's
// work records, to the backend, or to any other device the same account is
// signed in on. So it lives in the app's own SharedPreferences beside the other
// device-local display choices (`prmonitor` 's open-PR filter,
// `push/DeviceNameStore` 's device name) rather than in a request — a pin that
// travelled would change what every device shows, and a pin in the task
// records would change the work itself. What does leave the phone is a history
// of what happened to the pins, in digests (`ChatTaskPinDiagnostics.kt`); no
// pin is ever read back from it.
//
// Pins are kept per platform session. The backend reads a conversation's tasks
// from the signed-in user's own `chat_sessions` row and a caller cannot name
// someone else's session (`backend/internal/chat/tasks.go` `Tasks`), so one
// session id already belongs to exactly one account: keying on it separates
// both the sessions a conversation moves through and the accounts that have
// used this device, without the app having to carry a second key that could
// disagree with the first.

/**
 * Every session's pins as this device holds them.
 *
 * The newest-touched session is first, which is what [with] prunes from: a
 * device that has worked through many conversations keeps the pins of the
 * sessions it last pinned in and forgets the oldest rather than growing without
 * bound.
 */
@Serializable
data class ChatTaskPinBook(val sessions: List<ChatTaskSessionPins> = emptyList()) {
    fun pins(sessionId: String): Set<String> =
        sessions.firstOrNull { it.sessionId == sessionId }?.taskIds?.toSet() ?: emptySet()

    /**
     * This book with [sessionId] 's pins replaced by [taskIds], moved to the
     * front.
     *
     * A session pinned down to nothing keeps no row at all — there is nothing
     * to remember, and an empty row would take a slot from a session that has
     * pins.
     */
    fun with(sessionId: String, taskIds: Set<String>): ChatTaskPinBook {
        val others = sessions.filterNot { it.sessionId == sessionId }
        val mine = if (taskIds.isEmpty()) emptyList() else listOf(ChatTaskSessionPins(sessionId, taskIds.toList()))
        return ChatTaskPinBook((mine + others).take(MAX_SESSIONS))
    }

    companion object {
        /** How many sessions' pins one device keeps. */
        const val MAX_SESSIONS = 20
    }
}

@Serializable
data class ChatTaskSessionPins(
    @SerialName("session_id") val sessionId: String = "",
    @SerialName("task_ids") val taskIds: List<String> = emptyList(),
)

private val pinJson = Json { ignoreUnknownKeys = true }

fun encodeChatTaskPins(book: ChatTaskPinBook): String =
    pinJson.encodeToString(ChatTaskPinBook.serializer(), book)

/**
 * The pins in [stored], or none when there are none to read.
 *
 * A document this build cannot parse is dropped rather than thrown: pins are a
 * convenience on top of the list, so starting with none is the worst honest
 * outcome — a panel that refused to draw because of a local settings file would
 * hide work the user can still act on.
 */
fun decodeChatTaskPins(stored: String?): ChatTaskPinBook =
    if (stored.isNullOrBlank()) {
        ChatTaskPinBook()
    } else {
        runCatching { pinJson.decodeFromString(ChatTaskPinBook.serializer(), stored) }.getOrElse { ChatTaskPinBook() }
    }

/**
 * The rows the panel draws, pinned ones first.
 *
 * Only an order: both groups keep the order the session gave them, and nothing
 * is added or removed — the caller has already applied the status pill and the
 * completed hide, so a pinned task the user chose not to look at stays out of
 * the list instead of being pulled back by its pin.
 */
fun chatTasksPinnedFirst(tasks: List<ChatTask>, pinned: Set<String>): List<ChatTask> {
    if (pinned.isEmpty()) return tasks
    val (up, rest) = tasks.partition { pinned.contains(it.id) }
    return up + rest
}

/**
 * What the settings hold, and why it may not be the whole answer.
 *
 * [decodeChatTaskPins] starts with no pins whether there were none or they
 * could not be read, which is right for the panel and useless for finding out
 * where pins went.
 */
data class ChatTaskPinReading(val book: ChatTaskPinBook, val problem: String? = null) {
    val readable: Boolean get() = problem == null || problem == MISSING

    companion object {
        const val MISSING = "missing"
        const val UNREADABLE = "unreadable"
        const val ERROR = "error"
    }
}

fun readChatTaskPins(stored: () -> String?): ChatTaskPinReading {
    val document = runCatching(stored).getOrElse { return ChatTaskPinReading(ChatTaskPinBook(), ChatTaskPinReading.ERROR) }
    if (document.isNullOrBlank()) return ChatTaskPinReading(ChatTaskPinBook(), ChatTaskPinReading.MISSING)
    return runCatching { ChatTaskPinReading(pinJson.decodeFromString(ChatTaskPinBook.serializer(), document)) }
        .getOrElse { ChatTaskPinReading(ChatTaskPinBook(), ChatTaskPinReading.UNREADABLE) }
}

/** Where one device keeps its pins. */
interface ChatTaskPinStore {
    fun load(sessionId: String): Set<String>
    fun save(sessionId: String, taskIds: Set<String>)

    /** The whole book as it stands, for diagnostics only. */
    fun inspect(): ChatTaskPinReading
}

class InMemoryChatTaskPinStore(private var book: ChatTaskPinBook = ChatTaskPinBook()) : ChatTaskPinStore {
    override fun load(sessionId: String): Set<String> = book.pins(sessionId)

    override fun save(sessionId: String, taskIds: Set<String>) {
        book = book.with(sessionId, taskIds)
    }

    override fun inspect(): ChatTaskPinReading = ChatTaskPinReading(book)
}

/**
 * The device's own settings, which is where a pin belongs and the only place it
 * goes.
 *
 * The whole book is one string under one key: a pin is read and written as part
 * of it, so pruning to [ChatTaskPinBook.MAX_SESSIONS] cannot leave rows for
 * sessions no key mentions.
 */
class SharedPreferencesChatTaskPinStore(context: Context) : ChatTaskPinStore {
    private val prefs = context.applicationContext.getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE)

    override fun load(sessionId: String): Set<String> = book().pins(sessionId)

    override fun save(sessionId: String, taskIds: Set<String>) {
        prefs.edit().putString(PINS_KEY, encodeChatTaskPins(book().with(sessionId, taskIds))).apply()
    }

    override fun inspect(): ChatTaskPinReading = readChatTaskPins { prefs.getString(PINS_KEY, null) }

    private fun book(): ChatTaskPinBook = decodeChatTaskPins(prefs.getString(PINS_KEY, null))

    companion object {
        const val PREFS_NAME = "pocketaide.chat"
        const val PINS_KEY = "tasks.pins"
    }
}
