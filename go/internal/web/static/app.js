"use strict";

const $ = (id) => document.getElementById(id);
let state = null;
let current = null; // id of the event shown
let page = "event";
let selected = new Set();
let lastPicked = null;
let shown = []; // assets of the visible page, in order
let position = 0; // photo in the viewer
let polling = false;
let listing = null; // folder shown in the chooser
let recent = []; // folders used before
let over = false; // the user has quit
const noCover = new Set(); // photos without a preview, not asked for again
let copied = null; // progress of the last copy

function el(tag, props = {}, ...children) {
  const e = Object.assign(document.createElement(tag), props);
  e.append(...children);
  return e;
}

async function call(name, body) {
  const options = body ? { method: "POST", headers: { "X-Fotosort": state?.session ?? "1" }, body: JSON.stringify(body) } : {};
  let r;
  try {
    r = await fetch("/api/" + name, options);
  } catch {
    throw new Error(t("fotosort is not running any more. Start it again and use the new address."));
  }
  if (!r.ok) throw new Error((await r.text()).trim());
  return r.json();
}

let errorTimer;
function fail(err) {
  $("error").textContent = message(err.message);
  $("error").hidden = false;
  clearTimeout(errorTimer);
  errorTimer = setTimeout(() => { $("error").hidden = true; }, 7000);
}

const run = (f) => (...args) => Promise.resolve(f(...args)).catch(fail);

let changing = false;
async function change(name, body) {
  if (changing) throw new Error(t("Please wait for the last change."));
  changing = true;
  try {
    state = await call(name, body);
  } finally {
    changing = false;
  }
  selected.clear();
  lastPicked = null;
}

const midnight = (iso) => new Date(iso.slice(0, 10) + "T00:00:00Z");
const dayFormats = Object.fromEntries(["de", "en"].map((l) => [l, new Intl.DateTimeFormat(locales[l], { weekday: "short", day: "numeric", month: "short", year: "numeric", timeZone: "UTC" })]));
const day = (iso) => dayFormats[language].format(midnight(iso));
const range = (e) => (e.first === e.last ? day(e.first) : dayFormats[language].formatRange(midnight(e.first), midnight(e.last)));
const size = (n) => (n >= 1e9 ? `${number(n / 1e9, 1)} GB` : `${number(n / 1e6)} MB`);
const index = () => state.events.findIndex((e) => e.id === current);

function show() {
  if (over) return;
  $("side").hidden = $("other-folder").hidden = false;
  for (const id of ["choose", "reading", "bye"]) $(id).hidden = true;
  if (page === "event" && index() < 0) {
    const first = state.events.find((e) => e.status === "open");
    if (first) current = first.id;
    else page = "finish";
  }
  for (const id of ["event", "undated", "finish"]) $(id).hidden = page !== id;
  drawList();
  if (page === "event") drawEvent();
  if (page === "undated") drawUndated();
  if (page === "finish") run(drawFinish)();
  drawSelection();
}

function open(id) {
  current = id;
  page = "event";
  selected.clear();
  lastPicked = null;
  show();
  document.querySelector("main").scrollTop = 0;
  $("name").focus({ preventScroll: true });
}

function goTo(name) {
  page = name;
  selected.clear();
  lastPicked = null;
  show();
  document.querySelector("main").scrollTop = 0;
}

function drawList() {
  const done = state.events.filter((e) => e.status !== "open").length;
  $("progress").textContent = t("{n} of {events} done", { n: number(done), events: count(state.events.length, "event") });
  $("bar").value = state.events.length ? done / state.events.length : 1;
  $("to-undated").textContent = t("Without date ({n})", { n: number(state.undated.length) });
  $("to-undated").disabled = state.undated.length === 0;
  const items = [];
  let year = "";
  for (const e of state.events) {
    if ($("only-open").checked && e.status !== "open" && e.id !== current) continue;
    if (e.first.slice(0, 4) !== year) {
      year = e.first.slice(0, 4);
      items.push(el("h3", { textContent: year }));
    }
    const title = { open: t("No name yet"), skipped: t("Skipped"), named: e.name }[e.status];
    const first = e.assets[0];
    const cover = el("span", { className: "cover" });
    if (!noCover.has(first.id)) {
      const img = el("img", { src: `/api/thumb/${first.id}`, loading: "lazy", alt: "" });
      img.onerror = () => { noCover.add(first.id); img.remove(); };
      cover.append(img);
    }
    const b = el("button", { className: e.status, onclick: () => open(e.id) },
      cover,
      el("span", {}, el("b", { textContent: title }), el("small", { textContent: `${range(e)} · ${number(e.assets.length)}` })));
    if (e.id === current && page === "event") {
      b.classList.add("current");
      b.setAttribute("aria-current", "true");
    }
    items.push(b);
  }
  const top = $("list").scrollTop;
  $("list").replaceChildren(...items);
  $("list").scrollTop = top;
  document.querySelector("nav .current")?.scrollIntoView({ block: "nearest" });
}

