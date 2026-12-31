package com.dlddu.pocketaide.chat

import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.graphics.Canvas
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.ImageBitmap
import androidx.compose.ui.graphics.Paint
import androidx.compose.ui.graphics.toPixelMap
import androidx.compose.ui.platform.LocalUriHandler
import androidx.compose.ui.platform.UriHandler
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.SemanticsActions
import androidx.compose.ui.semantics.SemanticsProperties
import androidx.compose.ui.test.DarkMode
import androidx.compose.ui.test.DeviceConfigurationOverride
import androidx.compose.ui.test.ExperimentalTestApi
import androidx.compose.ui.test.FontScale
import androidx.compose.ui.test.ForcedSize
import androidx.compose.ui.test.SemanticsMatcher
import androidx.compose.ui.test.assert
import androidx.compose.ui.test.assertCountEquals
import androidx.compose.ui.test.assertHasClickAction
import androidx.compose.ui.test.assertHasNoClickAction
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.assertTextEquals
import androidx.compose.ui.test.captureToImage
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onAllNodesWithText
import androidx.compose.ui.test.onNodeWithTag
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performFirstLinkClick
import androidx.compose.ui.test.performScrollTo
import androidx.compose.ui.test.then
import androidx.compose.ui.text.TextLayoutResult
import androidx.compose.ui.unit.DpSize
import androidx.compose.ui.unit.dp
import androidx.test.ext.junit.runners.AndroidJUnit4
import kotlin.math.abs
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith

@OptIn(ExperimentalTestApi::class)
@RunWith(AndroidJUnit4::class)
class ChatTaskArtifactLayoutTest {
    @get:Rule
    val compose = createComposeRule()

    private data class Window(val width: Int, val fontScale: Float)

    private var window by mutableStateOf(Window(NARROW, 1f))
    private val opened = mutableListOf<String>()

    private val pr567 = "https://github.com/dlddu/pocket-aide/pull/567"
    private val pr552 = "https://github.com/dlddu/pocket-aide/pull/552"
    private val run = "https://github.com/dlddu/pocket-aide/actions/runs/52454741414"

    private val followUp = "후속 근거 — dnw8ciawfj0r-47 미배정 확인 후 부모가 두 작업을 별도 저장함. " +
        "재개 조건은 선행 작업이 끝나고 같은 자료를 다시 읽어 모든 줄이 보이는지 확인하는 것이며, " +
        "그 전에는 새 작업을 배정하지 않고 기록된 원문을 그대로 둔다."
    private val mixed = "선행 작업 1099 결과 $pr567 자체 CI 통과. $run 에서 결합 검증."
    private val taskId = "pocket-aide-all-api-mocked-latency-integration-tests"
    private val sha = "검증한 커밋 0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef 와 같은 트리"
    private val leading = "$pr552 는 초안으로 남아 있음"
    private val broken = "https:// 주소가 비어 있음"

    private val recorded = listOf(
        ChatTaskArtifact(ref = followUp, turnId = 1048),
        ChatTaskArtifact(ref = mixed, turnId = 1048),
        ChatTaskArtifact(ref = taskId, turnId = 1048),
        ChatTaskArtifact(ref = sha, turnId = 1048),
        ChatTaskArtifact(ref = leading, url = leading, turnId = 1048),
        ChatTaskArtifact(ref = broken, turnId = 1048),
        ChatTaskArtifact(ref = pr552, url = pr552, repo = "dlddu/pocket-aide", number = 552, turnId = 1048),
        ChatTaskArtifact(
            ref = pr567,
            url = pr567,
            title = "수동 승인 조회와 지목 피커의 외부 호출을 줄이고 겹치면서 작업 상세가 먼저 열리게 한다",
            repo = "dlddu/pocket-aide",
            number = 567,
            turnId = 1048,
        ),
        ChatTaskArtifact(ref = run, url = run, turnId = 1048),
    )
    private val cards = 6..8

    private fun start() {
        val task = ChatTask(id = "t1", title = "검토 대상", status = ChatTaskStatus.REVIEW, turnsTotal = 3)
        val handler = object : UriHandler {
            override fun openUri(uri: String) {
                opened += uri
            }
        }
        compose.setContent {
            DeviceConfigurationOverride(
                DeviceConfigurationOverride.ForcedSize(DpSize(window.width.dp, 900.dp)) then
                    DeviceConfigurationOverride.FontScale(window.fontScale) then
                    DeviceConfigurationOverride.DarkMode(true),
            ) {
                CompositionLocalProvider(LocalUriHandler provides handler) {
                    ChatTaskDetailPane(
                        task = task,
                        draft = "",
                        onDraftChange = {},
                        onChoicePicked = {},
                        request = ChatTaskReviewAnswerUiState(),
                        onStore = {},
                        turns = ChatTaskTurnsUiState(),
                        turnsOpen = false,
                        onToggleTurns = {},
                        onLoadTurns = {},
                        onRetryTurns = {},
                        onLoadMoreTurns = {},
                        materials = ChatTaskMaterialsUiState(
                            taskId = task.id,
                            materials = ChatTaskMaterials(taskId = task.id, artifacts = recorded),
                            hasLoaded = true,
                        ),
                        onLoadMaterials = {},
                        onRetryMaterials = {},
                        onOpenArtifact = { if (it.openable) opened += it.url },
                        manualApproval = ChatTaskManualApprovalUiState(taskId = task.id, hasLoaded = true),
                        onLoadManualApproval = {},
                        onRetryManualApproval = {},
                        onRequestManualApproval = { _, _ -> },
                        onDecideManualApproval = { _, _, _ -> },
                        onBack = {},
                    )
                }
            }
        }
        compose.waitForIdle()
    }

