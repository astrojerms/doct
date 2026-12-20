const { expect } = require('@playwright/test');
const { writeFileSync } = require('node:fs');
const { test, openLive } = require('./open');
const { button, card } = require('./discussion');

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

  // These controls are already visible. Locator clicks can scroll a sticky
  // button through the root's scroll padding before dispatching the click.
  async function jump(control) {
    await expect(control).toBeInViewport({ ratio: 1 });
    const { x, y, width, height } = await control.boundingBox();
    await page.mouse.click(x + width / 2, y + height / 2);
  }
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
