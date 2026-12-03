package com.dlddu.pocketaide.chat

import android.content.ClipData
import android.content.ClipboardManager
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.platform.LocalTextToolbar
import androidx.compose.ui.platform.TextToolbar
import androidx.compose.ui.platform.TextToolbarStatus
import androidx.compose.ui.test.DeviceConfigurationOverride
import androidx.compose.ui.test.ExperimentalTestApi
import androidx.compose.ui.test.ForcedSize
import androidx.compose.ui.test.assertTextEquals
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.longClick
import androidx.compose.ui.test.onNodeWithTag
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performScrollTo
import androidx.compose.ui.test.performTextInput
import androidx.compose.ui.test.performTouchInput
import androidx.compose.ui.unit.DpSize
import androidx.compose.ui.unit.dp
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith

// 작업 상세의 **기록된 본문에서 일부만 집어 복사할 수 있는지**를 관찰한다.
//
// 이 시험이 있는 이유는 조사 결과다: 이 판의 표시 텍스트는 전부 `Text` 였고
// Compose 는 `SelectionContainer` 밖의 `Text` 에 선택을 주지 않으므로, 길게
// 눌러도 아무 일이 없었다. 범위를 집을 수 있던 자리는 편집 가능한 요청
// 입력칸 하나뿐이었다. 「제목 복사」(#446) 같은 전체 복사 버튼은 다른 제안이다
// — 긴 답 가운데 한 문장만 떠서 요청 칸에 옮기는 일을 해 주지 않는다.
//
// 그래서 세 가지를 가른다.
//
//  (1) **양성** — 기록된 본문을 길게 누르면 선택이 서고 복사가 제시되며,
//      시스템 클립보드에 들어가는 것이 그 본문의 **일부**다(전체가 아니다).
//      기본 상세(제목·무엇을 · 왜·완료 기준)와 펼친 두 섹션(검토 자료·
//      주고받은 내용)을 모두 본다.
//  (2) **음성** — 라벨·출처·미기록 문구 같은 **이 판 자신의 말**에는 선택이
//      서지 않는다. 사람이 그것을 복사해 원장이 말한 것처럼 쓰는 일이 없어야
//      한다.
//  (3) **회귀** — 선택을 들인 뒤에도 선택지 칩 탭·산출물 줄 탭·섹션 펼침·
//      요청 입력칸·스크롤이 그대로 동작한다.
//
// 판정 경로를 둘로 나눈 이유: 선택 **툴바**는 플로팅 창이라 계측이 노드로 볼
// 수 없어 가짜 `TextToolbar` 로 받아 적고, **복사된 글자**는 Compose 가 어느
// 클립보드 API 를 거치든 결국 닿는 **안드로이드 시스템 클립보드**에서 읽는다
// (`ChatTaskTitleCopyTest` 와 같은 방식). 가짜 클립보드를 끼우면 Compose 판이
// 새 API 로 옮겨간 뒤 조용히 아무것도 보지 못한 채 통과할 수 있다.
//
// 핸들을 끌어 범위를 **넓히는** 동작은 플로팅 핸들을 좌표로 집어야 해서 이
// 계측의 판정 범위 밖이다 — 실기기 확인의 몫이고, PR 본문에 그렇게 적는다.
@OptIn(ExperimentalTestApi::class)
@RunWith(AndroidJUnit4::class)
class ChatTaskDetailSelectionTest {
    @get:Rule
    val compose = createComposeRule()

    /**
     * 선택 툴바를 받아 적는 가짜. 「떴는지」와 「복사가 제시됐는지」를 본다.
     *
     * 두 오버로드를 **둘 다** 덮는다. 여섯 인자짜리는 기본 구현이 다섯 인자짜리로
     * 넘기지만(`RecordingTextToolbar` 의 주석), 그 기본 구현에 기대면 Compose 판이
     * 바뀌는 날 이 가짜가 조용히 아무것도 보지 못한다.
     */
    private class RecordingToolbar : TextToolbar {
        private var shown = false
        override val status: TextToolbarStatus
            get() = if (shown) TextToolbarStatus.Shown else TextToolbarStatus.Hidden

        var copy: (() -> Unit)? = null
            private set

