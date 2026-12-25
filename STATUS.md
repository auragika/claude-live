# Status (2026-12-25)
- Done: v1 works with real sessions; Go tests and headless Chrome checks (both themes, phone width, reconnect) pass.
- Done: animated town above the cards. A building gains a brick per finished step since the last prompt (`done`).
  "Pause motion" stops everything and starts from the system's reduced-motion setting.
- Public repo: github.com/auragika/claude-live (MIT). Demo page built into the auragika site by `site/build.mjs`.
- Demo live at auragika.com/claude-live/ since 2026-12-25 (release v2026.12.25-51); listed on the portfolio and GitHub profile.
- `/events` needs the key in `.key` (new at every start, so old tabs need `live.sh` after a restart); `live.sh` opens the page with it.
- Does not start at login; run `./live.sh` after a reboot.
- Claude Code's file formats are undocumented, so an update could change them. Written against 2.1.358.
- Transcript timing: a tool's start is on disk in about 0.2 s, but its "finished" record waits for the end of Claude's
  reply. Instant tools are therefore treated as done after 5 s (`settle`). A finished shell command can still
  show as running until that reply ends.
