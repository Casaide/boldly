// Sounds and haptics for Boldly: soft, rounded ticks that rise when you go somewhere and fall when
// you come back, a two-tone call for an alert. All made here, no sound files. With sound off
// each sound becomes a vibration. Press the status bar to switch between sound and vibrate.
(function () {
  // Each sound: [frequency Hz (0 = a rest), seconds]; the wave is the sound's own.
  var SND = {
    press: [[1175, .03]], drill: [[784, .03], [1175, .045]], back: [[1175, .03], [784, .045]],
    station: [[587, .035], [880, .05]], home: [[880, .035], [587, .035], [440, .06]],
    arm: [[392, .09]], ack: [[1047, .03], [1568, .05]], silence: [[523, .06], [392, .12]],
    alert: [[659, .12], [523, .18], [0, .08], [659, .12], [523, .18]], mode: [[698, .04], [1047, .06]]
  };
  var WAVE = { alert: "triangle" };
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
    // Rounded: sine tones through a gentle low-pass.
    var out = a.createBiquadFilter(); out.type = "lowpass"; out.frequency.value = 2600;
    out.connect(a.destination);
    var t = a.currentTime + .01;
    SND[name].forEach(function (tone) {
      var f = tone[0], d = tone[1];
      if (f) {
        var o = a.createOscillator(), g = a.createGain();
        o.type = WAVE[name] || "sine";
        o.frequency.value = f;
        g.gain.setValueAtTime(0, t); g.gain.linearRampToValueAtTime(.08, t + .004);
        g.gain.setValueAtTime(.08, t + d * .5); g.gain.exponentialRampToValueAtTime(.001, t + d);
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
