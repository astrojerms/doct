const { expect } = require('@playwright/test');
const { createHash } = require('node:crypto');
const { readFileSync, writeFileSync } = require('node:fs');
const { test, inspect, items, join, note, coverNote, preview, queue, queueReply, submit } = require('./present');
const { button, card, change, message, openActivity, useTool } = require('./discussion');
const { checkContrast, painted } = require('./open');

const question = (id, kind, ...fields) => ['~~~doct-question', 'version: 1', `id: ${id}`, `kind: ${kind}`,
  'prompt: Choose a policy', ...fields, '~~~  '].join('\r\n');
const options = ['option: a Worker', 'option: b Worker', `option: c ${'c'.repeat(240)}`];
const rank = question('order', 'rank', ...options, 'recommend: b, c, a');
const ready = question('ready', 'approve', 'recommend: yes');
const choose = question('keep', 'single', 'option: one Previous label', 'option: two Other');
const first = 'Café: **workers** need a policy.';
const editor = page => page.locator('#answer-editor');
const explanation = page => page.locator('#answer-explanation');
const field = page => page.locator('#answer-value');
const row = (page, id) => page.locator(`#question-list [data-question-id="${id}"]`);
const send = page => button(preview(page), 'Send review');
const activate = (page, label) => button(page, label).press('Enter');
const close = page => activate(page, 'Close questions');

// A post-submission refresh may still be reading the listener at teardown.
test.afterEach(async ({ page }) => {
  await page.unrouteAll({ behavior: 'wait' });
});

async function open(page, id) {
  await useTool(page, 'Questions');
  await row(page, id).press('Enter');
}

async function begin(page, id) {
  await open(page, id);
  await expect(page.locator('#answer-prompt')).toBeFocused();
}

async function accept(page) {
  await activate(page, 'Queue answer');
  await expect(page.locator('#answer-error')).toBeEmpty();
  await expect(page.locator('#explanation-error')).toBeEmpty();
  await close(page);
}

test('browsing, automatic advancement and queued revisits never create an unfinished edit', { tag: '@journey' },
  async ({ page, presentation }) => {
    const { present, cli } = presentation;
    const checks = question('checks', 'checklist', 'option: done Done', 'recommend: done');
    const review = await present([ready, checks, choose].join('\n\n'));
    await join(page, review);
    const current = id => expect(row(page, id)).toHaveAttribute('aria-current', 'true');
    const prompt = page.locator('#answer-prompt');
    await begin(page, 'ready');
    await page.keyboard.press('Tab');
    await expect(page.locator('#answer-info summary')).toBeFocused();
    await page.keyboard.press('Tab');
    await expect(editor(page).getByRole('radio').first()).toBeFocused();
    await expect(editor(page).getByRole('radio', { checked: true })).toHaveCount(0);
    await activate(page, 'Next question');
    await expect(editor(page).getByRole('checkbox')).not.toBeChecked();
    await activate(page, 'Previous question');
    await current('ready');
    await close(page);
    await expect(button(page, 'Finish review')).toBeEnabled();
    await page.locator('.question-link[data-question-id="ready"]').press('Enter');
    await expect(prompt).toBeFocused();
    await activate(page, 'Queue answer');
    await current('ready');
    await expect(page.locator('#answer-error')).not.toBeEmpty();
    await editor(page).getByRole('radio', { name: 'No' }).press('Space');
    await explanation(page).fill('Not now');
    await activate(page, 'Queue answer');
    await current('checks');
    await expect(row(page, 'ready')).toContainText('Queued privately');
    await expect(row(page, 'ready')).not.toContainText('Unanswered');
    await expect(row(page, 'checks')).toContainText('Unanswered');
    await expect(prompt).toBeFocused();
    await expect(explanation(page)).toHaveValue('');
    await expect(editor(page).getByRole('checkbox')).not.toBeChecked();
    await close(page);
    await inspect(page);
    await expect(items(page)).toHaveCount(1);
    await expect(send(page)).toBeEnabled();
    await expect(button(preview(page), 'Resume answer')).toBeHidden();
    await button(preview(page), 'Close').press('Enter');
    await begin(page, 'ready');
    await expect(editor(page).getByRole('radio', { name: 'No' })).toBeChecked();
    await explanation(page).fill('Replace me');
    await expect(page.locator('#private-choice')).toContainText('Changes not queued');
    await activate(page, 'Cancel answer');
    await current('ready');
    await expect(explanation(page)).toHaveValue('Not now');
    await activate(page, 'Next question');
    await activate(page, 'Queue answer');
    await current('keep');
    await expect(prompt).toBeFocused();
    await editor(page).getByRole('radio').last().press('Space');
    await activate(page, 'Queue answer');
    await current('keep');
    await expect(page.locator('#private-choice')).toContainText('Last question');
    await expect(button(page, 'Next question')).toBeDisabled();
    await close(page);
    await inspect(page);
    expect(cli('feedback', review.review_id).events).toEqual([]);
    await submit(page);
    expect(cli('feedback', review.review_id).events[0].comments).toMatchObject([
      { answer: { question_id: 'ready', value: false }, body: 'Not now' },
      { answer: { question_id: 'checks', value: [] } },
      { answer: { question_id: 'keep', value: 'two' } },
    ]);
  });

