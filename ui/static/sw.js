// Boldly's service worker: Boldly away from home. The server puts BOLDLY before this:
// { version, assets, waits }: a version that changes with every file below, the frame's
// files (CSS, JS, icons, the skin), and the presses that may wait (list changes that say
// what they change, as it was read).
//
// - The frame's files come from this worker's own copy, kept per version.
// - A page or an answer comes from Boldly while it answers; its last copy is kept, and shown,
//   marked "as of" when it was kept, when Boldly can't be reached.
// - A list change made while Boldly can't be reached is kept here and sent, in order, once
//   it answers again; one that no longer fits what the page holds is refused by Boldly as any
//   late write is, and said so.
// - Other presses are refused while Boldly can't be reached.
// - What is kept is one person's: it is all forgotten when someone else's page comes back
//   (the X-Boldly-Who header), or an account is linked or unlinked.
// - Nothing but Boldly's own pages is kept: images and streams are left to the browser.
const SHELL = "boldly-shell-" + BOLDLY.version;
const PAGES = "boldly-pages"; // whole pages, by address
const PARTS = "boldly-parts"; // htmx answers, by address
const META = "boldly-meta";
const AWAY_CODES = [502, 503, 504]; // tailscale serve answers these when Boldly itself is down
const PATIENCE = 8000; // how long a page may take before the kept copy is shown instead
const PATIENCE_AWAY = 3000; // the same, once Boldly has been seen away

let away = false;

self.addEventListener("install", e => {
  e.waitUntil(caches.open(SHELL).then(c => c.addAll(BOLDLY.assets.map(a => new Request(a, { cache: "reload" })))).then(() => self.skipWaiting()));
});

self.addEventListener("activate", e => {
  e.waitUntil(caches.keys()
    // A new version forgets the pages the old one kept: their frame (the stations, the
    // presses) is the old one's, and would be shown, stale, while a page is slow.
    // Caches from before the rename (helm-*) go too.
    .then(keys => Promise.all(keys.filter(k => k.startsWith("helm-") || (k.startsWith("boldly-shell-") ? k !== SHELL : k === PAGES || k === PARTS)).map(k => caches.delete(k))))
    .then(() => self.clients.claim()));
});

self.addEventListener("fetch", e => {
  const req = e.request;
  const url = new URL(req.url);
  if (url.origin !== location.origin) return; // images and streams elsewhere: the browser's
  const p = url.pathname;
  if (req.method === "GET") {
    if (p.startsWith("/static/") || p.startsWith("/skin/")) return e.respondWith(shell(req));
    if (p === "/sw.js" || p === "/events") return;
    if (req.mode === "navigate" || req.headers.get("HX-Request") === "true") return e.respondWith(page(req, e));
    return;
  }
  if (p === "/played") return; // a player's report goes straight out, even as its page goes
  if (req.method === "POST" && req.headers.get("HX-Request") === "true") {
    const verb = p.startsWith("/act/") ? decodeURIComponent(p.slice(5)) : "";
    if (BOLDLY.waits.includes(verb)) return e.respondWith(keepOrSend(req, e));
    return e.respondWith(sendOrRefuse(req, e, p.startsWith("/accounts/")));
  }
});

self.addEventListener("message", e => {
  const m = e.data || {};
  if (m.type === "boldly-send") e.waitUntil(send());
  if (m.type === "boldly-waiting") e.waitUntil(waiting().then(w => e.source && e.source.postMessage({ type: "boldly-waiting", waiting: w.map(describe) })));
});

// shell is a frame file: this version's copy, or Boldly's. A page from a newer Boldly asks for
// its own version (?v=): that comes from Boldly, so a new page never wears an old frame.
async function shell (req) {
  const v = new URL(req.url).searchParams.get("v");
  if (v && v !== BOLDLY.version) return fetch(req);
  const kept = await caches.match(req, { cacheName: SHELL, ignoreSearch: true });
  return kept || fetch(req);
}

// reach fetches from Boldly; it fails when Boldly doesn't answer, or tailscale answers for it
// that it is down.
function reach (req) {
  return fetch(req).then(r => {
    if (AWAY_CODES.includes(r.status)) throw new Error("Boldly is down: " + r.status);
    return r;
  });
}

const slow = ms => new Promise((_, no) => setTimeout(() => no(new Error("slow")), ms));

// page is a page or an htmx answer from Boldly, kept; or, when Boldly can't be reached, the
// copy last kept, marked with when.
async function page (req, e) {
  const cache = req.mode === "navigate" ? PAGES : PARTS;
  const answer = reach(req);
  e.waitUntil(answer.then(r => back(r, req, cache)).catch(() => { away = true; }));
  try {
    return (await Promise.race([answer, slow(away ? PATIENCE_AWAY : PATIENCE)])).clone();
  } catch (err) {
    const kept = await caches.match(req, { cacheName: cache });
    if (kept) return marked(kept, req.mode === "navigate");
    if (String(err.message) === "slow") return answer.then(r => r.clone(), () => nowhere(req));
    return nowhere(req);
  }
}

// back is Boldly answering again: what it sent is kept, and what waits is sent.
async function back (r, req, cache) {
  away = false;
  await whoseNow(r.headers.get("X-Boldly-Who"));
  const type = r.headers.get("Content-Type") || "";
  if (r.ok && type.startsWith("text/html") && !r.headers.get("HX-Redirect")) {
    const h = new Headers(r.headers);
    h.set("X-Boldly-Kept", new Date().toISOString());
    const body = await r.clone().arrayBuffer();
    await (await caches.open(cache)).put(req, new Response(body, { status: r.status, headers: h }));
  }
  send();
}

