#!/bin/sh
# Start, stop or restart Claude Live. Usage: ./live.sh [start|stop|restart]
cd "$(dirname "$0")" || exit 1
url=http://127.0.0.1:4577 # not "localhost", which can also mean ::1, a port this server does not hold

running() { [ -f server.pid ] && ps -p "$(cat server.pid)" -o comm= 2>/dev/null | grep -q claude-live; }

stop() {
  if running; then kill "$(cat server.pid)" && sleep 0.5; echo "Stopped."; fi
  rm -f server.pid
}

start() {
  if ! running; then
    go build -o claude-live . || exit 1
    rm -f .key # the server writes a new one once it holds the port
    nohup ./claude-live >server.log 2>&1 &
    echo $! >server.pid
    for _ in 1 2 3 4 5 6 7 8 9 10; do [ -s .key ] && break; running || break; sleep 0.5; done
    running && [ -s .key ] || { cat server.log; rm -f server.pid; exit 1; }
  fi
  echo "Running at $url"
  [ -n "$NO_OPEN" ] && return
  # Go through a file only this account can read: a key on the command line would show in ps.
  (umask 077; rm -f .open.html; printf '<!DOCTYPE html><meta http-equiv="refresh" content="0;url=%s/open?key=%s">' "$url" "$(cat .key)" >.open.html)
  open -a "Google Chrome" .open.html
}

case "${1:-start}" in
  start) start ;;
  stop) stop ;;
  restart) stop; start ;;
  *) echo "Usage: ./live.sh [start|stop|restart]"; exit 1 ;;
esac
