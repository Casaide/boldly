// Press feedback, skin-independent: the pressed control is marked busy at once, the bay dims
// under a loader bar, "Still loading…" shows after 8 s, and a failed press leaves a readable
// error card in the bay instead of nothing.
(function () {
  var slowTimer = null;
  function loader() { return document.getElementById("loader"); }
  // card says why a press did nothing, at the top of the bay; calm, for what is fine.
  function card(title, detail, calm) {
    var bay = document.getElementById("bay");
    if (!bay) return;
    var old = document.getElementById("press-error");
    if (old) old.remove();
    var el = document.createElement("div");
    el.id = "press-error";
    el.className = calm ? "press-error calm" : "error press-error";
    el.setAttribute("role", calm ? "status" : "alert");
    var b = document.createElement("b");
    b.textContent = title;
    el.appendChild(b);
    if (detail) {
      var p = document.createElement("span");
      p.className = "sub";
      p.textContent = " " + detail;
      el.appendChild(p);
    }
    bay.prepend(el);
  }
  var pending = []; // presses on their way
  document.addEventListener("htmx:beforeRequest", function (e) {
    if (e.detail.elt.closest && e.detail.elt.closest("#top, .reading")) return; // the SSE strip, a bank reading
    if (e.detail.xhr) pending.push(e.detail.xhr);
    e.detail.elt.setAttribute("aria-busy", "true");
    document.body.classList.add("busy");
    var l = loader();
    if (l) {
      l.classList.remove("slow");
      clearTimeout(slowTimer);
      slowTimer = setTimeout(function () { if (l.classList.contains("htmx-request")) l.classList.add("slow"); }, 8000);
    }
    var old = document.getElementById("press-error");
    if (old) old.remove();
  });
  // Every way a press can end clears the loader: done, failed, timed out, cancelled, or the
  // page put back from history or woken from the background.
  function done(e) {
    if (e && e.detail && e.detail.elt && e.detail.elt.removeAttribute) e.detail.elt.removeAttribute("aria-busy");
    var x = e && e.detail && e.detail.xhr;
    if (x && pending.indexOf(x) >= 0) pending.splice(pending.indexOf(x), 1);
    if (e && e.type !== "pageshow" && e.type !== "htmx:historyRestore" && pending.length) return; // another is still on its way
    pending = [];
    document.body.classList.remove("busy");
    clearTimeout(slowTimer);
    var l = loader();
    if (l) l.classList.remove("slow", "htmx-request");
  }
  ["htmx:afterRequest", "htmx:sendError", "htmx:timeout", "htmx:sendAbort", "htmx:historyRestore", "htmx:afterSettle"].forEach(function (ev) {
    document.addEventListener(ev, done);
  });
  window.addEventListener("pageshow", function () { done({ type: "pageshow" }); });
  // A press the phone froze in the background ends (htmx-config timeout) as a failure, not
  // as a loader for ever.
  document.addEventListener("htmx:timeout", function () { card("Boldly didn't answer in time.", "Press again to retry."); });
  document.addEventListener("htmx:responseError", function (e) {
    var x = e.detail.xhr;
    var text = (x.responseText || "").replace(/<[^>]*>/g, " ").replace(/\s+/g, " ").trim().slice(0, 200);
    card("That didn't work (" + x.status + ").", text);
  });
  document.addEventListener("htmx:sendError", function () {
    card("Boldly can't be reached.", "Check the connection and press again.");
  });
  document.addEventListener("htmx:timeout", function () {
    card("That took too long.", "Press again to retry.");
  });
  window.boldlyCard = card;
})();

