import { onScopeDispose, shallowRef, watch } from 'vue'
import { createRelations } from '../shared/relations.ts'
import { useLocale } from './locale.ts'

export function useRelations(url?: string) {
  const { locale } = useLocale()
  const tabs = createRelations(url)
  const manages = shallowRef(tabs.getState())
  onScopeDispose(tabs.subscribe(() => { manages.value = tabs.getState() }))
  watch(() => locale.value.language, () => void tabs.load(), { immediate: true })
  return { manages, refresh: tabs.refresh }
}
