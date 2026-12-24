package sessions

import "encoding/json"

const (
	WorkloadClaudeCode = "claude-code"
	InputPrompt        = "prompt"
	InputTerminal      = "terminal"

	// StateSnapshot is the platform state of an archived session.
	StateSnapshot = "snapshot"

	// ActionRefreshPlugins fetches a session's plugin skills again between turns.
	ActionRefreshPlugins = "refresh-plugins"
	// ActionStopTurn conveys an intent to stop to one running turn.
	ActionStopTurn = "stop-turn"
)

type Checkpoint struct {
	SizeBytes *int64 `json:"sizeBytes,omitempty"`
	CreatedAt string `json:"createdAt,omitempty"`
}

type Session struct {
	ID           string      `json:"id"`
	Name         string      `json:"name"`
	WorkloadType string      `json:"workloadType"`
	State        string      `json:"state"`
	Model        string      `json:"model,omitempty"`
	CreatedAt    string      `json:"createdAt"`
	LastAccess   string      `json:"lastAccess"`
	Checkpoint   *Checkpoint `json:"checkpoint,omitempty"`
}

// Supports lists the actions the session's workload takes beyond the
// lifecycle every type has. The platform's catalog does not say, so this
// mirrors its IsCodex (AC-J7) and SteerableWorkload (AC-J9); a type missing
// here is refused before the platform is asked.
func (s Session) Supports() []string {
	switch s.WorkloadType {
	case "codex-manager", "codex-chat", "codex-task", "codex":
		return []string{ActionRefreshPlugins, ActionStopTurn}
	}
	return []string{}
}

// MarshalJSON adds the derived "supports" list, so the app offers an action
// from what the server says rather than from a type name of its own.
func (s Session) MarshalJSON() ([]byte, error) {
	type plain Session
	return json.Marshal(struct {
		plain
		Supports []string `json:"supports"`
	}{plain(s), s.Supports()})
}

// RunningTurn names the turn a session is running now: the platform's opaque
// receipt for it and its number in the output's turn markers.
type RunningTurn struct {
	Ticket string `json:"ticket"`
	Seq    int    `json:"seq"`
}

type ReadResult struct {
	Session     *Session     `json:"session,omitempty"`
	Path        string       `json:"path,omitempty"`
	Payload     string       `json:"payload"`
	NextOffset  int64        `json:"nextOffset"`
	RunningTurn *RunningTurn `json:"runningTurn,omitempty"`
}

type WriteResult struct {
	Session *Session `json:"session,omitempty"`
	Path    string   `json:"path,omitempty"`
}

type ClaudeCodeConfig struct {
	DefaultModel string   `json:"defaultModel"`
	Models       []string `json:"models"`
}

type WorkloadTypeInfo struct {
	Type         string   `json:"type"`
	Label        string   `json:"label"`
	Description  string   `json:"description"`
	TakesModel   bool     `json:"takesModel"`
	Input        string   `json:"input"`
	DefaultModel *string  `json:"defaultModel"`
	Models       []string `json:"models"`
}

type RuntimeConfig struct {
	ClaudeCode    ClaudeCodeConfig   `json:"claudeCode"`
	WorkloadTypes []WorkloadTypeInfo `json:"workloadTypes"`
}

func (c *RuntimeConfig) Normalize() {
	if c.ClaudeCode.Models == nil {
		c.ClaudeCode.Models = []string{}
	}
	if len(c.WorkloadTypes) == 0 {
		legacyDefault := c.ClaudeCode.DefaultModel
		c.WorkloadTypes = []WorkloadTypeInfo{{
			Type:         WorkloadClaudeCode,
			TakesModel:   true,
			Input:        InputPrompt,
			DefaultModel: &legacyDefault,
			Models:       append([]string{}, c.ClaudeCode.Models...),
		}}
	}
	for i := range c.WorkloadTypes {
		w := &c.WorkloadTypes[i]
		if w.Input != InputTerminal {
			w.Input = InputPrompt
		}
		if !w.TakesModel {
			w.DefaultModel = nil
			w.Models = nil
		}
		if w.Models == nil {
			w.Models = []string{}
		}
	}
}

func (c RuntimeConfig) Workload(t string) (WorkloadTypeInfo, bool) {
	for _, w := range c.WorkloadTypes {
		if w.Type == t {
			return w, true
		}
	}
	return WorkloadTypeInfo{}, false
}
