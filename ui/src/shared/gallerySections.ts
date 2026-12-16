import type { StandaloneSectionOptions } from './sectionEditor.ts'

// Each mounted example owns its own server substitute. No request touches a real record.
export function gallerySection(key: string, initial: string, required: string) {
  let version = 1
  let value = initial
  const current = () => ({ values: { value }, version: String(version) })
  const options: StandaloneSectionOptions = {
    async load() { return { status: 200, data: current() } },
    async save(request) {
      await new Promise(resolve => setTimeout(resolve, 300))
      if (request.version !== String(version)) return { status: 409, data: current() }
      const next = String(request.values.value ?? '').trim()
      if (!next) return { status: 422, data: { errors: { value: required } } }
      value = next
      version++
      return { status: 200, data: current() }
    },
  }
  return {
    initial: { key, saveUrl: '', snapshot: '1', values: { value } },
    options,
    simulateChange() { value = initial + ' · ' + ++version },
  }
}
