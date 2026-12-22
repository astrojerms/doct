const { expect } = require('@playwright/test');
const { createHash } = require('node:crypto');
const { button, expand, useTool } = require('./discussion');
const { test, join, inspect, preview, items, message, submit } = require('./present');

// Do not record the displayed recovery code or the input used to restore it.
test.use({ trace: 'off', screenshot: 'off', video: 'off' });

test('restore a protected equation comment and deliver the exact typed selection', { tag: '@journey' }, async ({ page, presentation }) => {
  const quote = 'y+1';
  const body = 'Why add one?';
  const source = ['# Café', '', '<!-- id: expressions -->', '~~~math', 'x^2', quote, '~~~', ''].join('\r\n');
  const start = Buffer.byteLength(source.slice(0, source.indexOf(quote)));
  const end = start + Buffer.byteLength(quote);
  const target = {
    kind: 'equation',
    artifact: { kind: 'code', key: 'id:expressions' },
    element: `sha256:${createHash('sha256').update(quote).digest('hex')}`,
  };
  const ready = await presentation.present(source);
  const saved = () => expect(page.locator('#recovery-status')).toHaveText('Saved locally');
  await join(page, ready);
  await inspect(page);
  await expand(preview(page), 'Local recovery');
  await button(preview(page), 'Protect draft').press('Enter');
  await saved();
  const code = await page.locator('#recovery-code').textContent();
  expect(Boolean(code)).toBe(true);
  await page.keyboard.press('Escape');
  await expect(preview(page)).toBeHidden();

  await useTool(page, 'Artifacts');
  await page.locator('#artifact-list button[data-kind="equation"]').filter({ hasText: `Equation: ${quote}` }).press('Enter');
  await expect(message(page)).toBeFocused();
  await message(page).fill(body);
  await button(page, 'Queue comment').press('Enter');
  await inspect(page);
  await saved();

  page.once('dialog', dialog => dialog.accept());
  await page.reload();
  await expect(page.locator('#connection')).toHaveText('Live');
  await page.getByRole('textbox', { name: 'Reviewer', exact: true }).fill('Jo');
  await inspect(page);
  await expect(items(page)).toHaveCount(0);
  await expand(preview(page), 'Local recovery');
  // Locator.fill includes the input value in its error log.
  await page.locator('#recovery-input').evaluate((input, secret) => { input.value = secret; }, code);
  await button(preview(page), 'Restore draft').press('Enter');
  await expect(items(page)).toHaveCount(1);
  await expect(items(page)).toContainText(body);
  await expect(items(page).locator('blockquote')).toHaveText(quote);
  await expect(items(page).locator('.review-target')).toContainText('code id:expressions · equation');

  const receipt = await submit(page);
  const { events } = presentation.cli('feedback', ready.review_id);
  expect(events).toMatchObject([{ submission_id: receipt.submission_id, comments: [
    { thread_id: receipt.thread_ids[0], quote, start, end, body, stale: false },
  ] }]);
  expect(events[0].comments[0].target).toEqual(target);
});
