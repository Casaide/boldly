// The player: a film or episode plays on this screen, from where it was left, and
// its place goes back to the library so every other screen carries on from there.
// Streams come through the engine (/stream/...), which adds the library's key, so
// the screen never sees it. Kept to what an old TV browser runs.

import * as live from './live.js'

const $ = s => document.querySelector(s)
let open = null // {item, video, session, base, timer, tried}

const clock = s => {
  s = Math.max(0, Math.floor(s))
  const h = Math.floor(s / 3600)
  const m = Math.floor(s / 60) % 60
  const two = n => (n < 10 ? '0' : '') + n
  return (h ? h + ':' + two(m) : m) + ':' + two(s % 60)
}

const session = () => {
  let s = ''
  for (let i = 0; i < 32; i++) s += Math.floor(Math.random() * 16).toString(16)
  return s
}

// next finds what to play of a series: the episode they're part way through, else the first unwatched.
async function next (series) {
  const seasons = (await live.read('media.list', { parent: series })).media || []
  let first = null
  for (const s of seasons) {
    const eps = ((await live.read('media.list', { parent: s.id })).media || []).filter(e => e.type === 'episode')
    const part = eps.filter(e => e.resume > 0)[0]
    if (part) return part.id
    const fresh = eps.filter(e => !e.played)[0]
    if (fresh && !first) first = fresh.id
  }
  return first
}

// The ways to play, best first: the file as it is (seeks anywhere), the HLS stream,
// then one plain stream made from a starting point, which every TV plays.
function sources (m, ps) {
  const out = []
  if (m.direct) out.push({ src: m.direct, seek: true, wait: 15 })
  else if (rawFits(m)) out.push({ src: '/stream/jellyfin/' + m.id + '/file', seek: true, wait: 12 }) // a TV plays more than a browser: try the file first
  if (m.stream) out.push({ src: m.stream + '?ps=' + ps, seek: true, wait: 60, made: true })
  out.push({ src: '/stream/jellyfin/' + m.id + '/tv?ps=' + ps + '&start=' + (m.resume || 0), seek: false, from: m.resume || 0, wait: 60, made: true })
  return out
}

// rawFits guesses whether this screen plays the file as it is, with nothing converted: a
// TV's own player takes Matroska and HEVC, but not DTS or TrueHD sound, which would play silent.
function rawFits (m) {
  if (!m.aspect) return false // without its shape it might show squeezed
  const v = document.createElement('video')
  const box = v.canPlayType('video/x-matroska') || v.canPlayType('video/mp4; codecs="hvc1"')
  const sound = (m.audio || []).filter(a => a.default)[0] || (m.audio || [])[0]
  return !!box && !!sound && /AAC|AC3|MP3|OPUS|VORBIS|FLAC/i.test(sound.title) && !/DTS|TRUEHD/i.test(sound.title)
}

function report (event, extra) {
  if (!open) return
  const v = open.video
  live.act('run', { verb: 'media.progress', params: Object.assign({ id: open.item.id, event: event, at: Math.floor(open.base + (v.currentTime || 0)), paused: v.paused, session: open.session }, extra || {}) })
}

function paint () {
  if (!open) return
  const v = open.video
  const at = open.base + (v.currentTime || 0)
  const all = open.item.minutes ? open.item.minutes * 60 : (isFinite(v.duration) ? open.base + v.duration : 0)
  $('#player .at').textContent = clock(at) + (all ? ' / ' + clock(all) : '')
  $('#player .line i').style.width = all ? Math.min(100, at / all * 100) + '%' : '0'
  $('#player').classList.toggle('paused', v.paused)
}

let quiet = null
function wake () {
  if (!open) return
  $('#player').classList.add('awake')
  clearTimeout(quiet)
  quiet = setTimeout(() => { if (open && !open.video.paused) $('#player').classList.remove('awake') }, 3500)
}

