package com.dlddu.pocketaide.chat

import android.content.ClipData
import android.content.ClipDescription
import android.content.ClipboardManager
import android.graphics.Bitmap
import android.graphics.Color
import android.net.Uri
import android.view.View
import android.view.inputmethod.EditorInfo
import android.view.inputmethod.InputConnection
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.mutableStateOf
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.platform.LocalTextToolbar
import androidx.compose.ui.platform.LocalView
import androidx.compose.ui.platform.TextToolbar
import androidx.compose.ui.platform.TextToolbarStatus
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.semantics.SemanticsActions
import androidx.compose.ui.test.assertTextContains
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.longClick
import androidx.compose.ui.test.onNodeWithTag
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performSemanticsAction
import androidx.compose.ui.test.performTextInput
import androidx.compose.ui.test.performTouchInput
import androidx.compose.ui.text.TextStyle
import androidx.core.content.FileProvider
import androidx.core.view.inputmethod.EditorInfoCompat
import androidx.core.view.inputmethod.InputConnectionCompat
import androidx.core.view.inputmethod.InputContentInfoCompat
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import java.io.ByteArrayOutputStream
import java.io.File
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith

// 입력칸이 붙여 넣은 것을 사진과 글로 가르는지, 그리고 붙여 넣기 전에는 클립보드
// 내용을 읽지 않는지를 실제 시스템 클립보드로 본다(PRD-AI채팅 AC1). 합성 사진만 쓴다.
@RunWith(AndroidJUnit4::class)
class ChatComposerPasteTest {
    @get:Rule
    val compose = createComposeRule()

    private val instrumentation = InstrumentationRegistry.getInstrumentation()
    private val context = instrumentation.targetContext
    private val draft = mutableStateOf("")
    private val pasted = mutableListOf<List<PastedPhotoReader>>()
    private val refused = mutableListOf<ChatAttachmentError>()
    private var clipReads = 0
    private var pasteItem: (() -> Unit)? = null
    private var menuShown = false
    private lateinit var view: View

    private val toolbar = object : TextToolbar {
        override var status = TextToolbarStatus.Hidden

        override fun showMenu(
            rect: Rect,
            onCopyRequested: (() -> Unit)?,
            onPasteRequested: (() -> Unit)?,
            onCutRequested: (() -> Unit)?,
            onSelectAllRequested: (() -> Unit)?,
        ) {
            status = TextToolbarStatus.Shown
            menuShown = true
            pasteItem = onPasteRequested
        }

        override fun hide() {
            status = TextToolbarStatus.Hidden
        }
    }

    private fun start(text: String = "") {
        draft.value = text
        compose.setContent {
            view = LocalView.current
            CompositionLocalProvider(LocalTextToolbar provides toolbar) {
                ChatComposerField(
                    draft = draft.value,
                    onDraftChange = { draft.value = it },
                    onPastePhotos = { pasted += it },
                    onPasteRefused = { refused += it },
                    placeholder = "",
                    textStyle = TextStyle.Default,
                    textColor = androidx.compose.ui.graphics.Color.Black,
                    placeholderColor = androidx.compose.ui.graphics.Color.Gray,
                    maxLines = 5,
                    keyboardOptions = KeyboardOptions.Default,
                    modifier = Modifier.fillMaxWidth().testTag(FIELD),
                    readClip = {
                        clipReads += 1
                        it.primaryClip
                    },
                )
            }
        }
        compose.onNodeWithTag(FIELD).performClick()
        compose.waitForIdle()
    }

    private fun photo(color: Int = Color.RED): ByteArray {
        val bitmap = Bitmap.createBitmap(48, 32, Bitmap.Config.ARGB_8888).apply { eraseColor(color) }
        return ByteArrayOutputStream().also { bitmap.compress(Bitmap.CompressFormat.PNG, 100, it) }.toByteArray()
    }

    private fun shared(name: String, bytes: ByteArray): Pair<Uri, File> {
        val file = File(File(context.cacheDir, "chat-captures").apply { mkdirs() }, name).apply { writeBytes(bytes) }
        return FileProvider.getUriForFile(context, context.packageName + ".fileprovider", file) to file
    }

    private fun copy(clip: ClipData) = instrumentation.runOnMainSync {
        context.getSystemService(ClipboardManager::class.java).setPrimaryClip(clip)
    }

    private fun copyUri(uri: Uri) = copy(ClipData.newUri(context.contentResolver, "copied", uri))

    private fun paste() {
        compose.onNodeWithTag(FIELD).performSemanticsAction(SemanticsActions.PasteText)
        compose.waitForIdle()
    }

    private fun bytesOf(reader: PastedPhotoReader): ByteArray? = runBlocking { reader() }.bytes

