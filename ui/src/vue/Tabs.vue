<script setup lang="ts">
import { computed, ref, useId } from 'vue'
import Badge from './Badge.vue'

export interface TabItem {
  key: string
  label: string
  badge?: string | number
  disabled?: boolean
}

const props = defineProps<{
  items: readonly TabItem[]
  modelValue?: string
  activeKey?: string
  defaultKey?: string
  label?: string
}>()

const emit = defineEmits<{ 'update:modelValue': [key: string]; change: [key: string] }>()
const baseId = useId()
const uncontrolled = ref(props.defaultKey ?? props.items[0]?.key ?? '')
const currentKey = computed(() => props.modelValue ?? props.activeKey ?? uncontrolled.value)
const activeItem = computed(() =>
  props.items.find(item => item.key === currentKey.value && !item.disabled)
  ?? props.items.find(item => !item.disabled)
  ?? props.items[0],
)
const tabRefs = ref<Array<HTMLButtonElement | null>>([])

function select(key: string) {
  if (props.modelValue === undefined && props.activeKey === undefined) uncontrolled.value = key
  emit('update:modelValue', key)
  emit('change', key)
}

function handleKeyDown(event: KeyboardEvent) {
  const enabled = props.items.map((item, idx) => ({ item, idx })).filter(({ item }) => !item.disabled)
  if (!enabled.length) return
  const currentPos = enabled.findIndex(({ item }) => item.key === activeItem.value?.key)
  let targetPos = -1
  if (event.key === 'ArrowRight') targetPos = (currentPos + 1) % enabled.length
  else if (event.key === 'ArrowLeft') targetPos = (currentPos - 1 + enabled.length) % enabled.length
  else if (event.key === 'Home') targetPos = 0
  else if (event.key === 'End') targetPos = enabled.length - 1
  if (targetPos < 0) return
  event.preventDefault()
  const target = enabled[targetPos]!
  select(target.item.key)
  tabRefs.value[target.idx]?.focus()
}
</script>

<template>
  <div v-if="items.length">
    <div role="tablist" :aria-label="label" class="flint-form-tabs" @keydown="handleKeyDown">
      <button
        v-for="(item, index) in items"
        :key="item.key"
        :ref="el => { tabRefs[index] = el as HTMLButtonElement | null }"
        type="button"
        role="tab"
        :id="`${baseId}-tab-${index}`"
        :aria-controls="`${baseId}-panel-${index}`"
        :aria-selected="item.key === activeItem?.key"
        :tabindex="item.key === activeItem?.key ? 0 : -1"
        :disabled="item.disabled"
        @click="select(item.key)"
      >
        {{ item.label }}
        <template v-if="item.badge !== undefined"> <Badge>{{ item.badge }}</Badge></template>
      </button>
    </div>
    <div
      v-for="(item, index) in items"
      :key="item.key"
      :id="`${baseId}-panel-${index}`"
      role="tabpanel"
      :aria-labelledby="`${baseId}-tab-${index}`"
      :hidden="item.key !== activeItem?.key"
      class="flint-tabpanel"
    >
      <template v-if="item.key === activeItem?.key">
        <slot :name="`tab-${item.key}`" :item="item">
          <slot :item="item" />
        </slot>
      </template>
    </div>
  </div>
</template>