// shape sizes the picture to its own shape, as large as the screen allows, with bars where
// it doesn't fill it (a 4:3 programme keeps its sides). A file whose pixels aren't square
// (stored 716 by 572, shown 16:9) is stretched back here, since a TV browser may not.
function shape () {
  if (!open || !open.item.aspect) return
  const a = open.item.aspect
  const W = window.innerWidth
  const H = window.innerHeight
  const w = W / H > a ? Math.round(H * a) : W
  const h = W / H > a ? H : Math.round(W / a)
  const st = open.video.style
  st.width = w + 'px'; st.height = h + 'px'; st.left = Math.round((W - w) / 2) + 'px'; st.top = Math.round((H - h) / 2) + 'px'
}
window.addEventListener('resize', shape)
document.addEventListener('fullscreenchange', shape)
document.addEventListener('webkitfullscreenchange', shape)

// The wait is shown as it is: the film's picture and name with a moving line, until a
// frame really plays; the time and controls only come then. Each way gets a while to start.
function waiting (on, words) {
  const el = $('#player')
  if (!el) return
  el.classList.toggle('loading', on)
  if (words) el.querySelector('.wait small').textContent = words
}

function tryNext () {
  const s = open.ways.shift()
  clearTimeout(open.slow)
  if (!s) { close('This screen can’t play it'); return }
  open.way = s
  waiting(true, s.made ? 'Getting it ready for this screen…' : 'Starting…')
  open.slow = setTimeout(() => { if (open && !open.started) tryNext() }, s.wait * 1000)
  open.base = s.seek ? 0 : s.from
  open.video.src = s.src
  open.video.load()
  const p = open.video.play()
  if (p && p.catch) p.catch(() => {})
}

// Full screen, asked for while the press that chose the film still counts (a browser
// only allows it then), in the forms older TV browsers know too.
function full (on) {
  const d = document
  const el = d.documentElement
  try {
    if (on) {
      const ask = el.requestFullscreen || el.webkitRequestFullscreen || el.webkitRequestFullScreen
      const p = ask && ask.call(el)
      if (p && p.catch) p.catch(() => {})
    } else if (d.fullscreenElement || d.webkitFullscreenElement) {
      const leave = d.exitFullscreen || d.webkitExitFullscreen || d.webkitCancelFullScreen
      const p = leave && leave.call(d)
      if (p && p.catch) p.catch(() => {})
    }
  } catch (e) {}
}
const isFull = () => !!(document.fullscreenElement || document.webkitFullscreenElement)

// play opens the player over the screen. `title` is how the card names it; `say` shows notes.
export async function play (id, title, say) {
  if (open) close()
  full(true) // first, before anything waits
  say('Starting ' + title + '…')
  let m
  try {
    m = (await live.read('media.get', { id: id })).mediaItem
    if (m && m.type === 'series') {
      const ep = await next(id)
      if (!ep) { full(false); return say('Nothing left to watch in ' + title) }
      m = (await live.read('media.get', { id: ep })).mediaItem
    }
  } catch (e) { full(false); return say('Couldn’t: ' + e.message) }
  if (!m) { full(false); return say('Couldn’t find ' + title) }
  const el = document.createElement('div')
  el.id = 'player'
  el.className = 'awake loading'
  const art = m.wide || m.image
  el.innerHTML = `<video playsinline autoplay></video>
    <div class="wait">${art ? `<span class="art" style="background-image:url('${art.replace(/'/g, '%27')}')"></span>` : ''}
      <div class="words"><b></b><small>Starting…</small><span class="flow"><i></i></span></div></div>
    <div class="osd"><button class="back" data-p="close" aria-label="Back">‹</button>
      <div class="what"><b></b><small></small></div></div>
    <div class="bottom"><button class="pp" data-p="toggle" aria-label="Play or pause"></button>
      <button class="skip" data-p="-10">−10 s</button><div class="line" data-p="seek"><i></i></div>
      <button class="skip" data-p="30">+30 s</button><span class="at"></span>
      <button class="full" data-p="full" >Full screen</button></div>`
  document.body.appendChild(el)
  el.querySelector('.what b').textContent = live.named(m).name
  el.querySelector('.what small').textContent = live.named(m).sub
  el.querySelector('.wait b').textContent = live.named(m).name
  const v = el.querySelector('video')
  open = { item: m, video: v, session: session(), base: 0, started: false, say: say }
  open.ways = sources(m, open.session)
  if (m.aspect) { v.className = 'shaped'; shape() }
  v.addEventListener('loadedmetadata', () => {
    if (!open) return
    if (!v.videoWidth) return tryNext() // sound with no picture: this way doesn't fit
    if (open.way.seek && m.resume > 0 && v.currentTime < 1) v.currentTime = m.resume
  })
  // Playing only counts once the time really moves.
  let last = -1
  v.addEventListener('timeupdate', () => {
    if (!open || v.paused || v.seeking) return
    if (last >= 0 && v.currentTime !== last) {
      if (!open.started) { open.started = true; clearTimeout(open.slow); $('#player').classList.add('begun'); report('start') }
      if ($('#player').classList.contains('loading')) { waiting(false); wake() }
    }
    last = v.currentTime
  })
  v.addEventListener('waiting', () => { if (open && open.started) waiting(true, 'Loading…') })
  v.addEventListener('seeking', () => { if (open && open.started) waiting(true, 'Loading…') })
  v.addEventListener('pause', () => { report('progress'); wake(); paint() })
  v.addEventListener('timeupdate', paint)
  v.addEventListener('ended', () => close())
  v.addEventListener('error', () => { if (open && !open.started) tryNext(); else if (open) say('The film stopped: ' + ((v.error && v.error.message) || 'no picture')) })
  open.timer = setInterval(() => { if (open && !open.video.paused) report('progress') }, 15000)
  tryNext()
}

