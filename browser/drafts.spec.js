const { expect } = require('@playwright/test');
const { existsSync, mkdirSync, readFileSync, writeFileSync } = require('node:fs');
const { test } = require('./open');
const { button, card, change } = require('./discussion');

const source = 'é queue or **shared queue today**?';
const list = page => page.getByRole('region', { name: 'Saved drafts' });
const author = page => page.getByLabel('Author', { exact: true });
const message = page => page.locator('#message');
const stored = page => page.evaluate(() => JSON.stringify([localStorage, sessionStorage]));

async function reload(page) {
  await page.reload();
  await expect(page.locator('#connection')).toHaveText('Live');
}

async function comment(page, text) {
  await page.locator('#document strong').dblclick();
  await button(page, 'Comment').click();
  await message(page).fill(text);
}

async function reply(page, id, text) {
  await button(card(page, id), 'Reply').click();
  await message(page).fill(text);
}

test('restore an exact selection before the first post, not a matching phrase', { tag: '@journey' }, async ({ page, session }) => {
  const { file, cli, open } = session;
  const body = 'What about the second one?';
  const posts = [];
  page.on('request', request => {
    if (request.url().endsWith('/api/threads')) posts.push(request.postDataJSON());
  });
  await open(source);
  await author(page).fill('Sam');
  await button(page, 'Save name').click();
  await comment(page, body);
  await reload(page);
  await expect(list(page)).toContainText(body);
  await expect(message(page)).toHaveValue('');
  await button(list(page), 'Restore draft').press('Enter');
  await expect(message(page)).toHaveValue(body);
  await expect(message(page)).toBeFocused();
  await expect(page.locator('#composer blockquote')).toHaveText('queue');
  expect(posts).toEqual([]);
  expect(existsSync(`${file}.doct.json`)).toBe(false);

  await button(page, 'Post comment').click();
  await expect(page.locator('#cards')).toContainText(body);
  const start = Buffer.byteLength(source.slice(0, source.lastIndexOf('queue')));
  expect(posts).toMatchObject([{ op: 'comment', start, quote: 'queue', expected_document_id: '', author: 'Sam', body }]);
  expect(cli('threads', file).threads).toMatchObject([{ location: { start, end: start + 5 }, messages: [{ body }] }]);
  expect(await stored(page)).not.toContain(body);
  expect(readFileSync(file, 'utf8')).toBe(source);
});

for (const quote of ['**oné', 'oné**']) {
  test(`restore a selection including the hidden delimiter in "${quote}"`, { tag: '@journey' }, async ({ page, session }) => {
    const text = 'Try **oné** now';
    const body = 'Check the emphasis';
    await session.open(text);
    // The same visible word can start at the end of the preceding run or
    // end at the start of the following run. Preserve that exact DOM choice.
    await page.locator('#document p').evaluate((p, leading) => {
      const [before, word, after] = [...p.querySelectorAll('span[data-start]')].map(span => span.firstChild);
      const range = new Range();
      range.setStart(leading ? before : word, leading ? before.length : 0);
      range.setEnd(leading ? word : after, leading ? word.length : 0);
      const selection = getSelection();
      selection.removeAllRanges();
      selection.addRange(range);
    }, quote.startsWith('*'));
    await button(page, 'Comment').click();
    await expect(page.locator('#composer blockquote')).toHaveText(quote);
    await message(page).fill(body);
    await reload(page);
    await expect(list(page)).toContainText(body);
    await button(list(page), 'Restore draft').click();
    await expect(message(page)).toHaveValue(body);
    await expect(page.locator('#composer blockquote')).toHaveText(quote);
    expect(existsSync(`${session.file}.doct.json`)).toBe(false);
    await button(page, 'Post comment').click();
    await expect(page.locator('#cards')).toContainText(body);
    const start = Buffer.byteLength(text.slice(0, text.indexOf(quote)));
    expect(session.cli('threads', session.file).threads).toMatchObject([{
      original_quote: quote, location: { start, end: start + Buffer.byteLength(quote) }, messages: [{ body }],
    }]);
  });
}

