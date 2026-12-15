const { expect } = require('@playwright/test');
const { readFileSync, renameSync, writeFileSync } = require('node:fs');
const { test, queue } = require('./present');
const { button, card } = require('./discussion');

const preview = page => page.locator('#review-preview');
const items = page => page.locator('#review-items > li');
const note = page => page.locator('#cover-note');
const message = page => page.locator('#message');
const pending = page => page.locator('#unsent-count');
const storage = page => page.evaluate(() => JSON.stringify([localStorage, sessionStorage]));
const example = 'Use a **shared queue today**.';

async function join(page, ready, reviewer = 'Jo') {
  await page.goto(ready.url);
  await expect(page.locator('#connection')).toHaveText('Live');
  await expect(page.locator('#review-title')).toContainText(ready.title);
  await expect(page.locator('#presenter')).toContainText(ready.author);
  await page.getByRole('textbox', { name: 'Reviewer', exact: true }).fill(reviewer);
}

async function inspect(page) {
  await button(page, 'Preview review').press('Enter');
  await expect(preview(page)).toBeVisible();
}

async function submit(page, finish = false) {
  const action = button(preview(page), finish ? 'Confirm finish' : 'Send review');
  await expect(action).toBeEnabled();
  const response = page.waitForResponse('**/api/review');
  await action.press('Enter');
  const result = await response;
  expect(result.ok()).toBe(true);
  await expect(preview(page)).toBeHidden();
  const request = result.request();
  expect(request.method()).toBe('POST');
  expect(await request.headerValue('content-type')).toMatch(/^application\/json\b/);
  const body = request.postDataJSON();
  const receipt = await result.json();
  const { review_id, document_id, revision, instance, submission_id } = body;
  expect(submission_id).toMatch(/^[a-zA-Z0-9_-]{16,64}$/);
  expect(receipt).toMatchObject({ review_id, document_id, revision, instance, submission_id, finish });
  return { body, receipt };
}

async function queueByKeyboard(page, query, occurrence, body) {
  const keys = page.keyboard;
  await keys.press('/');
  await expect(page.locator('#query')).toBeFocused();
  await keys.insertText(query);
  for (let i = 0; i < occurrence; i++) await keys.press('ArrowDown');
  await expect(page.locator('#results button[data-start]').nth(occurrence - 1)).toBeFocused();
  await keys.press('Enter');
  await expect(button(page, 'Comment on match')).toBeFocused();
  await keys.press('Enter');
  await expect(message(page)).toBeFocused();
  await keys.type(body);
  await keys.press('Tab');
  await keys.press('Tab');
  await expect(button(page, 'Queue comment')).toBeFocused();
  await keys.press('Enter');
  await expect(message(page)).toBeHidden();
}

