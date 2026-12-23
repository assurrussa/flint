import { expect, test } from '@playwright/test';
import { fulfillModified } from './support.js';

const endOfDocument = process.platform === 'darwin' ? 'Meta+ArrowDown' : 'Control+End';

async function signInMessageOwner(page) {
  const email = 'messages-owner@example.test';
  const password = 'starter-formatted-messages';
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
}

test('formats, saves and reopens a message, with private images and only a text summary in the grid', async ({ page }, info) => {
  test.setTimeout(90_000);
  await page.setViewportSize({ width: 390, height: 844 });
  await page.emulateMedia({ colorScheme: info.project.name === 'vue' ? 'dark' : 'light' });
  await signInMessageOwner(page);
  await page.goto('/admin/demo-messages');
  const seedEdit = page.getByRole('row').filter({ hasText: 'A morning by the coast' })
    .getByRole('link', { name: 'Edit', exact: true });
  await page.goto(await seedEdit.getAttribute('href'));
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
    await seedBody.press(endOfDocument);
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
  const create = page.getByRole('link', { name: 'New record' });
  await page.goto(await create.getAttribute('href'));
  const message = page.getByRole('textbox', { name: 'Message', exact: true });
  const save = page.getByRole('button', { name: 'Save', exact: true });
  await expect(message).toBeEditable();
  await page.getByRole('textbox', { name: 'Subject', exact: true }).fill('Browser note');
  await save.click();
  await expect(message).toHaveAccessibleDescription('This field is required.');

  const toolbar = page.getByRole('group', { name: 'Text formatting' });
  const moreTools = toolbar.getByRole('button', { name: 'More formatting tools' });
  const counts = page.locator('.flint-richtext-count');
  await expect(counts).toHaveText('Words: 0 · Characters: 0');
  await expect(toolbar.getByRole('button', { name: 'Bold' })).toHaveAttribute('title', 'Bold');
  await expect(toolbar.getByRole('button', { name: 'Bold' }).locator('svg')).toBeVisible();
  const layout = await toolbar.evaluate(element => ({
    height: element.getBoundingClientRect().height,
    pageFits: document.documentElement.scrollWidth === window.innerWidth,
  }));
  expect(layout.height).toBeLessThan(55);
  expect(layout.pageFits).toBe(true);
  await expect(moreTools).toHaveAttribute('aria-expanded', 'false');
  await expect(toolbar.getByRole('button', { name: 'Insert table' })).toBeHidden();
  await moreTools.press('Enter');
  await expect(moreTools).toHaveAttribute('aria-expanded', 'true');
  expect(await toolbar.getByRole('button').evaluateAll(buttons => buttons.every(button => {
    const box = button.getBoundingClientRect();
    return box.width >= 44 && box.height >= 44;
  }))).toBe(true);
  await toolbar.getByRole('button', { name: 'Insert table' }).press('Escape');
  await expect(moreTools).toBeFocused();
  await expect(moreTools).toHaveAttribute('aria-expanded', 'false');
  await message.fill('Hello world');
  await expect(counts).toHaveText('Words: 2 · Characters: 11');
  await message.press('ControlOrMeta+a');
  await page.getByRole('button', { name: 'Bold', exact: true }).click();
  await expect(message.locator('strong')).toHaveText('Hello world');
  await message.press('ControlOrMeta+z');
  await expect(message.locator('strong')).toHaveCount(0);
  await message.press('ControlOrMeta+Shift+z');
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
  await page.getByRole('button', { name: 'Open navigation' }).click();
  await page.getByRole('dialog', { name: 'Navigation' }).getByRole('link', { name: 'Home', exact: true }).click();
  await page.getByRole('dialog', { name: 'Discard unsaved changes?' }).getByRole('button', { name: 'Cancel' }).click();
  await expect(message).toContainText('safe text');
  await save.click();
  await expect(row).toContainText('Hello world safe text');
  await row.getByRole('link', { name: 'Edit', exact: true }).click();
  await expect(message).toContainText('safe text');

  await test.step('formats a heading and lists, supports history, and reloads the saved body', async () => {
    await message.press(endOfDocument);
    await message.press('Enter');
    await page.keyboard.insertText('Packing notes');
    await moreTools.click();
    const heading = toolbar.getByRole('button', { name: 'Heading', exact: true });
    const headingDialog = page.getByRole('dialog', { name: 'Heading', exact: true });
    const chooseHeading = async (level) => {
      await heading.click();
      await headingDialog.getByRole('button', { name: level, exact: true }).click();
    };
    await chooseHeading('H2');
    await expect(message.locator('h2')).toHaveText('Packing notes');
    await page.getByRole('button', { name: 'Undo', exact: true }).click();
    await expect(message.locator('h2')).toHaveCount(0);
    await page.getByRole('button', { name: 'Redo', exact: true }).click();
    await expect(message.locator('h2')).toHaveText('Packing notes');

    await message.press('End');
    await message.press('Enter');
    await page.keyboard.insertText('Water');
    await page.getByRole('button', { name: 'Bullet list', exact: true }).click();
    await message.press('End');
    await message.press('Enter');
    await page.keyboard.insertText('Map');
    await expect(message.locator('ul > li')).toHaveText(['Water', 'Map']);
    await page.getByRole('button', { name: 'Numbered list', exact: true }).click();
    await expect(message.locator('ol > li')).toHaveText(['Water', 'Map']);
    await message.press('End');
    await message.press('Enter');
    await message.press('Enter');
    await page.keyboard.insertText('Travel details');
    await heading.focus();
    await heading.press('Enter');
    await expect(headingDialog.getByRole('button', { name: 'Normal text' })).toBeFocused();
    await headingDialog.getByRole('button', { name: 'H4', exact: true }).click();
    await expect(heading).toHaveAttribute('aria-pressed', 'true');
    await expect(message.locator('h4')).toHaveText('Travel details');
    const moreHeadings = [[3, 'Day plan'], [5, 'Gear list'], [6, 'Map notes']];
    for (const [level, title] of moreHeadings) {
      await message.press('End');
      await message.press('Enter');
      await page.keyboard.insertText(title);
      await chooseHeading(`H${level}`);
      await expect(message.locator(`h${level}`)).toHaveText(title);
    }
    await chooseHeading('Normal text');
    await expect(message.locator('h6')).toHaveCount(0);
    await expect(message.locator('p').last()).toHaveText('Map notes');
    await chooseHeading('H6');
    await message.press('End');
    await message.press('Enter');
    await page.keyboard.insertText('Bring a map.');
    const quote = toolbar.getByRole('button', { name: 'Block quote' });
    await quote.click();
    await expect(quote).toHaveAttribute('aria-pressed', 'true');
    await expect(message.locator('blockquote > p')).toHaveText('Bring a map.');
    await expect(counts).toHaveText('Words: 19 · Characters: 94');
    await save.click();
    await expect(row).toContainText('Packing notes Water Map');
    await expect(row.locator('h2, ol, li')).toHaveCount(0);
    await row.getByRole('link', { name: 'Edit', exact: true }).click();
    await expect(page).toHaveURL(/\/edit$/);
    await page.reload();
    await expect(message.locator('h2')).toHaveText('Packing notes');
    await expect(message.locator('ol > li')).toHaveText(['Water', 'Map']);
    await expect(message.locator('h4')).toHaveText('Travel details');
    for (const [level, title] of moreHeadings) await expect(message.locator(`h${level}`)).toHaveText(title);
    await expect(message.locator('blockquote > p')).toHaveText('Bring a map.');
    await expect(counts).toHaveText('Words: 19 · Characters: 94');
    const screenshot = info.outputPath('article-toolbar.png');
    await toolbar.locator('..').screenshot({ path: screenshot });
    await info.attach('article-toolbar', { path: screenshot, contentType: 'image/png' });
    await test.step('fits the desktop editor without a second toolbar row', async () => {
      await page.setViewportSize({ width: 1280, height: 800 });
      await expect(moreTools).toBeHidden();
      expect(await toolbar.evaluate(element => element.getBoundingClientRect().height)).toBeLessThan(55);
      const desktop = info.outputPath('article-toolbar-desktop.png');
      await toolbar.locator('..').screenshot({ path: desktop });
      await info.attach('article-toolbar-desktop', { path: desktop, contentType: 'image/png' });
      await page.setViewportSize({ width: 390, height: 844 });
    });
    await insertImage.click();
    const empty = page.getByRole('dialog', { name: 'Insert image' });
    await expect(empty).toContainText('No files to insert yet.');
    await expect(empty.getByRole('button', { name: 'Choose an image' })).toBeVisible();
    await empty.getByRole('button', { name: 'Close' }).click();
  });

  await test.step('edits a four-column table and preserves literal multiline code', async () => {
    await message.press(endOfDocument);
    await moreTools.click();
    await toolbar.getByRole('button', { name: 'Insert table', exact: true }).click();
    const insert = page.getByRole('dialog', { name: 'Insert table' });
    await insert.getByRole('spinbutton', { name: 'Columns' }).fill('4');
    await insert.getByRole('button', { name: 'Insert', exact: true }).click();
    const table = message.getByRole('table').first();
    const headers = table.getByRole('columnheader');
    await expect(headers).toHaveCount(4);
    await page.keyboard.insertText('Item');
    await page.keyboard.press('Tab');
    await page.keyboard.insertText('Quantity');
    await expect(headers.nth(0)).toHaveText('Item');
    await expect(headers.nth(1)).toHaveText('Quantity');
    const edit = toolbar.getByRole('button', { name: 'Edit table', exact: true });
    const actions = page.getByRole('dialog', { name: 'Edit table' });
    await edit.click();
    await actions.getByRole('button', { name: 'Add column' }).click();
    await expect(headers).toHaveCount(5);
    await edit.click();
    await actions.getByRole('button', { name: 'Delete column' }).click();
    await expect(headers).toHaveCount(4);
    await table.getByRole('cell').first().click();
    await page.keyboard.insertText('Notebook');
    await edit.click();
    await actions.getByRole('button', { name: 'Add row' }).click();
    await expect(table.getByRole('row')).toHaveCount(4);
    await edit.click();
    await actions.getByRole('button', { name: 'Delete row' }).click();
    await expect(table.getByRole('row')).toHaveCount(3);
    await table.getByRole('cell').first().click();
    await page.keyboard.insertText('Notebook');
    await page.keyboard.press('ControlOrMeta+Enter');
    expect(await message.evaluate(node => window.getSelection().anchorNode?.parentElement?.closest('table') === null &&
      node.contains(window.getSelection().anchorNode))).toBe(true);

    await toolbar.getByRole('button', { name: 'Code block', exact: true }).click();
    const literal = 'label := "<em>note</em>"\n  print(label)\n' + 'x'.repeat(160) + '\n';
    await message.evaluate((node, source) => {
      const clipboardData = new DataTransfer();
      clipboardData.setData('text/plain', source);
      node.dispatchEvent(new ClipboardEvent('paste', { clipboardData, bubbles: true, cancelable: true }));
    }, literal);
    const code = message.locator('pre code');
    await expect.poll(() => code.textContent()).toBe(literal);
    await expect(code.locator('em')).toHaveCount(0);
    await page.keyboard.press('ControlOrMeta+Enter');
    await page.keyboard.insertText('Back to normal text.');
    await expect(message.locator(':scope > p').last()).toHaveText('Back to normal text.');
    await toolbar.getByRole('button', { name: 'Insert table', exact: true }).click();
    await insert.getByRole('spinbutton', { name: 'Rows' }).fill('50');
    await insert.getByRole('spinbutton', { name: 'Columns' }).fill('50');
    await insert.getByRole('button', { name: 'Insert', exact: true }).click();
    await expect(insert.getByRole('status')).toContainText('does not fit');
    await expect(message.getByRole('table')).toHaveCount(1);
    await insert.getByRole('spinbutton', { name: 'Rows' }).fill('1');
    await insert.getByRole('spinbutton', { name: 'Columns' }).fill('49');
    await insert.getByRole('spinbutton', { name: 'Columns' }).press('Enter');
    const wide = message.getByRole('table').nth(1);
    const wideHeaders = wide.getByRole('columnheader');
    await expect(wide.getByRole('row')).toHaveCount(1);
    await expect(wideHeaders).toHaveCount(49);
    await wideHeaders.last().click();
    await edit.click();
    await actions.getByRole('button', { name: 'Add column' }).click();
    await expect(wideHeaders).toHaveCount(50);
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(390);
    await save.click();
    await row.getByRole('link', { name: 'Edit', exact: true }).click();
    await expect(page).toHaveURL(/\/edit$/);
    await page.reload();
    await expect(table.getByRole('row')).toHaveCount(3);
    await expect(headers).toHaveCount(4);
    await expect(table.getByRole('cell').first()).toHaveText('Notebook');
    await expect(wideHeaders).toHaveCount(50);
    await expect.poll(() => code.textContent()).toBe(literal);
    await expect(code.locator('em')).toHaveCount(0);
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(390);
    const screenshot = info.outputPath('editor-table-code.png');
    await toolbar.locator('..').screenshot({ path: screenshot });
    await info.attach('editor-table-code', { path: screenshot, contentType: 'image/png' });
    await moreTools.click();
    await wideHeaders.last().click();
    await edit.click();
    await actions.getByRole('button', { name: 'Delete table' }).click();
    await expect(message.getByRole('table')).toHaveCount(1);
    await save.click();
    await row.getByRole('link', { name: 'Edit', exact: true }).click();
    await expect(message.getByRole('table')).toHaveCount(1);
  });

  await test.step('attach, preview, download and detach a separate file from a saved post', async () => {
    const openAttachments = page.getByRole('link', { name: 'Attachments', exact: true });
    await expect(openAttachments).toHaveAttribute('href', /\/demo-message-attachments\?filter.post-id=\d+$/);
    const attachmentsURL = await openAttachments.getAttribute('href');
    await subject.fill('Unsaved post title');
    const discard = page.getByRole('dialog', { name: 'Discard unsaved changes?' });
    await openAttachments.click();
    await discard.getByRole('button', { name: 'Cancel' }).click();
    await expect(subject).toHaveValue('Unsaved post title');
    await openAttachments.click();
    await discard.getByRole('button', { name: 'Discard changes' }).click();
    await expect(page.getByRole('heading', { name: 'Files', exact: true })).toBeVisible();
    // The preceding save may show a toast above this action on a narrow screen.
    const closeSuccess = page.locator('.flint-notification[data-type="success"]')
      .getByRole('button', { name: 'Close notification' });
    if (await closeSuccess.first().isVisible()) await closeSuccess.first().click();
    await page.getByRole('link', { name: 'Attach a file' }).click();
    await expect(page.getByLabel('Post', { exact: true }).locator('option:checked')).toHaveText('Browser note');
    await page.getByRole('textbox', { name: 'File name', exact: true }).click();
    const png = Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+aChQAAAAASUVORK5CYII=', 'base64');
    await page.getByLabel('File', { exact: true }).setInputFiles({ name: 'sketch.png', mimeType: 'image/png', buffer: png });
    // The list's title action opens a new document. Back must go through
    // the browser's native beforeunload prompt, even for a file-only draft.
    const leaving = page.waitForEvent('dialog').then(async prompt => {
      expect(prompt.type()).toBe('beforeunload');
      await prompt.dismiss();
    });
    await page.evaluate(() => history.back());
    await leaving;
    await expect(page.getByLabel('File', { exact: true })).toHaveValue(/sketch\.png$/);
    await page.getByRole('textbox', { name: 'File name', exact: true }).fill('Coast sketch');
    await save.click();
    await expect(page).toHaveURL(attachmentsURL);
    const attachment = page.getByRole('row').filter({ hasText: 'Coast sketch' });
    const publication = attachment.getByRole('link', { name: 'Browser note', exact: true });
    await expect(publication).toHaveAttribute('href', /\/demo-messages\/\d+\/view$/);
    const parent = await publication.getAttribute('href');
    const size = await page.evaluate(bytes => new Intl.NumberFormat('en', { style: 'unit', unit: 'byte', unitDisplay: 'short' }).format(bytes), png.length);
    await expect(attachment).toContainText(size);
    await expect(attachment).toContainText('image/png');
    const open = attachment.getByRole('link', { name: 'Open file', exact: true });
    await expect(open).toHaveAttribute('href', /\?variant=primary$/);
    const opened = await page.request.get(await open.getAttribute('href'));
    expect(opened.headers()['content-disposition']).toMatch(/^inline/);
    expect(await opened.body()).toEqual(png);
    const thumbnail = attachment.getByRole('button', { name: 'Open image: File' });
    await expect(thumbnail.locator('img')).toHaveAttribute('src', /\?variant=preview$/);
    await thumbnail.click();
    const enlargement = page.getByRole('dialog', { name: 'File', exact: true });
    await expect(enlargement.getByRole('img', { name: 'File' })).toHaveAttribute('src', /\?variant=primary$/);
    await enlargement.getByRole('button', { name: 'Close image preview' }).click();
    await attachment.getByRole('button', { name: 'View', exact: true }).click();
    const fileDetails = page.getByRole('dialog', { name: 'View record' });
    await expect(fileDetails.getByText(size, { exact: true })).toBeVisible();
    const parentFromDetails = fileDetails.getByRole('link', { name: 'Browser note', exact: true });
    await expect(parentFromDetails).toHaveAttribute('href', parent);
    await expect(fileDetails.getByRole('link', { name: 'Open file', exact: true })).toHaveAttribute('href', /\?variant=primary$/);
    await expect(fileDetails.getByRole('link', { name: 'Download', exact: true })).toBeVisible();
    await fileDetails.getByRole('button', { name: 'Open image: File' }).click();
    await expect(enlargement.getByRole('img', { name: 'File' })).toHaveAttribute('src', /\?variant=primary$/);
    await enlargement.getByRole('button', { name: 'Close image preview' }).click();
    await parentFromDetails.click();
    await expect(page.getByRole('dialog', { name: /Browser note|View record/ })).toContainText('Browser note');
    await page.goto(attachmentsURL);
    const download = attachment.getByRole('link', { name: 'Download' });
    const downloaded = await page.request.get(await download.getAttribute('href'));
    expect(downloaded.headers()['content-disposition']).toMatch(/^attachment/);
    expect(await downloaded.body()).toEqual(png);
    await attachment.getByRole('link', { name: 'Edit', exact: true }).click();
    const preview = page.getByRole('link', { name: 'Preview image' });
    const image = await page.request.get(await preview.getAttribute('href'));
    expect(image.headers()['content-type']).toBe('image/png');
    expect(await image.body()).toEqual(png);
    await page.getByRole('textbox', { name: 'File name', exact: true }).fill('Annotated coast sketch');
    await save.click();
    await expect(page).toHaveURL(attachmentsURL);
    await expect(attachment).toContainText('Annotated coast sketch');
    await attachment.getByRole('link', { name: 'Edit', exact: true }).click();
    await expect(page.getByRole('textbox', { name: 'File name', exact: true })).toHaveValue('Annotated coast sketch');
    expect(await (await page.request.get(await preview.getAttribute('href'))).body()).toEqual(png);
    const backToPost = page.getByRole('link', { name: 'Back to post' });
    await expect(backToPost).toHaveAttribute('href', /\/demo-messages\/\d+\/edit$/);
    const unversionedEntries = [];
    const observeEntry = request => {
      const url = new URL(request.url());
      if (url.pathname.endsWith('/vendor/flint/app.js') && !url.search) unversionedEntries.push(url.pathname);
    };
    page.on('request', observeEntry);
    try {
      await backToPost.press('Enter');
      await expect(message).toContainText('safe text');
      expect(unversionedEntries).toEqual([]);
    } finally {
      page.off('request', observeEntry);
    }
    await expect(subject).toHaveValue('Browser note');
    // This is a normal new post; its picker must use its own attachment, not seed files.
    await message.locator('p').first().click();
    await insertImage.click();
    const picker = page.getByRole('dialog', { name: 'Insert image' });
    await expect(picker.getByRole('button', { name: 'Coastal landscape' })).toHaveCount(0);
    await picker.getByRole('button', { name: 'Annotated coast sketch' }).click();
    const inline = message.getByRole('img', { name: 'Annotated coast sketch' });
    await expect(inline).toBeVisible();
    await save.click();
    await row.getByRole('link', { name: 'Edit', exact: true }).click();
    await expect(page).toHaveURL(/\/edit$/);
    await page.reload();
    await expect(inline).toBeVisible();
    const inlineURL = await inline.getAttribute('src');
    expect(await (await page.request.get(inlineURL)).body()).toEqual(png);
    await openAttachments.click();
    await attachment.getByRole('button', { name: 'Delete', exact: true }).click();
    const confirmDetach = page.getByRole('dialog', { name: 'Delete this record?' });
    const rejectedDetach = page.waitForResponse(response =>
      response.request().method() === 'DELETE' && response.status() === 422);
    await confirmDetach.getByRole('button', { name: 'Delete', exact: true }).click();
    expect(await (await rejectedDetach).text()).toContain('Remove this image from the post text before detaching it.');
    await expect(page.locator('.flint-notification').filter({
      hasText: 'Remove this image from the post text before detaching it.',
    })).toBeVisible();
    await expect(attachment).toBeVisible();
    await page.goto('/admin/demo-messages');
    await row.getByRole('link', { name: 'Edit', exact: true }).click();
    await message.locator('figure').filter({ has: page.getByRole('img', { name: 'Annotated coast sketch' }) })
      .getByRole('button', { name: 'Remove image from text' }).click();
    await save.click();
    await row.getByRole('link', { name: 'Edit', exact: true }).click();
    await expect(inline).toHaveCount(0);
    await openAttachments.click();
    await expect(attachment).toBeVisible();
    await info.attach('post-attachments', { body: await page.screenshot(), contentType: 'image/png' });
    if (await closeSuccess.first().isVisible()) await closeSuccess.first().click();
    await page.getByRole('link', { name: 'Attach a file' }).click();
    await page.getByRole('textbox', { name: 'File name', exact: true }).fill('Field notes');
    const payload = Buffer.from('Notes from the coast.\n');
    const upload = page.getByLabel('File', { exact: true });
    const fileCard = page.locator('.flint-file-field').filter({ has: upload });
    await expect(fileCard).toContainText('PDF, TXT, JPEG, PNG, WebP, MP4, WebM · Up to 8 MiB');
    await upload.setInputFiles({ name: 'field-notes.txt', mimeType: 'text/plain', buffer: payload });
    await expect(fileCard).toContainText('field-notes.txt');
    await expect(fileCard).toContainText('Replace file');
    await save.click();
    const notes = page.getByRole('row').filter({ hasText: 'Field notes' });
    await expect(notes).toContainText('Browser note');
    await expect(notes).toContainText('text/plain');
    await expect(notes.getByRole('link', { name: 'Open file', exact: true })).toHaveCount(0);
    await expect(page).toHaveURL(attachmentsURL);
    const notesURL = await notes.getByRole('link', { name: 'Download' }).getAttribute('href');
    const textFile = await page.request.get(notesURL);
    expect(textFile.ok()).toBe(true);
    expect(textFile.headers()['content-disposition']).toMatch(/^attachment/);
    expect(await textFile.body()).toEqual(payload);
    expect((await page.request.get(notesURL + '?variant=preview')).status()).toBe(404);
    const oldURL = await download.getAttribute('href');
    const dialog = page.getByRole('dialog', { name: 'Delete this record?' });
    await attachment.getByRole('button', { name: 'Delete', exact: true }).click();
    await dialog.getByRole('button', { name: 'Delete', exact: true }).click();
    await expect(attachment).toHaveCount(0);
    expect((await page.request.get(oldURL)).status()).toBe(404);
    await expect(notes).toBeVisible();
    expect(await (await page.request.get(notesURL)).body()).toEqual(payload);
    await page.goto('/admin/demo-messages');
    await row.getByRole('button', { name: 'Move to trash', exact: true }).click();
    await page.getByRole('dialog', { name: 'Move this record to trash?' })
      .getByRole('button', { name: 'Move to trash', exact: true }).click();
    await expect(row).toHaveCount(0);
    expect((await page.request.get(notesURL)).status()).toBe(404);
    await page.goto(attachmentsURL);
    await expect(page.getByRole('heading', { name: 'Files', exact: true })).toBeVisible();
    await expect(notes).toHaveCount(0);
    await expect(page.getByRole('link', { name: 'Attach a file' })).toHaveCount(0);

    await page.goto('/admin/demo-messages?filter.deleted=true');
    await expect(row).toBeVisible();
    await row.getByRole('button', { name: 'Restore', exact: true }).click();
    await expect(row).toHaveCount(0);
    await page.goto('/admin/demo-messages');
    await row.getByRole('link', { name: 'Edit', exact: true }).click();
    await expect(message).toContainText('safe text');
    await openAttachments.click();
    await expect(notes).toBeVisible();
    expect(await (await page.request.get(notesURL)).body()).toEqual(payload);
  });

  await test.step('selects versioned message rows and trashes them as one action', async () => {
    await page.goto('/admin/demo-messages');
    await expect(page.getByRole('columnheader', { name: 'ID', exact: true })).toBeVisible();
    for (const record of [row, seeded]) {
      const editPath = await record.getByRole('link', { name: 'Edit', exact: true }).getAttribute('href');
      const id = editPath.match(/\/(\d+)\/edit$/)[1];
      await expect(record.getByRole('cell', { name: id, exact: true })).toBeVisible();
      await record.getByRole('checkbox', { name: 'Select record ' + id }).check();
    }
    const move = page.getByRole('button', { name: 'Move selected to trash (2)' });
    const confirm = page.getByRole('dialog', { name: 'Move selected records to trash?' });
    await move.click();
    await confirm.getByRole('button', { name: 'Cancel' }).click();
    await expect(row).toBeVisible();
    await expect(seeded).toBeVisible();
    await move.click();
    await confirm.getByRole('button', { name: 'Move to trash' }).click();
    await expect(row).toHaveCount(0);
    await expect(seeded).toHaveCount(0);
    await page.goto('/admin/demo-messages?filter.deleted=true');
    await expect(row).toBeVisible();
    await expect(seeded).toBeVisible();
  });
});