test('the prompt stays in view when queueing the final answer or advancing to a queued question', { tag: '@journey' },
  async ({ page, presentation }) => {
    const questions = ['first', 'last'].map(id => question(id, 'checklist', 'option: done Done'));
    await page.setViewportSize({ width: 320, height: 256 });
    await join(page, await presentation.present(questions.join('\n\n')));
    await begin(page, 'last');
    await editor(page).getByRole('checkbox').press('Space');
    const prompt = page.locator('#answer-prompt');
    async function queueToLast() {
      await activate(page, 'Queue answer');
      await expect(row(page, 'last')).toHaveAttribute('aria-current', 'true');
      await expect(editor(page).getByRole('checkbox')).toBeChecked();
      await expect(prompt).toBeFocused();
      await expect(prompt).toBeInViewport({ ratio: 1 });
    }
    await queueToLast();
    await expect(row(page, 'last')).toContainText('Queued privately');
    await activate(page, 'Previous question');
    await queueToLast();
    await expect(row(page, 'first')).toContainText('Queued privately');
  });

test('double-clicking a question row cannot queue the checklist that replaces it', { tag: '@journey' },
  async ({ page, presentation }) => {
    const questions = Array.from({ length: 16 }, (_, i) => question(`check-${i}`, 'checklist', 'option: done Done'));
    const review = await presentation.present(questions.join('\n\n'));
    await page.setViewportSize({ width: 1440, height: 1200 });
    await join(page, review);
    await begin(page, 'check-0');
    const box = await button(page, 'Queue answer').boundingBox();

    // Start over in the list. Pick a row overlapping the future button,
    // allowing for the gaps between rows and different platform fonts.
    await join(page, review);
    await activate(page, 'Questions');
    const { id, x, y } = await page.locator('#question-list button').evaluateAll((rows, box) => {
      const x = Math.floor(box.x + box.width / 2);
      for (const row of rows) {
        const { top, bottom } = row.getBoundingClientRect();
        const start = Math.max(top, box.y), end = Math.min(bottom, box.y + box.height);
        if (end - start > 8) return { id: row.dataset.questionId, x, y: Math.floor((start + end) / 2) };
      }
    }, box);
    await page.mouse.dblclick(x, y);
    await expect(row(page, id)).toContainText('Unanswered');
    await expect(row(page, id)).toHaveAttribute('aria-current', 'true');
    await expect(page.locator('#answer-prompt')).toBeFocused();
    await page.mouse.click(x, y);
    await expect(row(page, id)).toContainText('Queued privately');
    await close(page);
    await inspect(page);
    await expect(items(page)).toHaveCount(1);
    await expect(send(page)).toBeEnabled();
  });

async function doubleClickOverChoice(page, action) {
  await action.evaluate(el => el.scrollIntoView({ block: 'center' }));
  const { x, y, width, height } = await action.boundingBox();
  const point = [Math.floor(x + width / 2), Math.floor(y + height / 2)];
  await page.mouse.dblclick(...point);
  await expect(page.locator('#answer-prompt')).toBeFocused();
  const label = await page.evaluate(([x, y]) => document.elementFromPoint(x, y).closest('label')?.textContent, point);
  expect(label).toMatch(/^Check \d+ \(item-\d+\)$/);
  return { point, label };
}

test('double-clicking a source or preview action cannot change the checklist behind it', { tag: '@journey' },
  async ({ page, presentation }) => {
    const options = Array.from({ length: 30 }, (_, i) => `option: item-${i} Check ${i}`);
    const review = await presentation.present(question('checks', 'checklist', ...options) + '\n\nContext.\n'.repeat(40));
    await page.setViewportSize({ width: 780, height: 1050 });
    await join(page, review);
    const checked = editor(page).getByRole('checkbox', { checked: true });
    const { point, label } = await doubleClickOverChoice(page, page.locator('.question-link'));
    await expect(checked).toHaveCount(0);
    await page.mouse.click(...point);
    await expect(checked).toHaveAccessibleName(label);
    await accept(page);
    await inspect(page);
    await items(page).locator('.selection-details summary').press('Enter');
    await doubleClickOverChoice(page, button(preview(page), 'Edit answer'));
    await expect(checked).toHaveAccessibleName(label);
    await close(page);
    await inspect(page);
    await expect(send(page)).toBeEnabled();
  });

test('one double-click browses only one question in either direction', async ({ page, presentation }) => {
  const questions = ['first', 'second', 'third', 'last'].map(id => question(id, 'checklist', 'option: done Done'));
  await page.setViewportSize({ width: 1440, height: 1200 });
  await join(page, await presentation.present(questions.join('\n\n')));
  await begin(page, 'second');
  await button(page, 'Next question').dblclick();
  await expect(row(page, 'third')).toHaveAttribute('aria-current', 'true');
  await button(page, 'Previous question').dblclick();
  await expect(row(page, 'second')).toHaveAttribute('aria-current', 'true');
  await expect(page.locator('#answer-prompt')).toBeFocused();
});

