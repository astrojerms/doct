const { expect } = require('@playwright/test');
const { createHash } = require('node:crypto');
const { writeFileSync } = require('node:fs');
const { test, join, inspect, items, preview, queue, submit } = require('./present');
const { button, useTool } = require('./discussion');

const question = id => `~~~doct-question\nversion: 1\nid: ${id}\nkind: approve\nprompt: Proceed?\n~~~`;
const ready = question('ready');
const other = question('other');
const links = page => page.locator('#document .question-link');
const activate = (page, label) => button(page, label).press('Enter');

// Supply exact, internally consistent rows even for ineligible source slices.
function claimReady(snapshot) {
  const start = Buffer.from(snapshot.markdown).indexOf(ready);
  snapshot.question_scan = 'complete';
  snapshot.questions.unshift({ version: 1, id: 'ready', kind: 'approve', prompt: 'Proceed?',
    start, end: start + Buffer.byteLength(ready), quote: ready,
    digest: 'sha256:' + createHash('sha256').update(ready).digest('hex') });
}

function shiftClaim(snapshot) {
  claimReady(snapshot);
  if (!snapshot.html) return;
  const bytes = Buffer.from(snapshot.markdown);
  const start = bytes.indexOf('~~~doct-question', bytes.indexOf(ready) + ready.length);
  snapshot.html = snapshot.html.replace(`data-question-start="${start}"`,
    `data-question-start="${bytes.lastIndexOf('~~~doct-question')}"`);
}

// A conditional refresh can still be reading the listener at fixture teardown.
test.afterEach(async ({ page }) => {
  await page.unrouteAll({ behavior: 'wait' });
});

async function intercept(page, change) {
  await page.route('**/api/document', async route => {
    const response = await route.fetch();
    const json = await response.json();
    change(json);
    await route.fulfill({ response, json });
  });
}

for (const [scenario, source, change] of [
  ['an omitted second question', [ready, other], snapshot => snapshot.questions.pop()],
  ['an empty inventory hiding an eligible question', [ready], snapshot => snapshot.questions.pop()],
  ['a missing rendered block and row', [ready, other], snapshot => {
    snapshot.questions.pop();
    if (snapshot.html) snapshot.html = snapshot.html.slice(0, snapshot.html.lastIndexOf('<pre'));
  }],
  ['a malformed competing claim', [ready, other, '~~~DOCT-QUESTION\tfuture\r\ninvalid\r\n \tID \t:  Ready\tmore\r\n'], claimReady],
  ['a malformed claim shifted to an empty suffix', [ready, '~~~doct-question\nid: ready\n~~~doct-question\n~~~'], shiftClaim],
  ['an unclosed claim shifted past its ID after the artifact limit',
    [ready, '~~~\n~~~\n'.repeat(1024), '   ~~~doct-question\r\n\tID: READY\r\n   ~~~doct-question\r\ntext'], shiftClaim],
  ['a repeated malformed line mapped to the wrong occurrence', [ready, '~~~doct-question\nsame\nsame\n~~~'], snapshot => {
    const bytes = Buffer.from(snapshot.markdown);
    if (snapshot.html) snapshot.html = snapshot.html.replace(`data-start="${bytes.lastIndexOf('same')}"`,
      `data-start="${bytes.indexOf('same')}"`);
  }],
  ['a malformed block extended past its closer', [ready, '~~~doct-question\ninvalid\n~~~\n~~~'], snapshot => {
    const end = Buffer.byteLength(snapshot.markdown);
    if (snapshot.html) snapshot.html = snapshot.html.replace(`data-question-end="${end - 4}"`, `data-question-end="${end}"`);
  }],
  ['a suffix of an ordinary opener', ['~~~example' + ready, other], claimReady],
  ['a shortened opening run', ['~' + ready], claimReady],
  ['an indented code example', ['    ' + ready], claimReady],
  ['an overflow hidden behind a complete scan', [ready, '~~~doct-question\n~~~\n'.repeat(64)], claimReady],
]) {
  test(`no partial answer controls for ${scenario}`, async ({ page, presentation }) => {
    const review = await presentation.present(['Café', ...source].join('\n\n'));
    await intercept(page, change);
    await join(page, review);
    await expect(page.locator('#document')).toContainText('id: ready');
    await activate(page, 'Questions');
    await expect(page.locator('#question-status')).toContainText('could not be verified');
    await expect(page.locator('#question-list button')).toHaveCount(0);
    await expect(links(page)).toHaveCount(0);
    await expect(page.locator('#answer-editor')).toBeHidden();
  });
}

