import { readFile } from 'node:fs/promises';
import { expect, test } from '@playwright/test';
import { fulfillModified } from './support.js';

const macOS = process.platform === 'darwin';
const startOfLine = macOS ? 'Meta+ArrowLeft' : 'Home';
const endOfDocument = macOS ? 'Meta+ArrowDown' : 'Control+End';

test('crops and inserts photos and playable videos in the same saved message', async ({ page }, info) => {
  test.setTimeout(120_000);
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
    context.fillStyle = '#9e3939';
    context.fillRect(0, 0, 140, 180);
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
  await checkCropFormats(page, editHref);
  await page.goto(editHref);
  await expect(editor).toBeEditable();
  const postURL = page.url();
  await editor.fill('Before media', { timeout: 5_000 });
  await editor.press(endOfDocument);
  await editor.press('Enter');
  await editor.pressSequentially('After media');
  await editor.press(startOfLine);

  await page.getByRole('button', { name: 'Insert image', exact: true }).click();
  const photoDialog = page.getByRole('dialog', { name: 'Insert image' });
  await photoDialog.locator('input[type=file]').setInputFiles({
    name: 'not-a-photo.png', mimeType: 'image/png', buffer: Buffer.from([0x00, 0x89, 0x00, 0x80]),
  });
  const crop = page.getByRole('dialog', { name: 'Prepare image' });
  await expect(crop.getByRole('status')).toHaveText('Preview unavailable. You can upload the original.');
  await crop.getByRole('button', { name: 'Insert original' }).click();
  await expect(photoDialog.getByRole('status')).toHaveText('The attachment could not be uploaded.');
  await expect(editor.locator('figure')).toHaveCount(0);
  const photoChooser = page.waitForEvent('filechooser');
  await photoDialog.getByRole('button', { name: 'Choose an image' }).click();
  await (await photoChooser).setFiles({ name: 'inline-photo.png', mimeType: 'image/png', buffer: photo });
  await expect(crop.getByRole('status')).toHaveText('262 × 148');
  const ratio = crop.getByLabel('Aspect ratio');
  await ratio.selectOption('1:1');
  await expect(crop.getByRole('status')).toHaveText('180 × 180');
  await crop.getByRole('button', { name: 'Resize bottom right' }).press('ArrowLeft');
  await expect(crop.getByRole('status')).toHaveText('178 × 178');
  const moveFrame = crop.getByRole('button', { name: 'Move crop frame' });
  const corner = await crop.getByRole('button', { name: 'Resize bottom right' }).boundingBox();
  await page.mouse.move(corner.x + corner.width / 2, corner.y + corner.height / 2);
  await page.mouse.down();
  await page.mouse.move(corner.x + corner.width / 2 - 145, corner.y + corner.height / 2 - 145);
  await page.mouse.up();
  const small = await moveFrame.boundingBox();
  expect(small.width).toBeLessThan(48);
  const photoStage = await crop.getByRole('img', { name: 'Image preview' }).boundingBox();
  await page.mouse.move(photoStage.x + 10, photoStage.y + 10);
  await page.mouse.down();
  await page.mouse.move(photoStage.x + 30, photoStage.y + 10);
  await page.mouse.up();
  const shifted = await moveFrame.boundingBox();
  expect(shifted.x - small.x).toBeCloseTo(20, 0);
  expect(shifted.width).toBeCloseTo(small.width, 0);
  await ratio.selectOption('free');
  await ratio.selectOption('1:1');
  const frame = await crop.getByRole('button', { name: 'Move crop frame' }).boundingBox();
  await page.mouse.move(frame.x + frame.width / 2, frame.y + frame.height / 2);
  await page.mouse.down();
  await page.mouse.move(frame.x + frame.width / 2 + 90, frame.y + frame.height / 2);
  await page.mouse.up();
  await crop.screenshot({ path: info.outputPath('visual-photo-crop.png') });
  await crop.getByRole('button', { name: 'Crop and insert' }).click();
  const inlinePhoto = editor.getByRole('img', { name: 'inline-photo.png' });
  await expect(inlinePhoto).toBeVisible();
  await expect(editor.locator('figure:has(img) + p')).toHaveText('After media');
  await expect.poll(() => inlinePhoto.evaluate(img => [img.naturalWidth, img.naturalHeight])).toEqual([180, 180]);
  expect(await inlinePhoto.evaluate(img => {
    const canvas = document.createElement('canvas');
    canvas.width = canvas.height = 1;
    const ctx = canvas.getContext('2d');
    ctx.drawImage(img, 2, 2, 1, 1, 0, 0, 1, 1);
    return [...ctx.getImageData(0, 0, 1, 1).data];
  })).toEqual([51, 102, 153, 255]);
  await expect(page).toHaveURL(postURL);

  const video = Buffer.from((await readFile(new URL('../../testdata/clip.mp4.b64', import.meta.url), 'utf8')).trim(), 'base64');
  await editor.press(endOfDocument);
  await editor.press('Enter');
  await editor.pressSequentially('After the video');
  await editor.press(startOfLine);
  await page.getByRole('button', { name: 'Insert video', exact: true }).click();
  const videoDialog = page.getByRole('dialog', { name: 'Insert video' });
  await expect(videoDialog.locator('input[type=file]')).toBeHidden();
  await expect(videoDialog.getByLabel('Create a compressed copy')).toBeHidden();
  await videoDialog.locator('input[type=file]').setInputFiles({
    name: 'inline-video.mp4', mimeType: 'video/mp4', buffer: video,
  });
  await expect(videoDialog.getByRole('status')).toContainText('Upload finished', { timeout: 60_000 });
  await videoDialog.getByRole('button', { name: 'Close' }).click();
  await expect(editor.locator('video')).toHaveCount(0);
  await page.getByRole('button', { name: 'Insert video', exact: true }).click();
  await videoDialog.getByRole('button', {name: 'inline-video.mp4', exact: true}).click({timeout: 60_000});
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
  const openPhoto = gallery.getByRole('button', { name: 'Open image: inline-photo.png' });
  await openPhoto.press('Enter');
  const photoPreview = page.getByRole('dialog', { name: 'inline-photo.png', exact: true });
  await expect(photoPreview.getByRole('img', { name: 'inline-photo.png' })).toBeVisible();
  await expect(page.locator('dialog.flint-record-detail')).toHaveAttribute('open', '');
  await expect(page).toHaveURL(/\/demo-messages$/);
  await photoPreview.screenshot({ path: info.outputPath('attachment-photo-preview.png') });
  await page.keyboard.press('Escape');
  await expect(photoPreview).not.toBeVisible();
  await expect(preview).toBeVisible();
  await expect(openPhoto).toBeFocused();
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

  const attachmentsRoute = '**/detail-attachments';
  await page.route(attachmentsRoute, async route => {
    const response = await route.fetch();
    const { items } = await response.json();
    const json = { items: items.map(item => ({ ...item, openInNewTab: true })) };
    await fulfillModified(route, response, { json });
  });
  await row.getByRole('button', { name: 'View', exact: true }).click();
  const photoLink = gallery.getByRole('link', { name: 'Open image: inline-photo.png' });
  await expect(photoLink).toHaveAttribute('target', '_blank');
  await expect(photoLink).toHaveAttribute('href', /\/detail-attachments\//);
  await preview.getByRole('button', { name: 'Close', exact: true }).click();
  await page.unroute(attachmentsRoute);

  await row.getByRole('link', { name: 'Edit', exact: true }).click();
  await expect(player).toHaveCount(1);
  await expect(editor.getByRole('img', { name: 'inline-photo.png' })).toBeVisible();
  expect(await player.getAttribute('src')).toBe(videoURL);
  await page.getByRole('button', { name: 'Remove video from text' }).click();
  await expect(player).toHaveCount(0);
  expect((await page.request.get(videoURL)).ok()).toBe(true);
  await page.getByRole('button', { name: 'Save', exact: true }).click();
  await expect(page).toHaveURL(/\/demo-messages$/);

  const interrupted = await page.context().newPage();
  await interrupted.goto(postURL);
  await interrupted.getByRole('button', {name: 'Insert video', exact: true}).click();
  // The final PATCH succeeds; the browser never POSTs complete or confirms an attachment.
  await interrupted.route('**/tus/*/complete', route => route.abort());
  const finalPatch = interrupted.waitForResponse(response =>
    response.request().method() === 'PATCH' && response.status() === 204);
  await interrupted.getByRole('dialog', {name: 'Insert video'}).locator('input[type=file]').setInputFiles({
    name: 'background-only.mp4', mimeType: 'application/octet-stream',
    buffer: Buffer.concat([video, Buffer.from([0, 0, 0, 8, 102, 114, 101, 101])]),
  });
  await finalPatch;
  await interrupted.close();
  await page.goto(postURL);
  await page.getByRole('button', {name: 'Insert video', exact: true}).click();
  await expect(page.getByRole('dialog', {name: 'Insert video'}).getByRole('button', {name: 'background-only.mp4', exact: true}))
    .toBeVisible({timeout: 30_000});
  await expect(editor.locator('video')).toHaveCount(0);

  await videoDialog.getByRole('button', { name: 'Close' }).click();
  await page.clock.install();
  let expiredReads = 0;
  await page.route('**/richtext-images/body', async route => {
    expiredReads++;
    await route.fulfill({ status: 401 });
  });
  await page.getByRole('button', { name: 'Insert video', exact: true }).click();
  await expect(videoDialog.getByRole('status')).toHaveText('Your session expired. Sign in again before retrying.');
  await page.clock.runFor(20_000);
  expect(expiredReads).toBe(1);
});

async function checkCropFormats(page, editHref) {
  const gif = Buffer.from('R0lGODlhAgABAIABAAAAAP///yH5BAEKAAEALAAAAAACAAEAAAICRAoAOw==', 'base64');
  const edit = new URL(editHref, page.url());
  for (const canCrop of [false, true]) {
    edit.searchParams.set('test_photo_format', canCrop ? 'gif-png' : 'gif-only');
    // An isolated tab exercises the first page load with each host declaration,
    // independent of Inertia's state or reloads after the other upload response.
    const variant = await page.context().newPage();
    try {
      await checkCropFormatVariant(variant, edit.href, canCrop, gif);
    } finally {
      await variant.close();
    }
  }
}

async function checkCropFormatVariant(page, editHref, canCrop, gif) {
  // Keep routing active through document and module loading. The caller
  // closes this tab after each format, including on a failed assertion.
  let documentBytes;
  await page.route(editHref, async route => {
    expect(documentBytes === undefined).toBe(true);
    expect(route.request().resourceType()).toBe('document');
    const response = await route.fetch();
    const html = await response.text();
    const body = html.replace(/(<script[^>]* data-page="app"[^>]*>)([\s\S]*?)(<\/script>)/, (_, start, json, end) => {
      const inertia = JSON.parse(json);
      inertia.props.richTextUploads.body.imageTypes = canCrop ? ['image/gif', 'image/png'] : ['image/gif'];
      return start + JSON.stringify(inertia).replaceAll('<', '\\u003c') + end;
    });
    expect(body !== html).toBe(true);
    documentBytes = Buffer.from(body);
    await fulfillModified(route, response, { body });
  });
  const loaded = await page.goto(editHref);
  expect(loaded.status()).toBe(200);
  expect(Number(loaded.headers()['content-length'])).toBe(documentBytes.length);
  expect((await loaded.body()).equals(documentBytes)).toBe(true);
  await page.getByRole('button', { name: 'Insert image', exact: true }).click();
  const picker = page.getByRole('dialog', { name: 'Insert image' });
  await expect(picker.locator('input[type=file]')).toHaveAttribute('accept', canCrop ? 'image/gif,image/png' : 'image/gif');
  await picker.locator('input[type=file]').setInputFiles({ name: 'allowed.gif', mimeType: 'image/gif', buffer: gif });
  const crop = page.getByRole('dialog', { name: 'Prepare image' });
  const size = crop.getByLabel('Aspect ratio');
  if (canCrop) {
    await expect(crop.getByRole('status')).toHaveText('2 × 1');
    await size.selectOption('1:1');
    await expect(crop.getByRole('status')).toHaveText('1 × 1');
  } else {
    await expect(size).toBeDisabled();
    await expect(crop.getByRole('status')).toHaveText('Cropping is unavailable for the allowed image formats. You can upload the original.');
  }
  // Capture the real multipart request without adding these probe files.
  const upload = '**/admin/demo-message-attachments';
  await page.route(upload, route => route.fulfill({ status: 422, json: {} }), { times: 1 });
  const [request] = await Promise.all([
    page.waitForRequest(req => req.method() === 'POST' && new URL(req.url()).pathname.endsWith('/demo-message-attachments')),
    crop.getByRole('button', { name: canCrop ? 'Crop and insert' : 'Insert original' }).click(),
  ]);
  const body = request.postDataBuffer();
  expect(body).toBeTruthy();
  if (canCrop) {
    expect(body.toString('latin1')).toContain('filename="allowed.png"\r\nContent-Type: image/png');
    expect(body.includes(Buffer.from([0x89, 0x50, 0x4e, 0x47]))).toBe(true);
  } else {
    expect(body.toString('latin1')).toContain('filename="allowed.gif"\r\nContent-Type: image/gif');
    expect(body.includes(gif)).toBe(true);
  }
  await expect(picker.getByRole('status')).toHaveText('The attachment could not be uploaded.');
}
