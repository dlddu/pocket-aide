//go:build latency

package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/dlddu/pocket-aide/backend/internal/excludedrepos"
	"github.com/dlddu/pocket-aide/backend/internal/externalnotify"
	"github.com/dlddu/pocket-aide/backend/internal/notificationhistory"
	"github.com/dlddu/pocket-aide/backend/internal/routines"
	"github.com/dlddu/pocket-aide/backend/internal/scratchpad"
)

type body = map[string]any

type scenario struct {
	Route   string
	Name    string
	Limit   time.Duration
	Prepare func(w *world) (apiRequest, func(apiResponse))
}

func ok(w *world, status int, want body) func(apiResponse) {
	return func(got apiResponse) { w.expect(got, status, want) }
}

func gone(w *world, query string, args ...any) func(apiResponse) {
	return func(got apiResponse) {
		w.expect(got, http.StatusNoContent, nil)
		if n := w.count(query, args...); n != 0 {
			w.t.Errorf("%d rows are left, want 0", n)
		}
	}
}

func latencyScenarios() []scenario {
	return slices.Concat(
		accountScenarios(), localDataScenarios(), notificationScenarios(), mailScenarios(),
		chatScenarios(), chatTaskScenarios(), chatControlScenarios(), sessionScenarios(),
		approvalScenarios(), commitStatusScenarios(), externalCallerScenarios(),
	)
}

func accountScenarios() []scenario {
	return []scenario{
		{"GET /healthz", "DB 연결 확인", limitLocal, func(w *world) (apiRequest, func(apiResponse)) {
			return apiRequest{Method: "GET", Path: "/healthz"}, ok(w, 200, body{"status": "ok"})
		}},
		{"GET /api/auth/config", "로그인 설정", limitLocal, func(w *world) (apiRequest, func(apiResponse)) {
			return apiRequest{Method: "GET", Path: "/api/auth/config"},
				ok(w, 200, body{"client_id": latencyClientID, "audience": latencyAudience, "issuer": w.oidc.Issuer()})
		}},
		{"GET /api/me", "로그인한 사용자", limitLocal, func(w *world) (apiRequest, func(apiResponse)) {
			return w.get("/api/me"), ok(w, 200, body{"id": w.userID})
		}},
		{"POST /api/device-tokens", "안드로이드 기기 등록", limitLocal, func(w *world) (apiRequest, func(apiResponse)) {
			return w.with("POST", "/api/device-tokens", body{"token": fmt.Sprintf("new-%d", w.n), "platform": "android", "name": "Pixel"}),
				ok(w, 201, body{"ok": true})
		}},
		{"GET /api/excluded-repos", "20개", limitLocal, func(w *world) (apiRequest, func(apiResponse)) {
			w.insertMany(20, `INSERT INTO user_excluded_repos (user_id, repo_full_name) VALUES (?, ?)`,
				func(i int) []any { return []any{w.userID, fmt.Sprintf("dlddu/repo-%02d", i)} })
			return w.get("/api/excluded-repos"), ok(w, 200, body{"items.#": 20})
		}},
		{"POST /api/excluded-repos", "추가", limitLocal, func(w *world) (apiRequest, func(apiResponse)) {
			return w.with("POST", "/api/excluded-repos", body{"repo_full_name": "dlddu/pocket-aide"}),
				ok(w, 201, body{"repo_full_name": "dlddu/pocket-aide"})
		}},
		{"DELETE /api/excluded-repos/{id}", "삭제", limitLocal, func(w *world) (apiRequest, func(apiResponse)) {
			repo, err := excludedrepos.New(w.conn).Add(w.ctx, w.userID, "dlddu/pocket-aide")
			w.must(err)
			return w.delete(fmt.Sprintf("/api/excluded-repos/%d", repo.ID)),
				gone(w, `SELECT COUNT(*) FROM user_excluded_repos WHERE user_id = ?`, w.userID)
		}},
	}
}

func (w *world) todos(n int) int64 {
	w.insertMany(n, `INSERT INTO personal_todos (user_id, title, priority) VALUES (?, ?, 'normal')`,
		func(i int) []any { return []any{w.userID, fmt.Sprintf("할 일 %d", i+1)} })
	return int64(w.count(`SELECT MAX(id) FROM personal_todos WHERE user_id = ?`, w.userID))
}

func (w *world) affirmations(n int) int64 {
	w.insertMany(n, `INSERT INTO affirmations (user_id, text, priority) VALUES (?, ?, 'normal')`,
		func(i int) []any { return []any{w.userID, fmt.Sprintf("다짐 %d", i+1)} })
	return int64(w.count(`SELECT MAX(id) FROM affirmations WHERE user_id = ?`, w.userID))
}

const routineDay = "2026-12-23"

func (w *world) routines(n int) routines.Routine {
	w.t.Helper()
	var last routines.Routine
	for i := range n {
		created, err := routines.New(w.conn).Create(w.ctx, w.userID, fmt.Sprintf("루틴 %d", i+1),
			routines.Schedule{Cadence: "daily"}, "2026-01-01", []string{"물", "운동", "독서", "정리", "계획"})
		w.must(err)
		last = created
	}
	return last
}

func (w *world) note() scratchpad.Item {
	w.t.Helper()
	item, err := scratchpad.New(w.conn).Create(w.ctx, w.userID, "장보기", scratchpad.SourceText, nil)
	w.must(err)
	return item
}