        override fun showMenu(
            rect: Rect,
            onCopyRequested: (() -> Unit)?,
            onPasteRequested: (() -> Unit)?,
            onCutRequested: (() -> Unit)?,
            onSelectAllRequested: (() -> Unit)?,
        ) {
            shown = true
            copy = onCopyRequested
        }

        override fun showMenu(
            rect: Rect,
            onCopyRequested: (() -> Unit)?,
            onPasteRequested: (() -> Unit)?,
            onCutRequested: (() -> Unit)?,
            onSelectAllRequested: (() -> Unit)?,
            onAutofillRequested: (() -> Unit)?,
        ) {
            shown = true
            copy = onCopyRequested
        }

        override fun hide() {
            shown = false
            copy = null
        }
    }

    // 시험마다 새로 만들어진다(JUnit 이 시험당 인스턴스를 새로 둔다). 한 화면에서
    // 선택을 세운 뒤 다음 노드를 보려고 `hide()` 로 되돌리면, 선택이 아직 살아
    // 있는 동안 선택 관리자가 툴바를 **다시** 올린다 — 그래서 음성 판정은 한
    // 화면에 하나씩만 담는다.
    private val toolbar = RecordingToolbar()

    private var picked: ChatTaskChoice? = null
    private var opened: ChatTaskArtifact? = null

    // 본문은 **여러 낱말로 길게** 둔다. 한 낱말짜리 본문에서는 「일부」와
    // 「전체」가 같아져 (1)의 판정이 공허해진다.
    private val title = "작업 상세 본문에서 원하는 범위만 골라 복사할 수 있게 한다"
    private val description = "사람이 세션의 답 가운데 한 문장만 떠서 다른 곳에 옮길 수 있어야 한다"
    private val criteria = "긴 본문 가운데 일부를 길게 눌러 고르고 그 부분만 클립보드에 담을 수 있다"
    private val response = "요청한 대로 작업 상세의 본문 선택을 넣었고 라벨과 출처 줄은 선택에서 뺐습니다"
    private val instruction = "작업 상세의 기록된 본문에만 선택을 주고 판의 제 말에는 주지 말 것"
    private val sentRequest = "작업 상세에서 본문 일부를 골라 복사할 수 있게 해 주세요"
    private val explanation = "본문마다 선택 범위를 따로 둬서 한 본문의 범위가 다음 본문으로 넘어가지 않습니다"
    private val question = "라벨과 출처 줄도 선택할 수 있게 할까요 아니면 본문만 둘까요"
    private val decision = "선택은 기록된 본문에만 주고 판이 쓴 말에는 주지 않는다"
    private val alternative = "본문마다 선택 그릇을 따로 둔다"
    private val pros = "사람이 필요한 부분만 정확히 가져갈 수 있다"
    private val openQuestion = "어느 본문까지 선택을 넓힐까요"

    private val task = ChatTask(
        id = "t-sel",
        title = title,
        status = ChatTaskStatus.REVIEW,
        description = description,
        completionCriteria = criteria,
        turnsTotal = 1,
        choices = listOf(ChatTaskChoice("본문만 둔다", "본문만 선택되게 해 주세요")),
        choiceTurnId = 7,
        choiceTurn = ChatTaskChoiceTurn(
            request = sentRequest,
            explanation = explanation,
            question = question,
        ),
    )

    private val materials = ChatTaskMaterials(
        taskId = "t-sel",
        sessionId = "worker-1",
        artifacts = listOf(
            ChatTaskArtifact(
                ref = "https://github.com/dlddu/pocket-aide/pull/460",
                url = "https://github.com/dlddu/pocket-aide/pull/460",
                repo = "dlddu/pocket-aide",
                number = 460,
                turnId = 7,
            ),
        ),
        tradeoffs = listOf(
            ChatTaskTradeoff(
                alternative = alternative,
                pros = listOf(pros),
                cons = emptyList(),
                turnId = 7,
                source = "response",
            ),
        ),
        decisions = listOf(ChatTaskDecision(text = decision, turnId = 7, source = "explanation")),
        open = listOf(
            ChatTaskOpenPoint(
                turnId = 7,
                question = openQuestion,
                choices = listOf(ChatTaskChoice("본문만", "본문만 둬 주세요")),
            ),
        ),
        tradeoffsRecorded = true,
        decisionsRecorded = true,
        foldedThrough = 7,
    )

