# 2026-11-28 — 작업 검토 자료 화면 렌더 시험 주석 필요성 판정

- **task**: `tbm_pocket-aide-comment-necessity` / `rct_20261128-0001`
- **기준 커밋**: `2ba88b4` (줄 번호는 이 커밋 기준)
- **범위**: 원장 `—` 행 L 1행 47줄 — `android/app/src/androidTest/java/com/dlddu/pocketaide/chat/ChatTaskMaterialsRenderTest.kt`.
- **결과**: 제거 12줄 · 유지 35줄. 비주석 변경은 없다.

## 제거

| 자리 | 주석 | 불필요 유형 |
| --- | --- | --- |
| `ChatTaskMaterialsRenderTest.kt` 178 | 「각 대안의 두 칸이 자기 내용으로 보인다.」 | 코드 재진술 — 바로 아래 단정이 말하는 것 |
| `ChatTaskMaterialsRenderTest.kt` 196 | 「각 줄이 출처 턴을 말한다.」 | 코드 재진술 — 바로 아래 단정이 말하는 것 |
| `ChatTaskMaterialsRenderTest.kt` 199 | 「장단점이 「기록 없음」으로 보이지 않는다.」 | 코드 재진술 — 바로 아래 단정이 말하는 것 |
| `ChatTaskMaterialsRenderTest.kt` 220 | 「결정 칸이 「기록 없음」으로 보이지 않는다.」 | 코드 재진술 — 바로 아래 단정이 말하는 것 |
| `ChatTaskMaterialsRenderTest.kt` 253 | 「열 수 있는 줄은 그 줄의 주소로 연다.」 | 코드 재진술 — 바로 아래 단정이 말하는 것 |
| `ChatTaskMaterialsRenderTest.kt` 271 | 「버튼 문구가 장점 줄로 올라오지 않았다.」 | 코드 재진술 — 바로 아래 단정이 말하는 것 |
| `ChatTaskMaterialsRenderTest.kt` 294 | 「자료는 읽혔고(상세를 열었으므로), 이력은 아직 아니다.」 | 코드 재진술 — 바로 아래 단정이 말하는 것 |
| `ChatTaskMaterialsRenderTest.kt` 305 | 「명시적으로 펼친 뒤에야 이력을 읽는다.」 | 코드 재진술 — 바로 아래 단정이 말하는 것 |

같은 사실을 두 자리에 둔 경우 — 원장 행의 정본은 파일 머리말(세 가지 가른 기준과 #425 의 약속)이고, 시험마다 달린 「(1) 양성」·「(2) 음성」·「(3) 짧은 후속 뒤의 회귀」·「#425 의 약속」 표기는 그 정본을 가리키는 말로 줄였다(제거 4줄).

## 유지

| 자리 | 주석 | 필요 사유 |
| --- | --- | --- |
| `ChatTaskMaterialsRenderTest.kt` 27 | 파일 머리말 「세 가지를 가른다 … (1) 양성 (2) 음성 (3) 짧은 후속 뒤의 회귀 … 그리고 #425 의 약속」 | 이 시험이 가르는 세 가지 기준과 #425 의 약속이 무엇인지 — 지우면 각 단정문이 왜 있는지 알 수 없어 임의로 통과시키게 된다 |
| `ChatTaskMaterialsRenderTest.kt` 59 | recorded 픽스처 「두 대안은 **양쪽 모두** 다른 내용이고, 둘째 대안은 단점이 적히지 않아 그 한 칸만 미기록이다」 | 둘째 대안의 단점이 없는 것이 픽스처의 의도라는 사실 — 지우면 한 칸만 비어 있는 것이 회귀인지 의도인지 알 수 없다 |
| `ChatTaskMaterialsRenderTest.kt` 113 | nothingMarked 픽스처 「설명은 결론처럼 읽히고 버튼에는 이유가 괄호로 붙어 있지만, 백엔드는 어느 것도 자료로 읽지 않았다」 | 음성 픽스처가 설명·버튼이 있어도 자료가 아니라는 사실 — 지우면 글이 있는 작업을 자료로 잘못 다루는 회귀를 못 잡는다 |
| `ChatTaskMaterialsRenderTest.kt` 133 | start doc 「창은 영역 전체가 들어갈 만큼 높게 둬서 레이아웃 탓에 판정이 깨지지 않게 한다」 | 창을 3600dp 로 두는 이유(레이아웃이 판정을 깨지 않게) — 지우면 높이를 줄여 접힌 항목이 화면 밖으로 나가 판정이 조용히 무효가 된다 |
| `ChatTaskMaterialsRenderTest.kt` 186 | 단점 미기록 단정 「그 **한 칸만** 미기록이다 — 빈칸으로 두면 「단점이 없다」로 읽힌다」 | 빈칸을 빈칸으로 보여야 하는 이유 — 지우면 없는 단점이 없는 아니라 단점이 있다고 읽힌다 |
| `ChatTaskMaterialsRenderTest.kt` 234 | clickable 단정 「`clickable` 이 자손 의미를 합친다(MergeDescendants) — 합쳐진 트리에서는 자식 testTag 가 사라지므로 줄 안쪽은 `useUnmergedTree = true` 로 봐야 한다」 | 자식 태그가 합쳐진 트리에서 사라져 안쪽을 볼 때 `useUnmergedTree` 가 필요하다는 Compose 시험 규칙 — 지우면 태그를 못 찾아 시험이 조용히 실패하거나 엉뚱한 노드를 잡는다 |
| `ChatTaskMaterialsRenderTest.kt` 244 | 식별자 단정 「눌러도 아무 데로 가지 않는다」 | 주소가 없는 산출물이 식별자로만 보이고 눌러도 아무 데도 가지 않는다는 계약 — 지우면 빈 주소로 열린 화면을 기대하게 된다 |
| `ChatTaskMaterialsRenderTest.kt` 282 | 미결 질문 단정 「자료가 없다는 것이 질문이 없다는 뜻은 아니다」 | 자료가 없다는 것과 열린 질문이 없다는 것이 다르다는 사실 — 지우면 열린 질문을 자료 부족으로 지워 버리는 회귀를 놓친다 |
