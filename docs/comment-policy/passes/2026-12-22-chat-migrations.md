# 채팅 저장소 마이그레이션 주석 필요성 판정 (2026-12-22)

task `rct_20261221-0001` (모델 `tbm_pocket-aide-comment-necessity`) · 대상 레포 `dlddu/pocket-aide`

## 이 패스가 다룬 범위

`backend/migrations/0026`~`0029` 채팅 저장소 마이그레이션 덩어리 — 원장 L 표 5행 / 주석 34줄.

| 행 | 파일 | 주석 줄 | 지문 |
| --- | --- | ---: | --- |
| 175 | `backend/migrations/0026_chat_transcript_delivered.up.sql` | 3 | `ddbaf3559764` |
| 176 | `backend/migrations/0027_chat_message_receipt.up.sql` | 11 | `729c6126875f` |
| 177 | `backend/migrations/0028_chat_attachments.up.sql` | 13 | `86f4c5f37a2f` |
| 178 | `backend/migrations/0029_chat_attachment_documents.down.sql` | 2 | `6baccb4dcec9` |
| 179 | `backend/migrations/0029_chat_attachment_documents.up.sql` | 5 | `b443d5458441` |

## 제거 목록

없음 — 0줄. 이 34줄은 마이그레이션이 놓는 값의 의미와 제약이 코드·스키마만으로는 드러나지 않는 지점이라 사유를 한 문장으로 댈 수 있었다.

## 유지 목록 (묶음마다 필요 사유 한 문장)

- **`0026_chat_transcript_delivered.up.sql` 3줄** — `transcript_offset` 이 가리키는 턴에서 서버가 멈출 때까지 사용자가 이미 얼마를 받아 봤는지(`delivered_offset`)를 알지 못하면 서버가 멈춘 지점을 되짚을 수 없어, 재개할 때 이미 받은 답변을 다시 읽게 된다. 이 값의 정의와 0이 뜻하는 경계값을 적어야 그 재개가 맞는다.
- **`0027_chat_message_receipt.up.sql` 11줄** — 플랫폼이 돌려준 영수증(`<run>-<n>`)은 특정 요청을 지목할 수 있게 하는 유일한 이름이라 열의 의미와 비어 있음의 의미(누락이 아니라 「이 요청은 이름으로 부를 수 없다」는 세 번째 답)를 적어야, 나중에 채팅 메시지를 다시 찾거나 AC-J9 지정을 검증할 수 있다. 0의 의미(턴 번호를 보존하지 않았다는 뜻)도 같은 이유로 남긴다.
- **`0028_chat_attachments.up.sql` 13줄** — 첨부 바이트를 BLOB 열이 아니라 데이터 볼륨에 두는 이유(사진 10MiB를 SQLite로 읽으면 전송마다 10MiB 할당이 된다)와, 이 표가 보관함이 아니라 전송용 복사본이라 `created_at` 을 24시간 회람이 읽는다는 점은 스키마만 봐서는 알 수 없다. 회람이 사용자 전체를 걸터 oldest-first로 읽는다는 점과, 대기 중인 턴 뒤에 붙은 첨부가 프로세스 죽음에도 살아남아야 하는 이유(PRD-AI채팅 AC1)도 같은 묶음의 사유다.
- **`0029_chat_attachment_documents.down.sql` 2줄** — 되돌릴 때 문서 행을 조용히 남기지 않고 버려야 하는 이유는 CHECK 제약을 좁힐 수 없기 때문이다. 이 문장 없으면 롤백이 데이터 손실처럼 조용히 보인다.
- **`0029_chat_attachment_documents.up.sql` 5줄** — SQLite 가 CHECK 제약을 바꿀 수 없어 표를 새로 만들고 행을 복사하는 이유와, 복사하지 않으면 마이그레이션 직전에 붙은 사진이 통째로 사라진다는 점은 코드로 알 수 없다.
