package chat

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
)

// A topic's messages go to the same codex session as everything else. What
// tells the session which topic it is answering is a header in front of the
// message, and what it reports back about the topic is one HTML comment at the
// end of its reply, which this server takes out before the reply is stored.
// A general message carries neither.
const (
	topicReportOpen  = "<!--pocket-aide-topic"
	topicReportClose = "-->"
)

type topicReport struct {
	TopicID int64         `json:"topic_id"`
	Title   string        `json:"title"`
	Summary *TopicSummary `json:"summary"`
	WrapUp  bool          `json:"wrap_up"`
	Tasks   []string      `json:"tasks"`
	// Investigation is running while a worker is still on it.
	Investigation string `json:"investigation"`
}

// splitTopicReport takes the report out of a reply. A report that does not
// parse is still taken out: it was never meant to be read.
func splitTopicReport(reply string) (string, *topicReport) {
	start := strings.LastIndex(reply, topicReportOpen)
	if start < 0 {
		return reply, nil
	}
	body, rest := reply[start+len(topicReportOpen):], ""
	if end := strings.Index(body, topicReportClose); end >= 0 {
		body, rest = body[:end], body[end+len(topicReportClose):]
	}
	text := strings.TrimRight(reply[:start], " \t\n") + strings.TrimRight(rest, " \t\n")
	var out topicReport
	if json.Unmarshal([]byte(strings.TrimSpace(body)), &out) != nil {
		return text, nil
	}
	return text, &out
}

// hideTopicReport is what a reply still being written shows: everything before
// the report, including one whose opening has only partly arrived.
func hideTopicReport(text string) string {
	if i := strings.LastIndex(text, topicReportOpen); i >= 0 {
		return strings.TrimRight(text[:i], " \t\n")
	}
	for n := min(len(topicReportOpen)-1, len(text)); n > 1; n-- {
		if strings.HasSuffix(text, topicReportOpen[:n]) {
			return text[:len(text)-n]
		}
	}
	return text
}

// outgoing is a message as the platform gets it, and what to record once the
// platform took it.
type outgoing struct {
	text        string
	attachments []Attachment
	topic       *Topic
	notes       []int64
	kind        string
}

