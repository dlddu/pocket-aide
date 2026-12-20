# 2026-12-20 — AI 채팅 아카이브·첨부(사진·문서) 백엔드 주석 필요성 판정

- **task**: `tbm_pocket-aide-comment-necessity` / `rct_20261219-0001`
- **기준 커밋**: `2c96e99` (main)
- **범위**: 원장 `—` 행 5행 321줄 — L `backend/internal/chat/archive.go` 63줄 · `backend/internal/chat/archive_test.go` 34줄 · `backend/internal/chat/attachments.go` 147줄 · `backend/internal/chat/attachments_test.go` 75줄 · E `backend/internal/chat/attachments.go` 2줄.
- **결과**: 제거 10줄 · 유지 311줄. 비주석(코드) 변경은 없다.

## 제거

| 자리 | 주석 | 불필요 유형 |
| --- | --- | --- |
| `backend/internal/chat/archive_test.go` 67–68 | 「The next message restores that very session and the conversation carries on — the archive does not start a new one (PRD-1 AC4).」 | 코드 재진술 — 바로 아래 테스트 함수 이름 `TestEngine_ArchivedConversationCarriesOnInTheSameSession` 이 말하는 것 |
| `backend/internal/chat/archive_test.go` 168 | 「And the hold is given back, so the conversation is usable again.」 | 코드 재진술 — 바로 아래 단정 메시지(`the hold must be released`) 가 말하는 것 |
| `backend/internal/chat/attachments_test.go` 95–97 | 「A PDF and a text file are no longer refused — both are supported documents now. What stays here is what is neither a photo nor a readable document, whatever the name claims.」 | 작업 흔적 — 「no longer refused」 는 바뀐 이력이고, 남은 문장은 바로 아래 테스트 이름이 말하는 것 |
| `backend/internal/chat/attachments_test.go` 105 | 「Nothing was written for any refusal.」 | 코드 재진술 — 바로 아래 단정 메시지(`files left after refusals, want 0`) 가 말하는 것 |
| `backend/internal/chat/attachments_test.go` 135 | 「Another user's id, and my own id read as another user: both not found.」 | 코드 재진술 — 바로 아래 두 단정 메시지(`want ErrAttachmentNotFound`) 가 말하는 것 |
| `backend/internal/chat/attachments_test.go` 142 | 「The right user but the wrong conversation is equally not found.」 | 코드 재진술 — 바로 아래 단정 메시지(`want ErrAttachmentNotFound`) 가 말하는 것 |
| `backend/internal/chat/attachments_test.go` 146 | 「Nothing path-shaped resolves either.」 | 코드 재진술 — 바로 아래 반복 단정 메시지(`want ErrAttachmentNotFound`) 가 말하는 것 |

## 유지

