# 쿼리 패턴

코드의 쿼리 지점을 **형태**로 묶은 카탈로그다. 형태 표기와 정규화는 [`README.md`](README.md) 「형태 정의」를 따른다. 존재 여부에서는 **코드가 이긴다** — 체커가 미등재 쿼리와 죽은 지점을 보고하면 이 표를 고친다. 행은 체커(`cd backend && go run ./cmd/datamodelcheck --json`)의 기대 행을 옮겨 적은 것이고, 손으로 형태를 쓰지 않는다(수동 형태 표의 대표 SQL 만 예외).

- `ID` 는 사람이 부르는 안정 라벨이고 귀속 키가 아니다. 지운 ID 는 다시 쓰지 않는다.
- 형태 칸의 ` \| ` 는 표 칸 구분과 겹치지 않게 이스케이프한 것이다. 체커는 `\|` 를 `|` 로 되돌려 읽는다.
- 지원 칸은 체커가 빈 DB 에서 낸 쿼리 플랜(C5)의 판정이다. 플랜에 패턴 테이블의 접근이 없으면(조건 없는 `INSERT`, `ON CONFLICT` 포함) `—`. 패턴의 테이블이 하나면 인덱스 라벨만(`PK(affirmations)`), 여럿이면 테이블마다 `<테이블>: <라벨>` 을 `; ` 로 잇는다. 한 테이블을 두 인덱스로 읽으면 라벨을 `, ` 로 나열한다. 라벨은 [`erd.md`](erd.md) 인덱스 표와 같은 이름이다(PK 는 `PK(<테이블>)`).
- 엔진이 패턴의 테이블 하나라도 풀스캔하면 [`fullscan-criteria.md`](fullscan-criteria.md) 의 풀스캔 허용 기준에 해당할 때만 `풀스캔 허용(F<n>): <근거>` 로 적는다. 해당하는 기준이 없으면 `지원 없음` 으로 두고, 체커는 그 행을 위반(`no-support`)으로 보고한다 — 인덱스 마이그레이션이나 사람의 기준 결정이 닫는다.

## 패턴