// compose puts a topic's header in front of content. topicID 0 is a general
// message, which goes out exactly as it was written.
func (e *Engine) compose(ctx context.Context, userID, topicID int64, kind, content string, attachments []Attachment) (outgoing, error) {
	out := outgoing{text: content, attachments: attachments, kind: kind}
	if topicID == 0 {
		return out, nil
	}
	topic, err := e.store.Topic(ctx, userID, topicID)
	if err != nil {
		return outgoing{}, err
	}
	out.topic = &topic
	notes, files, err := e.store.topicNotes(ctx, topicID, true)
	if err != nil {
		return outgoing{}, err
	}
	out.attachments = append([]Attachment(nil), attachments...)
	var total int64
	for _, a := range attachments {
		total += a.Bytes
	}
	var b strings.Builder
	fmt.Fprintf(&b, "[PocketAide 주제 #%d: %s]\n", topic.ID, topic.Title)
	if kind != topicKindInvestigation && topic.needsContext {
		if s := topic.Summary; s != nil {
			b.WriteString("이전까지의 요약\n")
			for _, line := range [][2]string{{"합의", s.Agreed}, {"결과", s.Result}, {"미결", s.Open}, {"다음", s.Next}} {
				if line[1] != "" {
					fmt.Fprintf(&b, "- %s: %s\n", line[0], line[1])
				}
			}
		}
		if inv := topic.Investigation; inv != nil && inv.State == InvestigationDone && inv.Result != "" {
			fmt.Fprintf(&b, "사전 조사 결과\n%s\n", inv.Result)
		}
	}
	for i, n := range notes {
		// What does not fit this message stays undelivered and goes with the
		// topic's next one.
		size := total
		for _, a := range files[i] {
			size += a.Bytes
		}
		if len(out.attachments)+len(files[i]) > MaxAttachmentsPerMessage || size > MaxMessageAttachmentBytes {
			break
		}
		total = size
		out.notes = append(out.notes, n.ID)
		fmt.Fprintf(&b, "등록해 둔 메모: %s\n", n.Content)
		for _, a := range files[i] {
			if !e.attachmentKept(a) {
				fmt.Fprintf(&b, "- 메모 첨부(파일이 남아 있지 않음): %s\n", a.Filename)
				continue
			}
			out.attachments = append(out.attachments, a)
			fmt.Fprintf(&b, "- 메모 첨부: %s\n", a.Filename)
		}
	}
	id := strconv.FormatInt(topic.ID, 10)
	if kind == topicKindInvestigation {
		b.WriteString("이 요청은 주제를 시작하기 전의 읽기 전용 사전 조사입니다. 읽고 찾는 일만 하고 " +
			"구현·수정·커밋·승인·배포·운영 조치는 하지 마세요. 오래 걸리면 기존 작업 실행 체계에 읽기 전용 조사로 맡기세요. " +
			"결과가 나오면 본문에 쓰고, 그 답의 맨 끝에 다음 한 줄을 붙이세요. 아직 진행 중이면 investigation 을 \"running\", 실패했으면 \"failed\" 로 적으세요.\n" +
			topicReportOpen + ` {"topic_id":` + id + `,"title":"짧은 제목","investigation":"done","tasks":["맡긴 작업 ID"]} ` + topicReportClose + "\n")
	} else {
		b.WriteString("답의 맨 끝에 다음 한 줄을 붙이세요. 요약은 이 주제 전체를 누적해 적고, tasks 에는 이 주제로 만들었거나 다룬 작업 ID만, " +
			"이 주제가 마무리될 만하면 wrap_up 을 true 로 적습니다. 주제 전환은 사용자가 정하므로 스스로 다음 주제로 넘어가지 마세요.\n" +
			topicReportOpen + ` {"topic_id":` + id + `,"title":"짧은 제목","summary":{"agreed":"","result":"","open":"","next":""},"wrap_up":false,"tasks":[]} ` + topicReportClose + "\n")
	}
	b.WriteString("[사용자 메시지]\n")
	b.WriteString(content)
	out.text = b.String()
	return out, nil
}

// attachmentKept says whether a note's file can still be sent. One that is
// gone is named in the message rather than failing every send of the topic.
func (e *Engine) attachmentKept(a Attachment) bool {
	if e.attachments == nil {
		return false
	}
	f, err := e.attachments.Open(a)
	if err != nil {
		return false
	}
	_ = f.Close()
	return true
}

func (o outgoing) origin() turnOrigin {
	origin := turnOrigin{kind: o.kind, ok: true}
	if o.topic != nil {
		origin.topicID = o.topic.ID
	}
	return origin
}

// delivered records a message the platform took, with the topic it was sent in.
func (e *Engine) delivered(ctx context.Context, userID, convID int64, content string, body []byte, out outgoing) (Message, error) {
	receipt := decodeWriteReceipt(body)
	origin := out.origin()
	msg, err := e.store.appendMessage(ctx, userID, convID, RoleUser, content, false, receipt.Ticket, receipt.Seq, out.attachments, origin)
	e.setOrigin(userID, origin, receipt.Seq == 0)
	if out.topic != nil && out.kind != topicKindInvestigation {
		if mErr := e.store.markTopicDelivered(ctx, out.topic.ID, out.notes, true); mErr != nil {
			e.logger.Error("chat: mark topic delivered", "user", userID, "topic", out.topic.ID, "err", mErr)
		}
	}
	return msg, err
}

// setOrigin tells the reply in progress which topic it belongs to. unnumbered
// is a turn the platform gave no number, whose reply can only be matched here.
func (e *Engine) setOrigin(userID int64, origin turnOrigin, unnumbered bool) {
	e.mu.Lock()
	if p, ok := e.turns[userID]; ok {
		p.TopicID, p.origin, p.unnumbered = origin.topicID, origin, unnumbered
	}
	e.mu.Unlock()
}

