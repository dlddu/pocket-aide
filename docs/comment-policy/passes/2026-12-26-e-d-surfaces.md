# 주석 필요성 판정 — E·D 표면 (2026-12-26)

- task: `rct_20261224-0002` (모델 `tbm_pocket-aide-comment-necessity`)
- 범위: 원장 **E 표면** 미판정 행 6건(45줄) + **D 표면** 미판정 행 1건(20줄) — 총 10건 / 65줄
- 열린 PR과 파일이 겹치는 E 표면 5건(`backend/internal/chat/codex.go` · `codex_test.go` · `stop_test.go` · `task_review_answers_test.go` · `backend/internal/handlers/sessions_test.go`)은 이번 판정에서 뺀다.

## 제거 목록 — 사유를 한 문장으로 댈 수 없는 주석(코드 재진술)

### `backend/internal/chat/attachments.go` (E 표면) — 2줄 제거
- `MaxAttachmentBytes = 10 * 1024 * 1024 // 10,485,760` — 상수 옆에 그 상수의 십진값을 다시 적은 것. 값은 코드에 있다.
- `MaxMessageAttachmentBytes = 20 * 1024 * 1024 // 20,971,520` — 같은 유형.

### `backend/internal/chat/diagnostics.go` (E 표면) — 12줄 제거
표의 값 이름이 이미 말하는 것을 다시 말한 것:
- `"pointer_down": true, // a pointer went down on this surface`
- `"pointer_up": true, // it came up on this surface`
- `"pointer_cancel": true, // the gesture was cancelled before the up`
- `"selection_shown": true, // the text selection toolbar appeared`
- `"selection_gone": true, // the selection was cleared`
- `"link_handler": true, // the link's handler ran`
- `"system_open": true, // the system was asked to open the address`
- `"copy_handler": true, // the copy chip's handler ran`
- `"list": true, // the LazyColumn`
- `"bubble": true, // the AI bubble's own box`
- `"chip": true, // the copy chip`
- `"le_1vp": true, // bubble no taller than the viewport`

### `backend/internal/handlers/chat_test.go` (E 표면) — 1줄 제거
- `statusBody string // body sent with the forced status` — 필드 이름과 옆 필드가 이미 말하는 짝.

### `scripts/doc-contract/check_task_state_contract.py` (D 표면) — 1줄 제거
- `status_table` docstring 「값 | 패널 라벨 | …」 표에서 값→라벨을 읽는다 — 함수 이름과 몸체가 이미 말한다.

## 유지 목록 — 필요 사유(주석을 지우면 무엇을 틀리는가)

### `backend/internal/chat/diagnostics.go` (E 표면) — 24줄 유지
- `At int64 // unix milliseconds, as the device saw it` — **단위(밀리초)와 클록 출처(기기 시계)** 가 필드 이름에 없다. 초로 읽는 사람이 서버 클록과 섞어 비교하면 진단 시각이 어긋난다.
- `Kind // one of DiagnosticKinds` · `Surface // one of DiagnosticSurfaces` · `BubbleHeight` · `Travel` · `Duration` (각 `// one of DiagnosticBuckets`) · `Reason // one of DiagnosticReasons` · `Zone // one of DiagnosticZones` — 각 필드가 **어떤 값 집합에서 오는지**가 타입에 없어서, 필드를 고칠 사람이 허용값을 문서에서 다시 찾아야 한다.
- `"my_bubble": true, // a message of the user's own — the control case` — 표의 다른 표면들과 **짝을 이루는 대조군**이라는 사실이 키 이름에는 없다.
- `"queued_bubble": true, // a message held for after the reply` — 대기 메시지가 **답신 뒤에** 보내진다는 사실이 코드에 없다.
- `"avatar": true, // the circle beside the bubble's bottom-left` — 어느 원인지(버블 왼쪽 아래 원)가 키 이름에 없다.
- `"list_end_button": true, // the button floating over the list's corner` — 어느 버튼인지가 키 이름에 없다.
- `"text": true, // the selectable text inside it` — 표 안에서 `text`가 **선택 가능한 본문**을 가리킨다는 사실.
- `"text": true, // on the bubble's text` (이동 표) — 같은 키 이름이 다른 표에서는 **버블 본문**을 가리킨다. 두 표의 `text`가 다르면 측정 대상이 어긋난다.
- `"rule": true, // on the line above the copy chip` — 어느 구분선인지(복사본 칩 위의 선)가 키 이름에 없다.
- `"inside": true, // inside the bubble, on none of its parts` — 표의 **제외 조건**(버블 안이지만 어떤 부분도 아님)이 키 이름에 없다.
- `"outside": true, // on no bubble and not just under one` — 표의 제외 조건(버블 위도 아니고 바로 아래도 아님).
- `"below_8dp": true, // under the bubble, within the touch slop` · `"below_24dp": true, // under it, within the cancel threshold` — **어느 임계값인지**가 코드에 없다(터치 슬롭 / 취소 임계값).
- `"le_8dp": true, // travel under the touch slop` · `"8_24dp": true, // travel under the cancel threshold` · `"gt_24dp": true, // travel past it` — 같은 취소 임계값의 세 구간. 임계값의 뜻(취소 임계값)을 모르면 어느 구간부터 실패로 볼지 정할 수 없다.

