# ERD

`backend/migrations` 의 up 파일을 빈 DB 에 전부 적용한 스키마의 지도다. 규칙과 체커는 [`README.md`](README.md) 에 있다 — 표가 스키마와 어긋나면 ERD 를 고친다.

```mermaid
erDiagram
    approval_caller_keys ||--o{ approval_requests : caller_key_id
    approval_caller_keys ||--o{ commit_status_requests : caller_key_id
    approval_caller_keys ||--o{ external_notifications : caller_key_id
    chat_messages ||--o{ chat_message_attachments : message_id
    chat_sessions ||--o{ chat_attachments : session_id
    chat_sessions ||--o{ chat_messages : session_id
    chat_sessions ||--o{ chat_send_keys : session_id
    chat_sessions ||--o{ chat_sends : session_id
    chat_sessions ||--o{ chat_topics : session_id
    chat_topic_notes ||--o{ chat_topic_note_attachments : note_id
    chat_topics |o--o{ chat_messages : topic_id
    chat_topics ||--o{ chat_topic_notes : topic_id
    chat_topics ||--o{ chat_topic_tasks : topic_id
    routine_steps ||--o{ routine_step_checks : step_id
    routines ||--o{ routine_steps : routine_id
    users ||--o{ affirmations : user_id
    users ||--o{ approval_caller_keys : user_id
    users ||--o{ approval_requests : user_id
    users ||--o{ chat_attachments : user_id
    users ||--o{ chat_sends : user_id
    users ||--o{ chat_sessions : user_id
    users ||--o{ chat_topics : user_id
    users ||--o{ commit_status_requests : user_id
    users ||--o{ device_tokens : user_id
    users ||--o{ external_notifications : user_id
    users ||--o{ mail_accounts : user_id
    users ||--o{ notification_history : user_id
    users ||--o{ personal_todos : user_id
    users ||--o{ routines : user_id
    users ||--o{ scratchpad_items : user_id
    users ||--o{ user_excluded_repos : user_id
    users ||--o{ work_todos : user_id
    users ||--o| user_approval_settings : user_id
    users ||--o| user_notification_settings : user_id
```

## 엔티티

### `affirmations`

의미: [`affirmations.Affirmation`](../../backend/internal/affirmations/store.go)

| 컬럼 | 타입 | NULL | 키 |
| --- | --- | --- | --- |
| `id` | INTEGER | NO | PK |
| `user_id` | INTEGER | NO | FK → users.id |
| `text` | TEXT | NO |  |
| `priority` | TEXT | NO |  |
| `created_at` | INTEGER | NO |  |
| `updated_at` | INTEGER | NO |  |

| 인덱스 | 컬럼 | UNIQUE | 조건 |
| --- | --- | --- | --- |
| `idx_affirmations_user_id` | `user_id` | NO | - |

### `approval_caller_keys`

의미: [`approvals.CallerKey`](../../backend/internal/approvals/store.go)

| 컬럼 | 타입 | NULL | 키 |
| --- | --- | --- | --- |
| `id` | INTEGER | NO | PK |
| `user_id` | INTEGER | NO | FK → users.id |
| `name` | TEXT | NO |  |
| `key_hash` | TEXT | NO |  |
| `key_prefix` | TEXT | NO |  |
| `created_at` | INTEGER | NO |  |
| `last_used_at` | INTEGER | YES |  |
| `revoked_at` | INTEGER | YES |  |
| `kind` | TEXT | NO |  |
| `service_account` | TEXT | YES |  |

| 인덱스 | 컬럼 | UNIQUE | 조건 |
| --- | --- | --- | --- |
| `UNIQUE(approval_caller_keys.key_hash)` | `key_hash` | YES | - |
| `idx_approval_caller_keys_active_name` | `user_id`, `name` | YES | `revoked_at IS NULL` |
| `idx_approval_caller_keys_active_service_account` | `service_account` | YES | `revoked_at IS NULL AND kind = 'k8s_sa'` |
| `idx_approval_caller_keys_user_created` | `user_id`, `created_at` | NO | - |

### `approval_requests`

의미: [`approvals.Request`](../../backend/internal/approvals/store.go)