// Expand: #grow toggles the bay full screen; body keeps the class across presses.
document.addEventListener("click", function (e) {
  var b = e.target.closest("#grow");
  if (!b) return;
  var on = document.body.classList.toggle("expanded");
  growShown();
});
// Undo in the composer: every press there is an address, so one back is one press undone.
// Without script it is a link to Routines.
document.addEventListener("click", function (e) {
  var a = e.target.closest("[data-history-back]");
  if (!a || history.length < 2) return;
  e.preventDefault();
  history.back();
});
// Hold a key in the composer (or Shift+Enter on it): its group's ring opens over the keys.
// A tap still does what the key shows.
(function () {
  var timer = null, held = false, x = 0, y = 0;
  function open(el) {
    held = true;
    var url = el.getAttribute("data-hold");
    if (navigator.vibrate) navigator.vibrate(15);
    htmx.ajax("GET", url, { target: "#bay" }).then(function () { history.pushState({}, "", url); });
  }
  document.addEventListener("pointerdown", function (e) {
    var el = e.target.closest && e.target.closest("[data-hold]");
    if (!el) return;
    held = false; x = e.clientX; y = e.clientY;
    timer = setTimeout(function () { open(el); }, 450);
  });
  document.addEventListener("pointermove", function (e) {
    if (timer && Math.abs(e.clientX - x) + Math.abs(e.clientY - y) > 12) { clearTimeout(timer); timer = null; }
  });
  ["pointerup", "pointercancel"].forEach(function (t) { document.addEventListener(t, function () { clearTimeout(timer); timer = null; }); });
  document.addEventListener("click", function (e) {
    if (held && e.target.closest("[data-hold]")) { e.preventDefault(); e.stopPropagation(); held = false; }
  }, true);
  document.addEventListener("contextmenu", function (e) { if (e.target.closest && e.target.closest("[data-hold]")) e.preventDefault(); });
  document.addEventListener("keydown", function (e) {
    var el = e.target.closest && e.target.closest("[data-hold]");
    if (el && e.key === "Enter" && e.shiftKey) { e.preventDefault(); open(el); }
  });
  // A key that names a keyboard key (data-key="Backspace") is pressed by it too, where no
  // field is being typed in.
  document.addEventListener("keydown", function (e) {
    if (e.ctrlKey || e.metaKey || e.altKey || (e.target.closest && e.target.closest("input, textarea, select, [contenteditable]"))) return;
    var k = document.querySelector('[data-key="' + e.key + '"]');
    if (k) { e.preventDefault(); k.click(); }
  });
  // A second face of a press (data-click names the first): pressing it presses that one, so
  // both share its confirm and its busy state.
  document.addEventListener("click", function (e) {
    var a = e.target.closest && e.target.closest("[data-click]");
    if (!a) return;
    e.preventDefault();
    var t = document.querySelector(a.getAttribute("data-click"));
    if (t) { a.setAttribute("aria-busy", "true"); t.click(); }
  });
})();
// Full screen: any tap takes the browser full screen, without its address bar, where it can
// (not iOS Safari), keeping the frame. A browser starts it only from a tap, so every tap asks
// while it is out: leaving by back or Esc lasts until the next tap. Going full screen closes
// every popover, so a tap that opens the menu, or is inside it, waits for the next.
document.addEventListener("click", function (e) {
  if (e.target.closest("[popover], [popovertarget]")) return;
  var root = document.documentElement;
  if (root.requestFullscreen && !document.fullscreenElement) root.requestFullscreen({ navigationUI: "hide" }).catch(function () {});
});
// Leaving the browser's full screen another way (Esc, back) shrinks the bay with it.
document.addEventListener("fullscreenchange", function () {
  if (!document.fullscreenElement && document.body.classList.contains("expanded")) {
    document.body.classList.remove("expanded");
    growShown();
  }
});
// HLS: phones and Safari play a stream themselves; elsewhere (desktop Firefox) the vendored
// hls.js plays it, fetched the first time a video needs it.
var hlsLib = "/static/vendor/hls.light-1.7.5.min.js";
function hlsUp(root) {
  (root.querySelectorAll ? root : document).querySelectorAll("video[src*='.m3u8']").forEach(function (v) {
    if (v.canPlayType("application/vnd.apple.mpegurl")) return;
    var src = v.getAttribute("src");
    var go = function () {
      if (!window.Hls || !Hls.isSupported()) return;
      var h = new Hls({ startPosition: +v.dataset.start || -1 });
      h.loadSource(src);
      h.attachMedia(v);
    };
    if (window.Hls) return go();
    var s = document.querySelector("script[src='" + hlsLib + "']");
    if (!s) { s = document.createElement("script"); s.src = hlsLib; document.head.appendChild(s); }
    s.addEventListener("load", go);
  });
}
document.addEventListener("DOMContentLoaded", function () { hlsUp(document); watchPlaying(document); });
document.addEventListener("htmx:afterSwap", function (e) { hlsUp(e.target); watchPlaying(e.target); });
// Where someone is in what they watch: a video that says what it is starts where they left
// off and reports how far it has got (begun; every 15 s while it plays; paused; moved; ended
// or left), as the person watching, so every screen continues from there and it is marked
// watched near the end.
function report(v, event) {
  var d = v.dataset;
  if (+d.start > 0 && v.currentTime < 1) return; // not yet where it continues from: never undo their place
  if (event === "start") { if (v._started) return; v._started = true; }
  if (!v._started || v._stopped) return; // nothing before it began, nothing after it stopped
  if (event === "stop") { v._stopped = true; clearInterval(v._tick); }
  var body = new URLSearchParams({ item: d.item, event: event, at: String(Math.floor(v.currentTime || 0)), paused: String(v.paused), ps: d.ps || "" });
  fetch(d.report, { method: "POST", body: body, headers: { "HX-Request": "true" }, keepalive: true, credentials: "same-origin" }).catch(function () {});
}
function watchPlaying(root) {
  (root.querySelectorAll ? root : document).querySelectorAll("video[data-report]").forEach(function (v) {
    if (v._watched) return;
    v._watched = true;
    var start = +v.dataset.start || 0;
    if (start > 0) v.addEventListener("loadedmetadata", function () { if (v.currentTime < 1) v.currentTime = start; }, { once: true });
    v.addEventListener("playing", function () {
      report(v, "start");
      if (!v._tick) v._tick = setInterval(function () { if (!v.paused) report(v, "progress"); }, 15000);
    });
    v.addEventListener("pause", function () { if (!v.ended) report(v, "progress"); });
    v.addEventListener("seeked", function () { report(v, "progress"); });
    v.addEventListener("ended", function () { report(v, "stop"); });
  });
}
function stopPlaying(root) {
  root.querySelectorAll("video[data-report]").forEach(function (v) { report(v, "stop"); });
}
document.addEventListener("htmx:beforeSwap", function (e) { if (e.detail.target) stopPlaying(e.detail.target); });
window.addEventListener("pagehide", function () { stopPlaying(document); });
// Changing a track mid-film reloads it: it carries on from this second, not the last report.
document.addEventListener("htmx:configRequest", function (e) {
  var v = document.querySelector("video[data-report]");
  var path = e.detail.path || "";
  if (!v || !v._started || e.detail.verb !== "get" || path.indexOf("play=here") < 0 || /[?&]at=/.test(path) ||
      path.indexOf("item=" + v.dataset.item) < 0) return;
  e.detail.parameters.at = String(Math.floor(v.currentTime || 0));
});
// The button is redrawn with the mode row on every press; it shows the body's state.
function growShown() {
  var b = document.getElementById("grow");
  if (!b) return;
  var on = document.body.classList.contains("expanded");
  b.setAttribute("aria-pressed", on ? "true" : "false");
  b.textContent = on ? "⤡" : "⤢";
}
document.addEventListener("htmx:oobAfterSwap", growShown);