| 자리 | 주석 | 필요 사유 |
| --- | --- | --- |
| `backend/internal/chat/archive.go` 13–22 | 파일 머리 「Archiving the conversation's codex session on demand (PRD-1 AC15) …」 | 플랫폼의 `POST /sessions/{id}/snapshot` 을 채팅 테넌트로 부르는 이유(세션 탭 프록시가 채팅 세션에 404를 준다)와 pocket-aide 자신의 chat_messages·platform_session_id 는 남긴다는 사실을 적지 않으면, 아카이브가 「대화 삭제」 라고 오해되고 서버가 무엇을 지우는지 알 수 없다 |
| `backend/internal/chat/archive.go` 24–27 | `sessionStateSnapshot` 상수 doc | 「snapshot」 이 아카이브를 뜻하는 플랫폼 상태값이라는 사실(플랫폼에 「아카이브 중」 상태가 없다) — 지우면 `out.Archived` 판정 기준이 사라져 언제 아카이브가 끝났는지 알 수 없다 |
| `backend/internal/chat/archive.go` 30–46 | `ErrArchiveSessionUnnamed`·`ErrArchiveSessionChanged`·`ErrArchiveQueued`·`ErrArchiveSessionGone`·`ErrArchiveDisabled` doc | 각 오류가 어떤 사용자 행동을 막는지(세션 지정 없음·대화 전환·대기 중 메시지·세션 소멸·아카이브 게이트 off) 를 정해 둔다 — 지우면 서버가 5가지 refusal 을 같은 실패로 보여 앱이 사람에게 다르게 안내하지 못한다 |
| `backend/internal/chat/archive.go` 48–56 | `ArchiveResult` doc | `Archived` 가 플랫폼을 다시 읽어 확인된 경우에만 참이라는 사실 — 지우면 요청이 접수됐다는 뜻과 환경이 이미 돌려받았다고 말하는 뜻이 섞여 앱이 거짓말을 하지 않는다 |
| `backend/internal/chat/archive.go` 58–71 | `ArchiveSession` doc | 세션을 서명인 사용자의 대화 행에서만 얻고 요청의 세션 이름을 믿지 않는다는 계약(다른 사람 아카이브 차단·확인과 실행 사이 대화 전환 차단) — 지우면 소유권 검사를 빼도 되는 것으로 읽힌다 |
| `backend/internal/chat/archive.go` 73, 80, 86–88, 101–107 | 함수 안 「Held before the platform call …」·「Checked under the hold …」·「What the platform says now … `GET` is the one way to ask …」 | 아카이브가 플랫폼 호출 전에 홀드로 잠기고·대기 메시지가 있으면 막히며·트랜스크립트를 읽으면 방금 아카이브한 세션이 되살아난다는 사실 — 지우면 동시성 계약이 사라져 아카이브가 되돌려지거나 세션이 되살아난다 |
| `backend/internal/chat/archive.go` 110–119 | `snapshot` doc·503 분기 주석 | 플랫폼의 503 두 종류(아카이브 게이트 off·로그인 슬롯 소진)를 갈라 구분한다는 사실 — 지우면 `ErrArchiveDisabled` 와 `AuthPoolExhausted` 가 섞여 사람이 플랫폼 로그인 문제와 기능 off 를 같은 것으로 본다 |
| `backend/internal/chat/archive.go` 121–125 | `sessionState` doc | 플랫폼 레코드에서 상태와 체크포인트만 쓴다는 사실 — 지우면 레코드의 어느 필드가 신뢰 가능한지 알 수 없다 |
| `backend/internal/chat/archive_test.go` 11–13 | 「The chat tab's archive hands back … Every test here runs against the fake platform — a real archive would be taken on a live chat session …」 | 실제 아카이브를 시험이 실 대화에 내보내지 않는다는 사실 — 지우면 시험이 사람 대화를 아카이브할 위험을 알 수 없다 |
| `backend/internal/chat/archive_test.go` 15–16 | `sessionOf` doc | 대화 행이 가리키는 세션이 아카이브 대상을 정하는 유일한 사실 — 지우면 어느 세션을 아카이브해도 되는지 알 수 없다 |
| `backend/internal/chat/archive_test.go` 45–46 | 「A transcript read would restore the session that was just archived …」 | 상태를 세션 레코드에서 읽어야 하는 이유 — 지우면 구현이 트랜스크립트를 읽어 아카이브를 되돌릴 수 있다 |
| `backend/internal/chat/archive_test.go` 52–54 | 「Nothing of pocket-aide's own is thrown away …」 | 아카이브 뒤에도 대화 이력과 platform_session_id 가 남아야 한다는 계약 — 지우면 무엇이 보존되는지 몰라 앱이 사용자에게 잘못 안내한다 |
| `backend/internal/chat/archive_test.go` 78–81 | 「The confirmation and the tap are two steps …」 | 확인과 실행 사이에 대화가 바뀌면 아카이브하지 않는다는 계약 — 지우면 사람이 확인하지 않은 세션이 아카이브될 수 있다 |
| `backend/internal/chat/archive_test.go` 118–121 | 「A waiting message would be sent by the next poll …」 | 대기 중 메시지가 있으면 아카이브를 막는 이유 — 지우면 다음 폴이 세션을 되살려 사람의 뜻과 다르게 아카이브가 풀린다 |
| `backend/internal/chat/archive_test.go` 138–139 | 「The hold the archive takes is not a reply.」 | 아카이브 홀드가 답변이 아니어서 앱에 「답 작성 중」 으로 보이지 않는다는 계약 — 지우면 앱이 없는 답변을 기다리며 멈춘다 |
| `backend/internal/chat/archive_test.go` 177–178 | 「Nothing was archived and nothing is lost …」 | 플랫폼에 세션이 없어도 대화 이력은 이 서버의 것이고 다음 메시지가 새 세션을 연다는 사실 — 지우면 분실과 아카이브 성공을 구별하지 못한다 |
| `backend/internal/chat/archive_test.go` 189–190 | 「A snapshot's 503 is the archive gate being off …」 | 503이 실패가 아니라 설명해야 할 상태라는 사실(팟은 살아 있고 데이터도 안 사라진다) — 지우면 앱이 재시도 오류로 취급한다 |
| `backend/internal/chat/archive_test.go` 202–203 | 「The one 503 that is about the platform's login pool …」 | 로그인 슬롯 소진 503은 아카이브 게이트 off 와 다른 오류로 남아야 한다는 사실 — 지우면 플랫폼 로그인 문제로 잘못 안내한다 |
| `backend/internal/chat/archive_test.go` 214–215 | 「The archive did happen; only the re-read failed …」 | 재읽기 실패를 accepted-and-unconfirmed 로 보고해야 한다는 사실 — 지우면 앱이 되돌아가지 않은 아카이브를 실패로 보여 사람이 중복 아카이브한다 |
| `backend/internal/chat/archive_test.go` 227–228 | 「The session comes from the signed in user's own row, never from the request …」 | 세션 출처가 요청이 아니라 사용자 행이라는 계약(타인 아카이브 차단) — 지우면 소유권 경계가 사라진다 |
| `backend/internal/chat/attachments.go` 1–16 | 패키지 doc 「Photos a chat message carries … The pairing of user, conversation and receiving session is this package's to enforce …」 | 플랫폼은 모든 사람에게 하나의 채팅 테넌트로 응답해 한 사람의 사진과 다른 사람의 사진을 못 가리므로, 이 패키지가 user·conversation·session 짝을 지킨다는 사실 — 지우면 첨부가 tenancy 경계 없이 구현될 수 있다 |
| `backend/internal/chat/attachments.go` 34–52 | `MaxAttachmentBytes`·`MaxMessageAttachmentBytes`·`MaxAttachmentsPerMessage`·`AttachmentRetention`·`attachmentsDirName` doc | 각 상수의 값이 플랫폼의 파일당·메시지당 한도와 24시간 보존 상한을 본다는 사실(스윕은 업로드와 폴마다 돌아 스케줄러에 의존하지 않는다) — 지우면 한도와 보존 기간을 아무도 모른다 |
| `backend/internal/chat/attachments.go` 54–78 | `ErrAttachmentUnsupported`·`ErrAttachmentTooLarge`·`ErrAttachmentEmpty`·`ErrAttachmentNotFound`·`ErrAttachmentsTooMany`·`ErrAttachmentsTooLarge` doc | 각 거부가 무엇을 막는지(지원하지 않는 형식·초과·빈 파일·남의 것이면 같은 오류) — 지우면 「없다」 와 「남의 것」 을 구분해야 한다는 계약이 사라져 존재 여부가 새어 나간다 |
| `backend/internal/chat/attachments.go` 80–90 | `AttachmentKind` doc | 형식을 선언된 타입이나 파일 이름이 아니라 바이트에서 읽는다는 사실(HEIC 를 .jpg 로 바꾼 흔한 경우) — 지우면 앱이 틀린 종류로 선언해도 서버가 그대로 믿게 된다 |
| `backend/internal/chat/attachments.go` 92–98 | `AttachmentPDF`·`AttachmentText` doc | 문서 종류가 무엇인지(텍스트는 그 자체가 내용이라 추출할 게 없다) — 지우면 `text` 판정의 근거가 사라진다 |
| `backend/internal/chat/attachments.go` 101–103 | `IsPhoto` doc | doc 수준(exported 선언 한 문장) |
| `backend/internal/chat/attachments.go` 105–122 | `SniffAttachmentKind` doc | 변환하지 않는 이유(변환하면 세션이 받는 바이트가 바뀐다)와 헤드만으로 못 정하는 종류가 있다는 사실 — 지우면 조용한 transcoded 가 업로드될 수 있다 |
| `backend/internal/chat/attachments.go` 124–135 | `looksLikeText` doc | 텍스트 판정 기준(NUL·제어문자·UTF-8) 이 플랫폼의 같은 판단과 일치한다는 사실 — 지우면 서버만 다른 판정을 내 파일이 업로드 뒤에 거절된다 |
| `backend/internal/chat/attachments.go` 137–144 | `Attachment` doc | 저장물은 칩에 이름·크기만 보여주고 내용은 담지 않는다는 사실 — 지우면 API 응답이 내용까지 노출할 수 있다 |
| `backend/internal/chat/attachments.go` 146–158 | `Attachments`·`NewAttachments`·`WithClock`·`Dir` doc | doc 수준(exported 선언) — 저장 위치가 데이터 볼륨 옆이라 컨테이너 루트가 읽기 전용이라는 점을 남긴다 |
| `backend/internal/chat/attachments.go` 160–170 | `Put` doc·본문 | 바이트를 스트림으로 디스크에 쓰고 임시 이름에서 rename 하는 이유(반쪽 쓰기·초과 업로드가 전송 대상 파일로 남지 않는다) — 지우면 메모리에 200MiB 를 모으는 방식으로 되돌아갈 수 있다 |
| `backend/internal/chat/attachments.go` 176, 186–190 | 「Every upload is a chance to drop what has aged out …」·「One byte past the ceiling tells "exactly at the limit" from "over it".」 | 업로드마다 스윕이 도는 이유와 한 바이트 초과로 경계를 구분하는 방법 — 지우면 경계값 판정이 모호해진다 |
| `backend/internal/chat/attachments.go` 191–197 | 헤더 주석 「A photo and a PDF are decided by their signature; text is only decidable from all of its bytes.」 | 종류 판정이 언제 전체 바이트를 필요로 하는지 — 지우면 일부만 읽은 판정이 나올 수 있다 |
| `backend/internal/chat/attachments.go` 246–251 | `ownedSession` doc | 첨부 전제 조건이 세션이 사용자 대화에 속한다는 것 — 지우면 경계 검사가 빠져도 통과할 수 있다 |
| `backend/internal/chat/attachments.go` 253–257 | `pathFor` doc | id가 경로가 되는 유일한 자리이며 id는 이 프로세스가 만든 hex 라 호출자가 보낸 값이 경로 조각에 닿지 않는다는 사실 — 지우면 경로 탈출 방어가 다른 데로 옮겨 간다 |
| `backend/internal/chat/attachments.go` 259–269 | `attachmentExt` doc | 종류가 확장자로 바뀌는 유일한 자리라는 사실 — 지우면 저장 이름·표시 이름·스윕이 서로 다를 수 있다 |
| `backend/internal/chat/attachments.go` 271–300 | `safeFilename` doc·본문 | 이름이 칩용이라는 사실과 확장이 바이트에 맞아야 한다는 이유(위장 HEIC) — 지우면 거짓 확장자 이름이 그대로 저장된다 |
| `backend/internal/chat/attachments.go` 302–311 | `Resolve` doc | id 목록이 사용자·대화 범위로만 풀리고 중복이 접히며 순서가 유지된다는 계약 — 지우면 타인 첨부가 넘어오거나 순서가 뒤집힌다 |
| `backend/internal/chat/attachments.go` 313–321 | `Open` doc | 바이트가 로그나 응답 본문을 지나지 않고 스트림으로 넘어간다는 사실 — 지우면 첨부 내용이 로그로 새어 나갈 수 있다 |
| `backend/internal/chat/attachments.go` 323–332 | `Delete` doc | 삭제가 `Resolve` 와 같은 범위로 묶여 있어 남의 첨부를 지울 수 없다는 사실 — 지우면 소유권 경계가 사라진다 |
| `backend/internal/chat/attachments.go` 334–346 | `Prune` doc | 만료된 전사 사본을 행·파일 함께 지우고 스케줄러 대신 업로드·폴 때 돈다는 사실(스케줄러가 죽어도 보존 상한이 서게) — 지우면 24시간 상한이 안 지켜진다 |
| `backend/internal/chat/attachments.go` 348–356 | `sweepOrphans` doc | 행이 없는 파일(크래시·cascade 뒤 남은 것) 도 지워야 24시간 상한이 바이트에도 걸린다는 사실 — 지우면 디스크에 고아 파일이 남는다 |
| `backend/internal/chat/attachments.go` 358–366 | `attachmentIDs` doc | 대기 메시지가 사진을 id(JSON 배열)로 기억하는 이유(플랫폼 업로드가 실패한 디스패치의 일부라 재시도 때 다시 해야 한다) — 지우면 재시도에서 첨부가 사라진다 |
| `backend/internal/chat/attachments.go` 370–383 | `.incoming-` 임시 파일 분기 주석 | 오래된 임시 파일은 크래시한 업로드라는 사실 — 지우면 반쪽 업로드가 남는다 |
| `backend/internal/chat/attachments.go` E 표면 (끝줄 주석 2줄) | `// 10,485,760` · `// 20,971,520` | 바이트 수를 십진수로 적어 두어 플랫폼의 파일당·메시지당 한도 문구와 바로 비교할 수 있게 함 — 지우면 10·1024·1024 를 사람이 환산해야 한다 |
| `backend/internal/chat/attachments_test.go` 22–24 | 「Synthetic photos only … the tests compare byte counts and hashes.」 | 시험이 사람 파일을 쓰지 않고 내용도 로그·단언문에 새지 않는다는 사실 — 지우면 첨부 내용이 시험 로그로 새어 나갈 수 있다 |
| `backend/internal/chat/attachments_test.go` 45–47 | `newAttachments` doc | 모든 조회가 사람·대화 범위로 묶인다는 사실 — 지우면 범위 검사의 전제를 알 수 없다 |
| `backend/internal/chat/attachments_test.go` 79–81 | 「A real GIF carries binary after its header … The fixture has to be the real shape or it tests nothing.」 | 픽스처가 진짜 GIF 모양이어야 판정이 산다는 사실 — 지우면 글자만 있는 픽스처가 통과해 버린다 |
| `backend/internal/chat/attachments_test.go` 87–89 | 「A HEIC renamed to .jpg is the everyday case this has to catch …」 | 위장 파일이 실제로 흔한 경우이고 변환하지 않는 이유 — 지우면 변환이 다시 들어올 수 있다 |
| `backend/internal/chat/attachments_test.go` 121–123 | 「The file on disk must be byte-for-byte what arrived …」 | 디스크의 바이트가 세션에 보여줄 것과 같아야 하는 이유 — 지우면 저장 경로가 조작될 수 있다 |
| `backend/internal/chat/attachments_test.go` 129–131 | 「The name is for the composer's chip and nothing else …」 | 이름의 용도가 칩뿐이고 확장이 바이트에 맞아야 한다는 사실 — 지우면 이름 위조가 그대로 저장된다 |
| `backend/internal/chat/attachments_test.go` 136–139 | 「The pairing of user and conversation is the backend's to enforce …」 | 플랫폼이 모두에게 하나의 테넌트로 보이기 때문에 이 패키지가 짝을 지킨다는 사실 — 지우면 타인의 첨부가 넘어온다 |
| `backend/internal/chat/attachments_test.go` 174–177 | 「The platform refuses the upload, so the whole send fails before any write.」 | 업로드 거부가 무엇을 일으키는지 — 지우면 시험이 무엇을 증명하는지 모른다 |
| `backend/internal/chat/attachments_test.go` 179–180 | 「The photo is still here for the retry — a failed send must not consume it.」 | 실패한 전송이 첨부를 소모하지 않는다는 계약 — 지우면 재시도에서 사진이 사라진다 |
| `backend/internal/chat/attachments_test.go` 197–200 | `syntheticPDF` doc | 직접 만든 최소 유효 PDF 라 시험 대상 바이트가 소스에 보이고, 플랫폼 시험과 같은 모양이라는 사실 — 지우면 픽스처가 무엇을 증명하는지 모른다 |
| `backend/internal/chat/attachments_test.go` 206–207 | 「A document is checked and stored exactly as a photo is …」 | 문서가 사진과 같은 규칙을 받고 종류만 다르다는 사실 — 지우면 문서 경로가 사진과 따로 처리된다 |
| `backend/internal/chat/attachments_test.go` 222–223 | 「The bytes on disk are the bytes that arrived …」 | 문서가 통째로 올라가고 플랫폼이 진짜 파일에서 추출한다는 사실 — 지우면 부분 업로드로 추출 결과가 달라진다 |
| `backend/internal/chat/attachments_test.go` 235–236 | 「What is neither a photo nor a readable document is refused before it is ever uploaded …」 | 거부가 업로드 전이므로 흔적도 남지 않는다는 사실 — 지우면 실수로 올라간 파일이 남는다 |
| `backend/internal/chat/attachments_test.go` 251–252 | 「The per-file ceiling applies to documents exactly as it does to photos.」 | 문서에도 파일당 상한이 같은 식으로 걸린다는 사실 — 지우면 문서가 한도를 넘겨도 통과할 수 있다 |
| `backend/internal/chat/attachments_test.go` 272–274 | 「A document's name keeps an extension that matches what its bytes are …」 | 문서의 이름 규칙이 사진과 다르고 텍스트는 원래 확장자를 유지한다는 사실 — 지우면 이름이 내용을 거짓말한다 |
| `backend/internal/chat/attachments_test.go` 289–290 | 「Documents are scoped, retried, pruned and mixed with photos exactly as photos are …」 | 규칙이 형식이 아니라 첨부에 붙어 있다는 사실 — 지우면 문서에만 느슨한 경로가 생긴다 |
| `backend/internal/chat/attachments_test.go` 303–307 | 「The same bytes uploaded again is a second row here … What matters here is that the retry does not lose the first one.」 | 재시도가 같은 바이트를 다시 올려도 첫 첨부가 사라지지 않아야 한다는 계약 — 지우면 재시도가 첨부를 잃는다고 못 잡는다 |
