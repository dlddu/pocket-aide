# 엔지니어링 문서

제품 문서(`../product/`)와 사용자 여정(`../user-journeys/`)이 「무엇을·왜」를 다룬다면, 이 디렉토리는 「어떻게 만들지」 — 구현 구조, 컴포넌트 간 책임, 플랫폼 제약 — 를 다룬다. 여정·PRD 문서에는 구현 구조를 적지 않고 이 디렉토리의 문서로 링크한다.

| 문서 | 다루는 것 | 관련 PRD | 상태 |
|---|---|---|---|
| [`android-app.md`](./android-app.md) | 안드로이드 앱 이식 — 모듈 구조, 디자인 토큰 공유, OIDC·토큰 저장, FCM 푸시, CI, 남은 이식 순서 | PRD-3, PRD-4, PRD-10, PRD-12 | 초안 (v0.1) |
| [`android-direct-update.md`](./android-direct-update.md) | Play 스토어를 열지 않는 안드로이드 업데이트 — 서명 경로, 요청 흐름, 켜기 전에 정할 정책 | PRD-12 | 구현됨 · 운영 꺼짐 |
| [`keyboard-voice-input.md`](./keyboard-voice-input.md) | 키보드 확장의 음성 입력 — 본 앱이 녹음·인식하고 App Group으로 결과를 넘기는 구조 | PRD-9 AC5, PRD-7 AC2·AC6 | 초안 (v0.2) |
