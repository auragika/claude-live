"use strict";
const $ = (s, root = document) => root.querySelector(s);
const ASLEEP_AFTER = 60 * 60 * 1000;
const GROUPS = ["needs", "working", "idle", "asleep"];
const HUES = [190, 328, 215, 168, 272, 300, 245, 350, 230];
const hues = new Map(); // project -> hue
const cards = new Map(); // session id -> card element
let sessions = [];
let openId = null;

const el = (tag, cls, text) => {
  const n = document.createElement(tag);
  if (cls) n.className = cls;
  if (text != null) n.textContent = text;
  return n;
};
const setText = (n, t) => { if (n.textContent !== t) n.textContent = t; };
// A project keeps its colour. Two projects share one only when every colour is taken.
function hue(project) {
  if (!hues.has(project)) {
    const first = [...project].reduce((h, c) => (h * 31 + c.charCodeAt(0)) >>> 0, 7) % HUES.length;
    const order = HUES.map((_, i) => HUES[(first + i) % HUES.length]);
    const used = [...hues.values()];
    hues.set(project, order.find((h) => !used.includes(h)) ?? order[0]);
  }
  return hues.get(project);
}

function ago(ms) {
  const s = Math.max(0, Math.floor(ms / 1000));
  if (s < 60) return `${s}s`;
  if (s < 3600) return `${Math.floor(s / 60)}m ${s % 60}s`;
  if (s < 86400) return `${Math.floor(s / 3600)}h ${Math.floor((s % 3600) / 60)}m`;
  return `${Math.floor(s / 86400)}d`;
}
const groupOf = (s) => s.state === "idle" && Date.now() - s.since > ASLEEP_AFTER ? "asleep" : s.state;

// One robot at a desk. CSS shows the props that match data-act on the card.
const BOT = `
<svg class="scene" viewBox="0 0 240 132" aria-hidden="true">
  <ellipse class="shade" cx="120" cy="124" rx="104" ry="5"/>
  <g class="bot">
    <g class="head">
      <path class="stem" d="M76 30V18"/><circle class="bulb" cx="76" cy="15" r="4.5"/>
      <rect class="skin" x="46" y="30" width="60" height="44" rx="16"/>
      <rect class="face" x="53" y="38" width="46" height="28" rx="11"/>
      <g class="eyes"><rect x="63" y="46" width="7" height="11" rx="3.5"/><rect x="82" y="46" width="7" height="11" rx="3.5"/></g>
      <path class="lids" d="M62 52q4 4 8 0M82 52q4 4 8 0"/>
    </g>
    <rect class="skin" x="54" y="77" width="44" height="36" rx="13"/>
    <circle class="heart" cx="76" cy="92" r="4"/>
    <path class="arm arm-l" d="M57 86q-10 12 2 22"/>
    <path class="arm arm-r" d="M95 86q16 4 18 20"/>
    <path class="arm arm-up" d="M95 86q18-6 17-30"/>
  </g>
  <g class="p p-zzz"><text x="112" y="44">z</text><text x="122" y="32">z</text><text x="134" y="18">z</text></g>
  <g class="p p-think"><circle cx="112" cy="30" r="3"/><circle cx="121" cy="22" r="4.5"/><circle cx="134" cy="13" r="6.5"/></g>
  <g class="p p-say"><path d="M112 14h38a7 7 0 0 1 7 7v10a7 7 0 0 1-7 7h-30l-10 8 2-10a7 7 0 0 1-5-6v-9a7 7 0 0 1 5-7z"/><circle cx="122" cy="26" r="2.6"/><circle cx="132" cy="26" r="2.6"/><circle cx="142" cy="26" r="2.6"/></g>
  <g class="monitor">
    <path class="stand" d="M184 100v14M172 114h24"/>
    <rect class="bezel" x="142" y="48" width="84" height="54" rx="8"/>
    <svg x="147" y="53" width="74" height="44" viewBox="0 0 74 44">
      <rect class="glass" width="74" height="44" rx="4"/>
      <g class="p p-run"><path d="M6 8h30M6 16h46M6 24h22M6 32h52M6 40h34M6 48h30M6 56h46M6 64h22M6 72h52M6 80h34"/></g>
      <g class="p p-edit"><path style="--w:40" d="M8 9h40"/><path style="--w:54" d="M14 18h54"/><path style="--w:30" d="M14 27h30"/><path style="--w:44" d="M8 36h44"/></g>
      <g class="p p-read"><path d="M8 9h58M8 18h50M8 27h56M8 36h38"/><rect class="scan" x="4" y="4" width="66" height="10" rx="3"/></g>
      <g class="p p-search"><path d="M8 9h24M8 18h40M8 27h30M8 36h44"/><g class="lens"><circle cx="26" cy="18" r="9"/><path d="M33 25l7 7"/></g></g>
      <g class="p p-web"><circle cx="37" cy="22" r="15"/><path d="M22 22h30M37 7v30"/><ellipse class="spin" cx="37" cy="22" rx="8" ry="15"/></g>
      <g class="p p-tool"><rect x="12" y="15" width="14" height="14" rx="4"/><rect x="30" y="15" width="14" height="14" rx="4"/><rect x="48" y="15" width="14" height="14" rx="4"/></g>
      <g class="p p-alert"><path d="M37 10v15"/><circle cx="37" cy="33" r="1.6"/></g>
      <g class="p p-done"><path d="M26 23l8 8 15-18"/></g>
    </svg>
  </g>
  <g class="p p-agents"><g><rect x="110" y="102" width="16" height="14" rx="5"/><path d="M115 109h.1M121 109h.1"/></g><g><rect x="128" y="102" width="16" height="14" rx="5"/><path d="M133 109h.1M139 109h.1"/></g><g><rect x="146" y="102" width="16" height="14" rx="5"/><path d="M151 109h.1M157 109h.1"/></g></g>
  <path class="desk" d="M14 117h212"/>
</svg>`;

