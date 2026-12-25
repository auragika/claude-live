# Claude Live
Local page that shows, live and animated, what every Claude Code session on this Mac is doing.

## Run and test
- `./live.sh` starts it and opens http://127.0.0.1:4577 in Chrome. Also `./live.sh stop` and `./live.sh restart`.
- `go test ./...`. For page edits: `go run . -dev -port 4578` serves `web/` from disk.

## Files
- `sessions.go`: which sessions are running and their state, from `~/.claude/sessions/<pid>.json`.
- `transcript.go`: prompt, steps and current action, from `~/.claude/projects/*/<session>.jsonl`.
- `main.go`: server and the live stream (`/events`). `web/`: the page (Auragika theme + `live.css`; `live.js` = data,
  cards and details; `world.js` = the animated town on canvas, where status decides where a robot walks).

- `site/`: the public demo at auragika.com/claude-live/. `demo.js` makes up the sessions. Build it into the site repo with
  `node site/build.mjs <auragika checkout>`; never edit the generated files there.

## Hard rules
- The repo and the demo are public: screenshots and examples use the made-up demo sessions, never real ones.
- Read-only: never write to `~/.claude`, and never read the `.key` files in `~/.claude/sessions`.
- Stay on 127.0.0.1 with the host check and the key (`.key`, never commit it) on `/events`. Prompts and commands on this page are private.
- Session text goes into the page with `textContent` only, never `innerHTML`.
- Go standard library only; no outside fonts or scripts.