| 컬럼 | 타입 | NULL | 키 |
| --- | --- | --- | --- |
| `id` | TEXT | YES | PK |
| `user_id` | INTEGER | NO | FK → users.id |
| `caller_key_id` | INTEGER | NO | FK → approval_caller_keys.id |
| `external_id` | TEXT | NO |  |
| `context` | TEXT | NO |  |
| `requester_name` | TEXT | NO |  |
| `status` | TEXT | NO |  |
| `decision_mode` | TEXT | YES |  |
| `created_at` | INTEGER | NO |  |
| `expires_at` | INTEGER | YES |  |
| `processed_at` | INTEGER | YES |  |
| `session_id` | TEXT | NO |  |
| `session_name` | TEXT | NO |  |
| `reason` | TEXT | NO |  |

| 인덱스 | 컬럼 | UNIQUE | 조건 |
| --- | --- | --- | --- |
| `UNIQUE(approval_requests.caller_key_id,approval_requests.external_id)` | `caller_key_id`, `external_id` | YES | - |
| `idx_approval_requests_user_status_created` | `user_id`, `status`, `created_at` | NO | - |

### `chat_messages`

의미: [`chat.Message`](../../backend/internal/chat/store.go)

| 컬럼 | 타입 | NULL | 키 |
| --- | --- | --- | --- |
| `id` | INTEGER | NO | PK |
| `session_id` | INTEGER | NO | FK → chat_sessions.id |
| `role` | TEXT | NO |  |
| `content` | TEXT | NO |  |
| `created_at` | INTEGER | NO |  |
| `interrupted` | INTEGER | NO |  |
| `platform_ticket` | TEXT | NO |  |
| `platform_seq` | INTEGER | NO |  |
| `topic_held` | TEXT | NO |  |
| `topic_id` | INTEGER | YES | FK → chat_topics.id |
| `topic_kind` | TEXT | NO |  |
| `topic_run` | INTEGER | NO |  |

| 인덱스 | 컬럼 | UNIQUE | 조건 |
| --- | --- | --- | --- |
| `idx_chat_messages_session` | `session_id`, `id` | NO | - |
| `idx_chat_messages_held` | `session_id`, `id` | NO | `topic_held <> ''` |
| `idx_chat_messages_topic` | `topic_id`, `id` | NO | `topic_id IS NOT NULL` |

### `chat_message_attachments`

의미: [`chat.MessageAttachment`](../../backend/internal/chat/store.go)

| 컬럼 | 타입 | NULL | 키 |
| --- | --- | --- | --- |
| `message_id` | INTEGER | NO | PK, FK → chat_messages.id |
| `position` | INTEGER | NO | PK |
| `filename` | TEXT | NO |  |
| `kind` | TEXT | NO |  |
| `bytes` | INTEGER | NO |  |
| `sha256` | TEXT | NO |  |

### `chat_attachments`

의미: [`chat.Attachment`](../../backend/internal/chat/attachments.go)

| 컬럼 | 타입 | NULL | 키 |
| --- | --- | --- | --- |
| `id` | TEXT | YES | PK |
| `user_id` | INTEGER | NO | FK → users.id |
| `session_id` | INTEGER | NO | FK → chat_sessions.id |
| `filename` | TEXT | NO |  |
| `kind` | TEXT | NO |  |
| `bytes` | INTEGER | NO |  |
| `sha256` | TEXT | NO |  |
| `created_at` | INTEGER | NO |  |

| 인덱스 | 컬럼 | UNIQUE | 조건 |
| --- | --- | --- | --- |
| `idx_chat_attachments_created` | `created_at` | NO | - |

### `chat_sessions`

의미: [`chat.Session`](../../backend/internal/chat/store.go)

| 컬럼 | 타입 | NULL | 키 |
| --- | --- | --- | --- |
| `id` | INTEGER | NO | PK |
| `user_id` | INTEGER | NO | FK → users.id |
| `title` | TEXT | NO |  |
| `created_at` | INTEGER | NO |  |
| `updated_at` | INTEGER | NO |  |
| `platform_session_id` | TEXT | NO |  |
| `transcript_offset` | INTEGER | NO |  |
| `transcript_delivered` | INTEGER | NO |  |
| `queued_content` | TEXT | YES |  |
| `queued_at` | INTEGER | YES |  |
| `queued_id` | TEXT | YES |  |
| `queued_attachments` | TEXT | YES |  |
| `queued_topic_id` | INTEGER | YES |  |

