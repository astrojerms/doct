const { expect } = require('@playwright/test');
const { readFileSync, writeFileSync } = require('node:fs');
const { test, painted } = require('./open');
const { button, card, message, confirm } = require('./discussion');

test('choose overlapping marks and collapse the margin while a peer replies', { tag: '@journey' }, async ({ page, session }) => {
  const { file, cli, start } = session;
  await page.setViewportSize({ width: 1440, height: 1000 });
  writeFileSync(file, `${'Earlier notes.\n\n'.repeat(4)}Use a **shared queue today**.\n\n${'Later notes.\n\n'.repeat(20)}`);
  const notes = ['shared queue', 'queue'].map(quote => {
    const { thread } = cli('comment', file, '--quote', quote, '--body', `Question about ${quote}`);
    cli('reply', file, thread.id, '--body', 'Discuss the tradeoffs before committing. '.repeat(4));
    return thread;
  });
  const [first, second] = notes.map(thread => card(page, thread.id));
  await page.goto(await start());
  const passage = page.locator('#document strong');
  const chooser = page.getByRole('dialog', { name: 'Overlapping highlights' });
  await passage.click();
  await expect(chooser.getByRole('button', { name: /^#1\b/ })).toBeFocused();
  await page.keyboard.press('Escape');
  await expect(page.locator('#document')).toBeFocused();
  for (const [i, note] of [first, second].entries()) {
    await passage.click();
    await chooser.getByRole('button', { name: new RegExp(`^#${i + 1}\\b`) }).click();
    await expect(note).toHaveAttribute('aria-current', 'true');
    expect(await painted(page, 'active')).toEqual([notes[i].original_quote]);
    // Both cards fit individually below the passage. Each can line up with
    // it on activation without being covered by the sticky heading or its peer.
    await expect.poll(() => page.evaluate(() => {
      const rect = selector => document.querySelector(selector).getBoundingClientRect();
      const active = rect('.card[aria-current=true]');
      const [a, b] = [...document.querySelectorAll('#cards .card')].map(el => el.getBoundingClientRect());
      return active.top >= rect('.rail-heading').bottom - 1 && a.bottom <= b.top &&
        Math.abs(active.top - rect('#document strong').top) < 32;
    })).toBe(true);
  }
  await button(second, 'Reply').click();
  const draft = page.getByRole('textbox', { name: 'Reply' });
  await draft.fill('My answer');
  await button(second, 'Collapse thread').press('Enter');
  const expand = button(second, 'Expand thread');
  await expect(expand).toBeFocused();
  await expect(expand).toHaveAttribute('aria-expanded', 'false');
  await expect(second.locator('.message-body').first()).toBeHidden();
  await expect(draft).toHaveValue('My answer');
  await button(page, 'Hide threads').press('Enter');
  const show = button(page, 'Show threads');
  await expect(show).toHaveAttribute('aria-expanded', 'false');
  await expect(show).toBeFocused();
  await expect(page.locator('#threads')).toBeHidden();
  cli('reply', file, notes[1].id, '--body', 'One more idea', '--author', 'Jo');
  await expect(second).toContainText('One more idea');
  await expect(show).toBeFocused();
  await page.keyboard.press('Enter');
  await expect(second).toHaveAttribute('aria-current', 'true');
  await expect(draft).toBeFocused();
  await expect(page.locator('#composer blockquote')).toHaveText('queue');
  await page.keyboard.press('End');
  await page.keyboard.type(' after review');
  await expand.press('Enter');
  await expect(button(second, 'Collapse thread')).toHaveAttribute('aria-expanded', 'true');
  await expect(second.getByText('One more idea')).toBeVisible();
  await draft.focus();
  cli('reply', file, notes[0].id, '--body', 'Other discussion changed');
  await expect(first).toContainText('Other discussion changed');
  await expect(draft).toBeFocused();
  await expect(second).toHaveAttribute('aria-current', 'true');
  await button(page, 'Post reply').click();
  await expect(second).toContainText('My answer after review');
  await expect(first).not.toContainText('My answer');
  await confirm(page, second, 'Remove highlight');
  await expect(second).toContainText('Highlight removed');
  expect(await painted(page)).toEqual(['shared queue']);
  await passage.click();
  await expect(first).toHaveAttribute('aria-current', 'true');
  await expect(chooser).toBeHidden();
  await second.getByRole('link').click();
  await expect(second).toHaveAttribute('aria-current', 'true');
  expect(await painted(page, 'active')).toEqual([]);
});

test('keep keyboard focus visible across live card reordering without pulling a reader back', { tag: '@journey' }, async ({ page, session }) => {
  const { file, cli, start } = session;
  writeFileSync(file, `Before.\n\n${'Context.\n\n'.repeat(32)}Target.\n\n${'After.\n\n'.repeat(24)}`);
  const { thread } = cli('comment', file, '--quote', 'Target', '--body', 'Check this');
  const url = await start();
  await page.goto(url);
  const note = card(page, thread.id);
  const toggle = button(note, 'Collapse thread');
  await expect(toggle).toBeVisible();
  await page.keyboard.press('j');
  await expect(note).toBeFocused();
  await page.keyboard.press('Tab');
  // Some platforms skip links in the tab order.
  if (await note.getByRole('link').evaluate(link => link.matches(':focus'))) await page.keyboard.press('Tab');
  await expect(toggle).toBeFocused();
  await expect(toggle).toBeInViewport({ ratio: 1 });
  const position = await page.evaluate(() => scrollY);
  expect(position).toBeGreaterThan(0);

  const earlier = cli('comment', url, '--quote', 'Before', '--body', 'A long discussion. '.repeat(160)).thread;
  await expect(card(page, earlier.id)).toBeVisible();
  await expect(toggle).toBeFocused();
  await expect(toggle).toBeInViewport({ ratio: 1 });
  expect(await toggle.evaluate(el => el.getBoundingClientRect().top >=
    document.querySelector('.rail-heading').getBoundingClientRect().bottom)).toBe(true);
  expect(await page.evaluate(() => scrollY)).toBe(position);

  // A reader can leave focus on the button while scrolling back in the margin.
  await toggle.hover();
  await page.mouse.wheel(0, -900);
  await expect(toggle).not.toBeInViewport();
  cli('reply', url, thread.id, '--body', 'Peer reply');
  await expect(note).toContainText('Peer reply');
  await expect(toggle).toBeFocused();
  await expect(toggle).not.toBeInViewport();
});

test.describe('phone-sized touch review', () => {
  test.use({ viewport: { width: 360, height: 720 }, hasTouch: true });

  test('reach the latest message, cancel, reply and return to the passage', { tag: '@journey' }, async ({ page, session }) => {
    const { file, cli, start } = session;
    writeFileSync(file, `Use a **queue**.\n\n${'More background.\n\n'.repeat(30)}`);
    const { thread } = cli('comment', file, '--quote', 'queue', '--body', `One long identifier: ${'x'.repeat(160)}`);
    cli('reply', file, thread.id, '--body', 'This is a long review. '.repeat(80));
    const tail = cli('reply', file, thread.id, '--body', 'Check the last update.').thread.messages.at(-1);
    await page.goto(await start());
    const note = card(page, thread.id);
    const passage = page.locator('#document strong');
    await passage.tap();
    await expect(note).toHaveAttribute('aria-current', 'true');
    const latest = message(note, tail.id).getByText(tail.body, { exact: true });
    await latest.scrollIntoViewIfNeeded();
    await expect(latest).toBeInViewport({ ratio: 1 });
    const reply = button(note, 'Reply');
    await reply.tap();
    const draft = page.getByRole('textbox', { name: 'Reply' });
    await expect(draft).toBeInViewport();
    await expect(page.locator('#composer blockquote')).toHaveText('queue');
    await draft.fill('Not yet');
    await button(page, 'Cancel').tap();
    await expect(draft).toBeHidden();
    await reply.tap();
    await expect(draft).toHaveValue('');
    await draft.fill('Ready now');
    await page.setViewportSize({ width: 320, height: 568 });
    const post = button(page, 'Post reply');
    await post.tap({ trial: true });
    await expect(post).toBeInViewport({ ratio: 1 });
    for (const selector of ['html', '#threads', '#composer']) {
      expect(await page.locator(selector).evaluate(el => el.scrollWidth - el.clientWidth), selector).toBeLessThanOrEqual(1);
    }
    await post.tap();
    await expect(note).toContainText('Ready now');
    expect(cli('thread', file, thread.id).thread.messages.slice(3)).toMatchObject([{ body: 'Ready now' }]);
    await button(page, 'Document').tap();
    await expect(passage).toBeInViewport({ ratio: 1 });
    await page.getByRole('button', { name: /^Threads\b/ }).tap();
    await expect(page.locator('.rail-heading')).toBeInViewport();
  });
});

// Compute WCAG text contrast from the actual foreground and painted surface,
// rather than testing color tokens independently of the elements using them.
async function checkContrast(page) {
  for (const selector of ['#document p', '#connection', '#commands', '.card .status', '.card time', '.message-body p', '.card .reply']) {
    const sample = page.locator(selector).first();
    await expect(sample).toBeVisible();
    const ratio = await sample.evaluate(el => {
      const luminance = color => {
        const [r, g, b] = color.match(/[\d.]+/g).map(c => {
          const s = Number(c) / 255;
          return s <= 0.04045 ? s / 12.92 : ((s + 0.055) / 1.055) ** 2.4;
        });
        return 0.2126 * r + 0.7152 * g + 0.0722 * b;
      };
      const text = luminance(getComputedStyle(el).color);
      while (getComputedStyle(el).backgroundColor === 'rgba(0, 0, 0, 0)') el = el.parentElement;
      const surface = luminance(getComputedStyle(el).backgroundColor);
      return (Math.max(text, surface) + 0.05) / (Math.min(text, surface) + 0.05);
    });
    expect(ratio, selector).toBeGreaterThanOrEqual(4.5);
  }
}

test('apply readable profile settings across reviews without relaxing confirmations', { tag: '@journey' }, async ({ page, browser, session }) => {
  const { file, cli, start, stop } = session;
  const prepare = path => {
    writeFileSync(path, 'Use one queue per worker.');
    const open = cli('comment', path, '--quote', 'queue', '--body', 'Which queue?').thread;
    const closed = cli('comment', path, '--quote', 'worker', '--body', 'Which worker?').thread;
    cli('resolve', path, closed.id);
    return { open, closed };
  };
  prepare(file);
  const url = await start();
  await page.setViewportSize({ width: 1600, height: 960 });
  await page.emulateMedia({ colorScheme: 'light' });
  await page.goto(url);
  const article = page.locator('#document');
  const ink = () => article.evaluate(el => getComputedStyle(el).color);
  const size = () => article.evaluate(el => parseFloat(getComputedStyle(el).fontSize));
  const width = async () => (await article.boundingBox()).width;
  await checkContrast(page);
  const light = await ink();
  const medium = await size();
  await page.emulateMedia({ colorScheme: 'dark' });
  await expect.poll(ink).not.toBe(light);
  const dark = await ink();
  await checkContrast(page);
  const settings = page.getByRole('dialog', { name: 'Settings' });
  const theme = settings.getByLabel('Theme');
  const show = settings.getByLabel('Show resolved threads');
  const prompt = settings.getByLabel('Confirm status changes');
  const readingWidth = settings.getByLabel('Reading width');
  await button(page, 'Settings').click();
  await theme.selectOption('light');
  await expect.poll(ink).toBe(light);
  await theme.selectOption('dark');
  await settings.getByLabel('Text size').selectOption('large');
  await readingWidth.selectOption('wide');
  const wide = await width();
  await readingWidth.selectOption('narrow');
  await expect.poll(width).toBeLessThan(wide);
  await show.uncheck();
  await prompt.check();
  await settings.getByLabel('Single-key shortcuts').uncheck();
  await page.keyboard.press('Escape');
  await page.goto('about:blank');
  await stop();
  const other = test.info().outputPath('next.md');
  const { open, closed } = prepare(other);
  const before = readFileSync(`${other}.doct.json`, 'utf8');
  await page.emulateMedia({ colorScheme: 'light' });
  await page.goto(await start(new URL(url).host, other));
  const note = card(page, open.id);
  const resolved = card(page, closed.id);
  await expect(note).toBeVisible();
  await expect(resolved).toBeHidden();
  expect(await ink()).toBe(dark);
  expect(await size()).toBeGreaterThan(medium);
  expect(await width()).toBeLessThan(wide);
  const guest = await browser.newPage({ colorScheme: 'light' });
  try {
    await guest.goto(url);
    await expect(card(guest, closed.id)).toBeVisible();
    await button(guest, 'Settings').click();
    await expect(guest.getByLabel('Theme')).toHaveValue('system');
    await expect(guest.getByLabel('Confirm status changes')).not.toBeChecked();
  } finally {
    await guest.close();
  }
  await note.getByRole('link').click();
  await page.keyboard.press('/');
  await expect(page.getByRole('dialog')).toBeHidden();
  await page.keyboard.press('Control+k');
  await expect(page.getByLabel('Find a command')).toBeFocused();
  await page.keyboard.type('resolve');
  await page.keyboard.press('Enter');
  const dialog = page.getByRole('dialog');
  await expect(dialog).toHaveAccessibleName(/resolve/i);
  await expect(dialog).toContainText(open.id);
  await page.keyboard.press('Escape');
  await button(page, 'Settings').click();
  await show.check();
  await prompt.uncheck();
  await page.keyboard.press('Escape');
  await expect(button(resolved, 'Reopen')).toBeVisible();
  for (const [action, id] of [['Delete comment', open.messages[0].id], ['Delete thread', open.id], ['Remove highlight', open.id]]) {
    await button(note, action).click();
    await expect(dialog).toContainText(id);
    await expect(button(dialog, 'Cancel')).toBeFocused();
    await page.keyboard.press('Escape');
    await expect(dialog).toBeHidden();
  }
  expect(readFileSync(`${other}.doct.json`, 'utf8')).toBe(before);
  await button(note, 'Resolve').click();
  await expect(button(note, 'Reopen')).toBeVisible();
  expect(cli('thread', other, open.id).thread.status).toBe('resolved');
});