for (const kind of ['checklist', 'rank']) {
  test(`double-clicking Queue answer leaves the next ${kind} unanswered`, { tag: '@journey' },
    async ({ page, presentation }) => {
      const { present, cli } = presentation;
      const questions = ['first', 'second'].map(id => question(id, kind, 'option: a One', 'option: b Two'));
      const review = await present(questions.join('\n\n'));
      await page.setViewportSize({ width: 1440, height: 1200 });
      await join(page, review);
      await begin(page, 'first');
      if (kind === 'checklist') await editor(page).getByRole('checkbox').first().check();
      else await activate(page, 'Move a down');
      const queueAnswer = button(page, 'Queue answer');
      await queueAnswer.dblclick();
      await expect(row(page, 'second')).toHaveAttribute('aria-current', 'true');
      expect(await row(page, 'second').textContent()).toContain('Unanswered');
      await expect(page.locator('#answer-prompt')).toBeFocused();
      await close(page);
      await inspect(page);
      await expect(items(page)).toHaveCount(1);
      await expect(send(page)).toBeEnabled();
      await button(preview(page), 'Close').press('Enter');

      // A fresh click still accepts a reviewed empty checklist or the initial order.
      await begin(page, 'second');
      await queueAnswer.click();
      await close(page);
      await inspect(page);
      await submit(page);
      expect(cli('feedback', review.review_id).events[0].comments.map(item => item.answer)).toMatchObject([
        { question_id: 'first', value: kind === 'checklist' ? ['a'] : ['b', 'a'] },
        { question_id: 'second', value: kind === 'checklist' ? [] : ['a', 'b'] },
      ]);
    });
}

async function queuePoint(page) {
  const { x, y, width, height } = await button(page, 'Queue answer').boundingBox();
  return [Math.floor(x + width / 2), Math.floor(y + height / 2)];
}

test('double-clicking Queue answer over a newly exposed choice leaves the next answer untouched', { tag: '@journey' },
  async ({ page, presentation }) => {
    const short = question('first', 'checklist', 'option: done Done');
    const options = Array.from({ length: 24 }, (_, i) => `option: item-${i} Check ${i}`);
    const tall = question('second', 'checklist', ...options);
    const review = await presentation.present([short, tall].join('\n\n'));
    await page.setViewportSize({ width: 1440, height: 1200 });
    await join(page, review);
    await begin(page, 'first');
    const { point, label } = await doubleClickOverChoice(page, button(page, 'Queue answer'));
    await expect(row(page, 'second')).toHaveAttribute('aria-current', 'true');
    const checked = editor(page).getByRole('checkbox', { checked: true });
    await expect(checked).toHaveCount(0);
    await close(page);
    await inspect(page);
    await expect(items(page)).toHaveCount(1);
    await expect(send(page)).toBeEnabled();
    await button(preview(page), 'Close').press('Enter');

    await begin(page, 'second');
    await page.mouse.click(...point);
    await expect(checked).toHaveAccessibleName(label);
    await button(page, 'Queue answer').click();
    await close(page);
    await inspect(page);
    await submit(page);
    expect(presentation.cli('feedback', review.review_id).events[0].comments.map(item => item.answer)).toMatchObject([
      { question_id: 'first', value: [] },
      { question_id: 'second', value: [label.match(/item-\d+/)[0]] },
    ]);
  });

test('a press on Queue answer cannot accept a ranking replaced before release', { tag: '@journey' },
  async ({ page, presentation }) => {
    const options = ['option: a One', 'option: b Two'];
    const review = await presentation.present(question('order', 'rank', ...options));
    await page.setViewportSize({ width: 1440, height: 1200 });
    await join(page, review);
    await begin(page, 'order');
    const point = await queuePoint(page);
    const reversed = question('order', 'rank', ...options.reverse());
    for (const source of [reversed, `${reversed}\n`]) {
      await page.mouse.move(...point);
      await page.mouse.down();
      writeFileSync(review.path, source);
      const revision = createHash('sha256').update(source).digest('hex');
      await expect(page.locator('#answer-info .review-target')).toContainText(revision);
      await expect(editor(page).getByRole('listitem').first()).toContainText('Two (b)');
      expect(await queuePoint(page)).toEqual(point);
      await page.mouse.up();
      await expect(row(page, 'order')).toContainText('Unanswered');
    }
    await page.mouse.click(...point);
    await expect(row(page, 'order')).toContainText('Queued privately');
    await close(page);
    await inspect(page);
    await submit(page);
    expect(presentation.cli('feedback', review.review_id).events[0].comments[0].answer).toMatchObject({
      question_id: 'order', value: ['b', 'a'],
    });
  });

test.describe('keyboard and touch activation', () => {
  test.use({ hasTouch: true });

  test('Space held through a prompt change does not queue it, but a fresh tap does', async ({ page, presentation }) => {
    const source = question('checks', 'checklist', 'option: a Previous');
    const review = await presentation.present(source);
    await join(page, review);
    await begin(page, 'checks');
    const queueAnswer = button(page, 'Queue answer');
    await queueAnswer.focus();
    await page.keyboard.down('Space');
    writeFileSync(review.path, source.replace('Previous', 'Replacement'));
    await expect(editor(page).getByRole('checkbox')).toHaveAccessibleName('Replacement (a)');
    await page.keyboard.up('Space');
    await expect(row(page, 'checks')).toContainText('Unanswered');
    await queueAnswer.tap();
    await expect(row(page, 'checks')).toContainText('Queued privately');
  });
});