export const isOpen = () => !!open

export function close (why) {
  if (!open) return
  if (open.started) report('stop')
  clearInterval(open.timer)
  clearTimeout(open.slow)
  open.video.pause()
  open.video.removeAttribute('src')
  open.video.load()
  const el = $('#player')
  if (el) el.parentNode.removeChild(el)
  const say = open.say
  open = null
  full(false)
  if (why) say(why)
  document.dispatchEvent(new Event('player-closed'))
}

function seek (by) {
  const v = open.video
  if (!open.way.seek) {
    // A made stream can't seek: start it again from the new place.
    const at = Math.max(0, Math.floor(open.base + v.currentTime + by))
    open.base = at
    v.src = '/stream/jellyfin/' + open.item.id + '/tv?ps=' + open.session + '&start=' + at
    v.play()
    return
  }
  v.currentTime = Math.max(0, v.currentTime + by)
}

function toggle () {
  const v = open.video
  if (v.paused) v.play(); else v.pause()
}

// The remote: OK plays or pauses, left and right skip, Back closes. The media keys too.
document.addEventListener('keydown', e => {
  if (!open) return
  const k = e.keyCode
  wake()
  if (e.key === 'Escape' || e.key === 'Backspace' || k === 10009 || k === 413) { e.preventDefault(); e.stopImmediatePropagation(); return close() }
  if (e.key === 'Enter' || e.key === ' ' || k === 10252 || k === 415 || k === 19) {
    if (document.activeElement && document.activeElement.closest('#player button')) return
    e.preventDefault(); e.stopImmediatePropagation(); return toggle()
  }
  if (e.key === 'ArrowLeft' || k === 412) { e.preventDefault(); e.stopImmediatePropagation(); return seek(-10) }
  if (e.key === 'ArrowRight' || k === 417) { e.preventDefault(); e.stopImmediatePropagation(); return seek(30) }
  if (e.key === 'ArrowUp' || e.key === 'ArrowDown') { e.preventDefault(); e.stopImmediatePropagation() }
}, true)

// The cursor: anything moves the bar into view; the buttons and the line do what they say.
document.addEventListener('mousemove', () => wake())
document.addEventListener('click', e => {
  if (!open) return
  const el = e.target.closest('[data-p]')
  e.stopImmediatePropagation()
  wake()
  if (!el) return toggle()
  const p = el.dataset.p
  if (p === 'close') return close()
  if (p === 'toggle') return toggle()
  if (p === 'full') return full(!isFull())
  if (p === 'seek') {
    const r = el.getBoundingClientRect()
    const all = open.item.minutes * 60 || open.video.duration
    if (all) seek((e.clientX - r.left) / r.width * all - (open.base + open.video.currentTime))
    return
  }
  seek(+p)
}, true)