test('round-trips HTML annotations alongside RichText', async ({ page }, info) => {
  await signInMessageOwner(page);
  await page.goto('/admin/demo-messages/create');

  const subject = 'HTML annotation browser fixture';
  const message = page.getByRole('textbox', { name: 'Message', exact: true });
  const richText = page.getByRole('group', { name: 'Text formatting' });
  const editor = page.locator('.flint-html-editor');
  const source = editor.locator('textarea');
  const visual = editor.locator('[contenteditable="true"]');
  const sourceMode = editor.locator('[data-html-mode="source"]');
  const visualMode = editor.locator('[data-html-mode="visual"]');
  const save = page.getByRole('button', { name: 'Save', exact: true });
  const row = page.getByRole('row').filter({ hasText: subject });

  await page.getByRole('textbox', { name: 'Subject', exact: true }).fill(subject);
  await message.fill('Preserve this RichText');
  await message.press('ControlOrMeta+a');
  await richText.getByRole('button', { name: 'Bold', exact: true }).click();
  await expect(message.locator('strong')).toHaveText('Preserve this RichText');

  const html = '<p>Привет &amp; {"key": 1} &lt;x/&gt;</p>\n<p>Make it bold</p>';
  await expect(source).toBeVisible();
  await expect(source).toHaveValue('');
  await source.fill(html);
  await visualMode.click();
  await expect(source).toBeHidden();
  await expect(visual.locator('p')).toHaveText(['Привет & {"key": 1} <x/>', 'Make it bold']);
  await sourceMode.click();
  await expect(source).toHaveValue(html);
  await save.click();
  await row.getByRole('link', { name: 'Edit', exact: true }).click();
  await expect(source).toHaveValue(html);
  await expect(message.locator('strong')).toHaveText('Preserve this RichText');

  await visualMode.click();
  // The editor sets focus on the next frame. Select through the browser
  // after that handoff so the editor and DOM agree on the active range.
  await expect(visual).toBeFocused();
  await visual.press(endOfDocument);
  await visual.press(process.platform === 'darwin' ? 'Meta+Shift+ArrowLeft' : 'Shift+Home');
  await expect.poll(() => visual.evaluate(node => node.ownerDocument.getSelection()?.toString())).toBe('Make it bold');
  await editor.locator('[data-html-action="bold"]').click();
  await expect(visual.locator('b, strong')).toHaveText('Make it bold');
  await sourceMode.click();
  await expect(source).toHaveValue(/<(b|strong)>Make it bold<\/\1>/);
  const formattedHTML = await source.inputValue();
  await visualMode.click();
  await expect(visual.locator('b, strong')).toHaveText('Make it bold');
  await save.click();
  await row.getByRole('link', { name: 'Edit', exact: true }).click();
  await expect(visual).toBeHidden();
  await expect(source).toHaveValue(formattedHTML);
  await expect(message.locator('strong')).toHaveText('Preserve this RichText');

  await source.fill('<p>Format me</p>');
  await page.setViewportSize({ width: 320, height: 740 });
  await visualMode.click();
  await expect(visual).toBeFocused();
  await visual.press('ControlOrMeta+a');
  const action = key => editor.locator(`[data-html-action="${key}"]`).click();
  await action('italic');
  await action('underline');
  await expect(visual.locator('em')).toHaveText('Format me');
  await expect(visual.locator('u')).toHaveText('Format me');
  await editor.getByRole('button', { name: 'More formatting tools' }).click();
  await action('bullets');
  await expect(visual.locator('ul li')).toHaveText('Format me');
  await action('numbered');
  await expect(visual.locator('ol li')).toHaveText('Format me');
  await action('clear');
  await expect(visual.locator('u, em, ol, ul')).toHaveCount(0);
  await sourceMode.click();
  await expect(source).toHaveValue('<p>Format me</p>');
  await expect(editor.getByRole('button', { name: 'More formatting tools' })).toBeHidden();
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(320);
  await page.setViewportSize({ width: 1280, height: 800 });

  const sample = '<p><strong>Open studio</strong></p>\n<p>Saturday, 10:00 &amp; 14:00</p>\n<ul><li>Guided tour</li><li>Print workshop</li></ul>';
  await source.fill(sample);
  const capture = async mode => {
    const path = info.outputPath('html-' + mode + '.png');
    await editor.screenshot({ path });
    await info.attach('html-' + mode, { path, contentType: 'image/png' });
  };
  await capture('source');
  await visualMode.click();
  await expect(visual.locator('li')).toHaveText(['Guided tour', 'Print workshop']);
  await capture('visual');
  expect(await visual.evaluate(node => {
    const drop = new DragEvent('drop', { bubbles: true, cancelable: true });
    node.dispatchEvent(drop);
    return drop.defaultPrevented;
  })).toBe(true);
  await sourceMode.click();
  await expect(source).toHaveValue(sample);
  for (const original of [
    '<!doctype html><html><body class="letter"><p>Hi</p></body></html>',
    '<head></head><p>Hi</p>',
    '<p>One</p>&nbsp;<p>Two</p>',
    '<p>One<p>Two</p>',
  ]) {
    await source.fill(original);
    await visualMode.click();
    await expect(editor.getByRole('status')).toBeVisible();
    await sourceMode.click();
    await expect(source).toHaveValue(original);
  }

  const complexHTML = '  <details><summary>Details</summary><p>Keep this &amp; that</p></details>\n';
  await source.fill(complexHTML);
  await visualMode.click();
  await expect(editor.getByRole('status')).toBeVisible();
  await expect(visual).toBeHidden();
  await expect(source).toHaveValue(complexHTML);
  await save.click();
  await row.getByRole('link', { name: 'Edit', exact: true }).click();
  await expect(source).toHaveValue(complexHTML);
  await expect(message.locator('strong')).toHaveText('Preserve this RichText');
});

