// Also used by the production browser smoke test. Emulate Pages' project
// subdirectory and extensionless HTML resolution without an external server.
import { createServer } from 'node:http'
import { existsSync, readFileSync, statSync } from 'node:fs'
import { extname, resolve, sep } from 'node:path'

const mime = {
  '.js': 'text/javascript', '.css': 'text/css', '.html': 'text/html', '.json': 'application/json',
  '.png': 'image/png', '.svg': 'image/svg+xml', '.woff2': 'font/woff2', '.xml': 'application/xml',
  '.txt': 'text/plain', '.md': 'text/markdown',
}

export async function preview(port = 0) {
  const dir = resolve('dist')
  const server = createServer((request, response) => {
    try {
      const path = decodeURIComponent(new URL(request.url, 'http://localhost').pathname)
      if (path.startsWith('/flint/')) {
        const name = resolve(dir, path.slice(7) + (path.endsWith('/') ? 'index.html' : ''))
        for (const file of [name, name + '.html']) {
          if (!file.startsWith(dir + sep) || !existsSync(file) || !statSync(file).isFile()) continue
          response.setHeader('Content-Type', mime[extname(file)] || 'application/octet-stream')
          return response.end(readFileSync(file))
        }
      }
    } catch {
      response.writeHead(400).end()
      return
    }
    response.writeHead(404).end()
  })
  await new Promise((start, reject) => server.once('error', reject).listen(port, '127.0.0.1', start))
  const url = 'http://127.0.0.1:' + server.address().port + '/flint/'
  return { url, server }
}

if (import.meta.main) console.log((await preview(Number(process.env.PORT || 4173))).url)
