<script setup lang="ts">
import { Link } from '@inertiajs/vue3'
import { computed, type Component } from 'vue'
import registry from 'virtual:flint-slots'

import type { ShellProps } from '../shared/contracts.ts'
import { localized } from '../shared/locale.ts'
import { settingsNavigation, settingsSectionTitle } from '../shared/settings.ts'
import '../shared/settings.css'
import Icon from './Icon.vue'
import { useLocale } from './locale.ts'
import Shell from './Shell.vue'

const props = defineProps<ShellProps>()
const { locale, t } = useLocale()
const slots = registry as Record<string, Component | undefined>
const groups = computed(() => settingsNavigation(props.settingsItems ?? []))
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
      <nav class="flint-settings-nav" :aria-label="t('Settings')">
        <div v-for="group in groups" :key="group.title" class="flint-settings-group">
          <p>{{ t(group.title) }}</p>
          <ul>
            <li v-for="link in group.links" :key="link.id">
              <Link v-if="link.section" :href="link.url" preserve-state preserve-scroll
                    :aria-current="link.section === settingsSection ? 'page' : undefined">
                {{ t(link.title) }}
              </Link>
              <a v-else :href="link.url">{{ localized(locale.language, link.title, link.titles) }}</a>
            </li>
          </ul>
        </div>
      </nav>
      <section v-if="settingsSection" class="flint-panel flint-section" aria-labelledby="flint-settings-section">
        <h2 id="flint-settings-section">{{ t(settingsSectionTitle(settingsSection)) }}</h2>
        <div class="flint-settings-controls">
          <template v-for="item in sectionItems" :key="item.id">
            <component :is="slots[item.component]" v-if="item.component" v-bind="props"
                       :setting="item" :data="slotProps?.[item.id]" />
          </template>
        </div>
      </section>
    </div>
  </Shell>
</template>