// Confirm: a form marked data-confirm needs two presses; the first only arms it for 4 s.
document.addEventListener("submit", function (e) {
  var f = e.target;
  if (!f.hasAttribute || !f.hasAttribute("data-confirm") || f.classList.contains("armed")) return;
  e.preventDefault();
  e.stopImmediatePropagation();
  var b = f.querySelector("button[type=submit]");
  f.classList.add("armed");
  var was = b ? b.innerHTML : "";
  if (b) b.textContent = "Press again to confirm";
  setTimeout(function () { f.classList.remove("armed"); if (b) b.innerHTML = was; }, 4000);
}, true);

// Typing on a touch screen: the frame yields to the bay (body.kb), and a row's text field
// saves on Enter or when left changed, and Esc puts it back.
;(function () {
  var touch = navigator.maxTouchPoints > 0 || window.matchMedia("(pointer: coarse)").matches
  function typing(el) { return el && el.matches && el.matches('input[type=text], input:not([type]), textarea') }
  document.addEventListener("focusin", function (e) {
    if (touch && typing(e.target)) document.body.classList.add("kb")
  })
  document.addEventListener("focusout", function () {
    setTimeout(function () {
      if (!typing(document.activeElement)) document.body.classList.remove("kb")
    }, 150)
  })
  // Only one row menu open at a time; a press elsewhere closes it.
  document.addEventListener("click", function (e) {
    document.querySelectorAll("details.row-menu[open]").forEach(function (d) {
      if (!d.contains(e.target)) d.removeAttribute("open")
    })
  })
  document.addEventListener("htmx:afterSwap", function (e) {
    // Still adding: keep the newest row in sight just above the add box.
    setTimeout(function () {
      var a = document.activeElement
      if (a && a.closest && a.closest(".add-bar")) {
        var rows = document.querySelectorAll("#bay .item-bay.editing .item.row")
        if (rows.length) rows[rows.length - 1].scrollIntoView({ block: "end" })
      }
    }, 60)
  })
})();