test('privately reconsider three passages by keyboard, then send two in preview order', { tag: '@journey' }, async ({ page, context, presentation }, info) => {
  const { present, cli } = presentation;
  const source = '# A\r\n\r\nCafé: worker and worker.';
  const file = info.outputPath('design notes.md');
  const ready = await present(source, { file, title: 'Worker storage', author: 'Ada' });
  const { review_id, document_id, revision } = ready;
  const original = readFileSync(`${file}.doct.json`, 'utf8');
  const writes = [], leaks = [];
  page.on('request', req => {
    if (req.method() !== 'GET') writes.push(req.url());
    if (/PRIVATE/.test(req.url() + JSON.stringify(req.headers()) + req.postData())) leaks.push(req.url());
  });
  const snapshot = page.waitForResponse('**/api/document');
  await join(page, ready);
  const view = await (await snapshot).json();
  expect(view).toMatchObject({ markdown: source, document_id, revision, instance: expect.any(String),
    presentation: { review_id, author: 'Ada', title: 'Worker storage', finished: false, cursor: 0 } });
  expect(JSON.stringify(view)).not.toContain(file);
  const peer = await context.newPage();
  await join(peer, ready);
  await page.bringToFront();
  await page.locator('#author').press('Tab');
  await queueByKeyboard(page, 'Café', 1, 'PRIVATE discard');
  await queueByKeyboard(page, 'worker', 2, 'PRIVATE original');
  const first = 'PRIVATE first /?[]jk';
  await queueByKeyboard(page, 'worker', 1, first);
  await expect(pending(page)).toContainText('3 unsent');
  await page.keyboard.press('Control+k');
  await expect(page.getByLabel('Find a command')).toBeFocused();
  await page.keyboard.type('preview review');
  await page.keyboard.press('Enter');
  const rows = items(page);
  const editing = rows.nth(1);
  await button(editing, 'Edit').press('Enter');
  const edit = editing.getByRole('textbox', { name: 'Edit comment' });
  const second = 'PRIVATE revised **second**';
  await expect(edit).toHaveValue('PRIVATE original');
  await edit.fill(second);
  await button(editing, 'Save comment').press('Enter');
  await button(rows.first(), 'Remove').press('Enter');
  const cover = 'PRIVATE compare both /?[]jk';
  await note(page).focus();
  await page.keyboard.type(cover);
  await expect(note(page)).toHaveValue(cover);
  await page.keyboard.press('Escape');
  await expect(preview(page)).toBeHidden();
  await expect(pending(page)).toContainText('2 unsent');
  await expect(button(page, 'Finish review')).toBeDisabled();
  await inspect(page);
  await expect(preview(page)).toContainText('Jo');
  await expect(preview(page)).toContainText(/permanent/i);
  await expect(rows.locator('blockquote')).toHaveText(['worker', 'worker']);
  await expect(rows.locator('.review-body')).toHaveText([second, first]);
  await expect(rows.first()).toHaveAttribute('data-start', '25');
  await expect(rows.last()).toHaveAttribute('data-start', '14');
  await expect(note(page)).toHaveValue(cover);
  await inspect(peer);
  await expect(items(peer)).toHaveCount(0);
  await expect(note(peer)).toHaveValue('');
  await expect(peer.locator('body')).not.toContainText('PRIVATE');
  await peer.keyboard.press('Escape');
  expect(await storage(page)).not.toContain('PRIVATE');
  expect(writes).toEqual([]);
  expect(leaks).toEqual([]);
  expect(readFileSync(`${file}.doct.json`, 'utf8')).toBe(original);
  expect(cli('feedback', review_id)).toMatchObject({ cursor: 0, events: [], finished: false });
  expect(cli('threads', ready.url).threads).toEqual([]);

  const { body, receipt } = await submit(page);
  const comments = [{ start: 25, quote: 'worker', body: second }, { start: 14, quote: 'worker', body: first }];
  expect(writes).toEqual([`${ready.url}/api/review`]);
  expect(body).toMatchObject({ review_id, document_id, revision, instance: view.instance, author: 'Jo', note: cover, comments });
  expect(body.finish).toBeFalsy();
  expect(receipt.cursor).toBe(1);
  expect(new Set(receipt.thread_ids).size).toBe(2);
  const feedback = cli('feedback', review_id);
  expect(feedback).toMatchObject({ cursor: 1, finished: false, events: [{ event: 'review.submitted', author: 'Jo',
    submission_id: receipt.submission_id, note: cover, comments: comments.map((item, i) => ({ ...item,
      thread_id: receipt.thread_ids[i], end: item.start + 6, stale: false })) }] });
  await expect(card(peer, receipt.thread_ids[0]).locator('.message-body strong')).toHaveText('second');
  await expect(card(peer, receipt.thread_ids[1])).toContainText(first);
  await inspect(page);
  await expect(items(page)).toHaveCount(0);
  await expect(note(page)).toHaveValue('');
  expect(readFileSync(file, 'utf8')).toBe(source);
});

