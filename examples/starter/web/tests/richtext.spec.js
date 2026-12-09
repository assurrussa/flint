import { expect, test } from '@playwright/test';

test('formats, saves and reopens a message, with private images and only a text summary in the grid', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  const email = 'messages-owner@example.test';
  const password = 'starter-formatted-messages';
  await page.goto('/admin/login?lang=en');
  await page.getByRole('link', { name: 'Set up the first administrator' }).click();
  await expect(page.locator('#app .flint-guest-outlet .auth-form')).toBeVisible();
  await page.getByLabel('Email', { exact: true }).fill(email);
  await page.getByLabel('Password', { exact: true }).fill(password);
  await page.getByLabel('Repeat password', { exact: true }).fill(password);
  await page.getByLabel('Setup token').fill(process.env.FLINT_TEST_SETUP_TOKEN);
  await Promise.all([
    page.waitForURL('**/admin/login'),
    page.getByRole('button', { name: 'Create administrator' }).click(),
  ]);
  await page.goto('/admin/login?lang=en');
  await expect(page.locator('#app .flint-guest-outlet .auth-form')).toBeVisible();
  await page.getByLabel('Email', { exact: true }).fill(email);
  await page.getByLabel('Password', { exact: true }).fill(password);
  await page.getByRole('button', { name: 'Sign in' }).click();
  await expect(page).toHaveURL(/\/admin$/);
  await page.goto('/admin/demo-messages');
  await page.getByRole('row').filter({ hasText: 'A morning by the coast' })
    .getByRole('link', { name: 'Edit', exact: true }).click();
  const subject = page.getByRole('textbox', { name: 'Subject', exact: true });
  const seedBody = page.getByRole('textbox', { name: 'Message', exact: true });
  await expect(subject).toHaveValue('A morning by the coast');
  await expect(seedBody.locator('strong')).toHaveText('Start editing here: ');
  await subject.fill('Coastal field notes');
  await page.getByRole('button', { name: 'Save', exact: true }).click();
  const seeded = page.getByRole('row').filter({ hasText: 'Coastal field notes' });
  await seeded.getByRole('link', { name: 'Edit', exact: true }).click();
  await expect(subject).toHaveValue('Coastal field notes');
  await page.reload();
  await expect(subject).toHaveValue('Coastal field notes');
  const insertImage = page.getByRole('button', { name: 'Insert image', exact: true });
  for (const label of ['Coastal landscape', 'Coastal details']) {
    await seedBody.press('Control+End');
    await insertImage.click();
    await page.getByRole('dialog', { name: 'Insert image' }).getByRole('button', { name: label }).click();
    await expect(seedBody.getByRole('img', { name: label })).toBeVisible();
  }
  const embedded = seedBody.locator('figure img');
  await expect.poll(() => embedded.evaluateAll(nodes => nodes.map(node => node.alt)))
    .toEqual(['Coastal landscape', 'Coastal details']);
  await seedBody.locator('figure').filter({ has: page.getByRole('img', { name: 'Coastal details' }) })
    .getByRole('button', { name: 'Move image up' }).click();
  await expect.poll(() => embedded.evaluateAll(nodes => nodes.map(node => node.alt)))
    .toEqual(['Coastal details', 'Coastal landscape']);
  await page.getByRole('button', { name: 'Save', exact: true }).click();
  await expect(seeded).toBeVisible();
  await expect(seeded.locator('img')).toHaveCount(0);
  await seeded.getByRole('link', { name: 'Edit', exact: true }).click();
  await expect(page).toHaveURL(/\/edit$/);
  await expect(subject).toHaveValue('Coastal field notes');
  await page.reload();
  await expect.poll(() => embedded.evaluateAll(nodes => nodes.map(node => node.alt)))
    .toEqual(['Coastal details', 'Coastal landscape']);
  await expect.poll(() => embedded.evaluateAll(nodes => nodes.every(node => node.complete && node.naturalWidth > 0))).toBe(true);
  const remaining = await embedded.first().getAttribute('src');
  await seedBody.locator('figure').filter({ has: page.getByRole('img', { name: 'Coastal details' }) })
    .getByRole('button', { name: 'Remove image from text' }).click();
  await expect(embedded).toHaveCount(1);
  await page.getByRole('button', { name: 'Save', exact: true }).click();
  await seeded.getByRole('link', { name: 'Edit', exact: true }).click();
  await expect(embedded).toHaveCount(1);
  expect((await page.request.get(remaining)).ok()).toBe(true);

  await page.goto('/admin/demo-messages');
  await page.getByRole('link', { name: 'New record' }).click();
  await page.getByRole('textbox', { name: 'Subject', exact: true }).fill('Browser note');
  const message = page.getByRole('textbox', { name: 'Message', exact: true });
  const save = page.getByRole('button', { name: 'Save', exact: true });
  await expect(message).toBeEditable();
  await save.click();
  await expect(message).toHaveAccessibleDescription('This field is required.');

  await message.fill('Hello world');
  await message.press('Control+a');
  await page.getByRole('button', { name: 'Bold', exact: true }).click();
  await expect(message.locator('strong')).toHaveText('Hello world');
  await message.press('Control+z');
  await expect(message.locator('strong')).toHaveCount(0);
  await message.press('Control+Shift+z');
  await expect(message.locator('strong')).toHaveText('Hello world');
  await save.click();
  const row = page.getByRole('row').filter({ hasText: 'Browser note' });
  await expect(row).toContainText('Hello world');
  await expect(row.locator('strong, em')).toHaveCount(0);

  await row.getByRole('link', { name: 'Edit', exact: true }).click();
  await expect(message.locator('strong')).toHaveText('Hello world');
  await page.reload();
  await expect(message.locator('strong')).toHaveText('Hello world');

  // Accept clipboard text, never external elements or attributes.
  await message.press('End');
  await message.evaluate(node => {
    const clipboardData = new DataTransfer();
    clipboardData.setData('text/plain', ' safe text');
    clipboardData.setData('text/html', '<img src="/should-never-load" onerror="alert(1)">');
    node.dispatchEvent(new ClipboardEvent('paste', { clipboardData, bubbles: true, cancelable: true }));
  });
  await expect(message).toContainText('safe text');
  await expect(message.locator('img')).toHaveCount(0);
  await save.click();
  await expect(row).toContainText('Hello world safe text');
  await row.getByRole('link', { name: 'Edit', exact: true }).click();
  await expect(message).toContainText('safe text');
});