func localDataScenarios() []scenario {
	return []scenario{
		{"GET /api/affirmations", "50개", limitLocal, func(w *world) (apiRequest, func(apiResponse)) {
			w.affirmations(50)
			return w.get("/api/affirmations"), ok(w, 200, body{"items.#": 50})
		}},
		{"POST /api/affirmations", "추가", limitLocal, func(w *world) (apiRequest, func(apiResponse)) {
			return w.with("POST", "/api/affirmations", body{"text": "꾸준히", "priority": "high"}),
				ok(w, 201, body{"text": "꾸준히", "priority": "high"})
		}},
		{"PATCH /api/affirmations/{id}", "수정", limitLocal, func(w *world) (apiRequest, func(apiResponse)) {
			id := w.affirmations(50)
			return w.with("PATCH", fmt.Sprintf("/api/affirmations/%d", id), body{"text": "새 다짐", "priority": "low"}),
				ok(w, 200, body{"id": id, "text": "새 다짐", "priority": "low"})
		}},
		{"DELETE /api/affirmations/{id}", "삭제", limitLocal, func(w *world) (apiRequest, func(apiResponse)) {
			return w.delete(fmt.Sprintf("/api/affirmations/%d", w.affirmations(1))),
				gone(w, `SELECT COUNT(*) FROM affirmations WHERE user_id = ?`, w.userID)
		}},
		{"GET /api/todos/{area}", "200개", limitLocal, func(w *world) (apiRequest, func(apiResponse)) {
			w.todos(200)
			return w.get("/api/todos/personal"), ok(w, 200, body{"items.#": 200})
		}},
		{"POST /api/todos/{area}", "추가", limitLocal, func(w *world) (apiRequest, func(apiResponse)) {
			return w.with("POST", "/api/todos/work", body{"title": "보고서", "due_date": "2026-12-31", "priority": "high"}),
				ok(w, 201, body{"title": "보고서", "due_date": "2026-12-31"})
		}},
		{"PATCH /api/todos/{area}/{id}", "완료 처리", limitLocal, func(w *world) (apiRequest, func(apiResponse)) {
			id := w.todos(200)
			return w.with("PATCH", fmt.Sprintf("/api/todos/personal/%d", id), body{"title": "끝낸 일", "done": true}),
				func(got apiResponse) {
					w.expect(got, 200, body{"id": id, "title": "끝낸 일"})
					if w.count(`SELECT COUNT(*) FROM personal_todos WHERE id = ? AND completed_at IS NOT NULL`, id) != 1 {
						w.t.Error("the todo is not completed")
					}
				}
		}},
		{"DELETE /api/todos/{area}/{id}", "삭제", limitLocal, func(w *world) (apiRequest, func(apiResponse)) {
			return w.delete(fmt.Sprintf("/api/todos/personal/%d", w.todos(1))),
				gone(w, `SELECT COUNT(*) FROM personal_todos WHERE user_id = ?`, w.userID)
		}},
		{"GET /api/scratchpad", "50개", limitLocal, func(w *world) (apiRequest, func(apiResponse)) {
			w.insertMany(50, `INSERT INTO scratchpad_items (user_id, text, source) VALUES (?, ?, 'text')`,
				func(i int) []any { return []any{w.userID, fmt.Sprintf("메모 %d", i+1)} })
			return w.get("/api/scratchpad"), ok(w, 200, body{"items.#": 50})
		}},
		{"POST /api/scratchpad", "추가", limitLocal, func(w *world) (apiRequest, func(apiResponse)) {
			return w.with("POST", "/api/scratchpad", body{"text": "떠오른 것", "source": "voice"}),
				ok(w, 201, body{"text": "떠오른 것", "source": "voice"})
		}},
		{"DELETE /api/scratchpad/{id}", "삭제", limitLocal, func(w *world) (apiRequest, func(apiResponse)) {
			return w.delete(fmt.Sprintf("/api/scratchpad/%d", w.note().ID)),
				gone(w, `SELECT COUNT(*) FROM scratchpad_items WHERE user_id = ?`, w.userID)
		}},
		{"POST /api/scratchpad/{id}/move", "투두로 이동", limitLocal, func(w *world) (apiRequest, func(apiResponse)) {
			return w.with("POST", fmt.Sprintf("/api/scratchpad/%d/move", w.note().ID), body{"target": "personal"}),
				ok(w, 200, body{"target": "personal", "todo.title": "장보기"})
		}},
		{"GET /api/routines", "루틴 20개 × 단계 5개", limitLocal, func(w *world) (apiRequest, func(apiResponse)) {
			w.routines(20)
			return w.get("/api/routines"), ok(w, 200, body{"items.#": 20, "items.0.steps.#": 5})
		}},
		{"POST /api/routines", "추가", limitLocal, func(w *world) (apiRequest, func(apiResponse)) {
			return w.with("POST", "/api/routines", body{"name": "아침", "cadence": "daily", "steps": []string{"물", "운동"}}),
				ok(w, 201, body{"name": "아침", "steps.#": 2})
		}},
		{"DELETE /api/routines/{id}", "삭제", limitLocal, func(w *world) (apiRequest, func(apiResponse)) {
			return w.delete(fmt.Sprintf("/api/routines/%d", w.routines(1).ID)),
				gone(w, `SELECT COUNT(*) FROM routines WHERE user_id = ?`, w.userID)
		}},
		{"POST /api/routines/{id}/steps", "단계 추가", limitLocal, func(w *world) (apiRequest, func(apiResponse)) {
			return w.with("POST", fmt.Sprintf("/api/routines/%d/steps", w.routines(1).ID), body{"title": "명상"}),
				ok(w, 201, body{"steps.#": 6, "steps.5.title": "명상"})
		}},
		{"DELETE /api/routines/{id}/steps/{stepID}", "단계 삭제", limitLocal, func(w *world) (apiRequest, func(apiResponse)) {
			r := w.routines(1)
			return w.delete(fmt.Sprintf("/api/routines/%d/steps/%d", r.ID, r.Steps[0].ID)),
				gone(w, `SELECT COUNT(*) FROM routine_steps WHERE id = ?`, r.Steps[0].ID)
		}},
		{"GET /api/routines/days/{day}", "루틴 20개의 하루", limitLocal, func(w *world) (apiRequest, func(apiResponse)) {
			w.routines(20)
			return w.get("/api/routines/days/" + routineDay), ok(w, 200, body{"day": routineDay, "items.#": 20, "items.0.total": 5})
		}},
		{"PATCH /api/routines/{id}/days/{day}/steps/{stepID}", "단계 체크", limitLocal, func(w *world) (apiRequest, func(apiResponse)) {
			r := w.routines(1)
			return w.with("PATCH", fmt.Sprintf("/api/routines/%d/days/%s/steps/%d", r.ID, routineDay, r.Steps[0].ID), body{"checked": true}),
				ok(w, 200, body{"done": 1, "total": 5, "steps.0.checked": true})
		}},
		{"GET /api/routines/{id}/history/{day}", "30일 기록", limitLocal, func(w *world) (apiRequest, func(apiResponse)) {
			r := w.routines(1)
			end, _ := time.Parse(time.DateOnly, routineDay)
			w.insertMany(150, `INSERT INTO routine_step_checks (step_id, day) VALUES (?, ?)`,
				func(i int) []any { return []any{r.Steps[i%5].ID, end.AddDate(0, 0, -i/5).Format(time.DateOnly)} })
			return w.get(fmt.Sprintf("/api/routines/%d/history/%s", r.ID, routineDay)),
				ok(w, 200, body{"items.#": 30, "items.29.day": routineDay, "items.29.completed": true})
		}},
	}
}