test('HTML undo restores NULL and leaves other edits independent', async ({ page }) => {
  await signInMessageOwner(page);
  await page.goto('/admin/demo-messages/create');
  const name = 'Nullable HTML undo fixture';
  const subject = page.getByRole('textbox', { name: 'Subject', exact: true });
  const save = page.getByRole('button', { name: 'Save', exact: true });
  const editor = page.locator('.flint-html-editor');
  const visual = editor.locator('[contenteditable="true"]');
  await subject.fill(name);
  await page.getByRole('textbox', { name: 'Message', exact: true }).fill('Body only');
  await save.click();
  await page.getByRole('row').filter({ hasText: name }).getByRole('link', { name: 'Edit', exact: true }).click();
  await expect(editor.locator('textarea')).toBeVisible();
  const editUrl = page.url();
  const storedHTML = async () => {
    await page.goto(editUrl);
    return JSON.parse(await page.locator('script[data-page]').first().textContent()).props.record.values.html_annotation;
  };
  expect(await storedHTML()).toBeNull();
  const source = editor.locator('textarea');
  await source.press('x');
  await expect(save).toBeEnabled();
  await source.press('ControlOrMeta+z');
  await expect(save).toBeDisabled();
  await editor.locator('[data-html-mode="visual"]').click();
  await expect(save).toBeDisabled();
  await visual.press('x');
  await expect(save).toBeEnabled();
  await visual.press('ControlOrMeta+z');
  await expect(visual).toHaveText('');
  await expect(save).toBeDisabled({ timeout: 1500 });
  await visual.press('ControlOrMeta+Shift+z');
  await expect(visual).toHaveText('x');
  await expect(save).toBeEnabled();
  await visual.press('ControlOrMeta+z');
  await expect(save).toBeDisabled();
  await subject.fill(name + ' saved');
  const patch = page.waitForRequest(request => request.method() === 'PATCH');
  await save.click();
  expect((await patch).postDataJSON().values).toEqual({ subject: name + ' saved' });
  await expect(page.getByRole('row').filter({ hasText: name + ' saved' })).toBeVisible();
  expect(await storedHTML()).toBeNull();
});