test('holding Enter cannot queue the next checklist even if Queue answer regains focus', async ({ page, presentation }) => {
  const questions = ['first', 'second'].map(id => question(id, 'checklist', 'option: done Done'));
  await join(page, await presentation.present(questions.join('\n\n')));
  await begin(page, 'first');
  const queueAnswer = button(page, 'Queue answer');
  await queueAnswer.focus();
  await page.keyboard.down('Enter');
  await expect(page.locator('#answer-prompt')).toBeFocused();
  await expect(row(page, 'first')).toContainText('Queued privately');
  await queueAnswer.focus();
  await page.keyboard.down('Enter');
  await page.keyboard.up('Enter');
  expect(await row(page, 'second').textContent()).toContain('Unanswered');
  await page.keyboard.press('Space');
  await expect(row(page, 'second')).toContainText('Queued privately');
});

test('visiting another source while typing preserves one private answer without displaying it on another question',
  async ({ page, presentation }) => {
    const review = await presentation.present([ready, choose].join('\n\n'));
    await join(page, review);
    await begin(page, 'ready');
    await explanation(page).fill('Still deciding');
    await activate(page, 'Next question');
    await expect(editor(page)).toBeHidden();
    await expect(page.locator('#question-info')).toContainText('Previous label');
    await activate(page, 'Visit source');
    await expect(page.locator('#document pre').last()).toBeFocused();
    await page.locator('.question-link[data-question-id="keep"]').press('Enter');
    await expect(editor(page)).toBeHidden();
    await activate(page, 'Resume answer');
    await expect(row(page, 'ready')).toHaveAttribute('aria-current', 'true');
    await expect(explanation(page)).toHaveValue('Still deciding');
    await activate(page, 'Cancel answer');
    await expect(row(page, 'ready')).toHaveAttribute('aria-current', 'true');
    await close(page);
    await expect(button(page, 'Finish review')).toBeEnabled();
  });

test('navigate repeated prompts to the second actual fence and keep its rank, focus and selection through refresh and resize', { tag: '@journey' },
  async ({ page, presentation }) => {
    const { cli, present } = presentation;
    const source = [first, '## Policy', ready, 'Between policies.\r\n\r\n'.repeat(30), '## Policy', rank].join('\r\n\r\n');
    const review = await present(source);
    const { id } = cli('comment', review.path, '--quote', 'workers', '--body', 'How many?').thread;
    await page.setViewportSize({ width: 320, height: 640 });
    await join(page, review);
    const opener = await useTool(page, 'Settings');
    await page.locator('#theme').selectOption('dark');
    await page.keyboard.press('Escape');
    await expect(opener).toBeFocused();
    await useTool(page, 'Commands');
    await page.locator('#command-query').fill('questions');
    await page.keyboard.press('Enter');
    await expect(row(page, 'ready')).toBeFocused();
    await page.keyboard.press('Enter');
    await activate(page, 'Next question');
    await expect(page.locator('#answer-info')).toContainText('order');
    await expect(page.locator('#answer-info')).toContainText('Recommendation: 1. Worker (b)');
    await activate(page, 'Visit source');
    const second = page.locator('#document pre').last();
    await expect(second).toBeFocused();
    await expect(second).toBeInViewport();
    expect((await painted(page, 'match')).join('')).toContain('id: order');
    await page.keyboard.press('Tab');
    await expect(button(page, 'Question · Choose a policy (order)')).toBeFocused();
    await page.keyboard.press('Enter');
    await expect(editor(page).getByRole('listitem').first()).toContainText('Worker (a)');
    await activate(page, 'Move a down');
    await activate(page, 'Move c up');
    await expect(button(page, 'Move c up')).toBeFocused();
    await checkContrast(page, ['#answer-prompt', '#answer-privacy', '#answer-info .review-label']);
    const text = 'My PRIVATE answer\n/?[]jk';
    await explanation(page).focus();
    await page.keyboard.type(text);
    await page.keyboard.press('Shift+ArrowLeft');
    const response = page.waitForResponse(r => r.url().endsWith('/api/document') && !!r.request().headers()['doct-article']);
    const reply = cli('reply', review.path, id, '--body', 'Two workers').thread.messages.at(-1);
    const snapshot = await (await response).json();
    expect(snapshot.html).toBeFalsy();
    await expect(message(page, reply.id)).toContainText('Two workers');
    for (const width of [320, 1440, 390]) {
      await page.setViewportSize({ width, height: 700 });
      await expect(explanation(page)).toBeFocused();
      expect(await explanation(page).evaluate(el => [el.selectionStart, el.selectionEnd])).toEqual([text.length - 1, text.length]);
      for (const selector of ['html', '#question-dialog', '#answer-fields']) {
        expect(await page.locator(selector).evaluate(el => el.scrollWidth - el.clientWidth), selector).toBeLessThanOrEqual(1);
      }
    }
    await page.keyboard.press('Escape');
    await expect(page.locator('#unsent-count')).toContainText('0 unsent');
    await expect(button(page, 'Finish review')).toBeDisabled();
    await inspect(page);
    await expect(send(page)).toBeDisabled();
    await activate(page, 'Resume answer');
    await expect(explanation(page)).toHaveValue(text);
    await accept(page);
    await inspect(page);
    await expect(items(page).locator('.answer-result')).toContainText(/1\. Worker \(b\).*2\. c.*3\. Worker \(a\)/s);
    await expect(items(page)).toHaveAttribute('data-start', String(Buffer.byteLength(source.slice(0, source.indexOf(rank)))));
    await activate(page, 'Edit answer');
    await activate(page, 'Move a up');
    await explanation(page).fill('cancel me');
    await activate(page, 'Cancel answer');
    await close(page);
    await inspect(page);
    await expect(items(page).locator('.review-body')).toHaveText(text);
    await submit(page);
    expect(cli('feedback', review.review_id).events[0].comments[0]).toMatchObject({ quote: rank, body: text,
      answer: { question_id: 'order', value: ['b', 'c', 'a'] } });
  });

