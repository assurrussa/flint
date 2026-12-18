export const hints = client => ({
  id: 'catalog-hints',
  pages: { 'Catalog/Guide': '@example/flint-catalog-hints/' + client },
  slots: { 'catalog.hint': '@example/flint-catalog-hints/' + client + '/hint' },
  messages: {
    en: { 'catalog.codeHint': 'Codes are stored in uppercase.', 'catalog.guide': 'Product code guide' },
    ru: { 'catalog.codeHint': 'Коды сохраняются в верхнем регистре.', 'catalog.guide': 'Как заполнить код товара' },
  },
})
