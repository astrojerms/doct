const { expect } = require('@playwright/test');
const { test } = require('./open');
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

test('return from a dialog to Tools when the desktop opener moves into it', async ({ page, session }) => {
  await page.setViewportSize({ width: 1280, height: 800 });
  await session.open(source);
  await button(page, 'Settings').press('Enter');
  const dialog = dialogFor(page, 'Settings');
  await expect(dialog).toBeVisible();
  await page.setViewportSize({ width: 320, height: 700 });
  await button(dialog, 'Close').press('Enter');
  await expect(dialog).toBeHidden();
  await expect(button(page, 'Settings')).toBeHidden();
  await expect(tools(page)).toBeFocused();

  await tools(page).press('Enter');
  const settings = button(page, 'Settings');
  await settings.press('Enter');
  await expect(dialog).toBeVisible();
  await page.setViewportSize({ width: 1280, height: 800 });
  await page.keyboard.press('Escape');
  await expect(dialog).toBeHidden();
  await expect(tools(page)).toBeHidden();
  await expect(settings).toBeFocused();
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