### `backend/internal/chat/diagnostics_test.go` (E 표면) — 2줄 유지
- `// uppercase is not hex here` — 이 픽스처가 **의도적으로 깨진 값**이라는 사실. 없으면 고치는 사람이 픽스처를 고쳐 버린다.
- `// one too long` — 같은 이유(길이 초과가 의도된 입력).

### `backend/internal/chat/tasks_test.go` (E 표면) — 1줄 유지
- `rows map[string][]workRow // platform session id -> its tasks, in id order` — 맵의 키/값 의미와 **정렬 순서(id 순)** 가 코드에 없다. 순서를 바꾸면 테스트가 조용히 다른 순서를 검증한다.

### `backend/internal/handlers/chat_test.go` (E 표면) — 1줄 유지
- `status int // forced status for every call when non-zero` — 이 필드가 **모든** 호출에 강제되는지, 값이 0이 아닐 때만인지가 필드 이름에 없다.

### `android/app/src/test/java/com/dlddu/pocketaide/chat/ChatTaskManualApprovalTest.kt` (E 표면) — 2줄 유지
- `server.takeRequest() // 화면을 그린 읽기` — 이 읽기가 **화면을 띄운 요청**이라는 사실. 어느 요청이 화면을 만들었는지 알 수 없다.

### `scripts/doc-contract/check_task_state_contract.py` (D 표면) — 19줄 유지
- 모듈 docstring — 게이트가 **정식 값 목록을 베끼지 않고** 서버·앱 선언에서 읽어 비교하는 이유, `blocked` 퇴역(dlddu/session-platform#385)과 `cancelled` ≠ `completed` 구분, `review` 출구가 공식 제출 접수 하나라는 규칙, 「읽어 표시하는 것」과 「보장하는 전이」의 구분. 이 docstring을 지우면 다음 수정이 정식 값 집합을 복사·하드코딩하는 실수를 한다.

## 원장 되돌림 — 판정 칸 `완료` → `—`

결과 칸이 「재측정 … 판정하지 않았다 — 판정 칸 `—`」 였는데 판정 칸이 `완료` 로 남아 있던 행. 「유지는 기록으로 끝난다」 규칙상 유지 사유가 `passes/` 에 남아 있지 않으므로 `—` 로 되돌린다(원장 형식 「판정하지 않은 주석을 들이는 PR」 규칙과 같다).

- `backend/internal/notificationhistory/store.go` (39줄)
- `ios/PocketAide/AppAuthCoordinator.swift`, `ios/PocketAide/AppDelegate.swift`, `ios/PocketAide/DeepLinkRouter.swift`, `ios/PocketAide/RootView.swift` (38줄)
- `tools/journey-mockup-harness/check.mjs` (10줄)

이 세 행은 **이번 PR에서 주석을 고치지 않는다** — 판정 칸만 `—` 로 되돌리고, 필요성 판정과 유지 사유 기록은 다음 판정 슬라이스가 맡는다.
