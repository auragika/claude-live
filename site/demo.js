"use strict";
/* Made-up sessions for the website, in the same shape the local server sends.
   Nothing here comes from a real session. */
function demoSource() {
  const pick = (a) => a[Math.floor(Math.random() * a.length)];
  const DO = {
    run: ["Run the test suite", "Build the site", "Start the dev server", "Check the logs", "Install packages"],
    edit: ["Editing home.html", "Editing server.go", "Writing board_test.go", "Editing styles.css", "Writing README.md"],
    read: ["Reading main.go", "Reading package.json", "Reading routes.py", "Reading notes.md"],
    search: ["Searching for handleLogin", "Searching for TODO", "Searching for timezone"],
    web: ["Searching the web: css grid gaps", "Reading a web page", "Searching the web: go embed files"],
    tool: ["Stopping a background task", "calendar: list events", "design: export image"],
    think: ["Thinking"],
    agents: ["Subagent: review the changes"],
  };
  const FLOW = ["think", "read", "think", "search", "edit", "edit", "run", "think", "web", "edit", "tool", "agents", "run"];
  const HELPERS = ["Review the changes", "Check on a phone", "Look for old copies"];
  const start = Date.now();
  let next = 0;
  const make = (project, name, prompt, model, at, done, flow) => ({
    at, flow, left: 2 + Math.random() * 4,
    s: { id: `demo-${next++}`, name, project, dir: `~/code/${project}`, state: "working", activity: "think", now: "Thinking", since: start - at * 9000,
      prompt, promptAt: start - at * 9000, model, context: 24000 + done * 1900, done, agents: [], steps: [{ id: `p${next}`, kind: "prompt", label: prompt, start: start - at * 9000, end: start - at * 9000 }] },
  });
  const all = [
    make("bakery-site", "Order form for cakes", "add an order form with a pickup date", "claude-opus-5-6", 12, 34, 4),
    make("chess-engine", "Faster move search", "make the move search faster and prove it with a benchmark", "claude-opus-5-6", 30, 71, 6),
    make("weather-bot", "Rain alerts", "send me a message an hour before it rains", "claude-sonnet-5-6", 5, 9, 1),
    make("recipe-app", "Shopping list from recipes", "turn the recipes I pick into one shopping list", "claude-sonnet-5-6", 8, 19, 10),
    make("photo-sorter", "Find duplicate photos", "find duplicate photos and show them side by side", "claude-opus-5-6", 16, 45, 8),
    make("garden-log", "Watering reminders", "remind me which plants need water today", "claude-haiku-5-5", 3, 5, 2),
    make("notes-cli", "Search notes by tag", "let me search my notes by tag", "claude-sonnet-5-6", 20, 28, 11),
  ];
  const rest = (d, state, activity, now, age) => { Object.assign(d.s, { state, activity, now, since: Date.now() - age, agents: [] }); };
  const finish = (d) => {
    d.s.steps.push({ id: `w${next++}`, kind: "write", label: "Done. It works, the tests pass, and here is what changed.", start: Date.now(), end: Date.now() });
    rest(d, "idle", "idle", "Waiting for your next message", 0);
    d.left = 14 + Math.random() * 8;
  };
  finish(all[6]);
  rest(all[5], "needs", "wait", "permission prompt", 21000); all[5].left = 9;
  for (const [i, project] of ["budget-sheet", "band-website", "quiz-night", "old-blog", "map-tiles"].entries()) {
    const d = make(project, "Paused for now", "pick this up again next week", "claude-sonnet-5-6", 1, 12, 0);
    rest(d, "idle", "idle", "Waiting for your next message", (i + 2) * 86400000);
    d.left = Infinity;
    all.push(d);
  }

  function advance(d) {
    const s = d.s, now = Date.now(), last = s.steps.at(-1);
    if (last && !last.end) { last.end = now; s.done++; s.context += 1900; }
    if (s.state === "needs") { s.state = "working"; s.since = now; }
    else if (s.state === "idle") { // a new prompt
      Object.assign(s, { state: "working", since: now, promptAt: now, done: 0, context: 21000 });
      s.steps = [{ id: `p${next++}`, kind: "prompt", label: s.prompt, start: now, end: now }];
      d.flow = 0;
    } else if (s.done > 14 && Math.random() < 0.05) return finish(d);
    else if (Math.random() < 0.05) { rest(d, "needs", "wait", pick(["permission prompt", "input needed"]), 0); d.left = 9 + Math.random() * 5; return; }
    const kind = FLOW[d.flow++ % FLOW.length];
    s.activity = kind;
    s.now = pick(DO[kind]);
    s.agents = kind === "agents" ? HELPERS.slice(0, 2 + Math.round(Math.random())) : [];
    d.left = kind === "agents" ? 9 : 3 + Math.random() * 4;
    if (kind !== "think") s.steps = [...s.steps.slice(-20), { id: `t${next++}`, kind, label: s.now, start: now }];
  }

  const source = {};
  const send = () => source.onmessage({ data: JSON.stringify(all.map((d) => d.s)) });
  setTimeout(() => { source.onopen(); send(); }, 0);
  setInterval(() => {
    if (document.hidden) return;
    let changed = false;
    for (const d of all) if ((d.left -= 0.5) <= 0) { advance(d); changed = true; }
    if (changed) send();
  }, 500);
  return source;
}
