<script setup lang="ts">
import { changeGridSize, followGridLink, type GridPagerProps } from '../contract.ts'

defineProps<GridPagerProps>()
</script>

<template>
  <nav class="datagrid-pagination flint-pagination" :aria-label="label ?? 'Pagination'">
    <label v-if="pager.sizes?.length">{{ sizeLabel ?? 'Rows per page' }}
      <select :value="pageSize" :disabled="busy"
        @change="changeGridSize(($event.target as HTMLSelectElement).selectedOptions[0]?.dataset.url ?? '', onNavigate)">
        <option v-for="choice in pager.sizes" :key="choice.size" :value="choice.size" :data-url="choice.url">{{ choice.size }}</option>
      </select>
    </label>
    <template v-for="item in [
      { url: pager.first, label: restartLabel ?? 'First page' },
      { url: pager.previous, label: previousLabel ?? 'Previous' }
    ]" :key="item.label">
      <template v-if="item.url">
        <span v-if="busy" aria-disabled="true">{{ item.label }}</span>
        <a v-else :href="item.url" @click="followGridLink($event, item.url!, onNavigate)">{{ item.label }}</a>
      </template>
    </template>
    <span v-for="(item, index) in pager.links" :key="item.label ?? 'gap-' + index">
      <span v-if="item.active" aria-current="page">{{ item.label }}</span>
      <span v-else-if="!item.url" aria-hidden="true">…</span>
      <span v-else-if="busy" aria-disabled="true">{{ item.label }}</span>
      <a v-else :href="item.url" @click="followGridLink($event, item.url!, onNavigate)">{{ item.label }}</a>
    </span>
    <template v-if="pager.next">
      <span v-if="busy" aria-disabled="true">{{ nextLabel ?? 'Next' }}</span>
      <a v-else :href="pager.next" @click="followGridLink($event, pager.next!, onNavigate)">{{ nextLabel ?? 'Next' }}</a>
    </template>
  </nav>
</template>
