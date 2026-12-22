const { expect } = require('@playwright/test');
const { test, join } = require('./present');
const { button } = require('./discussion');

const source = '# Recover a stalled queue\n\nKeep the lease short.';
const tools = page => page.locator('#review-tools > summary');
const tooltip = page => page.locator('.bar-tooltip');
const dialogFor = (page, name) => page.getByRole('dialog', { name, exact: true });

async function expectTouchTarget(control) {
  await expect(control).toBeVisible();
  const { width, height } = await control.boundingBox();
  expect(Math.min(width, height)).toBeGreaterThanOrEqual(44);
}

test('discover desktop utilities with mouse or keyboard and dismiss the tooltip', { tag: '@journey' }, async ({ page, session }) => {
  await page.setViewportSize({ width: 1280, height: 800 });
  await session.open(source);
  const tip = tooltip(page);
  await expect(tools(page)).toBeHidden();
  await expect(button(page, 'Review activity')).toBeVisible();

  for (const name of ['Search', 'Outline', 'Commands', 'Settings']) {
    const control = button(page, name);
    await expect(control).toHaveAccessibleName(name);
    await control.hover();
    await expect(tip).toBeVisible();
    await expect(tip).toContainText(name);
    if (name === 'Commands') await expect(tip).toHaveText(/Commands\s*(Ctrl\+K|⌘ K)/);
    if (name === 'Settings') await expect(tip).toHaveText('Settings');
  }

  const box = await tip.boundingBox();
  const settings = await button(page, 'Settings').boundingBox();
  expect(box.x).toBeGreaterThanOrEqual(0);
  expect(box.x + box.width).toBeLessThanOrEqual(1280);
  expect(box.y).toBeGreaterThanOrEqual(settings.y + settings.height);
  await page.mouse.move(box.x + box.width / 2, box.y + box.height / 2, { steps: 8 });
  await expect(tip).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(tip).toBeHidden();

  await page.mouse.move(8, 400);
  await button(page, 'Search').press('Tab');
  const outline = button(page, 'Outline');
  await expect(outline).toBeFocused();
  await expect(tip).toHaveText(/Outline\s*O/);
  await page.keyboard.press('Escape');
  await expect(tip).toBeHidden();
  await expect(outline).toBeFocused();
  await outline.press('Enter');
  const dialog = dialogFor(page, 'Outline');
  await expect(dialog).toBeVisible();
  await button(dialog, 'Close').press('Enter');
  await expect(outline).toBeFocused();
});

test('use compact Tools from the keyboard and return to the visible opener', { tag: '@journey' }, async ({ page, session }) => {
  await page.setViewportSize({ width: 320, height: 700 });
  await session.open(source);
  const author = page.getByRole('textbox', { name: 'Author' });
  await author.fill('Reviewer');
  expect((await author.boundingBox()).width).toBeGreaterThanOrEqual(80);
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(320);
  const opener = tools(page);
  await expect(opener).toHaveText('Tools');
  await expectTouchTarget(opener);
  await expectTouchTarget(button(page, 'Document'));
  await expectTouchTarget(page.getByRole('button', { name: /^Threads\b/ }));
  await expect(button(page, 'Search')).toBeHidden();
  await opener.press('Enter');
  await page.keyboard.press('Tab');
  const search = button(page, 'Search');
  await expect(search).toBeFocused();
  await expect(search).toHaveText('Search');
  await expect(tooltip(page)).toBeHidden();
  await page.keyboard.press('Escape');
  await expect(search).toBeHidden();
  await expect(opener).toBeFocused();

  await page.keyboard.press('Space');
  await page.keyboard.press('Tab');
  await page.keyboard.press('Enter');
  await expect(dialogFor(page, 'Search')).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(dialogFor(page, 'Search')).toBeHidden();
  await expect(search).toBeHidden();
  await expect(opener).toBeFocused();
});

