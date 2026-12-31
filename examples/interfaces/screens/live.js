// Live values for widgets and rows. Served by `boldly serve` (on the Pi), they
// come from capabilities: each source in live.cue is a read, tried for real
// (reads run, acts are held back). Opened anywhere else, made-up values stand
// in so the page can still be seen.

let real = false
let sources = {} // name -> {read, with, every}
const got = {} // name -> last answer, as data
const held = {} // routine -> what it would do
const asked = {} // name -> when it was last answered
let routines = [] // routine names on the Pi

async function call (method, path, body) {
  const res = await fetch(path, { method: method, headers: { 'Content-Type': 'application/json' }, body: body ? JSON.stringify(body) : undefined })
  const out = await res.json()
  if (!res.ok) throw new Error(out.error || res.status)
  return out
}

// connect finds out whether a Boldly engine answers here.
export async function connect (live) {
  sources = live || {}
  try {
    const all = await call('GET', '/actions')
    real = Array.isArray(all)
    routines = all.filter(a => a.kind === 'routine').map(a => a.name)
  } catch (e) { real = false }
  return real
}

export const isReal = () => real

// minutes as people say them: "43 min", "1 h 12 min".
function spoken (m) {
  m = Math.round(m)
  return m >= 60 ? Math.floor(m / 60) + ' h' + (m % 60 ? ' ' + (m % 60) + ' min' : '') : m + ' min'
}

// A title that only says where it sits ("Season 02 E01", "S2E1", "Episode 3", "03") says nothing.
const bare = t => !t || /^(season|series|s)\s*\d+|^(episode|ep|e)\s*\d+\s*$|^\d+$/i.test(t.trim())

// named says what an item is in plain words: an episode by its series, then the
// season and episode, then its own name when it has one.
export function named (m) {
  if (m.type !== 'episode' || !m.series) return { name: m.title, sub: m.year ? String(m.year) : '' }
  const where = m.season || m.episode ? [m.season ? 'Season ' + m.season : '', m.episode ? (m.season ? 'episode ' : 'Episode ') + m.episode : ''].filter(Boolean).join(', ') : ''
  return { name: m.series, sub: [where, own(m)].filter(Boolean).join(' · ') }
}

// own is an episode's own name, without a file name's "Series - S02E01 - " in front
// (as the phone shows it), and nothing when all that's left is its number.
function own (m) {
  let n = (m.title || '').trim()
  const s = m.series.trim()
  if (s && n.toLowerCase().indexOf(s.toLowerCase()) === 0) n = n.slice(s.length).replace(/^[\s\-._·:]+/, '')
  n = n.replace(/^s\d{1,2}\s*[ex]\d{1,3}(-?e\d{1,3})?[\s\-.:_·]*/i, '')
  return bare(n) ? '' : n
}

// read asks a capability for its answer now: media.get, media.list.
export async function read (verb, params) {
  if (!real) return demo.read(verb, params)
  return (await call('POST', '/actions/' + verb + '/try', params || {})).result || {}
}

// shape turns one answer into data a widget can point at: the plugin's own
// result, the rows its manifest describes (label, sub, value, state), and a few
// words worked out once here so every screen says them the same way.
function shape (trial, keep) {
  const r = trial.result || {}
  const items = (trial.view && trial.view.list && trial.view.list.items) || []
  const needs = items.filter(i => i.state === 'warn' || i.state === 'crit')
  const out = Object.assign({}, r, { items: items, count: items.length, needs: needs, says: needs.length ? needs.length + ' needs you' : 'All fine' })
  if (r.media) {
    // keep: {type: ["movie", "series"]} leaves out what a screen doesn't want (photo folders in "New", say).
    const fine = m => !keep || Object.keys(keep).every(k => [].concat(keep[k]).indexOf(m[k]) >= 0)
    out.media = r.media.filter(fine).map(m => {
      const done = m.minutes && m.resume ? m.resume / 60 / m.minutes : 0
      return Object.assign({}, m, {
        name: named(m).name,
        sub: named(m).sub,
        done: done,
        left: done ? spoken(m.minutes * (1 - done)) : ''
      })
    })
  }
  return out
}

