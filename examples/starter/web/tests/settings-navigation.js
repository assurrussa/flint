import { expect } from '@playwright/test';

export async function openSettingsSections(page) {
  const nav = page.locator('.flint-settings-nav');
  await expect(nav).toBeVisible();
  const toggle = nav.locator('.flint-settings-toggle[aria-expanded=false]');
  if (await toggle.isVisible()) await toggle.click();
}
