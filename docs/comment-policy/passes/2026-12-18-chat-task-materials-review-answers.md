# 2026-12-18 — 검토 자료(task materials)·검토 답변(review answers) 백엔드 주석 필요성 판정

- **task**: `tbm_pocket-aide-comment-necessity` / `rct_20261217-0001`
- **기준 커밋**: `eef3bd415c29eeecdef51ea822e4932d6155aa30` (줄 번호는 이 커밋 기준)
- **범위**: 원장 `—` 행 L 3행 377줄 — `backend/internal/chat/task_materials.go` 188줄 · `backend/internal/chat/task_materials_text.go` 82줄 · `backend/internal/chat/task_review_answers.go` 107줄.
- **결과**: 제거 31줄 · 유지 346줄. 비주석(코드) 변경은 없다.

## 제거

| 자리 | 주석 | 불필요 유형 |
| --- | --- | --- |
| `backend/internal/chat/task_materials.go` 3, 11, 16, 26, 60, 103, 125, 136, 150, 162, 170, 196, 279, 387 | 「」 (빈 주석 줄) (14줄) | 장식·구분선(빈 주석 줄) |
| `backend/internal/chat/task_materials.go` 175, 180, 386, 425 | 	// facts is turn id -> what that turn contributed. (4줄) | 코드 재진술 — 이름과 바로 아래 코드가 말하는 것 |
| `backend/internal/chat/task_materials_text.go` 3, 10, 13, 16, 18, 248 | 「」 (빈 주석 줄) (6줄) | 장식·구분선(빈 주석 줄) |
| `backend/internal/chat/task_materials_text.go` 279 | // --- tables --- (1줄) | 장식·구분선 |
| `backend/internal/chat/task_review_answers.go` 18, 25, 32, 98, 111, 117 | 「」 (빈 주석 줄) (6줄) | 장식·구분선(빈 주석 줄) |

## 유지

| 자리 | 주석 | 필요 사유 |
| --- | --- | --- |
| `backend/internal/chat/task_materials.go` 1–27, 40–42 | 패키지 doc (30줄) | 패키지 doc — 확정된 턴 스키마에 「결정」·「대안별 장단점」 열이 없어서 저자가 표시한 자리에서만 읽는다. 추측해 읽으면 저자의 입에 없는 말을 넣게 되므로 이 규칙은 코드가 말하지 않는다 |
| `backend/internal/chat/task_materials.go` 45–47, 50–52, 55–58, 62–65, 67–70, 72–74, 76–79, 81–85, 87, 89–90, 92–93, 97–103, 108–110, 113–114, 118–121, 128–132, 141–145, 152–161, 165–166, 173–175, 182–185, 209, 211–214, 226–229, 241–243, 263–270, 272–276, 278–280, 307–310, 326–329, 336–338, 371–373, 387–389, 418–419, 438–441, 460–463, 472–474, 486–487 | 비공개 선언 doc (140줄) | 비공개 선언의 계약 — 판정 결과가 화면에서 어떻게 읽히는지를 정한다(중복·빈 값·오래된 턴의 처리) |
| `backend/internal/chat/task_materials_text.go` 1–17, 22–24 | 패키지 doc (20줄) | 패키지 doc — 표시된 두 모양(대안별 장단점 표와 표기된 절)만 읽는다. 평서문을 결정이나 대안으로 읽으면 저자의 입에 없는 말을 넣게 된다 |
| `backend/internal/chat/task_materials_text.go` 27–28, 31, 37–38, 45–46, 52–53, 93–96, 118–120, 153–154, 172–173, 181–183, 210–214, 218, 230–232, 242–246, 266–267, 284, 311–314, 339–340, 396–397, 422–424 | 비공개 선언 doc (51줄) | 비공개 선언의 계약 — 무엇을 표기로 받아들이고 무엇을 평서문으로 버리는지를 정한다 |
| `backend/internal/chat/task_materials_text.go` 68–71 | 함수 안 주석 (4줄) | 함수 안 주석 — 표·절 판별의 순서와 중복 읽지 않기 |
| `backend/internal/chat/task_review_answers.go` 14–36 | 패키지 doc (23줄) | 패키지 doc — 검토 답변이 채팅 메시지가 아닌 이유. 슬롯에 저장해야 답 쓰는 중에도 재시작 뒤에도 스냅샷 뒤에도 남아 부모가 다음에 읽을 때 발견한다 |
| `backend/internal/chat/task_review_answers.go` 39–40, 45–48, 92–99, 105–115, 138–139, 144–147, 166–167, 183–184, 189, 194–196, 213–216 | 비공개 선언 doc (43줄) | 비공개 선언의 계약 — 슬롯의 id 모양과 작성자 출처를 정한다 |
| `backend/internal/chat/task_review_answers.go` 50–51, 53–54, 56–61, 64–66, 68–71, 73–76, 78–81, 83, 87–89 | exported 선언의 첫 문장 (29줄) | exported 선언의 첫 문장 (doc 수준) |
| `backend/internal/chat/task_review_answers.go` 171–172, 175–176, 203–204 | 함수 안 주석 (6줄) | 함수 안 주석 — 플랫폼 상태 코드와 오류 등급의 대응 |
