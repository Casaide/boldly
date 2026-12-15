// Sounds and haptics for Neon: clean, modern and light. Soft sine tones that glide up or down
// with a faint shimmer an octave above, a slow pulsing two-note chime for an alert. All made
// here, no sound files. With sound off each sound becomes a vibration. Press the status bar to
// switch between sound and vibrate.
(function () {
  // Each sound: [from Hz (0 = a rest), to Hz, seconds]: a tone gliding from one pitch to the other.
  var SND = {
    press: [[1500, 1900, .035]], drill: [[700, 1050, .05], [1050, 1400, .05]], back: [[1400, 1050, .05], [1050, 700, .05]],
    station: [[520, 780, .05], [780, 1170, .06]], home: [[1170, 780, .05], [780, 520, .07]],
    arm: [[440, 560, .09]], ack: [[1320, 1320, .03], [0, 0, .03], [1760, 1760, .04]], silence: [[660, 440, .12], [440, 330, .16]],
    alert: [[660, 660, .16], [0, 0, .06], [880, 880, .16], [0, 0, .06], [660, 660, .16], [0, 0, .06], [880, 880, .2]], mode: [[523, 659, .06], [659, 784, .08]]
  };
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
      var f = t[0], ms = Math.max(15, Math.round(t[2] * 400)), on = pattern.length % 2 === 0;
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
    var t = a.currentTime + .01;
    SND[name].forEach(function (tone) {
      var f0 = tone[0], f1 = tone[1], d = tone[2];
      if (f0) [[1, .045], [2, .012]].forEach(function (h) { // the tone, and its shimmer an octave up
        var o = a.createOscillator(), g = a.createGain();
        o.type = "sine";
        o.frequency.setValueAtTime(f0 * h[0], t); o.frequency.exponentialRampToValueAtTime(f1 * h[0], t + d);
        g.gain.setValueAtTime(0, t); g.gain.linearRampToValueAtTime(h[1], t + .006); g.gain.exponentialRampToValueAtTime(.0005, t + d + .04);
        o.connect(g).connect(a.destination); o.start(t); o.stop(t + d + .05);
      });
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