test('correct noncanonical values and blank explanations without losing private text or changing mixed order',
  async ({ page, presentation }) => {
    const { cli, present } = presentation;
    const source = [first, question('retry', 'parameter', 'type: integer', 'min: -2', 'max: 2'),
      question('name', 'parameter', 'type: text'), question('checks', 'multiple', ...options), ready].join('\r\n\r\n');
    const review = await present(source);
    const { id } = cli('comment', review.path, '--quote', 'policy.', '--body', 'Why?').thread;
    await join(page, review);
    await queue(page, page.locator('#document strong'), 'First comment');
    await begin(page, 'retry');
    for (const invalid of ['', '-0', '01', '+1', '1.0', '1e0', '3', '1\n0']) {
      await field(page).fill(invalid);
      await activate(page, 'Queue answer');
      await expect(field(page)).toBeFocused();
      await expect(field(page)).toHaveValue(invalid);
      await expect(page.locator('#answer-error')).toContainText('integer');
    }
    await field(page).fill('0');
    await explanation(page).fill('\u0085\u00a0');
    await activate(page, 'Queue answer');
    await expect(explanation(page)).toBeFocused();
    await expect(page.locator('#explanation-error')).toContainText('nonblank');
    await explanation(page).fill('Keep the first value.');
    await accept(page);
    await queueReply(page, id, 'Second thought');
    await begin(page, 'checks');
    await activate(page, 'Queue answer');
    await expect(page.locator('#answer-error')).toContainText('one or more');
    const boxes = editor(page).getByRole('checkbox');
    await boxes.last().press('Space');
    await boxes.first().press('Space');
    await accept(page);
    await begin(page, 'name');
    for (const invalid of ['x ', 'é'.repeat(513), 'try\nagain', 'abc\u202e']) {
      await field(page).fill(invalid);
      await activate(page, 'Queue answer');
      await expect(field(page)).toHaveValue(invalid);
      await expect(page.locator('#answer-error')).toContainText('1,024');
    }
    const value = '`@' + 'é'.repeat(511);
    await field(page).fill(value);
    await accept(page);
    await begin(page, 'ready');
    await expect(editor(page).getByRole('radio', { checked: true })).toHaveCount(0);
    await editor(page).getByRole('radio', { name: 'Yes' }).press('Space');
    await accept(page);
    await inspect(page);
    await button(items(page).last(), 'Remove').press('Enter');
    await coverNote(page, 'Check the numbers.');
    await button(items(page).nth(1), 'Edit answer').press('Enter');
    await expect(field(page)).toHaveValue('0');
    await explanation(page).fill('');
    await accept(page);
    await inspect(page);
    const summary = 'Answer to `name` (parameter): `"\\u0060\\u0040' + 'é'.repeat(511) + '"`';
    await expect(items(page).locator('.review-body')).toHaveText(['First comment', 'Answer to `retry` (parameter): `0`',
      'Second thought', 'Answer to `checks` (multiple): `["a","c"]`', summary]);
    await expect(note(page)).toHaveValue('Check the numbers.');
    await submit(page);
    const [event] = cli('feedback', review.review_id).events;
    expect(event).toMatchObject({ note: 'Check the numbers.', comments: [{ body: 'First comment' }, { answer: { value: 0 } },
      { answer: { value: ['a', 'c'] } }, { answer: { value }, body: summary }], replies: [{ index: 2, thread_id: id }] });
    expect(readFileSync(review.path, 'utf8')).toBe(source);
  });

