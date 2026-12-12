# 2026-11-17 — 채팅 목록 스크롤 위치 회귀 시험 주석 필요성 판정

- **task**: `tbm_pocket-aide-comment-necessity` / `rct_20261128-0001`
- **기준 커밋**: `2ba88b4` (줄 번호는 이 커밋 기준)
- **범위**: 원장 `—` 행 L 1행 19줄 — `android/app/src/androidTest/java/com/dlddu/pocketaide/chat/ChatScrollBehaviorTest.kt`.
- **결과**: 제거 0줄 · 유지 19줄. 비주석 변경은 없다.

## 제거

없음.

## 유지

| 자리 | 주석 | 필요 사유 |
| --- | --- | --- |
| `ChatScrollBehaviorTest.kt` 25 | 파일 머리말 「판정은 화면 좌표로만 한다 … 구현의 끝 판정식은 ChatScrollTest 가 따로 본다」 | 이 시험이 화면 좌표만 보고 끝 판정식은 다른 시험에 맡긴다는 분담 — 지우면 두 시험이 같은 판정을 따로 굴려 어느 쪽이 맞는지 모른다 |
| `ChatScrollBehaviorTest.kt` 81 | `mainClock` 「시계를 잡고 두 프레임씩만 주면 … 끝에 닿지 못하는 회귀가 그대로 드러난다」 | 폴링이 내는 토큰 사이에는 변화가 가라앉을 틈이 없다는 사실과 시계를 잡고 두 프레임씩만 줘야 그 회귀가 드러난다는 시험 방법 — 지우면 자동 진행으로 시험하면 회귀가 묻힌다 |
| `ChatScrollBehaviorTest.kt` 124 | 이력 교체 「지우기·동기화·새 세션이 모두 이 모양이고, 떠나 있는 동안 일어난다」 | 읽던 메시지가 사라진 이력이 실제로는 지우기·동기화·새 세션 세 경로에서 생긴다는 사실 — 지우면 그 셋 중 하나만 고쳐도 이 시험이 통과한다고 착각한다 |
| `ChatScrollBehaviorTest.kt` 155 | `start` 「대기 말풍선의 취소가 아니다. 떠남과 돌아옴은 `visible` 이 그린다」 | 이 시험이 보는 대상이 목록의 자리이지 대기 말풍선의 취소가 아니라는 경계 — 지우면 캔슬 동작까지 이 시험이 책임지는 것으로 읽는다 |
| `ChatScrollBehaviorTest.kt` 169 | `leaveAndComeBack` 「RootScreen 은 탭을 `when` 으로 갈아 끼운다 … 돌아오면 목록은 처음부터 다시 만들어진다」 | 탭을 떠나면 화면이 컴포지션에서 빠져 목록이 처음부터 다시 만들어진다는 메커니즘 — 지우면 읽던 자리가 왜 살아남는지를 설명할 수 없다 |
| `ChatScrollBehaviorTest.kt` 221 | `dragToTheTop` 「끌리는 거리가 아니라 목록의 끝이 판정의 기준이 되도록」 | 끝을 넘겨 끌어당기는 이유(끝이 판정의 기준) — 지우면 드래그 거리를 임의로 줄여 시험이 엉뚱한 자리를 잡는다 |
| `ChatScrollBehaviorTest.kt` 227 | `dragBackToTheEnd` 「끝에서는 더 끌리지 않으니」 | 끝에서는 더 끌리지 않는다는 목록의 경계 동작 — 지우면 끝으로 되돌아가는 드래그가 먹지 않는 것을 못 알아차린다 |
| `ChatScrollBehaviorTest.kt` 253 | `AT_THE_FOLD` 「목록의 아래 여백(Spacing.lg) 만큼은 말풍선 끝과 화면 끝 사이에 남는다」 | 40dp 허용치가 목록 여백에서 온다는 사실 — 지우면 이 수치를 임의의 여유로 보고 끝 판정을 느슨하게 만든다 |
| `ChatScrollBehaviorTest.kt` 257 | `HISTORY` 「자리 복원은 끝이 아닌 자리에서만 뜻이 있으니 … 답은 짧게 둬 끝이 한눈에 보인다」 | 읽던 자리 복원 시험이 짧은 메시지 여러 개를 쓰는 이유 — 지우면 긴 답 하나만 두고 끝 자리 복원을 시험하지 못한다 |
