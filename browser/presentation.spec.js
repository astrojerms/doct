const { expect, mergeTests } = require('@playwright/test');
const { createHash, randomBytes } = require('node:crypto');
const { readFileSync, renameSync, writeFileSync } = require('node:fs');
const { join: joinPath } = require('node:path');
const { openLive } = require('./open');
const { test, queue, queueReply, join, inspect, preview, items, note, coverNote, message, sealedBytes, submissionID, submit } = require('./present');
const { button, card, change, expand, useTool } = require('./discussion');
const { test: shared, agentClient } = require('./sharing');

const pending = page => page.locator('#unsent-count');
const storage = page => page.evaluate(() => JSON.stringify([localStorage, sessionStorage]));
const example = 'Use a **shared queue today**.';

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

const sharedPresentation = mergeTests(test, shared.extend({ fileName: 'plan.md' }));
sharedPresentation('private replies distinguish human and agent openers with the same name', async ({ page, presentation, session, tools }) => {
  const { file, cli, start } = session;
  const ready = await presentation.present('queue', { file });
  const { thread: human, document_id } = cli('comment', file, '--quote', 'queue', '--author', 'Scout', '--body', 'Check the queue.');
  const agent = { name: 'Scout', token: randomBytes(32).toString('hex'), grants: [{ document_id, role: 'commenter' }] };
  const act = agentClient(await start([], [agent]), tools.cert, agent.token);
  const { thread: bot } = await act({ op: 'comment', quote: 'queue', start: 0, guard: undefined, body: 'Check the queue.' });
  await join(page, ready);
  const composer = page.locator('#composer');
  const targets = [[human, 'Reply to Scout'], [bot, 'Reply to Agent Scout']];
  for (const [thread, label] of targets) {
    await button(card(page, thread.id), 'Reply').press('Enter');
    await expect(composer.locator('#composer-target')).toContainText(`${label} · open`);
    await message(page).fill('Which part?');
    await button(composer, 'Queue reply').press('Enter');
  }
  await inspect(page);
  const row = thread => page.locator(`#review-items > li[data-thread-id="${thread.id}"]`);
  for (const [thread, label] of targets) await expect(row(thread)).toContainText(`${label} · open`, { useInnerText: true });

  // Recheck the live conversation before renewing a stale private reply.
  cli('reply', file, bot.id, '--author', 'Scout', '--body', 'The second part.');
  const target = row(bot);
  await expect(target.locator('.review-target')).toContainText('Stale');
  await button(target, 'Inspect thread').press('Enter');
  await expect(target.locator('.thread-inspection')).toContainText('Agent Scout: Check the queue.');
  await expect(target.locator('.thread-inspection')).toContainText('Scout: The second part.');
  await expect(target.locator('.thread-inspection')).not.toContainText('Agent Scout: The second part.');
  change(session, 'delete', bot.id, bot.messages[0].id);
  await expect(target.locator('.thread-inspection')).toBeEmpty();
  await button(target, 'Inspect thread').press('Enter');
  await expect(target).toContainText('Reply to Agent Scout · open', { useInnerText: true });
  await expect(target).not.toContainText('Check the queue.');
  change(session, 'delete-thread', bot.id);
  await expect(target).toContainText('Thread unavailable');
  await expect(target).not.toContainText(/Scout|queue|second part/);
  await expect(row(human)).toContainText('Reply to Scout · open');
});

