import type { ComputedRef, InjectionKey } from 'vue'

import type { ResourceInspection } from '../shared/inspector.ts'

export const inlineInspection: InjectionKey<ComputedRef<ResourceInspection | undefined>> = Symbol('flint.inlineInspection')
