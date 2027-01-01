package com.dlddu.pocketaide.chat

import com.dlddu.pocketaide.api.ApiClient
import com.dlddu.pocketaide.api.ApiException
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

/** One topic's own messages, paged apart from the whole conversation's. */
data class ChatTopicPage(
    val messages: List<ChatMessage> = emptyList(),
    val hasOlder: Boolean = false,
    val olderCursor: Long = 0,
    val isLoading: Boolean = false,
    val error: ChatError? = null,
    /** The newest page is in; before that an empty page says nothing. */
    val isRead: Boolean = false,
)

/**
 * A stretch of the conversation around a reading that was left far back, shown
 * instead of its newest messages until the two meet.
 */
data class ChatPast(
    val messages: List<ChatMessage>,
    val hasOlder: Boolean,
    val isLoadingOlder: Boolean = false,
    val olderError: ChatError? = null,
    val isLoadingNewer: Boolean = false,
    val newerError: ChatError? = null,
)

/** Another topic is active, so the person decides what becomes of it first. */
data class ChatTopicSwitch(val topicId: Long, val title: String, val activeId: Long, val activeTitle: String)

data class ChatTopicsUiState(
    /** Null until a server that has topics answers; nothing about topics is drawn before that. */
    val status: ChatTopicStatus? = null,
    val topics: List<ChatTopic> = emptyList(),
    val hasLoaded: Boolean = false,
    val shelf: ChatShelf = ChatShelf.NONE,
    /** The topic on screen, 0 for the whole conversation. Looking at one never makes it the active one. */
    val topicId: Long = 0,
    val detail: ChatTopic? = null,
    val page: ChatTopicPage = ChatTopicPage(),
    val past: ChatPast? = null,
    val register: ChatTopicRegister? = null,
    val isSaving: Boolean = false,
    val registerError: String? = null,
    val switching: ChatTopicSwitch? = null,
    val isActing: Boolean = false,
    val error: ChatTopicError? = null,
    val notice: String? = null,
    /** Answers that came in for somewhere else while a topic was on screen. */
    val elsewhere: Int = 0,
    val unread: Set<Long> = emptySet(),
    val query: String = "",
    /** What the search found, null while nothing is being searched for. */
    val found: List<ChatTopic>? = null,
) {
    val isOffered: Boolean get() = status != null
    val topic: ChatTopic? get() = detail?.takeIf { it.id == topicId } ?: topics.firstOrNull { it.id == topicId }
    val waiting: List<ChatTopic> get() = topics.filter { it.state == ChatTopic.WAITING }
    val open: List<ChatTopic> get() = topics.filterNot { it.isDone }
    val archive: List<ChatTopic> get() = found?.filter { it.isDone } ?: topics.filter { it.isDone }

    /** What to offer next once nothing is active. Held topics are never offered. */
    val next: ChatTopic? get() = if (status?.activeId == 0L) waiting.firstOrNull() else null

    /** What the composer's button does here. */
    val composes: ChatComposes
        get() = when {
            topicId == 0L -> ChatComposes.MESSAGE
            topic == null -> ChatComposes.NOTHING
            topic?.isActive == true -> ChatComposes.MESSAGE
            topic?.isDone == true -> ChatComposes.NOTHING
            else -> ChatComposes.NOTE
        }

    /** The conversation as this screen shows it: all of it, or only what belongs to the topic. */
    fun view(chat: ChatUiState): ChatUiState = past?.let {
        here(chat).copy(
            messages = it.messages,
            hasOlder = it.hasOlder,
            olderCursor = it.messages.first().id,
            isLoadingOlder = it.isLoadingOlder,
            olderError = it.olderError,
            hasNewer = true,
            isLoadingNewer = it.isLoadingNewer,
            newerError = it.newerError,
        )
    } ?: here(chat)

    private fun here(chat: ChatUiState): ChatUiState = if (topicId == 0L) {
        chat
    } else {
        chat.copy(
            messages = page.messages,
            pending = chat.pending?.takeIf { it.topicId == topicId },
            queued = chat.queued?.takeIf { it.topicId == topicId },
            hasOlder = page.hasOlder,
            olderCursor = page.olderCursor,
            isLoadingOlder = page.isLoading,
            olderError = page.error,
            repliesElsewhere = chat.pending != null && chat.pending.topicId != topicId,
            waitsElsewhere = chat.queued != null && chat.queued.topicId != topicId,
        )
    }
}

