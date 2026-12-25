# 채팅 중단 지목·레인 주석 필요성 판정 (2026-12-25)

- 대상 범위: `backend/internal/chat/stop.go` (L 290줄) · `backend/internal/chat/stop_lanes.go` (L 64줄)
- 원장: `docs/comment-policy/ledger.md` L 표 107행 · 108행 — 판정 칸 `—` → `완료`
- 결과: 제거 0줄 · 유지 354줄

## 제거 목록

없음 — 두 파일의 주석 354줄 모두 필요 사유를 한 문장으로 댈 수 있었다.

## 유지 목록

### `backend/internal/chat/stop.go`

- **AC-J9 지목 중단 경로의 도입 근거(파일 머리 블록)** — 지우면 왜 통째 메시지가 아니라 접수 번호로 지목해야 하는지, 전달과 종료를 왜 두 필드로 나누는지, 거절을 왜 큐에 넣지 않는지 모른다(플랫폼 AC-J9 · dlddu/session-platform#301 계약).
- **RequestLaneParent · RequestLaneMonitor** — 두 대화의 레인 값이 키에 실려야 하는 이유(각 레인이 턴 번호를 독립적으로 매긴다).
- **StopIntentTextMax · stopCandidates · stopOutcomesKept** — 각 경계값이 잡히는 이유(한 요청에 대해 사람이 쓰는 한 문장 / 플랫폼 읽기 비용 / 되돌릴 수 없는 테이블의 상한).
- **RequestRunning·Queued·Done·Lost·Expired·Absent·Unidentified·Unknown** — 플랫폼 회신 여섯 상태와 이 서버의 두 상태를 따로 두는 이유(상태마다 사람이 다음에 할 일이 다르다).
- **platformTicket* 상수** — 플랫폼 회신 이름을 그대로 두는 이유(발음이 달라지면 다른 답이 된다).
- **StopDelivered · StopReplayed · StopRefused** — 전달과 종료를 다른 값으로 두는 이유(전달은 종료가 아니다).
- **ErrRequestUnidentified · ErrStopUnsupported · ErrStopUnavailable · ErrStopConflict · ErrStopInvalid** — 같은 실패 안에서 서로 다른 사실이 섞이지 않게 하는 이유.
- **InFlightRequest 의 필드 주석(Key · Lane · MessageID · State · Seq · EndStatus · Stoppable)** — 각 필드가 화면과 전달 경로에서 어떤 사실을 읽히는지(특히 Key 가 레인을 싣는 이유와 Stoppable 을 한 곳에서만 파생하는 이유).
- **RequestList 의 필드 주석(Running · Queued · HandedOver · MonitorObserved · Examined · Bound · Truncated)** — 빈 목록이 서로 다른 두 사실을 구분해야 하는 이유, 그리고 경계 밖을 조용히 덜어내지 않는 이유.
- **StopOutcome 의 필드 주석(Delivery · Reason · Target · Ended · EndStatus · Message)** — 전달과 종료가 섞이면 이 경로가 없던 이유가 사라진다.
- **stopKey · stopRecord · rememberStop · recallStop** — 재시도 답을 안정적으로 만들고 되풀이 전달을 막는 이유(영구 층은 플랫폼 몫).
- **Requests · RequestsWithReceipt · readRequestState · requestFrom · requestFromTarget · withTargetState** — 각 읽기의 비용·경계·소스 규칙(플랫폼이 유일한 회신 원천이고 페이지 경계 밖을 답으로 말하지 않는다).

### `backend/internal/chat/stop_lanes.go`

- **두 레인 병합이 안전한 세 가지(파일 머리 블록)** — 병합을 가능하게 하는 키 설계·소유자 세션 재조회·일방향 다이제스트 각각의 근거.
- **monitorKeyPrefix · monitorKeyDigestLen · monitorRequestKey · parentRequestKey** — 키 형식과 다이제스트 길이가 정해지는 이유(기존 클라이언트 호환, 모니터 재시작 뒤 이전 키가 아무것도 가리키지 않음).
- **stopTarget · ErrRequestNotNamed** — 존재하지 않는 키와 해시된 키를 같은 답으로 뭉치는 이유(존재 여부로 추측하지 못하게 한다).
- **monitorInFlight** — 관측 여부와 인계 건수를 따로 세는 이유(관측되지 않음과 없음이 다르고, 리시피트 없는 턴은 지목할 수 없다).
- **resolveStopTarget** — 소유자의 세션을 다시 읽어 키를 되돌리는 이유(비밀값 없이 위조할 수 없게 한다).

## 다음 패스로 넘어가는 몫

`backend/internal/chat/stop_test.go` (L 184줄 · E 2줄) 은 같은 덩어리의 다음 행이라 합계가 400줄 예산을 넘는다 — 원장 형식의 「파일 소속 유일」 불변식 때문에 행을 쪼개지 않는다.