test('HTML marks can nest in equivalent orders without changing the source', async ({ page }) => {
  await signInMessageOwner(page);
  await page.goto('/admin/demo-messages/create');
  const editor = page.locator('.flint-html-editor');
  const source = editor.locator('textarea');
  const visual = editor.locator('[contenteditable="true"]');
  for (const original of [
    '<p><strong><em>Text</em></strong></p>',
    '<p><em><strong>Text</strong></em></p>',
    '<p><i>Before <u><b>Text</b></u> after</i></p>',
  ]) {
    await source.fill(original);
    await editor.locator('[data-html-mode="visual"]').click();
    await expect(visual).toBeVisible({ timeout: 1500 });
    await expect(visual.locator('strong')).toHaveText('Text');
    await expect(visual.locator('em').filter({ hasText: 'Text' })).toBeVisible();
    if (original.includes('<u>')) await expect(visual.locator('u')).toHaveText('Text');
    await visual.press('x');
    await visual.press('ControlOrMeta+z');
    await editor.locator('[data-html-mode="source"]').click();
    await expect(source).toHaveValue(original);
  }
  for (const original of [
    '<p><em><strong class="keep">Text</strong></em></p>',
    '<p><em><strong>Text</em></strong></p>',
    '<p><em></em>Text</p>',
    '<strong><p>Text</p></strong>',
  ]) {
    await source.fill(original);
    await editor.locator('[data-html-mode="visual"]').click();
    await expect(editor.getByRole('status')).toBeVisible();
    await expect(source).toHaveValue(original);
  }
});