function figure(a, caption, onCut) {
  const img = el("img", { src: `/api/thumb/${a.id}`, loading: "lazy", alt: a.name });
  const shot = el("button", { className: "shot", type: "button", title: a.name, onclick: () => view(shown.indexOf(a)) }, img);
  const label = a.name.split(".").pop().toUpperCase();
  img.onerror = () => {
    if (!a.video) return shot.replaceChildren(label);
    // Without a preview image, the browser may be able to show the first frame.
    const clip = el("video", { src: `/api/file/${a.id}#t=0.1`, preload: "metadata", muted: true });
    clip.onerror = () => shot.replaceChildren(label);
    shot.replaceChildren(clip);
  };
  const box = el("input", { type: "checkbox", checked: selected.has(a.id) });
  box.setAttribute("aria-label", t("Select {name}", { name: a.name }));
  box.onclick = (ev) => pick(a, box.checked, ev.shiftKey);
  const text = el("figcaption", {}, el("span", { textContent: caption, title: a.name }));
  if (onCut) text.append(el("button", { className: "cut", textContent: t("Split here"), title: t("Start a new event with this photo"), onclick: onCut }));
  const f = el("figure", {}, shot, box, text);
  f.dataset.id = a.id;
  f.classList.toggle("selected", selected.has(a.id));
  if (a.video) f.append(el("span", { className: "kind", textContent: t("Video") }));
  else if (a.files > 1) f.append(el("span", { className: "kind", textContent: count(a.files, "file") }));
  return f;
}

function pick(a, on, wholeRange) {
  let from = shown.indexOf(a);
  let to = from;
  if (wholeRange && lastPicked) {
    const i = shown.indexOf(lastPicked);
    if (i >= 0) [from, to] = [Math.min(i, from), Math.max(i, from)];
  }
  for (const x of shown.slice(from, to + 1)) {
    if (on) selected.add(x.id);
    else selected.delete(x.id);
  }
  lastPicked = a;
  for (const f of document.querySelectorAll("section:not([hidden]) figure")) {
    f.classList.toggle("selected", selected.has(f.dataset.id));
    f.querySelector("input").checked = selected.has(f.dataset.id);
  }
  drawSelection();
}

function drawSelection() {
  $("selection").hidden = selected.size === 0;
  $("selected").textContent = t("{n} selected", { n: number(selected.size) });
  $("shift").hidden = page !== "event";
  $("file-date").hidden = page !== "undated";
}

function drawEvent() {
  const i = index();
  const e = state.events[i];
  shown = e.assets;
  $("title").textContent = range(e);
  const located = e.assets.find((a) => a.gps);
  $("info").replaceChildren(t("{items} · event {i} of {n}", { items: count(e.assets.length, "item"), i: number(i + 1), n: number(state.events.length) }));
  if (located) {
    const at = `${located.lat.toFixed(5)}`;
    const on = `${located.lon.toFixed(5)}`;
    $("info").append(" · ", el("a", {
      href: `https://www.openstreetmap.org/?mlat=${at}&mlon=${on}#map=13/${at}/${on}`,
      target: "_blank", rel: "noreferrer", textContent: t("Show place on OpenStreetMap"),
      title: t("Sends this position to openstreetmap.org"),
    }));
  }
  $("name").value = e.name;
  $("known").replaceChildren(...[...new Set(state.events.map((x) => x.name).filter(Boolean))].map((n) => el("option", { value: n })));
  for (const [id, word, other] of [["merge-prev", t("Merge with previous"), state.events[i - 1]], ["merge-next", t("Merge with next"), state.events[i + 1]]]) {
    $(id).disabled = !other;
    $(id).textContent = word + (other ? ` (${other.name || range(other)})` : "");
  }
  $("split-days").disabled = e.first === e.last;
  $("reopen").hidden = e.status === "open";

  const days = Map.groupBy(e.assets, (a) => a.time.slice(0, 10));
  $("photos").replaceChildren(...[...days].map(([d, assets]) => {
    const split = (a) => run(async () => { await change("split", { id: e.id, asset: a.id }); show(); });
    const title = el("h3", {}, `${day(d)} · ${number(assets.length)}`);
    if (d !== e.first) title.append(el("button", { className: "small", textContent: t("New event from this day"), onclick: split(assets[0]) }));
    const grid = el("div", { className: "grid" }, ...assets.map((a) =>
      figure(a, a.clock ? a.time.slice(11, 16) : t("time unknown"), a === e.assets[0] ? null : split(a))));
    return el("div", { className: "day" }, title, grid);
  }));
}