// marked is a kept copy as shown while Boldly can't be reached: a whole page carries when it
// was kept on its root element, an answer in a header.
async function marked (kept, whole) {
  const at = kept.headers.get("X-Boldly-Kept") || "";
  const h = new Headers(kept.headers);
  h.set("X-Boldly-Away", at);
  if (!whole) return new Response(await kept.arrayBuffer(), { status: 200, headers: h });
  const html = (await kept.text()).replace(/<html\b/, '<html data-away="' + at + '"');
  return new Response(html, { status: 200, headers: h });
}

// nowhere is what shows when Boldly can't be reached and nothing was kept.
function nowhere (req) {
  if (req.mode !== "navigate") return quiet("boldly-away");
  const html = '<!doctype html><html lang="en" data-away=""><head><meta charset="utf-8">' +
    '<meta name="viewport" content="width=device-width, initial-scale=1"><title>Boldly</title>' +
    '<link rel="stylesheet" href="/static/boldly.css"><link rel="stylesheet" href="/skin/' + BOLDLY.theme + '/skin.css"></head>' +
    '<body class="boldly away-page"><main id="bay"><div class="empty"><h1 class="bay-title">Boldly can’t be reached</h1>' +
    "<p>This page wasn’t opened here before, so there is no copy of it. Pages opened on this device show, as they were, while Boldly is away.</p>" +
    '<p><a class="press" href="/">Home</a></p></div></main></body></html>';
  return new Response(html, { status: 503, headers: { "Content-Type": "text/html; charset=utf-8" } });
}

// quiet is an htmx answer that changes nothing on the page and raises event there.
function quiet (event, detail) {
  return new Response("", { status: 200, headers: { "HX-Reswap": "none", "HX-Trigger": JSON.stringify({ [event]: detail || {} }) } });
}

// whoseNow forgets every kept page when they were someone else's.
async function whoseNow (who) {
  if (!who) return;
  const meta = await caches.open(META);
  const was = await meta.match("/who").then(r => r && r.text());
  if (was === who) return;
  if (was) await forget();
  await meta.put("/who", new Response(who));
}

async function forget () {
  await caches.delete(PAGES);
  await caches.delete(PARTS);
}

// sendOrRefuse sends a press that can't wait, or says it wasn't done.
async function sendOrRefuse (req, e, account) {
  try {
    const r = await reach(req);
    away = false;
    if (account) await forget(); // linking an account changes what someone may see
    else await whoseNow(r.headers.get("X-Boldly-Who"));
    e.waitUntil(send());
    return r;
  } catch {
    away = true;
    return quiet("boldly-refused");
  }
}

// keepOrSend sends a list change, or keeps it here to send later.
async function keepOrSend (req, e) {
  const rec = await record(req);
  if ((await waiting()).length === 0) {
    try {
      const r = await reach(req);
      away = false;
      await whoseNow(r.headers.get("X-Boldly-Who"));
      return r;
    } catch {
      away = true;
    }
  }
  const w = await waiting();
  if (rec.item && w.some(o => o.item === rec.item)) return quiet("boldly-refused", { why: "That item has a change waiting already; it can take another once Boldly is back." });
  await keep(rec);
  e.waitUntil(send());
  return quiet("boldly-kept", { what: describe(rec), waiting: w.length + 1 });
}

// record is what is kept of a press: enough to send it again as it was.
async function record (req) {
  const body = await req.clone().text();
  const form = new URLSearchParams(body);
  let item = "";
  try { item = JSON.parse(form.get("params") || "{}").id || ""; } catch {}
  const headers = {};
  for (const k of ["Content-Type", "HX-Request", "HX-Current-URL", "HX-Target", "HX-Trigger"]) {
    if (req.headers.get(k)) headers[k] = req.headers.get(k);
  }
  return { at: Date.now(), url: req.url, body, headers, item, label: form.get("label") || "", text: [...form].filter(([k]) => k.startsWith("ask.")).map(([, v]) => v).join(" "), back: form.get("back") || "/" };
}

function describe (rec) {
  return { label: rec.label, text: rec.text, back: rec.back };
}

// send sends what waits, in order, one at a time; it stops at the first Boldly doesn't take,
// and tells every page what was sent and what was refused.
let sending = null;
function send () {
  if (!sending) sending = sendAll().finally(() => { sending = null; });
  return sending;
}
async function sendAll () {
  let sent = 0;
  const refused = [];
  for (const rec of await waiting()) {
    let r;
    try {
      r = await reach(new Request(rec.url, { method: "POST", body: rec.body, headers: rec.headers, credentials: "same-origin" }));
    } catch {
      away = true;
      break;
    }
    away = false;
    await drop(rec.id);
    if (r.headers.get("X-Boldly-Problem") === "changed" || !r.ok) refused.push(describe(rec));
    else sent++;
  }
  if (sent || refused.length) {
    for (const c of await self.clients.matchAll({ type: "window" })) c.postMessage({ type: "boldly-sent", sent, refused });
  }
}

// The changes waiting, in IndexedDB.
function db () {
  return new Promise((ok, no) => {
    const o = indexedDB.open("boldly", 1);
    o.onupgradeneeded = () => o.result.createObjectStore("waiting", { keyPath: "id", autoIncrement: true });
    o.onsuccess = () => ok(o.result);
    o.onerror = () => no(o.error);
  });
}
async function tx (mode, f) {
  const d = await db();
  return new Promise((ok, no) => {
    const t = d.transaction("waiting", mode);
    const r = f(t.objectStore("waiting"));
    t.oncomplete = () => { d.close(); ok(r && r.result); };
    t.onerror = () => { d.close(); no(t.error); };
  });
}
const waiting = () => tx("readonly", s => s.getAll()).then(a => a || []);
const keep = rec => tx("readwrite", s => s.add(rec));
const drop = id => tx("readwrite", s => s.delete(id));
