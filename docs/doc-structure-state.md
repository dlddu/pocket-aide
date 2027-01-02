# 문서 구조 상태 추적

> 마지막 검증: 2026-10-05 (화면 mockup 탭바 새 구성·`screen-approval` 추가 후)
> 검증 기준: user-journey-writer · journey-mockup-builder 규약 (design-doc-structure-validator 부재로 수동 점검)
> 대상: pocket-aide 레포

---

## 현재 상태 요약

- **정의된 가치 (참조)**: 9개 (V1 ~ V9) — `docs/product/values.md`
- **사용자 여정**: **3개** (`JRN-affirmation-daily-exposure` V4, `JRN-ci-push-to-ack` V9, `JRN-approval-push-to-decision` V9) — V1, V2, V3, V5, V6, V7, V8은 여정 미정의
- **여정 mockup**: **2개** — 여정 2 / 2 ✅, 둘 다 `check_mockup.py` 실패 0
- **화면 mockup**: 14개 (모두 `_index.md`에 매핑됨)
  - 가치 매핑됨: 13 / 13 ✅
  - 여정 매핑됨: **5 / 13**: `screen-affirmations`, `screen-affirmations-priority-edit`, `screen-widget`(V4 측면만), `screen-pr-monitor-push`, `screen-pr-monitor-history`
  - 디자인 시스템 매핑됨: 13 / 13 ✅
  - 다크 갤러리 반영: 13 / 13 ✅
- **허브·리더**: `docs/index.html`(허브), `docs/reader.html`(문서 리더 — `STP-*` 앵커, 문서 → mockup 링크)
- **디자인 시스템**: 토큰 · 컴포넌트 · 패턴 작성됨 ✅
- **건강 상태**: 🟡 **여정 커버리지 2/9 가치. 구조(식별자·여정 mockup·허브·리더)는 갖춰짐.**

---

## 디렉토리 구조 (현재)

```
docs/
├── index.html                      ← 허브
├── reader.html                     ← 문서 리더 (?doc=<docs 기준 경로>)
├── doc-structure-state.md          ← 이 문서
├── product/                        ✅ 가치·PRD (상태 추적: product/doc-tracker/)
├── user-journeys/                  🟡 3개 (V4, V9 ×2)
│   ├── README.md
│   ├── JRN-affirmation-daily-exposure.md
│   ├── JRN-ci-push-to-ack.md
│   └── JRN-approval-push-to-decision.md
├── journeys/                       🟡 여정 mockup 3개
│   ├── JRN-affirmation-daily-exposure/index.html
│   ├── JRN-ci-push-to-ack/index.html
│   └── JRN-approval-push-to-decision/index.html
├── design-system/                  ✅ tokens · components · patterns
└── mockups/                        ✅ 화면 mockup 14개 + _index.md(SSOT)
```

---

## 연결 매트릭스

### 가치 → 여정 → 여정 mockup / 화면 mockup

| 가치 | 여정 | 여정 mockup | 화면 mockup | 상태 |
|------|------|-------------|-------------|------|
| V1 | (미정의) | - | screen-chat-voice, screen-scratchpad, screen-shortcut-capture | 🟡 여정 부재 |
| V2 | (미정의) | - | screen-chat-voice, screen-shortcut-capture, screen-keyboard-extension | 🟡 여정 부재 |
| V3 | (미정의) | - | screen-scratchpad, screen-todo-personal, screen-todo-work | 🟡 여정 부재 |
| V4 | `JRN-affirmation-daily-exposure` | ✅ 5/5 단계 | screen-affirmations, screen-affirmations-priority-edit, screen-widget | ✅ |
| V5 | (미정의) | - | screen-chat-text, screen-chat-voice, screen-keyboard-extension | 🟡 여정 부재 |
| V6 | (미정의) | - | screen-widget | 🟡 여정 부재 (위젯의 V4 측면만 매핑됨) |
| V7 | (미정의) | - | screen-keyboard-extension | 🟡 여정 부재 |
| V8 | (미정의) | - | screen-routines | 🟡 여정 부재 |
| V9 | `JRN-ci-push-to-ack` | ✅ 4/4 단계 | screen-pr-monitor-push, screen-pr-monitor-history | ✅ (열린 PR 목록 여정은 AC2~5 구현 후) |
| V9 | `JRN-approval-push-to-decision` | ✅ 4/4 단계 · 분기 상태 13 | screen-approval | ✅ |

