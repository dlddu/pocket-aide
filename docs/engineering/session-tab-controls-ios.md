# 세션 탭 제어 — iOS 지원·검증·배포 한계

2026-12-23 기준(`main` `bbe8348`). 세션 탭의 새 제어(PRD-11 AC8 개정·AC14·AC15·AC16)는 백엔드와 안드로이드에만 구현했다. iOS 테스트와 TestFlight 업로드를 다시 켜는 것은 별도 결정이라 이 문서는 지금의 사실만 적는다.

## 지원

| 제어 | 안드로이드 | iOS 코드 |
|---|---|---|
| 아카이브 확인창 | 있음 | 없음 — 누르면 바로 아카이브한다(`SessionDetailView.swift` `actionsMenu`) |
| 응답을 받지 못한 아카이브 뒤 읽기 멈춤 | 있음 | 없음 — 2초 폴링이 이어져, 뒤늦게 끝난 아카이브를 읽기가 복원할 수 있다(`SessionDetailViewModel.swift` `archive`·`tick`) |
| 상태 새로고침 | 있음 | 없음 — 아카이브된 세션을 열어 두면 다른 곳의 복원이 보이지 않는다 |
| 스킬 새로고침 · 실행 중인 요청 그만두기 | Codex 타입에 있음 | 없음 |

백엔드 변경은 iOS 앱과 호환된다. 세션 응답의 `supports` 와 읽기 응답의 `runningTurn` 은 더해진 필드이고, iOS 의 `Codable` 모델은 모르는 필드를 무시한다. 기존 경로의 요청·상태 코드는 바뀌지 않았다.

## 검증

- `.github/workflows/ci.yml` 의 `ios_tests` 출력에 `false &&` 가 붙어 있어 iOS 단위·UI 테스트가 돌지 않는다. PR 의 초록은 iOS 컴파일을 뜻하지 않는다.
- 위 「호환된다」는 코드로 읽은 것이고 iOS 앱으로 실행해 본 것이 아니다.

## 배포

- `ci.yml` 의 `testflight` 출력과 `preview.yml` 의 `testflight` 잡에도 `false &&` 가 붙어 있어 iOS 빌드가 배포되지 않는다. 경위는 [`android-app.md`](./android-app.md) §5 의 「iOS CI 비활성화」에 있다.

## 재개할 때

1. 세 곳의 `false &&` 를 지우고 현재 `main` 의 iOS 테스트가 통과하는지 먼저 본다.
2. 읽기 멈춤을 먼저 옮긴다 — 나머지는 없는 기능이지만 이것은 사용자의 아카이브가 되돌려지는 동작이다.
3. 안드로이드 `sessions/SessionControls.kt`·`SessionControlViews.kt`·`SessionDetailViewModel.kt` 와 대응하는 테스트를 옮긴다. API 는 `POST /api/sessions/{id}/refresh-plugins`·`POST /api/sessions/{id}/stop` 이다.
