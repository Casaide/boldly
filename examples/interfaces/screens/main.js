// Boldly on screens that aren't phones. One page; which screen it is comes
// from screens/<name>.cue in the Boldly folder (#tablet, #wall or #tv here).
// Written for older TV browsers too: no ?? or ?., no CSS that needs a new engine.
import { parse } from './cue.js'
import { draw, action, reset } from './view.js'
import * as live from './live.js'
import * as player from './player.js'

const $ = s => document.querySelector(s)
const esc = s => String(s == null ? '' : s).replace(/[&<>"']/g, c => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]))
const KINDS = ['tablet', 'wall', 'tv']

const files = {} // name -> text, kept for "See the file"
async function file (name) {
  if (!(name in files)) {
    // This preview's host won't serve .cue, so its copies end in .txt; the Pi serves them as they are.
    let res = await fetch('folder/' + name)
    if (!res.ok) res = await fetch('folder/' + name + '.txt')
    files[name] = res.ok ? await res.text() : ''
  }
  return files[name] ? parse(files[name]) : null
}

// see is a "#RRGGBB" colour at some opacity, for TV browsers without color-mix().
const see = (hex, a) => /^#[0-9a-f]{6}$/i.test(hex || '') ? 'rgba(' + [1, 3, 5].map(i => parseInt(hex.substr(i, 2), 16)).join(',') + ',' + a + ')' : ''

let screen, theme, widgets, kind, sheet, sources

async function start () {
  kind = KINDS.indexOf(location.hash.slice(1)) >= 0 ? location.hash.slice(1) : 'tablet'
  drawn = ''
  // Everything at once: the files, and whether an engine answers.
  const got = await Promise.all([file('theme.cue'), file('screens/' + kind + '.cue'), file('live.cue')])
  theme = got[0] || {}
  screen = got[1] || {}
  sources = got[2] || {}
  widgets = {}
  const named = (screen.widgets || []).concat((screen.dock || []).map(d => d.widget).filter(Boolean))
  const wanted = await Promise.all(named.map(w => file('widgets/' + w + '.cue')).concat([live.connect(sources)]))
  named.forEach((w, i) => { widgets[w] = wanted[i] })
  document.body.className = kind + (screen.look === 'dark' ? ' dark' : '') + (live.isReal() ? '' : ' preview')
  // A dark screen takes the theme's "dark" colours (as the phone does), a light one its own.
  const look = screen.look === 'dark' ? theme.dark || {} : theme
  document.body.removeAttribute('style')
  for (const kv of [['--paper', look.paper], ['--ink', look.ink], ['--accent', look.accent], ['--tint', see(look.accent, 0.12)], ['--paper2', see(look.paper, 0.4)]]) if (kv[1]) document.body.style.setProperty(kv[0], kv[1])
  sheet = null
  $('#sheet').hidden = true
  for (const a of document.querySelectorAll('#demo a')) a.setAttribute('aria-current', a.hash === '#' + kind)
  // Show what this screen showed last time straight away, then ask again.
  if (live.remembered(kind)) { paint(); if (kind === 'tv') focus(document.querySelector('.card'), true) }
  await update()
  if (kind === 'tv' && !(document.activeElement && document.activeElement.closest('.card'))) focus(document.querySelector('.card'))
}

// What this screen reads: every widget's sources, every row's, and devices to play on.
function wanted () {
  const names = []
  for (const n in widgets) if (widgets[n]) for (const s of widgets[n].live || []) names.push(s)
  for (const r of screen.rows || []) if (r.from) names.push(r.from)
  if (screen.alerts) names.push('alerts')
  if (screen.play && screen.play !== 'here') names.push('devices')
  return names.filter((n, i) => names.indexOf(n) === i)
}
const routineNames = () => [].concat.apply([], (screen.rows || []).map(r => r.routines || []))

let soon = null
const paintSoon = () => { clearTimeout(soon); soon = setTimeout(paint, 30) }

async function update () {
  await live.refresh(wanted(), routineNames(), paintSoon)
  clearTimeout(soon)
  live.remember(kind)
  paint()
  tick()
}

// paint draws the whole screen again from the files and the live values.
let drawn = ''
function paint () {
  reset()
  const d = live.data()
  night()
  const html = kind === 'tv' ? tv(d) : kind === 'wall' ? wall(d) : tablet(d)
  if (html === drawn && !sheet) return // nothing new: leave the screen (and its pictures) as they are
  drawn = html
  const keep = document.activeElement && document.activeElement.dataset ? document.activeElement.dataset.key : null
  // and where each row was scrolled to, so a refresh never moves what's under the cursor.
  const along = [].map.call(document.querySelectorAll('#screen .cards'), r => r.scrollLeft)
  const down = $('#screen').scrollTop
  $('#screen').innerHTML = html
  ;[].forEach.call(document.querySelectorAll('#screen .cards'), (r, i) => { r.scrollLeft = along[i] || 0 })
  $('#screen').scrollTop = down
  if (typeof ends === 'function') ends()
  pics()
  tick()
  if (sheet) openSheet(sheet, true)
  // Redrawing must never lose the remote's place,
  if (keep) { const el = document.querySelector('[data-key="' + keep + '"]'); if (el) focus(el, true) }
}

function card (name, d) {
  const w = widgets[name]
  if (!w || !live.has(w.live)) return ''
  const size = w.size || [2, 1]
  return `<article class="w" style="--w:${size[0]}" data-widget="${esc(name)}" data-key="w-${esc(name)}" data-f tabindex="0">
    <h3>${esc(w.title)}</h3>${draw(w.view, d)}</article>`
}

const clock = () => `<p class="clock"></p>${screen.date ? '<p class="date"></p>' : ''}`

// worry is the first thing from a machine that needs you, in a few words.
function worry (d) {
  const a = d.alerts && d.alerts.needs && d.alerts.needs[0]
  return a ? a.label + (a.value ? ': ' + a.value : '') : ''
}

function tablet (d) {
  const next = d.calendar && d.calendar.soon[0]
  const line = [next ? 'Next: ' + next.title + ', ' + next.when : '', worry(d)].filter(Boolean).join(' · ')
  return `<header class="time">${clock()}${line ? `<p class="catch">${esc(line)}</p>` : ''}</header>
    <div class="grid">${(screen.widgets || []).map(n => card(n, d)).join('')}</div>
    <nav class="dock">${(screen.dock || []).map((it, i) => it.widget && !(widgets[it.widget] && live.has(widgets[it.widget].live)) ? '' : `<button data-f data-dock="${i}" data-key="dock-${i}"><span class="g g-${esc(it.glyph)}"></span>${esc(it.label)}</button>`).join('')}</nav>`
}

function wall (d) {
  const r = screen.suggest ? live.routine('lights-off') : null
  return `<div class="left">${clock()}</div>
    <div class="right">${(screen.widgets || []).map(n => card(n, d)).join('')}</div>
    ${r && r.would.length ? `<footer><button class="suggest" data-f data-routine="lights-off" data-key="suggest">${esc(r.title)}<small>Would: ${esc(r.would.join(', '))}</small></button></footer>` : ''}`
}

// A film is its poster: the picture does the work, with its name, what it is and how much
// is left under it. Each film keeps a colour of its own (like the phone's icons), which
// is how it shows it's picked: it lifts, in a ring and glow of that colour.
const HUES = [['#2F6FE0', 'rgba(47,111,224,.14)', 'rgba(47,111,224,.42)'], ['#6A4FE0', 'rgba(106,79,224,.14)', 'rgba(106,79,224,.42)'],
  ['#B04FC0', 'rgba(176,79,192,.14)', 'rgba(176,79,192,.42)'], ['#E0603A', 'rgba(224,96,58,.14)', 'rgba(224,96,58,.42)'], ['#1E9F6F', 'rgba(30,159,111,.14)', 'rgba(30,159,111,.42)']]
function poster (f) {
  const t = f.name || f.title || ''
  const h = HUES[[].reduce.call(t, (a, ch) => a + ch.charCodeAt(0), 0) % HUES.length]
  // The plugin's own picture when it has one (passed through the engine, so the TV never sees
  // the key), fetched once it's near the screen; the film's letter stands in otherwise.
  const pic = f.image ? `<img data-src="${esc(f.image)}" alt="">` : `<span class="letter">${esc((f.series || f.title || '?').replace(/^(The|A) /, '')[0])}</span>`
  const what = f.sub || (f.year ? String(f.year) : '')
  return `<button class="card poster" style="--c:${h[0]};--t:${h[1]};--g:${h[2]}" data-f data-play="${esc(f.id)}" data-title="${esc(t)}" data-key="m-${esc(f.id)}">
    <span class="pic">${pic}</span><span class="meta"><b>${esc(t)}</b>${what ? `<small>${esc(what)}</small>` : ''}
    ${f.done ? `<span class="left"><span class="bar"><i style="width:${Math.max(4, Math.round(f.done * 100))}%"></i></span><small>${esc(f.left)} left</small></span>` : ''}</span></button>`
}

// pics fetches the posters on or near the screen, and the rest as they come near: a
// library row can hold hundreds, and an old TV browser would fetch them all at once.
function pics () {
  const W = window.innerWidth
  const H = window.innerHeight
  for (const img of document.querySelectorAll('img[data-src]')) {
    const r = img.getBoundingClientRect()
    if (r.right > -W && r.left < 2 * W && r.bottom > -H && r.top < 2 * H) { img.src = img.getAttribute('data-src'); img.removeAttribute('data-src') }
  }
}
let picsLater = null
document.addEventListener('scroll', () => { clearTimeout(picsLater); picsLater = setTimeout(pics, 80) }, true)
window.addEventListener('resize', pics)

function rows (list, d) {
  return list.map(row => {
    let cards = ''
    if (row.routines) {
      cards = row.routines.map(n => ({ n: n, r: live.routine(n) })).filter(x => x.r).map(x =>
        `<button class="card routine" data-f data-routine="${esc(x.n)}" data-key="r-${esc(x.n)}"><b>${esc(x.r.title)}</b><small>${esc(x.r.would.join(' · ') || 'Nothing to do now')}</small></button>`).join('')
    } else {
      const src = d[row.from]
      cards = (src && src.media ? src.media : []).map(poster).join('')
    }
    // ‹ › at the row's ends, for a TV browser that steers a cursor instead of focus.
    return cards ? `<section class="shelf"><h2>${esc(row.title)}</h2><div class="cards">${cards}</div>
      <button class="nudge prev" data-nudge="-1" aria-label="Back along ${esc(row.title)}">‹</button><button class="nudge next" data-nudge="1" aria-label="More of ${esc(row.title)}">›</button></section>` : ''
  }).join('')
}

function tv (d) {
  // A machine that needs you gets one quiet line, never a pop-up over the film.
  const w = screen.alerts ? worry(d) : ''
  return `<header class="time">${clock()}${w ? `<p class="catch alert">${esc(w)}</p>` : ''}</header>${rows(screen.rows || [], d)}`
}

// tick keeps the clocks right without drawing anything else.
function tick () {
  const d = new Date()
  const h24 = (screen.clock || {}).hours !== 12
  const t = d.toLocaleTimeString('en-GB', { hour: '2-digit', minute: '2-digit', hour12: !h24 })
  for (const el of document.querySelectorAll('.clock')) if (el.textContent !== t) el.textContent = t
  for (const el of document.querySelectorAll('.date')) el.textContent = d.toLocaleDateString('en-GB', { weekday: 'long', day: 'numeric', month: 'long' })
}
setInterval(tick, 1000)
// Ask the sources again every 30 s; each source's own `every` is a ceiling the engine can cache under.
setInterval(() => { if (!document.hidden) update() }, 30000)

// night swaps the background (and dims a wall screen) inside screen.night.
function night () {
  const n = screen.night
  const now = new Date().toTimeString().slice(0, 5)
  const dark = n && (n.from < n.to ? now >= n.from && now < n.to : now >= n.from || now < n.to)
  document.body.classList.toggle('night', !!dark)
  const bg = (dark && n.background) || screen.background || theme.background || 'strands/flight'
  const src = bg + '.jpg'
  if ($('#bg').getAttribute('src') !== src) $('#bg').setAttribute('src', src)
}

// A sheet slides up with a widget's full view, the videos, the agent, or a file.
function openSheet (what, again) {
  sheet = what
  const d = live.data()
  let title = ''
  let body = ''
  if (what.widget) {
    const w = widgets[what.widget]
    title = w.title
    body = draw(w.full || w.view, d)
  } else if (what.view === 'videos') {
    title = 'Videos'
    body = rows([{ title: 'Carry on watching', from: 'resume' }, { title: 'New', from: 'latest' }], d)
  } else if (what.agent) {
    title = 'Ask'
    body = `<p class="t-body">Your agent changes this screen by editing its files on the Pi, the same way it changes your phone. Things you could ask:</p>
      <div class="col">${['Put bin day on the hall screen', 'Show the porch camera on the TV when someone rings', 'Make the kitchen iPad dark after nine'].map(s => `<button class="b wide" data-f data-ask>${esc(s)}</button>`).join('')}</div>`
  } else if (what.file) {
    title = what.file
    body = `<pre class="code">${colour(files[what.file] || '')}</pre>`
  }
  $('#sheet .title').textContent = title
  $('#sheet .body').innerHTML = body
  $('#sheet').hidden = false
  if (!again) focus($('#sheet [data-f]'))
}

function closeSheet () {
  sheet = null
  $('#sheet').hidden = true
  if (kind === 'tv') focus(document.querySelector('.card'))
}

// colour draws CUE in the launcher's code colours.
function colour (src) {
  return esc(src).split('\n').map(line => {
    const c = line.indexOf('//')
    const code = c < 0 ? line : line.slice(0, c)
    const rest = c < 0 ? '' : `<i>${line.slice(c)}</i>`
    return code
      .replace(/(&quot;.*?&quot;)/g, '<s>$1</s>')
      .replace(/^(\s*)([\w-]+)(?=:)/g, '$1<u>$2</u>')
      .replace(/([{,]\s*)([\w-]+)(?=:)/g, '$1<u>$2</u>')
      .replace(/\b(\d+(\.\d+)?|true|false)\b(?![^<]*<\/s>)/g, '<b>$1</b>') + rest
  }).join('\n')
}

let toastTimer
function note (words) {
  if (!words) return
  $('#note').textContent = words
  $('#note').classList.add('on')
  clearTimeout(toastTimer)
  toastTimer = setTimeout(() => $('#note').classList.remove('on'), 2600)
}

// Anything that acts: the first press says what it would do, the second does it.
function arm (el, go) {
  if (el.classList.contains('sure')) { el.classList.remove('sure'); go(); return }
  for (const s of document.querySelectorAll('.sure')) s.classList.remove('sure')
  el.classList.add('sure')
  setTimeout(() => el.classList.remove('sure'), 5000)
}

// play plays a film right here (play: "here" in the screen file), or sends it to the
// Jellyfin player of that name in device.list.
async function play (id, title) {
  if (screen.play === 'here') return player.play(id, title, note)
  const d = live.data()
  const tv = d.devices && (d.devices.devices || []).find(x => x.name === screen.play && x.online)
  if (live.isReal() && !tv) return note(screen.play ? screen.play + ' isn’t on' : 'No TV to play on')
  note(await live.act('run', { verb: 'media.play', params: { id: id, device: tv ? tv.id : '' }, done: 'Playing ' + title + (screen.play ? ' on ' + screen.play : '') }))
}

document.addEventListener('click', async e => {
  const el = e.target.closest('[data-act],[data-dock],[data-routine],[data-play],[data-widget],[data-ask],.close,[data-file]')
  if (!el) return
  if (el.matches('.close')) return closeSheet()
  if (el.dataset.file != null) return openSheet({ file: 'screens/' + kind + '.cue' })
  if (el.dataset.act != null) {
    const a = action(+el.dataset.act)
    if (a.name === 'play') return play(a.ctx.id, a.ctx.title)
    note(await live.act(a.name, a.ctx))
    return update()
  }
  if (el.dataset.routine) return arm(el, async () => { note(await live.act('routine', { name: el.dataset.routine })); update() })
  if (el.dataset.play) return play(el.dataset.play, el.dataset.title)
  if (el.dataset.ask != null) return note('Your agent would edit the files here and show you before keeping them')
  if (el.dataset.dock != null) return openSheet(screen.dock[+el.dataset.dock])
  if (el.dataset.widget) {
    const w = widgets[el.dataset.widget]
    if (w.full) openSheet({ widget: el.dataset.widget })
    else if (w.tap === 'videos') openSheet({ view: 'videos' })
  }
})

// Holding empty space (or a right click) shows this screen's file, like the phone's hold menu.
let hold
document.addEventListener('pointerdown', e => { if (!e.target.closest('button,.w,#sheet,#demo')) hold = setTimeout(() => openSheet({ file: 'screens/' + kind + '.cue' }), 600) })
for (const ev of ['pointerup', 'pointercancel', 'pointermove']) document.addEventListener(ev, () => clearTimeout(hold))
document.addEventListener('contextmenu', e => { if (!e.target.closest('#demo')) { e.preventDefault(); openSheet({ file: 'screens/' + kind + '.cue' }) } })

// The remote: arrows move to the nearest thing in that direction, OK presses, Back closes.
function focus (el, still) {
  if (!el) return
  for (const f of document.querySelectorAll('.focus')) f.classList.remove('focus')
  el.classList.add('focus')
  el.focus({ preventScroll: true })
  if (still) return
  // Bring the whole row into view with its heading, then the card within its row.
  const shelf = el.closest('.shelf')
  if (shelf) shelf.scrollIntoView({ block: 'nearest', behavior: 'smooth' })
  el.scrollIntoView({ block: 'nearest', inline: 'nearest', behavior: 'smooth' })
}

const DIRS = { ArrowLeft: [-1, 0], ArrowRight: [1, 0], ArrowUp: [0, -1], ArrowDown: [0, 1], Left: [-1, 0], Right: [1, 0], Up: [0, -1], Down: [0, 1] }
document.addEventListener('keydown', e => {
  if (e.key === 'Escape' || e.key === 'Backspace' || e.keyCode === 10009) { if (sheet) { e.preventDefault(); closeSheet() } return }
  const dir = DIRS[e.key]
  if (!dir) return
  const scope = sheet ? $('#sheet') : $('#screen')
  const here = document.activeElement && scope.contains(document.activeElement) ? document.activeElement : null
  const all = [].slice.call(scope.querySelectorAll('[data-f]'))
  e.preventDefault()
  if (!here) return focus(all[0])
  const a = here.getBoundingClientRect()
  const ax = a.left + a.width / 2
  const ay = a.top + a.height / 2
  let best = null
  let bestScore = Infinity
  for (const el of all) {
    if (el === here) continue
    const b = el.getBoundingClientRect()
    const dx = b.left + b.width / 2 - ax
    const dy = b.top + b.height / 2 - ay
    const along = dx * dir[0] + dy * dir[1]
    if (along <= 1) continue
    const score = along + Math.abs(dx * dir[1] + dy * dir[0]) * 3
    if (score < bestScore) { bestScore = score; best = el }
  }
  if (best) focus(best)
})
document.addEventListener('focusin', e => {
  if (!e.target.matches('[data-f]')) return
  for (const f of document.querySelectorAll('.focus')) if (f !== e.target) f.classList.remove('focus')
  e.target.classList.add('focus')
})

// A TV browser that steers a cursor: hovering is the same as the remote's focus, without
// moving the page under the cursor.
// A row's ‹ shows once it has moved along, its › while there's more.
function ends () {
  for (const row of document.querySelectorAll('.shelf .cards')) {
    row.parentNode.classList.toggle('start', row.scrollLeft < 4)
    row.parentNode.classList.toggle('end', row.scrollLeft + row.clientWidth > row.scrollWidth - 4)
  }
}
document.addEventListener('scroll', ends, true)
document.addEventListener('mousemove', () => { if (!document.body.classList.contains('pointer')) { document.body.classList.add('pointer'); ends() } })
document.addEventListener('keydown', () => document.body.classList.remove('pointer'), true)
document.addEventListener('click', e => {
  const n = e.target.closest('[data-nudge]')
  if (!n) return
  const row = n.parentNode.querySelector('.cards')
  row.scrollBy({ left: +n.dataset.nudge * row.clientWidth * 0.8, behavior: 'smooth' })
})
document.addEventListener('mouseover', e => {
  const el = e.target.closest('[data-f]')
  if (el && !el.classList.contains('focus')) focus(el, true)
})

addEventListener('hashchange', start)
start()