### 화면 mockup → 디자인 시스템

| Mockup | 패턴 | 토큰 영역 | 상태 |
|--------|------|-----------|------|
| screen-chat-text | 채팅 화면 (§2) | AI 채팅 | ✅ |
| screen-chat-voice | 음성 모드 다크 (§4) | 음성 모드 다크 | ✅ |
| screen-scratchpad | 영역 화면 + 분류 흐름 (§1+§8) | 임시공간 | ✅ |
| screen-todo-personal | 영역 화면 + 리스트 섹션 (§1+§3) | 개인 | ✅ |
| screen-todo-work | 영역 화면 + 리스트 섹션 (§1+§3) | 회사 | ✅ |
| screen-routines | 영역 화면 + 카드 진행률 (§1+§5) | 루틴 | ✅ |
| screen-affirmations | 영역 화면 + 다짐 회전 (§1+§7) | 다짐 | ✅ |
| screen-affirmations-priority-edit | 영역 화면(다짐) + 편집 시트 (§1+§9) | 다짐 | ✅ |
| screen-shortcut-capture | 시스템 통합 잠금화면 (§6.1) | 시스템 통합 | ✅ |
| screen-widget | 시스템 통합 위젯 (§6.2) | 시스템 통합 + 영역 강조색 차용 | ✅ |
| screen-keyboard-extension | 시스템 통합 키보드 (§6.3) | 시스템 통합 + sage 액센트 | ✅ |
| screen-pr-monitor-push | 시스템 통합 잠금화면 (§6.1) | 시스템 통합 + §1.11 인디고 | ✅ |
| screen-pr-monitor-history | 영역 화면 + 리스트 섹션 (§1+§3) | PR 모니터 (§1.11) | ✅ |

상세 컴포넌트 매핑은 `mockups/_index.md` 참조.

---

## 위험 진단

### 🟡 사용자 여정 부분 작성
- 여정 3개(V4, V9 ×2). V1, V2, V3, V5, V6, V7, V8을 다루는 여정 미작성.
- 화면 mockup 8개의 `_index.md` "여정" 항목은 `(미정의)`.

### 🟡 여정 mockup의 디자인 시스템 밖 값
- 홈 화면 벽지·앱 아이콘 색은 §1.8 규칙(iOS 컨벤션 차용)에 따름.

### 🟢 화면 mockup의 외부 의존
- 화면 mockup 14개는 Tailwind CDN에 의존(README에 명시된 의도적 선택). 여정 mockup은 외부 의존 없음.

### 🟢 임의 스타일 mockup
- 각 mockup이 인라인 `<style>`을 갖지만 모두 `tokens.md` 영역 토큰의 값을 사용.
- `mockups/_template.md`는 2026-09-30 삭제(정본 `tokens.md`).

### ⚫ 가치 미정의
- 해당 없음. ✅ V1~V9 정의됨.

---

## 위험 우선순위와 권장 대응

| 순위 | 위험 | 권장 작업 |
|-----|------|----------|
| 1 | 나머지 가치의 여정 부재 (V1·V2·V3·V5·V6·V7·V8) | `user-journey-writer`로 `JRN-*.md` 추가 → `journey-mockup-builder`로 여정 mockup → 허브·`_index.md` 반영. |
| 2 (미래) | mockup HTML 인라인 스타일 자동 검증 | mockup의 `:root` 값이 `tokens.md`와 일치하는지 자동 비교. |

---

## 변경 이력