func (w *world) externalNotifications(n int) int64 {
	w.t.Helper()
	caller, _ := w.caller()
	var last int64
	for i := range n {
		id, err := externalnotify.NewStore(w.conn).Insert(w.ctx, w.userID, caller.KeyID,
			externalnotify.Notification{Title: fmt.Sprintf("알림 %d", i+1), Body: "본문", Requester: "agent"})
		w.must(err)
		last = id
	}
	return last
}

func (w *world) notificationHistory(n int) int64 {
	w.t.Helper()
	w.insertMany(n, `INSERT INTO notification_history (user_id, repo_full_name, pr_number, pr_title, workflow_name, conclusion) VALUES (?, 'dlddu/pocket-aide', ?, 'PR', 'CI', 'success')`,
		func(i int) []any { return []any{w.userID, i + 1} })
	return int64(w.count(`SELECT MAX(id) FROM notification_history WHERE user_id = ?`, w.userID))
}

func notificationScenarios() []scenario {
	return []scenario{
		{"GET /api/notification-history", "200건 중 첫 쪽", limitLocal, func(w *world) (apiRequest, func(apiResponse)) {
			last := w.notificationHistory(200)
			return w.get("/api/notification-history"), ok(w, 200, body{"items.#": 50, "items.0.id": last})
		}},
		{"POST /api/notification-history/{id}/ack", "읽음 처리", limitLocal, func(w *world) (apiRequest, func(apiResponse)) {
			id := w.notificationHistory(1)
			return w.with("POST", fmt.Sprintf("/api/notification-history/%d/ack", id), nil),
				gone(w, `SELECT COUNT(*) FROM notification_history WHERE id = ? AND acknowledged_at IS NULL`, id)
		}},
		{"GET /api/external-notifications", "60건 중 첫 쪽", limitLocal, func(w *world) (apiRequest, func(apiResponse)) {
			w.externalNotifications(60)
			return w.get("/api/external-notifications"), ok(w, 200, body{"items.#": 50, "unread_count": 60, "items.0.title": "알림 60"})
		}},
		{"GET /api/external-notifications/{id}", "한 건", limitLocal, func(w *world) (apiRequest, func(apiResponse)) {
			id := w.externalNotifications(1)
			return w.get(fmt.Sprintf("/api/external-notifications/%d", id)), ok(w, 200, body{"id": id, "title": "알림 1", "caller_name": "ci-agent"})
		}},
		{"POST /api/external-notifications/read-all", "60건", limitLocal, func(w *world) (apiRequest, func(apiResponse)) {
			w.externalNotifications(60)
			return w.with("POST", "/api/external-notifications/read-all", nil), ok(w, 200, body{"marked_count": 60, "unread_count": 0})
		}},
		{"POST /api/external-notifications/{id}/read", "한 건", limitLocal, func(w *world) (apiRequest, func(apiResponse)) {
			id := w.externalNotifications(1)
			return w.with("POST", fmt.Sprintf("/api/external-notifications/%d/read", id), nil),
				gone(w, `SELECT COUNT(*) FROM external_notifications WHERE id = ? AND read_at IS NULL`, id)
		}},
		{"GET /api/notification-settings", "기본값", limitLocal, func(w *world) (apiRequest, func(apiResponse)) {
			return w.get("/api/notification-settings"), ok(w, 200, body{"enabled": true, "outcomes": "both"})
		}},
		{"PATCH /api/notification-settings", "실패만 받기", limitLocal, func(w *world) (apiRequest, func(apiResponse)) {
			return w.with("PATCH", "/api/notification-settings", body{"outcomes": "failure"}), ok(w, 200, body{"enabled": true, "outcomes": "failure"})
		}},
	}
}

