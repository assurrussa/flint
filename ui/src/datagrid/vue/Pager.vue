<script setup lang="ts">
import { computed } from 'vue'
import { followGridLink, gridPageLinks, type GridPagerProps, type GridVisit } from '../contract.ts'

const props = defineProps<GridPagerProps>()
const links = computed(() => gridPageLinks(props.page, props.options, props.navigation))
const more = computed(() => props.options?.style === 'load-more')
const next = computed<GridVisit | undefined>(() => links.value.next && (more.value ? { ...links.value.next, append: true } : links.value.next))
</script>

<template>
  <nav class="datagrid-pagination flint-pagination" :aria-label="label ?? 'Pagination'">
    <label v-if="options?.sizes?.length">{{ sizeLabel ?? 'Rows per page' }}
      <select :value="page.pageSize" :disabled="busy" @change="onVisit({ size: Number(($event.target as HTMLSelectElement).value) })">
        <option v-for="size in options.sizes" :key="size" :value="size">{{ size }}</option>
      </select>
    </label>
    <template v-if="navigation?.restart">
      <a v-if="href && !busy" :href="href({})" @click="followGridLink($event, {}, onVisit)">{{ restartLabel ?? 'First page' }}</a>
      <button v-else type="button" :disabled="busy" @click="onVisit({})">{{ restartLabel ?? 'First page' }}</button>
    </template>
    <template v-if="!more">
      <a v-if="href && !busy && links.previous" :href="href(links.previous)"
         @click="followGridLink($event, links.previous!, onVisit)">{{ previousLabel ?? 'Previous' }}</a>
      <button v-else-if="links.previous || !href" type="button" :disabled="busy || !links.previous"
              @click="links.previous && onVisit(links.previous)">{{ previousLabel ?? 'Previous' }}</button>
    </template>
    <span v-for="(number, index) in links.numbers" :key="number ?? 'gap-' + index">
      <span v-if="number === null" aria-hidden="true">…</span>
      <span v-else-if="number === page.page" aria-current="page">{{ number }}</span>
      <a v-else-if="href && !busy" :href="href({ page: number })"
         @click="followGridLink($event, { page: number as number }, onVisit)">{{ number }}</a>
      <button v-else type="button" :disabled="busy" @click="onVisit({ page: number as number })">{{ number }}</button>
    </span>
    <a v-if="href && !busy && next" :href="href(next)"
       @click="followGridLink($event, next!, onVisit)">{{ more ? (moreLabel ?? 'Load more') : (nextLabel ?? 'Next') }}</a>
    <button v-else-if="next || (!more && !href)" type="button" :disabled="busy || !next"
            @click="next && onVisit(next)">{{ more ? (moreLabel ?? 'Load more') : (nextLabel ?? 'Next') }}</button>
  </nav>
</template>
