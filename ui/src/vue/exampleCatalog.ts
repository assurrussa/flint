import type { Component } from 'vue'

export { sources } from '../shared/exampleSources.ts'
export const previews = import.meta.glob<Component>(['../shared/examples/*.vue', '!../shared/examples/Button.vue'], {
  eager: true, import: 'default',
})
