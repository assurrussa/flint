<script setup lang="ts">
import { onScopeDispose, ref } from 'vue'
import { Link } from '@inertiajs/vue3'
import { Alert, Badge, Button, PageHeader, Panel, notify, panelRequest, refreshNavigationBadges, refreshNotificationCenter, type PageProps } from '@assurrussa/flint-vue'
import type { Review } from '../reports'
import '../reports.css'

const props = defineProps<PageProps<Review[]>>()
const rows = ref(props.data.map(row => ({ ...row })))
const pending = ref(false)
let active: AbortController | undefined
onScopeDispose(() => active?.abort())

async function approve(row: Review) {
  if (active || !row.approveUrl) return
  const request = new AbortController()
  active = request
  pending.value = true
  try {
    const result = await panelRequest<{ published: boolean }>(row.approveUrl, { method: 'POST', signal: request.signal })
    if (request.signal.aborted) return
    if (!result.response.ok || !result.data.published) throw new Error()
    row.approveUrl = undefined
    notify({ type: 'success', message: 'Review approved.' })
    refreshNavigationBadges()
    refreshNotificationCenter()
  } catch {
    if (!request.signal.aborted) notify({ type: 'error', message: 'Reload to check the review status.' })
  } finally {
    active = undefined
    pending.value = false
  }
}
</script>

<template>
  <PageHeader :title="page.title" />
  <Alert v-if="!rows.length" tone="info">No reviews yet.</Alert>
  <Panel v-else :padded="false" class="review-queue">
    <table aria-label="Review queue">
      <thead><tr><th>Review</th><th>Author</th><th>Publication</th></tr></thead>
      <tbody>
        <tr v-for="row in rows" :key="row.url">
          <th scope="row"><Link :href="row.url">{{ row.title }}</Link></th>
          <td>{{ row.author }}</td>
          <td>
            <Button v-if="row.approveUrl" :disabled="pending" @click="approve(row)">Approve</Button>
            <Badge v-else tone="success">Published</Badge>
          </td>
        </tr>
      </tbody>
    </table>
  </Panel>
</template>