// Away: while Boldly can't be reached, the service worker (sw.js) shows the last copy kept of
// a page, and keeps list changes to send later. The status line says "Offline · as of 14:02"
// in its own fixed row, a change kept shows on its row at once, and what was sent or refused
// is said when Boldly is back.
(function () {
  if (!("serviceWorker" in navigator)) return;
  var sw = navigator.serviceWorker;
  function hhmm(iso) {
    var d = iso ? new Date(iso) : null;
    if (!d || isNaN(d)) return "";
    return ("0" + d.getHours()).slice(-2) + ":" + ("0" + d.getMinutes()).slice(-2);
  }
  // away marks the page as shown from a copy kept at iso ("" when Boldly can't be reached and
  // the time is not known).
  function away(iso) {
    document.body.classList.add("away");
    var r = document.getElementById("readouts");
    if (!r) return;
    var at = hhmm(iso);
    r.innerHTML = '<span class="away" role="status">Offline' + (at ? " · as of " + at : "") + "</span>";
  }
  function here() { document.body.classList.remove("away"); }
  // A new Boldly reaches an open page by itself: the worker is asked for news when the page
  // comes back to the front and every 10 minutes; a new one takes over at once (sw.js), and
  // the page reloads once to be the new Boldly.
  var had = !!sw.controller;
  var reloaded = false;
  sw.addEventListener("controllerchange", function () {
    if (!had) { had = true; return; } // the first worker taking a fresh page: nothing is old
    if (reloaded) return;
    reloaded = true;
    location.reload();
  });
  function news() { sw.getRegistration().then(function (r) { if (r) r.update().catch(function () {}); }); }
  window.addEventListener("focus", news);
  document.addEventListener("visibilitychange", function () { if (!document.hidden) news(); });
  setInterval(news, 10 * 60 * 1000);
  function tell(type) { if (sw.controller) sw.controller.postMessage({ type: type }); }
  document.addEventListener("DOMContentLoaded", function () {
    var at = document.documentElement.getAttribute("data-away");
    if (at !== null) away(at);
    tell("boldly-waiting");
  });
  document.addEventListener("htmx:afterRequest", function (e) {
    var x = e.detail.xhr;
    var at = x && x.getResponseHeader("X-Boldly-Away");
    if (at !== null && at !== undefined) away(at);
  });
  document.addEventListener("htmx:sseError", function () { if (!document.body.classList.contains("away")) away(""); });
  document.addEventListener("htmx:sseOpen", function () { here(); tell("boldly-send"); });
  document.addEventListener("htmx:sseMessage", here);
  window.addEventListener("online", function () { tell("boldly-send"); });

  // A change kept: shown on its row as made, marked as waiting.
  document.addEventListener("boldly-kept", function (e) {
    var f = e.target;
    var li = f.closest && f.closest("li");
    if (f.classList.contains("tick")) {
      var b = f.querySelector("button.box");
      if (b) {
        var on = !b.classList.contains("ticked");
        b.classList.toggle("ticked", on);
        b.setAttribute("aria-checked", on ? "true" : "false");
        if (li) li.classList.toggle("done", on);
      }
    } else if (f.classList.contains("inline-edit")) {
      var t = f.querySelector("input[type=text]");
      var l = li && li.querySelector(".edit-label");
      if (t && l) l.textContent = t.value;
    } else if (f.closest(".add-bar")) {
      var t2 = f.querySelector("input[type=text]");
      var ul = document.querySelector("#bay ul.list");
      if (t2 && ul) {
        li = document.createElement("li");
        li.className = "item row";
        var span = document.createElement("span");
        span.className = "label";
        span.textContent = t2.value;
        li.appendChild(span);
        ul.appendChild(li);
        t2.value = "";
      }
    }
    if (li) li.classList.add("waiting");
    var d = e.detail || {};
    window.boldlyCard("Kept on this device.", (d.waiting > 1 ? d.waiting + " changes" : "It") + " will be sent when Boldly is back.", true);
  });
  document.addEventListener("boldly-refused", function (e) {
    window.boldlyCard("Boldly can't be reached, so that wasn't done.", (e.detail && e.detail.why) || "Try again when it's back.");
  });
  document.addEventListener("boldly-away", function () {
    away("");
    window.boldlyCard("Boldly can't be reached.", "This wasn't opened here before, so there is no copy of it.");
  });

  sw.addEventListener("message", function (e) {
    var m = e.data || {};
    if (m.type === "boldly-waiting" && m.waiting && m.waiting.length) {
      window.boldlyCard(m.waiting.length + (m.waiting.length > 1 ? " changes" : " change") + " kept on this device.", "They will be sent when Boldly is back.", true);
    }
    if (m.type !== "boldly-sent") return;
    var refused = m.refused || [];
    // Show what Boldly holds now, then say what didn't go.
    var bay = document.getElementById("bay");
    var shown = bay && htmx.ajax("GET", location.pathname + location.search, { target: "#bay", swap: "innerHTML" });
    Promise.resolve(shown).then(function () {
      if (!refused.length) {
        window.boldlyCard(m.sent > 1 ? m.sent + " changes sent." : "The change kept here was sent.", "", true);
        return;
      }
      var what = refused.map(function (r) { return (r.label || "A change") + (r.text ? ": " + r.text : ""); }).join("; ");
      window.boldlyCard("The page changed, so this wasn't written. Review it:", what);
      var c = document.getElementById("press-error");
      var back = refused[0].back;
      if (c && back && back.charAt(0) === "/" && back.charAt(1) !== "/") {
        var a = document.createElement("a");
        a.className = "press";
        a.href = back;
        a.textContent = "Review";
        c.appendChild(a);
      }
    });
  });
})();

