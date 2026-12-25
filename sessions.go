package main

import (
	"cmp"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// Session is what the page shows for one running Claude Code process.
type Session struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Project  string   `json:"project"`
	Dir      string   `json:"dir"`
	State    string   `json:"state"`    // needs, working, idle
	Activity string   `json:"activity"` // a Step kind, or think, wait, idle
	Now      string   `json:"now"`
	Since    int64    `json:"since"` // when the state last changed
	Prompt   string   `json:"prompt"`
	PromptAt int64    `json:"promptAt"`
	Model    string   `json:"model"`
	Context  int      `json:"context"`
	Done     int      `json:"done"` // tool calls finished since the last prompt
	Agents   []string `json:"agents"`
	Steps    []Step   `json:"steps"`
}

// sessionFile is ~/.claude/sessions/<pid>.json, kept current by Claude Code itself.
type sessionFile struct {
	PID             int    `json:"pid"`
	SessionID       string `json:"sessionId"`
	Cwd             string `json:"cwd"`
	StartedAt       int64  `json:"startedAt"`
	ProcStart       string `json:"procStart"`
	Name            string `json:"name"`
	NameSource      string `json:"nameSource"`
	Status          string `json:"status"`
	WaitingFor      string `json:"waitingFor"`
	StatusUpdatedAt int64  `json:"statusUpdatedAt"`
}

const agentActiveFor = 45 * time.Second

// Watcher reads Claude Code's own files. It never writes to them.
type Watcher struct {
	root        string // ~/.claude
	home        string
	transcripts map[string]*Transcript // by session id
	started     map[int]string         // pid -> process start time, from ps
	alive       func(sessionFile) bool
}

func NewWatcher(root, home string) *Watcher {
	w := &Watcher{root: root, home: home, transcripts: map[string]*Transcript{}, started: map[int]string{}}
	w.alive = w.processAlive
	return w
}

func (w *Watcher) Snapshot() []Session {
	files, _ := filepath.Glob(filepath.Join(w.root, "sessions", "*.json"))
	out := []Session{}
	seen := map[string]bool{}
	for _, path := range files {
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		var f sessionFile
		if json.Unmarshal(data, &f) != nil || !validID(f.SessionID) || seen[f.SessionID] || !w.alive(f) {
			continue
		}
		seen[f.SessionID] = true
		out = append(out, w.session(f))
	}
	for id := range w.transcripts {
		if !seen[id] {
			delete(w.transcripts, id)
		}
	}
	// A fixed order, so cards don't jump around as sessions change.
	slices.SortFunc(out, func(a, b Session) int {
		return cmp.Or(cmp.Compare(a.Project, b.Project), cmp.Compare(a.ID, b.ID))
	})
	return out
}

func (w *Watcher) session(f sessionFile) Session {
	s := Session{
		ID: f.SessionID, Name: f.Name, Project: filepath.Base(f.Cwd),
		Dir:   strings.Replace(f.Cwd, w.home, "~", 1),
		Since: cmp.Or(f.StatusUpdatedAt, f.StartedAt), Steps: []Step{}, Agents: []string{},
	}
	t := w.transcript(f.SessionID)
	if t != nil {
		_ = t.Update()
		if f.NameSource == "derived" && t.Title != "" {
			s.Name = t.Title
		}
		s.Prompt, s.PromptAt, s.Model, s.Context, s.Done = t.Prompt, t.PromptAt, t.Model, t.Context, t.Done
		s.Steps = append(s.Steps, t.Steps...)
	}
	switch f.Status {
	case "busy":
		s.State, s.Activity, s.Now = "working", "think", "Thinking"
		if t != nil {
			settle(s.Steps, time.Now())
			s.Activity, s.Now = activity(s.Steps)
			s.Agents = activeAgents(strings.TrimSuffix(t.path, ".jsonl"), time.Now())
		}
	case "waiting":
		s.State, s.Activity, s.Now = "needs", "wait", cmp.Or(f.WaitingFor, "input needed")
	case "shell":
		s.State, s.Activity, s.Now = "working", "run", "Background command running"
	default:
		s.State, s.Activity, s.Now = "idle", "idle", "Waiting for your next message"
	}
	if s.State == "idle" { // nothing can still be running
		for i := range s.Steps {
			if s.Steps[i].End == 0 {
				s.Steps[i].End = max(s.Steps[i].Start, s.Since)
			}
		}
	}
	return s
}

func (w *Watcher) transcript(id string) *Transcript {
	if t := w.transcripts[id]; t != nil {
		return t
	}
	paths, _ := filepath.Glob(filepath.Join(w.root, "projects", "*", id+".jsonl"))
	if len(paths) == 0 {
		return nil // a brand-new session has none until its first message
	}
	t := &Transcript{path: paths[0]}
	w.transcripts[id] = t
	return t
}

// activeAgents names the subagents whose own transcript changed in the last few seconds.
func activeAgents(dir string, now time.Time) []string {
	out := []string{}
	paths, _ := filepath.Glob(filepath.Join(dir, "subagents", "agent-*.jsonl"))
	for _, p := range paths {
		info, err := os.Stat(p)
		if err != nil || now.Sub(info.ModTime()) > agentActiveFor {
			continue
		}
		var meta struct {
			Description string `json:"description"`
			AgentType   string `json:"agentType"`
			Finished    bool   `json:"finished"`
		}
		if data, err := os.ReadFile(strings.TrimSuffix(p, ".jsonl") + ".meta.json"); err == nil {
			_ = json.Unmarshal(data, &meta)
		}
		if meta.Finished {
			continue
		}
		out = append(out, clean(cmp.Or(meta.Description, meta.AgentType, "Subagent")))
	}
	return out
}

// processAlive also compares start times, because a crashed session leaves its file
// behind and macOS can give the same pid to another program.
func (w *Watcher) processAlive(f sessionFile) bool {
	if f.PID <= 0 || syscall.Kill(f.PID, 0) != nil {
		delete(w.started, f.PID)
		return false
	}
	if f.ProcStart == "" {
		return true
	}
	if !sameStart(w.started[f.PID], f.ProcStart) {
		cmd := exec.Command("ps", "-o", "lstart=", "-p", strconv.Itoa(f.PID))
		cmd.Env = append(os.Environ(), "TZ=UTC", "LC_ALL=C")
		out, err := cmd.Output()
		if err != nil {
			return false
		}
		w.started[f.PID] = strings.TrimSpace(string(out))
	}
	return sameStart(w.started[f.PID], f.ProcStart)
}

func sameStart(a, b string) bool {
	const layout = "Mon Jan 2 15:04:05 2006"
	x, err1 := time.Parse(layout, strings.Join(strings.Fields(a), " "))
	y, err2 := time.Parse(layout, strings.Join(strings.Fields(b), " "))
	return err1 == nil && err2 == nil && x.Sub(y).Abs() <= 2*time.Second
}

func validID(id string) bool {
	return id != "" && strings.Trim(id, "0123456789abcdefABCDEF-") == ""
}
