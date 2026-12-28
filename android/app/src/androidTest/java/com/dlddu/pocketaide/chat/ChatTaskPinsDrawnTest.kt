package com.dlddu.pocketaide.chat

import androidx.compose.foundation.layout.height
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.unit.dp
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import org.junit.Assert.assertEquals
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith

// 화면이 고정으로 그린 줄이 진단에 그대로 닿는지, 그리고 실제 기기 설정에서
// 읽고 쓴 값이 기록에 남는지 본다.
@RunWith(AndroidJUnit4::class)
class ChatTaskPinsDrawnTest {
    @get:Rule
    val compose = createComposeRule()

    private val tasks = (1..30).map {
        ChatTask(id = "t$it", title = "작업 $it", status = if (it == 2) ChatTaskStatus.COMPLETED else ChatTaskStatus.RUNNING)
    }

    // 접힌 창 아래의 줄은 가려졌을 뿐 고정을 잃지 않았다.
    @Test
    fun thePanelReportsTheMarkedRowsWhetherOrNotTheyAreScrolledTo() {
        var filter by mutableStateOf(ChatTaskFilter())
        var state by mutableStateOf(
            ChatTasksUiState("cx1", tasks, hasLoaded = true, pinned = tasks.take(20).map { it.id }.toSet()),
        )
        val drawn = mutableListOf<Set<String>>()
        compose.setContent {
            ChatTaskPanel(
                state = state,
                filter = filter,
                onFilterChange = {},
                onSelect = {},
                onTogglePin = {},
                listState = rememberLazyListState(),
                modifier = Modifier.height(300.dp),
                onPinsDrawn = { _, _, marked -> drawn += marked },
            )
        }
        compose.waitForIdle()
        assertEquals(state.pinned, drawn.last())

        filter = ChatTaskFilter(hideFinished = true)
        compose.waitForIdle()
        assertEquals("가려진 줄은 그려지지 않았다", state.pinned - "t2", drawn.last())

        state = state.copy(pinned = setOf("t1"))
        compose.waitForIdle()
        assertEquals(setOf("t1"), drawn.last())
    }

    @Test
    fun theDeviceSettingsAreReadBackAsTheyWereWritten() {
        val context = InstrumentationRegistry.getInstrumentation().targetContext
        val prefs = context.getSharedPreferences(SharedPreferencesChatTaskPinStore.PREFS_NAME, 0)
        val kept = prefs.getString(SharedPreferencesChatTaskPinStore.PINS_KEY, null)
        try {
            prefs.edit().remove(SharedPreferencesChatTaskPinStore.PINS_KEY).commit()
            val store = SharedPreferencesChatTaskPinStore(context)
            assertEquals("missing", store.inspect().problem)
            store.save("cx1", setOf("t1", "t2"))
            assertEquals(setOf("t1", "t2"), SharedPreferencesChatTaskPinStore(context).inspect().book.pins("cx1"))
            prefs.edit().putString(SharedPreferencesChatTaskPinStore.PINS_KEY, "{").commit()
            assertEquals("unreadable", store.inspect().problem)
        } finally {
            prefs.edit().putString(SharedPreferencesChatTaskPinStore.PINS_KEY, kept).commit()
        }
    }
}
