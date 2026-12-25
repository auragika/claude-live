// Claude Live: a local page that shows what every Claude Code session on this Mac is doing.
package main

import (
	"bytes"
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

func main() {
	port := flag.String("port", "4577", "port on 127.0.0.1")
	dev := flag.Bool("dev", false, "serve web/ from disk, for editing the page")
	flag.Parse()

	home, err := os.UserHomeDir()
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
	mux.HandleFunc("GET /events", hub.events)
	mux.Handle("GET /", http.FileServerFS(web))
	log.Printf("Claude Live: http://localhost:%s", *port)
	log.Fatal(http.Serve(ln, localOnly(*port, mux)))
}
