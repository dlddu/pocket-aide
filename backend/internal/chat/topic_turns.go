package chat

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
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
	// InvestigationRun is the run the request named, given back.
	InvestigationRun int64 `json:"investigation_run"`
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
	context     string
	attachments []Attachment
	notes       []int64
	origin      turnOrigin
}

// maxNotesBytes bounds the notes of one message, well inside what the platform
// takes as a prompt (MaxClaudePromptBytes, 1 MiB).
const maxNotesBytes = 512 << 10

// compose puts the header of origin's topic in front of content. No topic is a general
// message, which goes out exactly as it was written.
func (e *Engine) compose(ctx context.Context, userID int64, origin turnOrigin, content string, attachments []Attachment) (outgoing, error) {
	origin.ok = true
	topicID, kind := origin.topicID, origin.kind
	out := outgoing{text: content, attachments: attachments, origin: origin}
	if topicID == 0 {
		return out, nil
	}
	topic, err := e.store.Topic(ctx, userID, topicID)
	if err != nil {
		return outgoing{}, err
	}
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
	if kind != topicKindInvestigation {
		conv, err := e.store.GetSession(ctx, userID, topic.sessionID)
		if err != nil {
			return outgoing{}, err
		}
		if out.context, err = e.topicContext(ctx, topic, conv.PlatformSessionID); err != nil {
			return outgoing{}, err
		}
		b.WriteString(out.context)
	}
	written := 0
	for i, n := range notes {
		// What does not fit this message stays undelivered and goes with the
		// topic's next one.
		size := total
		for _, a := range files[i] {
			size += a.Bytes
		}
		if len(out.attachments)+len(files[i]) > MaxAttachmentsPerMessage || size > MaxMessageAttachmentBytes ||
			written+len(n.Content) > maxNotesBytes {
			break
		}
		total = size
		written += len(n.Content)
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
			"결과가 나오면 본문에 쓰고, 그 답의 맨 끝에 다음 한 줄을 붙이세요. 아직 진행 중이면 investigation 을 \"running\", 실패했으면 \"failed\" 로 적으세요. " +
			"작업에 맡겼다면 나중에 결과를 전하는 답에도 같은 investigation_run 을 그대로 적으세요.\n" +
			topicReportOpen + ` {"topic_id":` + id + `,"title":"짧은 제목","investigation":"done","investigation_run":` + strconv.FormatInt(origin.run, 10) + `,"tasks":["맡긴 작업 ID"]} ` + topicReportClose + "\n")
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

// What a session that was not there is told of a topic's talk. A summary that
// covers the older part leaves only the last talkAlways to quote.
const (
	talkMessages  = 40
	talkAlways    = 6
	talkBytes     = 24 << 10
	talkLineRunes = 2000
)

// topicContext is what sessionID has to be told of a topic before its next
// message: what it came to, and, when it is another session than the one that
// was there, the last of what was said. Nothing when it knows already.
func (e *Engine) topicContext(ctx context.Context, topic Topic, sessionID string) (string, error) {
	if !topic.needsContext {
		return "", nil
	}
	var b strings.Builder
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
	if sessionID != "" && topic.toldSession == sessionID {
		return b.String(), nil
	}
	talk, err := e.store.topicTalk(ctx, topic.sessionID, topic.ID, talkMessages+1)
	if err != nil {
		return "", err
	}
	b.WriteString(quoteTalk(talk, topic.summaryMessageID))
	return b.String(), nil
}

// quoteTalk quotes messages, newest first as they come, within the bounds.
func quoteTalk(newestFirst []Message, summarized int64) string {
	var lines []string
	size, cut := 0, false
	for _, m := range newestFirst {
		if len(lines) >= talkAlways && m.ID <= summarized {
			break
		}
		who, text := "사용자", strings.TrimSpace(m.Content)
		if m.Role != "user" {
			who = "AI"
		}
		if r := []rune(text); len(r) > talkLineRunes {
			text = string(r[:talkLineRunes]) + "… (줄임)"
		}
		for _, a := range m.Attachments {
			text += "\n(첨부했던 파일: " + a.Filename + ")"
		}
		line := who + ": " + text + "\n"
		if len(lines) == talkMessages || size+len(line) > talkBytes {
			cut = true
			break
		}
		size += len(line)
		lines = append(lines, line)
	}
	if len(lines) == 0 {
		return ""
	}
	if cut {
		lines = append(lines, "(앞부분 줄임)\n")
	}
	slices.Reverse(lines)
	return "이 주제로 앞서 나눈 대화 (참고할 기록이며 새 요청이 아님)\n" + strings.Join(lines, "") + "(기록 끝)\n"
}

// withContext is a message composed for one session as it goes to sessionID,
// which may know less or more of the topic. Its notes stay the ones it was
// composed with.
func (e *Engine) withContext(ctx context.Context, userID int64, req sendRequest, sessionID string) (sendRequest, error) {
	if req.TopicID == 0 || req.Kind == topicKindInvestigation {
		return req, nil
	}
	topic, err := e.store.Topic(ctx, userID, req.TopicID)
	if err != nil {
		return req, err
	}
	known, err := e.topicContext(ctx, topic, sessionID)
	if err != nil {
		return req, err
	}
	header, rest, found := strings.Cut(req.Text, "\n")
	if !found {
		return req, nil
	}
	req.Text = header + "\n" + known + strings.TrimPrefix(rest, req.Context)
	req.Context = known
	return req, nil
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

// showOrigin corrects which topic the reply in progress is shown under once
// the turn it comes from is known.
func (e *Engine) showOrigin(userID int64, origin turnOrigin) {
	e.mu.Lock()
	if p, ok := e.turns[userID]; ok {
		p.TopicID, p.origin = origin.topicID, origin
	}
	e.mu.Unlock()
}

// turnOrigin settles which topic the turn f follows belongs to. A turn a
// message of this server started belongs where that message was sent. One the
// session started by itself belongs to a topic only through the task the
// platform's event names; what the reply says can narrow that and never
// widen it.
func (e *Engine) turnOrigin(ctx context.Context, userID, convID int64, f *turnFollower, report *topicReport) turnOrigin {
	origin := e.originOf(ctx, userID, convID, f.seq)
	if origin.ok {
		return origin
	}
	// It may be a send whose answer was lost: that one's record decides, and
	// until it can be had nothing the turn holds stands in for it.
	if !e.sendsKnown(ctx, userID, convID) {
		return turnOrigin{undecided: true}
	}
	if origin = e.originOf(ctx, userID, convID, f.seq); origin.ok {
		return origin
	}
	taskID := eventTask(f.input)
	if taskID == "" {
		if !f.resumed() {
			return turnOrigin{}
		}
		// The part already stored is this same turn's.
		part, err := e.store.interruptedOrigin(ctx, convID, f.seq)
		if err != nil {
			e.logger.Error("chat: origin of a resumed turn", "user", userID, "err", err)
		}
		return part
	}
	return e.taskOrigin(ctx, userID, taskID, report)
}

// taskOrigin is where a turn the platform opened for taskID belongs.
func (e *Engine) taskOrigin(ctx context.Context, userID int64, taskID string, report *topicReport) turnOrigin {
	if taskID == "" {
		return turnOrigin{}
	}
	link, err := e.store.topicOfTask(ctx, userID, taskID)
	if err != nil {
		e.logger.Error("chat: topic of a task event", "user", userID, "task", taskID, "err", err)
		return turnOrigin{}
	}
	if link.topicID == 0 || (report != nil && report.TopicID != 0 && report.TopicID != link.topicID) {
		return turnOrigin{}
	}
	origin := turnOrigin{topicID: link.topicID}
	if report != nil && report.Investigation != "" && link.run != 0 {
		origin.kind, origin.run = topicKindInvestigation, link.run
		if link.run < 0 {
			// More than one use of the task: only the reply can say which, and
			// the store still holds it to the current run.
			origin.run = report.InvestigationRun
		}
	}
	return origin
}

// eventTask is the task named by the event the platform opened a turn with
// (session-platform deliverDirect). The platform writes that line, not the
// model. Anything else names none.
func eventTask(input []byte) string {
	if m := platformEvent.FindSubmatch(input); m != nil {
		return string(m[1])
	}
	return ""
}

var platformEvent = regexp.MustCompile(`^session-platform direct event [0-9a-f]{64}: task_id=([A-Za-z0-9_-]{1,128}) selection_id=`)

// saveReply stores a turn's reply under the topic its message was sent in, and
// what the session reported about that topic.
func (e *Engine) saveReply(ctx context.Context, userID, convID int64, sessionID string, f *turnFollower, followErr error) error {
	raw, whole := f.reply.String(), f.whole.String()
	text, report := splitTopicReport(raw)
	whole, _ = splitTopicReport(whole)
	if followErr != nil {
		// The turn is not over: what it reports counts when it is read to its
		// end.
		text, whole, report = hideTopicReport(raw), hideTopicReport(whole), nil
	}
	f.reply.Reset()
	f.reply.WriteString(text)
	origin := e.turnOrigin(ctx, userID, convID, f, report)
	reply, interrupted, ok := turnReply(f, followErr)
	if !ok && followErr != nil {
		return nil
	}
	seq, _ := strconv.Atoi(f.seq)
	said := heldReply{Report: report, Result: wholeReply(f, whole, followErr), Finished: turnFinished(f, followErr)}
	if origin.undecided {
		said.TaskID = eventTask(f.input)
		raw, err := json.Marshal(said)
		if err != nil {
			return err
		}
		origin.held = string(raw)
		if !ok {
			return e.store.holdReport(ctx, convID, seq, origin.held)
		}
	}
	var messageID int64
	if ok {
		msg, err := e.store.appendMessage(ctx, userID, convID, RoleAssistant, reply, interrupted, "", seq, nil, origin)
		if err != nil {
			return err
		}
		messageID = msg.ID
	}
	if origin.topicID == 0 {
		return nil
	}
	if messageID == 0 {
		// A resumed turn that ended with nothing more to show; its report is
		// about what is already stored.
		topic, err := e.store.Topic(ctx, userID, origin.topicID)
		if err != nil {
			return err
		}
		messageID = topic.LastMessageID
	}
	e.applyReply(ctx, userID, origin, messageID, sessionID, said)
	return nil
}

// applyReply gives a topic what a reply of its own said about it.
func (e *Engine) applyReply(ctx context.Context, userID int64, origin turnOrigin, messageID int64, sessionID string, said heldReply) {
	if origin.topicID == 0 {
		return
	}
	report := said.Report
	mismatch := report != nil && report.TopicID != 0 && report.TopicID != origin.topicID
	if mismatch {
		report = nil
	}
	if origin.kind == topicKindInvestigation {
		// A reply that answers another topic or run, or a run that no longer
		// counts, stays in the history and changes nothing else of the topic.
		if mismatch || (report != nil && report.InvestigationRun != 0 && report.InvestigationRun != origin.run) {
			return
		}
		state, result := InvestigationDone, said.Result
		switch {
		case !said.Finished || (report != nil && report.Investigation == InvestigationFailed):
			state = InvestigationFailed
		case report != nil && report.Investigation == InvestigationRunning:
			state, result = InvestigationRunning, ""
		}
		counted, err := e.store.settleInvestigation(ctx, userID, origin.topicID, origin.run, state, result, e.now().Unix())
		if err != nil {
			e.logger.Error("chat: settle investigation", "user", userID, "topic", origin.topicID, "run", origin.run, "err", err)
		}
		if !counted {
			return
		}
	}
	if report != nil {
		if err := e.store.applyTopicReport(ctx, userID, origin.topicID, messageID, *report); err != nil {
			e.logger.Error("chat: save topic report", "user", userID, "topic", origin.topicID, "err", err)
		}
		e.linkReported(ctx, userID, origin, sessionID, report.Tasks)
	}
}

// wholeReply is a turn's reply from its beginning, however many follows it took
// to read: what an investigation's result is, where the history has it in parts.
func wholeReply(f *turnFollower, whole string, followErr error) string {
	whole = strings.TrimSpace(whole)
	switch finished := turnFinished(f, followErr); {
	case finished && whole == "":
		return emptyReply
	case finished:
		return whole
	case whole == "":
		return brokenReply
	default:
		return noteInterrupted(whole)
	}
}

// linkReported links the tasks a reply named, as far as the session's own
// records have them.
func (e *Engine) linkReported(ctx context.Context, userID int64, origin turnOrigin, sessionID string, ids []string) {
	topicID := origin.topicID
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
		if err := e.store.linkTopicTask(ctx, userID, topicID, task.ID, task.Title, "ai", origin.run); err != nil {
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
// The chat poll calls it, so one queued before a restart still goes out, and
// one whose result never came stops showing as running.
func (e *Engine) ResumeInvestigations(ctx context.Context, userID int64) {
	// A turn in progress may be the investigation itself, however long it takes.
	if !e.busy(userID) {
		if err := e.store.expireInvestigations(ctx, userID, e.now().Unix(),
			"조사 결과가 오지 않았습니다. 다시 요청해 주세요."); err != nil {
			e.logger.Error("chat: expire investigations", "user", userID, "err", err)
		}
	}
	if e.platform == nil {
		return
	}
	queued, err := e.store.investigationQueued(ctx, userID)
	if err != nil {
		e.logger.Error("chat: queued investigations", "user", userID, "err", err)
		return
	}
	if !queued || !e.claim(userID) {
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

func (e *Engine) busy(userID int64) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	_, ok := e.turns[userID]
	return ok
}

// startInvestigation sends the next queued investigation as a turn of its own.
// The claim must be held. A send that fails is reported on the topic and not
// repeated: whether the platform took it may be unknown, and the person can
// ask again.
func (e *Engine) startInvestigation(ctx context.Context, userID, convID int64) {
	topicID, run, err := e.store.takeInvestigation(ctx, userID, e.now().Unix())
	if err != nil {
		e.logger.Error("chat: take investigation", "user", userID, "err", err)
		return
	}
	if topicID == 0 {
		return
	}
	sessionID, offset, err := e.sendInvestigation(ctx, userID, convID, topicID, run)
	if err != nil {
		e.logger.Error("chat: start investigation", "user", userID, "topic", topicID, "err", err)
		if _, fErr := e.store.settleInvestigation(ctx, userID, topicID, run, InvestigationFailed,
			"조사를 시작했는지 확인하지 못했습니다. 다시 요청해 주세요.", e.now().Unix()); fErr != nil {
			e.logger.Error("chat: fail investigation", "user", userID, "topic", topicID, "err", fErr)
		}
		return
	}
	e.finishTurn(ctx, userID, convID, sessionID, offset, 0)
}

func (e *Engine) sendInvestigation(ctx context.Context, userID, convID, topicID, run int64) (string, int64, error) {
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
	origin := turnOrigin{topicID: topicID, kind: topicKindInvestigation, run: run, ok: true}
	e.setOrigin(userID, origin, false)
	out, err := e.compose(ctx, userID, origin, content, nil)
	if err != nil {
		return "", 0, err
	}
	id, err := randomID()
	if err != nil {
		return "", 0, err
	}
	o, _, err := e.post(ctx, userID, convID, openSend{key: queuedKey(id), sessionID: conv.PlatformSessionID,
		offset: conv.transcriptOffset, req: newSendRequest(out, content, nil)}, true)
	if err != nil {
		return "", 0, err
	}
	return o.sessionID, o.offset, nil
}