func (e *Engine) originOf(ctx context.Context, userID, convID int64, seq string) turnOrigin {
	e.mu.Lock()
	var held turnOrigin
	unnumbered := false
	if p, ok := e.turns[userID]; ok {
		held, unnumbered = p.origin, p.unnumbered
	}
	e.mu.Unlock()
	n, err := strconv.Atoi(seq)
	if err != nil || unnumbered {
		return held
	}
	origin, err := e.store.turnOriginBySeq(ctx, convID, n)
	if err != nil {
		e.logger.Error("chat: turn origin", "user", userID, "err", err)
		return held
	}
	return origin
}

// saveReply stores a turn's reply under the topic its message was sent in, and
// what the session reported about that topic.
func (e *Engine) saveReply(ctx context.Context, userID, convID int64, sessionID string, f *turnFollower, followErr error) error {
	origin := e.originOf(ctx, userID, convID, f.seq)
	text, report := splitTopicReport(f.reply.String())
	f.reply.Reset()
	f.reply.WriteString(text)
	reply, interrupted, ok := turnReply(f, followErr)
	if !ok {
		return nil
	}
	if !origin.ok && report != nil && report.TopicID > 0 {
		// A turn the session started itself: a worker's result, usually. It
		// names the topic, and the topic has to be this user's.
		if _, err := e.store.Topic(ctx, userID, report.TopicID); err == nil {
			origin.topicID = report.TopicID
			if report.Investigation != "" {
				origin.kind = topicKindInvestigation
			}
		}
	}
	seq, _ := strconv.Atoi(f.seq)
	msg, err := e.store.appendMessage(ctx, userID, convID, RoleAssistant, reply, interrupted, "", seq, nil, origin)
	if err != nil || origin.topicID == 0 {
		return err
	}
	if report != nil && report.TopicID != 0 && report.TopicID != origin.topicID {
		report = nil
	}
	if report != nil {
		if err := e.store.applyTopicReport(ctx, userID, origin.topicID, msg.ID, *report); err != nil {
			e.logger.Error("chat: save topic report", "user", userID, "topic", origin.topicID, "err", err)
		}
		e.linkReported(ctx, userID, origin.topicID, sessionID, report.Tasks)
	}
	if origin.kind != topicKindInvestigation {
		return nil
	}
	state := InvestigationDone
	switch {
	case interrupted || (report != nil && report.Investigation == InvestigationFailed):
		state = InvestigationFailed
	case report != nil && report.Investigation == InvestigationRunning:
		return nil
	}
	if err := e.store.finishInvestigation(ctx, userID, origin.topicID, state, reply); err != nil {
		e.logger.Error("chat: finish investigation", "user", userID, "topic", origin.topicID, "err", err)
	}
	return nil
}

// linkReported links the tasks a reply named, as far as the session's own
// records have them.
func (e *Engine) linkReported(ctx context.Context, userID, topicID int64, sessionID string, ids []string) {
	if len(ids) == 0 {
		return
	}
	list, err := e.tasksOf(ctx, sessionID)
	if err != nil {
		e.logger.Warn("chat: read tasks to link", "user", userID, "topic", topicID, "err", err)
		return
	}
	named := map[string]bool{}
	for _, id := range ids {
		named[strings.TrimSpace(id)] = true
	}
	for _, task := range list.Tasks {
		if !named[task.ID] {
			continue
		}
		if err := e.store.LinkTopicTask(ctx, userID, topicID, task.ID, task.Title, "ai"); err != nil {
			e.logger.Error("chat: link topic task", "user", userID, "topic", topicID, "err", err)
		}
	}
}

// LinkTask links a task the person picked. The task has to be in the records
// of the session answering them, so nobody links a task they cannot see.
func (e *Engine) LinkTask(ctx context.Context, userID, topicID int64, taskID string) (Topic, error) {
	list, err := e.Tasks(ctx, userID)
	if err != nil {
		return Topic{}, err
	}
	for _, task := range list.Tasks {
		if task.ID == taskID {
			if err := e.store.LinkTopicTask(ctx, userID, topicID, task.ID, task.Title, "user"); err != nil {
				return Topic{}, err
			}
			return e.store.Topic(ctx, userID, topicID)
		}
	}
	return Topic{}, ErrTaskNotFound
}

