import assert from 'node:assert/strict';

export async function fixtureCSRF(page) {
    const token = await page.locator('meta[name="csrf-token"]').getAttribute('content');
    assert.ok(token, 'the fixture page should supply a CSRF token');
    return token;
}

export async function loginFixture(page, host, user) {
    await page.goto(host);
    const response = await page.request.post(host + '/login', {
        headers: { 'X-CSRF-TOKEN': await fixtureCSRF(page) },
        data: { email: user + '@example.test', password: 'echo-fixture-password' },
    });
    assert.equal(response.status(), 204, await response.text());
    await page.reload();
}
