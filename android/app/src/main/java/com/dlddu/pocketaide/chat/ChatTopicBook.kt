package com.dlddu.pocketaide.chat

import android.content.Context
import kotlinx.serialization.SerializationException
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.Json

/** What was being written for one topic, or for the general conversation. */
@Serializable
data class ChatComposerSave(val text: String = "", val attachments: List<ChatAttachment> = emptyList()) {
    val isEmpty: Boolean get() = text.isBlank() && attachments.isEmpty()
}

/**
 * The key one request went out under, with what it said. The same request tried
 * again, after a restart too, finds its key here; a changed one draws another.
 */
@Serializable
data class ChatKeyed(val key: String, val said: String)

/** A message the server is holding, kept so it can be asked about again as the same message. */
@Serializable
data class ChatHeldSend(
    val queuedId: String,
    val key: String,
    val content: String,
    val attachmentIds: List<String> = emptyList(),
    val topicId: Long = 0,
)

@Serializable
data class ChatScrollSave(val messageId: Long, val offset: Int)

/** A topic being registered. */
@Serializable
data class ChatTopicRegister(
    val title: String = "",
    val note: String = "",
    val attachments: List<ChatAttachment> = emptyList(),
    val front: Boolean = false,
    val investigate: Boolean = false,
    /** The composer this was lifted from, which registering empties and cancelling does not; null for none. */
    val from: Long? = null,
    val fromText: String = "",
) {
    val isEmpty: Boolean get() = title.isBlank() && note.isBlank() && attachments.isEmpty()
}

/**
 * Everything about topics that only this device knows, for one conversation.
 * A conversation belongs to one person, so keeping a book per conversation is
 * also what keeps two people on one device apart.
 */
@Serializable
data class ChatTopicBook(
    /** The topic that was on screen, 0 for the whole conversation. */
    val topicId: Long = 0,
    val shelf: ChatShelf = ChatShelf.NONE,
    val composers: Map<Long, ChatComposerSave> = emptyMap(),
    val keys: Map<String, ChatKeyed> = emptyMap(),
    val held: ChatHeldSend? = null,
    val register: ChatTopicRegister? = null,
    val anchors: Map<Long, ChatScrollSave> = emptyMap(),
    /** The newest message of each topic that was on screen, which is what makes a later one new. */
    val seen: Map<Long, Long> = emptyMap(),
) {
    fun composer(topicId: Long): ChatComposerSave = composers[topicId] ?: ChatComposerSave()

    fun withComposer(topicId: Long, composer: ChatComposerSave): ChatTopicBook =
        copy(composers = if (composer.isEmpty) composers - topicId else composers + (topicId to composer))

    /** This book holding a key for [said] in [slot]: the one already there when it said the same. */
    fun keyed(slot: String, said: String, draw: () -> String): Pair<ChatTopicBook, String> {
        keys[slot]?.takeIf { it.said == said }?.let { return this to it.key }
        val key = draw()
        return copy(keys = keys + (slot to ChatKeyed(key, said))) to key
    }

    fun withoutKey(slot: String): ChatTopicBook = copy(keys = keys - slot)
}

/** Which list of topics is open. */
@Serializable
enum class ChatShelf { NONE, TOPICS, ARCHIVE }

interface ChatTopicStore {
    fun load(conversationId: Long): ChatTopicBook
    fun save(conversationId: Long, book: ChatTopicBook)
}

class InMemoryChatTopicStore : ChatTopicStore {
    private val books = mutableMapOf<Long, ChatTopicBook>()
    override fun load(conversationId: Long): ChatTopicBook = books[conversationId] ?: ChatTopicBook()
    override fun save(conversationId: Long, book: ChatTopicBook) {
        books[conversationId] = book
    }
}

private val bookJson = Json { ignoreUnknownKeys = true }

internal fun encodeChatTopicBook(book: ChatTopicBook): String =
    bookJson.encodeToString(ChatTopicBook.serializer(), book)

/** An unreadable book reads as an empty one: losing a draft is better than a chat that cannot open. */
internal fun decodeChatTopicBook(raw: String?): ChatTopicBook = try {
    raw?.let { bookJson.decodeFromString(ChatTopicBook.serializer(), it) } ?: ChatTopicBook()
} catch (_: SerializationException) {
    ChatTopicBook()
} catch (_: IllegalArgumentException) {
    ChatTopicBook()
}

/** One row per server and conversation. */
class SharedPreferencesChatTopicStore(context: Context, private val server: String) : ChatTopicStore {
    private val prefs = context.applicationContext.getSharedPreferences("pocketaide.chat.topics", Context.MODE_PRIVATE)

    override fun load(conversationId: Long): ChatTopicBook =
        decodeChatTopicBook(prefs.getString("$server#$conversationId", null))

    override fun save(conversationId: Long, book: ChatTopicBook) {
        prefs.edit().putString("$server#$conversationId", encodeChatTopicBook(book)).apply()
    }
}
