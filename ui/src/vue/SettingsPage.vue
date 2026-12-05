<script setup lang="ts">
import { Link } from '@inertiajs/vue3'
import { computed, type Component } from 'vue'
import registry from 'virtual:flint-slots'

import type { ShellProps } from '../shared/contracts.ts'
import { settingsSectionTitle } from '../shared/settings.ts'
import '../shared/settings.css'
import Icon from './Icon.vue'
import { useLocale } from './locale.ts'
import BrandEditor from './BrandEditor.vue'
import SettingsNavigation from './SettingsNavigation.vue'
import Shell from './Shell.vue'

const props = defineProps<ShellProps>()
const { t } = useLocale()
const slots = registry as Record<string, Component | undefined>
const sectionItems = computed(() => (props.settingsItems ?? []).filter(item => item.group === props.settingsSection))
</script>

<template>
  <Shell v-bind="props" :title="t('Settings')">
    <header class="flint-heading">
      <h1>{{ t('Settings') }}</h1>
      <Link v-if="profile" class="flint-button flint-button-secondary flint-settings-back" :href="profile.profileUrl">
        <Icon name="back" />{{ t('Back to profile') }}
      </Link>
    </header>
    <div class="flint-settings">
      <SettingsNavigation v-bind="props" />
      <section v-if="settingsSection" class="flint-panel flint-section" aria-labelledby="flint-settings-section">
        <h2 id="flint-settings-section">{{ t(settingsSectionTitle(settingsSection)) }}</h2>
        <div class="flint-settings-controls">
          <template v-for="item in sectionItems" :key="item.id">
            <component :is="slots[item.component]" v-if="item.component" v-bind="props"
                       :setting="item" :data="slotProps?.[item.id]" />
          </template>
        </div>
        <BrandEditor v-if="settingsSection === 'appearance'" :brand="brand" />
      </section>
    </div>
  </Shell>
</template>
