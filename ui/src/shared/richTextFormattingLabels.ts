import type { Language } from './locale.ts'

export function richTextFormattingLabels(language: Language) {
  return language === 'ru'
    ? { heading: 'Заголовок', bullets: 'Маркированный список', numbered: 'Нумерованный список', undo: 'Отменить', redo: 'Повторить',
      emptyImages: 'Изображений пока нет. Если у записи есть «Вложения», добавьте туда изображение и вернитесь к редактору.' }
    : { heading: 'Heading', bullets: 'Bullet list', numbered: 'Numbered list', undo: 'Undo', redo: 'Redo',
      emptyImages: 'No images yet. If this record has Attachments, add an image there and return to the editor.' }
}