enum class ChatComposes { MESSAGE, NOTE, NOTHING }

/**
 * The topics over one conversation. It shares the composer with
 * [ChatViewModel]: [chat] and [draft] hold what is being written *here*, and the
 * book holds it for every other topic.
 */
class ChatTopicsModel internal constructor(
    private val api: ApiClient,
    private val store: ChatTopicStore,
    private val chat: MutableStateFlow<ChatUiState>,
    private val draft: MutableStateFlow<ChatDraft>,
    private val drawKey: () -> String = ::newChatClientKey,
    private val scope: () -> CoroutineScope,
) {
    private val _state = MutableStateFlow(ChatTopicsUiState())
    val state: StateFlow<ChatTopicsUiState> = _state.asStateFlow()

    private var owner: Long? = null
    private var book = ChatTopicBook()
    private val memories = mutableMapOf<Long, ChatScrollMemory>()

    private var isStale = true
    private var listSeq = 0L
    private var openSeq = 0L
    private var detailSeq = 0L
    private var searchSeq = 0L

    /** Where the composer's words belong: the topic on screen, or 0. */
    internal val place: Long get() = _state.value.topicId
    internal val held: ChatHeldSend? get() = book.held

    internal fun memory(topicId: Long, general: ChatScrollMemory): ChatScrollMemory =
        if (topicId == 0L) general else memories.getOrPut(topicId) { ChatScrollMemory() }

    private fun write(change: (ChatTopicBook) -> ChatTopicBook) {
        book = change(book)
        owner?.let { store.save(it, book) }
    }

    /** Writes down where the reading stands. Called on leaving, not on every scrolled pixel. */
    internal fun keepReading(general: ChatScrollMemory) {
        val all = memories + (0L to general)
        write { b ->
            b.copy(
                anchors = b.anchors - all.keys + all.mapNotNull { (id, memory) ->
                    (memory.anchor ?: memory.missed)?.let { id to ChatScrollSave(it.messageId, it.offset) }
                },
            )
        }
    }

    // ---- what a conversation read brings ----

    internal fun onView(view: ChatView, merging: Boolean, general: ChatScrollMemory) {
        val fresh = if (merging) view.messages.filter { m -> chat.value.messages.none { it.id == m.id } } else emptyList()
        if (owner != view.conversation.id) adopt(view.conversation.id, general)
        val status = view.topics ?: return
        if (status.rev != _state.value.status?.rev) isStale = true
        if (view.queued == null && !chat.value.isSending && book.held != null) write { it.copy(held = null) }
        _state.update { s ->
            s.copy(
                status = status,
                elsewhere = if (s.topicId == 0L) 0 else s.elsewhere + fresh.count { !it.isMine && it.topicId != s.topicId },
                page = if (s.topicId == 0L) s.page else s.page.merging(s.topicId, view.messages),
            )
        }
        markSeen()
    }

    /** Takes up [conversationId]'s own book, leaving nothing of the one before on screen. */
    private fun adopt(conversationId: Long, general: ChatScrollMemory) {
        val moved = owner != null
        owner = conversationId
        book = store.load(conversationId)
        memories.clear()
        if (moved) general.anchor = null
        general.missed = null
        book.anchors.forEach { (id, at) -> memory(id, general).anchor = ChatScrollAnchor(at.messageId, at.offset) }
        openSeq++
        listSeq++
        isStale = true
        val typed = draft.value.text
        _state.value = ChatTopicsUiState(shelf = book.shelf, topicId = book.topicId, register = book.register)
        val saved = book.composer(book.topicId)
        // Words typed before the first read arrived are newer than the saved ones.
        draft.value = ChatDraft(conversationId, if (!moved && typed.isNotEmpty()) typed else saved.text)
        chat.update { it.copy(attachments = if (!moved && it.attachments.isNotEmpty()) it.attachments else saved.attachments) }
    }

    /** Reads what a conversation read said has moved. A failure stays stale, so the next poll tries again. */
    internal suspend fun catchUp() {
        if (_state.value.status == null || !isStale) return
        val mine = ++listSeq
        try {
            val topics = api.chatTopics()
            if (mine != listSeq) return
            isStale = false
            write { b -> b.copy(seen = topics.associate { it.id to (b.seen[it.id] ?: it.lastMessageId) }) }
            _state.update { it.copy(topics = topics, hasLoaded = true) }
            markSeen()
            val open = _state.value.topicId
            if (open != 0L) {
                if (topics.none { it.id == open }) show(0L) else readTopic(open, whole = _state.value.detail == null)
            }
        } catch (e: CancellationException) {
            throw e
        } catch (_: Exception) {
            if (mine == listSeq) isStale = true
        }
    }

    private fun markSeen() {
        val s = _state.value
        val newest = maxOf(s.page.messages.lastOrNull()?.id ?: 0L, s.topic?.lastMessageId ?: 0L)
        if (s.topicId != 0L && newest > (book.seen[s.topicId] ?: 0L)) write { it.copy(seen = it.seen + (s.topicId to newest)) }
        _state.update { now ->
            now.copy(unread = now.topics.filter { it.id != now.topicId && it.lastMessageId > (book.seen[it.id] ?: it.lastMessageId) }.map { it.id }.toSet())
        }
    }

    private fun put(topic: ChatTopic) {
        isStale = true
        _state.update { s ->
            s.copy(
                topics = if (s.topics.any { it.id == topic.id }) {
                    s.topics.map { if (it.id == topic.id) topic else it }
                } else {
                    s.topics + topic
                },
                detail = if (s.topicId == topic.id) topic else s.detail,
            )
        }
    }

    // ---- moving around ----

    fun openShelf(shelf: ChatShelf) {
        write { it.copy(shelf = shelf) }
        _state.update { it.copy(shelf = shelf, query = "", found = null) }
        if (shelf != ChatShelf.NONE) scope().launch { catchUp() }
    }

    fun open(topicId: Long, closesShelf: Boolean = true) {
        if (closesShelf) openShelf(ChatShelf.NONE)
        scope().launch { performOpen(topicId) }
    }

    internal suspend fun performOpen(topicId: Long) {
        show(topicId)
        if (topicId != 0L) readTopic(topicId, whole = true)
    }

    /** Puts [topicId] on screen with its own unsent words. This is looking, not switching. */
    private fun show(topicId: Long) {
        if (topicId == place) return
        openSeq++
        keepComposer()
        write { it.copy(topicId = topicId) }
        _state.update {
            it.copy(topicId = topicId, detail = null, page = ChatTopicPage(), past = null, elsewhere = 0, error = null)
        }
        val saved = book.composer(topicId)
        draft.update { it.copy(text = saved.text) }
        chat.update { it.copy(attachments = saved.attachments, attachmentError = null, error = null) }
        markSeen()
    }

    /**
     * Reads the topic again, and its newest messages too when [whole]. Only a
     * whole read takes the place of a read of its messages in flight: a poll
     * that only wants the topic must not leave one unanswered.
     */
    private suspend fun readTopic(topicId: Long, whole: Boolean) {
        val mine = if (whole) ++openSeq else openSeq
        val detail = ++detailSeq
        if (whole) _state.update { it.copy(page = it.page.copy(isLoading = true, error = null)) }
        try {
            val topic = api.chatTopic(topicId)
            if (detail == detailSeq && place == topicId) _state.update { it.copy(detail = topic) }
            if (whole) {
                if (mine != openSeq) return
                val read = api.chatTopicMessages(topicId, 0, ChatViewModel.CHAT_PAGE)
                if (mine != openSeq) return
                _state.update {
                    it.copy(
                        page = ChatTopicPage(
                            messages = it.page.reaching(read).merging(read.messages),
                            hasOlder = read.hasMore,
                            olderCursor = if (read.hasMore) read.prevCursor else 0,
                            isRead = true,
                        ).merging(topicId, chat.value.messages),
                    )
                }
            }
            markSeen()
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) {
            if (!whole) {
                if (detail == detailSeq) isStale = true
                return
            }
            if (mine != openSeq) return
            isStale = true
            _state.update { it.copy(page = it.page.copy(isLoading = false, error = ChatError.from(e))) }
        }
    }

    fun loadOlder() {
        scope().launch { performLoadOlder() }
    }

    internal suspend fun performLoadOlder(limit: Int = ChatViewModel.CHAT_PAGE): Boolean {
        if (_state.value.past != null) return readPast(after = false)
        val s = _state.value
        if (s.topicId == 0L || s.page.isLoading) return false
        if (!s.page.hasOlder) {
            readTopic(s.topicId, whole = true)
            return _state.value.page.error == null
        }
        val mine = ++openSeq
        _state.update { it.copy(page = it.page.copy(isLoading = true, error = null)) }
        return try {
            val read = api.chatTopicMessages(s.topicId, s.page.olderCursor, limit)
            if (mine != openSeq) return false
            _state.update {
                it.copy(
                    page = it.page.copy(
                        messages = it.page.messages.merging(read.messages),
                        hasOlder = read.hasMore,
                        olderCursor = if (read.hasMore) read.prevCursor else 0,
                        isLoading = false,
                    ),
                )
            }
            true
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) {
            if (mine == openSeq) _state.update { it.copy(page = it.page.copy(isLoading = false, error = ChatError.from(e))) }
            false
        }
    }

    /** Shows the messages around [messageId] in place of the newest ones, which stay held. */
    internal suspend fun performOpenPast(messageId: Long): ChatReach {
        val from = _state.value.topicId
        return try {
            val read = api.chatMessagesAt(from, messageId, after = false, ChatViewModel.REACH_PAGE)
            if (_state.value.topicId != from) return ChatReach.MISSED
            if (read.messages.none { it.id == messageId }) return ChatReach.GONE
            _state.update { it.copy(past = ChatPast(read.messages, read.hasMore)) }
            joinPast()
            ChatReach.FOUND
        } catch (e: CancellationException) {
            throw e
        } catch (e: ApiException.BadStatus) {
            // 400 is a server that does not know the question yet.
            if (e.status == 404 || e.status == 400) ChatReach.GONE else ChatReach.MISSED
        } catch (e: Exception) {
            ChatReach.MISSED
        }
    }

    fun loadNewer() {
        scope().launch { readPast(after = true) }
    }

    internal suspend fun readPast(after: Boolean): Boolean {
        val s = _state.value
        val past = s.past ?: return false
        if (past.isLoadingOlder || past.isLoadingNewer || (!after && !past.hasOlder)) return false
        fun settle(change: (ChatPast) -> ChatPast) = _state.update {
            // Left, or another stretch by now: what was read is not for it.
            if (it.topicId == s.topicId && it.past?.messages == past.messages) it.copy(past = change(past)) else it
        }
        settle { if (after) it.copy(isLoadingNewer = true, newerError = null) else it.copy(isLoadingOlder = true, olderError = null) }
        return try {
            val read = if (after) {
                api.chatMessagesAt(s.topicId, past.messages.last().id, after = true, ChatViewModel.CHAT_PAGE)
            } else if (s.topicId == 0L) {
                api.chatMessagesBefore(past.messages.first().id, ChatViewModel.CHAT_PAGE)
            } else {
                api.chatTopicMessages(s.topicId, past.messages.first().id, ChatViewModel.CHAT_PAGE)
            }
            settle {
                it.copy(
                    messages = it.messages.merging(read.messages),
                    hasOlder = if (after) it.hasOlder else read.hasMore,
                    isLoadingOlder = false,
                    isLoadingNewer = false,
                )
            }
            joinPast()
            true
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) {
            val failure = ChatError.from(e)
            settle {
                if (after) it.copy(isLoadingNewer = false, newerError = failure) else it.copy(isLoadingOlder = false, olderError = failure)
            }
            false
        }
    }

    /** Once the stretch reaches what is held of the newest messages, the two are one list again. */
    private fun joinPast() {
        val s = _state.value
        val past = s.past ?: return
        val newest = if (s.topicId == 0L) chat.value.messages else s.page.messages
        val from = newest.firstOrNull()?.id ?: return
        if (past.messages.last().id < from) return
        // A read of the past in the air was from where the list no longer starts.
        openSeq++
        val cursor = if (past.hasOlder) past.messages.first().id else 0
        if (s.topicId == 0L) {
            chat.update {
                it.copy(
                    messages = past.messages.merging(it.messages),
                    hasOlder = past.hasOlder,
                    olderCursor = cursor,
                    isLoadingOlder = false,
                    olderError = null,
                )
            }
            _state.update { it.copy(past = null) }
        } else {
            _state.update {
                it.copy(
                    past = null,
                    page = it.page.copy(
                        messages = past.messages.merging(it.page.messages),
                        hasOlder = past.hasOlder,
                        olderCursor = cursor,
                        isLoading = false,
                        error = null,
                    ),
                )
            }
        }
    }

    /** Back to the newest messages. */
    fun leavePast() {
        _state.update { it.copy(past = null) }
    }

    fun search(query: String) {
        _state.update { it.copy(query = query, found = if (query.isBlank()) null else it.found) }
        scope().launch { performSearch(query) }
    }

    internal suspend fun performSearch(query: String) {
        val mine = ++searchSeq
        if (query.isBlank()) return
        kotlinx.coroutines.delay(SEARCH_PAUSE_MILLIS)
        if (mine != searchSeq) return
        act { api.chatTopics(query).let { found -> if (mine == searchSeq) _state.update { it.copy(found = found) } } }
    }

    // ---- the composer, kept per topic ----

    /** Writes down what is being written here. */
    internal fun keepComposer() {
        if (owner == null) return
        val here = ChatComposerSave(draft.value.text, chat.value.attachments)
        // Emptying the composer ends that message: the same words later are a new one.
        write { b -> b.withComposer(place, here).let { if (here.isEmpty) it.withoutKey(sendSlot(place)).withoutKey(noteSlot(place)) else it } }
    }

    /** Changes what is being written in [topicId], on screen or not. */
    internal fun editComposer(topicId: Long, change: (ChatComposerSave) -> ChatComposerSave) {
        if (topicId == place) {
            val next = change(ChatComposerSave(draft.value.text, chat.value.attachments))
            draft.update { it.copy(text = next.text) }
            chat.update { it.copy(attachments = next.attachments) }
            keepComposer()
        } else {
            write { it.withComposer(topicId, change(it.composer(topicId))) }
        }
    }

    /** The key this send goes out under, written down before it does. Null from a server without topics. */
    internal fun sendKey(from: Long, topicId: Long, text: String, attachmentIds: List<String>): String? {
        if (_state.value.status == null) return null
        return key(sendSlot(from), said(topicId.toString(), text, attachmentIds.joinToString(",")))
    }

    internal fun sendSettled(from: Long) = write { it.withoutKey(sendSlot(from)) }

    internal fun hold(held: ChatHeldSend?) = write { it.copy(held = held) }

    internal fun merge(message: ChatMessage) {
        _state.update { s -> if (s.topicId == 0L) s else s.copy(page = s.page.merging(s.topicId, listOf(message))) }
    }

    internal fun topicsMoved() {
        isStale = true
    }

    private fun key(slot: String, said: String): String {
        val (next, key) = book.keyed(slot, said, drawKey)
        write { next }
        return key
    }

    // ---- registering ----

    /** Opens the register sheet, with what the composer holds when [lifts]; the composer keeps it until it is saved. */
    fun openRegister(lifts: Boolean = false, front: Boolean = false) {
        val kept = book.register ?: ChatTopicRegister()
        val next = if (!lifts) {
            kept
        } else {
            val text = draft.value.text
            kept.copy(
                note = listOf(kept.note, text).filter { it.isNotBlank() }.distinct().joinToString("\n"),
                attachments = (kept.attachments + chat.value.attachments).distinctBy { it.id },
                from = place,
                fromText = text,
            )
        }
        setRegister(next.copy(front = front || next.front))
        _state.update { it.copy(registerError = null) }
    }

    fun editRegister(change: (ChatTopicRegister) -> ChatTopicRegister) {
        val now = _state.value.register ?: return
        if (!_state.value.isSaving) setRegister(change(now))
    }

    private fun setRegister(register: ChatTopicRegister?) {
        write { it.copy(register = register) }
        _state.update { it.copy(register = register) }
    }

    /** Puts the sheet away without saving. The composer was never touched. */
    fun cancelRegister() {
        // A save already on its way cannot be called back: the sheet goes, and
        // comes back with the form only if that save fails.
        if (_state.value.isSaving) {
            _state.update { it.copy(register = null) }
            return
        }
        write { it.withoutKey(TOPIC_SLOT) }
        setRegister(null)
        _state.update { it.copy(registerError = null) }
    }

    fun register() {
        scope().launch { performRegister() }
    }

    internal suspend fun performRegister(): Boolean {
        val form = _state.value.register ?: return false
        if (_state.value.isSaving || form.attachments.any { it.gone }) return false
        if (form.isEmpty) {
            _state.update { it.copy(registerError = ChatTopicError.EMPTY.message) }
            return false
        }
        val ids = form.attachments.map { it.id }
        val key = key(
            TOPIC_SLOT,
            said(form.title, form.note, ids.joinToString(","), form.front.toString(), form.investigate.toString()),
        )
        _state.update { it.copy(isSaving = true, registerError = null) }
        return try {
            val topic = api.createChatTopic(form.title.trim(), form.note, ids, form.front, form.investigate, key)
            write { it.withoutKey(TOPIC_SLOT) }
            setRegister(null)
            form.from?.let { from ->
                editComposer(from) { now ->
                    now.copy(
                        text = if (now.text == form.fromText) "" else now.text,
                        attachments = now.attachments.filterNot { it.id in ids },
                    )
                }
            }
            put(topic)
            _state.update { it.copy(notice = if (form.front) "다음 순서로 등록했어요." else "주제를 등록했어요.") }
            true
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) {
            val why = ChatTopicError.from(e)
            if (why == ChatTopicError.KEY_REUSED) write { it.withoutKey(TOPIC_SLOT) }
            val gone = goneAttachments(e)
            setRegister(form.copy(attachments = form.attachments.marking(gone)))
            form.from?.let { markGone(it, gone) }
            _state.update { it.copy(registerError = why.message) }
            false
        } finally {
            _state.update { it.copy(isSaving = false) }
        }
    }

    fun attachToRegister(filename: String, bytes: ByteArray?) {
        scope().launch { performAttachToRegister(filename, bytes) }
    }

    internal suspend fun performAttachToRegister(filename: String, bytes: ByteArray?): Boolean {
        val form = _state.value.register ?: return false
        val refusal = attachmentRefusal(form.attachments, bytes)
        if (bytes == null || refusal != null) {
            _state.update { it.copy(registerError = refusal?.message) }
            return false
        }
        _state.update { it.copy(isSaving = true, registerError = null) }
        return try {
            val saved = api.uploadChatAttachment(filename, bytes)
            _state.value.register?.let { setRegister(it.copy(attachments = it.attachments + saved)) }
            true
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) {
            _state.update { it.copy(registerError = ChatAttachmentError.from(e).message) }
            false
        } finally {
            _state.update { it.copy(isSaving = false) }
        }
    }

    fun refuseRegisterAttachment(reason: ChatAttachmentError) {
        _state.update { it.copy(registerError = reason.message) }
    }

    /** Takes a file off the form only; the composer it came from may still hold it. */
    fun dropRegisterAttachment(id: String) =
        editRegister { form -> form.copy(attachments = form.attachments.filterNot { it.id == id }) }

    // ---- what a topic can be told ----

    fun addNote() {
        scope().launch { performAddNote() }
    }

    /** Leaves what the composer holds on a topic that has not started. It is not sent to the conversation. */
    internal suspend fun performAddNote(): Boolean {
        val topicId = place
        val text = draft.value.text
        val files = chat.value.attachments.map { it.id }
        if (_state.value.composes != ChatComposes.NOTE || _state.value.isActing || chat.value.isAttaching || chat.value.hasGoneAttachments) return false
        if (text.isBlank() && files.isEmpty()) return false
        val key = key(noteSlot(topicId), said(text, files.joinToString(",")))
        return act(onRefused = { if (it == ChatTopicError.KEY_REUSED) write { b -> b.withoutKey(noteSlot(topicId)) } }, place = topicId) {
            val topic = api.addChatTopicNote(topicId, text.trim(), files, key)
            write { it.withoutKey(noteSlot(topicId)) }
            editComposer(topicId) { now ->
                now.copy(
                    text = if (now.text == text) "" else now.text,
                    attachments = now.attachments.filterNot { it.id in files },
                )
            }
            put(topic)
        }
    }

    /** Starts [topicId], asking first what becomes of the topic that is active now. */
    fun requestActivate(topicId: Long) {
        val s = _state.value
        val active = s.status?.activeId ?: 0L
        if (active == topicId) return open(topicId)
        if (active == 0L) {
            scope().launch { performActivate(topicId, 0L, null) }
            return
        }
        val title = s.topics.firstOrNull { it.id == topicId }?.title.orEmpty()
        _state.update { it.copy(switching = ChatTopicSwitch(topicId, title, active, s.status?.activeTitle.orEmpty())) }
    }

    fun cancelSwitch() = _state.update { it.copy(switching = null) }

    /** [resolution] is what becomes of the active topic the question named: done, held or waiting. */
    fun switchTopic(resolution: String) {
        val asked = _state.value.switching ?: return
        _state.update { it.copy(switching = null) }
        scope().launch { performActivate(asked.topicId, asked.activeId, resolution) }
    }

    internal suspend fun performActivate(topicId: Long, expectedActiveId: Long, resolution: String?): Boolean {
        val done = act {
            val topic = api.activateChatTopic(topicId, expectedActiveId, resolution)
            put(topic)
            _state.update { it.copy(status = (it.status ?: ChatTopicStatus()).copy(activeId = topic.id, activeTitle = topic.title)) }
        }
        if (done) {
            write { it.copy(shelf = ChatShelf.NONE) }
            _state.update { it.copy(shelf = ChatShelf.NONE) }
            performOpen(topicId)
        }
        catchUp()
        return done
    }

    fun setState(topicId: Long, state: String) {
        scope().launch { performSetState(topicId, state) }
    }

    internal suspend fun performSetState(topicId: Long, state: String): Boolean = changing {
        api.setChatTopicState(topicId, state)
    }

    fun rename(topicId: Long, title: String) {
        scope().launch { changing { api.renameChatTopic(topicId, title.trim()) } }
    }

    fun dismissProposal(topicId: Long) {
        scope().launch { changing { api.dismissChatTopicProposal(topicId) } }
    }

    fun investigate(topicId: Long, question: String = "") {
        scope().launch { changing { api.investigateChatTopic(topicId, question) } }
    }

    fun linkTask(topicId: Long, taskId: String) {
        scope().launch { changing { api.linkChatTopicTask(topicId, taskId) } }
    }

    fun moveTask(fromTopicId: Long, toTopicId: Long, taskId: String) {
        scope().launch { performMoveTask(fromTopicId, toTopicId, taskId) }
    }

    /** One request, so the link is in one topic or the other whatever fails. */
    internal suspend fun performMoveTask(fromTopicId: Long, toTopicId: Long, taskId: String): Boolean {
        val done = act {
            put(api.linkChatTopicTask(toTopicId, taskId, fromTopicId))
            fun ChatTopic.without() = if (id == fromTopicId) copy(tasks = tasks.filterNot { it.taskId == taskId }) else this
            _state.update { s -> s.copy(topics = s.topics.map { it.without() }, detail = s.detail?.without()) }
        }
        catchUp()
        return done
    }

    fun unlinkTask(topicId: Long, taskId: String) {
        scope().launch {
            changing {
                api.unlinkChatTopicTask(topicId, taskId)
                api.chatTopic(topicId)
            }
        }
    }

    private suspend fun changing(call: suspend () -> ChatTopic): Boolean {
        val done = act { put(call()) }
        catchUp()
        return done
    }

    fun move(topicId: Long, by: Int) {
        scope().launch { performMove(topicId, by) }
    }

    /** Moves a waiting topic [by] places. The server takes the whole order, so a stale one is refused. */
    internal suspend fun performMove(topicId: Long, by: Int): Boolean {
        val ids = _state.value.waiting.map { it.id }.toMutableList()
        val from = ids.indexOf(topicId)
        val to = (from + by).coerceIn(0, maxOf(0, ids.size - 1))
        if (from < 0 || to == from) return false
        ids.add(to, ids.removeAt(from))
        val before = _state.value.topics
        val moved = ids.mapNotNull { id -> before.firstOrNull { it.id == id } }.iterator()
        _state.update { s -> s.copy(topics = before.map { if (it.state == ChatTopic.WAITING) moved.next() else it }) }
        val done = act(onRefused = { _state.update { it.copy(topics = before) } }) { api.orderChatTopics(ids) }
        isStale = true
        catchUp()
        return done
    }

    fun dismissNotice() = _state.update { it.copy(notice = null, error = null) }

    /** Marks what the server no longer has among the files held in [place]. Everything else there stays. */
    internal fun markGone(place: Long, gone: Set<String>) {
        if (gone.isNotEmpty()) editComposer(place) { it.copy(attachments = it.attachments.marking(gone)) }
    }

    /** One topic action at a time. A refusal that says the topics moved reads them again. */
    private suspend fun act(onRefused: (ChatTopicError) -> Unit = {}, place: Long? = null, call: suspend () -> Unit): Boolean {
        _state.update { it.copy(isActing = true, error = null, notice = null) }
        return try {
            call()
            true
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) {
            val why = ChatTopicError.from(e)
            onRefused(why)
            if (place != null) markGone(place, goneAttachments(e))
            if (why.rereadsTopics || why.isUncertain) isStale = true
            _state.update { it.copy(error = why) }
            false
        } finally {
            _state.update { it.copy(isActing = false) }
        }
    }

    private companion object {
        const val TOPIC_SLOT = "topic"
        const val SEARCH_PAUSE_MILLIS = 300L
        fun sendSlot(place: Long) = "send:$place"
        fun noteSlot(place: Long) = "note:$place"
        fun said(vararg parts: String) = parts.joinToString("\u0000")
    }
}