// remember keeps the last answers for a screen, so it opens with them next time while it
// asks again; remembered brings them back. Only what's on the screen, in this browser.
export function remember (screen) {
  try { localStorage.setItem('boldly-screens-' + screen, JSON.stringify({ got: got, held: held })) } catch (e) {}
}
export function remembered (screen) {
  if (!real) return false
  try {
    const last = JSON.parse(localStorage.getItem('boldly-screens-' + screen) || 'null')
    if (!last) return false
    Object.assign(got, last.got)
    Object.assign(held, last.held)
    return true
  } catch (e) { return false }
}

// refresh asks every source again (and what each named routine would do).
export async function refresh (names, routineNames, each) {
  if (!real) return
  // Each source is asked again once its `every` has passed; one that fails keeps what it last said.
  const now = Date.now()
  await Promise.all(names.filter(n => sources[n] && !(got[n] && now - (asked[n] || 0) < (sources[n].every || 0))).map(async n => {
    try { got[n] = shape(await call('POST', '/actions/' + sources[n].read + '/try', sources[n].with || {}), sources[n].keep); asked[n] = now } catch (e) { if (!asked[n]) got[n] = null }
    if (each) each() // a quick source shows without waiting for a long one
  }))
  await Promise.all((routineNames || []).filter(n => routines.indexOf(n) >= 0).map(async n => {
    try { held[n] = ((await call('POST', '/actions/' + n + '/try', {})).held || []) } catch (e) { held[n] = [] }
  }))
}

// said is a held act in words: "Switch off Kitchen".
const said = h => h.on ? h.title + ' ' + h.on : h.title

// routine is a routine's title and what it would do now, or null when the Pi has none by that name.
export function routine (name) {
  if (!real) { const r = demo.routines[name]; return r ? { title: r.title, would: r.would() } : null }
  if (routines.indexOf(name) < 0) return null
  return { title: name.replace(/-/g, ' ').replace(/^./, c => c.toUpperCase()), would: (held[name] || []).map(said) }
}

// data is everything a widget path can point at, e.g. /alerts/says.
export function data () {
  const d = new Date()
  const time = { day: d.toLocaleDateString('en-GB', { weekday: 'long' }), date: d.toLocaleDateString('en-GB', { day: 'numeric', month: 'long' }) }
  return Object.assign({ time: time }, real ? got : demo.data())
}

// has says whether a widget's sources all answered, so a widget for something
// the Pi doesn't have (no lights plugin, say) stays off the screen.
export function has (names) {
  const d = data()
  return (names || []).every(n => n === 'time' || d[n])
}

// act does what a button asked, and returns words for the note at the bottom.
export async function act (name, ctx) {
  ctx = ctx || {}
  if (!real) return demo.act(name, ctx)
  try {
    if (name === 'routine') { await call('POST', '/actions/' + ctx.name + '/run', {}); return 'Done' }
    if (name === 'run') { await call('POST', '/actions/' + ctx.verb + '/run', ctx.params || {}); return ctx.done || 'Done' }
  } catch (e) { return 'Couldn’t: ' + e.message }
  return ''
}