| 인덱스 | 컬럼 | UNIQUE | 조건 |
| --- | --- | --- | --- |
| `idx_chat_sessions_user_updated` | `user_id`, `updated_at DESC`, `id DESC` | NO | - |

### `chat_send_keys`

의미: [`chat.sendKey`](../../backend/internal/chat/send_keys.go)

| 컬럼 | 타입 | NULL | 키 |
| --- | --- | --- | --- |
| `session_id` | INTEGER | NO | PK, FK → chat_sessions.id |
| `client_key` | TEXT | NO | PK |
| `digest` | TEXT | NO |  |
| `send_id` | TEXT | NO |  |
| `message_id` | INTEGER | NO |  |
| `outcome` | TEXT | NO |  |
| `created_at` | INTEGER | NO |  |

| 인덱스 | 컬럼 | UNIQUE | 조건 |
| --- | --- | --- | --- |
| `UNIQUE(chat_send_keys.send_id)` | `send_id` | YES | - |

### `chat_sends`

의미: [`chat.openSend`](../../backend/internal/chat/sends.go)

| 컬럼 | 타입 | NULL | 키 |
| --- | --- | --- | --- |
| `turn_key` | TEXT | YES | PK |
| `user_id` | INTEGER | NO | FK → users.id |
| `session_id` | INTEGER | NO | FK → chat_sessions.id |
| `platform_session_id` | TEXT | NO |  |
| `epoch` | TEXT | NO |  |
| `state` | TEXT | NO |  |
| `attempts` | INTEGER | NO |  |
| `request` | TEXT | NO |  |
| `created_at` | INTEGER | NO |  |

| 인덱스 | 컬럼 | UNIQUE | 조건 |
| --- | --- | --- | --- |
| `idx_chat_sends_session` | `session_id`, `created_at` | NO | - |

### `chat_topic_note_attachments`

의미: [`chat.MessageAttachment`](../../backend/internal/chat/store.go)

| 컬럼 | 타입 | NULL | 키 |
| --- | --- | --- | --- |
| `note_id` | INTEGER | NO | PK, FK → chat_topic_notes.id |
| `position` | INTEGER | NO | PK |
| `attachment_id` | TEXT | NO |  |
| `filename` | TEXT | NO |  |
| `kind` | TEXT | NO |  |
| `bytes` | INTEGER | NO |  |
| `sha256` | TEXT | NO |  |

| 인덱스 | 컬럼 | UNIQUE | 조건 |
| --- | --- | --- | --- |
| `idx_chat_topic_note_attachments_attachment` | `attachment_id` | NO | - |

### `chat_topic_notes`

의미: [`chat.TopicNote`](../../backend/internal/chat/topics.go)

| 컬럼 | 타입 | NULL | 키 |
| --- | --- | --- | --- |
| `id` | INTEGER | NO | PK |
| `topic_id` | INTEGER | NO | FK → chat_topics.id |
| `content` | TEXT | NO |  |
| `delivered` | INTEGER | NO |  |
| `client_key` | TEXT | NO |  |
| `client_digest` | TEXT | NO |  |
| `created_at` | INTEGER | NO |  |

| 인덱스 | 컬럼 | UNIQUE | 조건 |
| --- | --- | --- | --- |
| `idx_chat_topic_notes_client_key` | `topic_id`, `client_key` | YES | `client_key <> ''` |
| `idx_chat_topic_notes_topic` | `topic_id`, `id` | NO | - |

### `chat_topic_tasks`

의미: [`chat.TopicTask`](../../backend/internal/chat/topics.go)

| 컬럼 | 타입 | NULL | 키 |
| --- | --- | --- | --- |
| `topic_id` | INTEGER | NO | PK, FK → chat_topics.id |
| `task_id` | TEXT | NO | PK |
| `title` | TEXT | NO |  |
| `source` | TEXT | NO |  |
| `run` | INTEGER | NO |  |
| `created_at` | INTEGER | NO |  |

### `chat_topics`

의미: [`chat.Topic`](../../backend/internal/chat/topics.go)

