<script setup lang="ts">
import { computed } from 'vue'
import type { ShellProps } from '../shared/contracts.ts'
import { localized } from '../shared/locale.ts'
import { previewText } from '../shared/rolePreview.ts'
import { useLocale } from './locale.ts'
import Shell from './Shell.vue'

const props = defineProps<ShellProps>()
const { t, locale } = useLocale()
const text = (message: string) => previewText(locale.value.language, message, t)
const title = computed(() => localized(locale.value.language, props.rolePreview?.title ?? '', props.rolePreview?.titles))
</script>

<template>
  <Shell v-if="rolePreview" v-bind="props" :title="title">
    <div class="flint-role-banner" role="status">
      <strong>{{ text('Preview as') }}: {{ rolePreview.name }}</strong>
      <a class="flint-button flint-button-secondary" :href="rolePreview.exitUrl">{{ text('Exit preview') }}</a>
    </div>
    <header class="flint-heading"><h1>{{ title }}</h1></header>
    <section class="flint-panel flint-section">
      <p>{{ text('Role grants shown here do not verify access to individual records. No live records are loaded.') }}</p>
      <p v-if="rolePreview.status === 'depends'">{{ text('Depends on application rules') }}</p>
      <ul v-if="rolePreview.actions.length" class="flint-role-permissions">
        <li v-for="action in rolePreview.actions" :key="action.permission">
          <button class="flint-button flint-button-secondary" disabled :title="action.status === 'depends' ? text('Depends on application rules') : undefined">{{ text(action.label) }}</button>
        </li>
      </ul>
    </section>
  </Shell>
</template>
