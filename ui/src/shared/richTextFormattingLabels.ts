import type { Language } from './locale.ts'

export function richTextFormattingLabels(language: Language) {
  return language === 'ru'
    ? { heading: 'Заголовок', smallHeading: 'Заголовок H4', quote: 'Цитата', counts: (words: number, characters: number) => `Слов: ${words} · Символов: ${characters}`, bullets: 'Маркированный список', numbered: 'Нумерованный список', undo: 'Отменить', redo: 'Повторить',
      code: 'Блок кода', table: { insert: 'Вставить таблицу', edit: 'Изменить таблицу', rows: 'Строки', columns: 'Столбцы', create: 'Вставить', limit: 'Таблица не помещается в документ. Уменьшите число строк или столбцов.', addRow: 'Добавить строку', addColumn: 'Добавить столбец', deleteRow: 'Удалить строку', deleteColumn: 'Удалить столбец', deleteTable: 'Удалить таблицу', close: 'Закрыть' },
      emptyImages: 'Изображений пока нет. Если у записи есть «Вложения», добавьте туда изображение и вернитесь к редактору.' }
    : { heading: 'Heading', smallHeading: 'Heading 4', quote: 'Block quote', counts: (words: number, characters: number) => `Words: ${words} · Characters: ${characters}`, bullets: 'Bullet list', numbered: 'Numbered list', undo: 'Undo', redo: 'Redo',
      code: 'Code block', table: { insert: 'Insert table', edit: 'Edit table', rows: 'Rows', columns: 'Columns', create: 'Insert', limit: 'This table does not fit in the document. Use fewer rows or columns.', addRow: 'Add row', addColumn: 'Add column', deleteRow: 'Delete row', deleteColumn: 'Delete column', deleteTable: 'Delete table', close: 'Close' },
      emptyImages: 'No images yet. If this record has Attachments, add an image there and return to the editor.' }
}
