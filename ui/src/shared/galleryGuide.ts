// These examples are plain text, never evaluated as templates or user HTML.
const controls = {
  title: 'Controls', target: 'gallery-controls',
  go: 'fields.Text("sku", "SKU", fields.Editable(), fields.Required())',
  react: '<>\n  <FormField label="SKU" id="sku" required>\n    <Input id="sku" required />\n  </FormField>\n  <Button loading={saving} onClick={save}>Save</Button>\n</>',
  vue: '<FormField label="SKU" id="sku" required>\n  <Input id="sku" v-model="sku" required />\n</FormField>\n<Button :loading="saving" @click="save">Save</Button>',
}
const table = {
  title: 'Data table', target: 'gallery-table',
  go: 'resource.GridPresentation{SummaryFields: []string{"product", "stock"}}',
  react: '<DataGrid columns={columns} rows={rows} emptyLabel="No products"\n  summaryFields={["product", "stock"]} />',
  vue: '<DataGrid :columns="columns" :rows="rows" empty-label="No products"\n  :summary-fields="[\'product\', \'stock\']" />',
}
const status = {
  title: 'Status and feedback', target: 'gallery-feedback',
  go: 'resource.FormTab{Key: "status", Title: "Status", Fields: []string{"status"}}',
  react: '<Panel title="Status">\n  <Tabs items={items}>{tab => <Badge tone="info">{tab.label}</Badge>}</Tabs>\n  <Alert tone="success">Saved</Alert>\n</Panel>',
  vue: '<Panel title="Status">\n  <Tabs :items="items" v-slot="{ item }"><Badge tone="info">{{ item.label }}</Badge></Tabs>\n  <Alert tone="success">Saved</Alert>\n</Panel>',
}
const tools = {
  title: 'Field options', target: 'gallery-tools',
  go: 'fields.Select("status", "Status", choices, fields.Editable())',
  react: '<>\n  <Select aria-label="Status"><option>Ready</option></Select>\n  <Checkbox checked={active} onChange={toggle}>Active</Checkbox>\n  <Tooltip text="Reload choices">{id => <IconButton icon="refresh" label="Reload" aria-describedby={id} onClick={reload} />}</Tooltip>\n</>',
  vue: '<Select v-model="status" aria-label="Status"><option>Ready</option></Select>\n<Checkbox v-model="active">Active</Checkbox>\n<Tooltip text="Reload choices" v-slot="{ id }"><IconButton icon="refresh" label="Reload" :aria-describedby="id" @click="reload" /></Tooltip>',
}
export function feedbackExamples(t: (key: string) => string) {
  return [
    { key: 'info', label: t('Information') },
    { key: 'success', label: t('Success') },
    { key: 'warning', label: t('Warning') },
  ] as const
}
const command = {
  title: 'Stock adjustment', target: 'gallery-stock',
  go: 'flint.PanelMutationURL(r, "/ui-gallery/stock/preview")',
  react: 'const command = useCommandEditor({ quantity: 1 }, { preview, apply })\nreturn <Button onClick={() => command.preview()}>Preview</Button>',
  vue: 'const command = useCommandEditor({ quantity: 1 }, { preview, apply })\n<Button @click="command.preview()">Preview</Button>',
}
const sections = {
  title: 'Contact details', target: 'gallery-contact',
  go: 'resource.FormSection{Key: "contact", Title: "Contact", Fields: []string{"name"}, SaveIndependently: true}',
  react: 'const contact = useSectionEditor(section, { load, save })\nuseDraftGuard(contact.state.dirty || contact.state.saving)',
  vue: 'const contact = useSectionEditor(section, { load, save })\nuseDraftGuard(() => contact.state.value.dirty || contact.state.value.saving)',
}
const html = {
  title: 'HTML', target: 'gallery-html-title',
  go: 'fields.HTML("annotation", "HTML", fields.Editable())',
  react: '<HtmlEditor id="note" label="HTML" value={html} change={setHtml} />',
  vue: '<HtmlEditor id="note" label="HTML" :value="html" @change="html = $event" />',
}
const rich = {
  title: 'Formatted text', target: 'gallery-body-title',
  go: 'fields.RichText("body", "Message", fields.Editable())',
  react: '<>\n  <span id="body-label">Message</span>\n  <RichTextEditor id="body" value={body} onChange={setBody} />\n</>',
  vue: '<span id="body-label">Message</span>\n<RichTextEditor id="body" v-model="body" />',
}

export function galleryGuide(hasCommand: boolean) {
  return [controls, table, ...(hasCommand ? [command] : []), sections,
    { ...sections, title: 'Delivery instructions', target: 'gallery-delivery',
      go: sections.go.replace('contact', 'delivery').replace('Contact', 'Delivery').replace('name', 'instructions'),
      react: sections.react.replaceAll('contact', 'delivery'), vue: sections.vue.replaceAll('contact', 'delivery') }, html, rich, tools, status]
}

export const exampleLanguages = [
  { label: 'Go', key: 'go' }, { label: 'React', key: 'react' }, { label: 'Vue', key: 'vue' },
] as const
