<script setup lang="ts">
import { h, useTemplateRef, watch, type Component } from 'vue'
import registry from 'virtual:flint-guest-slots'

import { handleDisclosure } from '../shared/disclosure.ts'
import { guestIcons, guestLocales, guestView } from '../shared/guest.ts'

const layout = registry['flint.guest.layout'] as Component | undefined
const { screen, doc, t, csrf, manual, buttonClass, fieldID, fieldLabelID } = guestView()
const light = doc.logoLight || doc.logoDark
const dark = doc.logoDark || doc.logoLight
const locales = guestLocales(screen.utilities)
const currentLocale = locales.find(item => item.code.toLowerCase() === doc.language.toLowerCase())
const shortLang = currentLocale?.shortLabel || doc.language.toUpperCase()
const locale = useTemplateRef<HTMLDetailsElement>('locale')
watch(locale, (element, _, cleanup) => {
  if (element) cleanup(handleDisclosure(element))
})

const Icon = ({ name }: { name: string }) => h('svg', {
  viewBox: '0 0 24 24', width: 20, height: 20, fill: 'none', stroke: 'currentColor',
  'stroke-width': 1.7, 'stroke-linecap': 'round', 'stroke-linejoin': 'round', 'aria-hidden': true, focusable: 'false',
}, [h('path', { d: guestIcons[name] })])
</script>

<template>
  <div class="flint-guest-outlet">
    <component :is="layout ?? 'div'" :class="layout ? undefined : 'auth-page'">
      <nav v-if="screen.utilities" class="auth-utilities" :aria-label="t('Interface')">
        <details v-if="locales.length > 1" ref="locale" class="flint-header-control flint-locale">
          <summary :title="t('Language')" :aria-label="t('Language') + ' ' + shortLang">
            <Icon name="language" />{{ shortLang }}
          </summary>
          <div class="flint-header-menu flint-locale-menu">
            <a v-for="option in locales" :key="option.code" :href="option.url"
               :lang="option.code" :aria-current="option.code.toLowerCase() === doc.language.toLowerCase() ? true : undefined">{{ option.label }}
              <Icon v-if="option.code.toLowerCase() === doc.language.toLowerCase()" name="check" />
            </a>
          </div>
        </details>
        <a class="flint-icon-button" :href="screen.utilities.theme" :aria-label="screen.utilities.themeLabel" :title="screen.utilities.themeLabel">
          <Icon :name="doc.mode" />
        </a>
      </nav>
      <main class="auth-frame" :class="{ 'auth-frame--wide': screen.codes.length }" aria-labelledby="auth-title">
        <header class="auth-heading">
          <div class="auth-brand">
            <template v-if="light"><img class="brand-logo brand-logo-light" :src="light" alt=""><img class="brand-logo brand-logo-dark" :src="dark" alt=""></template>
            <img v-else-if="doc.logo" class="brand-logo" :src="doc.logo" alt="">
            <span v-else class="auth-brand__mark" aria-hidden="true">{{ Array.from(doc.brand)[0] }}</span>
            <span>{{ doc.brand }}</span>
          </div>
          <h1 id="auth-title">{{ screen.title }}</h1>
          <p v-if="screen.summary">{{ screen.summary }}</p>
        </header>
        <div class="auth-card">
          <p v-if="screen.notice" class="auth-notice" role="status">{{ screen.notice }}</p>
          <p v-if="screen.message" class="auth-notice" :role="doc.screen === 'login' || doc.screen === 'setup' ? 'alert' : 'status'">{{ screen.message }}</p>
          <p v-if="screen.info">{{ screen.info }}</p>
          <div v-if="screen.qr" class="auth-qr"><p>{{ t('Scan this QR code with your authenticator app.') }}</p>
            <img class="setup-qr" :src="screen.qr" :alt="t('QR code for your authenticator app')"></div>
          <template v-if="screen.key"><p>{{ t('Enter this setup key in your authenticator and choose a time-based code.') }}</p>
            <div class="auth-key"><code>{{ screen.key }}</code></div></template>
          <div v-if="screen.provider" class="auth-provider">
            <a :href="screen.provider.url" class="auth-button auth-button--sso"><Icon name="sso" />{{ screen.provider.label }}</a>
          </div>
          <form v-for="(form, index) in screen.forms" :key="form.submit" class="auth-form" :class="{ 'auth-provider': form.variant === 'sso' && doc.screen === 'login' }"
                method="post" :action="form.action">
            <input type="hidden" name="_token" :value="csrf" autocomplete="off">
            <template v-for="(value, name) in form.hidden" :key="name"><input v-if="value" type="hidden" :name="name" :value="value"></template>
            <template v-for="field in form.fields" :key="field.name">
              <label :id="fieldLabelID(field.name)" :hidden="field.concealed">{{ field.label }}
                <select v-if="field.choices" :name="field.name">
                  <option v-for="option in field.choices" :key="option.value" :value="option.value">{{ option.label }}</option>
                </select>
                <span v-else class="auth-input-icon">
                  <Icon v-if="field.type === 'email' || field.type === 'password'" :name="field.type" />
                  <input :id="fieldID(field.name)" :name="field.name" :type="field.type ?? 'text'" :autocomplete="field.auto"
                         :placeholder="field.placeholder" :minlength="field.min" :maxlength="field.max" :value="field.value"
                         :aria-describedby="field.hint ? `auth-${index}-${field.name}-hint` : undefined"
                         :required="!field.concealed" spellcheck="false">
                </span>
              </label>
              <small v-if="field.hint" :id="`auth-${index}-${field.name}-hint`" class="auth-field-hint">{{ field.hint }}</small>
            </template>
            <div v-if="form.remember" class="auth-options">
              <label class="auth-checkbox"><input type="checkbox" name="remember" value="1"> {{ form.remember }}</label>
              <a v-if="form.forgot" :href="form.forgot.url">{{ form.forgot.label }}</a>
            </div>
            <button type="submit" :class="buttonClass(form)" :name="form.operation ? 'action' : undefined" :value="form.operation">
              <Icon v-if="form.variant === 'sso'" name="sso" />{{ form.submit }}<Icon v-if="form.variant === 'login'" name="login" />
            </button>
          </form>
          <template v-if="screen.codes.length">
            <p>{{ t('Store these codes privately. Each works once.') }}</p>
            <ul class="auth-codes"><li v-for="code in screen.codes" :key="code"><code>{{ code }}</code></li></ul>
          </template>
          <div v-if="manual || screen.links.length" class="auth-links">
            <a v-if="manual" id="reset-manual-entry" :href="manual.url">{{ manual.label }}</a>
            <a v-for="link in screen.links" :key="link.label" :class="{ 'auth-button': link.button }" :href="link.url">{{ link.label }}</a>
          </div>
        </div>
      </main>
    </component>
  </div>
</template>