    private val turn = ChatTaskTurn(
        id = 7,
        request = sentRequest,
        instruction = instruction,
        response = response,
        explanation = explanation,
        question = question,
        requestedAt = "2026-12-03T09:00:00Z",
        endedAt = "2026-12-03T09:20:00Z",
    )

    /**
     * 실제 상세 창. 세로를 넉넉히 둬서 레이아웃 탓에 판정이 깨지지 않게 한다
     * (`ChatTaskMaterialsRenderTest` 와 같은 방식).
     */
    private fun start(turnsOpenAtFirst: Boolean = true) {
        compose.setContent {
            CompositionLocalProvider(LocalTextToolbar provides toolbar) {
                DeviceConfigurationOverride(DeviceConfigurationOverride.ForcedSize(DpSize(900.dp, 4800.dp))) {
                    var draft by remember { mutableStateOf("") }
                    var turnsOpen by remember { mutableStateOf(turnsOpenAtFirst) }
                    ChatTaskDetailPane(
                        task = task,
                        draft = draft,
                        onDraftChange = { draft = it },
                        onChoicePicked = { picked = it },
                        request = ChatTaskRequestUiState(),
                        onStore = {},
                        turns = ChatTaskTurnsUiState(
                            taskId = task.id,
                            turns = listOf(turn),
                            hasLoaded = true,
                        ),
                        turnsOpen = turnsOpen,
                        onToggleTurns = { turnsOpen = !turnsOpen },
                        onLoadTurns = {},
                        onRetryTurns = {},
                        onLoadMoreTurns = {},
                        materials = ChatTaskMaterialsUiState(
                            taskId = task.id,
                            materials = materials,
                            hasLoaded = true,
                        ),
                        onLoadMaterials = {},
                        onRetryMaterials = {},
                        onOpenArtifact = { opened = it },
                        onBack = {},
                    )
                }
            }
        }
        compose.waitForIdle()
    }

    /**
     * 한 본문을 길게 눌러 고른 뒤 복사해, 시스템 클립보드에 담긴 것을 돌려준다.
     *
     * 누르는 자리는 본문 **첫 줄의 왼쪽 안쪽**이다. 세로 한가운데는 본문이 두
     * 줄로 접힐 때 줄 사이 여백에 떨어질 수 있고, 맨 앞 글자는 글머리를 집어
     * 「본문 가운데 일부」가 아니게 된다.
     *
     * [inScroll] 이 false 면 스크롤하지 않는다. 상세의 **머리는 스크롤 영역 밖**에
     * 고정돼 있어(제목·상태·작업 id 는 `DetailHeader`, 스크롤은 그 아래 `Column`
     * 의 것) 그 노드에는 스크롤 조상이 없고, `performScrollTo` 가 그대로
     * 「Scroll SemanticsAction 을 가진 부모가 없다」로 실패한다.
     */
    private fun selectAndCopy(tag: String, inScroll: Boolean = true): String {
        emptyClipboard()
        compose.runOnUiThread { toolbar.hide() }
        val node = compose.onNodeWithTag(tag)
        if (inScroll) node.performScrollTo()
        val size = node.fetchSemanticsNode().size
        node.performTouchInput { longClick(Offset(size.width * 0.2f, size.height * 0.3f)) }
        compose.waitForIdle()

        assertEquals("$tag: 길게 눌러도 선택 툴바가 서지 않았다", TextToolbarStatus.Shown, toolbar.status)
        val copy = toolbar.copy
        assertNotNull("$tag: 선택은 섰지만 복사가 제시되지 않았다", copy)
        compose.runOnUiThread { copy!!() }
        compose.waitForIdle()

        val copied = clipboardText()
        assertNotNull("$tag: 복사를 눌렀는데 클립보드를 읽지 못했다", copied)
        return copied!!
    }

    /** 고른 것이 그 본문의 **일부**임을 본다 — 전체 복사와 다른 제안이라는 것. */
    private fun assertPartOf(body: String, copied: String, what: String) {
        assertTrue("$what: 복사를 눌렀는데 클립보드가 비었다", copied.isNotEmpty())
        assertTrue("$what: 고른 것이 본문에 없는 글자다 — `$copied`", body.contains(copied))
        assertTrue("$what: 본문 전체가 들어왔다 — 부분 선택이 아니다", copied.length < body.length)
    }

