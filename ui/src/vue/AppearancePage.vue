<script setup lang="ts">
import { appearanceURL } from '../shared/appearance.ts'
import type { ShellProps } from '../shared/contracts.ts'
import BrandEditor from './BrandEditor.vue'
import AppearanceSetting from './AppearanceSetting.vue'
import { useLocale } from './locale.ts'
import Shell from './Shell.vue'
import ThemeSetting from './ThemeSetting.vue'

const props = defineProps<ShellProps>()
const { t } = useLocale()
</script>

<template>
  <Shell v-bind="props" :title="t('Appearance')" :active="appearanceURL">
    <header class="flint-heading"><h1>{{ t('Appearance') }}</h1></header>
    <div class="flint-appearance">
      <section v-if="themeUrl" class="flint-panel flint-section" aria-labelledby="personal-settings">
        <h2 id="personal-settings">{{ t('Personal settings') }}</h2>
        <ThemeSetting :theme-url="themeUrl" />
      </section>
      <section class="flint-panel flint-section" aria-labelledby="project-settings">
        <h2 id="project-settings">{{ t('Project appearance') }}</h2>
        <AppearanceSetting />
        <BrandEditor :brand="brand" />
      </section>
    </div>
  </Shell>
</template>
