# 2026-11-06 — 세션 플랫폼 테넌트 토큰 호출 주석 필요성 판정

- **task**: `tbm_pocket-aide-comment-necessity` / `rct_20261106-0001`
- **기준 커밋**: `242f5ba` (줄 번호는 이 커밋 기준)
- **범위**: 원장 `—` 행 L 3행 20줄 — `backend/internal/sessions/platform.go` 10줄 · `backend/internal/sessions/token.go` 7줄 · `backend/internal/sessions/token_test.go` 3줄.
- **결과**: 제거 0줄 · 유지 20줄. 비주석 변경은 없다.

## 제거

없음 — 이 범위의 주석은 모두 필요 사유를 댈 수 있다.

## 유지

| 자리 | 주석 | 필요 사유 |
| --- | --- | --- |
| `backend/internal/sessions/platform.go` 34–36 | 「makes every call carry a bearer token from tokens, so the platform answers as that token's tenant. Without it the call has no Authorization header and the platform treats it as the operator」 | 토큰을 붙였을 때와 안 붙였을 때 플랫폼이 누구로 답하는지가 다름 — 지우면 테넌트 격리를 깨뜨릴 수 있다는 사실을 모르고 Authorization 헤더를 빼는 사람이 생긴다 |
| `backend/internal/sessions/platform.go` 42–43 | 「POSTs a binary body — one chat photo — to the platform (session-platform AC-J5's attachment endpoint)」 | 이 호출이 무엇을 올리는지(이진 본문 한 장의 채팅 사진)와 어디로 보내는지 — 지우면 이 메서드가 텍스트를 보낸다고 가정해 본문을 문자열로 다루는 사람이 생긴다 |
| `backend/internal/sessions/platform.go` 45–48 | 「separate from Do because Do takes the body as bytes: a 10 MiB photo held whole in memory for every send is the allocation this avoids. The body is streamed from whatever the caller opened, and the answer is metadata only, so nothing of the file's content is read back here or logged」 | `Upload` 을 따로 둔 이유(10 MiB 사진을 통째로 메모리에 올리지 않음)와 스트리밍·메타데이터만 반환·내용 미로깅이라는 제약 — 지우면 사진을 통째로 읽어 메모리에 올리는 구현으로 되돌리고 파일 내용을 로그에 새는 변경이 통과한다 |
| `backend/internal/sessions/token.go` 18 | `PlatformAudience` doc 「the audience session-platform accepts tenant tokens for」 | exported 선언 doc 수준 — 지우면 토큰을 만들 때 어떤 audience 를 넣어야 세션 플랫폼이 받는지 알 수 없다 |
| `backend/internal/sessions/token.go` 23–24 | 「renews well before expiry so a long chat turn never starts on a token about to lapse」 | 만료 임박 전에 갱신하는 이유(긴 채팅 턴이 임박 토큰으로 시작하지 않게) — 지우면 만료 직전 갱신으로 바꾸는 사람이 생긴다 |
| `backend/internal/sessions/token.go` 28 | `TokenSource` doc 「supplies the bearer token a Client sends」 | doc 수준(exported 선언) — Client 가 보낼 bearer 토큰의 출처를 설명해 구현체가 무엇을 채워야 하는지 알린다 |
| `backend/internal/sessions/token.go` 33–35 | 「issues tokens for another ServiceAccount through the TokenRequest API, so session-platform sees that account's tenant (flux-cd-apps apps/pocket-aide/session-platform-tenant-accounts.yaml)」 | 다른 ServiceAccount 의 토큰을 TokenRequest 로 발급한다는 사실과 그 결과 플랫폼이 어느 테넌트로 보는지, 그리고 그 계정 정의가 있는 파일 — 지우면 토큰 발급 대상 계정을 잘못 고르거나 자체 토큰만 쓰는 구현이 된다 |
| `backend/internal/sessions/token_test.go` 15–17 | 「The chat tab calls session-platform as its own tenant: a TokenRequest token for its ServiceAccount, audience session-platform, reused until it is close to expiring」 | 이 테스트가 재현하는 호출 형태(자체 ServiceAccount · audience · 만료 임박까지 재사용) — 지우면 테스트가 다른 자격 증명을 재현해 테스트가 통과하는데 제품 동작이 틀리는 상태가 된다 |