test('empty, indented and unclosed examples only exclude their own claims', async ({ page, presentation }) => {
  const source = [ready, other, '~~~doct-question\n~~~', '~~~doct-question\n\n~~~',
    '   ~~~DOCT-QUESTION extra\r\n  \r\n   Café & <tag>\r\n\tID: OTHER\r\n  ~~~~',
    '   ~~~doct-question\n  \n   \ntwo\rruns\n~~~',
    '  ~~~doct-question\n  same\n  same\n\tmore\n  ~~~doct-question'].join('\n\n');
  const review = await presentation.present(source);
  await join(page, review);
  await expect(links(page)).toHaveText(['Question · Proceed?']);
  await expect(links(page)).toHaveAttribute('data-question-id', 'ready');
  writeFileSync(review.path, [ready, '~~~doct-question'].join('\n\n'));
  await expect(page.locator('#document pre')).toHaveCount(2);
  await expect(links(page)).toHaveText(['Question · Proceed?']);
  await expect(links(page)).toHaveAttribute('data-question-id', 'ready');
});

test('only eligible, unambiguous fences survive a conditional refresh and a source edit', async ({ page, presentation }) => {
  const nested = ['````example\n' + ready + '\n````', '> ' + ready.replaceAll('\n', '\n> '),
    '- list\n\n  ' + ready.replaceAll('\n', '\n  '), 'End of list.', '    ' + ready.replaceAll('\n', '\n    ')];
  const quote = ready.replaceAll('\n', '\r\n').replace('doct-question', ' \tdoct-question\t') + '  ';
  const source = ['Café', ...nested, '   ' + quote, other, '~~~doct-question\nID: OTHER\n~~~'].join('\n\n');
  const review = await presentation.present(source);
  await join(page, review);
  await expect(links(page)).toHaveText(['Question · Proceed?']);
  await expect(links(page)).toHaveAttribute('data-question-id', 'ready');
  await activate(page, 'Question · Proceed?');
  await expect(page.locator('#answer-prompt')).toHaveText('Proceed?');
  await page.getByRole('radio', { name: 'No' }).press('Space');
  await activate(page, 'Queue answer');
  await activate(page, 'Close questions');
  const response = page.waitForResponse(r => r.url().endsWith('/api/document') && !!r.request().headers()['doct-article']);
  presentation.cli('comment', review.path, '--quote', 'Café', '--body', 'A second reader');
  expect((await (await response).json()).html).toBeFalsy();
  await expect(page.locator('#threads')).toContainText('A second reader');
  await inspect(page);
  await submit(page);
  expect(presentation.cli('feedback', review.review_id).events[0].comments[0]).toMatchObject({
    quote, start: Buffer.from(source).indexOf(quote), answer: { question_id: 'ready', value: false } });
  writeFileSync(review.path, source.replace('ID: OTHER', 'ID: READY'));
  await expect(links(page)).toHaveText(['Question · Proceed?']);
  await expect(links(page)).toHaveAttribute('data-question-id', 'other');
});

test('a partial conditional inventory invalidates the whole open list without changing source', async ({ page, presentation }) => {
  const review = await presentation.present(['Café', ready, other].join('\n\n'));
  await join(page, review);
  await expect(links(page)).toHaveText(['Question · Proceed? (ready)', 'Question · Proceed? (other)']);
  await activate(page, 'Question · Proceed? (ready)');
  await intercept(page, snapshot => {
    if (!snapshot.html) snapshot.questions.pop();
  });
  presentation.cli('comment', review.path, '--quote', 'Café', '--body', 'Another reader');
  await expect(page.locator('#threads')).toContainText('Another reader');
  await expect(page.locator('#question-status')).toContainText('could not be verified');
  await expect(page.locator('#question-list button')).toHaveCount(0);
  await expect(links(page)).toHaveCount(0);
  await expect(page.locator('#answer-editor')).toBeHidden();
});