test('reach Review activity through overflowing compact Tools by pointer and keyboard', async ({ page, session }) => {
  await page.setViewportSize({ width: 320, height: 480 });
  await session.open(source);
  const opener = tools(page);
  const menu = page.locator('#review-tools .bar-popover');
  const dock = page.getByRole('navigation', { name: 'Review panes' });
  const activity = button(menu, 'Review activity');
  const dialog = dialogFor(page, 'Review activity');

  async function availableActivity() {
    const box = await activity.boundingBox();
    expect(box.y + box.height).toBeLessThanOrEqual((await dock.boundingBox()).y);
    const x = box.x + box.width / 2, y = box.y + box.height / 2;
    expect(await activity.evaluate((el, { x, y }) => el.contains(document.elementFromPoint(x, y)), { x, y })).toBe(true);
    return { x, y };
  }

  await opener.click();
  await expect(button(menu, 'Presence')).toBeVisible();
  const box = await menu.boundingBox();
  await page.mouse.move(box.x + box.width / 2, box.y + 24);
  await page.mouse.wheel(0, 600);
  await expect.poll(() => menu.evaluate(el => el.scrollTop)).toBeGreaterThan(0);
  await expect.poll(() => menu.evaluate(el => Math.abs(el.scrollHeight - el.clientHeight - el.scrollTop))).toBeLessThan(1);
  const { x, y } = await availableActivity();
  await page.mouse.click(x, y);
  await expect(dialog).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(opener).toBeFocused();

  await page.keyboard.press('Enter');
  for (const control of await menu.getByRole('button').all()) {
    await page.keyboard.press('Tab');
    await expect(control).toBeFocused();
  }
  await expect(activity).toBeFocused();
  await availableActivity();
  await page.keyboard.press('Enter');
  await expect(dialog).toBeVisible();
});

test('keep Tools and Threads clickable with compact Name help open', async ({ page, session }) => {
  await page.setViewportSize({ width: 320, height: 700 });
  await session.open(source);
  const help = page.getByText('This is a display name, not a sign-in.', { exact: false });
  await page.getByText('Name help', { exact: true }).click();
  await expect(help).toBeVisible();
  await tools(page).click();
  await expect(button(page, 'Search')).toBeVisible();
  await page.getByRole('button', { name: /^Threads\b/ }).click();
  await expect(page.locator('#threads')).toBeFocused();
  await expect(help).toBeVisible();
});

test('click the Comparison pass summary while nonsticky Tools is open', { tag: '@journey' }, async ({ page, session }) => {
  await page.setViewportSize({ width: 320, height: 450 });
  await session.open(`${source}\n\n${'Another paragraph.\n\n'.repeat(20)}`);
  const opener = tools(page);
  const search = button(page, 'Search');
  const comparison = page.locator('#round');
  const summary = comparison.locator('summary').first();

  await opener.click();
  await expect(search).toBeVisible();
  await summary.click();
  await expect(comparison).toHaveAttribute('open', '');
  await expect(search).toBeHidden();

  await opener.press('Enter');
  await page.keyboard.press('Tab');
  await expect(search).toBeFocused();
  await page.locator('.brand').click();
  await expect(search).toBeHidden();
  await expect(opener).toBeFocused();
});

for (const kind of ['review', 'presentation']) {
  const height = kind === 'review' ? 240 : 480;
  test(`scroll short ${kind} Tools with Name help open at 320 × ${height}`, { tag: '@journey' }, async ({ page, session, presentation }) => {
    await page.setViewportSize({ width: 320, height });
    const document = `${source}\n\n${'Another paragraph.\n\n'.repeat(20)}`;
    const name = 'Reviewer with a long display name';
    if (kind === 'presentation') {
      await join(page, await presentation.present(document, { author: 'Presenter with a long display name' }), name);
    } else {
      await session.open(document);
      await page.getByRole('textbox', { name: 'Author' }).fill(name);
    }
    await page.getByText('Name help', { exact: true }).click();
    const opener = tools(page);
    const dock = page.getByRole('navigation', { name: 'Review panes' });
    const menu = page.locator('#review-tools .bar-popover');
    const activity = button(menu, 'Review activity');
    const dialog = dialogFor(page, 'Review activity');

    async function pointAboveDock(control) {
      const box = await control.boundingBox();
      const { y: dockTop } = await dock.boundingBox();
      if (!box || box.y < 0 || box.y + box.height > dockTop) return null;
      const point = { x: box.x + box.width / 2, y: box.y + box.height / 2 };
      const hit = await control.evaluate((el, { x, y }) => el.contains(document.elementFromPoint(x, y)), point);
      return hit ? point : null;
    }

    await opener.press('Enter');
    for (const control of await menu.getByRole('button').all()) {
      await page.keyboard.press('Tab');
      await expect(control).toBeFocused();
      await expect.poll(() => pointAboveDock(control)).not.toBeNull();
    }
    await page.keyboard.press('Escape');
    await expect(opener).toBeFocused();
    await expect.poll(() => pointAboveDock(opener)).not.toBeNull();

    await opener.click();
    const box = await activity.boundingBox();
    const { y: dockTop } = await dock.boundingBox();
    const before = await page.evaluate(() => scrollY);
    const start = await pointAboveDock(button(menu, 'Search'));
    expect(start).not.toBeNull();
    await page.mouse.move(start.x, start.y);
    await page.mouse.wheel(0, Math.max(box.y + box.height - dockTop + 8, 64));
    await expect.poll(() => page.evaluate(() => scrollY)).toBeGreaterThan(before);
    await expect.poll(() => pointAboveDock(activity)).not.toBeNull();
    const { x, y } = await pointAboveDock(activity);
    await page.mouse.click(x, y);
    await expect(dialog).toBeVisible();
    await page.keyboard.press('Escape');
    await expect(opener).toBeFocused();
    await expect.poll(() => pointAboveDock(opener)).not.toBeNull();
  });
}

