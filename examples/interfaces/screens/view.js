// Draws a widget's view (the same components the phone draws: Column, Row,
// Text, Bar, List, Button, App) into HTML, bound to live data.

const esc = s => String(s == null ? '' : s).replace(/[&<>"']/g, c => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]))

// at finds a path: "/lights/on" from the top, "name" from the list item.
function at (path, root, item) {
  const parts = String(path).split('/').filter(Boolean)
  let v = path.startsWith('/') ? root : item
  for (const p of parts) v = v == null ? undefined : v[p]
  return v
}

// value is a plain value, {path}, or text with {paths} in it.
export function value (v, root, item) {
  if (v && typeof v === 'object' && v.path != null) return at(v.path, root, item)
  if (typeof v === 'string' && v.includes('{')) return v.replace(/\{([^}]+)\}/g, (_, p) => { const x = at(p, root, item); return x == null ? '' : x })
  return v
}

const actions = []

// draw returns the HTML for one view. Buttons carry an index into `actions`,
// so a click finds its event with the values it had when drawn.
export function draw (view, root) {
  const byId = {}
  for (const c of view.components || []) byId[c.id] = c
  const one = (id, item) => {
    const c = byId[id]
    if (!c) return ''
    if ('show' in c && !value(c.show, root, item)) return ''
    if ('hide' in c && value(c.hide, root, item)) return ''
    const kids = () => {
      const ch = c.children
      if (Array.isArray(ch)) return ch.map(k => one(k, item)).join('')
      if (ch && ch.componentId) return (at(ch.path, root, item) || []).map(it => one(ch.componentId, it)).join('')
      return ''
    }
    switch (c.component) {
      case 'Column': case 'List': return `<div class="col">${kids()}</div>`
      case 'Row': return `<div class="row${c.align === 'between' ? ' between' : ''}">${kids()}</div>`
      case 'Text': return `<p class="t-${esc(c.style || 'body')}">${esc(value(c.text, root, item))}</p>`
      case 'Bar': return `<div class="bar"><i style="width:${Math.round((value(c.value, root, item) || 0) * 100)}%"></i></div>`
      case 'Button': {
        const ev = c.action && c.action.event
        const ctx = {}
        if (ev) for (const k in ev.context || {}) ctx[k] = value(ev.context[k], root, item)
        actions.push({ name: ev && ev.name, ctx })
        return `<button class="b" data-f data-act="${actions.length - 1}">${esc(value(c.label, root, item))}</button>`
      }
      case 'App': return ''
      default: return kids()
    }
  }
  return one(view.root)
}

export const action = i => actions[i]

// reset forgets the buttons of the last drawing; call it before drawing again.
export const reset = () => { actions.length = 0 }
