# Claude Live

See what every Claude Code session on your computer is doing, live, as a small robot town.

![The town at night: robots at the terminal, library and help desk, with buildings under construction](docs/town.png)

**[Try the demo](https://auragika.com/claude-live/)** (made-up sessions, nothing to install)

Each session is a robot. It walks to the terminal when it runs a command, to the library when it reads, and to the help
desk when it needs you. Its building gains a brick for every finished step. When the work is done it goes for coffee.
Below the town there is a card per session with the current action, your last message and the latest steps.

## Run it

You need Go 1.24 or newer and Claude Code. It is made for and tested on macOS.

```sh
git clone https://github.com/auragika/claude-live.git
cd claude-live
./live.sh          # builds, starts and opens http://localhost:4577 in Chrome
./live.sh stop
```

## Private by design

- It only reads the files Claude Code keeps in `~/.claude`. It never writes to them.
- It answers on this computer only, and refuses requests made through any other host name.
- It needs a key that only your user account can read, so other accounts on the computer can't see your sessions. `live.sh`
  handles that; opening the address by hand works once the key has been used in that browser.
- It loads nothing from the internet and sends nothing out.

The page does show your prompts and commands, so think before you share your screen.

## How it works

- Claude Code keeps one small status file per open session and appends to a transcript as it works.
- A Go server with no dependencies reads what changed twice a second and streams it to the page.
- The page is plain JavaScript: the town is one canvas, the cards are HTML.

## Limits

- Claude Code's file formats are not documented, so an update could break this. Written against version 2.1.358.
- Claude Code saves some results late. A finished command can show as running until Claude's current reply ends.

## Develop

```sh
go test ./...
go run . -dev -port 4578          # serves web/ from disk
node site/build.mjs <checkout>    # builds the demo into the auragika.com repo
```

MIT licence. Not affiliated with Anthropic.
