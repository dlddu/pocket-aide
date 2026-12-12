# 2026-11-30 — 채팅 진단(포인터·선택·링크 계측) 주석 필요성 판정

- **task**: `tbm_pocket-aide-comment-necessity` / `rct_20261128-0001`
- **기준 커밋**: `2ba88b4` (줄 번호는 이 커밋 기준)
- **범위**: 원장 `—` 행 L 2행 79줄 — `android/app/src/main/java/com/dlddu/pocketaide/chat/ChatDiagnostics.kt` 37줄 · `android/app/src/main/java/com/dlddu/pocketaide/chat/ChatDiagnosticsProbes.kt` 42줄.
- **결과**: 제거 2줄 · 유지 77줄(개작 2줄). 비주석 변경은 없다.

## 제거

| 자리 | 주석 | 불필요 유형 |
| --- | --- | --- |
| `ChatDiagnostics.kt` 96 | 「What the screen records into.」 | 코드 재진술 — 인터페이스 이름 `ChatDiagnosticsRecorder` 와 `record` 가 말하는 것 |
| `ChatDiagnosticsProbes.kt` 214 | 「The bucket for a bubble of [height] inside a viewport of [viewport].」 | 코드 재진술 — 함수 이름 `chatBubbleBucketOrNull` 이 말하는 것 |

## 유지

