// Lightweight zero-dependency code tokenizer for json, yaml, sql, go, ts, html, sh.

export type CodeTokenKind = 'plain' | 'keyword' | 'string' | 'number' | 'comment' | 'key' | 'tag'

export interface CodeToken {
  kind: CodeTokenKind
  text: string
}

const KEYWORDS: Record<string, ReadonlySet<string>> = {
  go: new Set(['package', 'import', 'func', 'type', 'struct', 'interface', 'return', 'if', 'else', 'for', 'range', 'switch', 'case', 'default', 'var', 'const', 'nil', 'true', 'false', 'defer', 'go', 'chan', 'select', 'map']),
  ts: new Set(['import', 'export', 'from', 'const', 'let', 'var', 'function', 'return', 'if', 'else', 'for', 'of', 'in', 'switch', 'case', 'default', 'type', 'interface', 'async', 'await', 'new', 'true', 'false', 'null', 'undefined']),
  sql: new Set(['SELECT', 'FROM', 'WHERE', 'INSERT', 'INTO', 'VALUES', 'UPDATE', 'SET', 'DELETE', 'JOIN', 'LEFT', 'RIGHT', 'INNER', 'ON', 'AND', 'OR', 'NOT', 'IN', 'IS', 'NULL', 'ORDER', 'BY', 'GROUP', 'LIMIT', 'OFFSET', 'AS', 'CREATE', 'TABLE', 'INDEX']),
  sh: new Set(['if', 'then', 'else', 'fi', 'for', 'in', 'do', 'done', 'case', 'esac', 'export', 'local', 'return', 'exit', 'true', 'false', 'set']),
  yaml: new Set(['true', 'false', 'null', 'yes', 'no']),
  json: new Set(['true', 'false', 'null']),
}

export function tokenizeCodeLine(line: string, language = ''): CodeToken[] {
  const lang = language.toLowerCase()
  const tokens: CodeToken[] = []
  let i = 0
  let plain = ''
  const flush = () => {
    if (plain) {
      tokens.push({ kind: 'plain', text: plain })
      plain = ''
    }
  }

  while (i < line.length) {
    // Line comments
    if (
      ((lang === 'go' || lang === 'ts') && line.startsWith('//', i)) ||
      (lang === 'sql' && line.startsWith('--', i)) ||
      ((lang === 'yaml' || lang === 'sh') && line[i] === '#')
    ) {
      flush()
      tokens.push({ kind: 'comment', text: line.slice(i) })
      return tokens
    }

    // HTML tags
    if (lang === 'html' && line[i] === '<') {
      const end = line.indexOf('>', i + 1)
      if (end > i) {
        flush()
        tokens.push({ kind: 'tag', text: line.slice(i, end + 1) })
        i = end + 1
        continue
      }
    }

    // Quoted strings
    if (line[i] === '"' || line[i] === "'" || (lang === 'go' && line[i] === '`')) {
      const quote = line[i]!
      let j = i + 1
      while (j < line.length) {
        if (line[j] === '\\' && quote !== '`') {
          j += 2
          continue
        }
        if (line[j] === quote) {
          j++
          break
        }
        j++
      }
      flush()
      const text = line.slice(i, j)
      const isJsonKey = lang === 'json' && /^\s*:/.test(line.slice(j))
      tokens.push({ kind: isJsonKey ? 'key' : 'string', text })
      i = j
      continue
    }

    // YAML keys at start of line
    if (lang === 'yaml' && i === 0) {
      const m = /^(\s*[A-Za-z0-9_.-]+)(?=:)/.exec(line)
      if (m) {
        flush()
        tokens.push({ kind: 'key', text: m[1]! })
        i = m[1]!.length
        continue
      }
    }

    // Numbers
    if (/[0-9]/.test(line[i]!) && (i === 0 || !/[A-Za-z0-9_]/.test(line[i - 1]!))) {
      let j = i
      while (j < line.length && /[0-9._]/.test(line[j]!)) j++
      flush()
      tokens.push({ kind: 'number', text: line.slice(i, j) })
      i = j
      continue
    }

    // Identifiers / keywords
    if (/[A-Za-z_]/.test(line[i]!)) {
      let j = i
      while (j < line.length && /[A-Za-z0-9_]/.test(line[j]!)) j++
      const word = line.slice(i, j)
      const set = KEYWORDS[lang]
      const matched = set && (set.has(word) || (lang === 'sql' && set.has(word.toUpperCase())))
      if (matched) {
        flush()
        tokens.push({ kind: 'keyword', text: word })
      } else {
        plain += word
      }
      i = j
      continue
    }

    plain += line[i]
    i++
  }

  flush()
  return tokens
}

export function tokenizeCode(source: string, language = ''): CodeToken[][] {
  return source.replaceAll('\r\n', '\n').split('\n').map(line => tokenizeCodeLine(line, language))
}

export function insertCodeTab(
  value: string,
  selectionStart: number,
  selectionEnd: number,
  indent = '  ',
): { value: string; cursor: number } {
  const next = value.slice(0, selectionStart) + indent + value.slice(selectionEnd)
  return { value: next, cursor: selectionStart + indent.length }
}