function drawUndated() {
  shown = state.undated;
  $("undated-photos").replaceChildren(...shown.map((a) => figure(a, a.scan ? t("Scanned {date}", { date: day(a.hint) }) : t("File date {date}", { date: day(a.hint) }))));
}

function drawReport() {
  const block = (title, lines) => lines.length ? [el("details", {}, el("summary", { textContent: `${title} (${number(lines.length)})` }),
    el("ul", {}, ...lines.map((t) => el("li", { textContent: t }))))] : [];
  const folders = [...new Set(state.events.map((e) => e.folder).filter(Boolean))];
  $("report").replaceChildren(
    ...block(t("Folders"), folders),
    ...block(t("Identical duplicates, not copied"), Object.entries(state.duplicates).map(([a, b]) => `${a} = ${b}`)),
    ...block(t("Other files, not copied"), state.ignored),
    ...block(t("Problems"), state.problems.map(message)));
}

// sameSession notices that another tab has opened another folder.
function sameSession(answer) {
  if (answer.session !== state.session) throw new Error("Another folder was opened. Please reload this page.");
}

async function drawFinish() {
  $("copy").disabled = true;
  $("summary").replaceChildren();
  drawReport();
  const openCount = state.events.filter((e) => e.status === "open").length;
  $("small").hidden = openCount === 0;
  $("target").textContent = t("Destination: {path}", { path: state.destination });
  drawCopy();
  const status = await call("copy");
  sameSession(status);
  if (status.running) return follow();
  const p = await call("plan");
  if (over) return;
  sameSession(p);
  if (p.changed) { // events took over the names of renamed folders
    const fresh = await call("state");
    sameSession(fresh);
    state = fresh;
    drawList();
    drawReport();
  }
  const facts = [[t("To copy"), p.copies ? `${number(p.copies)} · ${size(p.bytes)}` : "0"]];
  if (p.moves) facts.push([t("To move because of changed names"), number(p.moves)]);
  if (p.renames) facts.push([t("Folders to rename"), number(p.renames)]);
  if (p.done) facts.push([t("Already in place"), number(p.done)]);
  if (openCount) facts.push([t("Open events, left out for now"), number(openCount)]);
  $("summary").replaceChildren(...facts.map(([what, n]) => el("div", {}, el("dt", { textContent: what }), el("dd", { textContent: n }))));
  $("copy").disabled = p.copies + p.moves + p.renames === 0;
}

function drawCopy() {
  const s = copied;
  $("copy-bar").hidden = !s?.running;
  if (!s?.running && !s?.ended) return $("copy-info").replaceChildren();
  $("copy-bar").value = s.size ? s.bytes / s.size : s.done / Math.max(1, s.total);
  if (s.running) {
    $("copy-info").textContent = t("{n} of {files}, {bytes} of {size}", { n: number(s.done), files: count(s.total, "file"), bytes: size(s.bytes), size: size(s.size) });
    return;
  }
  const ok = count(s.done - s.errors.length, "file");
  $("copy-info").replaceChildren(s.errors.length
    ? t("{n} done, {failed} failed:", { n: ok, failed: number(s.errors.length) })
    : t("Done. {files} copied and verified or moved.", { files: ok }));
  if (s.errors.length) $("copy-info").append(el("ul", {}, ...s.errors.map((e) => el("li", { textContent: message(e) }))));
}

