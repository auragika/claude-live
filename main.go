// Claude Live: a local page that shows what every Claude Code session on this Mac is doing.
package main

import (
	"bytes"
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"
)

//go:embed web
var webFiles embed.FS

// Hub holds the latest snapshot and wakes every open page when it changes.
type Hub struct {
	mu      sync.Mutex
	data    []byte
	changed chan struct{} // closed on each change
}

func (h *Hub) Set(data []byte) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if bytes.Equal(data, h.data) {
		return
	}
	h.data = data
	close(h.changed)
	h.changed = make(chan struct{})
}

func (h *Hub) Get() ([]byte, <-chan struct{}) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.data, h.changed
}

func (h *Hub) events(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	rc := http.NewResponseController(w)
	beat := time.NewTicker(10 * time.Second)
	defer beat.Stop()
	for {
		data, changed := h.Get()
		if _, err := fmt.Fprintf(w, "data: %s\n\n", data); err != nil || rc.Flush() != nil {
			return
		}
	wait:
		for {
			select {
			case <-r.Context().Done():
				return
			case <-changed:
				break wait
			case <-beat.C:
				if _, err := fmt.Fprint(w, "event: beat\ndata: 1\n\n"); err != nil || rc.Flush() != nil {
					return
				}
			}
		}
	}
}

// localOnly rejects other host names, so a website can't reach this server by
// pointing its own domain at 127.0.0.1.
func localOnly(port string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != "localhost:"+port && r.Host != "127.0.0.1:"+port {
			http.Error(w, "local use only", http.StatusForbidden)
			return
		}
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Cross-Origin-Resource-Policy", "same-origin")
		next.ServeHTTP(w, r)
	})
}

const cookieName = "claude_live_key"

// loadKey returns the secret that opens the page, making it on the first run. Only this
// user account can read the file, just like the transcripts the page shows. It survives
// restarts so that open tabs reconnect.
func loadKey(path string) (string, error) {
	if data, err := os.ReadFile(path); err == nil && len(data) >= 26 {
		return string(data), os.Chmod(path, 0o600)
	}
	key := rand.Text()
	_ = os.Remove(path) // a leftover file could have looser permissions
	return key, os.WriteFile(path, []byte(key), 0o600)
}

func sameKey(a, b string) bool { return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1 }

// needKey guards the session data: other accounts on this computer can reach the port too.
func needKey(key string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if c, err := r.Cookie(cookieName); err != nil || !sameKey(c.Value, key) {
			http.Error(w, "open this page with ./live.sh", http.StatusForbidden)
			return
		}
		next(w, r)
	}
}

// open swaps the key in the address for a cookie.
func open(key string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !sameKey(r.URL.Query().Get("key"), key) {
			http.Error(w, "wrong key", http.StatusForbidden)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		http.SetCookie(w, &http.Cookie{Name: cookieName, Value: key, Path: "/", MaxAge: 365 * 24 * 3600, HttpOnly: true, SameSite: http.SameSiteStrictMode})
		http.Redirect(w, r, "/", http.StatusSeeOther)
	}
}

func main() {
	port := flag.String("port", "4577", "port on 127.0.0.1")
	dev := flag.Bool("dev", false, "serve web/ from disk, for editing the page")
	keyFile := flag.String("key-file", ".key", "file that holds the key for opening the page")
	flag.Parse()

	home, err := os.UserHomeDir()
	if err != nil {
		log.Fatal(err)
	}
	key, err := loadKey(*keyFile)
	if err != nil {
		log.Fatal(err)
	}
	watcher := NewWatcher(filepath.Join(home, ".claude"), home)
	hub := &Hub{changed: make(chan struct{})}
	refresh := func() {
		if data, err := json.Marshal(watcher.Snapshot()); err == nil {
			hub.Set(data)
		}
	}

	ln, err := net.Listen("tcp", "127.0.0.1:"+*port)
	if err != nil {
		log.Fatal(err)
	}
	refresh()
	go func() {
		for range time.Tick(500 * time.Millisecond) {
			refresh()
		}
	}()

	web, _ := fs.Sub(webFiles, "web")
	if *dev {
		web = os.DirFS("web")
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /events", needKey(key, hub.events))
	mux.HandleFunc("GET /open", open(key))
	mux.Handle("GET /", http.FileServerFS(web))
	log.Printf("Claude Live: http://localhost:%s", *port)
	log.Fatal(http.Serve(ln, localOnly(*port, mux)))
}
