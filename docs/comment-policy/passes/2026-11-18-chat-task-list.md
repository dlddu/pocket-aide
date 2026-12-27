# 2026-11-18 — 작업 목록(chat task list) 백엔드 주석 필요성 판정

- **task**: `tbm_pocket-aide-comment-necessity` / `rct_20261106-0001`
- **기준 커밋**: `242f5ba` (줄 번호는 이 커밋 기준)
- **범위**: 원장 `—` 행 L 1행 217줄 — `backend/internal/chat/tasks.go` 217줄.
- **결과**: 제거 0줄 · 유지 217줄. 비주석 변경은 없다.

## 제거

없음 — 이 범위의 주석은 모두 필요 사유를 댈 수 있다.

## 유지

| 자리 | 주석 | 필요 사유 |
| --- | --- | --- |
| `backend/internal/chat/tasks.go` 14–17 | 「The chat tab's wide layout shows the work records of the codex session that answers this conversation … Nothing here parses chat text or asks a model to summarise, and nothing here writes」 | 이 파일이 무엇을 하지 않는지(채팅 해석·요약·쓰기 없음) 를 말하는 계약 — 지우면 라우트를 채팅 요약용으로 오해해 프롬프트에 작업 목록을 끼워 넣는 사람이 생긴다 |
| `backend/internal/chat/tasks.go` 19–25 | 「the ledger page had nowhere to put a task's description and completion criteria … the fields the panel shows come from them rather than from a translation layer that could disagree with either end」 | 읽어오는 필드의 출처가 확정된 레코드라는 사실과 번역 계층을 두지 않은 이유 — 지우면 패널이 다른 값을 보여도 정상으로 취급해 화면과 데이터가 어긋난 채 머물 수 있다 |
| `backend/internal/chat/tasks.go` 27 | `workPageLimit` doc 「the platform's per-page cap for the work task route」 | 값의 출처(플랫폼의 페이지 상한) — 지우면 플랫폼 상한과 무관하게 값을 늘려 400 응답을 받는다 |
| `backend/internal/chat/tasks.go` 29–31 | 「bounds a keyset walk. Reaching it is reported as a truncated list rather than a finished one — a panel that silently drops the tail would read as "this is all the work there is"」 | 절단과 완료를 구분해 알리는 이유 — 지우면 목록이 조용히 잘려 "전부" 로 보이게 되는 회귀가 통과한다 |
| `backend/internal/chat/tasks.go` 35–40 | 「a status a newer platform starts writing is reported as TaskStatusUnknown so the panel can show it without guessing, and is never folded into a judgment status it has no evidence for」 | 알 수 없는 status 를 추측해 판단 상태로 접지 않는 규칙 — 지우면 새 status 가 「완료」 로 표시되어 잘못된 완료 안내가 나간다 |
| `backend/internal/chat/tasks.go` 46–48 | `TaskStatusCancelled` doc 「not a flavour of completed … a panel that showed the two as one would count abandoned work as delivered」 | 취소와 완료를 합치지 않는 이유 — 지우면 포기된 작업을 산출물로 세는 변경이 통과한다 |
| `backend/internal/chat/tasks.go` 54–56 | `taskStatuses` doc 「the display order the panel counts in … delivered before called off」 | 표시 순서(사람이 먼저 묻는 순서) — 지우면 집계 순서가 뒤바뀌어 패널의 숫자가 달라진다 |
| `backend/internal/chat/tasks.go` 62–64 | `ErrTasksUnsupported` doc 「distinct from "no tasks yet" so the app can say so」 | 「미지원」과 「아직 없음」의 구분 — 지우면 라우트가 없는 배포를 빈 목록으로 말해 사용자 오해를 만든다 |
| `backend/internal/chat/tasks.go` 67–70 | `ErrTasksUnavailable` doc 「the rows are still on the slot's volume … reading never wakes the session」 | 빈 목록이 아니라는 사실과 읽기가 세션을 깨우지 않는다는 제약 — 지우면 세션을 깨우는 구현이 통과하고 빈 목록으로 오답한다 |
| `backend/internal/chat/tasks.go` 77–79 | `Task` doc 「what it is, where it stands, and — when the records carry them — what the session is asking and what it offers the person to say」 | doc 수준(exported 선언) — 지우면 선택적 필드가 언제 붙는지 알 수 없다 |
| `backend/internal/chat/tasks.go` 93–97 | 「the ledger page had no column for either … Empty means the record has none, and the panel says so rather than leaving a blank that reads like an answer」 | 빈 문자열이 「답이 없음」 을 뜻한다는 계약 — 지우면 빈 값이 답으로 표시되어 없는 설명을 답으로 받게 된다 |
| `backend/internal/chat/tasks.go` 100–104 | 「so the panel can show that a task has history without opening it … The exchanges themselves are a route of their own」 | 회차 총계와 회차 목록 라우트의 분리 — 지우면 총계만 있고 내용은 없는 화면이 된다 |
| `backend/internal/chat/tasks.go` 106–109 | `Migrated` doc 「the panel uses it to avoid presenting a carried-over task as one written here」 | doc 수준(exported 선언) — 이식된 작업을 새로 쓴 작업처럼 보이는 것을 막는 근거 |
| `backend/internal/chat/tasks.go` 111–112 | `Waiting` doc 「Absent when nothing is waiting: a zeroed record on every row would read as "nothing asked here"」 | 부재(zero 가 아님)의 의미 — 지우면 아무것도 묻지 않은 모든 행이 「질문 있음」 으로 보인다 |
| `backend/internal/chat/tasks.go` 115–118 | `Choices` doc 「Absent when it offers none; the app then says so rather than inventing something」 | 선택지 부재의 의미 — 지우면 빈 화면을 「선택지 없음」 이라 말하지 않고 임의로 만들어낸다 |
| `backend/internal/chat/tasks.go` 120–124 | `ChoiceTurnID` doc 「the turn is the one fact that decides currency, and a version carried beside a choice id was a second way of saying it that could disagree with the first」 | 현재성 판정 근거가 턴 하나이며 버전 병기가 충돌 소지가 없다는 사실 — 지우면 오래된 턴의 선택지가 채택된다 |
| `backend/internal/chat/tasks.go` 126–128 | `ChoiceTurn` doc 「Absent when it offers no choices — there is then nothing on screen for it to belong to」 | doc 수준(exported 선언) — 부재의 의미 |
| `backend/internal/chat/tasks.go` 132–140 | `TaskChoiceTurn` doc — 턴에서 직접 투영되며 두 번째 호출 없이 같은 턴의 말만 담는다 | 한 턴의 선택지 위에 다른 턴의 말이 올라가면 안 된다는 계약 — 지우면 선택지와 무관한 문장이 붙어 화면이 엉뚱해진다 |
| `backend/internal/chat/tasks.go` 142–146 | `TaskChoiceTurn` doc — 응답을 의도적으로 담지 않는다(길고 이미 화면에 있으므로) | 응답을 뺀 이유 — 지우면 긴 verbatim 응답을 다시 실어 화면을 무겁게 만들고 읽는 사람의 목적을 흐린다 |
| `backend/internal/chat/tasks.go` 153–155 | `TaskWaiting` doc — 실행 중(부모가 시작한) 턴과 아무도 아직 안 든 턴의 구분 | 「누가 맡았나」 의 구분이 없어 대기를 잘못 표시한다 — 지우면 아무도 안 든 턴이 실행 중으로 보인다 |
| `backend/internal/chat/tasks.go` 157–163 | `Request` 를 그대로 두는 이유 — 상세 화면이 턴 자체에서 다시 읽으며, 볼 수 없는 클라이언트가 있을 수 있다 | 응답에서 필드를 임의로 빼면 안 되는 계약 — 지우면 다른 곳에서 읽는 클라이언트가 깨진다 |
| `backend/internal/chat/tasks.go` 167–170 | `Question` doc — 확정된 레코드에서 「왜 막혔나」 에 해당하는 값 | 「무엇을 물었나」 가 「왜 막혔나」 를 대신하지 않는다는 사실 — 지우면 질문 원문과 사유의 혼동이 생긴다 |
| `backend/internal/chat/tasks.go` 176–178 | `TaskChoice` doc 「a sentence to send, not a permission: picking one approves no tool and no merge」 | 선택지가 승인이 아님을 명시 — 지우면 한 문장을 고르는 것이 승인·병기로 오해될 수 있다 |
| `backend/internal/chat/tasks.go` 184–186 | `TaskList` doc — 도착 순서(최근 first)를 한 곳에서 정한다 | 정렬 책임의 위치 — 지우면 클라이언트마다 다른 순서로 보여 같은 목록이 달라 보인다 |
| `backend/internal/chat/tasks.go` 188–190 | `SessionID` doc 「a page that arrives after the conversation moved to another session is discarded」 | 세션 이동 뒤 도착한 페이지를 버리는 규칙 — 지우면 다른 대화의 작업 목록이 잘못된 세션 아래에 보인다 |
| `backend/internal/chat/tasks.go` 194–202 | `Truncated` doc — 부분 목록임을 알리고, 정렬 순서도 읽은 범위 안에서만 유효 | 조용한 절단을 막는 계약 — 지우면 목록이 잘려도 전체로 보인다 |
| `backend/internal/chat/tasks.go` 206–208 | `workTaskPage` doc — 플랫폼 응답 중 패널이 읽는 필드만 디코딩한다 | 미사용 필드를 늘리지 않는 이유 — 지우면 구조가 조용히 커져 아무것도 렌더링하지 않는 필드가 쌓인다 |
| `backend/internal/chat/tasks.go` 218–223 | `UpdatedAt` doc — 초 단위 갱신과 Task 로 옮기지 않는 이유 | 「정렬의 답」 이 옮겨진 복사본의 정렬 기준이 아니라는 사실 — 지우면 클라이언트가 복사본을 다른 기준으로 정렬해 목록이 어긋난다 |
| `backend/internal/chat/tasks.go` 230–235 | `Explanation` doc — 이미 이 페이지에 실려 있으니 읽기 비용이 없다 | 추가 호출 대신 이미 있는 값을 쓴다는 근거 — 지우면 작업마다 두 번째 호출을 넣어 라우트가 느려진다 |
| `backend/internal/chat/tasks.go` 247–250 | `Tasks` doc — 세션은 사용자 자신의 chat_sessions 행에서만 온다 | 다른 사람의 세션을 이름으로 지정할 수 없다는 계약 — 지우면 타인의 작업 목록을 읽는 경로가 생긴다 |
| `backend/internal/chat/tasks.go` 265–270 | 페이지마다 모으고 마지막에 한 번 정렬한다 | 정렬 시점의 이유(플랫폼이 id 순 페이지만 준다) — 지우면 페이지 단위 정렬로 최근 작업이 오래된 목록 아래에 놓인다 |
| `backend/internal/chat/tasks.go` 275–276 | 「More pages remain. Say so rather than presenting a prefix as the whole list」 | 조용한 절단 금지 — 지우면 앞부분만 보고 전체라고 표시한다 |
| `backend/internal/chat/tasks.go` 285–286 | 키셋 페이지는 스냅샷이 아니고 재시도한 페이지가 행을 반복할 수 있어 첫 sightings 가 이긴다 | 중복 제거 규칙 — 지우면 같은 작업이 목록에 두 번 보인다 |
| `backend/internal/chat/tasks.go` 291–294 | 감시 행은 더 이상 없고, 남기면 살아 있는 규칙처럼 보이는 죽은 코드다 | 제거된 감시 행을 다시 넣지 않는 근거 — 지우면 죽은 필터를 되살려 아무것도 걸러지지 않는다 |
| `backend/internal/chat/tasks.go` 306–308 | 최신 턴의 선택지만 현재다 | 선택지 적용 대상 — 지우면 오래된 턴의 선택지가 채택된다 |
| `backend/internal/chat/tasks.go` 312–315 | 선택지에 붙는 것은 이 한 번의 읽기에서 온 그 턴의 말이다 | 한 턴의 말이 다른 턴의 선택지 위로 올라가지 않게 하는 계약 — 지우면 문맥이 뒤섞인다 |
| `backend/internal/chat/tasks.go` 322–325 | 말은 있고 끝은 없는 턴 = 아직 답할 사람이 있는 턴 | 실행 중과 미착수의 구분 — 지우면 아무도 안 든 턴이 실행 중으로 보인다 |
| `backend/internal/chat/tasks.go` 339 | 「An empty cursor means the walk is done」 | 순회 종료 조건 — 지우면 끝난 순회를 계속 돌려 목록을 못 읽는다 |
| `backend/internal/chat/tasks.go` 343–344 | 커서가 움직이지 않으면 순환이므로 끝이 아니라 절단으로 보고한다 | 무한 순환과 오답 표시 — 지우면 목록을 못 읽거나 다 읽었다고 거짓말한다 |
| `backend/internal/chat/tasks.go` 355–356 | `recentTask` doc — 레코드와 마지막 갱신 시각을 나란히 둔다 | 정렬에 필요한 두 값을 한 구조로 묶는 근거 — 지우면 정렬 로직이 다른 기준으로 어긋난다 |
| `backend/internal/chat/tasks.go` 359–362 | 「"never recorded" is not "moved long ago"」 | 기록 없음과 오래됨의 구분 — 지우면 기록 없는 작업이 최근 작업처럼 보인다 |
| `backend/internal/chat/tasks.go` 367–377 | `byRecency` doc — 정렬이 전순(total)인 이유(초 단위 동점이 흔함)와 동점을 id로 푸는 이유 | 동점 순서가 매번 흔들리지 않는 계약 — 지우면 같은 목록이 두 번의 폴링 사이에서 뒤집힌다 |
| `backend/internal/chat/tasks.go` 379–383 | 시각 기록이 없는 작업은 마지막에 묶여 id 순으로 온다 | 「기록 없음」 을 0으로 읽지 않는 규칙 — 지우면 기록 없는 작업이 맨 위로 떠오른다 |
| `backend/internal/chat/tasks.go` 402–411 | `taskUpdatedAt` doc — RFC3339 을 문자열이 아니라 시각으로 파싱하고, 안 읽히는 값은 「기록 없음」 | 문자열 정렬이 지역 시각 때문에 잘못 놓일 수 있다는 사실 — 지우면 「가장 최근 작업」 이 잘못된 행을 가리킨다 |
| `backend/internal/chat/tasks.go` 438–441 | 501/404 는 빈 목록이 아니므로 패널이 「작업이 없다」 고 말하면 안 된다 | 빈 목록과 읽기 실패의 구분 — 지우면 장애를 정상 상태로 표시한다 |
| `backend/internal/chat/tasks.go` 444–446 | 스냅샷·파드 없음이어도 행은 슬롯 볼륨에 있고 읽기가 세션을 깨우면 안 된다 | 빈 목록이 아니라는 사실과 읽기의 부작용 금지 — 지우면 세션을 깨우는 구현이 통과한다 |
| `backend/internal/chat/tasks.go` 466–470 | `normaliseStatus` doc — 여섯 값 밖(퇴역된 `blocked` 포함)은 unknown | status 정규화 지점 — 지우면 두 라우트가 서로 다른 status 를 답한다 |
| `backend/internal/chat/tasks.go` 481–484 | `choiceTurnOf` doc — 세 빈 문자열짜리 객체는 그릴 것이 없다는 뜻 | 빈 회전 객체의 의미 — 지우면 빈 질문과 빈 답이 화면에 빈 상자로 그려진다 |
| `backend/internal/chat/tasks.go` 497–500 | `derefString` doc — 플랫폼의 null 과 빈 문자열을 같은 "not recorded" 로 접는다 | null 과 빈 문자열의 구분이 화면에서는 의미 없다는 사실 — 지우면 「값이 있음」 과 「없음」 이 구분돼 빈 항목을 표시한다 |