test('reselecting a moved question updates the reviewed bytes and revision without restarting an answer', { tag: '@journey' },
  async ({ page, presentation }) => {
    const { present, cli } = presentation;
    let source = `${first}\r\n\r\n${rank}`;
    const review = await present(source);
    await join(page, review);
    await begin(page, 'order');
    const info = page.locator('#answer-info details');
    const summary = info.locator('summary');
    const choices = editor(page).getByRole('listitem');
    const reason = explanation(page);
    const body = 'Revise the ordering.';
    let revision = review.revision;
    let start = Buffer.from(source).indexOf(rank);
    async function reviewed() {
      await expect(info.locator('pre')).toBeVisible();
      await expect(summary).toHaveText('Reviewed source');
      await expect(info.locator('.review-target')).toHaveText(`Revision ${revision} · UTF-8 bytes ${start}–${start + Buffer.byteLength(rank)}`);
      expect(await info.locator('pre').textContent()).toBe(rank);
    }

    for (const queued of [false, true]) {
      if (queued) await button(items(page), 'Edit answer').press('Enter');
      await summary.press('Enter');
      await reviewed();
      await activate(page, queued ? 'Move a down' : 'Move c up');
      const order = queued ? ['c', 'a', 'b'] : ['a', 'c', 'b'];
      const text = queued ? body : 'Keep this ordering.';
      await reason.fill(text);
      await reason.press('Shift+ArrowLeft');
      source = `Préface\r\n\r\n${source}`;
      writeFileSync(review.path, source);
      await expect(page.locator('#answer-status')).toContainText('Stale');
      await expect(reason).toBeFocused();
      await expect(button(page, 'Queue answer')).toBeDisabled();
      await activate(page, 'Inspect question');
      // Inspection alone cannot adopt the new coordinates.
      await reviewed();
      revision = 'sha256:' + createHash('sha256').update(source).digest('hex');
      start = Buffer.from(source).indexOf(rank);
      await expect(page.locator('#inspection-text')).toContainText(
        `Current revision ${revision} · UTF-8 bytes ${start}–${start + Buffer.byteLength(rank)}`);
      await activate(page, 'Reselect question');
      async function checkEditor() {
        await expect(page.locator('#answer-prompt')).toBeFocused();
        await reviewed();
        await expect(reason).toHaveValue(text);
        expect(await reason.evaluate(el => [el.selectionStart, el.selectionEnd])).toEqual([text.length - 1, text.length]);
        expect(await choices.evaluateAll(rows => rows.map(row => row.dataset.optionId))).toEqual(order);
        await expect(button(page, 'Queue answer')).toBeEnabled();
      }
      await checkEditor();
      await close(page);
      await inspect(page);
      await expect(send(page)).toBeDisabled();
      await activate(page, 'Resume answer');
      await checkEditor();
      await accept(page);
      await inspect(page);
      await expect(items(page)).toHaveCount(1);
      await expect(items(page)).toHaveAttribute('data-start', String(start));
      await expect(page.locator('#review-revision')).toHaveText(revision);
    }
    const receipt = await submit(page);
    expect(receipt.revision).toBe(revision);
    expect(cli('feedback', review.review_id).events).toMatchObject([{ revision, comments: [{
      thread_id: receipt.thread_ids[0], body, start, end: start + Buffer.byteLength(rank), quote: rank, stale: false,
      answer: { question_id: 'order', kind: 'rank', value: ['c', 'a', 'b'] },
    }] }]);
  });

test('a replacement prompt never inherits a queued approval or offers to send a stale batch',
  async ({ page, presentation }) => {
    const source = [choose, ready].join('\n\n');
    const review = await presentation.present(source);
    await join(page, review);
    await begin(page, 'keep');
    await editor(page).getByRole('radio').first().press('Space');
    await activate(page, 'Queue answer');
    await editor(page).getByRole('radio', { name: 'Yes' }).press('Space');
    await activate(page, 'Queue answer');
    const status = page.locator('#private-choice');
    await expect(status).toContainText('Open Preview review to send');

    writeFileSync(review.path, source.replace(ready, ready.replace('Choose a policy', 'Skip backups?')));
    await expect(page.locator('#question-prompt')).toHaveText('Skip backups?');
    await expect(editor(page)).toBeHidden();
    for (const id of ['ready', 'keep']) {
      await expect(row(page, id)).toContainText('Unanswered');
      await expect(row(page, id)).toContainText('Stale');
      await expect(row(page, id)).not.toContainText('Queued privately');
    }
    await expect(status).toContainText(/Stale.*Choose a policy.*Yes/s);
    await activate(page, 'Edit stale answer');
    await expect(page.locator('#answer-prompt')).toHaveText('Choose a policy');
    await expect(page.locator('#answer-status')).toContainText('Stale');
    await expect(status).not.toContainText('Preview review');
    await activate(page, 'Inspect question');
    await activate(page, 'Start fresh');
    await expect(page.locator('#answer-prompt')).toHaveText('Skip backups?');
    await expect(editor(page).getByRole('radio', { checked: true })).toHaveCount(0);
    await editor(page).getByRole('radio', { name: 'No' }).press('Space');
    await activate(page, 'Queue answer');
    await expect(row(page, 'ready')).toContainText('Queued privately');
    await expect(row(page, 'ready')).not.toContainText(/Unanswered|Stale/);
    await expect(status).toContainText('Answer queued privately');
    await expect(status).not.toContainText('Preview review');
    await close(page);
    await inspect(page);
    await expect(send(page)).toBeDisabled();
    await expect(items(page).first()).toContainText('Stale');
    await expect(items(page).last()).toContainText(/Skip backups\?.*No/s);
  });

