# 2026-12-30 — AI 채팅 아카이브·첨부(사진·문서) 백엔드·iOS 주석 필요성 판정

- **task**: `tbm_pocket-aide-comment-necessity` / `rct_20261219-0001`
- **기준 커밋**: `4adb6a7` (main) — 아래 제거 목록의 줄 번호는 이 커밋 기준이다
- **범위**: 원장 `—` 행 8행 400줄 — L `backend/internal/chat/archive.go` 63줄 · `backend/internal/chat/archive_test.go` 34줄 · `backend/internal/chat/attachments.go` 147줄 · `backend/internal/chat/attachments_test.go` 75줄 · `backend/internal/handlers/chat_attachments.go` 33줄 · `backend/internal/handlers/chat_attachments_test.go` 21줄 · `ios/PocketAideUnitTests/ChatAttachmentTests.swift` 25줄 · E `backend/internal/chat/attachments.go` 2줄.
- **결과**: 제거 21줄 · 유지 379줄. 비주석(코드) 변경은 없다.

## 제거

| 자리 | 주석 | 불필요 유형 |
| --- | --- | --- |
| `backend/internal/chat/archive_test.go` 68–69 | 「The next message restores that very session and the conversation carries on — the archive does not start a new one (PRD-1 AC4).」 | 코드 재진술 — 바로 아래 테스트 함수 이름 `TestEngine_ArchivedConversationCarriesOnInTheSameSession` 이 말하는 것 |
| `backend/internal/chat/archive_test.go` 229 | 「And the hold is given back, so the conversation is usable again.」 | 코드 재진술 — 바로 아래 단정 메시지(`the hold must be released`) 가 말하는 것 |
| `backend/internal/chat/attachments_test.go` 100–102 | 「A PDF and a text file are no longer refused — both are supported documents now. What stays here is what is neither a photo nor a readable document, whatever the name claims.」 | 작업 흔적 — 「no longer refused」 는 바뀐 이력이고, 남은 문장은 바로 아래 테스트 이름이 말하는 것 |
| `backend/internal/chat/attachments_test.go` 118 | 「Nothing was written for any refusal.」 | 코드 재진술 — 바로 아래 단정 메시지(`files left after refusals, want 0`) 가 말하는 것 |
| `backend/internal/chat/attachments_test.go` 224 | 「Another user's id, and my own id read as another user: both not found.」 | 코드 재진술 — 바로 아래 두 단정 메시지(`want ErrAttachmentNotFound`) 가 말하는 것 |
| `backend/internal/chat/attachments_test.go` 231 | 「The right user but the wrong conversation is equally not found.」 | 코드 재진술 — 바로 아래 단정 메시지(`want ErrAttachmentNotFound`) 가 말하는 것 |
| `backend/internal/chat/attachments_test.go` 235 | 「Nothing path-shaped resolves either.」 | 코드 재진술 — 바로 아래 반복 단정 메시지(`want ErrAttachmentNotFound`) 가 말하는 것 |
| `backend/internal/handlers/chat_attachments.go` 63–64 | `DeleteChatAttachment` doc 끝의 「Scoped to this user's conversation, so one person cannot remove another's.」 | 같은 사실의 중복 — 정본은 이 파일 `resolveSendAttachments` doc(아래 유지 목록)이고, 삭제가 소유권 범위에 묶인다는 사실은 `backend/internal/chat/attachments.go` `Delete` doc 가 말한다 |
| `backend/internal/handlers/chat_attachments_test.go` 125–126 | 「A PDF is a supported document now, so it goes through; what stays refused is what is neither a photo nor a readable document.」 | 작업 흔적 — 「now」 은 바뀐 이력이고, 남은 문장은 바로 아래 표의 `want` 값(`pdf`·`text document` �� 201 · `heic`·`zip` 은 415)이 말하는 것 |
| `backend/internal/handlers/chat_attachments_test.go` 143–144 | 「A refusal says why, so the composer can show it rather than reporting a success it did not have.」 | 같은 사실의 중복 — 정본은 이 파일 `writeAttachmentError` doc(아래 유지 목록) |
| `backend/internal/handlers/chat_attachments_test.go` 153–154 | 「One person cannot name or remove another's photo. The platform sees one chat tenant for everybody, so this pairing is the backend's to enforce.」 | 같은 사실의 중복 — 정본은 이 파일 `resolveSendAttachments` doc(아래 유지 목록) |
| `backend/internal/handlers/chat_attachments_test.go` 159 | 「User 2 cannot send a message naming user 1's photo.」 | 코드 재진술 — 바로 아래 단정 메시지(`cross-user send status`) 가 말하는 것 |
| `backend/internal/handlers/chat_attachments_test.go` 165 | 「Nor delete it.」 | 코드 재진술 — 바로 아래 단정 메시지(`cross-user delete status`) 가 말하는 것 |
| `backend/internal/handlers/chat_attachments_test.go` 170 | 「The owner still can.」 | 코드 재진술 — 바로 아래 단정 메시지(`owner delete status`) 가 말하는 것 |
| `backend/internal/handlers/chat_attachments_test.go` 175 | 「And a removed photo cannot then be sent.」 | 코드 재진술 — 바로 아래 단정 메시지(`send after remove status`) 가 말하는 것 |