    // (1) 기본 상세 — 제목·무엇을 · 왜·완료 기준.
    @Test
    fun theBasicDetailBodiesGiveUpAPieceOfThemselves() {
        start()

        // 제목은 고정된 머리에 있어 스크롤 대상이 아니다.
        assertPartOf(title, selectAndCopy("chat.tasks.detail.title", inScroll = false), "제목")
        assertPartOf(description, selectAndCopy("chat.tasks.detail.description"), "무엇을 · 왜")
        assertPartOf(criteria, selectAndCopy("chat.tasks.detail.criteria"), "완료 기준")
    }

    // (1) 펼친 「주고받은 내용」 — 보낸 요청·지시·세션의 답 원문·설명·질문.
    // 이 다섯이 이 판에서 가장 길고 가장 인용되는 본문이다.
    @Test
    fun everyPartOfAnExchangeGivesUpAPieceOfItself() {
        start(turnsOpenAtFirst = true)

        val id = turn.id
        assertPartOf(sentRequest, selectAndCopy("chat.tasks.detail.turn.$id.request"), "턴 보낸 요청")
        assertPartOf(instruction, selectAndCopy("chat.tasks.detail.turn.$id.instruction"), "턴 지시")
        assertPartOf(response, selectAndCopy("chat.tasks.detail.turn.$id.response"), "턴 세션의 답(원문)")
        assertPartOf(explanation, selectAndCopy("chat.tasks.detail.turn.$id.explanation"), "턴 설명")
        assertPartOf(question, selectAndCopy("chat.tasks.detail.turn.$id.question"), "턴 질문")
    }

    // (1) 펼친 「검토 자료」 — 결정 본문·대안과 그 근거·아직 묻고 있는 질문.
    // 선택지를 올린 턴의 세 줄도 같은 `TurnPart` 로 그려지므로 함께 본다.
    @Test
    fun theReviewMaterialBodiesGiveUpAPieceOfThemselves() {
        start()

        assertPartOf(decision, selectAndCopy("chat.tasks.detail.materials.decision.0.text"), "결정 본문")
        assertPartOf(
            alternative,
            selectAndCopy("chat.tasks.detail.materials.tradeoff.0.alternative"),
            "대안 이름",
        )
        assertPartOf(pros, selectAndCopy("chat.tasks.detail.materials.tradeoff.0.pros.0"), "대안의 장점")
        assertPartOf(
            openQuestion,
            selectAndCopy("chat.tasks.detail.materials.open.0.question"),
            "아직 묻고 있는 질문",
        )
        assertPartOf(question, selectAndCopy("chat.tasks.detail.choiceTurn.question"), "선택지를 올린 턴의 질문")
    }

    // (2) 음성 — 판 자신의 말에는 선택이 서지 않는다. 출처 줄은 「턴 7」이라는
    // 이 판의 표기이고, 미기록 문구는 원장이 비었다는 판의 말이다.
    //
    // 넷을 한 화면에서 잇따라 보지 않고 **시험마다 하나씩** 본다. 한 화면 안에서
    // 이어 보면 앞서 세운 선택이 살아 있는 동안 선택 관리자가 툴바를 다시 올려
    // 판정이 섞인다. 화면은 시험당 한 번만 띄울 수 있으므로(`setContent`) 시험을
    // 넷으로 나눈다.
    //
    // 판정하는 것은 **판의 말이 복사되지 않는다**이고, 「툴바가 서지 않는다」가
    // 아니다. 둘은 같지 않다 — 기록된 본문 바로 아래 4dp(`Spacing.xs`) 간격으로
    // 붙어 있는 출처 줄을 길게 누르면, 그 줄이 어느 선택 그릇에도 들어 있지
    // 않은데도 툴바가 서는 것이 에뮬레이터에서 재현된다(위 본문의 터치 영역이
    // 번지는 것으로 보인다 — 간격을 넓히는 것은 디자인 결정이라 하지 않았다).
    // 그때 선택된 것은 **위의 본문**이고 출처 줄의 글자가 아니다. 사람에게 해로운
    // 것은 「출처 · 턴 7」이 원장의 말처럼 붙여넣어지는 것이므로, 복사까지 눌러
    // 그 글자가 클립보드에 **들어가지 않는지**를 본다.
    @Test
    fun theTaskIdIsNotCopiedAsARecord() {
        // 작업 id 는 고정된 머리에 있어 스크롤 조상이 없다.
        assertChromeNeverCopied("chat.tasks.detail.id", "작업 ID", inScroll = false)
    }

