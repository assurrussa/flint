import { expect, test } from '@playwright/test';
import { field, signIn, signInDirectory } from './support.js';

const independent = process.env.FLINT_TEST_INDEPENDENT_AUTH === '1';
const login = independent ? signInDirectory : signIn;
const profileURL = '/panel/settings/profile';

async function save(page, status = 200) {
  const response = page.waitForNavigation();
  await page.getByRole('button', { name: 'Save profile' }).click();
  expect((await response).status()).toBe(status);
  await expect(page).toHaveURL(new RegExp(profileURL + '$'));
}

async function admitSecondMember(page) {
  await page.goto('/panel/access');
  await page.getByRole('tab', { name: 'Members' }).click();
  await field(page, 'Member namespace').fill('flint-admin');
  await field(page, 'Member subject').fill('2');
  await page.getByRole('button', { name: 'Add member' }).click();
  await expect(page.getByRole('region', { name: 'Members', exact: true }).getByText('flint-admin/2', { exact: true })).toBeVisible();
}

test('edit personal fields on the stock profile with an isolated second session', async ({ page, browser, baseURL }) => {
  await login(page);
  if (independent) await admitSecondMember(page);
  await page.goto('/panel');
  await page.locator('.flint-account summary').click();
  await page.getByRole('link', { name: 'Profile', exact: true }).click();
  await expect(page).toHaveURL(new RegExp(profileURL + '$'));
  await page.setViewportSize({ width: 375, height: 812 });
  const name = field(page, 'Display name');
  const patronymic = field(page, 'Patronymic');
  const jobTitle = field(page, 'Job title');
  await expect(name).toHaveValue('');
  await patronymic.fill('  Petrovich  ');
  await page.locator('main .flint-profile-header a').click();
  const discard = page.getByRole('dialog', { name: 'Discard unsaved changes?' });
  await discard.getByRole('button', { name: 'Cancel' }).click();
  await expect(patronymic).toHaveValue('  Petrovich  ');
  await save(page);
  await page.reload();
  await expect(patronymic).toHaveValue('Petrovich');
  await expect(name).toHaveValue('');

  // A failed validation must retain the draft without committing any field.
  await name.fill('Alex Example');
  await jobTitle.fill('x'.repeat(101));
  await save(page, 422);
  await expect(name).toHaveValue('Alex Example');
  await expect(jobTitle).toHaveAccessibleDescription('Use up to 100 characters on a single line.');
  await page.goto(profileURL);
  await expect(name).toHaveValue('');
  await expect(jobTitle).toHaveValue('');
  await name.fill('Alex Example');
  await jobTitle.fill('Director');
  await save(page);
  await expect(page.getByRole('heading', { name: 'Alex Example' })).toBeVisible();
  await expect(patronymic).toHaveValue('Petrovich');

  const token = await page.locator('.flint-profile input[name="_token"]').inputValue();
  const forged = await page.request.post(profileURL, { form: { _token: token, id: '2', patronymic: 'Wrong' } });
  expect(forged.status()).toBe(400);
  const other = await browser.newContext({ baseURL });
  try {
    const actor = await other.newPage();
    await actor.goto(profileURL);
    await expect(actor).toHaveURL(/\/login(?:\?|$)/);
    await login(actor, independent ? 'directory-member@example.test' : 'editor@example.test');
    await actor.goto(profileURL);
    await expect(field(actor, 'Patronymic')).toHaveValue('');
    await field(actor, 'Patronymic').fill('Ivanovich');
    await save(actor);
    await page.reload();
    await expect(patronymic).toHaveValue('Petrovich');
    await patronymic.clear();
    await save(page);
    await page.reload();
    await expect(patronymic).toHaveValue('');
    await expect(jobTitle).toHaveValue('Director');
    await expect(name).toHaveValue('Alex Example');
    await actor.reload();
    await expect(field(actor, 'Patronymic')).toHaveValue('Ivanovich');
  } finally {
    await other.close();
  }
});

test('switching to Russian keeps a Unicode draft until reload', async ({ page }) => {
  await login(page);
  await page.goto(profileURL);
  await page.setViewportSize({ width: 375, height: 812 });
  const name = field(page, 'Display name');
  const patronymic = field(page, 'Patronymic');
  const jobTitle = field(page, 'Job title');
  await name.fill('Taylor Morgan');
  await patronymic.fill('Иванович');
  await jobTitle.fill('Editor');
  await save(page);
  await expect(patronymic).toHaveValue('Иванович');
  await name.fill('Алексей Смирнов');
  await patronymic.fill('Сергеевич');
  await jobTitle.clear();
  if (!await page.locator('.flint-locale summary').isVisible()) await page.locator('.flint-utilities > summary').click();
  await page.locator('.flint-locale summary').click();
  await page.getByRole('button', { name: 'Русский', exact: true }).click();
  await expect(field(page, 'Отображаемое имя')).toHaveValue('Алексей Смирнов');
  await expect(field(page, 'Отчество')).toHaveValue('Сергеевич');
  await expect(field(page, 'Должность')).toHaveValue('');
  await expect(page.getByRole('button', { name: 'Сохранить профиль' })).toBeVisible();
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
  page.once('dialog', dialog => dialog.accept());
  await page.reload();
  await expect(field(page, 'Отображаемое имя')).toHaveValue('Taylor Morgan');
  await expect(field(page, 'Отчество')).toHaveValue('Иванович');
  await expect(field(page, 'Должность')).toHaveValue('Editor');
});