async function follow() {
  if (polling) return;
  polling = true;
  try {
    $("copy").disabled = true;
    for (;;) {
      const s = await call("copy");
      if (over) return;
      sameSession(s);
      copied = s;
      drawCopy();
      if (!copied.running) break;
      await new Promise((r) => setTimeout(r, 500));
    }
  } finally {
    polling = false;
  }
  if (page === "finish") await drawFinish();
}

// view shows one photo large, or plays a video.
function view(i) {
  position = Math.max(0, Math.min(shown.length - 1, i));
  const a = shown[position];
  const original = el("a", { href: `/api/file/${a.id}`, textContent: t("This browser cannot show the file. Open original"), target: "_blank" });
  const media = a.video
    ? el("video", { src: `/api/file/${a.id}`, controls: true, autoplay: true })
    : el("img", { src: `/api/thumb/${a.id}?large`, alt: a.name });
  media.onerror = () => $("stage").replaceChildren(original);
  $("stage").replaceChildren(media);
  $("caption").textContent = `${a.name} · ${a.time ? a.time.replace("T", " ") : t("no date")} · ${position + 1} / ${shown.length}`;
  $("prev").disabled = position === 0;
  $("next").disabled = position === shown.length - 1;
  if (!$("viewer").open) $("viewer").showModal();
}

const saveEvent = run(async (status, name) => {
  const id = current;
  await change("event", { id, name, status });
  const i = index();
  const next = state.events.slice(i + 1).find((e) => e.status === "open") ?? state.events.find((e) => e.status === "open");
  if (next) open(next.id);
  else goTo(state.undated.length ? "undated" : "finish");
});

const merge = (step) => run(async () => {
  const other = state.events[index() + step];
  await change("merge", { id: current, other: other.id });
  show();
});

const setDate = (date) => run(async () => {
  await change("date", { assets: [...selected], date });
  if (page === "undated" && !state.undated.length) page = "event";
  show();
});

$("name-form").onsubmit = (ev) => { ev.preventDefault(); saveEvent("named", $("name").value); };
$("skip").onclick = () => saveEvent("skipped", "");
$("reopen").onclick = run(async () => {
  await change("event", { id: current, name: $("name").value, status: "open" });
  show();
});
$("merge-prev").onclick = merge(-1);
$("merge-next").onclick = merge(1);
$("split-days").onclick = run(async () => { await change("splitdays", { id: current }); show(); });
$("only-open").onchange = () => drawList();
$("to-undated").onclick = () => goTo("undated");
$("to-finish").onclick = () => goTo("finish");
$("skip-small").onclick = run(async () => {
  await change("skipsmall", { max: Number($("small-max").value) });
  show();
});
$("copy").onclick = run(async () => { await call("copy", {}); await follow(); });
$("set-date").onclick = () => ($("date").value ? setDate($("date").value)() : $("date").focus());
$("file-date").onclick = () => setDate("")();
$("clear").onclick = () => { selected.clear(); lastPicked = null; show(); };
$("prev").onclick = () => view(position - 1);
$("next").onclick = () => view(position + 1);
$("close").onclick = () => $("viewer").close();
$("viewer").onclose = () => $("stage").replaceChildren();
$("viewer").onkeydown = (ev) => {
  if (ev.target.tagName === "VIDEO") return;
  if (ev.key === "ArrowLeft") view(position - 1);
  if (ev.key === "ArrowRight") view(position + 1);
};

$("set-shift").onclick = run(async () => {
  const hours = Number($("hours").value);
  if (!hours) return $("hours").focus();
  await change("shift", { assets: [...selected], minutes: Math.round(hours * 60) });
  $("hours").value = "";
  show();
});

function only(id) {
  if (over && id !== "bye") return; // a late answer
  $("side").hidden = $("other-folder").hidden = true;
  $("quit").hidden = id === "bye";
  $("selection").hidden = true;
  for (const s of document.querySelectorAll("main > section")) s.hidden = s.id !== id;
}

function drawRecent() {
  $("recent").replaceChildren(...recent.map((r) => el("button", {
    className: "primary", textContent: t("Continue with {path}", { path: r.source }), title: t("Copies to {path}", { path: r.destination }),
    onclick: run(() => openFolder(r.source, r.destination)),
  })));
}

