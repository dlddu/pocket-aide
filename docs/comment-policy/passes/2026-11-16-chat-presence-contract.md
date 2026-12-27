# 2026-11-16 — 채팅 화면 접속 상태(presence) 계약 주석 필요성 판정

- **task**: `tbm_pocket-aide-comment-necessity` / `rct_20261106-0001`
- **기준 커밋**: `242f5ba` (줄 번호는 이 커밋 기준)
- **범위**: 원장 `—` 행 L 4행 52줄 — `backend/internal/chat/presence.go` 23줄 · `backend/internal/chat/presence_test.go` 7줄 · `backend/internal/handlers/chat_presence.go` 8줄 · `backend/internal/handlers/chat_presence_test.go` 14줄.
- **결과**: 제거 0줄 · 유지 52줄. 비주석 변경은 없다.

## 제거

없음 — 이 범위의 주석은 모두 필요 사유를 댈 수 있다.

## 유지

| 자리 | 주석 | 필요 사유 |
| --- | --- | --- |
| `backend/internal/chat/presence.go` 8–15 | `PresenceTTL` doc — 15초 폴링 주기 · 세 번의 유예 · 이보다 짧으면 정상 폴링 사이에서 깜빡이고 길면 떠난 사람을 계속 있는 것으로 보고한다 | TTL 값이 왜 그 값인지(앱 폴링 주기와 유예 횟수) — 지우면 임의로 30초나 5분으로 바꾸는 사람이 생긴다 |
| `backend/internal/chat/presence.go` 18–20 | 「answers "is the user looking at the chat screen right now?" from the chat reads the screen already makes — nothing in the apps has to send a heartbeat (PRD-1 AC8)」 | presence 가 앱의 읽기에서만 나온다는 사실과 별도 heartbeat 이 없다는 것 — 지우면 앱에 heartbeat 을 넣거나 읽기 외의 신호를 오염시키는 변경이 생긴다 |
| `backend/internal/chat/presence.go` 22–25 | 「process memory, not a table: the value dies within a minute, every poll would be a write, and the backend runs one replica. A replaced pod starts empty and reports absent until the next poll, which errs toward "not there" rather than inventing a presence」 | 저장소를 테이블로 두지 않은 이유(폴록마다 쓰기 · 단일 복제 · 교체된 파드는 비어 있다) — 지우면 지속 저장을 요구하거나 다중 복제 상태 공유를 앞다루는 사람이 생긴다 |
| `backend/internal/chat/presence.go` 32, 35 | `NewPresence`·`NewPresenceWithClock` doc | doc 수준(exported 선언) — 지우면 생성자 두 개의 차이(시간을 어디서 읽는가) 를 알 수 없다 |
| `backend/internal/chat/presence.go` 40 | `State` doc 「what a caller learns about a user's chat screen (PRD-12 AC22)」 | doc 수준(exported 선언) — 호출자에게 무엇이 보이는지(콘텐츠 없이 상태만) 를 고정한다 |
| `backend/internal/chat/presence.go` 43–44 | `LastSeenAt` doc 「the unix second of the most recent chat read, or nil when this process has never seen one」 | 값의 단위(unix second)와 「없음」의 표현(nil) — 지우면 0 과 「관측 없음」을 구분하지 못해 처음 온 사용자를 오래된 것으로 본다 |
| `backend/internal/chat/presence.go` 49 | `Touch` doc 「records that userID's chat screen just read the conversation」 | doc 수준(exported 선언) — 읽기 이벤트만 presence 를 갱신한다는 계약을 고정한다 |
| `backend/internal/chat/presence.go` 59 | `State` doc 「reports whether userID read the chat screen within PresenceTTL」 | doc 수준(exported 선언) — 판정 기준이 TTL 안의 읽기라는 것을 고정한다 |
| `backend/internal/chat/presence_test.go` 10–11 | 「a chat read makes the user present, and presence expires one TTL after the last read — per user, so one screen does not vouch for another」 | 판정 기준(읽기 후 TTL 경과로 소멸 · 사용자별) — 지우면 테스트가 전역 presence 나 마지막 읽이 기준을 검증해 회귀를 잡지 못한다 |
| `backend/internal/chat/presence_test.go` 32–33 | 「One idle poll interval later the screen is still present; two idle intervals (a dropped poll) too; past the TTL it is not」 | 유예가 두 번의 폴링까지라는 경계 — 지우면 TTL 경계값을 바꾸는 사람이 테스트를 통과시키면서 회귀를 만든다 |
| `backend/internal/chat/presence_test.go` 51 | 「A later read brings it back without any reset in between」 | 재접근이 presence 를 되살린다 — 지우면 presence 갱신 경로를 지운 구현이 통과한다 |
| `backend/internal/chat/presence_test.go` 58–59 | 「A nil tracker (a server built without one) answers absent rather than panicking: presence is not load-bearing for the chat screen itself」 | nil 안전과 presence 가 핵심 경로가 아니라는 사실 — 지우면 presence 를 필수로 만드는 변경이 테스트를 통과시키면서 채팅 화면을 깨뜨린다 |
| `backend/internal/handlers/chat_presence.go` 9 | `ChatPresenceReader` doc 「reports whether a user is on the chat screen」 | doc 수준(exported 선언) — 지우면 인터페이스가 무엇을 답하는지 알 수 없다 |
| `backend/internal/handlers/chat_presence.go` 14–16 | 「handles GET /api/external/chat-presence: whether the user who registered this caller is looking at the chat screen right now (PRD-12 AC22)」 | 라우트의 주소와 응답 대상 — 지우면 호출자가 질문할 대상(등록한 사용자) 을 다른 사람으로 오해해 라우트를 다른 의미로 구현한다 |
| `backend/internal/handlers/chat_presence.go` 18–20 | 「The subject is that registration, not a parameter — the same attribution as every other caller route (AC2) — and the answer carries no conversation content, only whether and when the screen last read it」 | 주어가 파라미터가 아니라 등록인이라는 사실과 응답에 대화 내용이 없다는 것 — 지우면 타인 상태를 조회하거나 대화 내용을 흘리는 구현이 통과한다 |
| `backend/internal/handlers/chat_presence_test.go` 24–25 | 「wires the user-facing chat read and the caller-facing presence read onto one router, so a test can poll as the app and then ask as homelab-k3s-mcp does」 | 테스트 하네스가 양쪽 경로를 한 라우터에 잇는 이유 — 지우면 테스트가 다른 배선으로 통과해 실제 배선 오류를 잡지 못한다 |
| `backend/internal/handlers/chat_presence_test.go` 74–75 | 「the caller learns the presence of the user who registered it — the chat screen's own poll is the signal, and it expires one TTL later」 | 판정 기준(등록한 사용자의 존재 · 앱 폴링이 신호 · TTL 뒤 만료) — 지우면 테스트가 다른 주체나 다른 만료 규칙을 검증한다 |
| `backend/internal/handlers/chat_presence_test.go` 92 | 「bob's caller sees bob, who has not opened the chat screen」 | 판정 기준(등록 주체 = 보이는 주체) — 지우면 타인 presence 를 놓치는 회귀가 통과한다 |
| `backend/internal/handlers/chat_presence_test.go` 97–98 | 「Still present across one dropped idle poll, absent past the TTL, and the last read stays readable so a caller can tell "just left" from "never here"」 | 유예 경계와 「직전에 떠났다」 와 「처음부터 없었다」 의 구분 — 지우면 마지막 읽기 제공을 빼도 테스트가 통과한다 |
| `backend/internal/handlers/chat_presence_test.go` 110 | 「The screen coming back makes the user present again」 | 재접근 → 존재 복귀 — 지우면 복귀 경로가 사라져도 통과한다 |
| `backend/internal/handlers/chat_presence_test.go` 117–119 | 「The route sits behind the same caller middleware as every other /api/external route: no key, an unknown key, a revoked key and an OIDC token are all 401, and it never takes a user as a parameter」 | 인증 계약(무키·미등록키·폐기키·OIDC 토큰 모두 401 · 사용자 파라미터 없음) — 지우면 인증 우회나 사용자 파라미터 추가가 통과한다 |
| `backend/internal/handlers/chat_presence_test.go` 138–139 | 「homelab-k3s-mcp reaches this route with its projected ServiceAccount token, the same credential as the notification route (PRD-12 AC15·AC16)」 | 실제로 이 경로를 부르는 주체와 자격 증명 — 지우면 다른 자격 증명으로 바꾸거나 인증을 약화시키는 변경이 통과한다 |
