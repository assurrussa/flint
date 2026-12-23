<script setup lang="ts">
import { router } from '@inertiajs/vue3'
import { computed, nextTick, onMounted, onScopeDispose, shallowRef, toRaw, watch } from 'vue'

import type { FieldChoice, FormProps } from '../shared/contracts.ts'
import type { NestedEditor } from '../shared/editor.ts'
import { useRelations } from './relations.ts'
import { relationLabel } from '../shared/relations.ts'
import RelationPanel from './RelationPanel.vue'
import { createEditor, editorHasChanges, editorMessage, editorUploadsReady, focusInvalidEditorField, formBreadcrumbs } from '../shared/editor.ts'
import { localized, localizedTitle } from '../shared/locale.ts'
import { panelURL } from '../shared/panelPath.ts'
import { computedField, controlProps, editableRows } from '../shared/repeater.ts'
import Repeater from './Repeater.vue'
import ComputedField from './ComputedField.vue'
import { useLocale } from './locale.ts'
import ConflictNotice from './ConflictNotice.vue'
import EditorField from './EditorField.vue'
import RecordLanguage from './RecordLanguage.vue'
import { invalidLanguage, recordLanguages } from '../shared/recordLanguages.ts'
import Shell from './Shell.vue'
import ShellSlots from './ShellSlots.vue'
import Icon from './Icon.vue'
import ImagePreview from './ImagePreview.vue'
import DataGrid from '../datagrid/vue/DataGrid.vue'
import FieldGroup from './FieldGroup.vue'
import SectionActions from './SectionActions.vue'
import WizardProgress from '../form/vue/WizardProgress.vue'
import WizardActions from '../form/vue/WizardActions.vue'
import { wizardView } from '../shared/wizard.ts'
import '../shared/resourceWizard.css'
import { wholeFormBlocked } from '../shared/sectionEditor.ts'
import { firstInvalidSection, formBackground, formLayout, formSections, hasFormReturnLink, invalidSection, shownSection, manageFormDialog, moveTab, previewField, recordTitle, revealInvalidTab, watchFormTabs, watchPreview } from '../shared/presentation.ts'
import '../shared/list.css'
import '../shared/presentation.css'

const props = defineProps<FormProps & { nested?: NestedEditor }>()
const prefix = props.nested ? 'related-' : ''
const { manages, refresh } = useRelations(props.nested ? undefined : props.relationsUrl)
const editor = createEditor(props, location => router.visit(location), router, props.nested)
const extraChoices = shallowRef<Record<string, FieldChoice[]>>({})
const state = shallowRef(editor.getState())

function fieldControls(field: Parameters<typeof controlProps>[3]) {
  const ctrl = controlProps(props, state.value, editor, field, locale.value.language)
  const added = extraChoices.value[field.key]
  if (!added?.length) return ctrl
  return {
    ...ctrl,
    choices: [...added.filter(c => !ctrl.choices?.some(e => e.value === c.value)), ...(ctrl.choices ?? [])],
  }
}

function addQuickChoice(fieldKey: string, created: { id: string; label: string }) {
  extraChoices.value = {
    ...extraChoices.value,
    [fieldKey]: [{ value: created.id, label: created.label }, ...(extraChoices.value[fieldKey] ?? []).filter(c => c.value !== created.id)],
  }
}
onScopeDispose(editor.subscribe(() => { state.value = editor.getState() }))
const { locale, t } = useLocale()
const title = computed(() => t(props.mode === 'create' ? 'New record' : 'Edit record'))
const message = computed(() => editorMessage(locale.value.language, state.value))
const form = shallowRef<HTMLFormElement | null>(null)
const background = formBackground(toRaw(props.resource))
const page = !background && !props.nested
const saveInHeading = computed(() => page && props.mode === 'edit')
const saveDisabled = computed(() => wholeFormBlocked(state.value) || !!state.value.conflict ||
  !editorHasChanges(props.mode, state.value) || !editorUploadsReady(state.value))
