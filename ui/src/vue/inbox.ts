import { shallowRef, watch, type ComputedRef, type InjectionKey } from 'vue'

import type { InboxController } from '../shared/inbox.ts'

export const notificationHistory: InjectionKey<ComputedRef<InboxController>> = Symbol('flint.notificationHistory')

export function useInbox(controller: () => InboxController) {
  const state = shallowRef(controller().getState())
  watch(controller, (active, _, cleanup) => {
    state.value = active.getState()
    cleanup(active.subscribe(() => { state.value = active.getState() }))
  }, { immediate: true })
  return state
}