test('form groups reveal server errors and retain formatted drafts when tabs become hidden', async ({page}) => {
  await signInMessageOwner(page);
  await page.goto('/admin/demo-messages');
  // Supply an alternative host presentation over the regular Inertia page.
  // Validation, the mutation, and the editors are the starter's own.
  await page.route('**/admin/demo-messages/create', async route => {
    const response = await route.fetch();
    const data = await response.json();
    // Use the JSON form adapter so a redirect does not replace this fixture
    // with the standard starter layout after the real validation failure.
    data.props.nativeForms = false;
    data.props.resource.presentation = {
      createLayout: { tabs: [
        { key: 'subject', title: 'Heading', fields: ['subject'] },
        { key: 'body', title: 'Article', sections: [
          { title: 'Body', fields: ['body'], collapsible: true, collapsed: true },
        ] },
        { key: 'notes', title: 'Markup', fields: ['html_annotation'] },
      ] },
      rules: { html_annotation: { visibleWhen: { field: 'subject', equals: 'With notes' } } },
    };
    await fulfillModified(route, response, { json: data });
  });
  await page.getByRole('link', {name: 'New record'}).click();
  const heading = page.getByRole('tab', {name: 'Heading'});
  const article = page.getByRole('tab', {name: 'Article'});
  const notes = page.getByRole('tab', {name: 'Markup'});
  const subject = page.getByRole('textbox', {name: 'Subject', exact: true});
  const body = page.getByRole('textbox', {name: 'Message', exact: true});
  await expect(heading).toBeVisible();
  await expect(notes).toBeHidden();
  await subject.fill('With notes');
  await notes.click();
  const editor = page.locator('.flint-html-editor');
  await editor.locator('textarea').fill('<p><em>Keep HTML</em></p>');
  await editor.locator('[data-html-mode="visual"]').click();
  await expect(editor.locator('em')).toHaveText('Keep HTML');
  await heading.click();
  await subject.fill('Plain');
  await expect(notes).toBeHidden();
  await page.getByRole('button', {name: 'Save', exact: true}).click();
  await expect(article).toHaveAttribute('aria-selected', 'true');
  await expect(body).toBeVisible();
  await expect(body).toHaveAccessibleDescription('This field is required.');
  await body.fill('Keep rich text');
  await body.press('ControlOrMeta+a');
  await page.getByRole('group', {name: 'Text formatting'}).getByRole('button', {name: 'Bold', exact: true}).click();
  await heading.click();
  await subject.fill('With notes');
  await notes.click();
  await expect(editor.locator('em')).toHaveText('Keep HTML');
  await article.click();
  await expect(body.locator('strong')).toHaveText('Keep rich text');
  await heading.click();
  await subject.fill('Without notes');
  await page.getByRole('button', {name: 'Save', exact: true}).click();
  const row = page.getByRole('row').filter({hasText: 'Without notes'});
  await row.getByRole('link', {name: 'Edit', exact: true}).click();
  await expect(body.locator('strong')).toHaveText('Keep rich text');
  await expect(editor.locator('textarea')).toHaveValue('');
});