const hasIndependentSections = computed(() => !!state.value.section && Object.keys(state.value.section.base.sections).length > 0)
const saveLabel = computed(() => t(hasIndependentSections.value ? 'Save all changes' : 'Save'))
const closeInsteadOfCancel = computed(() => !!background && !props.nested && hasIndependentSections.value
  && !editorHasChanges(props.mode, state.value) && !state.value.conflict
  && !state.value.section?.pending && !state.value.section?.conflicts.size)
const leaveLabel = computed(() => t(closeInsteadOfCancel.value ? 'Close' : 'Cancel'))
const expanded = shallowRef(false)
const expandLabel = computed(() => t(expanded.value ? 'Restore editor width' : 'Expand editor'))
const strip = shallowRef<HTMLElement>()
watch(strip, (el, _, cleanup) => { if (el) cleanup(watchFormTabs(el)) }, { flush: 'post' })
const container = shallowRef<HTMLElement>()
const heading = computed(() => recordTitle(props.resource, props.record && manages.value.values
  ? { ...props.record, values: { ...props.record.values, ...manages.value.values } } : props.record, state.value.section))
const layout = computed(() => formLayout(props))
const sections = computed(() => formSections(props, locale.value.language, state.value.tus, state.value.values, state.value))
const languages = computed(() => recordLanguages(props.resource.fields, sections.value.flatMap(section => section.fields)))
const contentLocale = shallowRef(languages.value[0])
const inlineOnly = computed(() => !!state.value.section && sections.value.every(tab => tab.groups.every(group => group.inline)))
const selected = shallowRef(sections.value[0]!.key)
const shown = computed(() => sections.value.filter(shownSection))
const wizardPage = computed(() => editor.wizard && wizardView(props, state.value, sections.value, locale.value.language, editor.wizard.move))
const active = computed(() => shown.value.find(section => section.key === (wizardPage.value?.step ?? selected.value)) ?? shown.value[0] ?? sections.value[0]!)
const relation = computed(() => manages.value.relations.find(tab => tab.key === selected.value))
const tabs = computed(() => !wizardPage.value && (shown.value.length > 1 || manages.value.relations.length > 0))
const photo = computed(() => {
  const preview = previewField(props.resource, active.value)
  return !relation.value && !preview?.concealed ? preview : undefined
})
const file = computed(() => photo.value && state.value.files[photo.value.key])
const current = computed(() => photo.value && state.value.values[photo.value.key])
const viewer = shallowRef<InstanceType<typeof ImagePreview>>()
const src = shallowRef('')
const hasAside = computed(() => !props.nested && !!props.slots?.['resource.form.aside']?.length)
const previewAside = computed(() => photo.value && !hasAside.value && !props.hasRelations &&
  !state.value.conflict && (!!src.value || (saveInHeading.value && !!props.deleteUrl)))
watch([file, current], ([chosen, saved], _, cleanup) => {
  const release = watchPreview(chosen, saved, value => { src.value = value })
  if (release) cleanup(release)
}, { immediate: true })
let dispose: (() => void) | undefined
let disposeValidation: (() => void) | undefined
onMounted(() => {
  if (form.value) disposeValidation = revealInvalidTab(form.value, key => { selected.value = key })
  if (container.value instanceof HTMLDialogElement) dispose = manageFormDialog(container.value, { ...props, resource: toRaw(props.resource) }, editor.dismiss, router)
})
onScopeDispose(() => {
  disposeValidation?.()
  dispose?.()
})
let focusedValidation = 0
watch(state, (next) => {
  if (!next.busy && next.validation > focusedValidation && form.value) {
    focusedValidation = next.validation
    const problem = firstInvalidSection(sections.value, next)
    const requiredLocale = invalidLanguage(problem, next)
    if (requiredLocale) contentLocale.value = requiredLocale
    if (problem && editor.wizard) editor.wizard.reveal(problem.key)
    else if (problem) selected.value = problem.key
    void nextTick(() => { if (form.value) focusInvalidEditorField(form.value, next.validationSection) })
  }
}, { flush: 'post' })

function apply(event: MouseEvent) {
  if (state.value.conflict?.operation === 'delete') void editor.remove(true, event.currentTarget as HTMLElement)
  else void editor.submit('save', true)
}
</script>