function makeCard(s) {
  const c = el("button", "desk-card");
  c.type = "button";
  c.dataset.id = s.id;
  c.style.setProperty("--h", hue(s.project));
  c.style.viewTransitionName = "s-" + s.id;
  c.innerHTML = BOT; // constant markup; all session text goes in through textContent
  const body = el("span", "body");
  const top = el("span", "top");
  top.append(el("span", "project"), el("span", "clock mono"));
  body.append(top, el("span", "name"), el("span", "now"), el("span", "ask"), el("span", "trail"));
  c.append(body);
  c.addEventListener("click", () => openDrawer(s.id));
  return c;
}

const STATE_WORD = { needs: "Needs you", working: "Working", idle: "Finished", asleep: "Asleep" };

function nowLine(s) {
  if (s.state === "needs") {
    const pending = s.steps.findLast((x) => !x.end);
    const what = s.now.charAt(0).toUpperCase() + s.now.slice(1);
    return pending ? `${what}: ${pending.label}` : what;
  }
  if (s.state === "idle") {
    const said = s.steps.findLast((x) => x.kind === "write");
    return said ? said.label : "Waiting for your first message";
  }
  return s.now;
}

function patchCard(c, s, group) {
  c.dataset.group = group;
  c.dataset.act = group === "asleep" ? "sleep" : s.agents.length ? "agents" : s.activity;
  // Asleep tiles are small, so show only the robot and not the desk around it.
  $(".scene", c).setAttribute("viewBox", group === "asleep" ? "34 4 112 116" : "0 0 240 132");
  setText($(".project", c), s.project);
  setText($(".name", c), s.name || s.project);
  setText($(".now", c), s.agents.length ? `${s.agents.length} subagent${s.agents.length > 1 ? "s" : ""}: ${s.agents.join(", ")}` : nowLine(s));
  setText($(".ask", c), s.prompt ? `You asked: ${s.prompt}` : "No message yet");
  const trail = $(".trail", c);
  const done = s.steps.filter((x) => x.end && x.kind !== "prompt" && x.kind !== "write").slice(-3).reverse();
  const key = done.map((x) => x.id).join();
  if (trail.dataset.key !== key) {
    const old = new Set((trail.dataset.key || "").split(","));
    trail.dataset.key = key;
    trail.replaceChildren(...done.map((x) => {
      const n = el("span", x.error ? "failed" : "", (x.error ? "Failed: " : "") + x.label);
      if (!old.has(x.id)) n.classList.add("fresh");
      return n;
    }));
  }
}

function layout() {
  for (const g of GROUPS) {
    const section = $(`[data-group="${g}"]`);
    const list = sessions.filter((s) => groupOf(s) === g);
    if (g !== "working") list.sort((a, b) => b.since - a.since);
    section.hidden = !list.length;
    setText($(".n", section), String(list.length));
    const floor = $(".floor", section);
    list.forEach((s, i) => {
      const c = cards.get(s.id);
      patchCard(c, s, g);
      if (floor.children[i] !== c) floor.insertBefore(c, floor.children[i] || null);
    });
  }
  const count = (g) => sessions.filter((s) => groupOf(s) === g).length;
  const needs = count("needs"), working = count("working");
  setText($("#headline"), !sessions.length ? "All quiet"
    : needs ? `${needs} session${needs > 1 ? "s need" : " needs"} you, ${working} working`
    : working ? `${working} of ${sessions.length} sessions working` : `${sessions.length} sessions open, none working`);
  document.title = needs ? `(${needs}) needs you · Claude Live` : working ? `${working} working · Claude Live` : "Claude Live";
  $("#empty").hidden = sessions.length > 0;
  town.update(sessions.map((s) => {
    const group = groupOf(s);
    return { id: s.id, project: s.project, name: s.name || s.project, hue: hue(s.project), group, now: `${STATE_WORD[group]}: ${s.agents.length ? s.agents.join(", ") : nowLine(s)}`,
      act: group === "working" && s.agents.length ? "agents" : s.activity, agents: s.agents.length, done: s.done };
  }));
  tick();
  if (openId) drawDrawer();
}