test('send rendered UTF-8 and CRLF evidence, see a proposal, reply now and review a later revision', { tag: '@journey' }, async ({ page, presentation }) => {
  const { present, cli } = presentation;
  const section = `## Storage\r\n\r\n${example}\r\n\r\nCafé *réplica* matters.\r\n\r\nDone now.\r\n\r\n`;
  const source = section.repeat(2);
  const hostile = '<img src="https://example.invalid/load">';
  const ready = await present(source, { title: `Notes ${hostile}`, author: 'Ada <button>Run</button>' });
  const { path, revision, review_id } = ready;
  const remote = [];
  page.on('request', req => {
    if (new URL(req.url()).origin !== ready.url) remote.push(req.url());
  });
  await join(page, ready);
  await expect(page.locator('#review-title img, #presenter button')).toHaveCount(0);
  await queue(page, page.locator('#document strong').first(), 'Who owns it?');
  // Choose the rendered endpoints, not a Markdown string or the mapper's byte hints.
  await page.locator('#document').evaluate(article => {
    const [start, end] = [...article.querySelectorAll('p')].slice(-2);
    const range = new Range();
    range.setStart(start.querySelector('span').firstChild, 0);
    range.setEnd(end.querySelector('span').firstChild, 'Done'.length);
    getSelection().removeAllRanges();
    getSelection().addRange(range);
  });
  await button(page, 'Comment').click();
  const quote = 'Café *réplica* matters.\r\n\r\nDone';
  await expect(page.locator('#composer blockquote')).toHaveText(quote);
  await message(page).fill(`Which replica? ${hostile}`);
  await button(page, 'Queue comment').click();
  await inspect(page);
  await note(page).fill(hostile);
  await expect(preview(page).locator('img')).toHaveCount(0);
  const { receipt } = await submit(page);
  const [batch] = cli('feedback', review_id).events;
  const start = Buffer.byteLength(source.slice(0, source.lastIndexOf(quote)));
  expect(batch.comments).toMatchObject([
    { quote: 'queue', section_start: 0, thread_id: receipt.thread_ids[0] },
    { quote, start, end: start + Buffer.byteLength(quote), section_start: Buffer.byteLength(section),
      body: `Which replica? ${hostile}`, thread_id: receipt.thread_ids[1] },
  ]);
  expect(batch.comments[0].section_id).not.toBe(batch.comments[1].section_id);
  const id = receipt.thread_ids[0];
  const thread = card(page, id);
  cli('reply', path, id, '--author', 'Ada', '--body', 'One per worker.');
  cli('suggest', path, id, '--revision', revision, '--author', 'Ada', '--with', 'private buffer');
  await expect(thread).toContainText('One per worker.');
  await expect(thread.locator('.added-text')).toHaveText('private buffer');
  await expect(button(thread, 'Accept')).toHaveCount(0);
  expect(readFileSync(path, 'utf8')).toBe(source);
  const updated = source + 'Now try **shared cache today**.';
  writeFileSync(`${path}.new`, updated);
  renameSync(`${path}.new`, path);
  const target = page.locator('#document strong').last();
  await expect(target).toHaveText('shared cache today');
  await queue(page, target, 'How large?');
  await button(thread, 'Reply').click();
  await message(page).fill('Thanks for clarifying.');
  await button(page, 'Post reply').click();
  await expect(thread).toContainText('Thanks for clarifying.');
  expect(cli('thread', path, id).thread.messages.at(-1)).toMatchObject({ author: 'Jo', body: 'Thanks for clarifying.' });
  expect(cli('feedback', review_id, '--after', '1')).toMatchObject({ cursor: 1, events: [], finished: false });
  await inspect(page);
  await expect(items(page).locator('.review-body')).toHaveText('How large?');
  const second = await submit(page);
  expect(second.receipt.submission_id).not.toBe(receipt.submission_id);
  expect(second.receipt.revision).not.toBe(revision);
  await button(page, 'Finish review').click();
  const finish = await submit(page, true);
  await expect(page.locator('#review-state')).toContainText('Review finished');
  expect(cli('feedback', review_id)).toMatchObject({ cursor: 3, finished: true, events: [
    { cursor: 1, revision, comments: [{ stale: true }, { stale: true }] },
    { cursor: 2, revision: second.receipt.revision, comments: [{ body: 'How large?', quote: 'cache', stale: false }] },
    { cursor: 3, event: 'review.finished', submission_id: finish.receipt.submission_id, comments: [] },
  ] });
  expect(cli('thread', path, id).thread.status).toBe('open');
  expect(readFileSync(path, 'utf8')).toBe(updated);
  expect(remote).toEqual([]);
});