test('return compact finder shortcuts and Hide threads to visible Tools', async ({ page, session }) => {
  await page.setViewportSize({ width: 320, height: 700 });
  await session.open(source);
  const opener = tools(page);
  for (const [key, name] of [['/', 'Search'], ['o', 'Outline']]) {
    await expect(page.locator('body')).toBeFocused();
    await page.keyboard.press(key);
    await expect(dialogFor(page, name)).toBeVisible();
    await page.keyboard.press('Escape');
    await expect(opener).toBeFocused();
    await opener.blur();
  }

  const rail = page.locator('#threads');
  await page.getByRole('button', { name: /^Threads\b/ }).press('Enter');
  await expect(rail).toBeFocused();
  await page.keyboard.press('Control+k');
  const commands = dialogFor(page, 'Commands');
  await button(commands, 'Hide threads').press('Enter');
  await expect(rail).toBeHidden();
  await expect(opener).toBeFocused();
});

test('return from dialogs when their openers move into or out of Tools', async ({ page, session }) => {
  await page.setViewportSize({ width: 1280, height: 800 });
  await session.open(source);
  for (const name of ['Settings', 'Search', 'Commands']) {
    const control = button(page, name);
    const dialog = dialogFor(page, name);
    await control.press('Enter');
    await expect(dialog).toBeVisible();
    await page.setViewportSize({ width: 320, height: 700 });
    await button(dialog, 'Close').press('Enter');
    await expect(dialog).toBeHidden();
    await expect(control).toBeHidden();
    await expect(tools(page)).toBeFocused();

    await tools(page).press('Enter');
    await control.press('Enter');
    await expect(dialog).toBeVisible();
    await page.setViewportSize({ width: 1280, height: 800 });
    await page.keyboard.press('Escape');
    await expect(dialog).toBeHidden();
    await expect(tools(page)).toBeHidden();
    await expect(control).toBeFocused();
  }
});

test('follow an untouched post but keep focus after a trip through Settings during refresh', async ({ page, session }) => {
  await page.setViewportSize({ width: 320, height: 700 });
  await session.open('# Recover a stalled queue\n\nKeep the **lease** short.');
  const opener = tools(page);
  const thread = page.locator('#cards .card');
  const message = page.locator('#message');

  await page.locator('#document strong').dblclick();
  await button(page, 'Comment').click();
  await message.fill('Check the lease duration');
  await button(page, 'Post comment').press('Enter');
  await expect(thread).toBeFocused();

  await button(thread, 'Reply').press('Enter');
  const reply = 'Use five seconds';
  await message.fill(reply);
  let release;
  const pending = new Promise(resolve => { release = resolve; });
  await page.route('**/api/document', async route => {
    await pending;
    await route.continue();
  }, { times: 1 });
  try {
    await button(page, 'Post reply').press('Enter');
    await expect(opener).toBeFocused();
    await opener.press('Enter');
    await button(page, 'Settings').press('Enter');
    const settings = dialogFor(page, 'Settings');
    await expect(settings).toBeVisible();
    await button(settings, 'Close').press('Enter');
    await expect(settings).toBeHidden();
    await expect(opener).toBeFocused();
    await expect(button(page, 'Settings')).toBeHidden();
  } finally {
    release();
  }
  await expect(thread).toContainText(reply);
  await expect(opener).toBeFocused();
});

test.describe('wide touch review', () => {
  test.use({ viewport: { width: 1280, height: 800 }, hasTouch: true });

  test('all utilities remain labeled, tappable and return to Tools', async ({ page, session }) => {
    await session.open(source);
    const opener = tools(page);
    await expectTouchTarget(opener);
    await expect(button(page, 'Document')).toBeHidden();
    await expect(button(page, 'Review activity')).toBeHidden();
    for (const name of ['Search', 'Outline', 'Commands', 'Settings', 'Presence', 'Review activity']) {
      await opener.tap();
      const control = button(page, name);
      await expect(control).toHaveText(name);
      await expectTouchTarget(control);
      await control.tap();
      const dialog = dialogFor(page, name);
      await expect(dialog).toBeVisible();
      await expect(tooltip(page)).toBeHidden();
      await button(dialog, name === 'Presence' ? 'Close presence' : 'Close').tap();
      await expect(dialog).toBeHidden();
      await expect(control).toBeHidden();
      await expect(opener).toBeFocused();
    }
  });
});
