import { expect, test } from '@playwright/test';
import { signInDirectory } from './support.js';

// Minimal valid 1x1 PNG buffer.
const TINY_PNG = Buffer.from(
  'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==',
  'base64',
);

test.describe('P3.2 Ordered Media Gallery', () => {
  test('uploads, reorders, sets cover, saves, removes, and enforces independent resource bounds', async ({ page }) => {
    await signInDirectory(page);

    // 1. Product gallery with cover selection & reordering.
    await page.goto('/panel/gallery-products/1/edit');
    const editor = page.locator('[data-gallery-editor="gallery"]');
    await expect(editor).toBeVisible();
    const cards = editor.locator('.flint-gallery-card');
    await expect(cards).toHaveCount(2);
    await expect(cards.nth(0)).toContainText('hero.png');
    await expect(cards.nth(0)).toHaveAttribute('data-cover', 'true');
    await expect(cards.nth(1)).toContainText('side.png');

    // Stage a new PNG without committing yet -> labeled "Uploaded, unsaved".
    await editor.locator('input[type="file"]').setInputFiles({
      name: 'detail.png',
      mimeType: 'image/png',
      buffer: TINY_PNG,
    });
    await expect(cards).toHaveCount(3);
    await expect(cards.nth(2)).toContainText('detail.png');
    await expect(cards.nth(2)).toContainText('Uploaded, unsaved');

    // Move side.png (id=2) earlier, and promote side.png to cover.
    await editor.locator('[data-gallery-earlier="2"]').click();
    await expect(cards.nth(0)).toContainText('side.png');
    await editor.locator('[data-gallery-cover="2"]').click();
    await expect(cards.nth(0)).toHaveAttribute('data-cover', 'true');

    // Mark hero.png (id=1) for removal and save the gallery.
    await editor.locator('[data-gallery-remove="1"]').click();
    await editor.locator('[data-gallery-save="gallery"]').click();

    await expect(cards).toHaveCount(2);
    await expect(cards.nth(0)).toContainText('side.png');
    await expect(cards.nth(0)).toHaveAttribute('data-cover', 'true');
    await expect(cards.nth(1)).toContainText('detail.png');

    // Reload from server to verify order, cover, and removal persisted.
    await page.reload();
    const reloadedCards = page.locator('[data-gallery-editor="gallery"] .flint-gallery-card');
    await expect(reloadedCards).toHaveCount(2);
    await expect(reloadedCards.nth(0)).toContainText('side.png');
    await expect(reloadedCards.nth(0)).toHaveAttribute('data-cover', 'true');
    await expect(reloadedCards.nth(1)).toContainText('detail.png');

    // 2. Independent second model (gallery-articles): no cover column & MaxItems=2.
    await page.goto('/panel/gallery-articles/1/edit');
    const articleEditor = page.locator('[data-gallery-editor="assets"]');
    await expect(articleEditor).toBeVisible();
    await expect(articleEditor.locator('.flint-gallery-card')).toHaveCount(1);
    await expect(articleEditor.locator('[data-gallery-cover]')).toHaveCount(0);

    await articleEditor.locator('input[type="file"]').setInputFiles({
      name: 'diagram.png',
      mimeType: 'image/png',
      buffer: TINY_PNG,
    });
    await expect(articleEditor.locator('.flint-gallery-card')).toHaveCount(2);
    // Dropzone disappears once MaxItems (2) is reached.
    await expect(articleEditor.locator('.flint-gallery-dropzone')).toHaveCount(0);
    await articleEditor.locator('[data-gallery-save="assets"]').click();
    await expect(articleEditor.locator('.flint-gallery-card')).toHaveCount(2);
  });
});
