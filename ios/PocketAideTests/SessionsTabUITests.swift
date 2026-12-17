// 검증 시나리오: test-session-platform.md#시나리오 1
import XCTest

final class SessionsTabUITests: XCTestCase {
    override func setUpWithError() throws {
        continueAfterFailure = false
        UITestAuth.ensureSignedIn(self)
    }

    func testSessionsTabSitsInBottomBar() throws {
        let app = TodoUI.launch()
        let screen = SessionsScreen.open(in: app)
        // 하단 노출은 채팅 · 승인 · 세션 · 알림 기록 · 더 보기 (tokens.md §7, 2026-12-17 개정).
        let tabBar = app.tabBars.firstMatch
        for label in ["채팅", "승인", "세션", "알림 기록", "더 보기"] {
            XCTAssertTrue(tabBar.buttons[label].exists, "\(label) should sit in the bottom tab bar")
        }
        XCTAssertFalse(tabBar.buttons["다짐"].exists, "다짐 moved under 「더 보기」 and must not hold a bottom slot")
        XCTAssertTrue(screen.createButton.exists, "The 새 세션 button should be in the header")
    }

    func testEmptyPlatformShowsStartHint() throws {
        SessionPlatformStub.reset()
        let app = TodoUI.launch()
        let screen = SessionsScreen.open(in: app)
        XCTAssertTrue(screen.emptyState.waitForExistence(timeout: 30), "A platform with no sessions should show the start hint")
        XCTAssertFalse(screen.listRetry.exists, "A reachable platform must not show the unreachable banner")
    }
}