function drawFolders() {
  const l = listing;
  const join = (name) => l.path + (/[\\/]$/.test(l.path) ? "" : l.path.includes("\\") ? "\\" : "/") + name;
  const go = (text, to) => el("button", { type: "button", textContent: text, title: to, onclick: run(() => browse(to)) });
  drawRecent();
  $("places").replaceChildren(...l.places.map((p) => go(p.split(/[\\/]/).filter(Boolean).pop() ?? p, p)));
  for (const b of $("places").children) b.className = "small";
  $("folders").replaceChildren(...(l.parent ? [go("↑ " + t("Up"), l.parent)] : []), ...l.folders.map((f) => go(f, join(f))));
  $("chosen").textContent = t("{path}: {media} and {folders} directly in this folder",
    { path: l.path, media: count(l.media, "photo or video file"), folders: count(l.folders.length, "subfolder") });
}

async function browse(path) {
  listing = await call("folders?path=" + encodeURIComponent(path));
  $("path").value = listing.path;
  $("destination").value = listing.destination;
  drawFolders();
}

async function choose(folders) {
  recent = folders;
  only("choose");
  drawRecent(); // even if the home folder cannot be read
  await browse("");
}

async function openFolder(source, destination) {
  await call("open", { source, destination });
  current = copied = null;
  page = "event";
  selected.clear();
  lastPicked = null;
  await start();
}

// start shows the page that fits the state of the program.
async function start() {
  for (;;) {
    if (over) return;
    const s = await call("status");
    if (over) return;
    if (s.ready) break;
    if (!s.opening.running) {
      await choose(s.recent);
      if (s.opening.error) throw new Error(s.opening.error);
      return;
    }
    only("reading");
    $("reading-bar").max = Math.max(1, s.opening.total);
    $("reading-bar").value = s.opening.done;
    $("reading-info").textContent = s.opening.total ? `${number(s.opening.done)} / ${count(s.opening.total, "file")}` : t("Looking for files");
    await new Promise((r) => setTimeout(r, 300));
  }
  const s = await call("state");
  if (over) return;
  state = s;
  show();
  $("name").focus({ preventScroll: true });
}

$("path-form").onsubmit = (ev) => { ev.preventDefault(); run(() => browse($("path").value))(); };
$("open-form").onsubmit = (ev) => { ev.preventDefault(); run(() => openFolder($("path").value, $("destination").value))(); };
$("other-folder").onclick = run(async () => choose((await call("status")).recent));
$("quit").onclick = run(async () => {
  over = true;
  try {
    await call("quit", {});
  } catch (err) {
    over = false;
    throw err;
  }
  ended();
});
let languageChosen = false;
function changeLanguage(l) {
  setLanguage(l);
  if (!$("side").hidden) {
    const typed = $("name").value;
    show();
    $("name").value = typed;
  } else if (listing && !$("choose").hidden) {
    drawFolders();
  }
}
for (const b of document.querySelectorAll("#languages button")) b.onclick = run(async () => {
  languageChosen = true;
  changeLanguage(b.lang);
  if (!over) await call("language", b.lang); // for the next start and the command line
});
$("help-open").onclick = () => $("help").showModal();
$("help-close").onclick = () => $("help").close();
$("help").onclick = (ev) => { if (ev.target === $("help")) $("help").close(); };
translatePage();

// An open stream tells the program that the page is open. Browsers allow only
// six connections, so one tab holds the stream for all of them.
let alive;
let release; // lets the next tab open the stream
function ended() {
  over = true;
  alive?.close();
  release?.();
  for (const d of document.querySelectorAll("dialog")) d.close();
  only("bye");
}
async function stillThere() {
  for (let i = 0; i < 3; i++) {
    try {
      return (await fetch("/api/status")).ok;
    } catch {
      await new Promise((done) => setTimeout(done, 1000));
    }
  }
  return false;
}
function openStream() {
  if (over) return;
  alive = new EventSource("/api/alive");
  alive.onerror = async () => { // ended in another tab or in the terminal?
    if (over) return;
    if (!await stillThere()) ended();
    else if (alive.readyState === EventSource.CLOSED) setTimeout(openStream, 3000);
  };
}
function keepAlive() {
  if (over) return undefined;
  openStream();
  return new Promise((done) => { release = done; });
}
if (navigator.locks) navigator.locks.request("fotosort-alive", keepAlive).catch(keepAlive);
else keepAlive();
run(async () => {
  const saved = await call("language");
  if (!languageChosen) setLanguage(saved);
  await start();
})();