test('a save in flight invalidates every selection until explicitly reviewed again', { tag: '@journey' }, async ({ page, presentation }) => {
  const { present, cli } = presentation;
  const source = `${example}\n\nKeep a **shared cache today**.`;
  const ready = await present(source);
  await join(page, ready);
  const words = page.locator('#document strong');
  await queue(page, words.first(), 'Keep it?');
  await queue(page, words.last(), 'Still needed?');
  await inspect(page);
  await note(page).fill('Two choices');
  // Both old offsets are still exact matches. Only the revision guard can detect this save.
  const changed = source + `\n\nAnother copy: ${example}`;
  await page.route('**/api/review', route => {
    writeFileSync(ready.path, changed);
    return route.continue();
  }, { times: 1 });
  const response = page.waitForResponse('**/api/review');
  const send = button(preview(page), 'Send review');
  await send.click();
  expect((await response).status()).toBe(409);
  await expect(words).toHaveCount(3);
  await expect(preview(page)).toContainText(/Document changed/i);
  await expect(send).toBeDisabled();
  await expect(note(page)).toHaveValue('Two choices');
  await expect(items(page).locator('.review-body')).toHaveText(['Keep it?', 'Still needed?']);
  expect(cli('feedback', ready.review_id)).toMatchObject({ cursor: 0, events: [] });
  expect(cli('threads', ready.path).threads).toEqual([]);
  await button(preview(page), 'Use latest revision for note').click();
  await button(items(page).first(), 'Reselect').click();
  await words.last().dblclick();
  await button(page, 'Use selection').click();
  await expect(preview(page)).toBeVisible();
  await expect(send).toBeDisabled();
  await button(items(page).last(), 'Remove').click();
  const { body } = await submit(page);
  const start = Buffer.byteLength(changed.slice(0, changed.lastIndexOf('queue')));
  expect(body.revision).not.toBe(ready.revision);
  expect(cli('feedback', ready.review_id).events).toMatchObject([{ revision: body.revision, note: 'Two choices',
    comments: [{ start, quote: 'queue', body: 'Keep it?', stale: false }] }]);
});