## 고침

| 자리 | 고친 이유 |
| --- | --- |
| `backend/internal/handlers/chat_attachments.go` 25–26 | 「maxAttachmentUploadBytes is one byte past the per-file ceiling, so the store can tell "exactly at the limit" from "over it" while this bounds the body.」 → 「maxAttachmentUploadBytes is one byte past the per-file ceiling so that an over-limit upload reaches the store, which is the one that refuses it.」 — 앞 절은 `backend/internal/chat/attachments.go` 206 의 정본과 같은 말(「One byte past the ceiling tells "exactly at the limit" from "over it".」)이라 한 자리에만 남겼다. 이 상수에만 있는 사실(초과 업로드가 저장소까지 도달해야 저장이 「너무 큽니다」 로 거절한다 — 전송 계층이 먼저 잘라내면 사람이 일반 전송 오류를 본다)만 남겼다. |

## 유지

| 자리 | 주석 | 필요 사유 |
| --- | --- | --- |
| `backend/internal/chat/archive.go` | 파일 머리 「Archiving the conversation's codex session on demand (PRD-1 AC15) …」 | 플랫폼의 `POST /sessions/{id}/snapshot` 을 채팅 테넌트로 부르는 이유(세션 탭 프록시가 채팅 세션에 404를 준다)와 pocket-aide 자신의 chat_messages·platform_session_id 는 남긴다는 사실을 적지 않으면, 아카이브가 「대화 삭제」 라고 오해되고 서버가 무엇을 지우는지 알 수 없다 |
| `backend/internal/chat/archive.go` | `sessionStateSnapshot` 상수 doc | 「snapshot」 이 아카이브를 뜻하는 플랫폼 상태값이라는 사실(플랫폼에 「아카이브 중」 상태가 없다) — 지우면 `out.Archived` 판정 기준이 사라져 언제 아카이브가 끝났는지 알 수 없다 |
| `backend/internal/chat/archive.go` | `ErrArchiveSessionUnnamed`·`ErrArchiveSessionChanged`·`ErrArchiveQueued`·`ErrArchiveSessionGone`·`ErrArchiveDisabled` doc | 각 오류가 어떤 사용자 행동을 막는지(세션 지정 없음·대화 전환·대기 중 메시지·세션 소멸·아카이브 게이트 off) 를 정해 둔다 — 지우면 서버가 5가지 refusal 을 같은 실패로 보여 앱이 사람에게 다르게 안내하지 못한다 |
| `backend/internal/chat/archive.go` | `ArchiveResult` doc | `Archived` 가 플랫폼을 다시 읽어 확인된 경우에만 참이라는 사실 — 지우면 요청이 접수됐다는 뜻과 환경이 이미 돌려받았다고 말하는 뜻이 섞여 앱이 거짓말을 하지 않는다 |
| `backend/internal/chat/archive.go` | `ArchiveSession` doc | 세션을 서명인 사용자의 대화 행에서만 얻고 요청의 세션 이름을 믿지 않는다는 계약(다른 사람 아카이브 차단·확인과 실행 사이 대화 전환 차단) — 지우면 소유권 검사를 빼도 되는 것으로 읽힌다 |
| `backend/internal/chat/archive.go` | 함수 안 「Held before the platform call …」·「Checked under the hold …」·「What the platform says now … `GET` is the one way to ask …」 | 아카이브가 플랫폼 호출 전에 홀드로 잠기고·대기 메시지가 있으면 막히며·트랜스크립트를 읽으면 방금 아카이브한 세션이 되살아난다는 사실 — 지우면 동시성 계약이 사라져 아카이브가 되돌려지거나 세션이 되살아난다 |
| `backend/internal/chat/archive.go` | `snapshot` doc·503 분기 주석 | 플랫폼의 503 두 종류(아카이브 게이트 off·로그인 슬롯 소진)를 갈라 구분한다는 사실 — 지우면 `ErrArchiveDisabled` 와 `AuthPoolExhausted` 가 섞여 사람이 플랫폼 로그인 문제와 기능 off 를 같은 것으로 본다 |
| `backend/internal/chat/archive.go` | `sessionState` doc | 플랫폼 레코드에서 상태와 체크포인트만 쓴다는 사실 — 지우면 레코드의 어느 필드가 신뢰 가능한지 알 수 없다 |
| `backend/internal/chat/archive_test.go` | 「The chat tab's archive hands back … Every test here runs against the fake platform — a real archive would be taken on a live chat session …」 | 실제 아카이브를 시험이 실 대화에 내보내지 않는다는 사실 — 지우면 시험이 사람 대화를 아카이브할 위험을 알 수 없다 |
| `backend/internal/chat/archive_test.go` | `sessionOf` doc | 대화 행이 가리키는 세션이 아카이브 대상을 정하는 유일한 사실 — 지우면 어느 세션을 아카이브해도 되는지 알 수 없다 |
| `backend/internal/chat/archive_test.go` | 「A transcript read would restore the session that was just archived …」 | 상태를 세션 레코드에서 읽어야 하는 이유 — 지우면 구현이 트랜스크립트를 읽어 아카이브를 되돌릴 수 있다 |
| `backend/internal/chat/archive_test.go` | 「Nothing of pocket-aide's own is thrown away …」 | 아카이브 뒤에도 대화 이력과 platform_session_id 가 남아야 한다는 계약 — 지우면 무엇이 보존되는지 몰라 앱이 사용자에게 잘못 안내한다 |
| `backend/internal/chat/archive_test.go` | 「The confirmation and the tap are two steps …」 | 확인과 실행 사이에 대화가 바뀌면 아카이브하지 않는다는 계약 — 지우면 사람이 확인하지 않은 세션이 아카이브될 수 있다 |
| `backend/internal/chat/archive_test.go` | 「A waiting message would be sent by the next poll …」 | 대기 중 메시지가 있으면 아카이브를 막는 이유 — 지우면 다음 폴이 세션을 되살려 사람의 뜻과 다르게 아카이브가 풀린다 |
| `backend/internal/chat/archive_test.go` | 「The hold the archive takes is not a reply.」 | 아카이브 홀드가 답변이 아니어서 앱에 「답 작성 중」 으로 보이지 않는다는 계약 — 지우면 앱이 없는 답변을 기다리며 멈춘다 |
| `backend/internal/chat/archive_test.go` | 「Nothing was archived and nothing is lost …」 | 플랫폼에 세션이 없어도 대화 이력은 이 서버의 것이고 다음 메시지가 새 세션을 연다는 사실 — 지우면 분실과 아카이브 성공을 구별하지 못한다 |
| `backend/internal/chat/archive_test.go` | 「A snapshot's 503 is the archive gate being off …」 | 503이 실패가 아니라 설명해야 할 상태라는 사실(팟은 살아 있고 데이터도 안 사라진다) — 지우면 앱이 재시도 오류로 취급한다 |
| `backend/internal/chat/archive_test.go` | 「The one 503 that is about the platform's login pool …」 | 로그인 슬롯 소진 503은 아카이브 게이트 off 와 다른 오류로 남아야 한다는 사실 — 지우면 플랫폼 로그인 문제로 잘못 안내한다 |
| `backend/internal/chat/archive_test.go` | 「The archive did happen; only the re-read failed …」 | 재읽기 실패를 accepted-and-unconfirmed 로 보고해야 한다는 사실 — 지우면 앱이 되돌아가지 않은 아카이브를 실패로 보여 사람이 중복 아카이브한다 |
| `backend/internal/chat/archive_test.go` | 「The session comes from the signed in user's own row, never from the request …」 | 세션 출처가 요청이 아니라 사용자 행이라는 계약(타인 아카이브 차단) — 지우면 소유권 경계가 사라진다 |
| `backend/internal/chat/attachments.go` | 패키지 doc 「Photos a chat message carries … The pairing of user, conversation and receiving session is this package's to enforce …」 | 플랫폼은 모든 사람에게 하나의 채팅 테넌트로 응답해 한 사람의 사진과 다른 사람의 사진을 못 가리므로, 이 패키지가 user·conversation·session 짝을 지킨다는 사실 — 지우면 첨부가 tenancy 경계 없이 구현될 수 있다 |
| `backend/internal/chat/attachments.go` | `MaxAttachmentBytes`·`MaxMessageAttachmentBytes`·`MaxAttachmentsPerMessage`·`AttachmentRetention`·`attachmentsDirName` doc | 각 상수의 값이 플랫폼의 파일당·메시지당 한도와 24시간 보존 상한을 본다는 사실(스윕은 업로드와 폴마다 돌아 스케줄러에 의존하지 않는다) — 지우면 한도와 보존 기간을 아무도 모른다 |
| `backend/internal/chat/attachments.go` | `ErrAttachmentUnsupported`·`ErrAttachmentTooLarge`·`ErrAttachmentEmpty`·`ErrAttachmentNotFound`·`ErrAttachmentsTooMany`·`ErrAttachmentsTooLarge` doc | 각 거부가 무엇을 막는지(지원하지 않는 형식·초과·빈 파일·남의 것이면 같은 오류) — 지우면 「없다」 와 「남의 것」 을 구분해야 한다는 계약이 사라져 존재 여부가 새어 나간다 |
| `backend/internal/chat/attachments.go` | `AttachmentKind` doc | 형식을 선언된 타입이나 파일 이름이 아니라 바이트에서 읽는다는 사실(HEIC 를 .jpg 로 바꾼 흔한 경우) — 지우면 앱이 틀린 종류로 선언해도 서버가 그대로 믿게 된다 |
| `backend/internal/chat/attachments.go` | `AttachmentPDF`·`AttachmentText` doc | 문서 종류가 무엇인지(텍스트는 그 자체가 내용이라 추출할 게 없다) — 지우면 `text` 판정의 근거가 사라진다 |
| `backend/internal/chat/attachments.go` | `IsPhoto` doc | doc 수준(exported 선언 한 문장) |
| `backend/internal/chat/attachments.go` | `SniffAttachmentKind` doc | 변환하지 않는 이유(변환하면 세션이 받는 바이트가 바뀐다)와 헤드만으로 못 정하는 종류가 있다는 사실 — 지우면 조용한 transcoded 가 업로드될 수 있다 |
| `backend/internal/chat/attachments.go` | `looksLikeText` doc | 텍스트 판정 기준(NUL·제어문자·UTF-8) 이 플랫폼의 같은 판단과 일치한다는 사실 — 지우면 서버만 다른 판정을 내 파일이 업로드 뒤에 거절된다 |
| `backend/internal/chat/attachments.go` | `Attachment` doc | 저장물은 칩에 이름·크기만 보여주고 내용은 담지 않는다는 사실 — 지우면 API 응답이 내용까지 노출할 수 있다 |
| `backend/internal/chat/attachments.go` | `Attachments`·`NewAttachments`·`WithClock`·`Dir` doc | doc 수준(exported 선언) — 저장 위치가 데이터 볼륨 옆이라 컨테이너 루트가 읽기 전용이라는 점을 남긴다 |
| `backend/internal/chat/attachments.go` | `Put` doc·본문 | 바이트를 스트림으로 디스크에 쓰고 임시 이름에서 rename 하는 이유(반쪽 쓰기·초과 업로드가 전송 대상 파일로 남지 않는다) — 지우면 메모리에 200MiB 를 모으는 방식으로 되돌아갈 수 있다 |
| `backend/internal/chat/attachments.go` | 「Every upload is a chance to drop what has aged out …」·「One byte past the ceiling tells "exactly at the limit" from "over it".」 | 업로드마다 스윕이 도는 이유와 한 바이트 초과로 경계를 구분하는 방법 — 지우면 경계값 판정이 모호해진다 |
| `backend/internal/chat/attachments.go` | 헤더 주석 「A photo and a PDF are decided by their signature; text is only decidable from all of its bytes.」 | 종류 판정이 언제 전체 바이트를 필요로 하는지 — 지우면 일부만 읽은 판정이 나올 수 있다 |
| `backend/internal/chat/attachments.go` | `ownedSession` doc | 첨부 전제 조건이 세션이 사용자 대화에 속한다는 것 — 지우면 경계 검사가 빠져도 통과할 수 있다 |
| `backend/internal/chat/attachments.go` | `pathFor` doc | id가 경로가 되는 유일한 자리이며 id는 이 프로세스가 만든 hex 라 호출자가 보낸 값이 경로 조각에 닿지 않는다는 사실 — 지우면 경로 탈출 방어가 다른 데로 옮겨 간다 |
| `backend/internal/chat/attachments.go` | `attachmentExt` doc | 종류가 확장자로 바뀌는 유일한 자리라는 사실 — 지우면 저장 이름·표시 이름·스윕이 서로 다를 수 있다 |
| `backend/internal/chat/attachments.go` | `safeFilename` doc·본문 | 이름이 칩용이라는 사실과 확장이 바이트에 맞아야 한다는 이유(위장 HEIC) — 지우면 거짓 확장자 이름이 그대로 저장된다 |
| `backend/internal/chat/attachments.go` | `Resolve` doc | id 목록이 사용자·대화 범위로만 풀리고 중복이 접히며 순서가 유지된다는 계약 — 지우면 타인 첨부가 넘어오거나 순서가 뒤집힌다 |
| `backend/internal/chat/attachments.go` | `Open` doc | 바이트가 로그나 응답 본문을 지나지 않고 스트림으로 넘어간다는 사실 — 지우면 첨부 내용이 로그로 새어 나갈 수 있다 |
| `backend/internal/chat/attachments.go` | `Delete` doc | 삭제가 `Resolve` 와 같은 범위로 묶여 있어 남의 첨부를 지울 수 없다는 사실 — 지우면 소유권 경계가 사라진다 |
| `backend/internal/chat/attachments.go` | `Prune` doc | 만료된 전사 사본을 행·파일 함께 지우고 스케줄러 대신 업로드·폴 때 돈다는 사실(스케줄러가 죽어도 보존 상한이 서게) — 지우면 24시간 상한이 안 지켜진다 |
| `backend/internal/chat/attachments.go` | `sweepOrphans` doc | 행이 없는 파일(크래시·cascade 뒤 남은 것) 도 지워야 24시간 상한이 바이트에도 걸린다는 사실 — 지우면 디스크에 고아 파일이 남는다 |
| `backend/internal/chat/attachments.go` | `attachmentIDs` doc | 대기 메시지가 사진을 id(JSON 배열)로 기억하는 이유(플랫폼 업로드가 실패한 디스패치의 일부라 재시도 때 다시 해야 한다) — 지우면 재시도에서 첨부가 사라진다 |
| `backend/internal/chat/attachments.go` | `.incoming-` 임시 파일 분기 주석 | 오래된 임시 파일은 크래시한 업로드라는 사실 — 지우면 반쪽 업로드가 남는다 |
| `backend/internal/chat/attachments.go` E 표면 (끝줄 주석 2줄) | `// 10,485,760` · `// 20,971,520` | 바이트 수를 십진수로 적어 두어 플랫폼의 파일당·메시지당 한도 문구와 바로 비교할 수 있게 함 — 지우면 10·1024·1024 를 사람이 환산해야 한다 |
| `backend/internal/chat/attachments_test.go` | 「Synthetic photos only … the tests compare byte counts and hashes.」 | 시험이 사람 파일을 쓰지 않고 내용도 로그·단언문에 새지 않는다는 사실 — 지우면 첨부 내용이 시험 로그로 새어 나갈 수 있다 |
| `backend/internal/chat/attachments_test.go` | `newAttachments` doc | 모든 조회가 사람·대화 범위로 묶인다는 사실 — 지우면 범위 검사의 전제를 알 수 없다 |
| `backend/internal/chat/attachments_test.go` | 「A real GIF carries binary after its header … The fixture has to be the real shape or it tests nothing.」 | 픽스처가 진짜 GIF 모양이어야 판정이 산다는 사실 — 지우면 글자만 있는 픽스처가 통과해 버린다 |
| `backend/internal/chat/attachments_test.go` | 「A HEIC renamed to .jpg is the everyday case this has to catch …」 | 위장 파일이 실제로 흔한 경우이고 변환하지 않는 이유 — 지우면 변환이 다시 들어올 수 있다 |
| `backend/internal/chat/attachments_test.go` | 「The file on disk must be byte-for-byte what arrived …」 | 디스크의 바이트가 세션에 보여줄 것과 같아야 하는 이유 — 지우면 저장 경로가 조작될 수 있다 |
| `backend/internal/chat/attachments_test.go` | 「The name is for the composer's chip and nothing else …」 | 이름의 용도가 칩뿐이고 확장이 바이트에 맞아야 한다는 사실 — 지우면 이름 위조가 그대로 저장된다 |
| `backend/internal/chat/attachments_test.go` | 「The pairing of user and conversation is the backend's to enforce …」 | 플랫폼이 모두에게 하나의 테넌트로 보이기 때문에 이 패키지가 짝을 지킨다는 사실 — 지우면 타인의 첨부가 넘어온다 |
| `backend/internal/chat/attachments_test.go` | 「The platform refuses the upload, so the whole send fails before any write.」 | 업로드 거부가 무엇을 일으키는지 — 지우면 시험이 무엇을 증명하는지 모른다 |
| `backend/internal/chat/attachments_test.go` | 「The photo is still here for the retry — a failed send must not consume it.」 | 실패한 전송이 첨부를 소모하지 않는다는 계약 — 지우면 재시도에서 사진이 사라진다 |
| `backend/internal/chat/attachments_test.go` | `syntheticPDF` doc | 직접 만든 최소 유효 PDF 라 시험 대상 바이트가 소스에 보이고, 플랫폼 시험과 같은 모양이라는 사실 — 지우면 픽스처가 무엇을 증명하는지 모른다 |
| `backend/internal/chat/attachments_test.go` | 「A document is checked and stored exactly as a photo is …」 | 문서가 사진과 같은 규칙을 받고 종류만 다르다는 사실 — 지우면 문서 경로가 사진과 따로 처리된다 |
| `backend/internal/chat/attachments_test.go` | 「The bytes on disk are the bytes that arrived …」 | 문서가 통째로 올라가고 플랫폼이 진짜 파일에서 추출한다는 사실 — 지우면 부분 업로드로 추출 결과가 달라진다 |
| `backend/internal/chat/attachments_test.go` | 「What is neither a photo nor a readable document is refused before it is ever uploaded …」 | 거부가 업로드 전이므로 흔적도 남지 않는다는 사실 — 지우면 실수로 올라간 파일이 남는다 |
| `backend/internal/chat/attachments_test.go` | 「The per-file ceiling applies to documents exactly as it does to photos.」 | 문서에도 파일당 상한이 같은 식으로 걸린다는 사실 — 지우면 문서가 한도를 넘겨도 통과할 수 있다 |
| `backend/internal/chat/attachments_test.go` | 「A document's name keeps an extension that matches what its bytes are …」 | 문서의 이름 규칙이 사진과 다르고 텍스트는 원래 확장자를 유지한다는 사실 — 지우면 이름이 내용을 거짓말한다 |
| `backend/internal/chat/attachments_test.go` | 「Documents are scoped, retried, pruned and mixed with photos exactly as photos are …」 | 규칙이 형식이 아니라 첨부에 붙어 있다는 사실 — 지우면 문서에만 느슨한 경로가 생긴다 |
| `backend/internal/chat/attachments_test.go` | 「The same bytes uploaded again is a second row here … What matters here is that the retry does not lose the first one.」 | 재시도가 같은 바이트를 다시 올려도 첫 첨부가 사라지지 않아야 한다는 계약 — 지우면 재시도가 첨부를 잃는다고 못 잡는다 |
| `backend/internal/handlers/chat_attachments.go` | 파일 머리 「Photos for the next chat message (PRD-AI채팅 AC1). …」 | 업로드와 발신을 두 번의 호출로 나누고 그 순서(바이트가 오는 동안엔 발신 메시지가 없다)인 이유 — 지우면 한 번의 호출로 합치는 「개선」 이 두 호출의 계약(사진이 턴에 묶이는 지점)을 깨뜨린다. 같은 머리에 있는 「Nothing here reads a photo back out.」 은 되읽기 경로가 없다는 사실이라 코드가 없는 자리도 말하지 않는다 |
| `backend/internal/handlers/chat_attachments.go` | `maxAttachmentUploadBytes` doc (고친 뒤) | 초과 업로드가 전송 계층에서 잘려나지 않고 저장소까지 도달해야 저장소의 「너무 큽니다」 거절이 그대로 사람에게 보인다 — 지우면 상한을 `chat.MaxAttachmentBytes` 로 줄여 사람이 다른 오류를 받는다 |
| `backend/internal/handlers/chat_attachments.go` | `PostChatAttachment` doc 의 「The body is the raw file and the name rides in a query parameter, rather than multipart …」 | 요청 하나에 파일 하나뿐이라 multipart 를 쓰지 않는 결정 — 지우면 multipart 로 바꾸는 사람이 생기고 그 사이에 파서가 하나 더 들어간다 |
| `backend/internal/handlers/chat_attachments.go` | `DeleteChatAttachment` doc (첫 문장) | doc 수준(exported 선언 한 문장) |
| `backend/internal/handlers/chat_attachments.go` | `writeAttachmentError` doc | 거절 사유를 종류별로 다른 문장으로 내려보낸다는 사실(「너무 큼」 과 「사진 아님」 은 사람이 고치는 방법이 다르다) — 지우면 앱이 모든 거절을 같은 문장으로 보여 사람 무엇을 고칠지 모른다 |
| `backend/internal/handlers/chat_attachments.go` | `decodeAttachmentIDs` doc | 첨부 기능 이전의 앱은 `attachment_ids` 키가 없으므로 그대로 동작해야 한다는 계약 — 지우면 옛 발신이 깨진다는 걸 모른다 |
| `backend/internal/handlers/chat_attachments.go` | `resolveSendAttachments` doc | 플랫폼이 모두에게 하나의 채팅 테넌트로 보여 누구의 사진인지 스스로 가를 수 없다는 사실과, 그래서 이 조회야말로 「보내는 사람의 대화와 받는 세션이 일치한다」 를 참으로 만드는 자리라는 것 — 지우면 tenancy 경계를 이 조회에서 빼도 된다고 읽힌다. 같은 사실의 정본 |
| `backend/internal/handlers/chat_attachments_test.go` | 「Synthetic photos only — a real signature plus filler. No user file and no attachment content reaches an assertion message or a log.」 | 시험이 사람 파일을 쓰지 않고 첨부 내용도 단언문·로그에 새지 않는다는 사실 — 지우면 첨부 내용이 시험 로그로 새어 나갈 수 있다 |
| `backend/internal/handlers/chat_attachments_test.go` | `newAttachmentRouter` doc | 시험 라우터가 `main.go` 와 같은 방식으로 배선되었다는 사실 — 지우면 시험이 제품과 다른 배선을 검증해도 모른다 |
| `backend/internal/handlers/chat_attachments_test.go` | 「upload posts one photo's raw bytes, as the apps do.」 | 이 도우미가 앱과 같은(raw body + `filename` 쿼리) 규약으로 올린다는 사실 — 지우면 도우미를 multipart 로 바꾸어 제품 규약과 어긋나게 해도 모른다 |
| `backend/internal/handlers/chat_attachments_test.go` | 「Only the fields a composer chip needs; nothing of the content.」 | 업로드 답신이 컴포저 칩에 필요한 필드만 담고 내용을 담지 않는다는 계약 — 지우면 답신에 내용이 섞여도 게이트가 막지 않는다 |
| `backend/internal/handlers/chat_attachments_test.go` | 「Photos with no words is a message; nothing at all is not.」 | 사진만 있는 메시지도 메시지고 아무것도 없으면 아니라는 계약 — 지우면 빈 본문 거부를 어느 기준에서 내는지 알 수 없다 |
| `backend/internal/handlers/chat_attachments_test.go` | 「Regression: a send with no attachment_ids key at all is the path an app that predates attachments takes, and it must behave exactly as before.」 | `attachment_ids` 키가 전혀 없는 발신이 첨부 이전 앱의 길이라는 사실 — 지우면 옛 발신이 바뀐 것을 못 잡는다 |
| `backend/internal/handlers/chat_attachments_test.go` | 「The two halves of the contract, checked together: the bytes reached the platform, and the write that followed named that content's digest.」 | 이 시험이 바이트가 플랫폼에 도달했는지와 그 뒤 기록이 그 내용의 다이제스트를 이름했는지를 함께 본다는 사실 — 지우면 시험이 무엇을 증명하는지 모른다 |
| `ios/PocketAideUnitTests/ChatAttachmentTests.swift` | 클래스 머리 「The chat attachment contract as the app speaks it (PRD-AI채팅 AC1). …」 | 앱이 말하는 대로의 첨부 계약이라는 사실과, 합성 사진만 쓴다는 사실(사용자 파일도 첨부 내용도 단언문에 나타나지 않는다) — 지우면 시험이 사람 자료를 쓴다고 오해할 수 있다 |
| `ios/PocketAideUnitTests/ChatAttachmentTests.swift` | 「A send naming photos carries their ids; one naming none is byte-identical to what the app sent before attachments existed, so an older server and a newer app still agree.」 | 첨부가 없는 발신의 페이로드가 첨부 이전과 바이트 단위로 같아야 한다는 계약 — 지우면 옛 서버와 새 앱이 깨진다 |
| `ios/PocketAideUnitTests/ChatAttachmentTests.swift` | 「Photos with no words is a message, and its payload says so.」 | 사진만 있는 발신도 메시지이고 페이로드가 그렇게 말한다는 사실 — 지우면 빈 본문이 무엇을 뜻하는지 알 수 없다 |
| `ios/PocketAideUnitTests/ChatAttachmentTests.swift` | 「Each refusal is shown as itself: "too large" and "not a photo" are fixed differently, and neither may read as a success.」 | 거절 종류마다 각자의 문장이 붙는다는 사실 — 지우면 모든 거절이 같은 문장으로 보인다 |
| `ios/PocketAideUnitTests/ChatAttachmentTests.swift` | 「A declined camera and an unreadable file are different things, and the words say which.」 | 카메라 거부와 읽을 수 없는 파일을 문장이 가려내야 한다는 사실 — 지우면 사람이 무엇을 고쳐야 하는지 모른다 |
| `ios/PocketAideUnitTests/ChatAttachmentTests.swift` | 「The ceilings the composer pre-checks against are the backend's and the platform's, to the byte.」 | 앱이 미리 따지는 상한이 서버와 플랫폼의 상한과 바이트 단위로 같아야 한다는 사실 — 지우면 앱이 서버가 거절할 사진을 보낸다고 안내한다 |
| `ios/PocketAideUnitTests/ChatAttachmentTests.swift` | 「Exactly the ceiling is a photo the app will offer to send; one more is not.」 | 상한과 정확히 같은 크기는 보낼 수 있고 한 바이트 더 크면 보낼 수 없다는 경계 의미 — 지우면 경계값 판정이 모호해진다 |
| `ios/PocketAideUnitTests/ChatAttachmentTests.swift` | 확장 머리 「The document half of the attachment contract (PRD-AI채팅 AC1). …」 | 문서 쪽 계약이 따로 있다는 사실과, 합성 문서만 쓴다는 사실(사용자 파일도 추출된 글자도 단언문에 나타나지 않는다) — 지우면 시험이 사람 자료를 쓴다고 오해할 수 있다 |
| `ios/PocketAideUnitTests/ChatAttachmentTests.swift` | 「A photo and a document in one message are just two ids.」 | 한 메시지에 든 사진과 문서가 id 두 개로만 나아간다는 사실 — 지우면 형식마다 다른 길이가 있다는 잘못된 믿음이 생긴다 |
| `ios/PocketAideUnitTests/ChatAttachmentTests.swift` | 「The ceilings are the attachment's, not the format's: a 10 MiB PDF is bounded exactly as a 10 MiB photo is.」 | 상한이 형식이 아니라 첨부 하나에 붙는다는 사실 — 지우면 문서에는 더 큰 상한이 있다고 오해한다 |
| `ios/PocketAideUnitTests/ChatAttachmentTests.swift` | 「The refusal a person sees names documents too, so somebody who picked a zip is told what is actually accepted.」 | 사람이 본 거절 문장이 문서까지 말해 준다는 사실 — 지우면 zip 을 고른 사람에게 무엇이 되는지 알려주지 않는다 |
