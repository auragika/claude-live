package main

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Step is one thing Claude did: a tool call, a message to the user, or a prompt from them.
type Step struct {
	ID     string `json:"id"`
	Kind   string `json:"kind"` // run edit read search web agents write prompt tool
	Label  string `json:"label"`
	Detail string `json:"detail,omitempty"`
	Start  int64  `json:"start"`
	End    int64  `json:"end,omitempty"` // 0 while a tool call is still running
	Error  bool   `json:"error,omitempty"`
	quick  bool   // this tool finishes at once
}

// quickFor is how long an instant tool is believed to be running. Its "finished" record
// only reaches the file when Claude's whole reply ends, which can be minutes later.
const quickFor = 5 * time.Second

var quickTools = map[string]bool{
	"Read": true, "Write": true, "Edit": true, "MultiEdit": true, "NotebookEdit": true,
	"Skill": true, "ToolSearch": true, "TaskStop": true,
}

// settle ends instant tools whose "finished" record is late.
func settle(steps []Step, now time.Time) {
	for i, s := range steps {
		if s.quick && s.End == 0 && now.UnixMilli()-s.Start > quickFor.Milliseconds() {
			steps[i].End = s.Start
		}
	}
}

const (
	maxSteps    = 30
	firstTail   = 1 << 20  // how much of a transcript to read at first
	maxTail     = 32 << 20 // how far back to look for the last prompt
	maxStepText = 400
)

// Transcript follows one append-only session .jsonl file.
type Transcript struct {
	path     string
	offset   int64 // everything before this has been parsed
	Steps    []Step
	Prompt   string
	PromptAt int64
	Title    string
	Model    string
	Context  int // tokens in the context window at the last reply
	Done     int // tool calls finished since the last prompt
}

type record struct {
	Type        string `json:"type"`
	Timestamp   string `json:"timestamp"`
	IsMeta      bool   `json:"isMeta"`
	IsSidechain bool   `json:"isSidechain"`
	IsSummary   bool   `json:"isCompactSummary"`
	AITitle     string `json:"aiTitle"`
	UUID        string `json:"uuid"`
	// call-started records
	ToolUseID string          `json:"toolUseId"`
	Name      string          `json:"name"`
	Input     json.RawMessage `json:"input"`
	Message   json.RawMessage `json:"message"`
}

type message struct {
	Model   string          `json:"model"`
	Content json.RawMessage `json:"content"`
	Usage   struct {
		Input  int `json:"input_tokens"`
		Create int `json:"cache_creation_input_tokens"`
		Read   int `json:"cache_read_input_tokens"`
	} `json:"usage"`
}

type block struct {
	Type      string          `json:"type"`
	Text      string          `json:"text"`
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Input     json.RawMessage `json:"input"`
	ToolUseID string          `json:"tool_use_id"`
	IsError   bool            `json:"is_error"`
}

// Update reads whatever was appended since the last call.
func (t *Transcript) Update() error {
	f, err := os.Open(t.path)
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	size := info.Size()
	if size < t.offset { // rewritten: start again
		*t = Transcript{path: t.path}
	}
	if size == t.offset {
		return nil
	}
	if t.offset > 0 {
		return t.readFrom(f, t.offset, size, false)
	}
	// First read: take the tail, going further back until the last prompt is in it.
	for tail := int64(firstTail); ; tail *= 4 {
		start := max(size-tail, 0)
		*t = Transcript{path: t.path}
		if err := t.readFrom(f, start, size, start > 0); err != nil {
			return err
		}
		if t.Prompt != "" || start == 0 || tail >= maxTail {
			return nil
		}
	}
}

func (t *Transcript) readFrom(f *os.File, start, end int64, midLine bool) error {
	buf := make([]byte, end-start)
	n, err := f.ReadAt(buf, start)
	if err != nil && err != io.EOF {
		return err
	}
	buf = buf[:n]
	last := bytes.LastIndexByte(buf, '\n')
	if last < 0 {
		return nil // no complete line yet; try again next time
	}
	t.offset = start + int64(last) + 1
	for i, line := range bytes.Split(buf[:last], []byte{'\n'}) {
		if i == 0 && midLine {
			continue
		}
		t.parse(line)
	}
	return nil
}