    @Test
    fun theMenuOffersPasteForAPhotoWithoutReadingItAndPastingReadsItOnce() {
        val original = photo()
        copyUri(shared("menu.png", original).first)
        start("쓰던 글")

        compose.onNodeWithTag(FIELD).performTouchInput { longClick() }
        compose.waitUntil(TIMEOUT_MS) { menuShown }
        assertEquals("opening the menu must not read the clipboard", 0, clipReads)

        compose.runOnIdle { requireNotNull(pasteItem) { "a copied photo must offer paste" }.invoke() }
        compose.waitForIdle()

        assertEquals(1, clipReads)
        assertEquals(1, pasted.size)
        assertArrayEquals(original, bytesOf(pasted.single().single()))
        assertEquals("쓰던 글", draft.value)
        assertTrue(refused.isEmpty())
    }

    @Test
    fun typingAndFocusNeverReadTheClipboard() {
        copyUri(shared("idle.png", photo()).first)
        start()
        compose.onNodeWithTag(FIELD).performTextInput("안녕")
        compose.waitForIdle()

        assertEquals("안녕", draft.value)
        assertEquals(0, clipReads)
        assertTrue(pasted.isEmpty())
    }

    @Test
    fun copiedTextIsStillPastedAsText() {
        copy(ClipData.newPlainText("", "둘째 줄\n셋째"))
        start("첫 줄 ")
        paste()

        assertEquals("첫 줄 둘째 줄\n셋째", draft.value)
        assertTrue(pasted.isEmpty())
        assertTrue(refused.isEmpty())
    }

    @Test
    fun aClipWithTextAndAPhotoGivesBoth() {
        val original = photo()
        val uri = shared("both.png", original).first
        copy(
            ClipData(ClipDescription("", arrayOf("text/plain", "image/png")), ClipData.Item("설명")).apply {
                addItem(ClipData.Item(uri))
                addItem(ClipData.Item(uri))
            },
        )
        start()
        paste()

        assertEquals("설명", draft.value)
        assertArrayEquals(original, bytesOf(pasted.single().single()))
    }

    @Test
    fun aPhotoThatCanNoLongerBeReadComesBackUnreadable() {
        val (uri, file) = shared("gone.png", photo())
        copyUri(uri)
        start("남을 글")
        file.delete()
        paste()

        assertNull(bytesOf(pasted.single().single()))
        assertEquals("남을 글", draft.value)
    }

    @Test
    fun aCopiedDocumentIsRefusedWithAReason() {
        copyUri(shared("contract.pdf", "%PDF-1.4\n".toByteArray()).first)
        start("남을 글")
        paste()

        assertEquals(listOf(ChatAttachmentError.PASTE_NOT_A_PHOTO), refused)
        assertTrue(pasted.isEmpty())
        assertEquals("남을 글", draft.value)
    }

    // 키보드의 클립보드 줄에서 누른 사진은 시스템 메뉴가 아니라 이 길로 온다.
    @Test
    fun aPhotoPastedFromTheKeyboardIsAttachedWithoutTouchingTheClipboard() {
        val original = photo(Color.BLUE)
        val uri = shared("keyboard.png", original).first
        start("쓰던 글")

        val info = EditorInfo()
        var connection: InputConnection? = null
        compose.waitUntil(TIMEOUT_MS) {
            instrumentation.runOnMainSync { connection = view.onCreateInputConnection(info) }
            connection != null
        }
        assertTrue(EditorInfoCompat.getContentMimeTypes(info).contains("image/*"))
        var taken = false
        instrumentation.runOnMainSync {
            taken = InputConnectionCompat.commitContent(
                connection!!,
                info,
                InputContentInfoCompat(uri, ClipDescription("", arrayOf("image/png")), null),
                0,
                null,
            )
        }
        compose.waitForIdle()

        assertTrue(taken)
        assertArrayEquals(original, bytesOf(pasted.single().single()))
        assertEquals("쓰던 글", draft.value)
        assertEquals(0, clipReads)
    }

    @Test
    fun aDraftClearedOutsideEmptiesTheFieldAndTypingGoesOn() {
        start("보낼 말")
        compose.runOnIdle { draft.value = "" }
        compose.waitForIdle()
        compose.onNodeWithTag(FIELD).performTextInput("다음 말")
        compose.waitForIdle()

        compose.onNodeWithTag(FIELD).assertTextContains("다음 말")
        assertEquals("다음 말", draft.value)
    }

    @Test
    fun aLateEchoOfTheFieldsOwnTextDoesNotUndoWhatWasTypedSince() {
        val sync = ComposerDraftSync("")
        val reported = mutableListOf<String>()
        sync.field.edit { append("ㅎ") }
        sync.typed("ㅎ", reported::add)
        sync.field.edit { replace(0, length, "하") }
        sync.typed("하", reported::add)

        sync.told("ㅎ")
        assertEquals("하", sync.field.text.toString())
        sync.told("하")
        sync.told("")
        assertEquals("", sync.field.text.toString())
        assertEquals(listOf("ㅎ", "하"), reported)
    }

    private companion object {
        const val FIELD = "field"
        const val TIMEOUT_MS = 10_000L
    }
}