test.describe('phone-sized presentation', () => {
  test.use({ viewport: { width: 360, height: 720 }, hasTouch: true });

  test('keyboard search reveals a distant match below the presentation banner', async ({ page, presentation }) => {
    await page.setViewportSize({ width: 320, height: 568 });
    const space = 'Another paragraph.\n\n'.repeat(30);
    await join(page, await presentation.present(`${space}${example}\n\n${space}`));
    await page.locator('#author').press('Tab');
    await page.keyboard.press('/');
    await page.keyboard.insertText('queue');
    await page.keyboard.press('ArrowDown');
    await page.keyboard.press('Enter');
    await expect(button(page, 'Comment on match')).toBeFocused();
    const { top, bottom, banner } = await page.evaluate(() => {
      const [match] = CSS.highlights.get('match');
      const { top, bottom } = match.getBoundingClientRect();
      return { top, bottom, banner: document.querySelector('.bar').getBoundingClientRect().bottom };
    });
    expect(top).toBeGreaterThanOrEqual(Math.max(0, banner));
    expect(bottom).toBeLessThanOrEqual(568);
  });

  for (const reselect of [false, true]) {
    const action = reselect ? 'Use match' : 'Comment on match';
    test(`keyboard search keeps the result between the banner and ${action}`, async ({ page, presentation }) => {
      await page.setViewportSize({ width: 320, height: 568 });
      const space = 'Another paragraph.\n\n'.repeat(30);
      await join(page, await presentation.present(`${space}Use a shared **queue** today.\n\n${space}`));
      await page.locator('#author').press('Tab');
      if (reselect) {
        await queueByKeyboard(page, 'shared', 1, 'How many?');
        await inspect(page);
        await button(items(page), 'Reselect').press('Enter');
      }

      for (const edge of ['top', 'bottom']) {
        // Put the word across the banner edge or where the fixed actions will appear.
        await page.locator('#document strong').evaluate((word, edge) => {
          const { top, height } = word.getBoundingClientRect();
          const y = edge === 'top' ? document.querySelector('.bar').getBoundingClientRect().bottom : 520;
          window.scrollBy(0, top + height / 2 - y);
        }, edge);
        await page.keyboard.press('/');
        await expect(page.locator('#query')).toBeFocused();
        await page.keyboard.insertText('queue');
        await page.keyboard.press('Enter');
        await expect(button(page, action)).toBeFocused();
        const { top, bottom, banner, tools } = await page.evaluate(() => {
          const [match] = CSS.highlights.get('match');
          const { top, bottom } = match.getBoundingClientRect();
          const banner = document.querySelector('.bar').getBoundingClientRect().bottom;
          const tools = document.querySelector('#tools').getBoundingClientRect().top;
          return { top, bottom, banner, tools };
        });
        expect(top, edge).toBeGreaterThanOrEqual(banner);
        expect(bottom, edge).toBeLessThanOrEqual(tools);
        await page.keyboard.press('Escape');
      }
    });
  }

  test('reach preview and send controls by touch, including a note without comments', { tag: '@journey' }, async ({ page, presentation }) => {
    const { present, cli } = presentation;
    const ready = await present(example, { title: `Design ${'x'.repeat(90)}` });
    await join(page, ready);
    await button(page, 'Search').tap();
    await page.locator('#query').fill('queue');
    await page.locator('#results button[data-start]').tap();
    await button(page, 'Comment on match').tap();
    const body = `What if the identifier is ${'a'.repeat(150)}?`;
    await message(page).fill(body);
    await button(page, 'Queue comment').tap();
    await button(page, 'Preview review').tap();
    await page.setViewportSize({ width: 320, height: 568 });
    await expect(items(page).locator('.review-body')).toHaveText(body);
    const send = button(preview(page), 'Send review');
    await send.tap({ trial: true });
    await expect(send).toBeInViewport({ ratio: 1 });
    for (const selector of ['html', '#presentation', '#review-preview']) {
      expect(await page.locator(selector).evaluate(el => el.scrollWidth - el.clientWidth), selector).toBeLessThanOrEqual(1);
    }
    await send.tap();
    await expect(preview(page)).toBeHidden();
    await button(page, 'Preview review').tap();
    await expect(send).toBeDisabled();
    await note(page).fill('   ');
    await expect(send).toBeDisabled();
    await note(page).fill('No other issues.');
    await expect(preview(page)).toContainText(/permanent/i);
    await send.tap();
    await expect(preview(page)).toBeHidden();
    expect(cli('feedback', ready.review_id)).toMatchObject({ cursor: 2, finished: false, events: [
      { comments: [{ quote: 'queue', body }] }, { comments: [], note: 'No other issues.' },
    ] });
    expect(cli('threads', ready.path).threads).toHaveLength(1);
  });
});

for (const finish of [false, true]) {
  test(`double-activate ${finish ? 'Finish without feedback' : 'Send review'} and deliberately recover a lost receipt`, { tag: '@journey' }, async ({ page, presentation }) => {
    const { present, cli } = presentation;
    const ready = await present(example);
    await join(page, ready);
    if (finish) {
      await button(page, 'Finish review').press('Enter');
      await button(preview(page), 'Cancel').press('Enter');
      expect(cli('feedback', ready.review_id)).toMatchObject({ cursor: 0, finished: false, events: [] });
      await button(page, 'Finish review').press('Enter');
    } else {
      await queue(page, page.locator('#document strong'), 'Only once');
      await inspect(page);
      await note(page).fill('One batch');
    }
    const requests = [];
    page.on('request', req => {
      if (req.url().endsWith('/api/review')) requests.push(req.postDataJSON());
    });
    // Hold the actual POST through the double click, then lose only its acknowledgement.
    const held = Promise.withResolvers();
    await page.route('**/api/review', route => held.resolve(route), { times: 1 });
    await button(preview(page), finish ? 'Confirm finish' : 'Send review').dblclick();
    const route = await held.promise;
    const response = await route.fetch();
    expect(response.ok()).toBe(true);
    const receipt = await response.json();
    await route.abort();
    await expect(page.locator('#review-error')).toContainText(/not confirmed/i);
    if (finish) {
      expect(requests[0].finish).toBe(true);
      expect(requests[0].note).toBeFalsy();
      expect(requests[0].comments ?? []).toEqual([]);
      await expect(page.locator('#review-state')).toContainText('Review finished');
    } else {
      await expect(items(page).locator('.review-body')).toHaveText('Only once');
      await expect(note(page)).toHaveValue('One batch');
      await expect(card(page, receipt.thread_ids[0])).toContainText('Only once');
    }
    expect(requests).toHaveLength(1);
    expect(receipt).toMatchObject({ cursor: 1, finish, submission_id: requests[0].submission_id });
    expect(receipt.thread_ids).toHaveLength(finish ? 0 : 1);
    const original = readFileSync(`${ready.path}.doct.json`, 'utf8');
    const retry = page.waitForResponse('**/api/review');
    await button(preview(page), 'Retry submission').click();
    expect(await (await retry).json()).toEqual(receipt);
    await expect(preview(page)).toBeHidden();
    expect(requests).toEqual([requests[0], requests[0]]);
    expect(readFileSync(`${ready.path}.doct.json`, 'utf8')).toBe(original);
    expect(cli('feedback', ready.review_id)).toMatchObject({ cursor: 1, finished: finish, events: [{
      event: finish ? 'review.finished' : 'review.submitted', submission_id: receipt.submission_id,
      comments: finish ? [] : [{ body: 'Only once', thread_id: receipt.thread_ids[0] }],
    }] });
    expect(cli('threads', ready.path).threads).toHaveLength(finish ? 0 : 1);
    if (!finish) await expect(button(page, 'Finish review')).toBeEnabled();
  });
}