func mailScenarios() []scenario {
	return []scenario{
		{"GET /api/mail/accounts", "계정 3개", limitLocal, func(w *world) (apiRequest, func(apiResponse)) {
			for _, name := range []string{"a", "b", "c"} {
				w.mailAccount(name, 0)
			}
			return w.get("/api/mail/accounts"), ok(w, 200, body{"items.#": 3})
		}},
		{"POST /api/mail/accounts", "로그인 확인 후 저장", limitExternal, func(w *world) (apiRequest, func(apiResponse)) {
			email := w.mailbox("new", 0)
			return w.with("POST", "/api/mail/accounts", body{"email": email, "app_password": mailPassword, "imap_host": "127.0.0.1"}),
				ok(w, 201, body{"email": email, "imap_port": imapsPort, "needs_reconnect": false})
		}},
		{"PUT /api/mail/accounts/{id}/password", "로그인 확인 후 교체", limitExternal, func(w *world) (apiRequest, func(apiResponse)) {
			id := w.mailAccount("again", 0)
			w.insert(`UPDATE mail_accounts SET needs_reconnect = 1 WHERE id = ?`, id)
			return w.with("PUT", fmt.Sprintf("/api/mail/accounts/%d/password", id), body{"app_password": mailPassword}),
				gone(w, `SELECT COUNT(*) FROM mail_accounts WHERE id = ? AND needs_reconnect = 1`, id)
		}},
		{"DELETE /api/mail/accounts/{id}", "연결 해제", limitLocal, func(w *world) (apiRequest, func(apiResponse)) {
			return w.delete(fmt.Sprintf("/api/mail/accounts/%d", w.mailAccount("gone", 0))),
				gone(w, `SELECT COUNT(*) FROM mail_accounts WHERE user_id = ?`, w.userID)
		}},
		{"GET /api/mail/messages", "계정 3개를 동시에 · 각 20통", limitExternal, func(w *world) (apiRequest, func(apiResponse)) {
			for _, name := range []string{"a", "b", "c"} {
				w.mailAccount(name, 20)
			}
			return w.get("/api/mail/messages"), ok(w, 200, body{
				"items.#": 50, "items.0.subject": "메일 20", "items.0.preview": "본문 20",
				"accounts.#": 3, "accounts.0.status": "ok", "accounts.1.status": "ok", "accounts.2.status": "ok",
			})
		}},
	}
}

// settled waits for the reply the engine reads after it has answered the send.
func (w *world) settled(reply string) {
	w.t.Helper()
	w.eventually("the reply to be stored", func() bool {
		return w.count(`SELECT COUNT(*) FROM chat_messages m JOIN chat_sessions s ON s.id = m.session_id
			WHERE s.user_id = ? AND m.role = 'assistant' AND m.content = ?`, w.userID, reply) == 1
	})
}

func (w *world) sent(content string) func(apiResponse) {
	return func(got apiResponse) {
		w.expect(got, 202, body{"message.role": "user", "message.content": content})
		if !w.t.Failed() {
			w.settled("답: " + content)
		}
	}
}

func chatScenarios() []scenario {
	return []scenario{
		{"GET /api/chat", "새 답 하나를 따라잡는 첫 화면", limitExternal, func(w *world) (apiRequest, func(apiResponse)) {
			w.chatMessages(200)
			s := w.chatSession()
			w.platform.inspect(s, func(s *fakeSession) { s.finishTurn("세션이 남긴 답") })
			return w.get("/api/chat"), ok(w, 200, body{
				"conversation.session_id": s.ID, "messages.#": 50, "messages.49.content": "세션이 남긴 답", "has_more": true,
			})
		}},
		{"GET /api/chat/messages", "200건 중 이전 쪽", limitLocal, func(w *world) (apiRequest, func(apiResponse)) {
			ids := w.chatMessages(200)
			return w.get(fmt.Sprintf("/api/chat/messages?before=%d", ids[150])),
				ok(w, 200, body{"messages.#": 50, "messages.49.id": ids[149], "has_more": true})
		}},
		{"POST /api/chat/messages", "이어지는 대화의 글", limitExternal, func(w *world) (apiRequest, func(apiResponse)) {
			w.chatSession()
			return w.with("POST", "/api/chat/messages", body{"content": "안녕"}), w.sent("안녕")
		}},
		{"POST /api/chat/messages", "첫 메시지 — 세션 생성 포함", limitAggregate, func(w *world) (apiRequest, func(apiResponse)) {
			return w.with("POST", "/api/chat/messages", body{"content": "처음"}), w.sent("처음")
		}},
		{"POST /api/chat/messages", "사진 3장 첨부", limitAggregate, func(w *world) (apiRequest, func(apiResponse)) {
			s := w.chatSession()
			ids := []string{w.attachment("1.png"), w.attachment("2.png"), w.attachment("3.png")}
			sent := w.sent("사진이야")
			return w.with("POST", "/api/chat/messages", body{"content": "사진이야", "attachment_ids": ids}), func(got apiResponse) {
				sent(got)
				w.platform.inspect(s, func(s *fakeSession) {
					if len(s.digests) != 1 || !slices.Equal(s.written, []string{"사진이야"}) {
						w.t.Errorf("the platform got %d distinct files and %q", len(s.digests), s.written)
					}
				})
			}
		}},
		{"POST /api/chat/attachments", "2 MB 사진 업로드", limitLocal, func(w *world) (apiRequest, func(apiResponse)) {
			return w.upload("photo.png"), ok(w, 201, body{"attachment.kind": "png", "attachment.bytes": photoBytes})
		}},
		{"DELETE /api/chat/attachments/{id}", "삭제", limitLocal, func(w *world) (apiRequest, func(apiResponse)) {
			id := w.attachment("photo.png")
			return w.delete("/api/chat/attachments/" + id), gone(w, `SELECT COUNT(*) FROM chat_attachments WHERE id = ?`, id)
		}},
		{"DELETE /api/chat/queue", "대기 메시지 취소", limitLocal, func(w *world) (apiRequest, func(apiResponse)) {
			conv := w.conversation()
			w.insert(`UPDATE chat_sessions SET queued_id = 'queued-1', queued_content = '나중에', queued_at = unixepoch() WHERE id = ?`, conv.ID)
			return w.delete("/api/chat/queue?id=queued-1"),
				gone(w, `SELECT COUNT(*) FROM chat_sessions WHERE id = ? AND queued_id IS NOT NULL`, conv.ID)
		}},
	}
}

