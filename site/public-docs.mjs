import { readdirSync, readFileSync } from 'node:fs'
import { join } from 'node:path'

// Public copy describes Flint on its own. Keep this vocabulary in the test
// harness, outside the manual, site assets and Context7 folders.
const names = [
  'nova', 'filament(?:php)?', 'halogen(?:hq)?', 'moonshine', 'goadmin(?:group)?', 'go-admin',
  'go-admin-team', 'gin-admin', 'react-admin', 'vue-element-admin', 'adminjs', 'adminlte',
  'backpackforlaravel', 'orchid(?:software|\\.systems)?', 'dcat-admin', 'laravel-admin',
  'laravel[- /]backpack', 'laravel[- /]voyager', 'easyadmin(?:bundle)?',
  'sonataadmin(?:bundle)?', 'django[- ]admin', 'refine\\.dev', 'филамент[а-я]*', 'халоген[а-я]*',
]
const foreignPanel = new RegExp('(?<![\\p{L}\\p{N}])(?:' + names.join('|') + ')(?![\\p{L}\\p{N}])', 'iu')

export function checkPublicCopy(label, content) {
  const decoded = content.replace(/(?:%[a-f0-9]{2})+/gi, token => {
    try { return decodeURIComponent(token) } catch { return token }
  }).replace(/&#(x[\da-f]+|\d+);/gi, (token, n) => {
    const value = Number(n.replace(/^x/i, '0x'))
    return value <= 0x10ffff ? String.fromCodePoint(value) : token
  })
  const match = foreignPanel.exec(decoded)
  if (match) {
    const line = decoded.slice(0, match.index).split('\n').length
    throw new Error(label + ':' + line + ' mentions another panel (' + match[0] + ')')
  }
}

export function checkPublicFiles(root, folders, accept) {
  let count = 0
  function walk(path) {
    for (const file of readdirSync(join(root, path), { withFileTypes: true })) {
      if (['.git', 'node_modules', '.cache', '.work', 'test-results'].includes(file.name)) continue
      const name = join(path, file.name)
      if (file.isDirectory()) walk(name)
      else if (file.isFile() && accept.test(name)) {
        checkPublicCopy(name, name + '\n' + readFileSync(join(root, name), 'utf8'))
        count++
      }
    }
  }
  for (const folder of folders) walk(folder)
  return count
}
