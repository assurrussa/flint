<script setup lang="ts">
import { panelURL } from '../shared/panelPath.ts'
import { Link, usePage } from '@inertiajs/vue3'
import { computed } from 'vue'

import type { DiagnosticDetails, ErrorProps } from '../shared/contracts.ts'
import { localizedError } from '../shared/locale.ts'
import { useLocale } from './locale.ts'
import Shell from './Shell.vue'

const props = defineProps<ErrorProps>()
const { locale, t } = useLocale()
const page = usePage()
const diagnostic = computed(() => page.flash.flintDiagnostic as DiagnosticDetails | undefined)
const status = computed(() => props.error?.status ?? props.status ?? 500)
const login = computed(() => status.value === 503 && props.error?.loginUrl)
const message = computed(() => {
  if (login.value) return t('Try again in a moment. If this continues, sign in again.')
  const fallback = t(status.value === 403 ? 'Access denied.' : 'The requested page could not be shown.')
  return localizedError(locale.value.language, status.value === 400 ? '' : fallback, props.code ?? props.errorCode) || fallback
})
</script>

<template>
  <Shell v-bind="props" :title="String(status)">
    <header class="flint-heading"><h1>{{ login ? t('We could not verify your SSO session.') : status }}</h1></header>
    <section class="flint-panel flint-section">
      <p>{{ message }}</p>
      <p v-if="error?.requestId">{{ t('Request ID') }} <code>{{ error.requestId }}</code></p>
      <details v-if="diagnostic" class="flint-technical-details" data-flint-diagnostic>
        <summary>{{ t('Technical details') }}</summary>
        <dl>
          <dt>{{ t('Operation') }}</dt><dd>{{ diagnostic.operation }}</dd>
          <dt>{{ t('Error code') }}</dt><dd>{{ diagnostic.code }}</dd>
        </dl>
        <p>{{ diagnostic.reason }}</p>
      </details>
      <div v-if="login" class="flint-actions">
        <a v-if="error?.retryUrl" class="flint-button flint-button-secondary" :href="error.retryUrl">{{ t('Retry') }}</a>
        <a class="flint-button" :href="login">{{ t('Sign in again') }}</a>
      </div>
      <Link v-else class="flint-link-back" :href="resetUrl || dashboardUrl || panelURL('/')">{{ t(resetUrl ? 'Clear filters' : 'Return to dashboard') }}</Link>
    </section>
  </Shell>
</template>