let lastPlaces = "";
function update() {
  const live = new Set(sessions.map((s) => s.id));
  const apply = () => {
    for (const [id, c] of cards) if (!live.has(id)) { c.remove(); cards.delete(id); }
    for (const s of sessions) if (!cards.has(s.id)) cards.set(s.id, makeCard(s));
    layout();
  };
  // Glide cards only when one changes group, appears or leaves.
  const places = sessions.map((s) => s.id + groupOf(s)).join();
  const moved = lastPlaces && places !== lastPlaces;
  lastPlaces = places;
  const still = document.documentElement.classList.contains("still");
  if (moved && !still && !document.hidden && !openId && document.startViewTransition) {
    const t = document.startViewTransition(apply);
    t.ready.catch(() => {}); // a newer update may skip the animation; the change still applies
    t.finished.catch(() => {});
  } else apply();
}

function tick() {
  const now = Date.now();
  for (const s of sessions) {
    const c = cards.get(s.id);
    if (c) setText($(".clock", c), ago(now - s.since) + (s.state === "idle" ? " ago" : ""));
  }
  if (openId) for (const n of document.querySelectorAll("#d-steps [data-running]")) setText(n, ago(now - n.dataset.running));
}

const town = createTown($("#town"), openDrawer);
const drawer = $("#drawer");
let drawn = "";
function openDrawer(id) {
  openId = id;
  drawn = "";
  drawDrawer();
  drawer.showModal();
  drawer.scrollTop = 0;
}
function drawDrawer() {
  const s = sessions.find((x) => x.id === openId);
  if (!s) return drawer.close();
  const key = JSON.stringify(s);
  if (key === drawn) return;
  drawn = key;
  drawer.style.setProperty("--h", hue(s.project));
  setText($("#d-project"), s.project);
  setText($("#d-name"), s.name || s.project);
  const facts = [
    ["Status", STATE_WORD[groupOf(s)] + (s.state === "idle" ? "" : `: ${nowLine(s)}`)],
    ["You asked", s.prompt || "No message yet"],
    ["Folder", s.dir],
    ["Model", s.model || "Not used yet"],
    ["Context", s.context ? `${Math.round(s.context / 1000)}k tokens` : "Empty"],
  ];
  if (s.agents.length) facts.push(["Subagents", s.agents.join(", ")]);
  $("#d-facts").replaceChildren(...facts.flatMap(([k, v]) => [el("dt", "", k), el("dd", "", v)]));
  $("#d-steps").replaceChildren(...s.steps.toReversed().map((x) => {
    const li = el("li", x.error ? "failed" : x.end ? "" : "running");
    const time = el("span", "mono when");
    if (x.end) {
      const took = x.end - x.start;
      time.textContent = new Date(x.start).toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" }) + (took >= 1000 ? ` · ${ago(took)}` : "");
    } else {
      time.dataset.running = x.start;
      time.textContent = ago(Date.now() - x.start);
    }
    const who = x.kind === "prompt" ? "You: " : x.kind === "write" && x.end ? "Claude: " : x.error ? "Failed: " : "";
    li.append(time, el("span", "what", who + x.label));
    if (x.detail && x.detail !== x.label) li.append(el("code", "", x.detail));
    return li;
  }));
}
drawer.addEventListener("close", () => {
  const c = cards.get(openId);
  openId = null;
  if (c) c.focus({ preventScroll: true });
});
drawer.addEventListener("click", (e) => { if (e.target === drawer) drawer.close(); });
$("#d-close").addEventListener("click", () => drawer.close());

$("#theme").addEventListener("click", () => {
  const next = document.documentElement.dataset.theme === "light" ? "dark" : "light";
  document.documentElement.dataset.theme = next;
  localStorage.setItem("claude_live_theme", next);
});

const calm = matchMedia("(prefers-reduced-motion: reduce)");
let paused = localStorage.getItem("claude_live_paused");
function setMotion() {
  const still = paused ? paused === "yes" : calm.matches;
  document.documentElement.classList.toggle("still", still);
  setText($("#motion"), still ? "Play motion" : "Pause motion");
  town.setStill(still);
}
$("#motion").addEventListener("click", () => {
  paused = document.documentElement.classList.contains("still") ? "no" : "yes";
  localStorage.setItem("claude_live_paused", paused);
  setMotion();
});
calm.addEventListener("change", setMotion);
setMotion();

function setLink(ok) {
  const n = $("#link");
  n.className = "pill " + (ok ? "pill-accent live" : "pill-bad");
  setText(n, ok ? "Live" : "Disconnected");
  $("#lost").hidden = ok;
}
// The website version (site/) supplies made-up sessions instead of the local server.
const source = typeof demoSource === "function" ? demoSource() : new EventSource("events");
source.onopen = () => setLink(true);
source.onerror = () => setLink(false);
source.onmessage = (e) => { sessions = JSON.parse(e.data); update(); };

setInterval(() => {
  const places = sessions.map((s) => s.id + groupOf(s)).join();
  if (places !== lastPlaces) update(); else tick();
}, 1000);
