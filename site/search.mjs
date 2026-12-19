// Match headings and identifiers first. An edition's plain text is requested
// once, on demand. No search request leaves the site.
export function sections(url, source, headings) {
  const lines = source.split('\n')
  const parents = []
  return headings.map(({ level, id, line, text }, i) => {
    parents.length = level - 1
    const group = parents.filter(Boolean).join(' › ')
    parents.push(text)
    const body = lines.slice(line, (headings[i + 1]?.line ?? lines.length + 1) - 1).join('\n')
      .replace(/<!--[\s\S]*?-->/g, '')
      .replace(/^```.*$/gm, '')
      .replace(/!?\[([^\]]*)\]\([^)]+\)/g, '$1')
      .replace(/[`|]/g, ' ').replace(/\s+/g, ' ').trim()
    return { url: level === 1 ? url : url + '#' + id, title: text, group, body }
  })
}

export function search(entries, query) {
  const phrase = query.trim().toLowerCase()
  const words = [...new Set(phrase.split(/[\s.]+/).filter(Boolean))]
  if (!words.length) return []
  const hits = []
  for (const entry of entries) {
    const title = entry.title.toLowerCase()
    const group = entry.group.toLowerCase()
    const body = entry.body.toLowerCase()
    if (!words.every(w => title.includes(w) || group.includes(w) || body.includes(w))) continue

    // Avoid returning every symbol in a package for a package name alone.
    if (!words.some(w => title.includes(w) || body.includes(w))) continue
    const name = group.split(' › ')[0] + '.' + title
    let score = title === phrase || name === phrase ? 100 : title.includes(phrase) ? 60 : 0
    for (const word of words) score += title.includes(word) ? 8 : body.includes(word) ? 2 : 1
    if (body.includes(phrase)) score += 4
    if (!group) score += 2
    hits.push({ entry, score })
  }
  return hits.sort((a, b) => b.score - a.score).slice(0, 16).map(({ entry }) => {
    const lower = entry.body.toLowerCase()
    const offset = Math.min(...words.map(w => lower.indexOf(w)).filter(i => i >= 0))
    const start = Number.isFinite(offset) && offset > 42
      ? entry.body.lastIndexOf(' ', offset - 30) + 1 : 0
    const end = start + 175
    const excerpt = (start ? '…' : '') + entry.body.slice(start, end) + (entry.body.length > end ? '…' : '')
    return { ...entry, excerpt }
  })
}
