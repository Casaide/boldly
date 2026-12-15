// Sounds and haptics for Phosphor: an old terminal's. Short square-wave key clicks and blips
// through a soft filter, a low buzz for an alert. All made here, no sound files. With sound off
// each sound becomes a vibration. Press the status bar to switch between sound and vibrate.
(function () {
  // Each sound: [frequency Hz (0 = a rest), seconds]; the wave is the sound's own.
  var SND = {
    press: [[1760, .012]], drill: [[660, .025], [990, .03]], back: [[990, .025], [660, .03]],
    station: [[440, .02], [0, .015], [880, .025]], home: [[880, .025], [440, .04]],
    arm: [[330, .07]], ack: [[1320, .018], [0, .02], [1320, .018]], silence: [[220, .07], [165, .12]],
    alert: [[147, .14], [0, .05], [147, .14], [0, .05], [147, .22]], mode: [[523, .035], [784, .05]]
  };
  var WAVE = { alert: "sawtooth", silence: "triangle" };
  var ac = null, muted = document.documentElement.dataset.sound === "off";
  function audio() { return ac || (ac = new (window.AudioContext || window.webkitAudioContext)()); }
  // The first touch wakes the sound, before its click asks for one: a browser lets audio start
  // only inside a gesture. A silent sample unlocks iOS too.
  function unlock() {
    var a = audio();
    if (a.state === "suspended") a.resume();
    var s = a.createBufferSource(); s.buffer = a.createBuffer(1, 1, 22050); s.connect(a.destination); s.start(0);
  }
  ["pointerdown", "touchstart", "keydown"].forEach(function (t) { document.addEventListener(t, unlock, { capture: true, once: true, passive: true }); });
  function buzz(name) {
    if (!navigator.vibrate) return;
    var pattern = [];
    SND[name].forEach(function (t) {
      var f = t[0], ms = Math.max(15, Math.round(t[1] * 400)), on = pattern.length % 2 === 0;
      if (f && on) pattern.push(ms);
      else if (f) pattern.push(30, ms);
      else if (on) pattern[pattern.length - 1] += ms;
      else pattern.push(ms);
    });
    navigator.vibrate(pattern);
  }
  function beep(name) {
    if (muted) return buzz(name);
    var a = audio();
    if (a.state === "suspended") return a.resume().then(function () { beep(name); });
    // A small speaker: everything through one low-pass, so square waves click, not shriek.
    var out = a.createBiquadFilter(); out.type = "lowpass"; out.frequency.value = name === "alert" ? 900 : 3200;
    out.connect(a.destination);
    var t = a.currentTime + .01;
    SND[name].forEach(function (tone) {
      var f = tone[0], d = tone[1];
      if (f) {
        var o = a.createOscillator(), g = a.createGain();
        o.type = WAVE[name] || "square";
        o.frequency.value = f;
        g.gain.setValueAtTime(0, t); g.gain.linearRampToValueAtTime(.035, t + .002);
        g.gain.setValueAtTime(.035, t + d * .6); g.gain.exponentialRampToValueAtTime(.001, t + d);
        o.connect(g).connect(out); o.start(t); o.stop(t + d + .01);
      }
      t += d;
    });
  }
  // Which sound a press makes, by what was pressed.
  function soundFor(el) {
    if (el.closest(".corner-top")) return "home";
    if (el.closest(".station")) return "station";
    if (el.closest("#chain")) return "back";
    if (el.closest(".alert")) return "alert";
    if (el.closest(".back")) return "back";
    if (el.closest(".item .open")) return "drill";
    if (el.closest(".tick")) return "ack";
    return "press";
  }
  document.addEventListener("click", function (e) {
    var el = e.target.closest("a, button");
    if (!el) return;
    if (el.closest("form")) return; // forms beep on submit
    beep(soundFor(el));
  }, true);
  document.addEventListener("submit", function (e) { beep(soundFor(e.target)); }, true);
  document.addEventListener("click", function (e) {
    if (!e.target.closest("#readouts")) return;
    muted = !muted;
    // Kept with the screen's other choices, which the server draws (Settings › This screen).
    document.cookie = "screen.sound=" + (muted ? "off" : "on") + "; path=/; max-age=315360000; samesite=lax";
    beep("mode");
  });
  // Keep the frame the height of the visible viewport on phones whose toolbars move.
  function vh() { document.documentElement.style.setProperty("--vh", window.innerHeight + "px"); }
  addEventListener("resize", vh); vh();
})();