test('header shortcut opens a shareable image selection on desktop and mobile', async ({ page }, info) => {
  await page.setViewportSize({ width: 1440, height: 900 });
  await signInMessageOwner(page);
  const shortcut = page.locator('[data-header-link="starter.images"]:visible');
  const path = '/admin/demo-message-attachments?filter.images=true';
  await expect(shortcut).toHaveAttribute('href', path);
  await page.setViewportSize({ width: 390, height: 844 });
  const menu = page.locator('.flint-header-links > details > summary');
  await menu.focus();
  await page.keyboard.press('Enter');
  await expect(shortcut).toHaveAccessibleName('Images');
  if (process.env.FLINT_REVIEW_SHOTS && info.project.name === 'vue') {
    await page.screenshot({ path: process.env.FLINT_REVIEW_SHOTS + '/images-vue.png', animations: 'disabled' });
  }
  await page.keyboard.press('Escape');
  await expect(menu).toBeFocused();
  await expect(shortcut).toHaveCount(0);
  await menu.click();
  await shortcut.click();
  await expect(page).toHaveURL(path);
  await expect(shortcut).toHaveCount(0);
  await expect(page.getByRole('button', { name: 'Remove filter Images' })).toBeVisible();
  await page.reload();
  await expect(page.getByRole('button', { name: 'Remove filter Images' })).toBeVisible();
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
});