<template>
  <component :is="nested ? 'div' : Shell"
    v-bind="nested ? {} : { ...props, breadcrumbs: formBreadcrumbs(props, editor.correctEmptyPage), title, active: resource.url }">
    <div v-if="background" class="flint-form-background" inert aria-hidden="true">
      <h1>{{ background.title }}</h1>
      <DataGrid :columns="background.columns" :rows="background.rows" :empty-label="t('No records found.')" />
    </div>
    <component :is="background || nested ? 'dialog' : 'div'" ref="container" :data-related="nested ? '' : undefined"
      :class="(background || nested) && 'flint-editor-dialog'" :data-surface="nested ? 'modal' : background?.surface" :data-size="layout?.size" :data-expanded="expanded || undefined"
      :data-wide="!!resource.presentation?.previewField || !!state.draft?.groups.length || undefined" :aria-labelledby="background || nested ? prefix + 'flint-editor-title' : undefined">
      <div class="flint-edit" :data-page-size="page ? layout?.size : undefined"
           :data-wide="!!resource.presentation?.previewField || !!state.draft?.groups.length || hasAside || undefined">
        <header class="flint-heading">
          <a v-if="page && !hasFormReturnLink(props)" class="flint-button flint-button-secondary flint-editor-back"
             :href="backUrl ?? resource.url" @click="editor.leave" :title="localizedTitle(locale.language, resource)"
             :aria-label="localizedTitle(locale.language, resource)"><Icon name="back" /></a>
          <h1 :id="prefix + 'flint-editor-title'">{{ heading || title }}<small v-if="heading"> #{{ record?.id }}</small></h1>
          <div v-if="formLinks?.length || (saveInHeading && submitUrl)" class="flint-actions">
            <a v-for="link in formLinks" :key="link.url" class="flint-button flint-button-secondary" :href="link.url"
               :target="link.newTab ? '_blank' : undefined" :rel="link.newTab ? 'noopener' : undefined"
               @click="link.newTab || editor.leave($event, link.url)">{{ localizedTitle(locale.language, link) }}</a>
            <button v-if="!inlineOnly && saveInHeading && submitUrl" class="flint-button" type="submit" form="flint-page-editor"
                    data-flint-save="" :disabled="saveDisabled"><Icon name="check" />{{ saveLabel }}</button>
          </div>
          <button v-if="background?.surface === 'drawer' && layout?.size !== 'full'" type="button"
                  class="flint-icon-button flint-editor-expand" :aria-label="expandLabel" :title="expandLabel"
                  @click="expanded = !expanded"><Icon :name="expanded ? 'collapse' : 'expand'" /></button>
          <button v-if="background || nested" type="button" class="flint-icon-button" :aria-label="t('Close')"
            :disabled="!!state.section?.pending || state.busy && state.code !== 'unconfirmed_mutation'" @click="editor.dismiss()"><Icon name="close" /></button>
        </header>
        <ShellSlots v-if="!nested" :entries="props.slots?.['resource.form.before']" :props="{ ...props, resource, record, mode }" />
        <div :class="hasAside ? 'flint-form-shell' : 'flint-form-content'">
        <form ref="form" :id="page ? 'flint-page-editor' : undefined" :data-editor-page="page ? mode : undefined" :data-preview="previewAside || undefined"
              class="flint-panel flint-form" :novalidate="!!wizardPage" :data-wizard="wizardPage?.step"
              @submit.prevent.stop="wizardPage ? wizardPage.advance() : !inlineOnly && submitUrl && editor.submit('save', false, ($event as SubmitEvent).submitter?.hasAttribute('data-continue'))">
          <template v-if="wizardPage">
            <button hidden type="submit" tabindex="-1" :disabled="wizardPage.controls.busy" />
            <WizardProgress v-bind="wizardPage.controls" />
            <p v-if="wizardPage.notice" role="status" class="flint-wizard-notice">{{ wizardPage.notice }}</p>
          </template>
          <RecordLanguage v-if="!relation && !wizardPage?.summary" v-model="contentLocale" :locales="languages" />
          <div v-if="tabs" ref="strip" role="tablist" :aria-label="t('Form sections')" class="flint-form-tabs"
               @keydown="moveTab($event, key => selected = key)">
            <button v-for="(section, i) in sections" :key="section.key" type="button" role="tab" :data-flint-tooltip="section.tooltip" :hidden="!shownSection(section)"
                    :id="prefix + 'flint-tab-' + i" :aria-controls="prefix + 'flint-section-' + i" :aria-selected="!relation && active === section"
                    :tabindex="!relation && active === section ? 0 : -1" :value="section.key" @click="selected = section.key">
              {{ section.label }}
              <span v-if="invalidSection(section, state)" class="flint-tab-error" :aria-label="t('Errors in this section')">!</span>
              <span v-if="section.upload" class="flint-tab-upload" :data-failed="section.upload.failed || undefined">{{ section.upload.label }}</span>
            </button>
            <button v-for="tab in manages.relations" :key="tab.key" type="button" role="tab" :id="'related-tab-' + tab.key"
              :aria-controls="'related-panel-' + tab.key" :aria-selected="tab.key === selected"
              :tabindex="tab.key === selected ? 0 : -1" :value="tab.key" @click="selected = tab.key">{{ relationLabel(tab) }}</button>
          </div>
          <button v-if="manages.failed" class="flint-button flint-button-secondary" type="button" @click="refresh">{{ t('Reload records') }}</button>
          <p v-if="message" role="alert" class="flint-alert" tabindex="-1" :data-validation-summary="state.code === 'check_fields' ? '' : undefined">
            {{ message }} <a v-if="state.code === 'sso_unavailable'" data-flint-exit :href="panelURL('/login')">{{ t('Sign in again') }}</a>
          </p>
          <div v-if="state.draft?.failed" class="flint-alert" role="alert">
            {{ t('Could not update the preview.') }}
            <button type="button" class="flint-button flint-button-secondary" @click="editor.retryPreview">{{ t('Retry') }}</button>
          </div>
          <div v-for="(section, i) in sections" :key="section.key" :data-tab-key="section.key" :id="prefix + 'flint-section-' + i"
               :role="tabs ? 'tabpanel' : undefined" :aria-labelledby="tabs ? prefix + 'flint-tab-' + i : undefined"
               :hidden="!!relation || !!wizardPage?.summary || section !== active" class="flint-form-section"
               :inert="state.wizard?.pending === 'load' || state.wizard?.pending === 'check' || undefined">
            <div class="flint-section-groups">
              <FieldGroup v-for="(group, n) in section.groups" :key="n" :group="group" :editor="editor">
                <div class="flint-section-fields" :data-columns="group.columns">
                  <div v-for="field in group.fields" :key="field.key" :hidden="field.concealed || !!field.translationInput && field.translationInput.locale !== contentLocale" class="flint-form-control"
                       :data-col-span="field.colSpan === -1 || (field.colSpan && field.colSpan >= 4) ? 'full' : field.colSpan && field.colSpan > 1 ? String(field.colSpan) : undefined"
                       @focusout="field.precognitive && editor.validateField(field.key)">
                    <Repeater v-if="field.repeater" :prefix="prefix" :view="editableRows(field.repeater, locale.language, state, editor)"
                              v-slot="{ cell, uid }">
                      <EditorField :prefix="prefix + field.key + '-' + uid + '-'" :field="cell.field" :model-value="cell.value"
                                   :choices="cell.choices" :search-url="cell.searchUrl" :disabled="cell.disabled"
                                   :error="cell.error" :read-only-file="false"
                                   @update:model-value="editor.setRow(field.repeater!, uid, cell.field.key, $event)" />
                    </Repeater>
                    <ComputedField v-else-if="field.computed" :id="prefix + 'field-' + field.key" v-bind="computedField(field, state, locale.language)" />
                    <EditorField v-else :prefix="prefix" :preview-aside="field === photo && !!src && !file" :field="field"
                               :record="state.values"
                               v-bind="fieldControls(field)"
                               :pivot-values="state.pivotValues[field.key]"
                               :pivot-choices="props.choices"
                               :pivot-errors="state.errors"
                               :quick-create="props.quickCreateForms?.[field.key]"
                               @pivot-change="(itemId, pivotKey, val) => editor.setPivot(field.key, itemId, pivotKey, val)"
                               @quick-created="created => addQuickChoice(field.key, created)"
                               :gallery="galleries?.[field.key]"
                               @gallery-saved="router.reload({ only: ['record', 'galleries'] })" :images="richTextImages?.[field.key]"
                               :video-choices-url="richTextVideoChoices?.[field.key]" :media-upload="richTextUploads?.[field.key]"
                               :model-value="state.values[field.key]"
                               :read-only-file="mode === 'edit' && !field.update"
                               :removal="editor.fileRemovalState(field)" :can-process="!!tusUploads?.[field.key]?.processingMetadata"
                               :processing-required="tusUploads?.[field.key]?.processingRequired"
                               :retry-processing="fileProcessing?.[field.key]?.retryUrl ? () => editor.retrySavedProcessing(field.key) : undefined"
                               :pending="editor.pendingUpload(field.key)" @adopt="editor.adoptPendingUpload(field.key)"
                               @toggle-removal="editor.toggleFileRemoval(field)"
                               :selected-file="state.files[field.key]?.name" :upload="state.tus[field.key]" :saved-processing="state.savedProcessing[field.key]" @retry="editor.retryFile(field.key)"
                               @update:model-value="editor.set(field.key, $event)" @file="(file, processing) => editor.setFile(field.key, file, processing)" />
                  </div>
                </div>
                <SectionActions v-if="group.controls" :controls="group.controls" :title="group.title ?? ''" :editor="editor" />
              </FieldGroup>
            </div>
          </div>
          <dl v-if="wizardPage?.summary" class="flint-wizard-review">
            <div v-for="row in wizardPage.summary" :key="row.key"><dt>{{ row.label }}</dt><dd>{{ row.text }}</dd></div>
          </dl>
          <RelationPanel v-for="tab in manages.relations" :key="tab.url" :tab="tab" :active="tab === relation" editable :refresh="refresh" />
          <p v-if="hasRelations && !nested" class="flint-relation-note">{{ t('Save this record first to manage related records.') }}</p>
          <ConflictNotice :fields="resource.fields" :state="state" @apply="apply" />
          <div class="flint-editor-tools">
            <button v-if="photo && src" type="button" class="flint-form-image"
                    :aria-label="t('Open image: {name}', { name: localized(locale.language, photo.label, photo.labels) })"
                    @click="viewer?.show(src, localized(locale.language, photo.label, photo.labels))">
              <img :src="src" :alt="localized(locale.language, photo.label, photo.labels)">
              <Icon name="search" />
            </button>
            <footer class="flint-actions flint-editor-actions">
              <button v-if="deleteUrl" class="flint-button flint-button-danger" type="button"
                      :disabled="wholeFormBlocked(state) || !!state.conflict" @click="editor.remove(false, $event.currentTarget as HTMLElement)">
                <Icon name="trash" />{{ t(resource.softDelete ? 'Move to trash' : 'Delete') }}
              </button>
              <button v-if="nested" type="button" class="flint-button flint-button-secondary" @click="editor.dismiss()">{{ t('Cancel') }}</button>
              <a v-else :href="backUrl ?? resource.url" @click="editor.leave">{{ leaveLabel }}</a>
              <WizardActions v-if="wizardPage" v-bind="wizardPage.controls" />
              <button v-else-if="!inlineOnly && submitUrl && !saveInHeading" class="flint-button" type="submit" data-flint-save="" :disabled="saveDisabled">
                <Icon name="check" />{{ saveLabel }}
              </button>
              <button v-if="!inlineOnly && !wizardPage && hasRelations && !nested && submitUrl" type="submit" class="flint-button flint-button-secondary"
                data-continue="" :disabled="wholeFormBlocked(state) || !editorUploadsReady(state)">{{ t('Save and continue editing') }}</button>
            </footer>
          </div>
        </form>
        <aside v-if="hasAside" class="flint-form-aside">
          <ShellSlots :entries="props.slots?.['resource.form.aside']" :props="{ ...props, resource, record, mode }" />
        </aside>
        </div>
        <ShellSlots v-if="!nested" :entries="props.slots?.['resource.form.after']" :props="{ ...props, resource, record, mode }" />
      </div>
    </component>
    <ImagePreview v-if="resource.presentation?.previewField" ref="viewer" :prefix="prefix" />
  </component>
</template>