test('protect the current form and reviewer through live updates and a peer finishing', { tag: '@journey' }, async ({ page, context, presentation }) => {
  const { present, cli } = presentation;
  const ready = await present(`${example}\n\nTry a **shared cache today**.`);
  const { thread } = cli('comment', ready.path, '--quote', 'Use', '--body', 'Peer question');
  await join(page, ready);
  await queue(page, page.locator('#document strong').first(), 'PRIVATE queued');
  await inspect(page);
  await note(page).fill('PRIVATE note');
  await page.keyboard.press('Escape');
  const reviewer = page.locator('#author');
  await reviewer.fill('Rae');
  await expect(reviewer).toHaveValue('Jo');
  await expect(page.locator('#notice')).toContainText(/before changing reviewer/i);
  await page.locator('#document strong').last().dblclick();
  await button(page, 'Comment').click();
  await message(page).fill('PRIVATE unfinished');
  await expect(button(page, 'Finish review')).toBeDisabled();
  await inspect(page);
  await expect(page.locator('#review-error')).toContainText(/current draft/i);
  await expect(button(preview(page), 'Send review')).toBeDisabled();
  await page.keyboard.press('Escape');
  cli('reply', ready.url, thread.id, '--body', 'A live reply');
  await expect(card(page, thread.id)).toContainText('A live reply');
  await expect(message(page)).toHaveValue('PRIVATE unfinished');
  expect(await storage(page)).not.toContain('PRIVATE');
  const peer = await context.newPage();
  await join(peer, ready, 'Rae');
  await button(peer, 'Finish review').click();
  await submit(peer, true);
  await expect(page.locator('#review-state')).toContainText('Review finished');
  await expect(message(page)).toHaveValue('PRIVATE unfinished');
  await inspect(page);
  await expect(items(page).locator('.review-body')).toHaveText('PRIVATE queued');
  await expect(note(page)).toHaveValue('PRIVATE note');
  await expect(button(preview(page), 'Send review')).toBeDisabled();
  expect(cli('feedback', ready.review_id).events).toMatchObject([{ event: 'review.finished', author: 'Rae', comments: [] }]);
  expect(readFileSync(`${ready.path}.doct.json`, 'utf8')).not.toContain('PRIVATE');
});