| 컬럼 | 타입 | NULL | 키 |
| --- | --- | --- | --- |
| `id` | INTEGER | NO | PK |
| `user_id` | INTEGER | NO | FK → users.id |
| `session_id` | INTEGER | NO | FK → chat_sessions.id |
| `title` | TEXT | NO |  |
| `title_source` | TEXT | NO |  |
| `state` | TEXT | NO |  |
| `position` | INTEGER | NO |  |
| `needs_context` | INTEGER | NO |  |
| `told_session` | TEXT | NO |  |
| `summary_agreed` | TEXT | NO |  |
| `summary_result` | TEXT | NO |  |
| `summary_open` | TEXT | NO |  |
| `summary_next` | TEXT | NO |  |
| `summary_message_id` | INTEGER | NO |  |
| `proposal` | TEXT | NO |  |
| `investigation_state` | TEXT | NO |  |
| `investigation_run` | INTEGER | NO |  |
| `investigation_question` | TEXT | NO |  |
| `investigation_result` | TEXT | NO |  |
| `investigation_at` | INTEGER | NO |  |
| `client_key` | TEXT | NO |  |
| `client_digest` | TEXT | NO |  |
| `rev` | INTEGER | NO |  |
| `created_at` | INTEGER | NO |  |
| `updated_at` | INTEGER | NO |  |

| 인덱스 | 컬럼 | UNIQUE | 조건 |
| --- | --- | --- | --- |
| `idx_chat_topics_client_key` | `user_id`, `client_key` | YES | `client_key <> ''` |
| `idx_chat_topics_one_active` | `user_id` | YES | `state = 'active'` |
| `idx_chat_topics_user_state` | `user_id`, `state`, `position`, `id` | NO | - |

### `commit_status_requests`

의미: [`commitstatus.Request`](../../backend/internal/commitstatus/store.go)

| 컬럼 | 타입 | NULL | 키 |
| --- | --- | --- | --- |
| `id` | TEXT | YES | PK |
| `user_id` | INTEGER | NO | FK → users.id |
| `caller_key_id` | INTEGER | NO | FK → approval_caller_keys.id |
| `owner` | TEXT | NO |  |
| `repo` | TEXT | NO |  |
| `sha` | TEXT | NO |  |
| `state` | TEXT | NO |  |
| `context` | TEXT | NO |  |
| `description` | TEXT | NO |  |
| `target_url` | TEXT | NO |  |
| `requester` | TEXT | NO |  |
| `reason` | TEXT | NO |  |
| `session_id` | TEXT | NO |  |
| `session_name` | TEXT | NO |  |
| `status` | TEXT | NO |  |
| `github_status_id` | INTEGER | YES |  |
| `last_error` | TEXT | NO |  |
| `created_at` | INTEGER | NO |  |
| `processed_at` | INTEGER | YES |  |

| 인덱스 | 컬럼 | UNIQUE | 조건 |
| --- | --- | --- | --- |
| `idx_commit_status_requests_user_status_created` | `user_id`, `status`, `created_at` | NO | - |

### `device_tokens`

의미: [`devicetokens`](../../backend/internal/devicetokens/store.go)

| 컬럼 | 타입 | NULL | 키 |
| --- | --- | --- | --- |
| `id` | INTEGER | NO | PK |
| `user_id` | INTEGER | NO | FK → users.id |
| `token` | TEXT | NO |  |
| `platform` | TEXT | NO |  |
| `created_at` | INTEGER | NO |  |
| `updated_at` | INTEGER | NO |  |
| `name` | TEXT | NO |  |

| 인덱스 | 컬럼 | UNIQUE | 조건 |
| --- | --- | --- | --- |
| `UNIQUE(device_tokens.token)` | `token` | YES | - |
| `idx_device_tokens_user_id` | `user_id` | NO | - |

### `external_notifications`

의미: [`externalnotify.Item`](../../backend/internal/externalnotify/store.go)

| 컬럼 | 타입 | NULL | 키 |
| --- | --- | --- | --- |
| `id` | INTEGER | NO | PK |
| `user_id` | INTEGER | NO | FK → users.id |
| `caller_key_id` | INTEGER | NO | FK → approval_caller_keys.id |
| `requester` | TEXT | NO |  |
| `title` | TEXT | NO |  |
| `body` | TEXT | NO |  |
| `devices` | INTEGER | NO |  |
| `sent` | INTEGER | NO |  |
| `read_at` | INTEGER | YES |  |
| `created_at` | INTEGER | NO |  |

