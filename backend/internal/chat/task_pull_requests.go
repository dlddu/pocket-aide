package chat

import (
	"context"
	"fmt"
)

// The pull requests one task's records name, with the task's own status beside
// them (PRD-AI채팅 AC10, 수동 승인 요청).
//
// It is the same two reads the review materials already make — the task row for
// the status, the task's turns for what the work produced — gathered under one
// answer because a decision about a pull request needs both: a request to write
// a human-approval status belongs to work a person is being asked to decide,
// and to the pull request that work actually produced. Reading either alone
// would let a screen offer the button on work nobody asked about, or offer it
// without naming which pull request it is about.
//
// Nothing here reads GitHub. What a pull request's head is and what its base
// branch requires are facts about GitHub, not about the records, and they are
// read where that credential lives.

// TaskPullRequest is one GitHub pull request this task's records name.
//
// Repo is `owner/name` and Number is the pull request's own number, both read
// out of the recorded ref itself (see pullRequestRef). TurnID is the newest turn
// that named it, so a reader can see which exchange produced it.
type TaskPullRequest struct {
	Repo   string `json:"repo"`
	Number int    `json:"number"`
	URL    string `json:"url"`
	TurnID int64  `json:"turn_id"`
}

// TaskReviewTarget is one task as somebody deciding about its pull requests
// needs it: where it stands, and what it produced.
type TaskReviewTarget struct {
	TaskID    string `json:"task_id"`
	SessionID string `json:"session_id"`
	// Status is the task's status as this route answers with it, so a caller
	// cannot read "review" out of a value the panel would call unknown.
	Status string `json:"status"`
	Title  string `json:"title"`
	// PullRequests are newest sighting first, one entry per distinct pull
	// request however many turns named it.
	PullRequests []TaskPullRequest `json:"pull_requests"`
	// Truncated says the turn walk stopped at its page bound, so this is a
	// prefix of what the task produced rather than all of it.
	Truncated bool `json:"truncated"`
}

// InReview is whether this task is the person's to decide. Only such a task
// takes a request about its pull requests: nobody asked about the others, and a
// human-approval status filed against work nobody is reviewing would be a
// judgment with no review behind it.
func (t TaskReviewTarget) InReview() bool { return t.Status == TaskStatusReview }

// PullRequest is the task's record of one repository and number, when it names
// it. A caller naming a pull request this task never produced gets nothing: the
// task's own records decide what the button on its screen may ask about, not
// the body of the call.
func (t TaskReviewTarget) PullRequest(repo string, number int) (TaskPullRequest, bool) {
	for _, pr := range t.PullRequests {
		if pr.Repo == repo && pr.Number == number {
			return pr, true
		}
	}
	return TaskPullRequest{}, false
}

// TaskReviewTarget reads one task of the session answering userID's
// conversation: its status, and the pull requests its turns name.
//
// The session is taken from the user's own row, so a caller cannot name
// somebody else's, and nothing here writes or wakes anything.
func (e *Engine) TaskReviewTarget(ctx context.Context, userID int64, taskID string) (TaskReviewTarget, error) {
	out := TaskReviewTarget{TaskID: taskID, PullRequests: []TaskPullRequest{}}
	if !workRecordID.MatchString(taskID) {
		return out, fmt.Errorf("%w: task id must be 1..128 letters, digits, _ or -", ErrTaskReviewAnswerInvalid)
	}
	conv, err := e.store.Conversation(ctx, userID)
	if err != nil {
		return out, err
	}
	if conv.platformSessionID == "" {
		return out, ErrNoConversation
	}
	out.SessionID = conv.platformSessionID
	list, err := e.tasksOf(ctx, conv.platformSessionID)
	if err != nil {
		return out, err
	}
	found := false
	for _, task := range list.Tasks {
		if task.ID == taskID {
			out.Status, out.Title, found = task.Status, task.Title, true
			break
		}
	}
	if !found {
		// The walk may have stopped at its page bound, in which case the task
		// could be in the tail rather than absent. Either way this route has no
		// status for it, and answering "not in review" for a task it never saw
		// would be a judgment about work it did not read.
		return out, ErrTaskNotFound
	}
	fold, err := e.foldTaskTurns(ctx, conv.platformSessionID, taskID)
	if err != nil {
		return out, err
	}
	materials := fold.materials(TaskMaterials{Artifacts: []TaskArtifact{}})
	for _, artifact := range materials.Artifacts {
		if artifact.Repo == "" || artifact.Number <= 0 {
			continue
		}
		out.PullRequests = append(out.PullRequests, TaskPullRequest{
			Repo: artifact.Repo, Number: artifact.Number, URL: artifact.URL, TurnID: artifact.TurnID,
		})
	}
	out.Truncated = materials.Truncated
	return out, nil
}
