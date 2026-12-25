package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const (
	prompt = `{"type":"user","timestamp":"2026-12-25T05:00:00Z","uuid":"u1","message":{"content":"make  a\nthing"}}` + "\n"
	call   = `{"type":"assistant","timestamp":"2026-12-25T05:00:01Z","uuid":"a1","message":{"model":"claude-x","usage":{"input_tokens":1,"cache_read_input_tokens":9},"content":[{"type":"tool_use","id":"t1","name":"Bash","input":{"command":"ls","description":"List files"}}]}}` + "\n"
	begun  = `{"type":"call-started","timestamp":"2026-12-25T05:00:02Z","toolUseId":"t1","name":"Bash","input":{"command":"ls"}}` + "\n"
	result = `{"type":"user","timestamp":"2026-12-25T05:00:03Z","uuid":"u2","message":{"content":[{"type":"tool_result","tool_use_id":"t1","is_error":true,"content":"no"}]}}` + "\n"
	meta   = `{"type":"user","isMeta":true,"timestamp":"2026-12-25T05:00:04Z","message":{"content":"Base directory"}}` + "\n"
	tagged = `{"type":"user","timestamp":"2026-12-25T05:00:04Z","message":{"content":"<command-name>/clear</command-name>"}}` + "\n"
)

func appendTo(t *testing.T, path, s string) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := f.WriteString(s); err != nil {
		t.Fatal(err)
	}
}

func TestTranscriptFollowsAppends(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s.jsonl")
	tr := &Transcript{path: path}
	step := func(add, kind, label string) {
		t.Helper()
		appendTo(t, path, add)
		if err := tr.Update(); err != nil {
			t.Fatal(err)
		}
		if k, l := activity(tr.Steps); k != kind || l != label {
			t.Fatalf("activity = %q %q, want %q %q", k, l, kind, label)
		}
	}
	step(prompt, "think", "Thinking")
	step(call[:40], "think", "Thinking") // half-written line must not be lost
	step(call[40:], "run", "List files")
	step(begun, "run", "List files")
	step(result, "think", "Thinking")
	step(meta+tagged, "think", "Thinking")
	if tr.Prompt != "make a thing" || tr.Context != 10 || tr.Model != "claude-x" {
		t.Fatalf("got %+v", tr)
	}
	if tr.Done != 1 {
		t.Fatalf("done = %d, want 1", tr.Done)
	}
	step(strings.Replace(prompt, "u1", "u9", 1), "think", "Thinking")
	if tr.Done != 0 {
		t.Fatalf("a new prompt must reset done, got %d", tr.Done)
	}
	if len(tr.Steps) != 3 || !tr.Steps[1].Error {
		t.Fatalf("steps = %+v", tr.Steps)
	}
}

func TestSettleEndsOnlyLateInstantTools(t *testing.T) {
	now := time.UnixMilli(100_000)
	steps := []Step{
		{ID: "old write", Start: 80_000, quick: true},
		{ID: "new write", Start: 99_000, quick: true},
		{ID: "old command", Start: 80_000},
	}
	settle(steps, now)
	if steps[0].End == 0 || steps[1].End != 0 || steps[2].End != 0 {
		t.Fatalf("got %+v", steps)
	}
}

func TestSnapshotStates(t *testing.T) {
	root := t.TempDir()
	_ = os.MkdirAll(filepath.Join(root, "sessions"), 0o700)
	_ = os.MkdirAll(filepath.Join(root, "projects", "p"), 0o700)
	appendTo(t, filepath.Join(root, "sessions", "1.json"), `{"pid":1,"sessionId":"aa","cwd":"/h/a","status":"busy"}`)
	appendTo(t, filepath.Join(root, "sessions", "2.json"), `{"pid":2,"sessionId":"bb","cwd":"/h/b","status":"waiting","waitingFor":"permission prompt"}`)
	appendTo(t, filepath.Join(root, "sessions", "3.json"), `{"pid":3,"sessionId":"cc","cwd":"/h/c","status":"idle"}`)
	appendTo(t, filepath.Join(root, "sessions", "4.json"), `{"pid":4,"sessionId":"../x","cwd":"/h/d","status":"idle"}`)
	appendTo(t, filepath.Join(root, "sessions", "5.json"), `{"pid":5,"sessionId":"ee","cwd":"/h/e","status":"busy"}`)
	appendTo(t, filepath.Join(root, "projects", "p", "aa.jsonl"), prompt+call)
	w := NewWatcher(root, "/h")
	w.alive = func(f sessionFile) bool { return f.PID != 5 }
	got := w.Snapshot()
	if len(got) != 3 {
		t.Fatalf("got %d sessions", len(got))
	}
	want := [][3]string{{"working", "run", "List files"}, {"needs", "wait", "permission prompt"}, {"idle", "idle", "Waiting for your next message"}}
	for i, s := range got {
		if [3]string{s.State, s.Activity, s.Now} != want[i] {
			t.Errorf("%s: %s %s %s", s.Project, s.State, s.Activity, s.Now)
		}
	}
}

func TestKeyGuardsSessionData(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".key")
	key, err := loadKey(path)
	if err != nil {
		t.Fatal(err)
	}
	if info, _ := os.Stat(path); info.Mode().Perm() != 0o600 {
		t.Fatalf("key file mode %v", info.Mode())
	}
	if again, _ := loadKey(path); again != key {
		t.Fatal("the key must survive a restart")
	}
	data := needKey(key, func(w http.ResponseWriter, r *http.Request) {})
	get := func(h http.HandlerFunc, url string, c *http.Cookie) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", url, nil)
		if c != nil {
			r.AddCookie(c)
		}
		rec := httptest.NewRecorder()
		h(rec, r)
		return rec
	}
	if get(data, "/events", nil).Code != 403 || get(data, "/events", &http.Cookie{Name: cookieName, Value: "guess"}).Code != 403 || get(open(key), "/open?key=guess", nil).Code != 403 {
		t.Fatal("session data served without the key")
	}
	opened := get(open(key), "/open?key="+key, nil)
	if opened.Code != 303 || get(data, "/events", opened.Result().Cookies()[0]).Code != 200 {
		t.Fatal("the right key must open the page")
	}
}

func TestLocalOnly(t *testing.T) {
	h := localOnly("4577", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	for host, want := range map[string]int{"localhost:4577": 200, "127.0.0.1:4577": 200, "evil.example:4577": 403} {
		r := httptest.NewRequest("GET", "/", nil)
		r.Host = host
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		if rec.Code != want {
			t.Errorf("%s: %d", host, rec.Code)
		}
	}
}