| 인덱스 | 컬럼 | UNIQUE | 조건 |
| --- | --- | --- | --- |
| `idx_external_notifications_user_id` | `user_id`, `id DESC` | NO | - |
| `idx_external_notifications_user_read` | `user_id`, `read_at` | NO | - |

### `mail_accounts`

의미: [`mail.Account`](../../backend/internal/mail/store.go)

| 컬럼 | 타입 | NULL | 키 |
| --- | --- | --- | --- |
| `id` | INTEGER | NO | PK |
| `user_id` | INTEGER | NO | FK → users.id |
| `email` | TEXT | NO |  |
| `imap_host` | TEXT | NO |  |
| `imap_port` | INTEGER | NO |  |
| `password_enc` | TEXT | NO |  |
| `needs_reconnect` | INTEGER | NO |  |
| `created_at` | INTEGER | NO |  |

| 인덱스 | 컬럼 | UNIQUE | 조건 |
| --- | --- | --- | --- |
| `UNIQUE(mail_accounts.user_id,mail_accounts.email)` | `user_id`, `email` | YES | - |

### `notification_history`

의미: [`notificationhistory.Item`](../../backend/internal/notificationhistory/store.go)

| 컬럼 | 타입 | NULL | 키 |
| --- | --- | --- | --- |
| `id` | INTEGER | NO | PK |
| `user_id` | INTEGER | NO | FK → users.id |
| `repo_full_name` | TEXT | NO |  |
| `pr_number` | INTEGER | YES |  |
| `pr_title` | TEXT | YES |  |
| `pr_url` | TEXT | YES |  |
| `commit_url` | TEXT | YES |  |
| `run_url` | TEXT | YES |  |
| `workflow_name` | TEXT | NO |  |
| `head_branch` | TEXT | NO |  |
| `conclusion` | TEXT | NO |  |
| `acknowledged_at` | INTEGER | YES |  |
| `created_at` | INTEGER | NO |  |
| `head_sha` | TEXT | NO |  |

| 인덱스 | 컬럼 | UNIQUE | 조건 |
| --- | --- | --- | --- |
| `idx_notif_history_user_acked` | `user_id`, `acknowledged_at` | NO | - |
| `idx_notif_history_user_created` | `user_id`, `created_at DESC` | NO | - |

### `personal_todos`

의미: [`todos.Todo`](../../backend/internal/todos/store.go)

| 컬럼 | 타입 | NULL | 키 |
| --- | --- | --- | --- |
| `id` | INTEGER | NO | PK |
| `user_id` | INTEGER | NO | FK → users.id |
| `title` | TEXT | NO |  |
| `memo` | TEXT | NO |  |
| `due_date` | TEXT | YES |  |
| `priority` | TEXT | YES |  |
| `completed_at` | INTEGER | YES |  |
| `created_at` | INTEGER | NO |  |
| `updated_at` | INTEGER | NO |  |

| 인덱스 | 컬럼 | UNIQUE | 조건 |
| --- | --- | --- | --- |
| `idx_personal_todos_user_id` | `user_id` | NO | - |

### `routine_step_checks`

의미: [`routines.DayStep`](../../backend/internal/routines/store.go)

| 컬럼 | 타입 | NULL | 키 |
| --- | --- | --- | --- |
| `step_id` | INTEGER | NO | PK, FK → routine_steps.id |
| `day` | TEXT | NO | PK |
| `checked_at` | INTEGER | NO |  |

### `routine_steps`

의미: [`routines.Step`](../../backend/internal/routines/store.go)

| 컬럼 | 타입 | NULL | 키 |
| --- | --- | --- | --- |
| `id` | INTEGER | NO | PK |
| `routine_id` | INTEGER | NO | FK → routines.id |
| `position` | INTEGER | NO |  |
| `title` | TEXT | NO |  |
| `created_at` | INTEGER | NO |  |

| 인덱스 | 컬럼 | UNIQUE | 조건 |
| --- | --- | --- | --- |
| `idx_routine_steps_routine_id` | `routine_id` | NO | - |

### `routines`

의미: [`routines.Routine`](../../backend/internal/routines/store.go)

