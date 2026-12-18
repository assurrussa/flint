import { expect, test } from '@playwright/test';
import { signIn } from './support.js';

for (const touch of [false, true]) {
  test.describe(touch ? 'touch controls' : 'desktop controls', () => {
    test.use(touch
      ? { viewport: { width: 390, height: 844 }, hasTouch: true, colorScheme: 'dark' }
      : { viewport: { width: 1280, height: 800 }, colorScheme: 'light' });

    test('brand form keeps the native picker, visible keyboard focus and a clean primary edge', async ({ page }) => {
      await signIn(page);
      await page.goto('/admin/settings/appearance');
      const name = page.getByLabel('Brand name', { exact: true });
      const light = page.getByLabel('Light theme logo', { exact: true });
      const dark = page.getByLabel('Dark theme logo', { exact: true });
      const save = page.getByRole('button', { name: 'Save brand' });
      await expect(save).toHaveCSS('background-repeat', /^no-repeat(, no-repeat)*$/);
      await expect(save).toHaveCSS('background-origin', /^border-box(, border-box)*$/);
      await expect(save).toHaveCSS('background-image', /linear-gradient/);
      if (touch) {
        await page.emulateMedia({ reducedMotion: 'no-preference' });
        await expect(save).toHaveCSS('transition-duration', '0s');
      }
      await page.emulateMedia({ reducedMotion: 'reduce' });
      await expect(save).toHaveCSS('transition-duration', '0s');
      await expect(save).toHaveCSS('animation-name', 'none');
      for (const picker of [light, dark]) {
        await expect(picker).toHaveAttribute('type', 'file');
        await expect(picker).toHaveAccessibleDescription(/PNG or WebP/);
        expect(await picker.evaluate(el => getComputedStyle(el, '::file-selector-button').appearance)).toBe('none');
      }
      const [input, first, second, button] = await Promise.all([name, light, dark, save].map(el => el.boundingBox()));
      for (const box of [input, first, second, button]) {
        expect(box.height).toBeGreaterThanOrEqual(touch ? 44 : 34);
        if (!touch) expect(box.height).toBeLessThanOrEqual(38);
      }
      expect(touch ? second.y > first.y : Math.abs(first.y - second.y) < 1).toBe(true);
      if (touch) await expect(name).toHaveCSS('font-size', '16px');

      await name.focus();
      await page.keyboard.press('Tab');
      await expect(light).toBeFocused();
      await expect(light).toHaveCSS('outline-style', 'solid');
      const [picker] = await Promise.all([page.waitForEvent('filechooser'), touch ? light.tap() : light.click()]);
      await picker.setFiles({ name: 'brand-' + 'x'.repeat(120) + '.png', mimeType: 'image/png', buffer: Buffer.from('test') });
      expect(await light.evaluate(el => el.files[0].name)).toMatch(/^brand-x+\.png$/);
      expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
      await page.keyboard.press('Tab');
      await expect(dark).toBeFocused();
    });
  });
}

test('only the main action uses the project fill', async ({ page }) => {
  await signIn(page);
  await page.goto('/admin/categories');
  await expect(page.getByRole('link', { name: 'New record' })).toHaveCSS('background-image', /linear-gradient/);
  await expect(page.getByRole('button', { name: 'Refresh' })).toHaveCSS('background-image', 'none');
  await page.getByRole('row').filter({ hasText: 'Office' }).getByRole('link', { name: 'Edit' }).click();
  const save = page.getByRole('button', { name: 'Save', exact: true });
  const remove = page.getByRole('button', { name: 'Delete', exact: true });
  await expect(save).toBeDisabled();
  await expect(save).toHaveCSS('background-image', 'none');
  await expect(remove).toHaveCSS('background-image', 'none');
  await remove.click();
  const dialog = page.getByRole('dialog');
  await expect(dialog.getByRole('button', { name: 'Delete' })).toHaveCSS('background-image', 'none');
  await dialog.getByRole('button', { name: 'Cancel' }).click();
  await expect(dialog).toBeHidden();
});
