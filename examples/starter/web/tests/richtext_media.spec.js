import { readFile } from 'node:fs/promises';
import { expect, test } from '@playwright/test';

test('crops and inserts photos and playable videos in the same saved message', async ({ page }, info) => {
  test.setTimeout(40_000);
  await page.setViewportSize({ width: 390, height: 844 });
  await page.emulateMedia({ colorScheme: info.project.name === 'vue' ? 'dark' : 'light' });
  const email = 'messages-owner@example.test';
  const password = 'starter-formatted-messages';
  // The full messages suite shares its isolated server with richtext.spec.js.
  await page.goto('/admin/login?lang=en');
  const setup = page.getByRole('link', { name: 'Set up the first administrator' });
  if (await setup.isVisible()) {
    await setup.click();
    await expect(page.locator('#app .flint-guest-outlet .auth-form')).toBeVisible();
    await page.getByLabel('Email', { exact: true }).fill(email);
    await page.getByLabel('Password', { exact: true }).fill(password);
    await page.getByLabel('Repeat password', { exact: true }).fill(password);
    await page.getByLabel('Setup token').fill(process.env.FLINT_TEST_SETUP_TOKEN);
    await Promise.all([
      page.waitForURL('**/admin/login'),
      page.getByRole('button', { name: 'Create administrator' }).click(),
    ]);
  }
  await page.goto('/admin/login?lang=en');
  await expect(page.locator('#app .flint-guest-outlet .auth-form')).toBeVisible();
  await page.getByLabel('Email', { exact: true }).fill(email);
  await page.getByLabel('Password', { exact: true }).fill(password);
  await page.getByRole('button', { name: 'Sign in' }).click();
  await expect(page).toHaveURL(/\/admin$/);
  await page.goto('/admin/demo-messages');
  const photo = Buffer.from(await page.evaluate(() => {
    const canvas = document.createElement('canvas');
    canvas.width = 320;
    canvas.height = 180;
    const context = canvas.getContext('2d');
    context.fillStyle = '#336699';
    context.fillRect(0, 0, 320, 180);
    return canvas.toDataURL('image/png').split(',')[1];
  }), 'base64');
  await page.goto('/admin/demo-messages/create');
  const editor = page.getByRole('textbox', { name: 'Message', exact: true });
  const title = 'Browser inline media';
  await expect(editor).toBeEditable();
  await expect(page.getByRole('group', { name: 'Text formatting' })).toBeVisible();
  const subject = page.getByRole('textbox', { name: 'Subject', exact: true });
  await subject.fill(title);
  await expect(subject).toHaveValue(title);
  await editor.fill('Temporary text');
  await page.getByRole('button', { name: 'Save', exact: true }).click();
  await expect(page).toHaveURL(/\/demo-messages$/);
  const row = page.getByRole('row').filter({ hasText: title });
  const editHref = await row.getByRole('link', { name: 'Edit', exact: true }).getAttribute('href');
  await page.goto(editHref);
  await expect(editor).toBeEditable();
  const postURL = page.url();
  await editor.fill('Before media', { timeout: 5_000 });
  await editor.press('End');
  await editor.press('Enter');
  await editor.pressSequentially('After media');
  await editor.press('Home');

  await page.getByRole('button', { name: 'Insert image', exact: true }).click();
  const photoDialog = page.getByRole('dialog', { name: 'Insert image' });
  await photoDialog.locator('input[type=file]').setInputFiles({
    name: 'not-a-photo.png', mimeType: 'image/png', buffer: Buffer.from([0x00, 0x89, 0x00, 0x80]),
  });
  const crop = page.getByRole('dialog', { name: 'Prepare image' });
  await expect(crop.getByRole('status')).toHaveText('Preview unavailable. You can upload the original.');
  await crop.getByRole('button', { name: 'Upload and insert' }).click();
  await expect(photoDialog.getByRole('status')).toHaveText('The attachment could not be uploaded.');
  await expect(editor.locator('figure')).toHaveCount(0);
  const photoChooser = page.waitForEvent('filechooser');
  await photoDialog.getByRole('button', { name: 'Choose an image' }).click();
  await (await photoChooser).setFiles({ name: 'inline-photo.png', mimeType: 'image/png', buffer: photo });
  await expect(crop.getByRole('status')).toHaveText('320 × 180');
  await crop.getByLabel('Image size').selectOption('0');
  await expect(crop.getByRole('status')).toHaveText('180 × 180');
  await crop.getByLabel('Crop position').fill('100');
  await crop.getByRole('button', { name: 'Upload and insert' }).click();
  const inlinePhoto = editor.getByRole('img', { name: 'inline-photo.png' });
  await expect(inlinePhoto).toBeVisible();
  await expect.poll(() => inlinePhoto.evaluate(img => [img.naturalWidth, img.naturalHeight])).toEqual([180, 180]);
  await expect(page).toHaveURL(postURL);

  const video = Buffer.from((await readFile(new URL('../../../starter-video/testdata/clip.mp4.b64', import.meta.url), 'utf8')).trim(), 'base64');
  await editor.press('Control+End');
  await editor.press('Enter');
  await editor.pressSequentially('After the video');
  await editor.press('Home');
  await page.getByRole('button', { name: 'Insert video', exact: true }).click();
  const videoDialog = page.getByRole('dialog', { name: 'Insert video' });
  await videoDialog.locator('input[type=file]').setInputFiles({
    name: 'inline-video.mp4', mimeType: 'video/mp4', buffer: video,
  });
  const player = editor.locator('video');
  await expect(player).toBeVisible();
  await expect(page).toHaveURL(postURL);
  expect(await editor.locator('figure:has(video) + p').textContent()).toBe('After the video');
  await expect.poll(() => player.evaluate(video => video.readyState)).toBeGreaterThan(0);
  const videoURL = await player.getAttribute('src');
  const originalVideo = await page.request.get(videoURL);
  expect(originalVideo.status()).toBe(200);
  expect(originalVideo.headers()['content-type']).toBe('video/mp4');
  expect(await originalVideo.body()).toEqual(video);
  const range = await page.request.get(videoURL, { headers: { Range: 'bytes=10-19' } });
  expect(range.status()).toBe(206);
  expect(await range.body()).toEqual(video.subarray(10, 20));

  await page.getByRole('button', { name: 'Save', exact: true }).click();
  await expect(page).toHaveURL(/\/demo-messages$/);
  await row.getByRole('button', { name: 'View', exact: true }).click();
  const preview = page.getByRole('dialog', { name: 'View record' });
  const gallery = preview.getByRole('region', { name: 'Attachments' });
  const galleryPhoto = gallery.getByRole('img', { name: 'inline-photo.png' });
  await expect(galleryPhoto).toBeVisible();
  await expect.poll(() => galleryPhoto.evaluate(img => img.naturalWidth)).toBe(180);
  const galleryVideo = gallery.locator('video[aria-label="inline-video.mp4"]');
  await expect(galleryVideo).toBeVisible();
  expect((await galleryVideo.boundingBox()).width).toBeGreaterThan(200);
  const galleryRange = await page.request.get(await galleryVideo.getAttribute('src'), { headers: { Range: 'bytes=10-19' } });
  expect(galleryRange.status()).toBe(206);
  expect(await galleryRange.body()).toEqual(video.subarray(10, 20));
  await galleryVideo.evaluate(player => { player.muted = true; return player.play(); });
  await expect.poll(() => galleryVideo.evaluate(player => player.currentTime)).toBeGreaterThan(0);
  await galleryVideo.evaluate(player => player.pause());
  await preview.screenshot({ path: info.outputPath('media-preview.png') });
  await preview.getByRole('button', { name: 'Close', exact: true }).click();
  await expect(preview).not.toBeVisible();
  await row.getByRole('link', { name: 'Edit', exact: true }).click();
  await expect(player).toHaveCount(1);
  await expect(editor.getByRole('img', { name: 'inline-photo.png' })).toBeVisible();
  expect(await player.getAttribute('src')).toBe(videoURL);
  await page.getByRole('button', { name: 'Remove video from text' }).click();
  await expect(player).toHaveCount(0);
  expect((await page.request.get(videoURL)).ok()).toBe(true);
  await page.getByRole('button', { name: 'Save', exact: true }).click();
  await expect(page).toHaveURL(/\/demo-messages$/);
});
