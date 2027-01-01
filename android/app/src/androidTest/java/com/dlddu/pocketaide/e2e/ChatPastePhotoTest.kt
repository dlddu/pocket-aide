package com.dlddu.pocketaide.e2e

import android.content.ClipData
import android.content.ClipboardManager
import android.graphics.Bitmap
import android.graphics.Color
import androidx.compose.ui.semantics.SemanticsProperties
import androidx.compose.ui.semantics.getOrNull
import androidx.compose.ui.test.longClick
import androidx.compose.ui.test.performTouchInput
import androidx.core.content.FileProvider
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import androidx.test.uiautomator.By
import androidx.test.uiautomator.UiDevice
import androidx.test.uiautomator.Until
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith
import java.io.File

// 시스템 메뉴의 「붙여넣기」를 실제로 눌러 사진이 실 백엔드에 올라가는지 본다. 전송은
// 하지 않는다 — CI 의 세션 플랫폼 스텁에는 채팅 세션과 첨부 전달 경로가 없다.
@RunWith(AndroidJUnit4::class)
class ChatPastePhotoTest : E2eTest() {
    private val instrumentation = InstrumentationRegistry.getInstrumentation()
    private val device = UiDevice.getInstance(instrumentation)

    @Test
    fun aCopiedPhotoIsPastedOnceShownAndRemovable() {
        val scenario = launchSignedIn()
        compose.openTab("Chat")
        compose.type(FIELD, WORDS)
        val name = copyPhoto()

        pasteFromTheSystemMenu()
        compose.waitUntil(20_000) { chips().isNotEmpty() || compose.exists(ERROR) }
        assertEquals("the paste should not be refused: ${compose.textsUnder(ERROR)}", false, compose.exists(ERROR))
        assertEquals("one paste attaches one photo", 1, chips().size)
        assertTrue("the chip names the copied photo", compose.anyTextContains("$name · PNG"))
        assertEquals("the words stay as they were", WORDS, fieldText())

        compose.tap(chips().single())
        compose.waitUntil(15_000) { chips().isEmpty() }
        assertEquals(WORDS, fieldText())
        scenario.close()
    }

    private fun chips(): List<String> = compose.tagsUnder("chat.composer.attachments").filter { it.startsWith(CHIP) }

    private fun fieldText(): String? =
        compose.node(FIELD).fetchSemanticsNode().config.getOrNull(SemanticsProperties.EditableText)?.text

    private fun copyPhoto(): String {
        val context = instrumentation.targetContext
        val file = File(File(context.cacheDir, "chat-captures").apply { mkdirs() }, "copied-${E2e.uniqueToken()}.png")
        val bitmap = Bitmap.createBitmap(64, 48, Bitmap.Config.ARGB_8888).apply { eraseColor(Color.GREEN) }
        file.outputStream().use { bitmap.compress(Bitmap.CompressFormat.PNG, 100, it) }
        val uri = FileProvider.getUriForFile(context, context.packageName + ".fileprovider", file)
        instrumentation.runOnMainSync {
            context.getSystemService(ClipboardManager::class.java)
                .setPrimaryClip(ClipData.newUri(context.contentResolver, "photo", uri))
        }
        return file.name
    }

    private fun pasteFromTheSystemMenu() {
        val label = instrumentation.targetContext.getString(android.R.string.paste)
        compose.node(FIELD).performTouchInput { longClick() }
        val item = device.wait(Until.findObject(By.text(label)), 10_000)
        assertNotNull("the system menu should offer '$label' for a copied photo", item)
        item.click()
    }

    private companion object {
        const val FIELD = "chat.composer.field"
        const val ERROR = "chat.composer.attachment.error"
        const val CHIP = "chat.composer.attachment."
        const val WORDS = "keep these words"
    }
}