func (w *world) pendingDecision(pull reviewPull, decision string) (id string, request apiRequest) {
	w.t.Helper()
	w.reviewSession(reviewPulls)
	caller, _ := w.caller()
	id = w.commitStatusRequest(caller, pull.sha())
	return id, w.with("POST", "/api/chat/tasks/"+reviewTask+"/manual-approval-requests/"+id+"/"+decision,
		body{"repo": pull.repo, "number": pull.number, "sha": pull.sha(), "context": approvalContext})
}

func chatTaskScenarios() []scenario {
	turnsPath := "/api/chat/tasks/" + reviewTask
	return []scenario{
		{"GET /api/chat/tasks", "작업 120개 — 두 쪽", limitExternal, func(w *world) (apiRequest, func(apiResponse)) {
			w.reviewSession(nil)
			return w.get("/api/chat/tasks"), ok(w, 200, body{"tasks.#": 120, "tasks.0.id": reviewTask, "counts.completed": 119, "counts.review": 1, "truncated": false})
		}},
		{"GET /api/chat/tasks/{taskID}/turns", "최신순 한 쪽", limitExternal, func(w *world) (apiRequest, func(apiResponse)) {
			w.reviewSession(nil)
			return w.get(turnsPath + "/turns?before_turn_id=&limit=10"),
				ok(w, 200, body{"task.status": "review", "order": "desc", "turns.#": 10, "turns.0.id": 12})
		}},
		{"GET /api/chat/tasks/{taskID}/materials", "PR 4개", limitExternal, func(w *world) (apiRequest, func(apiResponse)) {
			w.reviewSession(reviewPulls)
			_, err := notificationhistory.New(w.conn).InsertBatchTx(w.ctx, []int64{w.userID},
				notificationhistory.Event{RepoFullName: "dlddu/pocket-aide", PRNumber: 529, PRTitle: "수동 승인", Conclusion: "success"})
			w.must(err)
			return w.get(turnsPath + "/materials"), ok(w, 200, body{
				"artifacts.#": 4, "artifacts.0.number": 529, "artifacts.0.title": "수동 승인", "folded_through": 12,
			})
		}},
		{"POST /api/chat/tasks/{taskID}/review-answers", "답변 저장", limitExternal, func(w *world) (apiRequest, func(apiResponse)) {
			w.reviewSession(nil)
			return w.with("POST", turnsPath+"/review-answers", body{"id": "answer-1", "text": "진행해"}),
				ok(w, 201, body{"turn.id": 13, "turn.request": "진행해", "replayed": false})
		}},
		{"GET /api/chat/tasks/{taskID}/manual-approval", "PR 1개", limitAggregate, func(w *world) (apiRequest, func(apiResponse)) {
			w.reviewSession(reviewPulls[:1])
			return w.get(turnsPath + "/manual-approval"), ok(w, 200, body{
				"in_review": true, "readable": true, "targets.#": 1, "targets.0.number": 529, "targets.0.state": "open",
				"targets.0.contexts.0.context": approvalContext, "targets.0.contexts.0.requestable": true,
			})
		}},
		{"GET /api/chat/tasks/{taskID}/manual-approval", "같은 저장소 PR 3개 + 다른 저장소 PR 1개(403)", limitAggregate, func(w *world) (apiRequest, func(apiResponse)) {
			w.reviewSession(reviewPulls)
			want := body{"in_review": true, "readable": true, "targets.#": 4}
			for i, pull := range reviewPulls {
				at := fmt.Sprintf("targets.%d.", i)
				want[at+"repo"], want[at+"number"] = pull.repo, pull.number
				if pull.forbidden {
					want[at+"contexts.#"], want[at+"error_code"] = 0, "forbidden"
					want[at+"error"] = "PocketAide GitHub 앱이 이 PR 을 읽을 권한이 없거나 PR 이 없어요."
					continue
				}
				want[at+"head_sha"], want[at+"contexts.#"] = pull.sha(), 1
				want[at+"contexts.0.context"], want[at+"contexts.0.requestable"] = approvalContext, true
			}
			return w.get(turnsPath + "/manual-approval"), ok(w, 200, want)
		}},
		{"POST /api/chat/tasks/{taskID}/manual-approval-requests", "PR 4개 중 하나를 요청", limitAggregate, func(w *world) (apiRequest, func(apiResponse)) {
			w.reviewSession(reviewPulls)
			pull := reviewPulls[0]
			return w.with("POST", turnsPath+"/manual-approval-requests",
					body{"repo": pull.repo, "number": pull.number, "sha": pull.sha(), "context": approvalContext}),
				ok(w, 201, body{"duplicate": false, "head_sha": pull.sha(), "request.status": "PENDING", "request.context": approvalContext})
		}},
		{"POST /api/chat/tasks/{taskID}/manual-approval-requests/{requestID}/approve", "PR 4개 중 하나를 승인 — GitHub 에 status 기록", limitAggregate, func(w *world) (apiRequest, func(apiResponse)) {
			pull := reviewPulls[0]
			id, request := w.pendingDecision(pull, "approve")
			return request, func(got apiResponse) {
				w.expect(got, 200, body{"request.id": id, "request.status": "APPROVED", "request.sha": pull.sha(), "request.github_status_id": 990001})
				if state := w.github.status(pull.sha(), approvalContext); state != "success" {
					w.t.Errorf("GitHub holds the status %q, want success", state)
				}
			}
		}},
		{"POST /api/chat/tasks/{taskID}/manual-approval-requests/{requestID}/reject", "PR 4개 중 하나를 거절", limitAggregate, func(w *world) (apiRequest, func(apiResponse)) {
			pull := reviewPulls[1]
			id, request := w.pendingDecision(pull, "reject")
			return request, func(got apiResponse) {
				w.expect(got, 200, body{"request.id": id, "request.status": "REJECTED", "request.sha": pull.sha()})
				if state := w.github.status(pull.sha(), approvalContext); state != "" {
					w.t.Errorf("a rejection wrote the status %q to GitHub", state)
				}
			}
		}},
	}
}

