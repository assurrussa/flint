import { onScopeDispose, shallowRef } from 'vue'

import { currentLocale, translate, type Parameters } from '../shared/locale.ts'

export function useLocale() {
  const locale = shallowRef(currentLocale.getState())
  onScopeDispose(currentLocale.subscribe(() => { locale.value = currentLocale.getState() }))
  return { locale, t: (message: string, parameters?: Parameters) => translate(locale.value.language, message, parameters) }
}
