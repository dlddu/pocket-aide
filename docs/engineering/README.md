# 엔지니어링 문서

제품 문서(`../product/`)와 사용자 여정(`../user-journeys/`)이 「무엇을·왜」를 다룬다면, 이 디렉토리는 「어떻게 만들지」 — 구현 구조, 컴포넌트 간 책임, 플랫폼 제약 — 를 다룬다. 여정·PRD 문서에는 구현 구조를 적지 않고 이 디렉토리의 문서로 링크한다.

| 문서 | 다루는 것 | 관련 PRD | 상태 |
|---|---|---|---|
| [`android-app.md`](./android-app.md) | 안드로이드 앱 이식 — 모듈 구조, 디자인 토큰 공유, OIDC·토큰 저장, FCM 푸시, CI, 남은 이식 순서 | PRD-3, PRD-4, PRD-10, PRD-12 | 초안 (v0.1) |
| [`keyboard-voice-input.md`](./keyboard-voice-input.md) | 키보드 확장의 음성 입력 — 본 앱이 녹음·인식하고 App Group으로 결과를 넘기는 구조 | PRD-9 AC5, PRD-7 AC2·AC6 | 초안 (v0.2) |
| [`session-tab-controls-ios.md`](./session-tab-controls-ios.md) | 세션 탭 제어(아카이브 확인·상태 새로고침·스킬 새로고침·그만두기)의 iOS 지원·검증·배포 한계와 재개할 때 옮길 것 | PRD-11 AC8, AC14~AC16 | 기록 (2026-12-23) |
