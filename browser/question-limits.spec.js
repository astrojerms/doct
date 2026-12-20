const { expect } = require('@playwright/test');
const { writeFileSync } = require('node:fs');
const { test, inspect, items, join, preview, queue, submit } = require('./present');
const { button, expand } = require('./discussion');

const source = `Review **storage**.

~~~doct-question
version: 1
id: why
kind: clarify
prompt: Why wait?
~~~

~~~doct-question
version: 1
id: size
kind: parameter
prompt: What size?
type: text
~~~`;
const press = (root, name) => button(root, name).press('Enter');
const value = page => page.locator('#answer-value');
const reason = page => page.locator('#answer-explanation');
const close = page => press(page, 'Close questions');

// Use a real protected draft so reaching the limit doesn't require 99 identical UI visits.
async function almostFull(page, presentation) {
  await join(page, await presentation.present(source));
  const code = await page.evaluate(async () => {
    const { protect } = await import('/recovery.js');
    const { document_id, instance, revision, presentation } = await (await fetch('/api/document')).json();
    const { review_id, submission_key } = presentation;
    const items = Array.from({ length: 99 }, (_, i) => ({ revision, stale: false, start: 0, quote: 'Review', body: `Comment ${i}` }));
    const { code, vault } = await protect({ review_id, document_id, author: 'Jo' }, {
      instance, submission_key, revision, items, note: '', noteStale: false, composition: null, editing: null, pending: null,
    }, new AbortController().signal);
    vault.close();
    return code;
  });
  await inspect(page);
  await expand(preview(page), 'Local recovery');
  await page.locator('#recovery-input').fill(code);
  await press(preview(page), 'Restore draft');
  await expect(items(page)).toHaveCount(99);
  await press(preview(page), 'Close');
  await press(page, 'Question · Why wait?');
  await value(page).fill('Check the backup');
}

test('a full review blocks only new answers, not revisions, cancellation or removal', async ({ page, presentation }) => {
  await almostFull(page, presentation);
  await press(page, 'Queue answer');
  await expect(page.locator('#question-prompt')).toHaveText('What size?');
  await expect(page.locator('#answer-editor')).toBeHidden();
  await expect(page.locator('#private-choice')).toHaveText(/100.*Preview review/);
  await close(page);
  await press(page, 'Question · What size?');
  await expect(page.locator('#answer-editor')).toBeHidden();
  await expect(page.locator('#private-choice')).toBeVisible();
  await press(page, 'Previous question');
  await expect(value(page)).toHaveValue('Check the backup');
  await value(page).fill('Cancelled');
  await press(page, 'Cancel answer');
  await expect(value(page)).toHaveValue('Check the backup');
  await close(page);
  await inspect(page);
  await press(items(page).last(), 'Edit answer');
  await expect(value(page)).toHaveValue('Check the backup');
  await value(page).fill('Verify the restore');
  await press(page, 'Queue answer');
  await close(page);
  await inspect(page);
  await expect(items(page)).toHaveCount(100);
  await expect(items(page).last()).toContainText('Verify the restore');
  await press(items(page).last(), 'Remove');
  await press(preview(page), 'Close');
  await press(page, 'Question · What size?');
  await expect(value(page)).toBeEditable();
  await expect(value(page)).toHaveValue('');
});

test('a comment can take the last slot during an edit; free it without losing work, but never during an uncertain send',
  async ({ page, presentation }) => {
    await almostFull(page, presentation);
    await reason(page).fill('Restore rehearsal');
    await close(page);
    await queue(page, page.locator('#document strong'), 'Final slot');
    await inspect(page);
    await expect(items(page)).toHaveCount(100);
    await press(preview(page), 'Resume answer');
    await expect(button(page, 'Queue answer')).toBeDisabled();
    await expect(page.locator('#answer-status')).toContainText(/100.*Preview review/);
    await close(page);
    await inspect(page);
    await press(items(page).last(), 'Remove');
    await expect(button(preview(page), 'Send review')).toBeDisabled();
    await press(preview(page), 'Resume answer');
    await expect(value(page)).toHaveValue('Check the backup');
    await expect(reason(page)).toHaveValue('Restore rehearsal');
    await press(page, 'Queue answer');
    await close(page);
    await inspect(page);
    await page.route('**/api/review', route => route.abort(), { times: 1 });
    await press(preview(page), 'Send review');
    await expect(button(preview(page), 'Retry submission')).toBeEnabled();
    await expect(button(preview(page), 'Remove')).toHaveCount(0);
    await expect(button(preview(page), 'Edit answer')).toBeHidden();
    await press(preview(page), 'Close');
    await press(page, 'Question · Why wait?');
    await expect(page.locator('#answer-editor')).toBeHidden();
    await press(page, 'Next question');
    await expect(page.locator('#question-prompt')).toHaveText('What size?');
    await expect(page.locator('#answer-editor')).toBeHidden();
  });

for (const finish of [true, false]) {
  test(`keep long text and explanation selectable by keyboard after ${finish ? 'another reviewer finishes' : 'question removal'}`,
    async ({ page, context, presentation }) => {
      const review = await presentation.present(source);
      await join(page, review);
      await press(page, finish ? 'Question · Why wait?' : 'Question · What size?');
      await expect(value(page)).toBeEditable();
      const text = 'é'.repeat(finish ? 2048 : 512);
      const explanation = 'Long explanation\n'.repeat(128);
      await reason(page).fill(explanation);
      await value(page).fill(text);
      if (finish) {
        const peer = await context.newPage();
        await join(peer, review, 'Rae');
        await press(peer, 'Finish review');
        await submit(peer, true);
      } else writeFileSync(review.path, 'Question removed.');
      await expect(page.locator('#answer-status')).toContainText(finish ? 'Closed' : 'Stale');
      await expect(button(page, 'Queue answer')).toBeDisabled();
      await page.setViewportSize({ width: 320, height: 500 });
      await expect(value(page)).toBeFocused();
      for (const [field, original] of [[value(page), text], [reason(page), explanation]]) {
        await expect(field).toBeFocused();
        await expect(field).not.toBeEditable();
        await page.keyboard.press('Control+a');
        expect(await field.evaluate(el => el.value.slice(el.selectionStart, el.selectionEnd))).toBe(original);
        await page.keyboard.press('Control+c');
        await page.keyboard.press('Backspace');
        await expect(field).toHaveValue(original);
        await page.keyboard.press('Tab');
      }
      await expect(button(page, 'Cancel answer')).toBeFocused();
      await page.keyboard.press('Shift+Tab');
      await page.keyboard.press('Shift+Tab');
      await expect(value(page)).toBeFocused();
      await close(page);
      await inspect(page);
      await expect(button(preview(page), 'Send review')).toBeDisabled();
      await press(preview(page), 'Resume answer');
      await expect(value(page)).toHaveValue(text);
      await expect(reason(page)).toHaveValue(explanation);
      if (!finish) {
        writeFileSync(review.path, source);
        await press(page, 'Inspect question');
        await press(page, 'Reselect question');
        await expect(value(page)).toBeEditable();
        await expect(reason(page)).toBeEditable();
        await expect(button(page, 'Queue answer')).toBeEnabled();
      }
      await press(page, 'Cancel answer');
      await close(page);
      await expect(page.locator('#unsent-count')).toHaveText('0 unsent');
    });
}