test('a private reply identifies the selected occurrence through recovery and live changes', async ({ page, presentation }) => {
  const { present, cli } = presentation;
  const source = '# A\r\n\r\nCafé: worker and worker.';
  const ready = await present(source);
  const file = ready.path;
  const [first, second] = [14, 25].map(start => cli('comment', file, '--quote', 'worker', '--start', String(start),
    '--author', 'Ada', '--body', 'Why this one?').thread);
  await join(page, ready);
  const composer = page.locator('#composer');
  const visible = { useInnerText: true };
  async function checkOccurrence(root, column) {
    await expect(root).toContainText(`Reply to Ada · open · Line 3, column ${column}`, visible);
    await expect(root.locator('blockquote')).toHaveText('worker');
    await expect(root).not.toContainText(/UTF-8 bytes|sha256:/, visible);
  }
  await button(card(page, first.id), 'Reply').press('Enter');
  await checkOccurrence(composer, 7);
  await button(composer, 'Cancel').press('Enter');
  await button(card(page, second.id), 'Reply').press('Enter');
  await checkOccurrence(composer, 18);
  await message(page).fill('The second one?');
  await inspect(page);
  await expand(preview(page), 'Local recovery');
  await button(preview(page), 'Protect draft').press('Enter');
  const code = page.locator('#recovery-code');
  await expect(code).toBeVisible();
  const secret = await code.textContent();
  page.once('dialog', dialog => dialog.accept());
  await page.reload();
  await expect(page.locator('#connection')).toHaveText('Live');
  await page.locator('#author').fill('Jo');
  await inspect(page);
  await expand(preview(page), 'Local recovery');
  await page.locator('#recovery-input').fill(secret.trim());
  await button(preview(page), 'Restore draft').press('Enter');
  await expect(message(page)).toHaveValue('The second one?');
  await page.keyboard.press('Escape');
  await checkOccurrence(composer, 18);
  await composer.locator('summary').press('Enter');
  await expect(composer).toContainText(second.id, visible);
  await expect(composer).not.toContainText(first.id, visible);
  await expect(composer).toContainText('UTF-8 bytes 25–31', visible);
  await composer.locator('summary').press('Enter');

  writeFileSync(file, `Moved\r\n${source}`);
  await expect(composer).toContainText('multiple matches', visible);
  await expect(composer).not.toContainText('Line 3', visible);
  await expect(button(composer, 'Queue reply')).toBeDisabled();
  cli('reattach', file, second.id, '--quote', 'worker', '--start', '32');
  await expect(composer).toContainText('Line 4, column 18', visible);
  await expect(button(composer, 'Queue reply')).toBeDisabled();
  await button(composer, 'Inspect thread').press('Enter');
  await button(composer, 'Use current thread').press('Enter');
  await button(composer, 'Queue reply').press('Enter');
  await inspect(page);
  await expect(items(page)).toContainText('Reply to Ada · open · Line 4, column 18', visible);
  await submit(page);
  expect(cli('feedback', ready.review_id).events[0].replies).toMatchObject([
    { thread_id: second.id, body: 'The second one?' },
  ]);

  await queueReply(page, second.id, 'Follow-up');
  await inspect(page);
  const row = items(page);
  await row.locator('summary').press('Enter');
  await expect(row).toContainText('Line 4, column 18', visible);
  change({ cli, file }, 'delete-thread', second.id);
  await expect(row).toContainText('Thread unavailable', visible);
  await expect(row).not.toContainText(/worker|Line 4|UTF-8 bytes|Ada/);
  await expect(row).toContainText('Follow-up', visible);
  await expect(button(preview(page), 'Send review')).toBeDisabled();
});

test('a private reply distinguishes the original answer from the passage the discussion moved to', async ({ page, presentation }) => {
  const { cli, present } = presentation;
  const question = '~~~doct-question\nversion: 1\nid: go\nkind: approve\nprompt: Proceed?\n~~~';
  const source = `${question}\n\nCafé: Context and Context`;
  const ready = await present(source);
  const file = ready.path;
  await join(page, ready, 'Lee');
  await button(page, 'Question · Proceed?').press('Enter');
  await page.getByRole('radio', { name: 'No' }).press('Space');
  await button(page, 'Queue answer').press('Enter');
  await button(page, 'Close questions').press('Enter');
  await inspect(page);
  const { thread_ids: [id] } = await submit(page);
  const start = Buffer.byteLength(source) - 'Context'.length;
  const { messages: [opener] } = cli('reattach', file, id, '--quote', 'Context', '--start', String(start)).thread;
  await join(page, ready, 'Sam');
  await button(card(page, id), 'Reply').press('Enter');
  const composer = page.locator('#composer');
  const visible = { useInnerText: true };
  async function checkTarget(root) {
    await expect(root).toContainText('Lee', visible);
    await expect(root).toContainText('Proceed? Stale answer: No', visible);
    await expect(root).toContainText('open', visible);
    await expect(root).toContainText('Discussion moved · Line 8, column 19', visible);
    await expect(root).toContainText('Context', visible);
    await expect(root).not.toContainText(/sha256:|UTF-8 bytes|~~~doct-question/, visible);
    const disclosure = root.getByText('Selection details', { exact: true });
    await disclosure.press('Enter');
    for (const text of [id, opener.id, opener.answer.digest, question, `UTF-8 bytes 0–${Buffer.byteLength(question)}`,
      `UTF-8 bytes ${start}–${Buffer.byteLength(source)}`]) await expect(root).toContainText(text, visible);
  }
  await checkTarget(composer);
  await message(page).fill('Why not?');
  await button(composer, 'Queue reply').press('Enter');
  await inspect(page);
  const row = items(page);
  await checkTarget(row);
  writeFileSync(file, 'Context or Context?');
  await expect(row).toContainText('multiple matches', visible);
  await expect(row).not.toContainText('Line 8', visible);
  await expect(row).toContainText('Stale answer: No', visible);
  await expect(button(page, 'Send review')).toBeDisabled();
  change({ cli, file }, 'delete', id, opener.id);
  await expect(row).not.toContainText(/Proceed\?|answer: No|~~~doct-question/);
  await expect(row).not.toContainText(opener.answer.digest);
  await expect(row).not.toContainText(opener.id);
  await expect(row).toContainText('Why not?');
});

