const { expect } = require('@playwright/test');
const { existsSync, mkdirSync, readFileSync, writeFileSync } = require('node:fs');
const { test } = require('./open');
const { button, card, change, copyLink, message: entry } = require('./discussion');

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

test('keep a linked reply in view as saved drafts arrive and on a fresh visit', { tag: '@journey' }, async ({ page, session }) => {
  const { file, cli, start } = session;
  writeFileSync(file, 'Review queue');
  const details = 'A worker can hold one job at a time. '.repeat(40);
  const { thread } = cli('comment', file, '--quote', 'queue', '--body', details);
  const { messages } = cli('reply', file, thread.id, '--body', 'Who coordinates retries?').thread;
  cli('reply', file, thread.id, '--body', details);
  await page.goto(await start());
  const target = tab => entry(card(tab, thread.id), messages[1].id);
  const link = await copyLink(page, target(page));
  const reader = await page.context().newPage();
  const linked = target(reader);
  const saved = button(list(reader), 'Restore draft');
  await reader.goto(link);
  await expect(reader.locator('#connection')).toHaveText('Live');
  await expect(linked).toBeFocused();
  await expect(linked).toBeInViewport({ ratio: 1 });

  // Leave independent replies unfinished in the original tab.
  const count = 6;
  for (let i = 1; i <= count; i++) {
    await reply(page, thread.id, `Proposal number ${i}`);
    await expect(saved).toHaveCount(i);
    await reload(page);
  }
  await expect(linked).toBeFocused();
  await expect(linked).toBeInViewport({ ratio: 1 });

  await reader.goto('about:blank');
  await reader.goto(link);
  await expect(saved).toHaveCount(count);
  await expect(linked).toBeFocused();
  await expect(linked).toBeInViewport({ ratio: 1 });

  // Focus can stay on the reply while the reader scrolls back to earlier messages.
  await linked.hover();
  await reader.mouse.wheel(0, -900);
  await expect(linked).not.toBeInViewport();
  await reply(page, thread.id, 'Another idea');
  await expect(saved).toHaveCount(count + 1);
  await expect(linked).toBeFocused();
  await expect(linked).not.toBeInViewport();
});

test('keep the restored reply visible when a tall saved draft list closes', { tag: '@journey' }, async ({ page, session }) => {
  const { file, cli, start } = session;
  const quotes = ['one', 'two', 'three', 'four', 'five', 'six'];
  writeFileSync(file, quotes.join(' '));
  const threads = quotes.map(quote =>
    cli('comment', file, '--quote', quote, '--body', 'Some long discussion. '.repeat(70)).thread);
  await page.goto(await start());
  for (const [i, thread] of threads.entries()) {
    await button(card(page, thread.id), 'Reply').press('Enter');
    await expect(message(page)).toBeFocused();
    await page.keyboard.type(`Draft for ${quotes[i]}`);
    await reload(page);
  }
  const restore = button(list(page), 'Restore draft');
  await expect(restore).toHaveCount(threads.length);
  await restore.first().press('Enter');
  await expect(list(page)).toBeHidden();
  const field = message(page);
  await expect(field).toBeFocused();
  await expect(field).toHaveValue(/^Draft for /);
  // Typing can scroll a clipped editor back into view, masking the lost position.
  await expect(field).toBeInViewport({ ratio: 1 });
  expect(await field.evaluate(el => el.matches(':focus-visible') &&
    el.getBoundingClientRect().top >= document.querySelector('.rail-heading').getBoundingClientRect().bottom)).toBe(true);
});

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

async function fillStorage(page) {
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
}

