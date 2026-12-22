const { expect } = require('@playwright/test');
const { writeFileSync } = require('node:fs');
const { test, openLive } = require('./open');
const { button, card } = require('./discussion');

// Locator clicks can scroll a sticky button through the root's scroll padding
// before dispatching the click, even when the control is already visible.
async function jump(control) {
  await expect(control).toBeInViewport({ ratio: 1 });
  const { x, y, width, height } = await control.boundingBox();
  await control.page().mouse.click(x + width / 2, y + height / 2);
}

test('the passage marker keeps the thread number and leaves formatted selection exact', async ({ page, session }) => {
  const { file, cli, start } = session;
  const quote = 'Café **durable queue** here.';
  writeFileSync(file, `Earlier note.\n\n${quote}\n`);
  const earlier = cli('comment', file, '--quote', 'Earlier note', '--body', 'Already settled').thread;
  cli('resolve', file, earlier.id);
  const active = cli('comment', file, '--quote', 'durable queue', '--body', 'Check this queue').thread;
  await page.setViewportSize({ width: 1240, height: 720 });
  await openLive(page, await start());

  await button(page, 'Settings').click();
  await page.getByLabel('Show resolved threads').uncheck();
  await page.keyboard.press('Escape');
  await expect(card(page, earlier.id)).toBeHidden();
  const thread = card(page, active.id);
  await thread.getByRole('link', { name: '#2', exact: true }).click();
  const marker = button(page, 'Open thread #2');
  await expect(marker).toBeInViewport();
  await marker.press('Enter');
  await expect(thread).toBeFocused();

  await page.locator('#document p').last().evaluate(paragraph => {
    const runs = paragraph.querySelectorAll('[data-start]');
    const last = runs[runs.length - 1].firstChild;
    const range = document.createRange();
    range.setStart(runs[0].firstChild, 0);
    range.setEnd(last, last.length);
    getSelection().removeAllRanges();
    getSelection().addRange(range);
  });
  await button(page, 'Comment').click();
  await page.getByRole('textbox', { name: 'Comment' }).fill('Keep the exact source');
  await button(page, 'Post comment').click();
  await expect(page.locator('#threads')).toContainText('Keep the exact source');
  expect(cli('threads', file, '--open').threads.find(thread => thread.id !== active.id).original_quote).toBe(quote);
});

test('compact Document and Threads keep reading position and the reply caret', { tag: '@journey' }, async ({ page, session }) => {
  const { file, cli, start } = session;
  writeFileSync(file, `${'Earlier context.\n\n'.repeat(24)}Review this passage.\n\n${'Later context.\n\n'.repeat(24)}`);
  const { thread } = cli('comment', file, '--quote', 'Review this passage', '--body', 'What should we change?');
  await page.setViewportSize({ width: 320, height: 700 });
  await openLive(page, await start());
  const article = page.getByRole('article', { name: 'Document' });
  await article.getByText('Review this passage.').scrollIntoViewIfNeeded();
  const scroll = () => page.evaluate(() => scrollY);
  const reading = await scroll();
  expect(reading).toBeGreaterThan(0);

  const threads = page.getByRole('button', { name: /^Threads\b/ });
  await jump(threads);
  await button(card(page, thread.id), 'Reply').click();
  const reply = page.getByRole('textbox', { name: 'Reply' });
  await reply.fill('An unsent reply');
  await reply.press('Home');
  await reply.press('ArrowRight');
  await jump(button(page, 'Document'));
  await expect(article).toBeFocused();
  await expect.poll(async () => Math.abs(await scroll() - reading)).toBeLessThan(2);
  await jump(threads);
  await expect(reply).toBeFocused();
  await page.keyboard.type('!');
  await expect(reply).toHaveValue('A!n unsent reply');
});