| ID | 형태 | 지원 인덱스 또는 허용 사유 | 호출 지점 |
| --- | --- | --- | --- |
| Q-01 | `select affirmations \| eq(user_id) \| - \| order(created_at desc, id desc)` | idx_affirmations_user_id | `backend/internal/affirmations/store.go::Store::List` |
| Q-02 | `select affirmations \| eq(id, user_id) \| - \| -` | PK(affirmations) | `backend/internal/affirmations/store.go::Store::Get` |
| Q-03 | `insert affirmations \| - \| - \| -` | — | `backend/internal/affirmations/store.go::Store::Create`, `backend/internal/scratchpad/store.go::Store::Move` |
| Q-04 | `update affirmations \| eq(id, user_id) \| - \| -` | PK(affirmations) | `backend/internal/affirmations/store.go::Store::Update` |
| Q-05 | `delete affirmations \| eq(id, user_id) \| - \| -` | PK(affirmations) | `backend/internal/affirmations/store.go::Store::Delete` |
| Q-06 | `select users \| eq(oidc_sub) \| - \| -` | UNIQUE(users.oidc_sub) | `backend/internal/auth/middleware.go::upsertUser` |
| Q-07 | `insert users \| - \| - \| -` | — | `backend/internal/auth/middleware.go::upsertUser` |
| Q-08 | `upsert device_tokens \| eq(token) \| - \| -` | — | `backend/internal/devicetokens/store.go::Store::Upsert` |
| Q-10 | `select device_tokens \| eq(user_id) \| - \| -` | idx_device_tokens_user_id | `backend/internal/devicetokens/store.go::Store::ListByUserID` |
| Q-11 | `select user_excluded_repos \| eq(user_id) \| - \| order(created_at desc, id desc)` | UNIQUE(user_excluded_repos.user_id,user_excluded_repos.repo_full_name) | `backend/internal/excludedrepos/store.go::Store::List` |
| Q-12 | `insert user_excluded_repos \| - \| - \| -` | — | `backend/internal/excludedrepos/store.go::Store::Add` |
| Q-13 | `select user_excluded_repos \| eq(id, user_id) \| - \| -` | PK(user_excluded_repos) | `backend/internal/excludedrepos/store.go::Store::Add` |
| Q-14 | `delete user_excluded_repos \| eq(id, user_id) \| - \| -` | PK(user_excluded_repos) | `backend/internal/excludedrepos/store.go::Store::Delete` |
| Q-15 | `select user_excluded_repos,users \| eq(user_excluded_repos.repo_full_name) \| - \| order(users.id asc)` | 풀스캔 허용(F1): `users` 에 조건이 없다 — 그 저장소를 제외한 사용자를 뺀 나머지 전부를 돌려준다(`user_excluded_repos` 쪽은 `idx_user_excluded_repos_repo` 로 찾는다) | `backend/internal/excludedrepos/store.go::Store::ListUserIDsExcluding` |
| Q-16 | `select notification_history \| eq(user_id) \| range(id) \| order(id desc)` | idx_notif_history_user_acked | `backend/internal/notificationhistory/store.go::Store::List` |
| Q-17 | `select notification_history \| eq(user_id) \| - \| order(id desc)` | idx_notif_history_user_acked | `backend/internal/notificationhistory/store.go::Store::List` |
| Q-18 | `update notification_history \| eq(id, user_id) \| - \| -` | PK(notification_history) | `backend/internal/notificationhistory/store.go::Store::Acknowledge` |
| Q-19 | `insert notification_history \| - \| - \| -` | — | `backend/internal/notificationhistory/store.go::Store::InsertBatchTx` |
| Q-20 | `select notification_history \| eq(id, user_id) \| - \| -` | PK(notification_history) | `backend/internal/notificationhistory/store.go::Store::Get` |
| Q-106 | `select notification_history \| eq(pr_number, repo_full_name, user_id) \| - \| order(id desc)` | idx_notif_history_user_acked | `backend/internal/notificationhistory/store.go::Store::PRTitle` |
| Q-21 | `select user_notification_settings \| eq(user_id) \| - \| -` | PK(user_notification_settings) | `backend/internal/notificationsettings/store.go::Store::Get` |
| Q-22 | `upsert user_notification_settings \| eq(user_id) \| - \| -` | — | `backend/internal/notificationsettings/store.go::Store::Update` |
| Q-23 | `select routines \| eq(user_id) \| - \| order(id asc)` | idx_routines_user_id | `backend/internal/routines/store.go::load` |
| Q-24 | `select routine_steps,routines \| eq(routine_steps.routine_id=routines.id, routines.user_id) \| - \| order(routine_steps.routine_id asc, routine_steps.position asc, routine_steps.id asc)` | routine_steps: idx_routine_steps_routine_id; routines: idx_routines_user_id | `backend/internal/routines/store.go::load` |
| Q-25 | `insert routines \| - \| - \| -` | — | `backend/internal/routines/store.go::Store::Create`, `backend/internal/scratchpad/store.go::Store::Move` |
| Q-26 | `insert routine_steps \| - \| - \| -` | — | `backend/internal/routines/store.go::Store::Create` |
| Q-27 | `delete routines \| eq(id, user_id) \| - \| -` | PK(routines) | `backend/internal/routines/store.go::Store::Delete` |
| Q-28 | `insert routine_steps,routines \| eq(routine_steps.routine_id=routines.id, routines.id, routines.user_id) \| - \| -` | routine_steps: idx_routine_steps_routine_id; routines: PK(routines) | `backend/internal/routines/store.go::Store::AddStep` |
| Q-29 | `delete routine_steps,routines \| eq(routine_steps.id, routine_steps.routine_id, routines.id, routines.user_id) \| - \| -` | routine_steps: PK(routine_steps); routines: PK(routines) | `backend/internal/routines/store.go::Store::DeleteStep` |
| Q-30 | `select routine_step_checks,routine_steps,routines \| eq(routine_step_checks.day, routine_step_checks.step_id=routine_steps.id, routine_steps.routine_id=routines.id, routines.user_id) \| - \| -` | routine_step_checks: PK(routine_step_checks); routine_steps: idx_routine_steps_routine_id; routines: idx_routines_user_id | `backend/internal/routines/store.go::Store::checkedSteps` |
| Q-31 | `insert routine_step_checks \| - \| - \| -` | — | `backend/internal/routines/store.go::Store::SetCheck` |
| Q-32 | `delete routine_step_checks \| eq(day, step_id) \| - \| -` | PK(routine_step_checks) | `backend/internal/routines/store.go::Store::SetCheck` |
| Q-33 | `select routine_step_checks,routine_steps \| eq(routine_step_checks.step_id=routine_steps.id, routine_steps.routine_id) \| range(routine_step_checks.day) \| -` | routine_step_checks: PK(routine_step_checks); routine_steps: idx_routine_steps_routine_id | `backend/internal/routines/store.go::Store::History` |
| Q-34 | `select scratchpad_items \| eq(user_id) \| - \| order(captured_at desc, id desc)` | idx_scratchpad_items_user_id | `backend/internal/scratchpad/store.go::Store::List` |
| Q-35 | `select scratchpad_items \| eq(id, user_id) \| - \| -` | PK(scratchpad_items) | `backend/internal/scratchpad/store.go::Store::Get`, `backend/internal/scratchpad/store.go::Store::Move` |
| Q-36 | `insert scratchpad_items \| - \| - \| -` | — | `backend/internal/scratchpad/store.go::Store::Create` |
| Q-37 | `delete scratchpad_items \| eq(id, user_id) \| - \| -` | PK(scratchpad_items) | `backend/internal/scratchpad/store.go::Store::Delete`, `backend/internal/scratchpad/store.go::Store::Move` |
| Q-38 | `insert personal_todos \| - \| - \| -` | — | `backend/internal/scratchpad/store.go::Store::Move`, `backend/internal/todos/store.go::Store::Create` |
| Q-39 | `insert work_todos \| - \| - \| -` | — | `backend/internal/scratchpad/store.go::Store::Move`, `backend/internal/todos/store.go::Store::Create` |
| Q-40 | `select personal_todos \| eq(user_id) \| - \| order(completed_at is not null asc, completed_at desc, due_date is null asc, due_date asc, created_at desc, id desc)` | idx_personal_todos_user_id | `backend/internal/todos/store.go::Store::List` |
| Q-41 | `select work_todos \| eq(user_id) \| - \| order(completed_at is not null asc, completed_at desc, due_date is null asc, due_date asc, created_at desc, id desc)` | idx_work_todos_user_id | `backend/internal/todos/store.go::Store::List` |
| Q-42 | `select personal_todos \| eq(id, user_id) \| - \| -` | PK(personal_todos) | `backend/internal/todos/store.go::Store::Get` |
| Q-43 | `select work_todos \| eq(id, user_id) \| - \| -` | PK(work_todos) | `backend/internal/todos/store.go::Store::Get` |
| Q-44 | `update personal_todos \| eq(id, user_id) \| - \| -` | PK(personal_todos) | `backend/internal/todos/store.go::Store::Update` |
| Q-45 | `update work_todos \| eq(id, user_id) \| - \| -` | PK(work_todos) | `backend/internal/todos/store.go::Store::Update` |
| Q-46 | `delete personal_todos \| eq(id, user_id) \| - \| -` | PK(personal_todos) | `backend/internal/todos/store.go::Store::Delete` |
| Q-47 | `delete work_todos \| eq(id, user_id) \| - \| -` | PK(work_todos) | `backend/internal/todos/store.go::Store::Delete` |
| Q-52 | `select approval_caller_keys \| eq(key_hash) \| - \| -` | UNIQUE(approval_caller_keys.key_hash) | `backend/internal/approvals/store.go::Store::Authenticate` |
| Q-53 | `update approval_caller_keys \| eq(id) \| - \| -` | PK(approval_caller_keys) | `backend/internal/approvals/store.go::Store::touch` |
| Q-54 | `insert approval_requests \| - \| - \| -` | — | `backend/internal/approvals/store.go::Store::Create` |
| Q-55 | `update approval_requests \| eq(id, status, user_id) \| - \| -` | PK(approval_requests) | `backend/internal/approvals/store.go::Store::Decide` |
| Q-56 | `select approval_caller_keys,approval_requests \| eq(approval_caller_keys.id=approval_requests.caller_key_id, approval_requests.id, approval_requests.user_id) \| - \| -` | approval_caller_keys: PK(approval_caller_keys); approval_requests: PK(approval_requests) | `backend/internal/approvals/store.go::Store::Get` |
| Q-57 | `select approval_caller_keys,approval_requests \| eq(approval_caller_keys.id=approval_requests.caller_key_id, approval_requests.caller_key_id, approval_requests.id) \| - \| -` | approval_caller_keys: PK(approval_caller_keys); approval_requests: PK(approval_requests) | `backend/internal/approvals/store.go::Store::GetForCaller` |
| Q-58 | `insert approval_caller_keys \| - \| - \| -` | — | `backend/internal/approvals/store.go::Store::AppCaller`, `backend/internal/approvals/store.go::Store::IssueKey`, `backend/internal/approvals/store.go::Store::RegisterServiceAccount` |
| Q-59 | `select approval_caller_keys \| eq(user_id) \| - \| order(created_at desc, id desc)` | idx_approval_caller_keys_user_created | `backend/internal/approvals/store.go::Store::ListKeys` |
| Q-60 | `select approval_caller_keys,approval_requests \| eq(approval_caller_keys.id=approval_requests.caller_key_id, approval_requests.status, approval_requests.user_id) \| - \| order(approval_requests.created_at desc, approval_requests.id desc)` | approval_caller_keys: PK(approval_caller_keys); approval_requests: idx_approval_requests_user_status_created | `backend/internal/approvals/store.go::Store::ListPending` |
| Q-61 | `update approval_caller_keys \| eq(id, revoked_at, user_id) \| - \| -` | PK(approval_caller_keys) | `backend/internal/approvals/store.go::Store::RevokeKey` |
| Q-62 | `select approval_caller_keys \| eq(id, user_id) \| - \| -` | PK(approval_caller_keys) | `backend/internal/approvals/store.go::Store::getKey` |
| Q-63 | `select approval_caller_keys,approval_requests \| eq(approval_caller_keys.id=approval_requests.caller_key_id, approval_requests.user_id) \| - \| order(coalesce(r.processed_at,r.expires_at) desc, approval_requests.id desc)` | approval_caller_keys: PK(approval_caller_keys); approval_requests: idx_approval_requests_user_status_created | `backend/internal/approvals/store.go::Store::ListHistory` |
| Q-64 | `delete device_tokens \| eq(token, user_id) \| - \| -` | UNIQUE(device_tokens.token) | `backend/internal/devicetokens/store.go::Store::Delete` |
| Q-65 | `select user_approval_settings \| eq(user_id) \| - \| -` | PK(user_approval_settings) | `backend/internal/approvals/store.go::Store::AutoResponse` |
| Q-66 | `upsert user_approval_settings \| eq(user_id) \| - \| -` | — | `backend/internal/approvals/store.go::Store::SetAutoResponse` |
| Q-67 | `select approval_caller_keys \| eq(kind, revoked_at, service_account) \| - \| -` | idx_approval_caller_keys_active_service_account | `backend/internal/approvals/store.go::Store::AuthenticateServiceAccount` |
| Q-118 | `select approval_caller_keys \| eq(name, revoked_at, user_id) \| - \| -` | idx_approval_caller_keys_active_name | `backend/internal/approvals/store.go::Store::appCaller` |
| Q-68 | `insert external_notifications \| - \| - \| -` | — | `backend/internal/externalnotify/store.go::Store::Insert` |
| Q-69 | `update external_notifications \| eq(id) \| - \| -` | PK(external_notifications) | `backend/internal/externalnotify/store.go::Store::SetDelivery` |
| Q-70 | `delete external_notifications \| eq(id) \| - \| -` | PK(external_notifications) | `backend/internal/externalnotify/store.go::Store::Delete` |
| Q-71 | `select approval_caller_keys,external_notifications \| eq(approval_caller_keys.id=external_notifications.caller_key_id, external_notifications.user_id) \| - \| order(external_notifications.id desc)` | approval_caller_keys: PK(approval_caller_keys); external_notifications: idx_external_notifications_user_id | `backend/internal/externalnotify/store.go::Store::List` |
| Q-72 | `select approval_caller_keys,external_notifications \| eq(approval_caller_keys.id=external_notifications.caller_key_id, external_notifications.user_id) \| range(external_notifications.id) \| order(external_notifications.id desc)` | approval_caller_keys: PK(approval_caller_keys); external_notifications: idx_external_notifications_user_id | `backend/internal/externalnotify/store.go::Store::List` |
| Q-73 | `select external_notifications \| eq(read_at, user_id) \| - \| -` | idx_external_notifications_user_read | `backend/internal/externalnotify/store.go::Store::UnreadCount` |
| Q-75 | `select approval_caller_keys,external_notifications \| eq(approval_caller_keys.id=external_notifications.caller_key_id, external_notifications.id, external_notifications.user_id) \| - \| -` | approval_caller_keys: PK(approval_caller_keys); external_notifications: PK(external_notifications) | `backend/internal/externalnotify/store.go::Store::Get` |
| Q-76 | `update external_notifications \| eq(id, user_id) \| - \| -` | PK(external_notifications) | `backend/internal/externalnotify/store.go::Store::MarkRead` |
| Q-103 | `update external_notifications \| eq(read_at, user_id) \| - \| -` | idx_external_notifications_user_read | `backend/internal/externalnotify/store.go::Store::MarkAllRead` |
| Q-77 | `select mail_accounts \| eq(user_id) \| - \| order(created_at asc, id asc)` | UNIQUE(mail_accounts.user_id,mail_accounts.email) | `backend/internal/mail/store.go::Store::List` |
| Q-78 | `insert mail_accounts \| - \| - \| -` | — | `backend/internal/mail/store.go::Store::Add` |
| Q-79 | `select mail_accounts \| eq(id, user_id) \| - \| -` | PK(mail_accounts) | `backend/internal/mail/store.go::Store::Account`, `backend/internal/mail/store.go::Store::Add`, `backend/internal/mail/store.go::Store::Credentials` |
| Q-80 | `update mail_accounts \| eq(id, user_id) \| - \| -` | PK(mail_accounts) | `backend/internal/mail/store.go::Store::ReplacePassword`, `backend/internal/mail/store.go::Store::SetNeedsReconnect` |
| Q-81 | `delete mail_accounts \| eq(id, user_id) \| - \| -` | PK(mail_accounts) | `backend/internal/mail/store.go::Store::Delete` |
| Q-90 | `insert chat_sessions \| - \| - \| -` | — | `backend/internal/chat/store.go::Store::CreateSession` |
| Q-91 | `select chat_sessions \| eq(id, user_id) \| - \| -` | PK(chat_sessions) | `backend/internal/chat/attachments.go::Attachments::ownedSession`, `backend/internal/chat/store.go::Store::GetQueued`, `backend/internal/chat/store.go::Store::GetSession`, `backend/internal/chat/store.go::Store::TakeQueued`, `backend/internal/chat/store.go::Store::appendMessage` |
| Q-92 | `select chat_sessions \| eq(user_id) \| - \| order(updated_at desc, id desc)` | idx_chat_sessions_user_updated | `backend/internal/chat/store.go::Store::Conversation` |
| Q-93 | `update chat_sessions \| eq(id) \| - \| -` | PK(chat_sessions) | `backend/internal/chat/store.go::Store::appendMessage` |
| Q-94 | `insert chat_messages \| - \| - \| -` | — | `backend/internal/chat/store.go::Store::appendMessage` |
| Q-95 | `select chat_messages \| eq(id) \| - \| -` | PK(chat_messages) | `backend/internal/chat/store.go::Store::appendMessage` |
| Q-114 | `select chat_messages \| eq(session_id) \| - \| order(id desc)` | idx_chat_messages_session | `backend/internal/chat/store.go::Store::LatestMessages` |
| Q-105 | `select chat_messages \| eq(session_id) \| range(id) \| order(id asc)` | idx_chat_messages_session | `backend/internal/chat/store.go::Store::MessagesAfter` |
| Q-115 | `select chat_messages \| eq(session_id) \| range(id) \| order(id desc)` | idx_chat_messages_session | `backend/internal/chat/store.go::Store::MessagesBefore` |
| Q-107 | `select chat_messages \| eq(id, session_id) \| - \| -` | PK(chat_messages) | `backend/internal/chat/store.go::Store::Request` |
| Q-108 | `select chat_messages \| eq(role, session_id) \| - \| order(id desc)` | idx_chat_messages_session | `backend/internal/chat/store.go::Store::RequestsWithReceipt` |
| Q-97 | `update chat_sessions \| eq(id, user_id) \| - \| -` | PK(chat_sessions) | `backend/internal/chat/store.go::Store::SetQueued`, `backend/internal/chat/store.go::Store::TakeQueued`, `backend/internal/chat/store.go::Store::setPlatform` |
| Q-98 | `insert commit_status_requests \| - \| - \| -` | — | `backend/internal/commitstatus/store.go::Store::Create` |
| Q-99 | `select approval_caller_keys,commit_status_requests \| eq(approval_caller_keys.id=commit_status_requests.caller_key_id, commit_status_requests.id, commit_status_requests.user_id) \| - \| -` | approval_caller_keys: PK(approval_caller_keys); commit_status_requests: PK(commit_status_requests) | `backend/internal/commitstatus/store.go::Store::Get` |
| Q-100 | `select approval_caller_keys,commit_status_requests \| eq(approval_caller_keys.id=commit_status_requests.caller_key_id, commit_status_requests.status, commit_status_requests.user_id) \| - \| order(commit_status_requests.created_at desc, commit_status_requests.id desc)` | approval_caller_keys: PK(approval_caller_keys); commit_status_requests: idx_commit_status_requests_user_status_created | `backend/internal/commitstatus/store.go::Store::ListPending` |
| Q-101 | `select approval_caller_keys,commit_status_requests \| eq(approval_caller_keys.id=commit_status_requests.caller_key_id, commit_status_requests.status, commit_status_requests.user_id) \| - \| order(commit_status_requests.processed_at desc, commit_status_requests.id desc)` | approval_caller_keys: PK(approval_caller_keys); commit_status_requests: idx_commit_status_requests_user_status_created | `backend/internal/commitstatus/store.go::Store::ListHistory` |
| Q-102 | `update commit_status_requests \| eq(id, status, user_id) \| - \| -` | PK(commit_status_requests) | `backend/internal/commitstatus/store.go::Store::markApproved`, `backend/internal/commitstatus/store.go::Store::markRejected`, `backend/internal/commitstatus/store.go::Store::setLastError` |
| Q-119 | `insert approval_caller_keys,commit_status_requests \| eq(approval_caller_keys.id, approval_caller_keys.user_id, commit_status_requests.context, commit_status_requests.owner, commit_status_requests.repo, commit_status_requests.sha, commit_status_requests.status, commit_status_requests.user_id) \| - \| -` | approval_caller_keys: PK(approval_caller_keys); commit_status_requests: idx_commit_status_requests_user_status_created | `backend/internal/commitstatus/store.go::Store::CreateForTarget` |
| Q-116 | `select approval_caller_keys,commit_status_requests \| eq(approval_caller_keys.id=commit_status_requests.caller_key_id, commit_status_requests.owner, commit_status_requests.repo, commit_status_requests.status, commit_status_requests.user_id) \| - \| order(commit_status_requests.created_at desc, commit_status_requests.id desc)` | approval_caller_keys: PK(approval_caller_keys); commit_status_requests: idx_commit_status_requests_user_status_created | `backend/internal/commitstatus/store.go::Store::PendingForRepository` |
| Q-117 | `select approval_caller_keys,commit_status_requests \| eq(approval_caller_keys.id=commit_status_requests.caller_key_id, commit_status_requests.context, commit_status_requests.owner, commit_status_requests.repo, commit_status_requests.sha, commit_status_requests.status, commit_status_requests.user_id) \| - \| order(commit_status_requests.created_at desc, commit_status_requests.id desc)` | approval_caller_keys: PK(approval_caller_keys); commit_status_requests: idx_commit_status_requests_user_status_created | `backend/internal/commitstatus/store.go::Store::ForTarget`, `backend/internal/commitstatus/store.go::Store::PendingForTarget` |
| Q-104 | `update chat_sessions \| eq(id, queued_id, user_id) \| - \| -` | PK(chat_sessions) | `backend/internal/chat/store.go::Store::ClearQueued` |
| Q-109 | `insert chat_attachments \| - \| - \| -` | — | `backend/internal/chat/attachments.go::Attachments::Put` |
| Q-110 | `select chat_attachments \| eq(id) \| - \| -` | PK(chat_attachments) | `backend/internal/chat/attachments.go::Attachments::Put`, `backend/internal/chat/attachments.go::Attachments::sweepOrphans` |
| Q-111 | `select chat_attachments \| eq(id, session_id, user_id) \| - \| -` | PK(chat_attachments) | `backend/internal/chat/attachments.go::Attachments::Delete`, `backend/internal/chat/attachments.go::Attachments::Resolve` |
| Q-112 | `select chat_attachments \| - \| range(created_at) \| -` | idx_chat_attachments_created | `backend/internal/chat/attachments.go::Attachments::Prune` |
| Q-113 | `delete chat_attachments \| eq(id) \| - \| -` | PK(chat_attachments) | `backend/internal/chat/attachments.go::Attachments::Delete`, `backend/internal/chat/attachments.go::Attachments::Prune`, `backend/internal/chat/attachments.go::Attachments::Put` |
| Q-120 | `insert chat_message_attachments \| - \| - \| -` | — | `backend/internal/chat/store.go::Store::appendMessage` |
| Q-121 | `select chat_message_attachments,chat_messages \| eq(chat_message_attachments.message_id, chat_messages.session_id) \| range(chat_messages.id) \| order(chat_message_attachments.message_id asc, chat_message_attachments.position asc)` | chat_message_attachments: PK(chat_message_attachments); chat_messages: idx_chat_messages_session | `backend/internal/chat/store.go::loadAttachments` |
| Q-122 | `select chat_message_attachments \| eq(message_id) \| - \| order(position asc)` | PK(chat_message_attachments) | `backend/internal/chat/store.go::loadMessageAttachments` |
| Q-130 | `select app_installations,app_update_requests \| eq(app_installations.id=app_update_requests.installation_ref, app_update_requests.installation_ref, app_update_requests.state) \| - \| -` | app_installations: PK(app_installations); app_update_requests: idx_app_update_requests_active | `backend/internal/appupdate/store.go::Store::Active` |
| Q-131 | `select app_releases \| eq(version_code) \| - \| -` | PK(app_releases) | `backend/internal/appupdate/store.go::Store::AddRelease` |
| Q-132 | `upsert app_releases \| eq(version_code) \| - \| -` | — | `backend/internal/appupdate/store.go::Store::AddRelease` |
| Q-133 | `update app_update_requests \| eq(id, state, user_id) \| - \| -` | PK(app_update_requests) | `backend/internal/appupdate/store.go::Store::Advance` |
| Q-134 | `select app_installations,app_update_requests \| eq(app_installations.id=app_update_requests.installation_ref, app_update_requests.id, app_update_requests.user_id) \| - \| -` | app_installations: PK(app_installations); app_update_requests: PK(app_update_requests) | `backend/internal/appupdate/store.go::Store::Get` |
| Q-135 | `select app_installations \| eq(user_id) \| - \| order(reported_at desc)` | UNIQUE(app_installations.user_id,app_installations.installation_id) | `backend/internal/appupdate/store.go::Store::Installations` |
| Q-136 | `select app_releases \| eq(available) \| - \| order(version_code desc)` | idx_app_releases_available_version | `backend/internal/appupdate/store.go::Store::Latest`, `backend/internal/appupdate/store.go::Store::Retire` |
| Q-137 | `select app_installations,app_update_requests \| eq(app_installations.id=app_update_requests.installation_ref, app_update_requests.user_id) \| - \| order(app_update_requests.created_at desc)` | app_installations: PK(app_installations); app_update_requests: idx_app_update_requests_user_created | `backend/internal/appupdate/store.go::Store::Recent` |
| Q-138 | `select app_releases \| eq(available, version_code) \| - \| -` | PK(app_releases) | `backend/internal/appupdate/store.go::Store::Release` |
| Q-139 | `update app_update_requests \| eq(installation_ref, state) \| range(target_version) \| -` | idx_app_update_requests_active | `backend/internal/appupdate/store.go::Store::Report` |
| Q-140 | `upsert app_installations \| eq(installation_id, user_id) \| - \| -` | — | `backend/internal/appupdate/store.go::Store::Report` |
| Q-141 | `update app_releases \| eq(version_code) \| - \| -` | PK(app_releases) | `backend/internal/appupdate/store.go::Store::Retire` |
| Q-142 | `insert app_update_requests \| - \| - \| -` | — | `backend/internal/appupdate/store.go::Store::Start` |
| Q-143 | `update app_update_requests \| eq(state, user_id) \| range(updated_at) \| -` | idx_app_update_requests_user_created | `backend/internal/appupdate/store.go::Store::expire` |
| Q-144 | `select app_installations \| eq(installation_id, user_id) \| - \| -` | UNIQUE(app_installations.user_id,app_installations.installation_id) | `backend/internal/appupdate/store.go::Store::installation` |

