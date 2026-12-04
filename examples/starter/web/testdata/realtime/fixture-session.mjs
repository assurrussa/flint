import assert from 'node:assert/strict';

export async function fixtureCSRF(page) {
    const token = await page.locator('meta[name="csrf-token"]').getAttribute('content');
    assert.ok(token, 'the fixture page should supply a CSRF token');
    return token;
}

export async function refreshFixtureCSRF(page) {
    await page.evaluate(async () => {
        const response = await fetch('/', { cache: 'no-store' });
        if (!response.ok) throw new Error(`CSRF refresh returned HTTP ${response.status}`);
        const current = new DOMParser().parseFromString(await response.text(), 'text/html');
        document.querySelector('meta[name="csrf-token"]').content = current.querySelector('meta[name="csrf-token"]').content;
    });
}

export async function loginFixture(page, host, user, { inPlace = false } = {}) {
    if (!inPlace) await page.goto(host);
    const response = await page.request.post(host + '/login', {
        headers: { 'X-CSRF-TOKEN': await fixtureCSRF(page) },
        data: { email: user + '@example.test', password: 'echo-fixture-password' },
    });
    assert.equal(response.status(), 204, await response.text());
    if (inPlace) await refreshFixtureCSRF(page);
    else await page.reload();
}
