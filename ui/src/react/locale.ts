import { useSyncExternalStore } from 'react'

import { currentLocale, translate, type Parameters } from '../shared/locale.ts'

export function useLocale() {
  const state = useSyncExternalStore(currentLocale.subscribe, currentLocale.getState)
  return { ...state, t: (message: string, parameters?: Parameters) => translate(state.language, message, parameters) }
}