## 수동 형태

정적으로 형태를 뽑을 수 없는 지점이다. 체커가 추출 불가로 보고한 지점 집합과 이 표의 지점 집합은 같아야 하고, 대표 SQL 의 형태는 지목한 패턴의 형태와 같아야 한다(체커가 둘 다 확인한다). 대표 SQL 은 판정 슬라이스 (3)의 플랜 입력이다.

| 호출 지점 | 패턴 ID | 대표 SQL | 추출 불가 사유 |
| --- | --- | --- | --- |
| `backend/internal/scratchpad/store.go::Store::Move` | Q-38 | `INSERT INTO personal_todos (user_id, title) VALUES (?, ?)` | SQL 을 런타임에 `moveInserts[target]` 로 고른다 — 대상 테이블마다 한 행(대표 SQL 은 `moveInserts` 값 그대로) |
| `backend/internal/scratchpad/store.go::Store::Move` | Q-39 | `INSERT INTO work_todos (user_id, title) VALUES (?, ?)` | SQL 을 런타임에 `moveInserts[target]` 로 고른다 — 대상 테이블마다 한 행(대표 SQL 은 `moveInserts` 값 그대로) |
| `backend/internal/scratchpad/store.go::Store::Move` | Q-03 | `INSERT INTO affirmations (user_id, text, priority) VALUES (?, ?, 'normal')` | SQL 을 런타임에 `moveInserts[target]` 로 고른다 — 대상 테이블마다 한 행(대표 SQL 은 `moveInserts` 값 그대로) |
| `backend/internal/scratchpad/store.go::Store::Move` | Q-25 | `INSERT INTO routines (user_id, name, start_day) VALUES (?, ?, date('now'))` | SQL 을 런타임에 `moveInserts[target]` 로 고른다 — 대상 테이블마다 한 행(대표 SQL 은 `moveInserts` 값 그대로) |
| `backend/internal/todos/store.go::Store::List` | Q-40 | `SELECT id, title, memo, due_date, priority, completed_at, created_at, updated_at FROM personal_todos WHERE user_id = ? ORDER BY completed_at IS NOT NULL, completed_at DESC, due_date IS NULL, due_date, created_at DESC, id DESC` | 테이블을 런타임에 `area` 로 고른다(`table(area)` → `personal_todos`·`work_todos`, `+tbl+` 연결) — 테이블마다 한 행 |
| `backend/internal/todos/store.go::Store::List` | Q-41 | `SELECT id, title, memo, due_date, priority, completed_at, created_at, updated_at FROM work_todos WHERE user_id = ? ORDER BY completed_at IS NOT NULL, completed_at DESC, due_date IS NULL, due_date, created_at DESC, id DESC` | 테이블을 런타임에 `area` 로 고른다(`table(area)` → `personal_todos`·`work_todos`, `+tbl+` 연결) — 테이블마다 한 행 |
| `backend/internal/todos/store.go::Store::Get` | Q-42 | `SELECT id, title, memo, due_date, priority, completed_at, created_at, updated_at FROM personal_todos WHERE id = ? AND user_id = ?` | 테이블을 런타임에 `area` 로 고른다(`table(area)` → `personal_todos`·`work_todos`, `+tbl+` 연결) — 테이블마다 한 행 |
| `backend/internal/todos/store.go::Store::Get` | Q-43 | `SELECT id, title, memo, due_date, priority, completed_at, created_at, updated_at FROM work_todos WHERE id = ? AND user_id = ?` | 테이블을 런타임에 `area` 로 고른다(`table(area)` → `personal_todos`·`work_todos`, `+tbl+` 연결) — 테이블마다 한 행 |
| `backend/internal/todos/store.go::Store::Create` | Q-38 | `INSERT INTO personal_todos (user_id, title, memo, due_date, priority, completed_at) VALUES (?, ?, ?, ?, ?, ?)` | 테이블을 런타임에 `area` 로 고른다(`table(area)` → `personal_todos`·`work_todos`, `+tbl+` 연결) — 테이블마다 한 행 |
| `backend/internal/todos/store.go::Store::Create` | Q-39 | `INSERT INTO work_todos (user_id, title, memo, due_date, priority, completed_at) VALUES (?, ?, ?, ?, ?, ?)` | 테이블을 런타임에 `area` 로 고른다(`table(area)` → `personal_todos`·`work_todos`, `+tbl+` 연결) — 테이블마다 한 행 |
| `backend/internal/todos/store.go::Store::Update` | Q-44 | `UPDATE personal_todos SET title = ?, memo = ?, due_date = ?, priority = ?, completed_at = ?, updated_at = unixepoch() WHERE id = ? AND user_id = ?` | 테이블을 런타임에 `area` 로 고른다(`table(area)` → `personal_todos`·`work_todos`, `+tbl+` 연결) — 테이블마다 한 행 |
| `backend/internal/todos/store.go::Store::Update` | Q-45 | `UPDATE work_todos SET title = ?, memo = ?, due_date = ?, priority = ?, completed_at = ?, updated_at = unixepoch() WHERE id = ? AND user_id = ?` | 테이블을 런타임에 `area` 로 고른다(`table(area)` → `personal_todos`·`work_todos`, `+tbl+` 연결) — 테이블마다 한 행 |
| `backend/internal/todos/store.go::Store::Delete` | Q-46 | `DELETE FROM personal_todos WHERE id = ? AND user_id = ?` | 테이블을 런타임에 `area` 로 고른다(`table(area)` → `personal_todos`·`work_todos`, `+tbl+` 연결) — 테이블마다 한 행 |
| `backend/internal/todos/store.go::Store::Delete` | Q-47 | `DELETE FROM work_todos WHERE id = ? AND user_id = ?` | 테이블을 런타임에 `area` 로 고른다(`table(area)` → `personal_todos`·`work_todos`, `+tbl+` 연결) — 테이블마다 한 행 |

## 미사용 인덱스

어떤 패턴의 플랜도 쓰지 않는 인덱스(PK 제외)다. 체커가 계산한 집합과 이 표의 집합은 양방향으로 같아야 한다. **등재만 하고 지우지 않는다** — 무결성 제약, 운영 중 수동 조회처럼 플랜이 보지 못하는 존재 이유가 있을 수 있고, 삭제는 사람의 결정이다.

| 인덱스 | 테이블 | 비고 |
| --- | --- | --- |
| `UNIQUE(approval_requests.caller_key_id,approval_requests.external_id)` | `approval_requests` | `Q-54` 삽입의 무결성 제약 — 위반이 `ErrDuplicateExternal` 이 된다 |
| `idx_notif_history_user_created` | `notification_history` | - |
| `idx_users_oidc_sub` | `users` | `UNIQUE(users.oidc_sub)` 와 컬럼이 같다 — 엔진은 `Q-06` 에 UNIQUE 쪽을 고른다 |
