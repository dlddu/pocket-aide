# 2026-11-19 — 작업 회차(task turn) 상세 백엔드 주석 필요성 판정

- **task**: `tbm_pocket-aide-comment-necessity` / `rct_20261106-0001`
- **기준 커밋**: `242f5ba` (줄 번호는 이 커밋 기준)
- **범위**: 원장 `—` 행 L 1행 79줄 — `backend/internal/chat/task_turns.go` 79줄.
- **결과**: 제거 0줄 · 유지 79줄. 비주석 변경은 없다.

## 제거

없음 — 이 범위의 주석은 모두 필요 사유를 댈 수 있다.

## 유지

| 자리 | 주석 | 필요 사유 |
| --- | --- | --- |
| `backend/internal/chat/task_turns.go` 1 | 「One task's turns, as the detail pane needs them (platform AC-N9, AC-N10)」 | 파일의 역할과 근거 규격 — 지우면 이 파일이 목록용인지 상세용인지 구분할 수 없다 |
| `backend/internal/chat/task_turns.go` 3–9 | 「a past management event was never a turn … a task's exchanges are its history … the pane no longer has a second source to offer」 | 회차 기록의 정의(과거 관리 이벤트를 턴으로 꾸미지 않는다)와 이력이 회차 하나뿐이라는 사실 — 지우면 이력 라우트를 되살리거나 과거 이벤트를 회전으로 보여준다 |
| `backend/internal/chat/task_turns.go` 21 | `TaskTurnPageLimitMax` doc 「matching the platform's cap」 | 값의 출처(플랫폼 상한) — 지우면 여기 값을 늘려 플랫폼이 거부하는 페이지를 만든다 |
| `backend/internal/chat/task_turns.go` 24–31 | `TaskTurn` doc — Request/Instruction/Response 의 구분, 응답은 요약이 아니라 verbatim, null 은 아직 없거나 기록되지 않은 것 | 세 필드의 정체와 null 의 의미 — 지우면 요약과 verbatim 을 혼동하거나 「아직 없음」 을 빈 답으로 보여준다 |
| `backend/internal/chat/task_turns.go` 39–44 | `Choices` doc — 라벨을 보여 주고 요청창을 채우며, id 가 없고 현재성은 어떤 턴이 답하는지로 정해진다 | 선택지 전송 방식과 현재성 판정 근거 — 지우면 오래된 턴의 선택지가 채택된다 |
| `backend/internal/chat/task_turns.go` 46–48 | `RequestedAt/StartedAt/EndedAt` doc — `EndedAt` 이 없으면 아직 답할 사람이 있는 턴 | 진행/대기 구분의 기준 — 지우면 끝나지 않은 턴이 완료로 보인다 |
| `backend/internal/chat/task_turns.go` 51–57 | `Origin` doc — 빈 값/`user_request`/`review_answer` 의 의미와 이식된 회전이 사람이 쓴 것이 아니라는 점 | 출처 구분이 화면 표시에 쓰인다 — 지우면 이식된 회전이 새로 쓴 것처럼 보인다 |
| `backend/internal/chat/task_turns.go` 61–62 | `TaskTurnChoice` doc 「a sentence to send, not a permission」 | 선택지가 승인이 아님 — 지우면 한 문장을 고르는 것이 승인·병기로 오해될 수 있다 |
| `backend/internal/chat/task_turns.go` 68–70 | `TaskTurnTask` doc — 함께 실려 다른 버전의 두 번째 호출이 필요 없게 한다 | 두 번째 호출을 생략할 수 있는 근거 — 지우면 회차와 작업의 버전이 어긋날 수 있다 |
| `backend/internal/chat/task_turns.go` 83–88 | `TaskTurnCursor` doc — 최신순이 기본이고 오름차순은 검토 자료 뒤의 접기가 쓰는 값이라 0 이 그 경로를 유지한다 | 기본 방향과 0 의 의미 — 지우면 접기 경로가 뒤집히거나 잘못된 페이지가 나온다 |
| `backend/internal/chat/task_turns.go` 90–93 | `After`·`Newest`·`Before` doc — 경계가 배타이며 0 은 「이 작업의 최신 턴」 | 경계의 포함 여부와 0 의 의미 — 지우면 턴이 중복되거나 빠진다 |
| `backend/internal/chat/task_turns.go` 99 | `TaskTurnPage` doc | doc 수준(exported 선언) — 페이로드의 정체 |
| `backend/internal/chat/task_turns.go` 105–107 | `NextCursor` doc — 읽은 방향으로 이어진다 | 페이지 이어 읽기의 방향 — 지우면 다음 페이지가 엉뚱한 방향으로 넘어간다 |
| `backend/internal/chat/task_turns.go` 108–112 | `Order` doc — 확인하지 않고 가정하지 않는다(매개변수를 무시하는 슬롯이 최신 페이지 대신 오래된 페이지를 준다) | 순서 확인이 필요한 이유 — 지우면 가장 오래된 회전이 최신처럼 보이고 순환 페이징이 생긴다 |
| `backend/internal/chat/task_turns.go` 116 | `TaskTurnOrderDesc` doc | doc 수준(exported 선언) |
| `backend/internal/chat/task_turns.go` 119–121 | `TaskTurns` doc — 세션은 사용자 자신의 행에서만 온다 | 타인의 세션을 지정할 수 없다는 계약 — 지우면 타인의 회차를 읽는 경로가 생긴다 |
| `backend/internal/chat/task_turns.go` 142–143 | 「Set even when it is zero: on the platform's route the parameter's presence is what asks for the newest-first page」 | 값이 0이어도 매개변수의 존재가 최신순 요청이라는 사실 — 지우면 최신 페이지가 요청되지 않는다 |
| `backend/internal/chat/task_turns.go` 169–172 | 슬롯이 요청한 페이지가 아니면(매개변수를 무시하고 오래된 턴을 준다) 그대로 돌려주지 않는다 | 계약으로 serves되지 않는 응답을 거부하는 이유 — 지우면 최신 회전이 오래된 회전으로 보이고 순환한다 |
| `backend/internal/chat/task_turns.go` 176–179 | 목록 라우트와 같은 위치에서 같은 접기를 쓴다(거절된 페이지를 읽을 수 있는 페이지로 꾸미지 않는다) | 순서 확인 뒤에 접기를 적용하는 순서 — 지우면 목록에 없는 status 로 열린 작업이 보인다 |
| `backend/internal/chat/task_turns.go` 183–185 | 「not "a task with no turns", which would read as "nothing has happened yet" and hide a wrong id」 | 빈 회차와 잘못된 id 의 구분 — 지우면 잘못된 id 를 「아직 아무 일도 없음」 으로 보여 준다 |
| `backend/internal/chat/task_turns.go` 188–190 | 스냅샷·파드 없음·마이그레이션 중에도 행은 슬롯에 있고 읽기가 세션을 깨우면 안 된다 | 빈 작업이 아니라는 사실과 읽기의 부작용 금지 — 지우면 세션을 깨우는 구현이 통과한다 |
| `backend/internal/chat/task_turns.go` 193–195 | 「A platform or a session pod that keeps no work records. Not an empty task」 | 읽을 수 없는 경우와 빈 작업을 구분해 말한다는 사실 — 지우면 장애를 빈 상태로 표시한다 |
