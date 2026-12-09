<script setup lang="ts">
import { watchPostEffect } from 'vue'

import type { AccountSecurityView } from '../shared/accountSecurity.ts'
import type { ShellProps } from '../shared/contracts.ts'
import { csrfToken } from '../shared/csrf.ts'
import '../shared/security.css'
import SettingsFrame from './SettingsFrame.vue'

const props = defineProps<ShellProps & { accountSecurity: AccountSecurityView, accountSection?: string }>()

watchPostEffect(() => {
  if (props.accountSecurity && window.location.hash === '#confirm-email') document.getElementById('confirm-email')?.scrollIntoView()
})
</script>

<template>
  <SettingsFrame v-bind="props" :title="accountSection === 'account' ? 'Account' : 'Security'"
                 :account-section="accountSection ?? 'security'">
    <section class="flint-security-content" aria-labelledby="flint-settings-section">
      <div class="security-account">
        <p v-if="accountSecurity.message" class="security-message" role="status">{{ accountSecurity.message }}</p>
        <p v-if="accountSecurity.lockedMessage" class="security-message">{{ accountSecurity.lockedMessage }}
          <a :href="accountSecurity.loginUrl">{{ accountSecurity.loginLabel }}</a>
        </p>
        <section v-for="section in accountSecurity.sections" :key="section.id" class="security-section" :aria-labelledby="section.id">
          <h2 :id="section.id">{{ section.title }}</h2>
          <p v-for="(paragraph, index) in section.text" :key="paragraph"
             :class="{ 'security-current-email': section.id === 'security-email-heading' && index === 0 }">{{ paragraph }}</p>
          <form v-if="section.buttons?.length" class="security-form" method="post" :action="accountSecurity.action">
            <input type="hidden" name="_token" :value="csrfToken()" autocomplete="off">
            <label v-for="input in section.inputs" :key="input.name">{{ input.label }}
              <input :name="input.name" :type="input.type" :autocomplete="input.autocomplete" :inputmode="input.inputMode"
                     :minlength="input.min" :maxlength="input.max" required>
            </label>
            <div class="security-actions">
              <button v-for="button in section.buttons" :key="button.action" class="security-action"
                      :class="{ 'security-action--secondary': button.secondary }" name="action" :value="button.action">{{ button.label }}</button>
            </div>
          </form>
        </section>
      </div>
    </section>
  </SettingsFrame>
</template>