test('compact keyboard traversal skips to Threads without losing the reading position or draft', { tag: '@journey' }, async ({ page, session }) => {
  const { file, cli, start } = session;
  writeFileSync(file, `Earlier note.\n\n${'Context.\n\n'.repeat(24)}Review this passage.\n\n${'Context.\n\n'.repeat(12)}Current checkpoint.\n\n${'Context.\n\n'.repeat(24)}`);
  cli('comment', file, '--quote', 'Earlier note', '--body', 'Another discussion');
  const { thread } = cli('comment', file, '--quote', 'Review this passage', '--body', 'What should we change?');
  await page.setViewportSize({ width: 320, height: 700 });
  await openLive(page, await start());

  const article = page.getByRole('article', { name: 'Document' });
  const note = card(page, thread.id);
  await note.getByRole('link', { name: '#2', exact: true }).click();
  await expect(article).toBeFocused();
  const checkpoint = article.getByText('Current checkpoint.', { exact: true });
  await checkpoint.scrollIntoViewIfNeeded();
  const scroll = () => page.evaluate(() => scrollY);
  const reading = await scroll();
  const comparison = page.getByText(/^Comparison pass ·/);
  await expect(comparison).not.toBeInViewport();

  const skip = page.getByRole('button', { name: 'Skip to Threads', exact: true });
  const canHitSkip = () => skip.evaluate(control => {
    const { x, y, width, height } = control.getBoundingClientRect();
    return control.contains(document.elementFromPoint(x + width / 2, y + height / 2));
  });
  expect(await canHitSkip()).toBe(false);
  await page.keyboard.press('Shift+Tab');
  await expect(skip).toBeFocused();
  await expect(skip).toBeInViewport({ ratio: 1 });
  expect(await canHitSkip()).toBe(true);
  expect(await scroll()).toBe(reading);
  await page.keyboard.press('Tab');
  await expect(article).toBeFocused();
  expect(await canHitSkip()).toBe(false);

  await page.keyboard.press('Shift+Tab');
  await expect(skip).toBeFocused();
  await page.keyboard.press('Enter');
  await expect(note).toBeFocused();
  await expect(note).toHaveAttribute('aria-current', 'true');
  await button(note, 'Reply').press('Enter');
  const reply = page.getByRole('textbox', { name: 'Reply' });
  await reply.fill('An unsent reply');
  await reply.press('Home');
  await reply.press('ArrowRight');

  async function returnToDocument() {
    await page.keyboard.press('Tab');
    await page.keyboard.press('Control+k');
    await button(page.locator('#palette'), 'Document').press('Enter');
    await expect(article).toBeFocused();
    await expect(checkpoint).toBeInViewport();
    await expect.poll(async () => Math.abs(await scroll() - reading)).toBeLessThan(2);
  }

  await returnToDocument();
  await page.keyboard.press('Shift+Tab');
  await expect(skip).toBeFocused();
  await page.keyboard.press('Space');
  await expect(reply).toBeFocused();
  await expect(note).toHaveAttribute('aria-current', 'true');
  await page.keyboard.type('!');
  await expect(reply).toHaveValue('A!n unsent reply');

  await returnToDocument();
  await page.keyboard.press('Shift+Tab');
  await expect(skip).toBeFocused();
  await page.keyboard.press('Shift+Tab');
  await expect(comparison).toBeFocused();
  await expect(comparison).toBeInViewport();
  expect(await canHitSkip()).toBe(false);

  await page.setViewportSize({ width: 1240, height: 700 });
  await expect(skip).toHaveCount(0);
});

test('compact Document returns to the same checkpoint after reflow while drafting', { tag: '@journey' }, async ({ page, session }) => {
  const { file, cli, start } = session;
  const prose = 'Each checkpoint records the conditions for the next stage of review. Read the surrounding notes before continuing.';
  writeFileSync(file, Array.from({ length: 40 }, (_, i) => `## Checkpoint ${i + 1}\n\n${prose}\n\n`).join(''));
  const { thread } = cli('comment', file, '--quote', 'Checkpoint 21', '--body', 'What should we change?');
  await page.setViewportSize({ width: 320, height: 700 });
  await openLive(page, await start());

  const article = page.getByRole('article', { name: 'Document' });
  const note = card(page, thread.id);
  await note.getByRole('link', { name: '#1', exact: true }).click();
  const checkpoint = article.getByRole('heading', { name: 'Checkpoint 25', exact: true });
  const checkpointOffset = (move = false) => checkpoint.evaluate((heading, move) => {
    const offset = heading.getBoundingClientRect().top - document.querySelector('.bar').getBoundingClientRect().bottom;
    if (move) window.scrollBy(0, offset - 24);
    return offset;
  }, move);
  await checkpointOffset(true);
  await expect.poll(async () => Math.abs(await checkpointOffset() - 24)).toBeLessThan(2);

  const threads = page.getByRole('button', { name: /^Threads\b/ });
  await jump(threads);
  await button(note, 'Reply').click();
  const reply = page.getByRole('textbox', { name: 'Reply' });
  await reply.fill('An unsent reply');
  await reply.press('Home');
  await reply.press('ArrowRight');

  for (const width of [768, 320]) {
    await page.setViewportSize({ width, height: 700 });
    await jump(button(page, 'Document'));
    await expect(article).toBeFocused();
    await expect(checkpoint).toBeInViewport({ ratio: 1 });
    await expect.poll(async () => Math.abs(await checkpointOffset() - 24)).toBeLessThan(2);

    await jump(threads);
    await expect(reply).toBeFocused();
  }
  await page.keyboard.type('!');
  await expect(reply).toHaveValue('A!n unsent reply');

  await page.setViewportSize({ width: 1240, height: 700 });
  await expect(button(page, 'Document')).toBeHidden();
  const palette = page.locator('#palette');
  const commands = button(page, 'Commands');
  await commands.press('Enter');
  await button(palette, 'Document').press('Enter');
  await expect(article).toBeFocused();
  await expect(checkpoint).toBeInViewport({ ratio: 1 });
  // WebKit can shift the restored offset by a few pixels on desktop reflow.
  // Allow sub-line drift here while still requiring the same fully visible heading.
  await expect.poll(async () => Math.abs(await checkpointOffset() - 24)).toBeLessThan(6);

  await commands.press('Enter');
  await button(palette, 'Resume writing').press('Enter');
  await expect(reply).toBeFocused();
  await page.keyboard.type('?');
  await expect(reply).toHaveValue('A!?n unsent reply');
});