test('renew stale targets individually, restart changed choices and refuse ambiguous or unverified evidence',
  async ({ page, presentation }) => {
    const { present, cli } = presentation;
    const source = [first, ready, choose, rank].join('\n\n');
    const review = await present(source);
    const posts = [];
    page.on('request', req => { if (req.method() === 'POST') posts.push(req.url()); });
    await join(page, review);
    await begin(page, 'ready');
    await editor(page).getByRole('radio', { name: 'No' }).press('Space');
    await accept(page);
    await begin(page, 'keep');
    await editor(page).getByRole('radio').first().press('Space');
    await explanation(page).fill('Explanation about the old choice');
    await accept(page);
    await begin(page, 'order');
    await activate(page, 'Move c up');
    await explanation(page).fill('Unfinished');
    const replacement = 'Preface\n\n' + source.replace('Previous label', 'New label') + '\n\n~~~doct-question\nID: Order\n~~~';
    writeFileSync(review.path, replacement);
    await expect(page.locator('#answer-status')).toContainText('Stale');
    await expect(explanation(page)).toBeFocused();
    await expect(explanation(page)).toHaveValue('Unfinished');
    await expect(row(page, 'keep')).toContainText('Stale');
    await expect(row(page, 'ready')).toContainText('Stale');
    await expect(button(page, 'Inspect question')).toBeHidden();
    await expect(button(page, 'Queue answer')).toBeDisabled();
    await activate(page, 'Cancel answer');
    await close(page);
    await inspect(page);
    await expect(items(page).locator('.stale')).toHaveCount(2);
    await button(items(page).first(), 'Edit answer').press('Enter');
    await activate(page, 'Inspect question');
    await expect(page.locator('#question-inspection')).toContainText('id: ready');
    await activate(page, 'Reselect question');
    await expect(editor(page).getByRole('radio', { name: 'No' })).toBeChecked();
    await accept(page);
    await inspect(page);
    await expect(send(page)).toBeDisabled();
    await expect(items(page).locator('.stale')).toHaveCount(1);
    await button(preview(page), 'Close').press('Enter');
    await open(page, 'keep');
    await expect(editor(page)).toBeHidden();
    await expect(page.locator('#private-choice')).toContainText('Previous label');
    await expect(page.locator('#question-info')).toContainText('New label');
    await activate(page, 'Edit stale answer');
    await explanation(page).fill('Changing this does not renew the answer.');
    await expect(button(page, 'Queue answer')).toBeDisabled();
    await activate(page, 'Inspect question');
    await expect(page.locator('#question-inspection')).toContainText('New label');
    await activate(page, 'Start fresh');
    await expect(editor(page).getByRole('radio', { checked: true })).toHaveCount(0);
    await expect(explanation(page)).toHaveValue('');
    await editor(page).getByRole('radio').last().press('Space');
    await accept(page);
    await inspect(page);
    // Keep all bytes and bindings real but corrupt the preflight inventory.
    await page.route('**/api/document', async route => {
      const response = await route.fetch();
      const json = await response.json();
      json.questions[0].digest = json.questions[1].digest;
      await route.fulfill({ response, json });
    }, { times: 1 });
    await send(page).press('Enter');
    await expect(items(page).locator('.stale')).toHaveCount(2);
    await expect(send(page)).toBeDisabled();
    expect(posts).toEqual([]);
    expect(cli('feedback', review.review_id).cursor).toBe(0);
  });

test('current and earlier conflicting answers link to their own visible messages, independent of status, placement and edits',
  async ({ page, presentation }) => {
    const { present, cli } = presentation;
    const review = await present([ready, first, choose].join('\n\n'));
    const file = review.path;
    await join(page, review);
    await page.locator('#round > summary').press('Enter');
    await activate(page, 'Mark reviewed');
    await expect(page.locator('#round-baseline')).toContainText('available');
    const decisions = [];
    for (const name of ['Yes', 'No']) {
      await begin(page, 'ready');
      await checkContrast(page, ['#answer-prompt', '#answer-privacy', '#answer-info .review-label']);
      await editor(page).getByRole('radio', { name }).press('Space');
      await explanation(page).fill('Same reason');
      await activate(page, 'Queue answer');
      await expect(row(page, 'ready')).toContainText('Queued privately');
      if (decisions.length) await expect(row(page, 'ready')).toContainText('1 current answer');
      await close(page);
      await inspect(page);
      const { thread_ids: [thread] } = await submit(page);
      const opener = cli('thread', file, thread).thread.messages[0].id;
      decisions.push({ thread, opener });
      await expect(message(page, opener).locator('.answer-result')).toContainText(name);
    }
    const [a, b] = decisions;
    await page.locator(`#round-records [data-target="message-${a.opener}"]`).press('Enter');
    await expect(message(page, a.opener)).toBeFocused();
    const reply = cli('reply', file, a.thread, '--body', 'Follow-up').thread.messages.at(-1);
    change({ cli, file }, 'edit', a.thread, a.opener, 'A different explanation');
    cli('resolve', file, a.thread);
    await expect(card(page, a.thread)).toContainText('A different explanation');
    await expect(card(page, a.thread).locator('.status')).toHaveText('resolved');
    await open(page, 'ready');
    await expect(row(page, 'ready')).toContainText('2 current answers');
    const result = id => page.locator(`#question-results [data-thread-id="${id}"]`);
    await expect(result(a.thread)).toContainText('Yes');
    await expect(result(b.thread)).toContainText('No');
    await result(a.thread).press('Enter');
    await expect(message(page, a.opener)).toBeFocused();
    await expect(message(card(page, a.thread), reply.id)).toContainText('Follow-up');
    await openActivity(page);
    await page.locator(`#activity-items [data-target="${b.opener}"]`).press('Enter');
    await expect(message(page, b.opener)).toBeFocused();
    cli('reattach', file, b.thread, '--quote', 'workers');
    await expect(message(page, b.opener).locator('.answer-result')).toContainText('Stale');
    await open(page, 'ready');
    await expect(row(page, 'ready')).toContainText('1 current answer');
    await result(a.thread).focus();
    change({ cli, file }, 'delete-thread', b.thread);
    await expect(result(b.thread)).toHaveCount(0);
    await expect(result(a.thread)).toBeFocused();
    change({ cli, file }, 'delete', a.thread, a.opener);
    await expect(row(page, 'ready')).toContainText('Unanswered');
    await expect(page.locator('#question-results')).toBeEmpty();
    await expect(card(page, a.thread).locator('.answer-result')).toHaveCount(0);
    await expect(message(page, reply.id)).toContainText('Follow-up');
    await close(page);
    await activate(page, 'Finish review');
    await submit(page, true);
    await open(page, 'ready');
    await expect(editor(page)).toBeHidden();
  });