| 시점 | 변경 내용 | 이전 → 이후 |
|------|-----------|-------------|
| 2026-05-06 | 초기 검증 + 상태 추적 문서 생성 | (없음) → 위험 3건(🔴) 식별 |
| 2026-05-06 | 표준 구조로 마이그레이션 (디렉토리 분리, `pocketaide-` prefix 제거, mockup 파일명 `screen-*` 규칙으로 변경, 내부 참조 일괄 갱신) | 평탄 구조 → 표준 구조 |
| 2026-05-06 | `mockups/_index.md` 정식 매핑 작성 (단일 진실 원천) | mockup 매핑이 README에 분산 → `_index.md`로 단일화. 가치/PRD 매핑 완료, 여정/디자인시스템은 미정의 명시 |
| 2026-05-06 | `user-journeys/`, `design-system/` 디렉토리 + placeholder README 생성 | 디렉토리 부재 → 다음 작업 위한 골격 마련 |
| 2026-05-06 | **디자인 시스템 작성**: `tokens.md`(영역 6종 + 다크 + 시스템 통합), `components.md`(22개), `patterns.md`(8개), README 정식 갱신 | 🟡 디렉토리만 → 🟢 정식 시스템. mockup 10개 모두 시스템 식별자로 매핑됨. |
| 2026-05-07 | **PRD-9 재작성에 따른 mockup·인덱스 동기화**: `screen-keyboard-extension.html`을 명령 칩 UI → 전면 대화 UI 버전으로 재제작. `_index.md`의 키보드 항목을 가치(V2/V5/V7), PRD/AC 매핑(PRD-9 AC2~6, AC9, AC10, AC12 + PRD-7 AC6), 컴포넌트 목록(ChatBubble·PillButton·Composer 변형 차용, KeyboardKey 미사용) 갱신. PRD-7 row를 "키보드 mockup이 AC6을 시각화"로 갱신. V5 커버리지 mockup에 keyboard-extension 추가. | 🟢 → 🟢 (정합성 유지) |
| 2026-05-07 | **첫 사용자 여정 추가**: `journey-affirmation-seeker-daily-exposure.md`(V4 단일 가치, S1~S5) 작성. `mockups/_index.md`의 `screen-affirmations`(S1·S2·S3·S5)와 `screen-widget`(S4·S5, V4 측면) 여정 매핑 채움. V6 측면은 미정의로 남김. user-journeys/README.md 진행 상황 갱신. | 🔴 여정 0개 → 🟡 여정 1/예상5+. mockup 여정 매핑 0/10 → 2/10 |
| 2026-05-09 | **V4 여정 S2 편집 액션 시각화 mockup 추가**: 새 mockup `screen-affirmations-priority-edit.html` 신설 (추가 직후 시트 자동 노출, 3-tier 단일 선택). design-system 보완: `components.md` §9 "오버레이" 신설 (`Sheet` + 하위 `Backdrop`/`Handle`), §10 매트릭스에 Sheet 행, §4 `FilterPills` 의미 확장(단일 선택형 옵션); `patterns.md` §9 "편집 시트 패턴" 신설. `_index.md` 새 엔트리 + screen-affirmations의 AC2/AC3 라벨 정정 (PRD-5와 일치). `mockups/index.html` 11번 카드 추가. | 🟡 V4 S2 시각화 검증 위험 → ✅ 해소. mockup 10→11, 컴포넌트 22→23, 패턴 8→9, 여정 매핑 2/10→3/11. |
| 2026-09-29 | **여정 mockup 체계 도입 + 정합성 정리**: 여정 식별자 전환(`affirmation-seeker:daily-exposure` → `JRN-affirmation-daily-exposure`, S1~S5 → `STP-*` 슬러그), 여정 문서를 `user-journey-writer` 템플릿으로 재구성·파일명 변경. 여정 mockup `journeys/JRN-affirmation-daily-exposure/index.html` 신설(5단계·분기 상태 5개·외부 의존 없음). 문서 리더 `reader.html`, 허브 `index.html`(기존 `./mockups/` 리다이렉트 대체) 신설. `_index.md` AC 오기 3건(scratchpad·todo-work·shortcut-capture)·`GroupCard` 명칭·여정 참조 정정, 여정 mockup 항목 추가. `mockups/README.md` 13화면 기준 갱신. V9·PR 모니터 2화면 반영(5/13~5/20 변경분 추적 누락 보정). | 여정 mockup 0 → 1, 허브·리더 없음 → 있음, 여정 식별자 순번 → 슬러그 |
| 2026-09-29 | **V9 여정 추가**: `JRN-ci-push-to-ack`(4단계, 분기 7개) 작성 + 여정 mockup `journeys/JRN-ci-push-to-ack/`. `_index.md`에 여정 mockup 항목·PR 모니터 두 화면의 여정 매핑 추가, 허브·user-journeys/README 갱신. PRD-10과 구현의 차이 2건(CI 시작 푸시, 그룹 모두 확인)과 PR 링크 위치 불일치 발견·기록. | 여정 1 → 2, 화면 mockup 여정 매핑 3/13 → 5/13 |
| 2026-09-29 | **`JRN-ci-push-to-ack` v0.2 — PRD-10 개정 동기화**: 그룹 "모두 확인"을 AC14로 연결, 외부 지연 분기를 「시작 시점 푸시 없음」으로 수정(#62). 여정 mockup `STP-push-glance/in-progress`를 CI 시작 알림 → 알림 없는 잠금 화면으로 교체, 메모의 「PRD 미반영」 문구 제거. `_index.md` 분기 설명 갱신. 단계·상태 식별자 변경 없음. 하네스 위반 0. | PRD-10 불일치 2 → 0 |
| 2026-09-30 | **V4 여정 실제 동작 정합**: `JRN-affirmation-daily-exposure` v0.3 — 문장 입력과 우선순위 선택이 한 시트인 실제 앱에 맞춰 `STP-set-priority`를 `STP-add-affirmation`에 합침(폐기). "시트 취소 시 보통으로 저장" 가정과 이를 알리던 토스트 상태 제거 → 토스트 컴포넌트 미정의 위험 해소. 분기 상태: `cancelled`, `scratchpad-priority` 추가, `default-priority` 제거. `screen-affirmations-priority-edit`가 별도 시트 흐름으로 그려진 차이를 `_index.md`에 기록. | 단계 5 → 4, 토스트 위험 해소 |
| 2026-09-30 | **목업 정리 + 다크 갤러리 동기화**: `screen-affirmations`에 남은 TTS 스피커 버튼 5개 제거(#35 누락분). `screen-affirmations-priority-edit`에 생성 모드 프레임 추가(시트 한 장 — 문장 입력 + 노출 빈도), 편집 프레임의 "방금 추가됨" 상태 줄 제거. `screen-pr-monitor-history`와 여정 mockup `JRN-ci-push-to-ack`: PR 링크 칩을 row → PR 그룹 헤더로 옮김, 화면 mockup 미확인 그룹 헤더에 "모두 확인" 추가(`components.md` history-group 정의·구현과 일치). `mockups-dark.html`: 다짐·우선순위 시트 재변환, PR 모니터 2화면 추가(13/13), 깨진 모달 부제(META) 복구. 라이트 갤러리 PR 카드 색을 §1.11 인디고로. `_template.md` 삭제, `values.md` 소유자 표기 정리. `_copy-map.md` 검산 ok, 여정 하네스 위반 0. | 다크 갤러리 11/13 → 13/13, PR 링크 위치 불일치·`_template.md` 위험 해소 |
| 2026-10-01 | **구현↔목업 매핑에 투두 탭 등록**: `_impl-map.md`에 `Todos/` 3파일 추가(`TodoListView` 화면 — `screen-todo-personal`·`screen-todo-work`, `TodoEditSheet` 목업 없음, `TodoListViewModel` 비렌더링), `PlaceholderTab`에서 투두 목업 제거, `RootView` 탭 바 대응 목업에 투두 2장 추가. `_copy-map.md` 표 A +18행 · 표 B +65행(투두 카피 drift: 구현 대기 — 날짜/마감 기준 섹션·필터·마감 카운트·P1 표기, 목업 대기 — 빈 상태·삭제·개인 검색). #53 이후 깨져 있던 `_impl-map` 검산 복구. | `_impl-map`·`_copy-map` 검산 실패 → ok |
| 2026-10-01 | **루틴 시트 프레임 추가**: `screen-routines`에 「루틴 추가」(이름·반복 주기 세그먼트·매월 스테퍼·단계 입력)·「단계 추가」(기존 단계 삭제·새 단계) 두 시트 프레임과 프레임 캡션을 더하고 `mockups-dark.html` 루틴 본문에 같은 프레임을 다크 토큰으로 반영. 구현(`RoutineSheets.swift`, #88)이 먼저 있던 상태를 목업이 그리게 했다. `_copy-map.md` 표 A `목업 대기` 12행 → `일치`, 표 B 19행 신설, `_impl-map.md`·`_index.md`(세 프레임·§9 편집 시트) 갱신. 세 검산 ok, 여정 하네스 위반 0. | 카피 `목업 대기` 46 → 34 |
| 2026-10-01 | **목록 탭 빈 상태 프레임 추가**: `screen-affirmations`(히어로 자리 안내 카드)·`screen-routines`·`screen-scratchpad`(미분류 배지 0·탭 배지 숨김)·`screen-todo-personal`(요약 0·필터 칩 없음)에 「빈 상태」 프레임과 프레임 캡션을 더하고 `mockups-dark.html` 네 본문에 같은 프레임을 다크 토큰으로 반영. 구현(`AffirmationsView`·`RoutinesView`·`ScratchpadView`·`TodoListView`)의 빈 상태 문구가 먼저 있던 상태를 목업이 그리게 했다. `_copy-map.md` 표 A `목업 대기` 5행 → `일치`, 표 B 14행 신설, `_index.md`·README 갱신. 세 검산 ok. | 카피 `목업 대기` 34 → 29 |
| 2026-10-04 | **PR 모니터 이력 빈 상태·오류 프레임 추가**: `screen-pr-monitor-history`에 「빈 상태」(이력 0건 — 가운데 안내 두 줄)·「오류」(첫 조회 실패 — 제목·오류 설명·다시 시도) 프레임과 프레임 캡션(목록·빈 상태·오류)을 더하고 `mockups-dark.html` PR 모니터 본문에 같은 프레임을 다크 토큰으로 반영. 구현(`PRMonitorView`)의 빈·오류 상태 문구가 먼저 있던 상태를 목업이 그리게 했다. `_copy-map.md` 표 A `목업 대기` 4행 → `일치`(29 → 25), 표 B 8행 신설, `_index.md`·README 갱신. 세 검산 ok. | 카피 `목업 대기` 29 → 25 |
| 2026-10-04 | **통합 위젯 다짐 슬라이스 상태 추가**: `screen-widget`에 「다짐 슬라이스 상태」 변형(다짐 0건·미로그인·조회 오류 — 라벨·펄스 점은 그대로, 다짐 문장 자리에 안내 문구 잉크 55%)을 더하고 `mockups-dark.html` 위젯 본문에 같은 변형을 반영. 구현(`AffirmationSection`)의 세 상태 문구가 먼저 있던 상태를 목업이 그리게 했다. `_copy-map.md` 표 A `목업 대기` 3행 → `일치`(25 → 22), 표 B 7행 신설, `_index.md`·README 갱신. 세 검산 ok. | 카피 `목업 대기` 25 → 22 |
| 2026-10-05 | **V9 「결정」 여정 추가**: `JRN-approval-push-to-decision`(4단계, 분기 8개, PRD-12 목표 동작 기준) 작성. PRD-12가 구현 전이고 승인 탭이 들어갈 하단 탭 바가 화면 mockup에 없어 여정 mockup은 `user-journeys/README.md` 「여정 mockup 예외」에 등재(재검토: 화면 mockup 탭 바 갱신 시). 허브 여정 표·가치 커버리지, README 작성된 여정 표 갱신. | 여정 2 → 3, V9 여정 2개(1개 mockup 예외) |
| 2026-10-05 | **`JRN-approval-push-to-decision` 여정 mockup 추가**: `journeys/JRN-approval-push-to-decision/`(4단계, 분기 상태 13). 「여정 mockup 예외」 등재 해제, `_index.md` 여정 mockup 항목·허브 링크 추가. 승인 화면은 `tokens.md` §1.11 팔레트 차용(제약 개정)과 §7 탭바 하단 노출 구성(승인 탭 추가·임시공간 「더 보기」, 순서는 제안)을 먼저 반영한 뒤 그렸다. 화면 mockup 탭바와 승인 탭 화면 mockup은 후속. | 여정 mockup 2 → 3, 예외 0 |
| 2026-10-05 | **화면 mockup 정리 (PRD-12 후속)**: 탭바가 있는 화면 mockup 8개 + 다크 갤러리를 `tokens.md` §7 하단 노출 구성(다짐 · PR 모니터 · 승인 · 채팅 · 더 보기)으로 교체 — 「더 보기」 안 화면은 「더 보기」 활성. `screen-approval`(14, 8프레임) 신설·라이트/다크 갤러리 카드 추가. `screen-scratchpad`에 「더 보기 — 미분류 배지」 프레임(PRD-4 AC5 개정), `screen-widget`에 여섯 번째 영역·임시 공간 슬라이스 상태(PRD-8 AC9). `_index.md`·README·갤러리 수치(13 → 14 화면, 5 → 6영역) 갱신. 앱 구현(`RootView` 탭 구성) 반영 전이라 `_copy-map`·`_structure-map` 대조는 소관 자동화 몫. | 화면 mockup 13 → 14 |
| 2026-10-23 | **세션 화면 mockup 추가 + 탭 바 개정 (PRD-11)**: `screen-sessions`(13 프레임 — 목록·빈 상태·오류·새 세션·띄우는 중·타입 목록 실패·상세 전송 직후·응답 중·쉘·아카이브됨·세션 동작·삭제 확인·아카이브 꺼짐)와 다크 갤러리 변형(승인 라이트↔다크 차분에서 뽑은 치환 규칙). `tokens.md` §1.11 사용 범위에 세션 화면, §7 탭 9 「세션」·하단 노출 다짐·PR 모니터·승인·세션·더 보기(채팅은 「더 보기」로). `components.md` `Card.session-card`, `patterns.md` §9-1 에이전트 세션. 탭 바가 있는 화면 mockup 10장·다크 갤러리·`JRN-approval-push-to-decision` 탭 바 갱신(채팅 화면은 「더 보기」 활성, 임시공간 「더 보기」 목록 첫 항목에 채팅). `JRN-ci-push-to-ack`·`JRN-affirmation-daily-exposure` 는 2026-10-05 개정 전 탭 구성 그대로(미갱신 — 여정 갱신 때 함께). |
| 2026-10-25 | **세션 상세 write별 turn 구획 (PRD-11 AC7)**: `components.md`에 `Card.session-turn`(번호·시각·소요·turn 상태 배지 + 「입력」·「출력」 접기 행, 기본 접힘) 추가, `patterns.md` §9-1 출력 패널 규칙 개정(에이전트 타입은 플랫폼 turn 마커로 write 단위 구획, 터미널은 한 덩어리 그대로 · 응답 단계는 마커 우선). `screen-sessions`의 에이전트 출력 네 프레임(응답 중·세션 동작·삭제 확인·아카이브 꺼짐)과 다크 갤러리의 같은 프레임을 turn 구획으로 갱신, `_index.md`·`_impl-map.md`(`SessionTranscriptView.swift` 행 추가) 갱신. |
| 2026-12-17 | **탭 바 개정 (알림 기록 넷째 칸 · 다짐 → 「더 보기」)**: `tokens.md` §7 에 하단 노출 개정(채팅 · 승인 · 세션 · 알림 기록 · 더 보기) 단락 추가 — 2026-10-27·2026-10-23·2026-10-05 구성을 대체하고, 채팅 ↔ PR 모니터 자리 바꿈(#397·#438, tokens.md §7 2026-11-09)은 유지한다. 탭바가 있는 화면 mockup 12장 + 다크 갤러리 + 여정 mockup 3장을 새 구성으로 교체(여정 mockup `JRN-ci-push-to-ack`·`JRN-affirmation-daily-exposure` 의 옛 7탭 구성도 이번에 맞췄다). `screen-external-notifications` 의 「더 보기」 진입 프레임·머리글 백버튼 제거(5 → 4 프레임), `screen-scratchpad` 「더 보기」 목록을 다짐 · PR 모니터 · 임시공간 · 개인 · 회사 · 루틴 · 커밋 상태로 갱신. 앱 구현(`RootTab.kt`·`RootView.swift`)과 `_index.md`·README·`_impl-map.md`·`android-app.md`·PRD-12 AC17·`test-session-platform` 시나리오 1·여정 문서 2장 동기화. `_copy-map.md` 표 B 탭 라벨 행은 reconciler 패스 대기(drift 단락 등재). | 화면 mockup 14 (프레임 −1) |
| 2027-01-02 | **커밋 상태 탭을 승인 탭에 통합**: `tokens.md` §7 에 단락 추가·11번 탭 삭제 표시. `screen-approval` 대기 목록·처리 이력·자동 응답 프레임, `screen-scratchpad` 「더 보기」 목록(7 → 6칸), 다크 갤러리, 여정 mockup `JRN-approval-push-to-decision` 의 섹션 머리를 새 구성으로 갱신. `_index.md`·`_impl-map.md`·`android-app.md`·PRD-12·`test-approval-gate.md` 동기화. `_copy-map.md` 대조는 소관 자동화 몫. | 변화 없음 |