test('separate authors, editors and replies to the same thread; clear only the chosen draft', async ({ page, session }) => {
  const { file, cli, start } = session;
  writeFileSync(file, source);
  const { thread } = cli('comment', file, '--quote', 'shared', '--body', 'Initial question');
  const review = `${file}.doct.json`;
  const before = readFileSync(review, 'utf8');
  await page.goto(await start());
  await author(page).fill('Jo');
  await button(page, 'Save name').click();
  await reply(page, thread.id, 'Draft from Jo');
  await button(page, 'Clear saved name').click();
  await expect(message(page)).toHaveValue('');
  await expect(page.locator('body')).not.toContainText('Draft from Jo');
  await reply(page, thread.id, 'Keep this local draft');
  await reload(page);
  await expect(list(page)).toContainText('Keep this local draft');
  await expect(list(page)).not.toContainText('Draft from Jo');
  await reply(page, thread.id, 'Second local draft');
  await reload(page);
  await expect(button(list(page), 'Restore draft')).toHaveCount(2);
  const second = list(page).locator('div').filter({ hasText: 'Second local draft' });
  await button(second, 'Restore draft').click();
  await expect(message(page)).toHaveValue('Second local draft');
  expect(readFileSync(review, 'utf8')).toBe(before);
  await button(page, 'Post reply').click();
  await expect(card(page, thread.id)).toContainText('Second local draft');
  await expect(list(page)).toContainText('Keep this local draft');
  await expect(list(page)).not.toContainText('Second local draft');
  await button(list(page), 'Discard draft').click();
  await reload(page);
  await expect(list(page)).toBeHidden();
  await author(page).fill('Jo');
  await button(list(page), 'Restore draft').click();
  await expect(message(page)).toHaveValue('Draft from Jo');
  await button(page, 'Cancel').click();
  await expect(list(page)).toBeHidden();
  await button(card(page, thread.id), 'Edit').first().click();
  await message(page).fill('Unfinished edit');
  expect(await stored(page)).not.toContain('Unfinished edit');
  await reload(page);
  await expect(list(page)).toBeHidden();
  await expect(message(page)).toHaveValue('');
  expect(cli('thread', file, thread.id).thread.messages.map(m => m.body)).toEqual(['Initial question', 'Second local draft']);
});

test('do not promote a restored draft when another client initializes the review', async ({ page, session }) => {
  const { file, cli, open } = session;
  await open(source);
  await comment(page, 'From before initialization');
  await reload(page);
  await button(list(page), 'Restore draft').click();
  await expect(message(page)).toHaveValue('From before initialization');
  const { thread } = cli('highlight', file, '--quote', 'shared');
  await expect(card(page, thread.id)).toBeVisible();
  await expect(button(page, 'Post comment')).toBeDisabled();
  await expect(page.locator('#warning')).toContainText('Use selection');
  await reload(page);
  await expect(list(page)).toBeHidden();
  expect(cli('thread', file, thread.id).thread.messages).toEqual([]);
});

test('offer copying, not stale restoration, after source or reply eligibility changes', async ({ page, session }) => {
  const { file, cli, open } = session;
  await open(source);
  const { thread } = cli('comment', file, '--quote', 'shared', '--body', 'Discuss');
  await expect(card(page, thread.id)).toBeVisible();
  await comment(page, 'About the second queue');
  writeFileSync(file, source + '\n\nNew paragraph.');
  await reload(page);
  await expect(list(page)).toContainText('Document changed');
  await expect(button(list(page), 'Restore draft')).toHaveCount(0);
  await list(page).getByText('View text').click();
  await expect(page.getByLabel('Draft text')).toHaveValue('About the second queue');
  await button(list(page), 'Discard draft').click();
  await reply(page, thread.id, 'An unfinished answer');
  cli('resolve', file, thread.id);
  await reload(page);
  await expect(list(page)).toContainText('Thread resolved');
  await expect(button(list(page), 'Restore draft')).toHaveCount(0);
  cli('reopen', file, thread.id);
  await expect(button(list(page), 'Restore draft')).toBeVisible();
  change(session, 'delete-thread', thread.id);
  await expect(list(page)).toContainText('Thread unavailable');
  await expect(button(list(page), 'Restore draft')).toHaveCount(0);
  await button(list(page), 'Discard draft').click();
  expect(cli('threads', file).threads).toEqual([]);
});

test('guard a restored reply against sidecar swap in flight and a restart serving a copied review', async ({ page, session }, info) => {
  const { file, cli, start, stop } = session;
  writeFileSync(file, source);
  const { thread, document_id } = cli('comment', file, '--quote', 'shared', '--body', 'Original review');
  const review = `${file}.doct.json`;
  const original = readFileSync(review, 'utf8');
  const url = await start();
  await page.goto(url);
  await reply(page, thread.id, 'Only for the original');
  await reload(page);
  await button(list(page), 'Restore draft').click();
  await expect(message(page)).toHaveValue('Only for the original');
  const { promise, resolve } = Promise.withResolvers();
  await page.route('**/api/threads', route => resolve(route), { times: 1 });
  await button(page, 'Post reply').click();
  const post = await promise;
  expect(post.request().postDataJSON()).toMatchObject({ op: 'reply', id: thread.id, expected_document_id: document_id });
  const replacement = JSON.stringify({ ...JSON.parse(original), document_id: 'another-review' });
  writeFileSync(review, replacement);
  const response = page.waitForResponse('**/api/threads');
  await post.continue();
  expect((await response).status()).toBe(409);
  await expect(button(page, 'Post reply')).toBeDisabled();
  await expect(message(page)).toHaveValue('Only for the original');
  expect(readFileSync(review, 'utf8')).toBe(replacement);
  await reload(page);
  await expect(list(page)).toBeHidden();
  await expect(message(page)).toHaveValue('');
  writeFileSync(review, original);
  await expect(list(page)).toContainText('Only for the original');

  await page.goto('about:blank');
  await stop();
  mkdirSync(info.outputPath('other'));
  const copy = info.outputPath('other', 'plan.md');
  writeFileSync(copy, source);
  writeFileSync(`${copy}.doct.json`, original);
  await page.goto(await start(new URL(url).host, copy));
  await expect(page.locator('#connection')).toHaveText('Live');
  await expect(card(page, thread.id)).toContainText('Original review');
  await expect(list(page)).toBeHidden();
  await expect(message(page)).toHaveValue('');
  expect(readFileSync(`${copy}.doct.json`, 'utf8')).toBe(original);
});