test('privately reconsider three passages by keyboard, then send two in preview order', { tag: '@journey' }, async ({ page, context, presentation, workDir }) => {
  const { present, cli } = presentation;
  const source = '# A\r\n\r\nCafé: worker and worker.';
  const file = joinPath(workDir, 'design notes.md');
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
  await expand(preview(page), 'Cover note');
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
  await expect(rows.locator('.review-target')).toHaveText(['Line 3, column 18', 'Line 3, column 7']);
  await expect(rows.first()).not.toContainText(/UTF-8 bytes|sha256:/, { useInnerText: true });
  await rows.first().locator('summary').press('Enter');
  await expect(rows.first()).toContainText('UTF-8 bytes 25–31', { useInnerText: true });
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

  const receipt = await submit(page);
  const comments = [{ start: 25, quote: 'worker', body: second }, { start: 14, quote: 'worker', body: first }];
  expect(writes).toEqual([`${ready.url}/api/review`]);
  expect(leaks).toEqual([]);
  expect(receipt).toMatchObject({ review_id, document_id, revision, instance: view.instance, cursor: 1 });
  expect(new Set(receipt.thread_ids).size).toBe(2);
  expect(receipt).not.toHaveProperty('reply_ids');
  const feedback = cli('feedback', review_id);
  expect(feedback).toMatchObject({ review_id, document_id, cursor: 1, finished: false, events: [{
    event: 'review.submitted', review_id, document_id, revision, author: 'Jo',
    submission_id: receipt.submission_id, note: cover, comments: comments.map((item, i) => ({ ...item,
      thread_id: receipt.thread_ids[i], end: item.start + 6, stale: false })) }] });
  await expect(card(peer, receipt.thread_ids[0]).locator('.message-body strong')).toHaveText('second');
  await expect(card(peer, receipt.thread_ids[1])).toContainText(first);
  await inspect(page);
  await expect(items(page)).toHaveCount(0);
  await expect(note(page)).toHaveValue('');
  expect(readFileSync(file, 'utf8')).toBe(source);
});

test('send a comment on the second rendered HTML passage and see the agent reply live', { tag: '@journey' },
  async ({ page, presentation, workDir }) => {
    const { present, cli } = presentation;
    const file = joinPath(workDir, 'queue-plan.html');
    const quote = 'café <em>queue</em> today';
    const phrase = 'café queue today';
    const prefix = 'Try ', suffix = ', please.';
    const passage = `<p>${prefix}${quote}${suffix}</p>`;
    const guide = 'https://example.invalid/guide';
    const source = Buffer.from(`<!doctype html>
<html lang="en">
<head><title>Queue plan</title><style>h1 { display: none }</style></head>
<body>
<h1>Queue plan</h1>
${passage}
${passage}
<p><a href="${guide}">Queue guide</a></p>
<img src="https://example.invalid/illustration.png" alt="Queue diagram">
</body>
</html>
`);
    const ready = await present(source, { file });
    const { review_id, document_id } = ready;
    const origin = new URL(ready.url).origin;
    const external = [];
    page.on('request', request => {
      if (new URL(request.url()).origin !== origin) external.push(request.url());
    });
    await join(page, ready);
    const document = page.getByRole('article', { name: 'Document' });
    await expect(document.getByRole('heading', { name: 'Queue plan' })).toBeVisible();
    await expect(document.getByText('Queue guide', { exact: true })).toBeVisible();
    await expect(document.locator('a[href], img')).toHaveCount(0);
    const paragraphs = document.locator('p').filter({ hasText: phrase });
    await expect(paragraphs).toHaveCount(2);
    const target = paragraphs.nth(1);
    await expect(target.locator('em')).toHaveText('queue');

    // Measure the rendered endpoints, then drag across the emphasis with the mouse.
    await target.scrollIntoViewIfNeeded();
    const { left, right, y } = await target.evaluate((paragraph, { prefix, suffix }) => {
      const runs = paragraph.querySelectorAll('span[data-start]');
      const first = runs[0].firstChild, last = runs[runs.length - 1].firstChild;
      const range = new Range();
      range.setStart(first, prefix.length);
      range.setEnd(last, last.length - suffix.length);
      const rect = range.getBoundingClientRect();
      return { left: rect.left, right: rect.right, y: rect.top + rect.height / 2 };
    }, { prefix, suffix });
    await page.mouse.move(left + 1, y);
    await page.mouse.down();
    await page.mouse.move(right - 1, y, { steps: 8 });
    await page.mouse.up();
    expect(await page.evaluate(() => getSelection().toString())).toBe(phrase);

    const body = 'Who owns this queue?';
    await button(page, 'Comment').click();
    await message(page).fill(body);
    await button(page, 'Queue comment').click();
    await inspect(page);
    await expect(items(page).locator('blockquote')).toHaveText([quote]);
    expect(cli('feedback', review_id).events).toEqual([]);
    const receipt = await submit(page);
    const start = source.lastIndexOf(quote);
    const revision = 'sha256:' + createHash('sha256').update(source).digest('hex');
    const feedback = cli('feedback', review_id);
    expect(feedback).toMatchObject({ review_id, document_id, cursor: 1, events: [
      { review_id, document_id, revision, author: 'Jo', submission_id: receipt.submission_id, comments: [
        { thread_id: receipt.thread_ids[0], quote, start, end: start + Buffer.byteLength(quote), body, stale: false },
      ] },
    ] });
    const [{ thread_id, heading }] = feedback.events[0].comments;
    expect(thread_id).toBeTruthy();
    expect(heading || '').toBe('');

    const reply = 'The scheduling team owns it.';
    const inspected = cli('thread', ready.path, thread_id);
    cli('reply', ready.path, thread_id, '--revision', inspected.revision, '--guard',
      inspected.thread.controls[0].guard, '--author', 'Ada', '--body', reply);
    const thread = card(page, thread_id);
    await expect(page.locator('#threads')).toBeHidden();
    await button(page, 'Comments').click();
    await expect(thread).toBeVisible();
    await expect(thread.locator('.message-body')).toHaveText([body, reply]);
    expect(readFileSync(file)).toEqual(source);
    expect(external).toEqual([]);
  });

