# 주석 필요성 판정 — sessions 테넌트 토큰

- 대상: reconciler task `rct_20261106-0001` (모델 `tbm_pocket-aide-comment-necessity`)
- 판정일: 2026-11-06 (원장 행의 판정일) · 원장 행: `docs/comment-policy/ledger.md` L 표면 `backend/internal/sessions/platform.go` · `backend/internal/sessions/token.go` · `backend/internal/sessions/token_test.go`

## 제거 목록

- 없음 — 이 범위의 13줄은 모두 테넌트 경계·토큰 수명 계약이라 코드에 드러나지 않는다.

## 유지 목록

| 주석 묶음 | 유지 사유 한 문장 |
|---|---|
| `platform.go` `WithTokens` doc 3줄 | 토큰이 없으면 호출이 운영자로 처리되고, 있으면 그 토큰의 테넌트로 응답된다 — 테넌트 경계 계약이라 코드에 드러나지 않는다. |
| `token.go` `tokenRenewBefore` doc 2줄 | 갱신 시점을 여유 있게 잡아야 긴 채팅 턴이 만료 임박 토큰에서 시작하지 않는다 — 동시성·수명 계약이다. |
| `token.go` 토큰 출처 경로 doc 1줄 | 토큰이 배포 매니페스트(flux-cd-apps)의 어느 파일에서 오는지 이름으로는 알 수 없다. |
| `token.go` `PlatformAudience` doc 1줄 | session-platform 이 받아들이는 audience 값이라 코드·상수 이름에 드러나지 않는다. |
| `token.go` `ServiceAccountTokens` doc 2줄 | TokenRequest API 로 다른 ServiceAccount 토큰을 발급해야 session-platform 이 그 계정의 테넌트로 본다 — 상대 테넌트 계약이다. |
| `token.go` `TokenSource` doc 1줄 | 클라이언트가 보내는 bearer 토큰의 출처를 정의하는 계약이라 필요하다. |
| `token_test.go` doc 3줄 | 채팅 탭이 자기 테넌트로 session-platform 을 호출하고 만료 임박 토큰을 재사용한다는 전제(테스트가 놓치면 조용히 깨진다)라 유지한다. |