test('only a checked rejection unlocks an uncertain review for editing', async ({ page, presentation }) => {
  const ready = await presentation.present(example);
  await join(page, ready);
  await inspect(page);
  await note(page).fill('Private note');
  const requests = [];
  await page.route('**/api/review', route => {
    requests.push(route.request().postDataJSON());
    if (requests.length === 1) return route.abort();
    if (requests.length === 2) return route.fulfill({ status: 400, json: { error: 'too large' } });
    if (requests.length === 3) return route.fulfill({
      status: 409, json: { error: 'stale revision, submission conflict or finished review' }
    });
    if (requests.length === 4) return route.fulfill({
      status: 500, contentType: 'application/json', body: '{"error":"write failed","code":"unknown","code":"submission_rejected"}'
    });
    return route.fulfill({ status: 400, json: { error: 'too large', code: 'submission_rejected' } });
  }, { times: 5 });
  await button(preview(page), 'Send review').click();
  const retry = button(preview(page), 'Retry submission');
  await retry.click();
  await expect(page.locator('#review-error')).toContainText(/invalid review.*not confirmed/i);
  await expect(note(page)).not.toBeEditable();
  await retry.click();
  await expect(page.locator('#review-error')).toContainText(/conflict.*not confirmed/i);
  await expect(note(page)).not.toBeEditable();
  await retry.click();
  await expect(page.locator('#review-error')).toContainText(/write.*not confirmed/i);
  await expect(note(page)).not.toBeEditable();
  await retry.click();
  await expect(note(page)).toBeEditable();
  await expect(note(page)).toHaveValue('Private note');
  expect(requests).toEqual(Array(5).fill(requests[0]));
  await note(page).fill('Shorter');
  const { body } = await submit(page);
  expect(body.submission_id).not.toBe(requests[0].submission_id);
  expect(body.note).toBe('Shorter');
});

for (const retry of [false, true]) {
  test(`recover a ${retry ? 'retry' : 'send'} after temporary source loss`, async ({ page, presentation }) => {
    const ready = await presentation.present(example);
    await join(page, ready);
    await inspect(page);
    await note(page).fill('Keep this');
    const requests = [];
    await page.route('**/api/review', route => {
      requests.push(route.request().postDataJSON());
      if (retry && requests.length === 1) return route.abort();
      if (requests.length === (retry ? 2 : 1)) renameSync(ready.path, `${ready.path}.saved`);
      return route.continue();
    });
    const response = page.waitForResponse('**/api/review');
    await button(preview(page), 'Send review').click();
    const action = button(preview(page), retry ? 'Retry submission' : 'Send review');
    if (retry) await action.click();
    expect((await response).status()).toBe(404);
    await expect(page.locator('#connection')).not.toHaveText('Live');
    await expect(action).toBeDisabled();
    await expect(note(page)).toHaveValue('Keep this');
    renameSync(`${ready.path}.saved`, ready.path);
    await expect(action).toBeEnabled({ timeout: 15000 });
    if (!retry) await note(page).fill('Edited');
    await action.click();
    await expect(preview(page)).toBeHidden();
    if (retry) expect(requests).toEqual([requests[0], requests[0], requests[0]]);
    else expect(requests[1].note).toBe('Edited');
  });
}

test('a substituted sidecar cannot receive the batch or erase the private preview', async ({ page, presentation }, info) => {
  const { present, cli } = presentation;
  const ready = await present(example);
  const sidecar = `${ready.path}.doct.json`;
  const original = readFileSync(sidecar, 'utf8');
  const other = info.outputPath('other.md');
  writeFileSync(other, example);
  cli('comment', other, '--quote', 'queue', '--body', 'Replacement discussion');
  const replacement = readFileSync(`${other}.doct.json`, 'utf8');
  await join(page, ready);
  await queue(page, page.locator('#document strong'), 'For the original only');
  await inspect(page);
  await note(page).fill('Check this carefully');
  await page.route('**/api/review', route => {
    renameSync(sidecar, `${sidecar}.saved`);
    renameSync(`${other}.doct.json`, sidecar);
    return route.continue();
  }, { times: 1 });
  const response = page.waitForResponse('**/api/review');
  await button(preview(page), 'Send review').click();
  expect((await response).status()).toBe(404);
  await expect(page.locator('#review-error')).toContainText(/unavailable/i);
  await expect(items(page).locator('.review-body')).toHaveText('For the original only');
  await expect(note(page)).toHaveValue('Check this carefully');
  await expect(page.locator('#cards')).not.toContainText('Replacement discussion');
  expect(readFileSync(sidecar, 'utf8')).toBe(replacement);
  expect(readFileSync(`${sidecar}.saved`, 'utf8')).toBe(original);
});