test('choose an exact current HTML passage in Compare and send it for the new revision', { tag: '@journey' },
  async ({ page, presentation, workDir }) => {
    const { present, cli } = presentation;
    const file = joinPath(workDir, 'compare.html');
    const quote = 'Café: use the new queue <em>today</em>.';
    const updated = Buffer.from(`<h1>Résumé</h1>\n<p>${quote}</p>\n<p>Keep the journal.</p>\n`);
    const ready = await present(updated.toString().replace('the new queue', 'the old queue'), { file });
    await join(page, ready);
    await useTool(page, 'Comparison pass');
    await button(page, 'Mark reviewed').press('Enter');
    await expect(page.locator('#round-baseline')).toContainText('Baseline: available');
    writeFileSync(file, updated);
    const paragraph = page.locator('#document p').filter({ hasText: 'Café:' });
    await expect(paragraph).toHaveText('Café: use the new queue today.');
    await button(page, 'Compare').press('Enter');
    await expect(paragraph.locator('[data-ghost="changed"] del')).toHaveText('old');

    // A native selection across that decoration still cannot start a comment.
    await paragraph.evaluate(node => {
      const runs = node.querySelectorAll('span[data-start]');
      const range = new Range();
      range.setStart(runs[0].firstChild, 0);
      const last = runs[runs.length - 1].firstChild;
      range.setEnd(last, last.length);
      const selection = getSelection();
      selection.removeAllRanges();
      selection.addRange(range);
    });
    await expect(page.locator('#guidance')).toBeVisible();
    await expect(page.locator('#guidance')).toContainText('Cannot use this selection');
    await expect(button(page, 'Comment')).toBeHidden();

    await useTool(page, 'Comment on passage');
    const picker = page.getByRole('dialog', { name: 'Comment on passage' });
    await picker.getByRole('button', { name: /Paragraph Café: use the new queue today\./ }).press('Enter');
    await expect(message(page)).toBeFocused();
    await expect(page.locator('#composer blockquote')).toHaveText(quote);
    const body = 'Does the new queue need a migration?';
    await message(page).fill(body);
    await button(page, 'Queue comment').press('Enter');
    await inspect(page);
    await expect(items(page).locator('blockquote')).toHaveText(quote);

    const receipt = await submit(page);
    const revision = 'sha256:' + createHash('sha256').update(updated).digest('hex');
    const start = updated.indexOf(quote);
    expect(cli('feedback', ready.review_id)).toMatchObject({
      review_id: ready.review_id, document_id: ready.document_id, cursor: 1, events: [{
        event: 'review.submitted', revision, submission_id: receipt.submission_id, comments: [{
          thread_id: receipt.thread_ids[0], quote, start, end: start + Buffer.byteLength(quote), body, stale: false,
        }],
      }],
    });
  });