| 컬럼 | 타입 | NULL | 키 |
| --- | --- | --- | --- |
| `id` | INTEGER | NO | PK |
| `user_id` | INTEGER | NO | FK → users.id |
| `name` | TEXT | NO |  |
| `cadence` | TEXT | NO |  |
| `weekdays` | INTEGER | NO |  |
| `month_day` | INTEGER | NO |  |
| `start_day` | TEXT | NO |  |
| `created_at` | INTEGER | NO |  |

| 인덱스 | 컬럼 | UNIQUE | 조건 |
| --- | --- | --- | --- |
| `idx_routines_user_id` | `user_id` | NO | - |

### `scratchpad_items`

의미: [`scratchpad.Item`](../../backend/internal/scratchpad/store.go)

| 컬럼 | 타입 | NULL | 키 |
| --- | --- | --- | --- |
| `id` | INTEGER | NO | PK |
| `user_id` | INTEGER | NO | FK → users.id |
| `text` | TEXT | NO |  |
| `source` | TEXT | NO |  |
| `captured_at` | INTEGER | NO |  |
| `created_at` | INTEGER | NO |  |

| 인덱스 | 컬럼 | UNIQUE | 조건 |
| --- | --- | --- | --- |
| `idx_scratchpad_items_user_id` | `user_id` | NO | - |

### `user_approval_settings`

의미: [`approvals.AutoResponse`](../../backend/internal/approvals/store.go)

| 컬럼 | 타입 | NULL | 키 |
| --- | --- | --- | --- |
| `user_id` | INTEGER | NO | PK, FK → users.id |
| `auto_response` | TEXT | NO |  |
| `updated_at` | INTEGER | NO |  |

### `user_excluded_repos`

의미: [`excludedrepos.ExcludedRepo`](../../backend/internal/excludedrepos/store.go)

| 컬럼 | 타입 | NULL | 키 |
| --- | --- | --- | --- |
| `id` | INTEGER | NO | PK |
| `user_id` | INTEGER | NO | FK → users.id |
| `repo_full_name` | TEXT | NO |  |
| `created_at` | INTEGER | NO |  |

| 인덱스 | 컬럼 | UNIQUE | 조건 |
| --- | --- | --- | --- |
| `UNIQUE(user_excluded_repos.user_id,user_excluded_repos.repo_full_name)` | `user_id`, `repo_full_name` | YES | - |
| `idx_user_excluded_repos_repo` | `repo_full_name` | NO | - |

### `user_notification_settings`

의미: [`notificationsettings.Settings`](../../backend/internal/notificationsettings/store.go)

| 컬럼 | 타입 | NULL | 키 |
| --- | --- | --- | --- |
| `user_id` | INTEGER | NO | PK, FK → users.id |
| `enabled` | INTEGER | NO |  |
| `outcomes` | TEXT | NO |  |
| `updated_at` | INTEGER | NO |  |

### `users`

의미: [`auth.User`](../../backend/internal/auth/middleware.go)

| 컬럼 | 타입 | NULL | 키 |
| --- | --- | --- | --- |
| `id` | INTEGER | NO | PK |
| `oidc_sub` | TEXT | NO |  |
| `created_at` | INTEGER | NO |  |

| 인덱스 | 컬럼 | UNIQUE | 조건 |
| --- | --- | --- | --- |
| `UNIQUE(users.oidc_sub)` | `oidc_sub` | YES | - |
| `idx_users_oidc_sub` | `oidc_sub` | NO | - |

### `work_todos`

의미: [`todos.Todo`](../../backend/internal/todos/store.go)

| 컬럼 | 타입 | NULL | 키 |
| --- | --- | --- | --- |
| `id` | INTEGER | NO | PK |
| `user_id` | INTEGER | NO | FK → users.id |
| `title` | TEXT | NO |  |
| `memo` | TEXT | NO |  |
| `due_date` | TEXT | YES |  |
| `priority` | TEXT | YES |  |
| `completed_at` | INTEGER | YES |  |
| `created_at` | INTEGER | NO |  |
| `updated_at` | INTEGER | NO |  |

| 인덱스 | 컬럼 | UNIQUE | 조건 |
| --- | --- | --- | --- |
| `idx_work_todos_user_id` | `user_id` | NO | - |
