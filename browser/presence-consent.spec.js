const { expect } = require('@playwright/test');
const { test, openLive } = require('./open');
const { button } = require('./discussion');

const panel = page => page.getByRole('dialog', { name: 'Presence', exact: true });
const status = page => panel(page).getByRole('status');
const roster = page => panel(page).getByRole('list', { name: 'Current participants' });
const join = page => button(panel(page), 'Join presence');
const leave = page => button(panel(page), 'Leave presence');

async function openPanel(page, session) {
  const now = Date.now();
  await page.clock.install({ time: now });
  await page.clock.pauseAt(now + 10000);
  const url = await session.open('Review this passage.');
  await page.locator('#author').fill('Sam');
  await button(page, 'Presence').click();
  await page.keyboard.press('Tab');
  await expect(join(page)).toBeFocused();
  return url;
}

async function enter(page) {
  await page.keyboard.press('Enter');
  await expect(status(page)).toContainText(/^Joined/);
  await expect(leave(page)).toBeFocused();
}

test('holding Enter on Leave does not consent to another join', { tag: '@journey' }, async ({ page, session }) => {
  await openPanel(page, session);
  await enter(page);
  await page.keyboard.down('Enter');
  await expect(join(page)).toBeFocused();
  await page.keyboard.down('Enter');
  await page.keyboard.up('Enter');
  expect(await status(page).textContent()).toMatch(/^Left/);
  await expect(roster(page)).toBeHidden();
  await enter(page);
});

for (const input of ['Space', 'mouse']) {
  test(`releasing ${input} on an expired Leave does not join`, async ({ page, session }) => {
    await openPanel(page, session);
    await enter(page);
    if (input === 'Space') await page.keyboard.down('Space');
    else {
      await leave(page).hover();
      await page.mouse.down();
    }
    await page.clock.fastForward(61000);
    await expect(status(page)).toContainText(/expired/);
    if (input === 'Space') {
      await expect(join(page)).toBeFocused();
      await page.keyboard.up('Space');
    } else {
      await join(page).hover();
      await page.mouse.up();
    }
    expect(await status(page).textContent()).toMatch(/expired/);
    await expect(roster(page)).toBeHidden();
    await join(page).press('Space');
    await expect(status(page)).toContainText(/^Joined/);
  });
}

// Hold the real listener's answer, not the request: it has already observed
// the participants and issued or renewed this tab's lease.
async function holdReply(page) {
  const pending = Promise.withResolvers();
  await page.route('**/api/presence', async route => {
    const response = await route.fetch();
    pending.resolve({ route, response });
  }, { times: 1 });
  return pending;
}

for (const op of ['join', 'refresh']) {
  test(`a ${op} reply from before disconnect cannot restore the list`, async ({ page, context, session }) => {
    const url = await openPanel(page, session);
    const peer = await context.newPage();
    await openLive(peer, url);
    await peer.locator('#author').fill('Jo');
    await button(peer, 'Presence').click();
    await join(peer).click();
    await expect(status(peer)).toContainText(/^Joined/);
    if (op === 'refresh') await enter(page);
    const old = await holdReply(page);
    if (op === 'join') await page.keyboard.press('Enter');
    else await page.clock.fastForward(5500);
    const { route, response } = await old.promise;
    expect(route.request().postDataJSON().op).toBe(op);
    expect((await response.json()).participants).toContainEqual({ name: 'Jo', self: false });
    await context.setOffline(true);
    await expect(status(page)).toContainText(/Unavailable/);
    await context.setOffline(false);
    const departed = peer.waitForResponse(res =>
      res.url().endsWith('/api/presence') && res.request().postDataJSON().op === 'leave');
    await leave(peer).click();
    expect((await departed).ok()).toBe(true);
    const fresh = await holdReply(page);
    const delivered = page.waitForResponse('**/api/presence');
    await route.fulfill({ response });
    await (await delivered).finished();
    // Wait for the next request to prove the old reply has been handled,
    // but don't deliver a fresh list until we've checked the interruption.
    await page.clock.runFor(5500);
    const next = await fresh.promise;
    expect(next.route.request().postDataJSON().op).toBe('refresh');
    expect(await roster(page).isVisible()).toBe(false);
    await expect(status(page)).toContainText(/Unavailable/);
    await expect(leave(page)).toBeFocused();
    await next.route.fulfill({ response: next.response });
    await expect(status(page)).toContainText(/^Joined/);
    await expect(roster(page).getByRole('listitem')).toHaveText(['Sam You']);
  });
}