async function sendWhileBrowsing(page, review, endpoint) {
  await page.setViewportSize({ width: 320, height: 480 });
  await join(page, review);
  await activate(page, 'Question · Proceed? (ready)');
  await page.getByRole('radio', { name: 'No' }).press('Space');
  await page.locator('#answer-explanation').fill('Not yet');
  await activate(page, 'Queue answer');
  await activate(page, 'Close questions');
  await inspect(page);
  const held = Promise.withResolvers();
  await page.route(`**/api/${endpoint}`, route => held.resolve(route), { times: 1 });
  await button(preview(page), 'Send review').press('Enter');
  const route = await held.promise;
  await button(preview(page), 'Close').press('Enter');
  await useTool(page, 'Questions');
  await expect(page.locator('#question-prompt')).toBeFocused();
  const row = page.locator('#question-list [data-question-id="ready"]');
  await expect(row).toContainText('Queued privately');
  return { route, row };
}

test('a failed preflight updates the open list even when the next snapshot is unchanged', async ({ page, presentation }) => {
  const review = await presentation.present([ready, other].join('\n\n'));
  const { route, row } = await sendWhileBrowsing(page, review, 'document');
  await page.locator('#question-info summary').press('Tab');
  await expect(row).toBeFocused();
  await expect(row).toBeInViewport();
  const response = await route.fetch();
  const snapshot = await response.json();
  const refresh = page.waitForResponse(r => r.url().endsWith('/api/document') && r.request() !== route.request());
  await route.fulfill({ response, json: { ...snapshot, question_scan: 'incomplete', questions: [] } });
  expect(await (await refresh).json()).toEqual(snapshot);
  await expect(row).toContainText('Unanswered · Stale private answer');
  await expect(row).not.toContainText('Queued privately');
  await expect(row).toBeFocused();
  await expect(row).toBeInViewport();
  await page.keyboard.press('Enter');
  await expect(page.locator('#private-choice')).toContainText('Stale');
  await activate(page, 'Close questions');
  await inspect(page);
  await expect(items(page).locator('.stale')).toBeVisible();
  await expect(button(preview(page), 'Send review')).toBeDisabled();
  await button(items(page), 'Edit answer').press('Enter');
  await expect(page.getByRole('radio', { name: 'No' })).toBeChecked();
  await expect(page.locator('#answer-explanation')).toHaveValue('Not yet');
  await expect(button(page, 'Queue answer')).toBeDisabled();
  expect(presentation.cli('feedback', review.review_id).events).toEqual([]);
});

test('a receipt clears private labels after the live answer already reached Questions', async ({ page, presentation }) => {
  const review = await presentation.present([ready, other].join('\n\n'));
  const { route, row } = await sendWhileBrowsing(page, review, 'review');
  const response = await route.fetch();
  await expect(row).toContainText('1 current answer · Queued privately');
  await route.fulfill({ response });
  await expect(page.locator('#unsent-count')).toContainText('0 unsent');
  await expect(row).toContainText('1 current answer');
  await expect(row).not.toContainText('Queued privately');
  await expect(page.locator('#answer-prompt')).toBeFocused();
  await expect(page.getByRole('radio', { checked: true })).toHaveCount(0);
  await expect(page.locator('#answer-explanation')).toHaveValue('');
});

test('an unrelated omission at preflight stops the mixed send, not ordinary comments', async ({ page, presentation }) => {
  const review = await presentation.present(['Context', ready, other].join('\n\n'));
  await join(page, review);
  await queue(page, page.locator('#document p span'), 'Discuss first');
  await activate(page, 'Question · Proceed? (ready)');
  await expect(page.locator('#answer-prompt')).toHaveText('Proceed?');
  await page.getByRole('radio', { name: 'Yes' }).press('Space');
  await activate(page, 'Queue answer');
  await activate(page, 'Close questions');
  await inspect(page);
  const posts = [];
  page.on('request', request => { if (request.method() === 'POST') posts.push(request.url()); });
  await intercept(page, snapshot => snapshot.questions.pop());
  const send = button(preview(page), 'Send review');
  await send.press('Enter');
  await expect(items(page).last().locator('.stale')).toBeVisible();
  await expect(send).toBeDisabled();
  expect(posts).toEqual([]);
  await button(items(page).last(), 'Remove').press('Enter');
  await submit(page);
  const [event] = presentation.cli('feedback', review.review_id).events;
  expect(event.comments).toMatchObject([{ body: 'Discuss first', quote: 'Context' }]);
  expect(event.comments[0]).not.toHaveProperty('answer');
});
