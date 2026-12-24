import { translate, type Language } from './locale.ts'

export function richTextFormattingLabels(language: Language) {
  const t = (text: string) => translate(language, text)
  return {
    heading: t('Heading'),
    paragraph: t('Normal text'),
    quote: t('Block quote'),
    counts: (words: number, characters: number) =>
      translate(language, 'Words: {words} · Characters: {characters}', { words, characters }),
    bullets: t('Bullet list'),
    numbered: t('Numbered list'),
    undo: t('Undo'),
    redo: t('Redo'),
    code: t('Code block'),
    table: {
      insert: t('Insert table'),
      edit: t('Edit table'),
      rows: t('Rows'),
      columns: t('Columns'),
      create: t('Insert'),
      limit: t('This table does not fit in the document. Use fewer rows or columns.'),
      addRow: t('Add row'),
      addColumn: t('Add column'),
      deleteRow: t('Delete row'),
      deleteColumn: t('Delete column'),
      deleteTable: t('Delete table'),
      close: t('Close'),
    },
    emptyImages: t('No images yet. If this record has Attachments, add an image there and return to the editor.'),
    link: {
      insert: t('Insert link'),
      edit: t('Edit link'),
      url: t('Link URL'),
      hint: t('Allowed: https://, mailto:, or a local /path.'),
      invalid: t('Enter a valid https://, mailto:, or local /path link.'),
      apply: t('Save link'),
      remove: t('Remove link'),
      close: t('Close'),
    },
  }
}