// Investigate queues a read-only look into a topic and starts it if the
// session is free; otherwise it goes after the reply in progress.
func (e *Engine) Investigate(ctx context.Context, userID, topicID int64, question string) (Topic, error) {
	topic, err := e.store.QueueInvestigation(ctx, userID, topicID, question, e.now().Unix())
	if err != nil {
		return Topic{}, err
	}
	e.ResumeInvestigations(ctx, userID)
	return topic, nil
}

// ResumeInvestigations starts a queued investigation when nothing is running.
// The chat poll calls it, so one queued before a restart still goes out.
func (e *Engine) ResumeInvestigations(ctx context.Context, userID int64) {
	if e.platform == nil || !e.store.investigationQueued(ctx, userID) || !e.claim(userID) {
		return
	}
	conv, err := e.store.Conversation(ctx, userID)
	if err != nil {
		e.release(userID)
		return
	}
	e.running.Add(1)
	go func() {
		defer e.running.Done()
		defer e.release(userID)
		e.drainQueued(turnContext(ctx), userID, conv.ID)
	}()
}

// startInvestigation sends the next queued investigation as a turn of its own.
// The claim must be held. A send that fails is reported on the topic and not
// repeated: whether the platform took it may be unknown, and the person can
// ask again.
func (e *Engine) startInvestigation(ctx context.Context, userID, convID int64) {
	topicID, err := e.store.takeInvestigation(ctx, userID, e.now().Unix())
	if err != nil {
		e.logger.Error("chat: take investigation", "user", userID, "err", err)
		return
	}
	if topicID == 0 {
		return
	}
	sessionID, offset, err := e.sendInvestigation(ctx, userID, convID, topicID)
	if err != nil {
		e.logger.Error("chat: start investigation", "user", userID, "topic", topicID, "err", err)
		if fErr := e.store.finishInvestigation(ctx, userID, topicID, InvestigationFailed,
			"조사를 시작했는지 확인하지 못했습니다. 다시 요청해 주세요."); fErr != nil {
			e.logger.Error("chat: fail investigation", "user", userID, "topic", topicID, "err", fErr)
		}
		return
	}
	e.finishTurn(ctx, userID, convID, sessionID, offset, 0)
}

func (e *Engine) sendInvestigation(ctx context.Context, userID, convID, topicID int64) (string, int64, error) {
	conv, err := e.store.GetSession(ctx, userID, convID)
	if err != nil {
		return "", 0, err
	}
	topic, err := e.store.Topic(ctx, userID, topicID)
	if err != nil {
		return "", 0, err
	}
	content := "사전 조사 요청: " + topic.Title
	if topic.Investigation != nil && topic.Investigation.Question != "" {
		content += "\n" + topic.Investigation.Question
	}
	e.setOrigin(userID, turnOrigin{topicID: topicID, kind: topicKindInvestigation, ok: true}, false)
	out, err := e.compose(ctx, userID, topicID, topicKindInvestigation, content, nil)
	if err != nil {
		return "", 0, err
	}
	sessionID, offset := conv.PlatformSessionID, conv.transcriptOffset
	status, body := http.StatusNotFound, []byte(nil)
	if sessionID != "" {
		if status, body, err = e.writeWithAttachments(ctx, sessionID, out.text, out.attachments); err != nil {
			return "", 0, err
		}
	}
	if status == http.StatusNotFound {
		if sessionID, offset, err = e.openSession(ctx, userID, convID); err != nil {
			return "", 0, err
		}
		if status, body, err = e.writeWithAttachments(ctx, sessionID, out.text, out.attachments); err != nil {
			return "", 0, err
		}
	}
	if status != http.StatusOK && status != http.StatusAccepted {
		return "", 0, platformError("write", status, body)
	}
	if _, err := e.delivered(ctx, userID, convID, content, body, out); err != nil {
		e.logger.Error("chat: save investigation request", "user", userID, "topic", topicID, "err", err)
	}
	return sessionID, offset, nil
}