test('a label edit cannot transfer a decision or leave an orphan after a question is removed', async ({ page, presentation }) => {
  const { present, cli } = presentation;
  const source = [first, choose].join('\n\n');
  const review = await present(source);
  await join(page, review);
  await begin(page, 'keep');
  await editor(page).getByRole('radio').first().press('Space');
  await explanation(page).fill('My reason');
  await accept(page);
  await inspect(page);
  const { thread_ids: [thread] } = await submit(page);
  const answer = card(page, thread).locator('.answer-result');
  await expect(answer).toContainText('Current answer');
  await open(page, 'keep');
  await page.locator('#answer-info summary').press('Enter');
  const reply = cli('reply', review.path, thread, '--body', 'Still necessary?').thread.messages.at(-1);
  await expect(message(page, reply.id)).toContainText('Still necessary?');
  await expect(page.locator('#answer-info summary')).toBeFocused();
  await expect(page.locator('#answer-info pre')).toBeVisible();
  writeFileSync(review.path, source.replace('Previous label', 'Replacement'));
  await expect(row(page, 'keep')).toContainText('Unanswered');
  await expect(editor(page).getByRole('radio').first()).toHaveAccessibleName(/Replacement/);
  await expect(page.locator('#question-results')).toContainText('Previous label');
  await expect(answer).toContainText('Stale answer');
  await expect(answer).not.toContainText('Replacement');
  writeFileSync(review.path, first);
  const old = page.locator(`#earlier-answers [data-thread-id="${thread}"]`);
  await expect(old).toContainText('Previous label');
  await old.press('Enter');
  const opener = cli('thread', review.path, thread).thread.messages[0].id;
  await expect(message(page, opener)).toBeFocused();
  await expect(card(page, thread).locator('.placement')).toContainText('detached');
  writeFileSync(review.path, source);
  await expect(answer).toContainText('Current answer');
});

test('a valid fence inside an example is not an answer target even with a contradictory inventory', async ({ page, presentation }) => {
  const { present, cli } = presentation;
  const source = [first, '```text\n' + ready + '\n```', ready].join('\n\n');
  const review = await present(source);
  await page.route('**/api/document', async route => {
    const response = await route.fetch();
    const json = await response.json();
    const q = json.questions[0];
    q.start = Buffer.byteLength(source.slice(0, source.indexOf(ready)));
    q.end = q.start + Buffer.byteLength(ready);
    await route.fulfill({ response, json });
  });
  await join(page, review);
  await activate(page, 'Questions');
  await expect(page.locator('#question-status')).toContainText('could not be verified');
  await expect(page.locator('#question-list button')).toHaveCount(0);
  await expect(editor(page)).toBeHidden();
  await close(page);
  // A double-click can put both endpoints outside the emphasis markers.
  // Search selects just the source word in every engine.
  await activate(page, 'Search');
  await page.locator('#query').fill('workers');
  await page.keyboard.press('Enter');
  await activate(page, 'Comment on match');
  await page.locator('#message').fill('Ask about the prose.');
  await activate(page, 'Queue comment');
  await inspect(page);
  await submit(page);
  const [comment] = cli('feedback', review.review_id).events[0].comments;
  expect(comment.quote).toBe('workers');
  expect(comment.start).toBe(Buffer.byteLength('Café: **'));
  expect(comment).not.toHaveProperty('answer');
});

test('comparison, real text selection and initial review creation never bind a control or manufacture an answer',
  async ({ page, session }) => {
    const { file, cli } = session;
    const before = [first, choose, '```text\n' + ready + '\n```'].join('\n\n');
    await session.open(before);
    await open(page, 'keep');
    await expect(page.locator('#question-list button')).toHaveCount(1);
    await expect(editor(page)).toBeHidden();
    await close(page);
    await page.locator('#round > summary').press('Enter');
    await activate(page, 'Mark reviewed');
    await expect(page.locator('#round-baseline')).toContainText('available');
    const current = before.replace('Previous label', 'New label');
    writeFileSync(file, current);
    await expect(page.locator('#document')).toContainText('New label');
    await activate(page, 'Compare');
    await expect(page.locator('#document .question-link')).toHaveCount(1);
    await activate(page, 'Question · Choose a policy');
    await expect(page.locator('#question-detail')).not.toContainText('Previous label');
    const select = async element => element.evaluate(el => {
      const range = document.createRange();
      range.selectNodeContents(el.firstChild);
      getSelection().removeAllRanges();
      getSelection().addRange(range);
      return range.toString();
    });
    await select(page.locator('#question-info li').last());
    await expect(page.locator('#tools')).toBeHidden();
    await activate(page, 'Visit source');
    const quote = await select(page.locator('#document pre span[data-start]').filter({ hasText: 'option: two Other' }));
    await button(page, 'Comment').click();
    await page.locator('#message').fill('Not a choice');
    await activate(page, 'Full view');
    await expect(page.locator('#message')).toHaveValue('Not a choice');
    await activate(page, 'Post comment');
    await expect(page.locator('#cards')).toContainText('Not a choice');
    const [thread] = cli('threads', file).threads;
    expect(thread.anchor).toMatchObject({ quote, start: Buffer.byteLength(current.slice(0, current.indexOf(quote))) });
    expect(thread.messages[0]).not.toHaveProperty('answer');
    await open(page, 'keep');
    await expect(row(page, 'keep')).toContainText('Unanswered');
  });
