package com.dlddu.pocketaide.ui

import com.dlddu.pocketaide.push.PushDeepLink
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

/** tokens.md §7 「하단 노출 개정 (알림 기록 넷째 칸, 2026-12-17)」 의 탭 구성을 못으로 박는다. */
class RootTabTest {
    @Test
    fun bottomBarShowsChatApprovalSessionsNotificationsAndMore() {
        assertEquals(
            listOf("채팅", "승인", "세션", "알림 기록", "더 보기"),
            RootTab.BOTTOM_TABS.map { it.title },
        )
    }

    @Test
    fun affirmationsMovedIntoMoreAndNotificationsLeftIt() {
        assertTrue("다짐 은 「더 보기」 안 탭이다", RootTab.Affirmations.isInMore)
        assertFalse("알림 기록 은 하단 탭이라 「더 보기」 에 중복으로 서지 않는다", RootTab.Notifications.isInMore)
        assertEquals(
            listOf("다짐", "PR 모니터", "임시공간", "개인", "회사", "루틴", "커밋 상태"),
            RootTab.MORE_TABS.map { it.title },
        )
    }

    @Test
    fun everyTabSitsInExactlyOnePlace() {
        val bottomWithoutMoreEntry = RootTab.BOTTOM_TABS - RootTab.More
        assertTrue(
            "하단 탭과 「더 보기」 목록이 겹치면 같은 화면이 두 자리에 선다",
            bottomWithoutMoreEntry.none { it in RootTab.MORE_TABS },
        )
        assertEquals(RootTab.entries.toSet(), (RootTab.BOTTOM_TABS + RootTab.MORE_TABS).toSet())
    }

    @Test
    fun deepLinkTargetsAreReachableWhereverTheTabSits() {
        assertEquals(RootTab.Notifications, RootTab.forDeepLink(PushDeepLink.ExternalNotification(42)))
        assertEquals(RootTab.Approval, RootTab.forDeepLink(PushDeepLink.Approval("apr_1")))
        assertEquals(RootTab.PrMonitor, RootTab.forDeepLink(PushDeepLink.PrMonitorEvent(17)))
        assertEquals(RootTab.CommitStatus, RootTab.forDeepLink(PushDeepLink.CommitStatusRequest("csr_1")))
    }
}