func chatControlScenarios() []scenario {
	return []scenario{
		{"GET /api/chat/monitor", "분리된 모니터", limitExternal, func(w *world) (apiRequest, func(apiResponse)) {
			w.chatSession()
			return w.get("/api/chat/monitor"), ok(w, 200, body{
				"paired": true, "lane.run": monitorRun, "activity.turns.#": 2, "round.enabled": true, "round.interval": "10m",
			})
		}},
		{"PUT /api/chat/monitor/round", "주기 변경", limitExternal, func(w *world) (apiRequest, func(apiResponse)) {
			w.chatSession()
			return w.with("PUT", "/api/chat/monitor/round", body{"enabled": true, "interval": "30m"}),
				ok(w, 200, body{"paired": true, "round.interval": "30m"})
		}},
		{"GET /api/chat/monitor/turns/{receipt}", "한 회차 기록", limitExternal, func(w *world) (apiRequest, func(apiResponse)) {
			w.chatSession()
			return w.get("/api/chat/monitor/turns/handover-1"),
				ok(w, 200, body{"receipt": "handover-1", "ended": true, "answer": "배포 완료", "steps.#": 2})
		}},
		{"GET /api/chat/requests", "보낸 요청 6건과 인계된 요청 2건", limitAggregate, func(w *world) (apiRequest, func(apiResponse)) {
			w.sentRequests(w.chatSession(), 6)
			return w.get("/api/chat/requests"), ok(w, 200, body{
				"requests.#": 8, "requests.0.content": "요청 6", "requests.0.state": "running", "requests.0.stoppable": true,
				"requests.5.state": "done", "handed_over": 2, "running": 2, "monitor_observed": true,
			})
		}},
		{"POST /api/chat/requests/{messageID}/stop", "보낸 요청", limitExternal, func(w *world) (apiRequest, func(apiResponse)) {
			ids := w.sentRequests(w.chatSession(), 6)
			return w.with("POST", fmt.Sprintf("/api/chat/requests/%d/stop", ids[5]), body{"id": "stop-1", "text": "그만"}),
				ok(w, 200, body{"delivery": "delivered", "lane": "parent", "message.content": "그만", "target.state": "running"})
		}},
		{"POST /api/chat/requests/{messageID}/stop", "인계된 요청", limitExternal, func(w *world) (apiRequest, func(apiResponse)) {
			w.chatSession()
			sum := sha256.Sum256([]byte(monitorRun + "\x00" + monitorReceipt))
			key := "monitor:" + hex.EncodeToString(sum[:])[:16]
			return w.with("POST", "/api/chat/requests/"+key+"/stop", body{"id": "stop-2", "text": "그만"}),
				ok(w, 200, body{"delivery": "delivered", "lane": "monitor", "key": key})
		}},
		{"POST /api/chat/refresh-plugins", "플러그인 새로고침", limitExternal, func(w *world) (apiRequest, func(apiResponse)) {
			w.chatSession()
			return w.with("POST", "/api/chat/refresh-plugins", nil), ok(w, 200, body{"state": "refreshed", "added.#": 1})
		}},
		{"POST /api/chat/archive", "세션 아카이브", limitExternal, func(w *world) (apiRequest, func(apiResponse)) {
			s := w.chatSession()
			return w.with("POST", "/api/chat/archive", body{"session_id": s.ID}), ok(w, 200, body{"session_id": s.ID, "archived": true})
		}},
		{"POST /api/chat/diagnostics", "이벤트 100건", limitLocal, func(w *world) (apiRequest, func(apiResponse)) {
			return w.diagnostics(100), ok(w, 200, body{"kept": 100, "dropped": 0})
		}},
		{"DELETE /api/chat/diagnostics", "비우기", limitLocal, func(w *world) (apiRequest, func(apiResponse)) {
			_, key := w.caller()
			w.expect(w.send(w.t, w.diagnostics(100)), 200, body{"kept": 100})
			return w.delete("/api/chat/diagnostics"), func(got apiResponse) {
				w.expect(got, 204, nil)
				w.expect(w.send(w.t, w.get("/api/external/chat-diagnostics").as(key)), 200, body{"count": 0})
			}
		}},
	}
}

func (w *world) diagnostics(n int) apiRequest {
	events := make([]body, n)
	for i := range events {
		events[i] = body{"at": time.Now().UnixMilli(), "kind": "pointer_down", "surface": "bubble"}
	}
	return w.with("POST", "/api/chat/diagnostics", body{"events": events})
}

