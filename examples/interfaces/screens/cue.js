// The part of CUE that Boldly's files use, read into plain values: `key: value`
// with no outer braces, nested {} and [], "text", numbers, true/false/null,
// // comments, commas or new lines between fields, and the `a: b: c` shorthand.
// Same subset as the launcher's Cue.kt. JSON is CUE too, so JSON reads here.

export function parse (src) {
  let i = 0
  const n = src.length

  const fail = what => { throw new Error(`${what} at line ${src.slice(0, i).split('\n').length}`) }

  function gap () {
    for (;;) {
      while (i < n && /[\s,]/.test(src[i])) i++
      if (src.startsWith('//', i)) { while (i < n && src[i] !== '\n') i++; continue }
      return
    }
  }

  function text () {
    i++
    let out = ''
    while (i < n && src[i] !== '"') {
      if (src[i] === '\\') {
        const c = src[++i]
        out += c === 'n' ? '\n' : c === 't' ? '\t' : c === 'u' ? String.fromCharCode(parseInt(src.substr(i + 1, 4), 16)) : c
        if (c === 'u') i += 4
      } else out += src[i]
      i++
    }
    if (src[i++] !== '"') fail('unfinished text')
    return out
  }

  function label () {
    if (src[i] === '"') return text()
    const m = /^[A-Za-z_$#][\w$#-]*/.exec(src.slice(i, i + 200))
    if (!m) fail('expected a name')
    i += m[0].length
    return m[0]
  }

  function value () {
    gap()
    const c = src[i]
    if (c === '{') { i++; const o = fields('}'); i++; return o }
    if (c === '[') {
      i++
      const list = []
      for (gap(); src[i] !== ']'; gap()) { if (i >= n) fail('unfinished list'); list.push(value()) }
      i++
      return list
    }
    if (c === '"') return text()
    const m = /^(-?\d+(\.\d+)?([eE][+-]?\d+)?|true|false|null)/.exec(src.slice(i, i + 40))
    if (!m) fail('expected a value')
    i += m[0].length
    return JSON.parse(m[0])
  }

  // fields reads `key: value` pairs until `end` (or the end of the file).
  function fields (end) {
    const o = {}
    for (gap(); i < n && src[i] !== end; gap()) {
      let at = o
      let key = label()
      gap()
      if (src[i++] !== ':') fail('expected ":"')
      // a: b: c is a: {b: c}
      for (;;) {
        gap()
        const save = i
        if (src[i] === '{' || src[i] === '[' || !/["A-Za-z_$#]/.test(src[i])) break
        try {
          const k = label(); gap()
          if (src[i] !== ':') { i = save; break }
          i++
          at = (at[key] = at[key] && typeof at[key] === 'object' ? at[key] : {})
          key = k
        } catch { i = save; break }
      }
      const v = value()
      at[key] = at[key] && typeof at[key] === 'object' && v && typeof v === 'object' && !Array.isArray(v) ? { ...at[key], ...v } : v
    }
    if (end && src[i] !== end) fail(`expected "${end}"`)
    return o
  }

  return fields(null)
}