func (t *Transcript) parse(line []byte) {
	var r record
	if json.Unmarshal(line, &r) != nil || r.IsSidechain {
		return
	}
	at := parseTime(r.Timestamp)
	switch r.Type {
	case "ai-title":
		t.Title = r.AITitle
	case "call-started":
		t.startTool(r.ToolUseID, r.Name, r.Input, at)
	case "assistant":
		var m message
		if json.Unmarshal(r.Message, &m) != nil {
			return
		}
		if strings.HasPrefix(m.Model, "claude") {
			t.Model = m.Model
		}
		if c := m.Usage.Input + m.Usage.Create + m.Usage.Read; c > 0 {
			t.Context = c
		}
		for _, b := range blocks(m.Content) {
			switch b.Type {
			case "tool_use":
				t.startTool(b.ID, b.Name, b.Input, at)
			case "text":
				if s := clean(markdown.Replace(b.Text)); s != "" {
					t.add(Step{ID: r.UUID, Kind: "write", Label: s, Start: at, End: at})
				}
			}
		}
	case "user":
		var m message
		if json.Unmarshal(r.Message, &m) != nil {
			return
		}
		var text []string
		for _, b := range blocks(m.Content) {
			switch b.Type {
			case "tool_result":
				t.endTool(b.ToolUseID, at, b.IsError)
			case "text":
				text = append(text, b.Text)
			}
		}
		s := clean(strings.Join(text, " "))
		// Text starting with a tag was put there by Claude Code, not typed by the user.
		if r.IsMeta || r.IsSummary || s == "" || strings.HasPrefix(s, "<") {
			return
		}
		// A new prompt or an interruption means nothing from before is still running.
		for i := range t.Steps {
			if t.Steps[i].End == 0 {
				t.Steps[i].End = at
			}
		}
		if strings.HasPrefix(s, "[Request interrupted") {
			return
		}
		t.Prompt, t.PromptAt, t.Done = s, at, 0
		t.add(Step{ID: r.UUID, Kind: "prompt", Label: s, Start: at, End: at})
	}
}

func (t *Transcript) add(s Step) {
	t.Steps = append(t.Steps, s)
	if len(t.Steps) > maxSteps {
		t.Steps = append([]Step(nil), t.Steps[len(t.Steps)-maxSteps:]...)
	}
}

// startTool may be called twice for one call: both record types carry it.
func (t *Transcript) startTool(id, name string, input json.RawMessage, at int64) {
	if id == "" || name == "" {
		return
	}
	for _, s := range t.Steps {
		if s.ID == id {
			return
		}
	}
	kind, label, detail := describe(name, input)
	t.add(Step{ID: id, Kind: kind, Label: label, Detail: detail, Start: at, quick: quickTools[name]})
}

func (t *Transcript) endTool(id string, at int64, failed bool) {
	for i := range t.Steps {
		if t.Steps[i].ID == id {
			if t.Steps[i].End == 0 {
				t.Done++
			}
			t.Steps[i].End, t.Steps[i].Error = at, failed
		}
	}
}

// activity says what a busy session is doing at this moment.
func activity(steps []Step) (kind, label string) {
	for i := len(steps) - 1; i >= 0; i-- {
		if s := steps[i]; s.End == 0 {
			return s.Kind, s.Label
		}
	}
	return "think", "Thinking"
}

// describe turns a tool call into plain words.
func describe(name string, raw json.RawMessage) (kind, label, detail string) {
	var in map[string]any
	_ = json.Unmarshal(raw, &in)
	str := func(k string) string { s, _ := in[k].(string); return clean(s) }
	file := func() string {
		for _, k := range []string{"file_path", "notebook_path", "path"} {
			if p := str(k); p != "" {
				return filepath.Base(p)
			}
		}
		return "a file"
	}
	switch name {
	case "Bash":
		label = str("description")
		if label == "" {
			label = str("command")
		}
		return "run", label, str("command")
	case "Read":
		return "read", "Reading " + file(), str("file_path")
	case "Write":
		return "edit", "Writing " + file(), str("file_path")
	case "Edit", "MultiEdit", "NotebookEdit":
		return "edit", "Editing " + file(), str("file_path")
	case "Grep", "Glob":
		return "search", "Searching for " + str("pattern"), str("path")
	case "ToolSearch":
		return "search", "Loading tools", str("query")
	case "WebSearch":
		return "web", "Searching the web: " + str("query"), ""
	case "WebFetch":
		return "web", "Reading a web page", str("url")
	case "Agent", "Task":
		return "agents", "Subagent: " + str("description"), str("prompt")
	case "TaskStop":
		return "tool", "Stopping a background task", ""
	case "Skill":
		return "read", "Using skill " + str("skill"), str("args")
	case "AskUserQuestion":
		return "write", "Asking you a question", ""
	case "ExitPlanMode":
		return "write", "Showing you a plan", ""
	}
	if rest, ok := strings.CutPrefix(name, "mcp__"); ok {
		server, tool, _ := strings.Cut(rest, "__")
		words := strings.NewReplacer("_", " ", "-", " ")
		label = strings.TrimPrefix(words.Replace(server), "claude ai ") + ": " + words.Replace(tool)
		if strings.Contains(server, "chrome") {
			return "web", label, str("url")
		}
		return "tool", label, ""
	}
	return "tool", name, str("description")
}

func blocks(raw json.RawMessage) []block {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return []block{{Type: "text", Text: s}}
	}
	var b []block
	_ = json.Unmarshal(raw, &b)
	return b
}

// markdown strips the marks that would only be noise in a one-line summary.
var markdown = strings.NewReplacer("**", "", "`", "")

// clean collapses whitespace and caps the length.
func clean(s string) string {
	if len(s) > maxStepText*8 {
		s = strings.ToValidUTF8(s[:maxStepText*8], "")
	}
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > maxStepText {
		return string(r[:maxStepText]) + "…"
	}
	return s
}

func parseTime(s string) int64 {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return 0
	}
	return t.UnixMilli()
}
