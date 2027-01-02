import assert from 'node:assert/strict';

const { chromium } = await import(process.env.KIKO_PLAYWRIGHT_MODULE || 'playwright');
const [origin, workspace, action] = process.argv.slice(2);
let input = '';
for await (const chunk of process.stdin) input += chunk;
const [token, value] = input.split('\n');
const browser = await chromium.launch({ channel: process.env.KIKO_PLAYWRIGHT_CHANNEL || 'chrome' });
try {
  const ctx = await browser.newContext({ viewport: { width: 1440, height: 960 }, locale: 'zh-CN' });
  await ctx.addCookies([{ name: 'kiko_session', value: token, url: origin, httpOnly: true }]);
  const page = await ctx.newPage();
  page.setDefaultTimeout(15_000);
  const pairing = action === 'pair';
  const view = pairing ? 'settings' : 'platform-admin';
  await page.goto(origin + '/#/?' + new URLSearchParams({ view, ws: workspace, sub: 'devices' }));
  if (pairing) {
    await page.locator('.device-heading button').click();
    await page.locator('#device-code').fill(value);
    const submit = page.locator('.pairing [type=submit]');
    await submit.click();
    await page.locator('.pair-summary').waitFor();
    const approval = page.waitForResponse(r => r.url().endsWith('/device-grants'));
    await submit.click();
    assert.equal((await approval).status(), 201);
    await page.locator('.pairing').waitFor({ state: 'hidden' });
  } else {
    const row = page.locator('.device-row').filter({ has: page.locator('[data-status=online]') });
    const actions = row.locator('.device-actions button');
    await actions.first().click();
    await row.locator('.device-details').getByText(value, { exact: true }).waitFor();
    assert.match(await row.innerText(), /Tester/);
    assert.equal(await row.locator('.device-caps span').count(), 3);
    assert.equal(await page.locator('.device-row').count(), 2);
    if (process.env.KIKO_TEST_DEVICE_SCREENSHOT) {
      await page.screenshot({ path: process.env.KIKO_TEST_DEVICE_SCREENSHOT });
    }
    await actions.nth(1).click();
    const revoked = page.waitForResponse(r => r.url().endsWith('/platform/devices/' + value + '/revoke'));
    await page.locator('.n-modal .device-actions button:last-child').click();
    assert.equal((await revoked).status(), 204);
    await row.waitFor({ state: 'hidden' });
  }
  await ctx.close();
} finally {
  await browser.close();
}