func sessionScenarios() []scenario {
	return []scenario{
		{"GET /api/sessions/config", "작업 종류와 모델", limitExternal, func(w *world) (apiRequest, func(apiResponse)) {
			return w.get("/api/sessions/config"), ok(w, 200, body{"workloadTypes.#": 2, "claudeCode.defaultModel": "claude-opus"})
		}},
		{"GET /api/sessions", "세션 50개", limitExternal, func(w *world) (apiRequest, func(apiResponse)) {
			for i := range 50 {
				w.platform.add(fmt.Sprintf("세션 %d", i+1), "claude-code")
			}
			return w.get("/api/sessions"), ok(w, 200, body{"sessions.#": 50, "sessions.0.workloadType": "claude-code"})
		}},
		{"POST /api/sessions", "생성", limitExternal, func(w *world) (apiRequest, func(apiResponse)) {
			return w.with("POST", "/api/sessions", body{"name": "새 세션", "model": "claude-sonnet"}),
				ok(w, 201, body{"name": "새 세션", "workloadType": "claude-code", "model": "claude-sonnet"})
		}},
		{"GET /api/sessions/{id}", "한 세션", limitExternal, func(w *world) (apiRequest, func(apiResponse)) {
			s := w.platform.add("세션", "claude-code")
			return w.get("/api/sessions/" + s.ID), ok(w, 200, body{"id": s.ID, "state": "active"})
		}},
		{"DELETE /api/sessions/{id}", "삭제", limitExternal, func(w *world) (apiRequest, func(apiResponse)) {
			s := w.platform.add("세션", "claude-code")
			return w.delete("/api/sessions/" + s.ID), func(got apiResponse) {
				w.expect(got, 204, nil)
				w.expect(w.send(w.t, w.get("/api/sessions/"+s.ID)), 404, body{"error": "session not found"})
			}
		}},
		{"POST /api/sessions/{id}/read", "출력 읽기", limitExternal, func(w *world) (apiRequest, func(apiResponse)) {
			s := w.platform.add("세션", "claude-code")
			w.platform.inspect(s, func(s *fakeSession) { s.transcript = "출력" })
			return w.with("POST", "/api/sessions/"+s.ID+"/read", body{"offset": 0}), ok(w, 200, body{"payload": "출력", "nextOffset": 6})
		}},
		{"POST /api/sessions/{id}/write", "입력 보내기", limitExternal, func(w *world) (apiRequest, func(apiResponse)) {
			s := w.platform.add("세션", "claude-code")
			return w.with("POST", "/api/sessions/"+s.ID+"/write", body{"payload": "ls"}), func(got apiResponse) {
				w.expect(got, 200, body{"session.id": s.ID})
				w.platform.inspect(s, func(s *fakeSession) {
					if !slices.Equal(s.written, []string{"ls"}) {
						w.t.Errorf("the session was sent %q", s.written)
					}
				})
			}
		}},
		{"POST /api/sessions/{id}/switch", "전환", limitExternal, func(w *world) (apiRequest, func(apiResponse)) {
			s := w.platform.add("세션", "claude-code")
			return w.with("POST", "/api/sessions/"+s.ID+"/switch", nil), ok(w, 200, body{"id": s.ID, "state": "active"})
		}},
		{"POST /api/sessions/{id}/snapshot", "스냅샷", limitExternal, func(w *world) (apiRequest, func(apiResponse)) {
			s := w.platform.add("세션", "claude-code")
			return w.with("POST", "/api/sessions/"+s.ID+"/snapshot", nil), ok(w, 200, body{"id": s.ID, "state": "snapshot"})
		}},
	}
}

func approvalScenarios() []scenario {
	return []scenario{
		{"GET /api/approval-keys", "발급된 키", limitLocal, func(w *world) (apiRequest, func(apiResponse)) {
			w.caller()
			return w.get("/api/approval-keys"), ok(w, 200, body{"keys.#": 1, "keys.0.name": "ci-agent"})
		}},
		{"POST /api/approval-keys", "발급", limitLocal, func(w *world) (apiRequest, func(apiResponse)) {
			return w.with("POST", "/api/approval-keys", body{"name": "new-agent"}), ok(w, 201, body{"name": "new-agent", "kind": "key"})
		}},
		{"POST /api/approval-keys/{id}/revoke", "폐기", limitLocal, func(w *world) (apiRequest, func(apiResponse)) {
			caller, _ := w.caller()
			return w.with("POST", fmt.Sprintf("/api/approval-keys/%d/revoke", caller.KeyID), nil), func(got apiResponse) {
				w.expect(got, 200, body{"id": caller.KeyID})
				if w.count(`SELECT COUNT(*) FROM approval_caller_keys WHERE id = ? AND revoked_at IS NOT NULL`, caller.KeyID) != 1 {
					w.t.Error("the key is not revoked")
				}
			}
		}},
		{"GET /api/approval-settings", "기본값", limitLocal, func(w *world) (apiRequest, func(apiResponse)) {
			return w.get("/api/approval-settings"), ok(w, 200, body{"auto_response": "NONE"})
		}},
		{"PATCH /api/approval-settings", "자동 승인", limitLocal, func(w *world) (apiRequest, func(apiResponse)) {
			return w.with("PATCH", "/api/approval-settings", body{"auto_response": "AUTO_APPROVE"}), ok(w, 200, body{"auto_response": "AUTO_APPROVE"})
		}},
		{"GET /api/approvals", "대기 30건", limitLocal, func(w *world) (apiRequest, func(apiResponse)) {
			w.approvals(30)
			return w.get("/api/approvals"), ok(w, 200, body{"items.#": 30, "items.0.status": "PENDING"})
		}},
		{"GET /api/approvals/history", "처리 40건 중 첫 쪽", limitLocal, func(w *world) (apiRequest, func(apiResponse)) {
			w.approvals(40)
			w.insert(`UPDATE approval_requests SET status = 'APPROVED', decision_mode = 'manual', processed_at = created_at WHERE user_id = ?`, w.userID)
			return w.get("/api/approvals/history"), ok(w, 200, body{"items.#": 20, "items.0.status": "APPROVED"})
		}},
		{"GET /api/approvals/{id}", "한 건", limitLocal, func(w *world) (apiRequest, func(apiResponse)) {
			id := w.approvals(1)[0]
			return w.get("/api/approvals/" + id), ok(w, 200, body{"id": id, "context": "배포 승인 0"})
		}},
		{"POST /api/approvals/{id}/approve", "승인", limitLocal, func(w *world) (apiRequest, func(apiResponse)) {
			id := w.approvals(1)[0]
			return w.with("POST", "/api/approvals/"+id+"/approve", nil), ok(w, 200, body{"id": id, "status": "APPROVED"})
		}},
		{"POST /api/approvals/{id}/reject", "거절", limitLocal, func(w *world) (apiRequest, func(apiResponse)) {
			id := w.approvals(1)[0]
			return w.with("POST", "/api/approvals/"+id+"/reject", nil), ok(w, 200, body{"id": id, "status": "REJECTED"})
		}},
	}
}

