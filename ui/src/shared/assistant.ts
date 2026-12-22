import { panelRequest } from './panelRequest.ts'

export interface Assistant {
  draftURL: string
  applyURL: string
  tools: { resource: string, field: string, task: string, locales?: string[], canApply?: boolean }[]
}

type Draft = { text: string, version?: string, changes?: { before: unknown, after: unknown }[] }
export function createAssistant(config: Assistant, changed: () => void) {
  let tool = 0
  let id = ''
  let locale = config.tools[0]?.locales?.[0] ?? ''
  let result: Draft | undefined
  let pending: AbortController | undefined
  let message = ''
  function state() {
    return { tool, id, locale, result, busy: !!pending, message, current: config.tools[tool] }
  }
  function reset() {
    pending?.abort()
    pending = undefined
    result = undefined
    message = ''
  }
  function select(index: number, target: string, language = config.tools[index]?.locales?.[0] ?? '') {
    reset()
    tool = index
    id = target
    locale = language
    changed()
  }
  async function submit(apply: boolean) {
    if (pending || !id.trim() || (apply && (!config.tools[tool]?.canApply || !result?.version))) return
    const { resource, field, task } = config.tools[tool]
    const body = { tool: { resource, field, task }, id: id.trim(), locale, ...(apply && { text: result?.text, version: result?.version, confirmed: true }) }
    const request = new AbortController()
    pending = request
    result = undefined
    message = ''
    changed()
    try {
      const { response, data } = await panelRequest<Draft>(apply ? config.applyURL : config.draftURL,
        { method: 'POST', body, signal: request.signal })
      if (request !== pending) return
      if (!response.ok || typeof data?.text !== 'string') throw new Error()
      if (apply) message = 'Changes saved. Reopen the record to see the latest version.'
      else result = data
    } catch {
      if (pending === request) message = apply ? 'Check the record before trying again.' : 'Draft unavailable.'
    } finally {
      if (pending === request) {
        pending = undefined
        changed()
      }
    }
  }
  return { state, reset, select, submit }
}

export interface TranslationTarget {
  config: Assistant
  index: number
  record: string
  locale: string
  sourceLocale: string
  key: string
}

// The Tools list is a hint. The server reads and reauthorizes the saved
// source. Unsaved field values never enter a provider request.
export function translationEditor(target: TranslationTarget, changed: () => void) {
  let draft: string | undefined
  const editor = createAssistant(target.config, changed)
  return {
    get() { return { ...editor.state(), draft } },
    async generate() {
      draft = undefined
      editor.select(target.index, target.record, target.locale)
      await editor.submit(false)
      draft = editor.state().result?.text
      changed()
    },
    change(value: string) { draft = value; changed() },
    cancel() { editor.reset(); draft = undefined; changed() },
    dispose() { editor.reset() },
  }
}