test('keep an unsaved draft available in this tab when browser storage fills up', async ({ page, session }) => {
  await session.open(source);
  await fillStorage(page);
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

test('reload immediately after updating and discarding a checkpoint', { tag: '@journey' }, async ({ page, session }) => {
  await session.open(source);
  await comment(page, 'First idea');
  await message(page).fill('Revised idea');
  await reload(page);
  await button(list(page), 'Restore draft').click();
  await expect(message(page)).toHaveValue('Revised idea');
  await message(page).fill('Final idea');
  await reload(page);
  await expect(list(page)).toContainText('Final idea');
  await button(list(page), 'Discard draft').click();
  await reload(page);
  await expect(list(page)).toBeHidden();
  expect(existsSync(`${session.file}.doct.json`)).toBe(false);
});

async function sharedReply(page, session) {
  const { file, cli, start } = session;
  writeFileSync(file, source);
  const { thread } = cli('comment', file, '--quote', 'shared', '--body', 'Question');
  const url = await start();
  await page.goto(url);
  const seed = 'A reply to finish later';
  await reply(page, thread.id, seed);
  await reload(page);
  const other = await page.context().newPage();
  await other.goto(url);
  for (const tab of [page, other]) {
    await button(list(tab), 'Restore draft').click();
    await expect(message(tab)).toHaveValue(seed);
  }
  return { other, id: thread.id };
}

for (const action of ['Cancel', 'Post reply']) {
  test(`${action} after a quota failure preserves another tab's newer reply`, async ({ page, session }) => {
    const { other, id } = await sharedReply(page, session);
    await fillStorage(page);
    const large = 'One more concern. '.repeat(100) + 'Please review.';
    await message(page).fill(large);
    await expect(page.locator('#draft-note')).toContainText('Browser storage unavailable');
    // The smaller replacement still fits. Close the only editor holding it.
    await message(other).fill('Shorter reply');
    await expect(page.locator('#draft-note')).toContainText('changed in another tab');
    await other.close();
    await button(page, action).click();
    await expect(message(page)).toBeHidden();
    await reload(page);
    await expect(list(page)).toContainText('Shorter reply');
    await button(list(page), 'Restore draft').click();
    await expect(message(page)).toHaveValue('Shorter reply');
    const bodies = session.cli('thread', session.file, id).thread.messages.map(m => m.body);
    expect(bodies).toEqual(action === 'Cancel' ? ['Question'] : ['Question', large]);
  });
}

test('cancel does not remove another editor’s checkpoint even if its text reverted', async ({ page, session }) => {
  const { other } = await sharedReply(page, session);
  const seed = await message(page).inputValue();
  await message(other).fill('Work in progress');
  await expect(page.locator('#draft-note')).toContainText('changed in another tab');
  await message(other).fill(seed);
  await expect.poll(() => stored(page)).toContain(seed);
  await button(page, 'Cancel').click();
  await reload(page);
  await expect(list(page)).toContainText(seed);
});

for (const full of [false, true]) {
  test(`fork edits to a shared reply ${full ? 'after storage recovers' : 'in two live tabs'}`, async ({ page, session }) => {
    const { other, id } = await sharedReply(page, session);
    const local = 'A longer, unsaved reply. '.repeat(80);
    if (full) {
      await fillStorage(page);
      await message(page).fill(local);
      await expect(page.locator('#draft-note')).toContainText('Browser storage unavailable');
      await author(page).fill('Jo');
      await message(other).fill('Other edit');
      await page.evaluate(() => localStorage.removeItem('other-0'));
      await expect(list(page)).toBeHidden();
      await author(page).fill('local');
      await expect(list(page)).toContainText('Other edit');
      await button(list(page).locator('div').filter({ hasText: 'A longer, unsaved reply.' }), 'Restore draft').click();
      await expect(message(page)).toHaveValue(local);
      await message(page).fill('My edit');
    } else {
      await Promise.all([message(page).fill('My edit'), message(other).fill('Other edit')]);
    }
    await reload(page);
    await expect(list(page)).toContainText('Other edit');
    await button(list(page).locator('div').filter({ hasText: 'My edit' }), 'Restore draft').click();
    await button(page, 'Post reply').click();
    await expect(card(page, id)).toContainText('My edit');
    await reload(other);
    await button(list(other), 'Restore draft').click();
    await expect(message(other)).toHaveValue('Other edit');
    expect(session.cli('thread', session.file, id).thread.messages.map(m => m.body)).toEqual(['Question', 'My edit']);
  });
}
