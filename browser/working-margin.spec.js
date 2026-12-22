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

test('compact keyboard and pointer pane navigation keep reading position and the reply caret', { tag: '@journey' }, async ({ page, session }) => {
  const { file, cli, start } = session;
  writeFileSync(file, `${'Earlier context.\n\n'.repeat(24)}Review this passage.\n\n${'Later context.\n\n'.repeat(24)}`);
  const { thread } = cli('comment', file, '--quote', 'Review this passage', '--body', 'What should we change?');
  await page.setViewportSize({ width: 320, height: 700 });
  await openLive(page, await start());

  const article = page.getByRole('article', { name: 'Document' });
  const documentPane = button(page, 'Document');
  const threads = page.getByRole('button', { name: /^Threads\b/ });
  const summary = page.locator('#round > summary');
  await documentPane.focus();
  await page.keyboard.press('Shift+Tab');
  await expect(summary).toBeFocused();
  await page.keyboard.press('Enter');
  await expect(button(page, 'Mark reviewed')).toBeVisible();
  await page.keyboard.press('Enter');
  await page.keyboard.press('Tab');
  await expect(documentPane).toBeFocused();

  const note = card(page, thread.id);
  await note.getByRole('link', { name: '#1', exact: true }).click();
  await expect(article).toBeFocused();
  const scroll = () => page.evaluate(() => scrollY);
  const passage = await scroll();
  await page.mouse.move(160, 380);
  await page.mouse.wheel(0, 300);
  await expect.poll(scroll).toBeGreaterThanOrEqual(passage + 298);
  const reading = await scroll();
  const atReadingPosition = () => expect.poll(async () => Math.abs(await scroll() - reading)).toBeLessThan(2);

  async function reverseToThreads() {
    await page.keyboard.press('Shift+Tab');
    await expect(threads).toBeFocused();
    await expect(threads).toBeInViewport({ ratio: 1 });
    expect(await threads.evaluate(control => {
      const { x, y, width, height } = control.getBoundingClientRect();
      return control.matches(':focus-visible') && control.contains(document.elementFromPoint(x + width / 2, y + height / 2));
    })).toBe(true);
    await atReadingPosition();
  }

  await reverseToThreads();
  await page.keyboard.press('Enter');
  await page.keyboard.press('Control+k');
  await button(page.locator('#palette'), 'Document').press('Enter');
  await expect(article).toBeFocused();
  await atReadingPosition();

  await jump(threads);
  await button(note, 'Reply').click();
  const reply = page.getByRole('textbox', { name: 'Reply' });
  await reply.fill('An unsent reply');
  await reply.press('Home');
  await reply.press('ArrowRight');

  await jump(documentPane);
  await expect(article).toBeFocused();
  await atReadingPosition();
  await reverseToThreads();
  await page.keyboard.press('Tab');
  await expect(article).toBeFocused();
  await reverseToThreads();
  await page.keyboard.press('Space');
  await expect(reply).toBeFocused();
  await page.keyboard.type('!');
  await expect(reply).toHaveValue('A!n unsent reply');

  await jump(documentPane);
  await atReadingPosition();
  await jump(threads);
  await expect(reply).toBeFocused();
  await page.keyboard.type('?');
  await expect(reply).toHaveValue('A!?n unsent reply');
});

test('a peer reply does not scroll to a focused control behind the compact dock', async ({ page, session }) => {
  const { file, cli, start } = session;
  writeFileSync(file, 'Earlier note.\n\nLater note.\n\nFinal note.');
  const earlier = cli('comment', file, '--quote', 'Earlier note', '--body', 'Earlier discussion. '.repeat(30)).thread;
  const later = cli('comment', file, '--quote', 'Later note', '--body', 'Later discussion.').thread;
  cli('comment', file, '--quote', 'Final note', '--body', 'Final discussion.');
  await page.setViewportSize({ width: 320, height: 568 });
  await openLive(page, await start());

  const reply = button(card(page, later.id), 'Reply');
  await reply.focus();
  const dock = page.getByRole('navigation', { name: 'Review panes' });
  const dockTop = (await dock.boundingBox()).y;
  const scroll = () => page.evaluate(() => scrollY);
  // Scroll away from focus until the control is still inside the window, but
  // is entirely behind the dock. The reader is looking at an earlier note.
  const before = await reply.evaluate((control, dockTop) => {
    window.scrollBy(0, control.getBoundingClientRect().top - dockTop - 2);
    return scrollY;
  }, dockTop);
  await expect(reply).toBeFocused();
  const { y, height } = await reply.boundingBox();
  expect(y).toBeGreaterThanOrEqual(dockTop);
  expect(y + height).toBeLessThan(568);

  cli('reply', file, earlier.id, '--author', 'Peer', '--body', 'Fresh feedback. '.repeat(30));
  await expect(card(page, earlier.id)).toContainText('Fresh feedback.');
  await expect(reply).toBeFocused();
  expect(Math.abs(await scroll() - before)).toBeLessThan(2);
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