test('send UTF-8 and CRLF evidence, then review a later revision with a private follow-up', { tag: '@journey' }, async ({ page, context, presentation }) => {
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
  await coverNote(page, hostile);
  await expect(preview(page).locator('img')).toHaveCount(0);
  const receipt = await submit(page);
  const [batch] = cli('feedback', review_id).events;
  expect(batch).toMatchObject({ review_id, document_id: ready.document_id, revision, author: 'Jo',
    submission_id: receipt.submission_id, note: hostile });
  const start = Buffer.byteLength(source.slice(0, source.lastIndexOf(quote)));
  const queueStart = Buffer.byteLength(source.slice(0, source.indexOf('queue')));
  expect(batch.comments).toMatchObject([
    { quote: 'queue', start: queueStart, end: queueStart + 5, body: 'Who owns it?',
      section_start: 0, thread_id: receipt.thread_ids[0] },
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
  // The repeated quote is ambiguous after a save. Inspect its original occurrence again.
  cli('reattach', path, id, '--quote', 'queue', '--start', String(queueStart));
  await expect(thread.locator('.placement')).toHaveText('attached');
  const peer = await context.newPage();
  await join(peer, ready);
  await page.bringToFront();
  const before = readFileSync(`${path}.doct.json`, 'utf8');
  const posts = [];
  page.on('request', req => { if (req.method() === 'POST') posts.push(req); });
  await queueReply(page, id, 'PRIVATE first thought');
  await queue(page, target, 'How large?');
  await queueReply(page, id, 'PRIVATE reconsider this');
  await inspect(page);
  const rows = items(page);
  const followUp = 'Thanks for clarifying.';
  await expect(rows.first()).toContainText(id);
  await expect(rows.first()).toContainText('queue');
  await button(rows.first(), 'Edit').press('Enter');
  await rows.first().getByRole('textbox').fill(followUp);
  await button(rows.first(), 'Save reply').press('Enter');
  await button(rows.last(), 'Remove').press('Enter');
  const cover = 'Please compare the two designs.';
  await coverNote(page, cover);
  await page.keyboard.press('Escape');
  await expect(pending(page)).toContainText('2 unsent');
  await inspect(page);
  await expect(rows.locator('.review-body')).toHaveText([followUp, 'How large?']);
  await expect(note(page)).toHaveValue(cover);
  await expect(thread).not.toContainText(followUp);
  await inspect(peer);
  await expect(items(peer)).toHaveCount(0);
  await expect(note(peer)).toHaveValue('');
  await expect(peer.locator('#drafts')).toBeHidden();
  await peer.keyboard.press('Escape');
  for (const text of [followUp, 'PRIVATE', cover]) {
    expect(await storage(page)).not.toContain(text);
    await expect(peer.locator('body')).not.toContainText(text);
  }
  expect(posts).toEqual([]);
  expect(readFileSync(`${path}.doct.json`, 'utf8')).toBe(before);
  expect(cli('thread', path, id).thread.messages).toMatchObject([{ body: 'Who owns it?' }, { body: 'One per worker.' }]);
  expect(cli('feedback', review_id, '--after', '1')).toMatchObject({ cursor: 1, events: [], finished: false });
  const second = await submit(page);
  expect(posts).toHaveLength(1);
  sealedBytes(posts[0], id, followUp, cover, 'How large?');
  expect(second.submission_id).not.toBe(receipt.submission_id);
  expect(second.revision).not.toBe(revision);
  expect(second).toMatchObject({ cursor: 2, thread_ids: [expect.any(String)], reply_ids: [expect.any(String)] });
  const [reply] = second.reply_ids;
  await expect(card(peer, id)).toContainText(followUp);
  await expect(card(peer, second.thread_ids[0])).toContainText('How large?');
  expect(cli('thread', path, id).thread.messages).toMatchObject([
    { body: 'Who owns it?' }, { body: 'One per worker.' }, { id: reply, author: 'Jo', body: followUp },
  ]);
  await button(page, 'Finish review').click();
  const finish = await submit(page, true);
  await expect(page.locator('#review-state')).toContainText('Review finished');
  expect(cli('feedback', review_id)).toMatchObject({ cursor: 3, finished: true, events: [
    { cursor: 1, revision, comments: [{ stale: true }, { stale: true }] },
    { cursor: 2, revision: second.revision, submission_id: second.submission_id, note: cover,
      replies: [{ index: 0, thread_id: id, message_id: reply, body: followUp, stale: false }],
      comments: [{ thread_id: second.thread_ids[0], body: 'How large?', quote: 'cache', stale: false }] },
    { cursor: 3, event: 'review.finished', submission_id: finish.submission_id, comments: [] },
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
  await coverNote(page, 'Two choices');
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
  const receipt = await submit(page);
  const start = Buffer.byteLength(changed.slice(0, changed.lastIndexOf('queue')));
  expect(receipt.revision).not.toBe(ready.revision);
  expect(cli('feedback', ready.review_id).events).toMatchObject([{ revision: receipt.revision, note: 'Two choices',
    submission_id: receipt.submission_id, comments: [{ start, end: start + 5, quote: 'queue', body: 'Keep it?', stale: false }] }]);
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

  test('keep Send review in view while inspecting a long queue at 320 × 700', { tag: '@journey' }, async ({ page, presentation }) => {
    await page.setViewportSize({ width: 320, height: 700 });
    const { present, cli } = presentation;
    const ready = await present(example);
    const { thread } = cli('comment', ready.path, '--quote', 'queue', '--body', 'Which worker?');
    await join(page, ready);
    const bodies = Array.from({ length: 5 }, (_, i) => `Question ${i + 1}: ${'Which worker owns the queue? '.repeat(3)}Why?`);
    for (const body of bodies) await queueReply(page, thread.id, body);
    await inspect(page);
    const dialog = preview(page);
    const send = button(dialog, 'Send review');
    const queue = dialog.getByRole('list', { name: 'Queued feedback' });
    const rows = items(page);
    await expect(send).toBeInViewport({ ratio: 1 });
    await expect(note(page)).toBeHidden();
    await expect(button(dialog, 'Protect draft')).toBeHidden();
    await expect(dialog.getByText('In memory only')).toBeVisible();
    await expect(rows.last()).not.toBeInViewport();
    await button(rows.last(), 'Edit').press('Enter');
    const field = rows.last().getByRole('textbox', { name: 'Edit reply' });
    await expect(field).toBeFocused();
    await expect(send).toBeDisabled();
    bodies[4] = 'What if this worker stops?';
    await field.fill(bodies[4]);
    await button(rows.last(), 'Save reply').press('Enter');
    expect(await queue.evaluate(el => el.scrollTop)).toBeGreaterThan(0);
    for (const root of [dialog, page.locator('#preview-content')]) {
      expect(await root.evaluate(el => ({
        top: el.scrollTop, width: el.scrollWidth - el.clientWidth, height: el.scrollHeight - el.clientHeight,
      }))).toEqual({ top: 0, width: 0, height: 0 });
    }
    await expect(send).toBeInViewport({ ratio: 1 });
    await button(rows.nth(3), 'Remove').tap();
    bodies.splice(3, 1);
    await expect(rows.locator('.review-body')).toHaveText(bodies);
    const cover = 'Please check ownership.';
    await coverNote(page, cover);
    await dialog.locator('#review-note summary').press('Enter');
    await expect(note(page)).toBeHidden();
    await expect(dialog.getByText(/permanent shared history/)).toBeVisible();
    await expand(dialog, 'Local recovery');
    await expect(send).toBeInViewport({ ratio: 1 });
    await button(dialog, 'Protect draft').press('Enter');
    await expect(page.locator('#recovery-code')).toBeFocused();
    await page.keyboard.press('Escape');
    await expect(button(page, 'Preview review')).toBeFocused();
    await expect(button(page, 'Finish review')).toBeDisabled();
    await inspect(page);
    await expect(note(page)).toHaveValue(cover);
    await expect(rows.locator('.review-body')).toHaveText(bodies);
    await expect(send).toBeInViewport({ ratio: 1 });
    await page.route('**/api/review', route => route.abort(), { times: 1 });
    await send.tap();
    const retry = button(dialog, 'Retry submission');
    await expect(retry).toBeFocused();
    await expect(retry).toBeInViewport({ ratio: 1 });
    await expect(page.locator('#review-error')).toBeInViewport({ ratio: 1 });
    await expect(page.locator('#review-error')).toContainText('Submission not confirmed');
    await expect(note(page)).not.toBeEditable();
    expect(cli('feedback', ready.review_id).events).toEqual([]);
    await retry.press('Enter');
    await expect(dialog).toBeHidden();
    expect(cli('feedback', ready.review_id)).toMatchObject({ finished: false, cursor: 1, events: [
      { note: cover, replies: bodies.map(body => ({ thread_id: thread.id, body })) },
    ] });
  });

  test('reach preview and send controls by touch, including a note without comments', { tag: '@journey' }, async ({ page, presentation }) => {
    const { present, cli } = presentation;
    const ready = await present(example, { title: `Design ${'x'.repeat(90)}` });
    await join(page, ready);
    await useTool(page, 'Search', 'touch');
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
    await expect(send).toBeInViewport({ ratio: 1 });
    for (const selector of ['html', '#presentation', '#review-preview']) {
      expect(await page.locator(selector).evaluate(el => el.scrollWidth - el.clientWidth), selector).toBeLessThanOrEqual(1);
    }
    await send.tap();
    await expect(preview(page)).toBeHidden();
    await button(page, 'Preview review').tap();
    await expect(send).toBeDisabled();
    await coverNote(page, '   ');
    await expect(send).toBeDisabled();
    await coverNote(page, 'No other issues.');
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
      await coverNote(page, 'One batch');
    }
    const requests = [];
    page.on('request', req => {
      if (req.url().endsWith('/api/review')) requests.push(req);
    });
    // Hold the actual POST through the double click, then lose only its acknowledgement.
    const held = Promise.withResolvers();
    await page.route('**/api/review', route => held.resolve(route), { times: 1 });
    await button(preview(page), finish ? 'Confirm finish' : 'Send review').dblclick();
    const route = await held.promise;
    const submission_id = await submissionID(page);
    const response = await route.fetch();
    expect(response.ok()).toBe(true);
    const receipt = await response.json();
    await route.abort();
    await expect(page.locator('#review-error')).toContainText(/not confirmed/i);
    expect(await submissionID(page)).toBe(submission_id);
    if (finish) {
      await expect(page.locator('#review-state')).toContainText('Review finished');
    } else {
      await expect(items(page).locator('.review-body')).toHaveText('Only once');
      await expect(note(page)).toHaveValue('One batch');
      await expect(card(page, receipt.thread_ids[0])).toContainText('Only once');
    }
    expect(requests).toHaveLength(1);
    expect(receipt).toMatchObject({ cursor: 1, finish, submission_id, review_id: ready.review_id,
      document_id: ready.document_id, revision: ready.revision });
    expect(receipt.thread_ids).toHaveLength(finish ? 0 : 1);
    const original = readFileSync(`${ready.path}.doct.json`, 'utf8');
    const retry = page.waitForResponse('**/api/review');
    await button(preview(page), 'Retry submission').click();
    expect(await (await retry).json()).toEqual(receipt);
    await expect(preview(page)).toBeHidden();
    expect(requests).toHaveLength(2);
    const bytes = requests.map(req => sealedBytes(req, submission_id, 'Only once', 'One batch'));
    expect(bytes[1]).toEqual(bytes[0]);
    expect(readFileSync(`${ready.path}.doct.json`, 'utf8')).toBe(original);
    const feedback = cli('feedback', ready.review_id);
    expect(feedback).toMatchObject({ cursor: 1, finished: finish, events: [{
      event: finish ? 'review.finished' : 'review.submitted', submission_id, author: 'Jo', revision: ready.revision,
      comments: finish ? [] : [{ body: 'Only once', quote: 'queue', start: 15, end: 20, thread_id: receipt.thread_ids[0] }],
    }] });
    if (finish) expect(feedback.events[0].note).toBeFalsy();
    else expect(feedback.events[0].note).toBe('One batch');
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
  await coverNote(page, 'PRIVATE note');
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

test('without Web Crypto the review stays editable and never falls back to plaintext', async ({ page, presentation }) => {
  const ready = await presentation.present(example);
  await page.addInitScript(() => Object.defineProperty(crypto, 'subtle', { value: undefined }));
  const writes = [];
  page.on('request', request => {
    if (request.method() === 'POST') writes.push(request.url());
  });
  await join(page, ready);
  await queue(page, page.locator('#document strong'), 'Keep this private');
  await inspect(page);
  await coverNote(page, 'Not in plaintext');
  const send = button(preview(page), 'Send review');
  await send.click();
  await expect(page.locator('#review-error')).toContainText(/encrypt/i);
  await expect(items(page).locator('.review-body')).toHaveText('Keep this private');
  await expect(note(page)).toHaveValue('Not in plaintext');
  await expect(note(page)).toBeEditable();
  await expect(send).toBeEnabled();
  expect(writes).toEqual([]);
  expect(presentation.cli('feedback', ready.review_id)).toMatchObject({ cursor: 0, events: [] });
});

test('only a checked rejection unlocks an uncertain review for editing', async ({ page, presentation }) => {
  const ready = await presentation.present(example);
  await join(page, ready);
  await inspect(page);
  await coverNote(page, 'Private note');
  const requests = [];
  await page.route('**/api/review', route => {
    requests.push(route.request());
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
  await expect(retry).toBeEnabled();
  const originalID = await submissionID(page);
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
  const bytes = requests.map(req => sealedBytes(req, originalID, 'Private note'));
  expect(bytes).toEqual(Array(5).fill(bytes[0]));
  await coverNote(page, 'Shorter');
  const receipt = await submit(page);
  expect(receipt.submission_id).not.toBe(originalID);
  expect(presentation.cli('feedback', ready.review_id).events).toMatchObject([
    { submission_id: receipt.submission_id, note: 'Shorter', comments: [] },
  ]);
});

for (const retry of [false, true]) {
  test(`recover a ${retry ? 'retry' : 'send'} after temporary source loss`, async ({ page, presentation }) => {
    const ready = await presentation.present(example);
    await join(page, ready);
    await inspect(page);
    await coverNote(page, 'Keep this');
    const requests = [];
    await page.route('**/api/review', route => {
      requests.push(route.request());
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
    if (!retry) await coverNote(page, 'Edited');
    await action.click();
    await expect(preview(page)).toBeHidden();
    const bytes = requests.map(req => sealedBytes(req, 'Keep this', 'Edited'));
    if (retry) expect(bytes).toEqual([bytes[0], bytes[0], bytes[0]]);
    else {
      expect(bytes).toHaveLength(2);
      expect(bytes[1]).not.toEqual(bytes[0]);
    }
    expect(presentation.cli('feedback', ready.review_id).events).toMatchObject([
      { note: retry ? 'Keep this' : 'Edited', comments: [] },
    ]);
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
  await coverNote(page, 'Check this carefully');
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

async function pendingInPollingGap(page, ready, retry) {
  // No Web Locks means polling instead of SSE. Hold the next scheduled poll
  // so only an explicit action can discover the replacement listener.
  await page.addInitScript(() => Object.defineProperty(navigator, 'locks', { value: undefined }));
  const now = Date.now();
  await page.clock.install({ time: now });
  await page.clock.pauseAt(now + 10000);
  await join(page, ready, 'Private reviewer');
  await queue(page, page.locator('#document strong'), 'Original listener only');
  await inspect(page);
  await coverNote(page, 'Private note');
  if (!retry) return;
  const refreshed = Promise.withResolvers();
  await page.route('**/api/review', route => {
    refreshed.resolve(page.waitForResponse('**/api/document'));
    return route.abort();
  }, { times: 1 });
  await button(preview(page), 'Send review').press('Enter');
  await (await refreshed.promise).finished();
  await expect(page.locator('#review-error')).toContainText(/not confirmed/i);
  return submissionID(page);
}

test('do not reuse an edited article seen only during submission preflight', async ({ page, presentation }) => {
  const ready = await presentation.present(example);
  const snapshots = [];
  page.on('response', response => {
    if (response.url() === `${ready.url}/api/document`) snapshots.push(response);
  });
  await pendingInPollingGap(page, ready, false);
  writeFileSync(ready.path, 'Use a **revised plan**.');
  await button(preview(page), 'Send review').press('Enter');
  await expect(page.locator('#document strong')).toHaveText('revised plan');
  await expect(page.locator('#review-error')).toContainText(/Document changed/i);
  const [original, probe, refresh] = snapshots;
  const key = original.headers()['doct-article'];
  expect(key).toBeTruthy();
  expect(probe.request().headers()['doct-article']).toBe(key);
  expect(probe.headers()['doct-article']).not.toBe(key);
  expect(refresh.request().headers()['doct-article']).toBe(key);
  expect((await refresh.json()).html).toContain('revised plan');
  expect(presentation.cli('feedback', ready.review_id)).toMatchObject({ cursor: 0, events: [] });
});

for (const retry of [false, true]) {
  test(`protect a ${retry ? 'retry' : 'send'} when the listener changes after preflight`, { tag: '@journey' }, async ({ page, presentation }) => {
    const { present, stop, resume, cli } = presentation;
    const ready = await present(example);
    const writes = [];
    page.on('request', req => {
      if (req.method() === 'POST') writes.push(req);
    });
    const submission = await pendingInPollingGap(page, ready, retry);
    const held = Promise.withResolvers();
    await page.route('**/api/document', route => held.resolve(route), { times: 1 });
    await button(preview(page), retry ? 'Retry submission' : 'Send review').press('Enter');
    const route = await held.promise;
    const response = await route.fetch();
    expect(response.ok()).toBe(true);
    const key = route.request().headers()['doct-article'];
    expect(key).toBeTruthy();
    expect(response.headers()['doct-article']).toBe(key);
    expect(await response.json()).not.toHaveProperty('html');
    const id = await submissionID(page);
    if (retry) expect(id).toBe(submission);

    // Only release the original listener's valid response once the port is reused.
    await stop();
    const reopened = await resume(ready.review_id, new URL(ready.url).host);
    expect(reopened.url).toBe(ready.url);
    // Read the replacement's real rejection before the client disconnects and
    // Chromium drops the response body from its network inspector.
    const post = Promise.withResolvers();
    await page.route('**/api/review', route => post.resolve(route), { times: 1 });
    await route.fulfill({ response });
    const review = await post.promise;
    const rejected = await review.fetch({ maxRedirects: 0 });
    expect(rejected.status()).toBe(409);
    const bytes = sealedBytes(review.request(), id, 'Original listener only', 'Private note', 'Private reviewer', 'queue');
    expect(await rejected.json()).not.toHaveProperty('code');
    await review.fulfill({ response: rejected });
    await expect(page.locator('#connection')).toHaveText('Session changed');
    expect(writes).toHaveLength(retry ? 2 : 1);
    if (retry) expect(writes[0].postDataBuffer()).toEqual(bytes);
    await expect(items(page).locator('.review-body')).toHaveText('Original listener only');
    await expect(note(page)).toHaveValue('Private note');
    if (retry) expect(await submissionID(page)).toBe(submission);
    expect(cli('feedback', ready.review_id)).toMatchObject({ cursor: 0, finished: false, events: [] });
  });

  test(`verify the binding before ${retry ? 'retry' : 'send'} in a polling gap`, async ({ page, presentation }) => {
    const { present, stop, resume } = presentation;
    const ready = await present(example);
    const submission = await pendingInPollingGap(page, ready, retry);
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
    if (retry) expect(await submissionID(page)).toBe(submission);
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
  await coverNote(page, 'Keep discussing');
  await submit(page);
  await page.goto('about:blank');
  await stop();
  await openLive(page, await session.start('127.0.0.1:0', ready.path));
  await expect(page.locator('#presentation')).toBeHidden();
  await page.locator('#document strong').dblclick();
  await button(page, 'Comment').click();
  await message(page).fill('Immediate question');
  await button(page, 'Post comment').click();
  await expect(page.locator('#cards')).toContainText('Immediate question');
  await button(page, 'Reply').click();
  await message(page).fill('Immediate reply');
  await button(page, 'Post reply').click();
  await expect(page.locator('#cards')).toContainText('Immediate reply');
  expect(cli('threads', ready.path).threads).toMatchObject([
    { messages: [{ body: 'Immediate question' }, { body: 'Immediate reply' }] },
  ]);
  expect(cli('feedback', ready.review_id)).toMatchObject({ cursor: 1, finished: false, events: [{ note: 'Keep discussing' }] });
});