/** What is held that [newest] joins up with; the rest would be shown over a hole. */
private fun ChatTopicPage.reaching(newest: ChatMessagePage): List<ChatMessage> {
    val from = newest.messages.firstOrNull()?.id ?: return messages
    return if (newest.hasMore && (messages.lastOrNull()?.id ?: from) < from) emptyList() else messages
}

/**
 * This page with what the conversation's reads brought for the same topic.
 * Older messages than the page reaches are left for it to page back to: taking
 * them would leave a hole nobody could see.
 */
internal fun ChatTopicPage.merging(topicId: Long, newer: List<ChatMessage>): ChatTopicPage {
    if (!isRead) return this
    val from = if (hasOlder || isLoading) messages.firstOrNull()?.id ?: Long.MAX_VALUE else 0L
    val mine = newer.filter { it.topicId == topicId && it.id >= from }
    return if (mine.isEmpty()) this else copy(messages = messages.merging(mine))
}

/** Why [bytes] cannot join [held], before uploading them; null when they can. */
internal fun attachmentRefusal(held: List<ChatAttachment>, bytes: ByteArray?): ChatAttachmentError? = when {
    bytes == null -> ChatAttachmentError.UNREADABLE
    held.size >= CHAT_MAX_ATTACHMENTS_PER_MESSAGE -> ChatAttachmentError.TOO_MANY
    bytes.size > CHAT_MAX_ATTACHMENT_BYTES -> ChatAttachmentError.TOO_LARGE
    held.sumOf { it.bytes } + bytes.size > CHAT_MAX_MESSAGE_ATTACHMENT_BYTES -> ChatAttachmentError.TOO_LARGE_TOGETHER
    else -> null
}