func commitStatusScenarios() []scenario {
	return []scenario{
		{"GET /api/commit-status-requests", "대기 30건", limitLocal, func(w *world) (apiRequest, func(apiResponse)) {
			w.commitStatusRequests(30)
			return w.get("/api/commit-status-requests"), ok(w, 200, body{"items.#": 30, "history.#": 0})
		}},
		{"GET /api/commit-status-requests/{id}", "한 건", limitLocal, func(w *world) (apiRequest, func(apiResponse)) {
			id := w.commitStatusRequests(1)[0]
			return w.get("/api/commit-status-requests/" + id), ok(w, 200, body{"id": id, "status": "PENDING"})
		}},
		{"POST /api/commit-status-requests/{id}/approve", "GitHub 에 status 기록", limitExternal, func(w *world) (apiRequest, func(apiResponse)) {
			id := w.commitStatusRequests(1)[0]
			return w.with("POST", "/api/commit-status-requests/"+id+"/approve", nil), func(got apiResponse) {
				w.expect(got, 200, body{"id": id, "status": "APPROVED", "github_status_id": 990001})
				if state := w.github.status(w.sha(0), approvalContext); state != "success" {
					w.t.Errorf("GitHub holds the status %q, want success", state)
				}
			}
		}},
		{"POST /api/commit-status-requests/{id}/reject", "거절", limitLocal, func(w *world) (apiRequest, func(apiResponse)) {
			id := w.commitStatusRequests(1)[0]
			return w.with("POST", "/api/commit-status-requests/"+id+"/reject", nil), ok(w, 200, body{"id": id, "status": "REJECTED"})
		}},
	}
}

func externalCallerScenarios() []scenario {
	return []scenario{
		{"POST /api/external/approvals", "세션 이름 조회 · 기기 3대 푸시는 응답 뒤", limitExternal, func(w *world) (apiRequest, func(apiResponse)) {
			_, key := w.caller()
			devices, s := w.devices(3), w.platform.add("배포 세션", "claude-code")
			return w.with("POST", "/api/external/approvals", body{"externalId": "deploy-1", "context": "배포할까요?", "sessionId": s.ID}).as(key),
				func(got apiResponse) {
					w.expect(got, 201, body{"status": "PENDING"})
					if w.count(`SELECT COUNT(*) FROM approval_requests WHERE user_id = ? AND session_name = '배포 세션'`, w.userID) != 1 {
						w.t.Error("the approval was stored without its session's name")
					}
					w.awaitPushes(devices)
				}
		}},
		{"GET /api/external/approvals/{id}", "상태 조회", limitLocal, func(w *world) (apiRequest, func(apiResponse)) {
			_, key := w.caller()
			var created struct{ ID string }
			got := w.send(w.t, w.with("POST", "/api/external/approvals", body{"externalId": "poll-1", "context": "배포할까요?"}).as(key))
			w.must(got.decode(&created))
			return w.get("/api/external/approvals/" + created.ID).as(key),
				ok(w, 200, body{"id": created.ID, "externalId": "poll-1", "status": "PENDING"})
		}},
		{"POST /api/external/notifications", "기기 3대", limitExternal, func(w *world) (apiRequest, func(apiResponse)) {
			_, key := w.caller()
			w.devices(3)
			return w.with("POST", "/api/external/notifications", body{"title": "배포 끝", "body": "성공", "requester": "agent"}).as(key),
				ok(w, 200, body{"devices": 3, "sent": 3})
		}},
		{"POST /api/external/commit-status-requests", "세션 이름 조회 · 기기 3대 푸시는 응답 뒤", limitExternal, func(w *world) (apiRequest, func(apiResponse)) {
			_, key := w.caller()
			devices, s := w.devices(3), w.platform.add("검토 세션", "claude-code")
			return w.with("POST", "/api/external/commit-status-requests", body{
					"owner": "dlddu", "repo": "pocket-aide", "sha": w.sha(0), "state": "success",
					"context": approvalContext, "requester": "agent", "sessionId": s.ID,
				}).as(key), func(got apiResponse) {
					w.expect(got, 201, body{"status": "PENDING"})
					if w.count(`SELECT COUNT(*) FROM commit_status_requests WHERE user_id = ? AND session_name = '검토 세션'`, w.userID) != 1 {
						w.t.Error("the request was stored without its session's name")
					}
					w.awaitPushes(devices)
				}
		}},
		{"GET /api/external/chat-presence", "채팅 화면을 연 직후", limitLocal, func(w *world) (apiRequest, func(apiResponse)) {
			_, key := w.caller()
			w.expect(w.send(w.t, w.get("/api/chat")), 200, body{"messages.#": 0})
			return w.get("/api/external/chat-presence").as(key), ok(w, 200, body{"present": true})
		}},
		{"GET /api/external/chat-diagnostics", "이벤트 100건", limitLocal, func(w *world) (apiRequest, func(apiResponse)) {
			_, key := w.caller()
			w.expect(w.send(w.t, w.diagnostics(100)), 200, body{"kept": 100})
			return w.get("/api/external/chat-diagnostics").as(key), ok(w, 200, body{"count": 100, "events.#": 100})
		}},
	}
}