// The made-up home, for this page opened away from the Pi.
const demo = (() => {
  const films = [
    ['m1', 'Metropolis', 1927, 72, 0.46], ['m2', 'The General', 1926, 78, 0.52], ['m3', 'Sherlock Jr.', 1924, 45, 0.55],
    ['m4', 'His Girl Friday', 1940, 92, 0], ['m5', 'Nosferatu', 1922, 94, 0], ['m6', 'Charade', 1963, 113, 0],
    ['m7', 'The Kid', 1921, 68, 0], ['m8', 'Night of the Living Dead', 1968, 96, 0]
  ].map(f => ({ id: f[0], title: f[1], name: f[1], year: f[2], minutes: f[3], done: f[4], left: f[4] ? spoken(f[3] * (1 - f[4])) : '' }))
  const lights = [
    { id: 'living', name: 'Living room', on: true, level: 70 }, { id: 'kitchen', name: 'Kitchen', on: true, level: 100 },
    { id: 'hall', name: 'Hall', on: false, level: 0 }, { id: 'porch', name: 'Porch', on: false, level: 0 }
  ]
  const machines = [
    { label: 'Disk is 91% full', value: 'NAS · 16:12', state: 'warn' },
    { label: 'Backup finished, 212 GB', value: 'Pi · 15:40', state: 'ok' },
    { label: 'New Boldly build is ready to install', value: 'Build · 14:05', state: 'ok' }
  ]
  const music = { title: 'Gymnopédie No. 1', artist: 'Erik Satie', playing: false }
  const set = (id, on, level) => { const l = lights.find(x => x.id === id); l.on = on; l.level = on ? (level || l.level || 100) : 0 }
  const routines = {
    'movie-time': { title: 'Movie time', would: () => ['Dim Living room to 15%', 'Switch off Kitchen', 'Pause music'], run: () => { set('living', true, 15); set('kitchen', false); music.playing = false } },
    'lights-low': { title: 'Lights low', would: () => lights.filter(l => l.on).map(l => 'Dim ' + l.name + ' to 30%'), run: () => lights.filter(l => l.on).forEach(l => { l.level = 30 }) },
    'lights-off': { title: 'All lights off', would: () => lights.filter(l => l.on).map(l => 'Switch off ' + l.name), run: () => lights.forEach(l => set(l.id, false)) }
  }
  function soon () {
    const d = new Date()
    const at = (h, m, days) => { const t = new Date(d); t.setDate(t.getDate() + (days || 0)); t.setHours(h, m, 0, 0); return t }
    return [
      { title: 'Bins out', at: at(19, 0) }, { title: 'Dinner with friends', at: at(20, 30), where: 'Old town' },
      { title: 'Football practice', at: at(9, 30, 1), where: 'School field' }
    ].filter(e => e.at > d).map(e => Object.assign(e, { when: (e.at.getDate() === d.getDate() ? '' : 'Tomorrow ') + e.at.toTimeString().slice(0, 5) }))
  }
  return {
    routines: routines,
    read (verb, params) {
      const f = films.find(x => x.id === (params || {}).id)
      return verb === 'media.get' && f ? { mediaItem: Object.assign({ type: 'movie', resume: Math.round(f.done * f.minutes * 60) }, f) } : {}
    },
    data () {
      const events = soon()
      const needs = machines.filter(m => m.state !== 'ok')
      return {
        calendar: { soon: events.slice(0, 3), events: events, empty: !events.length },
        music: Object.assign({}, music, { toggle: music.playing ? 'Pause' : 'Play', none: false, fresh: false }),
        lights: { all: lights.map(l => Object.assign({}, l, { switch: l.on ? (l.level < 100 ? l.level + '%' : 'On') : 'Off' })), on: lights.filter(l => l.on).length },
        resume: { media: films.filter(f => f.done) },
        latest: { media: films.slice(3) },
        alerts: { items: machines, needs: needs, says: needs.length ? needs.length + ' needs you' : 'All fine' }
      }
    },
    act (name, ctx) {
      if (name === 'media') { music.playing = ctx.do === 'toggle' ? !music.playing : true; return music.playing ? 'Playing ' + music.title : 'Paused' }
      if (name === 'run' && ctx.verb === 'light.switch') { const l = lights.find(x => x.id === ctx.id); set(l.id, !l.on); return l.name + ' ' + (l.on ? 'on' : 'off') }
      if (name === 'run' && ctx.verb === 'media.play') return ctx.done || 'Playing'
      if (name === 'routine') { const r = routines[ctx.name]; r.run(); return r.title + ': done' }
      return ''
    }
  }
})()