// The corner menu closes once something in it is pressed: it took you somewhere, or Quiet changed.
document.addEventListener("click", function (e) {
  var a = e.target.closest && e.target.closest("#more a, #more button");
  var m = document.getElementById("more");
  if (a && m && m.hidePopover) { try { m.hidePopover(); } catch (err) {} }
});

// The picture viewer: a swipe, or an arrow key, goes to the one before or after.
(function () {
  var x0 = null, y0 = null;
  document.addEventListener("touchstart", function (e) {
    if (!e.target.closest || !e.target.closest(".viewer") || e.touches.length !== 1) { x0 = null; return; }
    x0 = e.touches[0].clientX; y0 = e.touches[0].clientY;
  }, { passive: true });
  document.addEventListener("touchend", function (e) {
    if (x0 === null) return;
    var dx = e.changedTouches[0].clientX - x0, dy = e.changedTouches[0].clientY - y0;
    x0 = null;
    if (Math.abs(dx) < 50 || Math.abs(dx) < Math.abs(dy) * 1.5) return;
    var a = document.querySelector(dx < 0 ? ".viewer .vnext" : ".viewer .vprev");
    if (a) a.click();
  });
  // And the arrow keys, where there is a keyboard.
  document.addEventListener("keydown", function (e) {
    if (e.target.closest("input, textarea, select")) return;
    var a = document.querySelector(e.key === "ArrowRight" ? ".viewer .vnext" : e.key === "ArrowLeft" ? ".viewer .vprev" : null);
    if (a) a.click();
  });
})();

// Until December 2026 this screen's choices were kept in localStorage; carry them over to the
// cookies the server now draws them from, once.
;(function () {
  var was = { look: localStorage.helmLook, text: localStorage.helmText, sound: localStorage.helmMuted && (localStorage.helmMuted === "1" ? "off" : "on") }
  var moved = false
  Object.keys(was).forEach(function (k) {
    if (!was[k] || document.cookie.indexOf("screen." + k + "=") >= 0) return
    document.cookie = "screen." + k + "=" + was[k] + "; path=/; max-age=315360000; samesite=lax"
    moved = true
  })
  localStorage.removeItem("helmLook"); localStorage.removeItem("helmText"); localStorage.removeItem("helmMuted"); localStorage.removeItem("boldlyFocus")
  if (moved) location.reload()
})()

// Copy out: a list as text goes to the clipboard, or to the phone's share sheet where there
// is one. Where neither works, the text is selected for a long press to copy.
;(function () {
  function text(btn) {
    var t = btn.closest(".export") && btn.closest(".export").querySelector("textarea");
    return t;
  }
  function said(btn, word) {
    var was = btn.dataset.word || btn.textContent;
    btn.dataset.word = was;
    btn.textContent = word;
    setTimeout(function () { btn.textContent = was; }, 2000);
  }
  function selectAll(t) { t.focus(); t.select(); t.setSelectionRange(0, t.value.length); }
  document.addEventListener("click", function (e) {
    var btn = e.target.closest && e.target.closest("[data-copy], [data-share]");
    if (!btn) return;
    var t = text(btn);
    if (!t) return;
    if (btn.hasAttribute("data-share")) {
      navigator.share({ title: document.title, text: t.value }).catch(function () {});
      return;
    }
    var done = function () { said(btn, "Copied ✓"); };
    var fallback = function () {
      selectAll(t);
      try { if (document.execCommand("copy")) return done(); } catch (_) {}
      said(btn, "Selected: hold to copy");
    };
    if (navigator.clipboard && navigator.clipboard.writeText) navigator.clipboard.writeText(t.value).then(done, fallback);
    else fallback();
  });
  function shareable() {
    if (!navigator.share) return;
    document.querySelectorAll("[data-share][hidden]").forEach(function (b) { b.hidden = false; });
  }
  document.addEventListener("htmx:afterSettle", shareable);
  document.addEventListener("DOMContentLoaded", shareable);
})();
