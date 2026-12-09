<script setup lang="ts">
import { computed, type Component } from 'vue'
import registry from 'virtual:flint-slots'

import type { ShellProps } from '../shared/contracts.ts'
import { settingsSectionTitle } from '../shared/settings.ts'
import BrandEditor from './BrandEditor.vue'
import SettingsFrame from './SettingsFrame.vue'

const props = defineProps<ShellProps>()
const slots = registry as Record<string, Component | undefined>
const sectionItems = computed(() => (props.settingsItems ?? []).filter(item => item.group === props.settingsSection))
</script>

<template>
  <SettingsFrame v-bind="props" :title="settingsSection ? settingsSectionTitle(settingsSection) : 'Settings'">
      <section v-if="settingsSection" class="flint-panel flint-section" aria-labelledby="flint-settings-section">
        <div class="flint-settings-controls">
          <template v-for="item in sectionItems" :key="item.id">
            <component :is="slots[item.component]" v-if="item.component" v-bind="props"
                       :setting="item" :data="slotProps?.[item.id]" />
          </template>
        </div>
        <BrandEditor v-if="settingsSection === 'appearance'" :brand="brand" />
      </section>
  </SettingsFrame>
</template>
