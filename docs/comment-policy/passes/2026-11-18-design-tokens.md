# 2026-11-18 — 디자인 토큰의 기준 경계·분할 주석 필요성 판정

- **task**: `tbm_pocket-aide-comment-necessity` / `rct_20261128-0001`
- **기준 커밋**: `2ba88b4` (줄 번호는 이 커밋 기준)
- **범위**: 원장 `—` 행 L 1행 7줄 — `android/app/src/main/java/com/dlddu/pocketaide/designsystem/DesignTokens.kt`
- **결과**: 제거 0줄 · 유지 7줄. 비주석 변경은 없다.

## 제거

없음.

## 유지

| 자리 | 주석 | 필요 사유 |
| --- | --- | --- |
| `DesignTokens.kt` (줄 미상) | 「the one width boundary between the narrow and the wide layout … read from the window's own available width, never from a device or orientation query」 | 600dp 경계가 기기·방향 질의가 아니라 창 가용 폭에서 읽힌다는 계약 — 지우면 접힌 폰·분할 창· unfolds 폴더블이 같은 폭을 다른 레이아웃으로 갈라 그 경계가 무의미해진다 |
| `DesignTokens.kt` 107 | 「docs/design-system/tokens.md §6.2 — a wide layout's two panes」 | 넓은 레이아웃 두 칸의 정본이 저장소 문서 §6.2 라는 사실 — 지우면 값의 근거를 레포 안에서 찾을 곳이 없어진다 |
| `DesignTokens.kt` 109 | 「ratio is 1:1; each pane takes this share of the width」 | `paneWeight` 가 1f 인 이유(두 칸이 1:1 로 나뉜다) — 지우면 가중치를 임의로 바꾸어 두 칸이 어긋난다 |
