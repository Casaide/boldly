// The four questions, over boldly serve. Every interface here uses only these.
async function call(method, path, body) {
  const res = await fetch(path, { method, headers: { 'Content-Type': 'application/json' }, body: body && JSON.stringify(body) })
  const out = await res.json()
  if (!res.ok) throw new Error(out.error)
  return out
}

export const actions = () => call('GET', '/actions')                    // what can I do here?
export const open = name => call('GET', '/actions/' + name)             // what is it made of?
export const tryIt = (name, args) => call('POST', `/actions/${name}/try`, args) // what would it do?
export const run = (name, args) => call('POST', `/actions/${name}/run`, args)    // do it
export const save = (title, line) => call('POST', '/actions', { title, line })  // keep a row as a new action

// views is every view a trial produced: a verb's own, or each step's.
export const views = t => [t.view, ...(t.steps || []).map(s => s.view)].filter(Boolean)

// items is every list item in a trial's views.
export const items = t => views(t).flatMap(v => v.list ? v.list.items : [])

// said is a held act in words: "Water Basil", or "Water (id: basil)" when nothing earlier named it.
export const said = h => h.on ? `${h.title} ${h.on}` : `${h.title}${Object.keys(h.params || {}).length ? ' (' + Object.entries(h.params).map(([k, v]) => `${k}: ${v}`).join(', ') + ')' : ''}`

export const esc = s => String(s ?? '').replace(/[&<>"]/g, c => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' }[c]))