    @Test
    fun theSourceLineOfARecordedDecisionIsNotCopiedAsARecord() {
        assertChromeNeverCopied("chat.tasks.detail.materials.decision.0.source", "출처 · 턴")
    }

    @Test
    fun theUnrecordedMarkerIsNotCopiedAsARecord() {
        assertChromeNeverCopied("chat.tasks.detail.materials.tradeoff.0.cons.missing", "미기록")
    }

    @Test
    fun theStoreHintIsNotCopiedAsARecord() {
        assertChromeNeverCopied("chat.tasks.detail.hint", "등록하면")
    }

    /**
     * 이 노드를 길게 누르고 복사까지 눌러도 [chrome] 이 클립보드에 들어가지
     * 않음을 본다 — 이 판의 말은 원장의 말처럼 나갈 수 없다.
     */
    private fun assertChromeNeverCopied(tag: String, chrome: String, inScroll: Boolean = true) {
        emptyClipboard()
        start()

        val node = compose.onNodeWithTag(tag)
        if (inScroll) node.performScrollTo()
        node.performTouchInput { longClick() }
        compose.waitForIdle()

        // 툴바가 섰으면 복사까지 눌러 본다. 서지 않았으면 누를 것이 없고, 그것도
        // 통과다 — 어느 쪽이든 판의 말이 나가지 않았음을 아래에서 본다.
        toolbar.copy?.let { copy ->
            compose.runOnUiThread { copy() }
            compose.waitForIdle()
        }

        val copied = clipboardText().orEmpty()
        assertFalse(
            "$tag: 판 자신의 말이 클립보드에 들어갔다 — `$copied`",
            copied.contains(chrome),
        )
    }

    // (3) 회귀 — 선택을 들인 뒤에도 탭·펼침·입력이 그대로다.
    @Test
    fun tapsAndTogglesAndTypingStillWork() {
        start(turnsOpenAtFirst = false)

        // 선택지 칩은 여전히 한 번의 탭으로 요청 칸을 채우는 버튼이다.
        compose.onNodeWithTag("chat.tasks.detail.choice").performScrollTo().performClick()
        assertEquals("본문만 선택되게 해 주세요", picked?.requestText)

        // 산출물 줄은 여전히 그 줄의 주소로 연다.
        compose.onNodeWithTag("chat.tasks.detail.materials.artifact.0").performScrollTo().performClick()
        assertEquals("https://github.com/dlddu/pocket-aide/pull/460", opened?.url)

        // 「주고받은 내용」은 여전히 접힌 채 시작하고, 머리를 눌러 펼친다.
        compose.onNodeWithTag("chat.tasks.detail.turns.toggle").performScrollTo().performClick()
        compose.waitForIdle()
        compose.onNodeWithTag("chat.tasks.detail.turn.${turn.id}.response")
            .performScrollTo()
            .assertTextEquals(response)

        // 요청 입력칸은 여전히 받아 적는다.
        compose.onNodeWithTag("chat.tasks.detail.field").performScrollTo().performTextInput("직접 씀")
        compose.onNodeWithTag("chat.tasks.detail.field").assertTextEquals("직접 씀")
    }

    private fun clipboardText(): String? {
        val instrumentation = InstrumentationRegistry.getInstrumentation()
        val context = instrumentation.targetContext
        var text: String? = null
        instrumentation.runOnMainSync {
            val clip = context.getSystemService(ClipboardManager::class.java)?.primaryClip
            text = clip?.takeIf { it.itemCount > 0 }?.getItemAt(0)?.coerceToText(context)?.toString()
        }
        return text
    }

    private fun emptyClipboard() {
        val instrumentation = InstrumentationRegistry.getInstrumentation()
        val context = instrumentation.targetContext
        instrumentation.runOnMainSync {
            context.getSystemService(ClipboardManager::class.java)
                ?.setPrimaryClip(ClipData.newPlainText("", ""))
        }
    }
}