test('retain an uncertain reply through reload without replaying it', async ({ page, session }) => {
  const { file, cli, start } = session;
  writeFileSync(file, source);
  const { thread } = cli('comment', file, '--quote', 'shared', '--body', 'Question');
  await page.goto(await start());
  const body = 'Maybe already posted';
  await reply(page, thread.id, body);
  let posts = 0;
  await page.route('**/api/threads', async route => {
    posts++;
    await route.fetch();
    await route.abort();
  });
  await button(page, 'Post reply').click();
  await expect(card(page, thread.id)).toContainText(body);
  await expect(message(page)).toHaveValue(body);
  await expect(page.locator('#draft-note')).toContainText('Check the review');
  await reload(page);
  await expect(list(page)).toContainText('Check the review');
  await button(list(page), 'Restore draft').click();
  await expect(message(page)).toHaveValue(body);
  await expect(page.locator('#draft-note')).toContainText('Check the review');
  await button(page, 'Cancel').click();
  await reload(page);
  await expect(list(page)).toBeHidden();
  expect(posts).toBe(1);
  expect(cli('thread', file, thread.id).thread.messages.map(m => m.body)).toEqual(['Question', body]);
});

test('ignore corrupted cache and invalid byte boundaries; display draft markup as text', async ({ page, session }) => {
  await session.open(source);
  const body = '<img src="/bad">Private question';
  await comment(page, body);
  await reload(page);
  await expect(list(page)).toContainText(body);
  await expect(list(page).locator('img')).toHaveCount(0);
  await page.evaluate(() => {
    const key = Object.keys(localStorage).find(k => localStorage[k].includes('Private question'));
    const record = JSON.parse(localStorage[key]);
    localStorage[key] = JSON.stringify({ ...record, start: 1, end: 6 }); // inside é
    // Matching source bytes alone aren't enough: neither the inside of a
    // delimiter nor a selection with no visible text is a valid DOM target.
    const start = record.start - '**shared '.length;
    localStorage[key + '-inside'] = JSON.stringify({ ...record, start: start + 1, end: record.end, quote: '*shared queue' });
    localStorage[key + '-empty'] = JSON.stringify({ ...record, start, end: start + 2, quote: '**' });
    localStorage[key + '-mismatch'] = JSON.stringify({ ...record, quote: 'other' });
    localStorage[key + '-op'] = JSON.stringify({ ...record, op: 'delete-thread' });
    localStorage[key + '-broken'] = '{';
  });
  await reload(page);
  await expect(list(page)).toBeHidden();
  await expect(message(page)).toHaveValue('');
  expect(existsSync(`${session.file}.doct.json`)).toBe(false);
});

test('keep an unsaved draft available in this tab when browser storage fills up', async ({ page, session }) => {
  await session.open(source);
  // Exercise a real localStorage quota failure without changing the app API.
  await page.evaluate(() => {
    for (let size = 1024 * 1024, i = 0; size >= 512 && i < 40; ) {
      try {
        localStorage.setItem(`other-${i++}`, 'x'.repeat(size));
      } catch (error) {
        if (error.name !== 'QuotaExceededError') throw error;
        size /= 2;
      }
    }
  });
  const body = 'Still writing. '.repeat(100);
  await comment(page, body);
  await expect(page.locator('#draft-note')).toContainText('Browser storage unavailable');
  await expect(message(page)).toHaveValue(body);
  await author(page).fill('Jo');
  await expect(message(page)).toHaveValue('');
  await expect(list(page)).toBeHidden();
  await author(page).fill('local');
  await button(list(page), 'Restore draft').click();
  await expect(message(page)).toHaveValue(body);
  await button(page, 'Cancel').click();
  expect(existsSync(`${session.file}.doct.json`)).toBe(false);
});