    private fun row(index: Int) = compose.onNodeWithTag("chat.tasks.detail.materials.artifact.$index")

    private fun label(index: Int) =
        compose.onNodeWithTag("chat.tasks.detail.materials.artifact.$index.label", useUnmergedTree = true)

    private fun assertEveryLineIsDrawn(index: Int) {
        val where = "row $index at $window"
        val node = label(index).performScrollTo().assertIsDisplayed().fetchSemanticsNode()
        val results = mutableListOf<TextLayoutResult>()
        node.config[SemanticsActions.GetTextLayoutResult].action!!.invoke(results)
        val layout = results.single()
        val text = layout.layoutInput.text.text
        assertEquals("$where stops early", text.length, layout.getLineEnd(layout.lineCount - 1))

        val pane = compose.onNodeWithTag("chat.tasks.detail").fetchSemanticsNode().boundsInRoot
        assertTrue("$where leaves the pane", node.boundsInRoot.left >= pane.left && node.boundsInRoot.right <= pane.right)

        val image = label(index).captureToImage()
        assertTrue("$where is cut vertically", image.height >= node.size.height - 1)
        val pixels = image.toPixelMap()
        val background = buildList {
            for (y in 0 until image.height) for (x in 0 until image.width) add(pixels[x, y])
        }.groupingBy { it }.eachCount().maxBy { it.value }.key
        val unclipped = ImageBitmap(image.width, image.height)
        Canvas(unclipped).let {
            it.drawRect(0f, 0f, image.width.toFloat(), image.height.toFloat(), Paint().apply { color = background })
            layout.multiParagraph.paint(it)
        }
        val expected = unclipped.toPixelMap()
        for (line in 0 until layout.lineCount) {
            val visible = (layout.getLineStart(line) until layout.getLineEnd(line)).filter { text[it].isLetterOrDigit() }
            for (at in listOfNotNull(visible.firstOrNull(), visible.lastOrNull())) {
                val box = layout.getBoundingBox(at)
                assertTrue(
                    "$where line $line runs past its edge at '${text[at]}'",
                    box.left >= -1f && box.right <= node.size.width + 1f && box.bottom <= node.size.height + 1f,
                )
                var ink = 0f
                var lost = 0f
                for (y in box.top.toInt()..box.bottom.toInt().coerceAtMost(image.height - 1)) {
                    for (x in box.left.toInt()..box.right.toInt().coerceAtMost(image.width - 1)) {
                        ink += distance(expected[x, y], background)
                        lost += distance(expected[x, y], pixels[x, y])
                    }
                }
                assertTrue("$where line $line has no ink at '${text[at]}'", ink > 0f)
                assertTrue("$where line $line hides '${text[at]}' ($lost of $ink)", lost < ink * 0.4f)
            }
        }
    }

    private fun distance(a: Color, b: Color): Float =
        abs(a.red - b.red) + abs(a.green - b.green) + abs(a.blue - b.blue)

    private fun assertReadableAt(width: Int, fontScale: Float) {
        window = Window(width, fontScale)
        start()
        recorded.indices.forEach(::assertEveryLineIsDrawn)
    }

    @Test
    fun everyLineIsDrawnInANarrowPane() = assertReadableAt(NARROW, 1f)

    @Test
    fun everyLineIsDrawnInANarrowPaneWithLargeType() = assertReadableAt(NARROW, 1.6f)

    @Test
    fun everyLineIsDrawnInHalfOfAWideWindow() = assertReadableAt(HALF, 1f)

    @Test
    fun everyLineIsDrawnAcrossAWideWindow() = assertReadableAt(FULL, 1f)

    @Test
    fun everyLineIsDrawnAcrossAWideWindowWithLargeType() = assertReadableAt(FULL, 1.6f)

    @Test
    fun wordsAreTextAndOnlyLinksAreButtons() {
        start()

        recorded.indices.filterNot { it in cards }.forEach { index ->
            row(index).performScrollTo().assertHasNoClickAction()
            label(index).assertTextEquals(recorded[index].ref)
        }
        cards.forEach { index ->
            row(index).performScrollTo().assertHasClickAction()
                .assert(SemanticsMatcher.expectValue(SemanticsProperties.Role, Role.Button))
        }
        compose.onAllNodesWithText("열 수 없어요", substring = true, useUnmergedTree = true).assertCountEquals(0)
        compose.onAllNodesWithText("기록된 식별자", substring = true, useUnmergedTree = true).assertCountEquals(0)
    }

    @Test
    fun aCardOpensItsOwnAddress() {
        start()

        cards.forEach { row(it).performScrollTo().performClick() }

        assertEquals(listOf(pr552, pr567, run), opened)
    }

    @Test
    fun aLinkInsideWordsOpensOnlyThatLink() {
        start()

        label(1).performScrollTo().performFirstLinkClick()
        label(1).performFirstLinkClick { mixed.substring(it.start, it.end) == run }
        label(4).performScrollTo().performFirstLinkClick()

        assertEquals(listOf(pr567, run, pr552), opened)
    }

    @Test
    fun tappingWordsOrABrokenLinkOpensNothing() {
        start()

        listOf(0, 2, 3, 5).forEach { row(it).performScrollTo().performClick() }

        assertEquals(emptyList<String>(), opened)
    }

    private companion object {
        const val NARROW = 360
        const val HALF = 450
        const val FULL = 900
    }
}