| 자리 | 주석 | 필요 사유 |
| --- | --- | --- |
| `ChatDiagnostics.kt` 13 | 파일 머리말 「nothing here carries message text, an address, the clipboard or a credential … `target` is a digest … with a salt that never leaves the process」 | 이 파일이 대화·주소·클립보드를 담지 않는다는 프라이버시 계약 — 지우면 `target` 에 주소를 그대로 넣는 변경이 조용히 들어가고 무엇을 기록해서는 안 되는지 아무 데도 남지 않는다 |
| `ChatDiagnostics.kt` 24 | `ChatDiagnosticEvent` 「Mirrors backend chat.DiagnosticEvent — a field added here has to be added there too.」(개작) | 앱 쪽 데이터 클래스가 백엔드 `chat.DiagnosticEvent` 와 짝이라는 사실 — 지우면 앱만 필드를 늘려 조용히 어긋난다 |
| `ChatDiagnostics.kt` 65 | `chatBubbleHeightBucket` doc 「the single thing that is supposed to differ between the working and the failing case」 | 버킷이 가르는 것이 알려진 고장(긴 말풍선에서 제스처가 아무 일도 하지 않음)이라는 사실 — 지우면 버킷 경계를 임의로 바꿔 그 고장을 더 안 드러낸다 |
| `ChatDiagnostics.kt` 77 | `chatTravelBucket` doc 「the touch slop a scroll needs to steal it, and the distance past which Compose cancels a tap on a target this size」 | 8dp·24dp 경계가 스크롤의 터치 슬롭과 Compose 의 탭 취소 거리에서 온다는 사실 — 지우면 매직넘버를 정리해 버리면 그 제스처 판정이 깨진다 |
| `ChatDiagnostics.kt` 89 | `chatDurationBucket` doc 「a long press has to outlast the first bucket」 | 200ms·600ms 경계의 뜻(롱프레스가 첫 버킷을 넘어야 한다) — 지우면 임의의 밀리초를 고르면 롱프레스가 잡히지 않는다 |
| `ChatDiagnostics.kt` 100 | `digest` doc 「a salted digest of [uri], so the address itself is never recorded」 | 주소가 소금 다이제스트로만 남는다는 계약 — 지우면 주소를 그대로 기록하는 변경이 들어간다 |
| `ChatDiagnostics.kt` 104 | `NoChatDiagnostics` 「The default, so a screen without a recorder still runs.」(개작) | 기본값이 존재하는 이유(기록기 없는 화면도 돌아가야 한다) — 지우면 기본값을 없애 화면마다 기록기를 요구하게 된다 |
| `ChatDiagnostics.kt` 110 | `ApiChatDiagnostics` doc 「A failure drops the batch rather than retrying … a lost note is not worth a second request」 | 배치가 모이는 기준과 실패한 묶음을 재시도 없이 버리는 정책 — 지우면 실패한 배치를 재시도하거나 제스처마다 요청을 보내게 된다 |
| `ChatDiagnostics.kt` 137 | `flush` doc 「so the last gesture of a trial is not stuck」 | 마지막 제스처가 묶어 남지 않게 하는 유일한 경로 — 지우면 마지막 제스처가 전송되지 않는다 |
| `ChatDiagnostics.kt` 164 | `send` 「Dropped on purpose — see the class comment.」 | 예외를 삼키는 것이 의도라는 사실 — 지우면 삼킨 예외를 버그로 보고 재시도나 로깅을 넣게 된다 |
| `ChatDiagnostics.kt` 170 | `FLUSH_AT` 위 「One gesture is three or four events … holding more than this would keep notes the trial has moved past」 | 8이라는 숫자의 근거(제스처 하나가 3~4 이벤트, 그 이상은 이미 지나간 trial 기록) — 지우면 8을 임의로 바꾸어 한 trial 당 요청 수가 달라진다 |
| `ChatDiagnostics.kt` 178 | `LocalChatDiagnostics` doc 「so the screen's own functions keep their signatures」 | CompositionLocal 로 두는 이유(화면 함수의 시그니처가 바뀌지 않게) — 지우면 기록기를 매 함수 인자로 넘기게 되어 호출부가 전부 바뀐다 |
| `ChatDiagnostics.kt` 181 | `LocalChatViewportHeight` doc 「for the bubble-height bucket」 | 뷰포트 높이를 CompositionLocal 로 들고 있는 이유(버킷 계산에 필요) — 지우면 버킷에 필요한 뷰포트를 다른 데서 따로 구하는 중복이 생긴다 |
| `ChatDiagnostics.kt` 193 | `clearChatDiagnostics` doc 「so a trial starts from nothing」 | 기록 삭제가 존재하는 이유(지난 trial 의 기록을 비워 trial 을 새로 시작) — 지우면 지난 trial 기록이 다음 trial 에 섞인다 |
| `ChatDiagnosticsProbes.kt` 14 | `chatDiagnosticPointer` doc 「Every event is read on [PointerEventPass.Initial] and nothing is consumed … the layer where the `pointer_down` chain stops is the answer」 | probe 가 제스처를 가로채지 않고 `Initial` 패스에서만 읽는다는 계약과 `pointer_down` 이 어디서 끊기는지가 답이라는 사실 — 지우면 스크롤·선택·링크 처리를 막는 probe 를 고쳐 버리거나 잘못 읽는 지점을 놓친다 |
| `ChatDiagnosticsProbes.kt` 82 | `RecordingTextToolbar` doc 「the toolbar is what Compose shows once a selection exists, so its appearance is the selection starting … nothing about the selected text is read or recorded」 | 선택 도구 모음의 등장 여부가 곧 선택이 시작됐다는 신호이고 선택한 본문은 읽지 않는다는 사실 — 지우면 선택 내용을 읽는 코드를 추가하거나 부재를 아무 기록도 없는 것으로 처리한다 |
| `ChatDiagnosticsProbes.kt` 110 | `showMenu` 「The six-argument overload has a default body that drops the autofill option … a probe must not take the autofill entry out of the toolbar」 | 6인자 오버로드의 기본 본문이 자동완성 항목을 버린다는 Compose API 사실 — 지우면 probe 가 도구 모음에서 자동완성 항목을 빼 버린다 |
| `ChatDiagnosticsProbes.kt` 155 | `RecordingUriHandler` doc 「two different failures wearing the same face … the address is recorded only as a salted digest」 | 링크 핸들러가 돌았는가와 시스템이 열었는가를 나눠야 한다는 사실과 주소가 소금 다이제스트로만 남는다는 계약 — 지우면 두 실패를 구분하지 못하거나 주소를 그대로 기록한다 |
| `ChatDiagnosticsProbes.kt` 198 | `openUri` 「AndroidUriHandler turns the system having nothing to open the address with into an IllegalArgumentException wrapping ActivityNotFoundException, so the cause is what names it」 | 열 대상이 없을 때 `ActivityNotFoundException` 이 `IllegalArgumentException` 안에 감겨 있다는 구현 사실 — 지우면 원인 예외를 찾지 못하고 `other` 로 떨어진다 |