for (const retry of [false, true]) {
  test(`verify the binding before ${retry ? 'retry' : 'send'} in a polling gap`, async ({ page, presentation }) => {
    const { present, stop, resume } = presentation;
    const ready = await present(example);
    // No Web Locks means polling instead of SSE. Hold the next scheduled poll
    // so only an explicit action can discover the replacement listener.
    await page.addInitScript(() => Object.defineProperty(navigator, 'locks', { value: undefined }));
    const now = Date.now();
    await page.clock.install({ time: now });
    await page.clock.pauseAt(now + 10000);
    await join(page, ready);
    await queue(page, page.locator('#document strong'), 'Original listener only');
    await inspect(page);
    await note(page).fill('Private note');
    let submission;
    if (retry) {
      const refreshed = Promise.withResolvers();
      await page.route('**/api/review', route => {
        refreshed.resolve(page.waitForResponse('**/api/document'));
        return route.abort();
      }, { times: 1 });
      await button(preview(page), 'Send review').press('Enter');
      await (await refreshed.promise).finished();
      await expect(page.locator('#review-error')).toContainText(/not confirmed/i);
      submission = await page.locator('#submission-id').textContent();
    }
    await stop();
    await resume(ready.review_id, new URL(ready.url).host);
    const writes = [];
    page.on('request', request => {
      if (request.method() === 'POST') writes.push(request.url());
    });
    const action = button(preview(page), retry ? 'Retry submission' : 'Send review');
    await expect(action).toBeEnabled();
    await action.press('Enter');
    await expect(page.locator('#connection')).toHaveText('Session changed');
    expect(writes).toEqual([]);
    await expect(items(page).locator('.review-body')).toHaveText('Original listener only');
    await expect(note(page)).toHaveValue('Private note');
    if (retry) await expect(page.locator('#submission-id')).toHaveText(submission);
    await expect(action).toBeDisabled();
  });
}

test('warn before leaving and never move private work to a restarted instance on the same port', async ({ page, context, presentation }) => {
  const { present, cli, stop, resume } = presentation;
  const ready = await present(example);
  await join(page, ready);
  await queue(page, page.locator('#document strong'), 'Old instance only');
  const warning = page.waitForEvent('dialog');
  await page.close({ runBeforeUnload: true });
  const dialog = await warning;
  expect(dialog.type()).toBe('beforeunload');
  await dialog.dismiss();
  await stop();
  const reopened = await resume(ready.review_id, new URL(ready.url).host);
  expect(reopened.url).toBe(ready.url);
  await expect(page.locator('#connection')).toHaveText('Session changed', { timeout: 15000 });
  await expect(page.locator('#notice')).toContainText('Review session changed');
  await inspect(page);
  await expect(items(page).locator('.review-body')).toHaveText('Old instance only');
  await expect(button(preview(page), 'Send review')).toBeDisabled();
  const fresh = await context.newPage();
  await join(fresh, reopened);
  await expect(fresh.locator('#drafts')).toBeHidden();
  await inspect(fresh);
  await expect(items(fresh)).toHaveCount(0);
  await expect(note(fresh)).toHaveValue('');
  expect(cli('feedback', ready.review_id)).toMatchObject({ cursor: 0, finished: false, events: [] });
});

test('ordinary serving of a submitted review still posts immediately without a batch', async ({ page, presentation, session }) => {
  const { present, cli, stop } = presentation;
  const ready = await present(example);
  await join(page, ready);
  await inspect(page);
  await note(page).fill('Keep discussing');
  await submit(page);
  await page.goto('about:blank');
  await stop();
  await page.goto(await session.start('127.0.0.1:0', ready.path));
  await expect(page.locator('#connection')).toHaveText('Live');
  await expect(page.locator('#presentation')).toBeHidden();
  await page.locator('#document strong').dblclick();
  await button(page, 'Comment').click();
  await message(page).fill('Immediate question');
  await button(page, 'Post comment').click();
  await expect(page.locator('#cards')).toContainText('Immediate question');
  expect(cli('threads', ready.path).threads).toMatchObject([{ messages: [{ body: 'Immediate question' }] }]);
  expect(cli('feedback', ready.review_id)).toMatchObject({ cursor: 1, finished: false, events: [{ note: 'Keep discussing' }] });
});
