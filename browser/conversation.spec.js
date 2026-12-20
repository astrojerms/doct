const { expect } = require('@playwright/test');
const { readFileSync, writeFileSync } = require('node:fs');
const { join: joinPath } = require('node:path');
const { button, card, change, message: entry, expand } = require('./discussion');
const { test, queue, queueReply, join, inspect, preview, items, note, coverNote, message, sealedBytes, submissionID, submit } = require('./present');

const source = 'One writer per worker.\n\nCafé: use a **shared queue today**.';
const status = page => page.locator('#recovery-status');
const error = page => page.locator('#recovery-error');
const send = page => button(preview(page), 'Send review');
const retry = page => button(preview(page), 'Retry submission');
const saved = page => expect(status(page)).toContainText('Saved locally');

async function protect(page) {
  await expand(preview(page), 'Local recovery');
  await button(preview(page), 'Protect draft').press('Enter');
  await saved(page);
  const field = page.locator('#recovery-code');
  await expect(field).toBeVisible();
  const code = (await field.textContent()).trim();
  expect(code.length).toBeGreaterThan(32);
  return code;
}

async function reload(page, reviewer = 'Jo') {
  const leave = dialog => dialog.accept();
  page.on('dialog', leave);
  try {
    await page.reload();
  } finally {
    page.off('dialog', leave);
  }
  await expect(page.locator('#connection')).toHaveText('Live');
  await page.locator('#author').fill(reviewer);
  await inspect(page);
  await expect(items(page)).toHaveCount(0);
  await expect(note(page)).toHaveValue('');
  await expect(message(page)).toHaveValue('');
}

async function unlock(page, code) {
  await expand(preview(page), 'Local recovery');
  const input = page.locator('#recovery-input');
  await expect(input).toBeEditable();
  await input.fill(code);
  await button(preview(page), 'Restore draft').press('Enter');
}

async function refused(page, code) {
  await unlock(page, code);
  await expect(error(page)).toContainText(/could not unlock/i);
  await expect(items(page)).toHaveCount(0);
  await expect(note(page)).toHaveValue('');
  await expect(message(page)).toHaveValue('');
  await expect(retry(page)).toBeHidden();
}

async function discard(page) {
  await button(preview(page), 'Discard draft').press('Enter');
  await page.locator('#confirm-discard').press('Enter');
  await expect(status(page)).toContainText('In memory');
  await expect(items(page)).toHaveCount(0);
  await expect(note(page)).toHaveValue('');
}

async function region(page, rect) {
  await button(page, 'Artifacts').press('Enter');
  await page.locator('#artifact-list button[data-kind="region"]').press('Enter');
  const form = page.locator('#region-form');
  for (const [key, value] of Object.entries(rect)) await form.locator(`[name="${key}"]`).fill(String(value));
  await button(form, 'Use region').press('Enter');
}

function observePosts(page) {
  const posts = [];
  page.on('request', request => { if (request.method() === 'POST') posts.push(request); });
  return posts;
}

test('recover a private composition and an unfinished edit without sharing either', { tag: '@journey' },
  async ({ page, context, presentation, workDir }) => {
    const { present, cli } = presentation;
    const file = joinPath(workDir, 'plan.md');
    writeFileSync(joinPath(workDir, 'panel.svg'), '<svg width="80" height="100"><rect width="40" height="100"/></svg>');
    const design = source + '\n\n![Panel](panel.svg)';
    const ready = await present(design, { file, assets: ['panel.svg'] });
    const { id } = cli('comment', file, '--quote', 'writer', '--author', 'Ada', '--body', 'One owner?').thread;
    const before = readFileSync(`${file}.doct.json`, 'utf8');
    const author = 'Jo-Reviewer';
    const requests = [];
    page.on('request', request => requests.push(request));
    const posts = observePosts(page);
    await join(page, ready, author);
    await button(card(page, id), 'Reply').press('Enter');
    const first = 'PRIVATE how does it fail over?';
    await message(page).fill(first);
    await inspect(page);
    await expect(status(page)).toContainText('In memory');
    const initial = await context.storageState({ indexedDB: true });
    expect(initial.origins.some(origin => origin.indexedDB?.some(db =>
      db.stores.some(store => store.records.length)))).toBe(false);
    const code = await protect(page);
    await reload(page, author.toLowerCase());
    await refused(page, code);
    await reload(page, author);
    await refused(page, (code[0] === 'A' ? 'B' : 'A') + code.slice(1));
    await unlock(page, code);
    await saved(page);
    await page.keyboard.press('Escape');
    await expect(message(page)).toHaveValue(first);
    await expect(page.locator('#composer blockquote')).toHaveText('writer');
    const composer = page.locator('#composer');
    await expect(composer).toContainText('Reply to Ada', { useInnerText: true });
    await expect(composer).not.toContainText(id, { useInnerText: true });
    await composer.locator('summary').press('Enter');
    await expect(composer).toContainText(id, { useInnerText: true });
    await button(page, 'Queue reply').press('Enter');
    const question = 'PRIVATE how many readers?';
    await queue(page, page.locator('#document strong'), question);
    await queueReply(page, id, 'PRIVATE remove this');
    const second = 'PRIVATE and on restart?';
    await queueReply(page, id, second);
    const rect = { x: 5000, y: 0, width: 5000, height: 10000 };
    await region(page, rect);
    const image = 'PRIVATE is this the standby?';
    await message(page).fill(image);
    await button(page, 'Queue comment').press('Enter');
    await inspect(page);
    const rows = items(page);
    await button(rows.nth(2), 'Remove').press('Enter');
    const cover = 'PRIVATE consider failover';
    await coverNote(page, cover);
    await button(rows.nth(2), 'Edit').press('Enter');
    const edit = rows.nth(2).getByRole('textbox');
    const revision = 'PRIVATE what prevents a second writer on restart?';
    await edit.fill(revision);
    await saved(page);

    const peer = await context.newPage();
    await join(peer, ready, author);
    await expect(peer.locator('#drafts')).toBeHidden();
    await inspect(peer);
    await expect(items(peer)).toHaveCount(0);
    await expect(note(peer)).toHaveValue('');
    await expect(peer.locator('body')).not.toContainText('PRIVATE');
    await expect(peer.locator('#recovery-code')).toBeHidden();
    await peer.close();
    const state = await context.storageState({ indexedDB: true });
    const databases = state.origins.find(origin => origin.origin === ready.url).indexedDB;
    expect(databases.some(db => db.stores.some(store => store.records.length))).toBe(true);
    const browser = await page.evaluate(() => JSON.stringify([localStorage, sessionStorage, history.state, location.href]));
    const stored = JSON.stringify(databases);
    for (const text of [author, id, ready.review_id, ready.document_id, 'PRIVATE', code]) {
      expect(stored.includes(text)).toBe(false);
    }
    expect(browser.includes(code) || browser.includes('PRIVATE')).toBe(false);
    expect(readFileSync(`${file}.doct.json`, 'utf8')).toBe(before);
    expect(cli('feedback', ready.review_id).events).toEqual([]);

    await reload(page, author);
    await unlock(page, code);
    await expect(edit).toHaveValue(revision);
    await expect(send(page)).toBeDisabled();
    await button(rows.nth(2), 'Cancel edit').press('Enter');
    await expect(rows.locator('.review-body')).toHaveText([first, question, second, image]);
    await expect(rows.locator('blockquote')).toHaveText(['writer', 'queue', 'writer', '![Panel](panel.svg)']);
    await expect(rows.nth(3).locator('.review-target')).toContainText('x=5000');
    await expect(rows.first()).toContainText('Reply to Ada · open · Line 1, column 5', { useInnerText: true });
    await expect(rows.first()).not.toContainText(id, { useInnerText: true });
    await expect(preview(page)).not.toContainText(/UTF-8 byte|sha256:|SHA-256/, { useInnerText: true });
    await rows.first().locator('summary').press('Enter');
    await expect(rows.first()).toContainText(id, { useInnerText: true });
    await expect(rows.first()).toContainText('UTF-8 bytes 4–10', { useInnerText: true });
    await rows.nth(3).locator('summary').press('Enter');
    await expect(rows.nth(3)).toContainText('SHA-256', { useInnerText: true });
    await expect(note(page)).toHaveValue(cover);
    await button(rows.nth(2), 'Edit').press('Enter');
    await edit.fill(revision);
    await button(rows.nth(2), 'Save reply').press('Enter');
    await saved(page);
    expect(posts).toHaveLength(0);
    const receipt = await submit(page);
    expect(posts).toHaveLength(1);
    sealedBytes(posts[0], code, first, question, revision, image, cover, id);
    for (const request of requests) {
      const metadata = request.url() + JSON.stringify(request.headers());
      expect(metadata.includes(code) || metadata.includes('PRIVATE')).toBe(false);
    }
    expect(receipt).toMatchObject({ cursor: 1, thread_ids: [expect.any(String), expect.any(String)],
      reply_ids: [expect.any(String), expect.any(String)] });
    const [a, b] = receipt.reply_ids;
    expect(new Set([...receipt.thread_ids, a, b]).size).toBe(4);
    const start = Buffer.byteLength(design.slice(0, design.indexOf('queue')));
    expect(cli('feedback', ready.review_id, '--asset', 'panel.svg')).toMatchObject({ cursor: 1, events: [{
      author, note: cover, submission_id: receipt.submission_id, comments: [
        { body: question, quote: 'queue', start, thread_id: receipt.thread_ids[0] },
        { body: image, thread_id: receipt.thread_ids[1], target: { kind: 'region', rect }, stale: false },
      ], replies: [
        { index: 0, thread_id: id, message_id: a, body: first, stale: false },
        { index: 2, thread_id: id, message_id: b, body: revision, stale: false },
      ],
    }] });
    expect(cli('thread', file, id).thread.messages).toMatchObject([
      { body: 'One owner?' }, { id: a, author, body: first }, { id: b, author, body: revision },
    ]);
    await inspect(page);
    await expect(status(page)).toContainText('In memory');
    await refused(page, code);
    expect(readFileSync(file, 'utf8')).toBe(design);
  });

test('a blank Unicode cover note stays editable and recoverable alongside a valid comment', async ({ page, presentation }) => {
  const { present, cli } = presentation;
  const ready = await present(source);
  const posts = observePosts(page);
  await join(page, ready);
  await queue(page, page.locator('#document strong'), 'Why shared?');
  await inspect(page);
  const code = await protect(page);
  await coverNote(page, '\u0085');
  await saved(page);
  await expect(send(page)).toBeDisabled();
  await expect(page.locator('#review-error')).toContainText(/nonblank note/i);
  await expect(note(page)).toBeEditable();

  await reload(page);
  await unlock(page, code);
  await expect(note(page)).toHaveValue('\u0085');
  await expect(note(page)).toBeEditable();
  await expect(items(page).locator('.review-body')).toHaveText('Why shared?');
  await expect(send(page)).toBeDisabled();
  await expect(retry(page)).toBeHidden();
  expect(posts).toHaveLength(0);
  expect(cli('feedback', ready.review_id)).toMatchObject({ cursor: 0, events: [] });

  const corrected = '\u0085Consider overload\u0085';
  await coverNote(page, corrected);
  const receipt = await submit(page);
  expect(posts).toHaveLength(1);
  expect(cli('feedback', ready.review_id)).toMatchObject({ cursor: 1, events: [
    { submission_id: receipt.submission_id, note: corrected, comments: [{ body: 'Why shared?' }] },
  ] });
});

test('use server whitespace rules for the reviewer, queued bodies and unfinished edits', async ({ page, presentation }) => {
  const { present, cli } = presentation;
  const ready = await present(source);
  const { id } = cli('comment', ready.path, '--quote', 'writer', '--body', 'Owner?').thread;
  const posts = observePosts(page);
  const blank = '\u2003\u0085\u00a0';
  await join(page, ready, blank);
  await button(page, 'Preview review').press('Enter');
  await expect(preview(page)).toBeHidden();
  await expect(page.locator('#notice')).toContainText(/reviewer name/i);
  await expect(page.locator('#author')).toBeFocused();

  // U+FEFF, unlike U+0085, is not Unicode White_Space. Keep both
  // characters verbatim when they occur in otherwise valid input.
  const author = '\ufeff';
  await page.locator('#author').fill(author);
  await page.locator('#document strong').dblclick();
  await button(page, 'Comment').click();
  await message(page).fill(blank);
  await button(page, 'Queue comment').press('Enter');
  await expect(message(page)).toBeEditable();
  await expect(page.locator('#notice')).toContainText(/nonblank message/i);
  const body = '\u0085Which writer?\u0085';
  await message(page).fill(body);
  await button(page, 'Queue comment').press('Enter');
  await button(card(page, id), 'Reply').press('Enter');
  await message(page).fill(blank);
  await button(page, 'Queue reply').press('Enter');
  await expect(message(page)).toBeEditable();
  await message(page).fill('First reply');
  await button(page, 'Queue reply').press('Enter');
  await inspect(page);
  const code = await protect(page);
  const row = items(page).last();
  const edit = row.getByRole('textbox');
  await button(row, 'Edit').press('Enter');
  await edit.fill(blank);
  await expect(button(row, 'Save reply')).toBeDisabled();
  await saved(page);

  await reload(page, author);
  await unlock(page, code);
  await expect(edit).toHaveValue(blank);
  await expect(button(row, 'Save reply')).toBeDisabled();
  await expect(send(page)).toBeDisabled();
  expect(posts).toHaveLength(0);
  const reply = '\ufeff';
  await edit.fill(reply);
  await button(row, 'Save reply').press('Enter');
  await coverNote(page, '\ufeff');
  await submit(page);
  expect(posts).toHaveLength(1);
  expect(cli('feedback', ready.review_id)).toMatchObject({ cursor: 1, events: [
    { author, note: '\ufeff', comments: [{ body }], replies: [{ thread_id: id, body: reply }] },
  ] });
});

test('a restored reply requires its own inspection after same-revision reattachment', async ({ page, presentation }) => {
  const { present, cli } = presentation;
  const ready = await present(source);
  const { id } = cli('comment', ready.path, '--quote', 'writer', '--body', 'What about readers?').thread;
  await join(page, ready);
  await queueReply(page, id, 'First reply');
  await queueReply(page, id, 'Second reply');
  await inspect(page);
  const code = await protect(page);
  await reload(page);
  cli('reattach', ready.path, id, '--quote', 'worker');
  await expect(card(page, id).locator('blockquote').first()).toHaveText('worker');
  await unlock(page, code);
  const rows = items(page);
  await expect(rows.locator('.review-target')).toHaveText([/Stale/, /Stale/]);
  await expect(send(page)).toBeDisabled();
  await button(rows.first(), 'Inspect thread').press('Enter');
  await expect(rows.first().locator('.thread-inspection')).toContainText('What about readers?');
  await expect(rows.first()).toContainText('worker');
  await button(rows.first(), 'Use current thread').press('Enter');
  await expect(rows.first().locator('.review-target')).not.toContainText('Stale');
  await expect(rows.last().locator('.review-target')).toContainText('Stale');
  await expect(send(page)).toBeDisabled();
  await button(rows.last(), 'Remove').press('Enter');
  const receipt = await submit(page);
  expect(receipt).toMatchObject({ revision: ready.revision, thread_ids: [], reply_ids: [expect.any(String)] });
  expect(cli('feedback', ready.review_id).events).toMatchObject([{ comments: [], replies: [
    { index: 0, thread_id: id, body: 'First reply', message_id: receipt.reply_ids[0] },
  ] }]);
});

test('restored passages, replies and notes each need review after an unrelated save', async ({ page, presentation }) => {
  const { present, cli } = presentation;
  const ready = await present(source);
  const { id } = cli('comment', ready.path, '--quote', 'writer', '--body', 'Owner?').thread;
  await join(page, ready);
  await queue(page, page.locator('#document strong'), 'Why shared?');
  await queueReply(page, id, 'Which worker?');
  await inspect(page);
  await coverNote(page, 'Two questions');
  const code = await protect(page);
  await reload(page);
  writeFileSync(ready.path, source + '\n\nAdditional context.');
  await expect(page.locator('#document')).toContainText('Additional context.');
  await unlock(page, code);
  const rows = items(page);
  await expect(rows.locator('.review-target')).toHaveText([/Stale/, /Stale/]);
  await expect(note(page)).toHaveValue('Two questions');
  await button(rows.first(), 'Reselect').press('Enter');
  await page.locator('#document strong').dblclick();
  await button(page, 'Use selection').click();
  await expect(send(page)).toBeDisabled();
  await button(rows.last(), 'Inspect thread').press('Enter');
  await button(rows.last(), 'Use current thread').press('Enter');
  await expect(send(page)).toBeDisabled();
  expect(cli('feedback', ready.review_id).events).toEqual([]);
  await button(preview(page), 'Use latest revision for note').press('Enter');
  const receipt = await submit(page);
  expect(receipt.revision).not.toBe(ready.revision);
  expect(cli('feedback', ready.review_id).events).toMatchObject([{ note: 'Two questions',
    comments: [{ quote: 'queue', body: 'Why shared?' }], replies: [{ index: 1, thread_id: id, body: 'Which worker?' }] }]);
});

test('resuming with a changed image invalidates both the region and a reply to it', async ({ page, context, presentation, workDir }) => {
  const { present, stop, resume, cli } = presentation;
  const file = joinPath(workDir, 'design.md');
  const panel = joinPath(workDir, 'panel.svg');
  const drawing = width => `<svg width="240" height="80"><rect width="${width}" height="80"/></svg>`;
  writeFileSync(panel, drawing(120));
  const assets = ['panel.svg'];
  const ready = await present('![Panel](panel.svg)', { file, assets });
  await join(page, ready);
  const rect = { x: 0, y: 0, width: 4000, height: 10000 };
  await region(page, rect);
  await message(page).fill('Left panel');
  await button(page, 'Queue comment').press('Enter');
  await inspect(page);
  const { thread_ids: [id] } = await submit(page);
  await queueReply(page, id, 'Same area?');
  await region(page, { ...rect, x: 6000 });
  await message(page).fill('Right panel');
  await button(page, 'Queue comment').press('Enter');
  await inspect(page);
  const code = await protect(page);
  await page.close();
  await stop();
  writeFileSync(panel, drawing(180));
  const resumed = await resume(ready.review_id, new URL(ready.url).host, assets);
  expect(resumed).toMatchObject({ url: ready.url, revision: ready.revision, document_id: ready.document_id });
  const fresh = await context.newPage();
  await join(fresh, resumed);
  await inspect(fresh);
  await unlock(fresh, code);
  await expect(items(fresh)).toHaveCount(0);
  await button(preview(fresh), 'Use this session').press('Enter');
  const rows = items(fresh);
  await expect(rows.locator('.review-body')).toHaveText(['Same area?', 'Right panel']);
  await expect(rows.locator('.review-target')).toHaveText([/Stale/, /Stale/]);
  await expect(send(fresh)).toBeDisabled();
  await button(rows.first(), 'Remove').press('Enter');
  await expect(send(fresh)).toBeDisabled();
  await button(rows.first(), 'Reselect').press('Enter');
  await region(fresh, { ...rect, x: 5000 });
  await submit(fresh);
  const { events } = cli('feedback', ready.review_id, '--asset', 'panel.svg');
  expect(events).toMatchObject([
    { cursor: 1, comments: [{ thread_id: id, stale: true }] },
    { cursor: 2, comments: [{ body: 'Right panel', stale: false, target: { rect: { ...rect, x: 5000 } } }] },
  ]);
  expect(events[0].comments[0].target.image.sha256).not.toBe(events[1].comments[0].target.image.sha256);
  expect(cli('thread', file, id).thread.messages).toMatchObject([{ body: 'Left panel' }]);
});

test('catch up on replies once without moving the reviewer out of another draft', { tag: '@journey' },
  async ({ page, presentation }) => {
    const { present, cli } = presentation;
    const ready = await present(source);
    const file = ready.path;
    const { id } = cli('comment', file, '--author', 'Jo', '--quote', 'writer', '--body', 'Who owns it?').thread;
    const other = cli('comment', file, '--author', 'Max', '--quote', 'worker', '--body', 'Another question').thread;
    const reply = (thread, body) => cli('reply', file, thread, '--author', 'Ada', '--body', body).thread.messages.at(-1);
    reply(id, 'Initial answer');
    await join(page, ready);
    const host = page.locator('#host-status');
    const alert = page.locator('#reply-alert');
    const jump = button(page, 'Go to reply');
    const originalTitle = await page.title();
    await expect(host).toContainText(/Manual.*Check my doct review/);
    await expect(jump).toBeHidden();
    await button(card(page, other.id), 'Reply').press('Enter');
    const text = 'PRIVATE still writing';
    await message(page).fill(text);
    await message(page).press('ArrowLeft');
    const caret = () => message(page).evaluate(el => [el.selectionStart, el.selectionEnd]);
    const position = await caret();

    // A real read outage coalesces two relevant replies, an unrelated one and our own write.
    const drop = route => route.abort();
    await page.route('**/api/document', drop);
    reply(other.id, 'Not addressed to Jo');
    await expect(page.locator('#connection')).toHaveText('Retrying');
    await expect(host).toContainText(/No live connection/);
    await expect(host).not.toContainText('Check my doct review');
    const first = reply(id, 'The first new answer');
    cli('reply', file, id, '--author', 'Jo', '--body', 'My own contribution');
    const second = reply(id, 'The second new answer');
    await page.unroute('**/api/document', drop);
    await expect(page.locator('#connection')).toHaveText('Live');
    await expect(alert).toHaveRole('status');
    await expect(alert).toBeVisible();
    await expect(alert).toHaveText('2 new replies');
    await expect(page).toHaveTitle(/^\(2\) /);
    await expect(message(page)).toBeFocused();
    await expect(message(page)).toHaveValue(text);
    expect(await caret()).toEqual(position);
    change({ cli, file }, 'edit', id, second.id, 'Corrected answer');
    const destination = entry(card(page, id), second.id);
    await expect(destination).toContainText('Corrected answer');
    await expect(alert).toHaveText('2 new replies');
    change({ cli, file }, 'delete', id, first.id);
    await expect(alert).toHaveText('1 new reply');
    await expect(page).toHaveTitle(/^\(1\) /);
    await expect(message(page)).toBeFocused();
    await jump.press('Enter');
    await expect(destination).toBeFocused();
    await expect(destination).toHaveAttribute('aria-current', 'true');
    await expect(page).toHaveTitle(originalTitle);
    await expect(jump).toBeHidden();
    await expect(message(page)).toHaveValue(text);
    // Updating the other thread also invalidated the draft's original guard.
    await expect(button(page, 'Queue reply')).toBeDisabled();
    await button(page.locator('#composer'), 'Inspect thread').press('Enter');
    await expect(page.locator('#reply-inspection')).toContainText('Not addressed to Jo');
    await button(page.locator('#composer'), 'Use current thread').press('Enter');
    await button(page, 'Queue reply').press('Enter');
    await inspect(page);
    await expect(items(page)).toContainText(other.id);
    await submit(page);
    await expect(card(page, other.id)).toContainText(text);
    await expect(jump).toBeHidden();
    expect(cli('feedback', ready.review_id).events).toMatchObject([{ replies: [{ thread_id: other.id, body: text }] }]);
  });

test('alert a reviewer who participated only by suggesting an edit', { tag: '@journey' },
  async ({ page, presentation }) => {
    const { present, cli } = presentation;
    const ready = await present(source);
    const { id } = cli('comment', ready.path, '--author', 'Max', '--quote', 'writer', '--body', 'What role?').thread;
    await join(page, ready);
    const thread = card(page, id);
    await button(thread, 'Suggest edit').press('Enter');
    const form = page.locator('#collaborate');
    await form.getByLabel('Replacement').fill('coordinator');
    await button(form, 'Suggest edit').press('Enter');
    await expect(thread.locator('.added-text')).toHaveText('coordinator');
    const { thread: answered } = cli('reply', ready.path, id, '--author', 'Ada', '--body', 'The coordinator owns writes.');
    await expect(page.locator('#reply-alert')).toHaveText('1 new reply');
    await expect(page).toHaveTitle(/^\(1\) /);
    await button(page, 'Go to reply').press('Enter');
    await expect(entry(thread, answered.messages.at(-1).id)).toBeFocused();
    await expect(page.locator('#reply-alert')).toBeEmpty();
  });

test('review requests and responses on my thread are not ordinary reply alerts', { tag: '@journey' },
  async ({ page, presentation }) => {
    const { present, cli } = presentation;
    const ready = await present(source);
    const { path, revision } = ready;
    const { id } = cli('comment', path, '--author', 'Jo', '--quote', 'worker', '--body', 'One per worker?').thread;
    await join(page, ready);
    const title = await page.title();
    const thread = card(page, id);
    const alert = page.locator('#reply-alert');
    const request = cli('request', path, id, '--author', 'Max', '--to', 'Ada', '--body', 'Check ownership?');
    const question = request.thread.messages.at(-1);
    await expect(entry(thread, question.id)).toContainText('Review request to Ada');
    await expect(alert).toBeEmpty();
    const evidence = 'One writer per worker.';
    const approval = cli('approve', path, question.id, '--author', 'Ada', '--revision', revision, '--body', evidence);
    await expect(entry(thread, approval.thread.messages.at(-1).id)).toContainText(evidence);
    await expect(alert).toBeEmpty();
    await expect(page).toHaveTitle(title);
    const reply = cli('reply', path, id, '--author', 'Ada', '--body', evidence).thread.messages.at(-1);
    await expect(alert).toHaveText('1 new reply');
    await button(page, 'Go to reply').press('Enter');
    await expect(entry(thread, reply.id)).toBeFocused();
  });

test('a private reply survives peer finish without becoming an immediate reply draft', async ({ page, context, presentation }) => {
  const { present, cli } = presentation;
  const ready = await present(source);
  const { id } = cli('comment', ready.path, '--quote', 'writer', '--body', 'Who?').thread;
  await join(page, ready);
  await queueReply(page, id, 'Do not post this');
  await inspect(page);
  const code = await protect(page);
  const peer = await context.newPage();
  await join(peer, ready, 'Lee');
  await button(peer, 'Finish review').press('Enter');
  await submit(peer, true);
  await expect(page.locator('#review-state')).toContainText('Review finished');
  await expect(send(page)).toBeDisabled();
  await reload(page);
  await page.keyboard.press('Escape');
  await expect(page.locator('#drafts')).toBeHidden();
  await button(card(page, id), 'Reply now').press('Enter');
  await message(page).fill('Ordinary discussion');
  await reload(page);
  const drafts = page.locator('#drafts');
  await expect(drafts).toContainText('Ordinary discussion');
  await expect(drafts).not.toContainText('Do not post this');
  await unlock(page, code);
  await expect(items(page).locator('.review-body')).toHaveText('Do not post this');
  await expect(send(page)).toBeDisabled();
  await discard(page);
  await reload(page);
  await refused(page, code);
  await page.keyboard.press('Escape');
  await button(drafts, 'Restore draft').press('Enter');
  await expect(message(page)).toHaveValue('Ordinary discussion');
  await button(page, 'Post reply').press('Enter');
  await expect(card(page, id)).toContainText('Ordinary discussion');
  expect(cli('thread', ready.path, id).thread.messages).toMatchObject([{ body: 'Who?' }, { body: 'Ordinary discussion' }]);
  expect(cli('feedback', ready.review_id)).toMatchObject({ cursor: 1, events: [{ event: 'review.finished', author: 'Lee' }] });
});

test('a competing save blocks a stale send and discard but preserves both tabs’ work', async ({ page, context, presentation }) => {
  const ready = await presentation.present(source);
  await join(page, ready);
  await inspect(page);
  await coverNote(page, 'First draft');
  const code = await protect(page);
  const newer = await context.newPage();
  await join(newer, ready);
  await inspect(newer);
  await unlock(newer, code);
  await expect(note(newer)).toHaveValue('First draft');
  await coverNote(newer, 'Other tab saved this');
  await saved(newer);
  const posts = observePosts(page);
  await send(page).press('Enter');
  await expect(error(page)).toContainText(/conflict/i);
  await expect(status(page)).toContainText('Unsaved');
  await expect(note(page)).toHaveValue('First draft');
  await coverNote(page, 'Keep this in the original tab');
  await expect(error(page)).toContainText(/conflict/i);
  await button(preview(page), 'Discard draft').press('Enter');
  await page.locator('#confirm-discard').press('Enter');
  await expect(error(page)).toContainText(/conflict/i);
  await expect(note(page)).toHaveValue('Keep this in the original tab');
  await reload(newer);
  await unlock(newer, code);
  await expect(note(newer)).toHaveValue('Other tab saved this');
  await discard(newer);
  await coverNote(page, 'Must not revive the discarded copy');
  await expect(error(page)).toContainText(/conflict/i);
  await reload(newer);
  await refused(newer, code);
  expect(posts).toHaveLength(0);
  expect(presentation.cli('feedback', ready.review_id)).toMatchObject({ cursor: 0, events: [] });
});

test('a held retry preflight cannot publish a protected note discarded by another tab', async ({ page, context, presentation }) => {
  const { present, cli } = presentation;
  const ready = await present(source);
  // Pause polling so the only document read we hold is the retry probe.
  await page.addInitScript(() => Object.defineProperty(navigator, 'locks', { value: undefined }));
  const now = Date.now();
  await page.clock.install({ time: now });
  await page.clock.pauseAt(now + 10000);
  await join(page, ready);
  await inspect(page);
  const text = 'Do not publish after discard';
  await coverNote(page, text);
  const code = await protect(page);
  const refreshed = Promise.withResolvers();
  const posts = observePosts(page);
  await page.route('**/api/review', route => {
    refreshed.resolve(page.waitForResponse('**/api/document'));
    return route.abort();
  }, { times: 1 });
  await send(page).press('Enter');
  await (await refreshed.promise).finished();
  await expect(retry(page)).toBeEnabled();
  const id = await submissionID(page);
  const original = sealedBytes(posts[0], code, id, text);

  const held = Promise.withResolvers();
  await page.route('**/api/document', route => held.resolve(route), { times: 1 });
  await retry(page).press('Enter');
  const route = await held.promise;
  const response = await route.fetch();
  expect(response.ok()).toBe(true);
  expect(await response.json()).toMatchObject({ revision: ready.revision, presentation: { cursor: 0 } });

  // The clock covers the whole context. Only the probe needs to stay
  // held now; the other tab must run its post-rejection autosave.
  await page.clock.resume();
  const newer = await context.newPage();
  await join(newer, ready);
  await inspect(newer);
  await unlock(newer, code);
  await expect(retry(newer)).toBeEnabled();
  expect(await submissionID(newer)).toBe(id);
  writeFileSync(ready.path, source + '\n\nNew revision.');
  await expect(newer.locator('#document')).toContainText('New revision.');
  const rejection = newer.waitForResponse('**/api/review');
  await retry(newer).press('Enter');
  const rejected = await rejection;
  expect(rejected.status()).toBe(409);
  expect(await rejected.json()).toMatchObject({ code: 'submission_rejected' });
  expect(rejected.request().postDataBuffer()).toEqual(original);
  await expect(note(newer)).toBeEditable();
  await saved(newer);
  await discard(newer);

  writeFileSync(ready.path, source);
  await route.fulfill({ response });
  await expect(error(page)).toContainText(/conflict/i);
  await expect(status(page)).toContainText('Unsaved');
  await expect(note(page)).toHaveValue(text);
  await expect(note(page)).not.toBeEditable();
  expect(await submissionID(page)).toBe(id);
  await refused(newer, code);
  expect(posts).toHaveLength(1); // Only the original aborted attempt.
  expect(cli('feedback', ready.review_id)).toMatchObject({ cursor: 0, events: [] });
});

test('loss of local storage blocks publication and warns before losing unsaved edits', async ({ page, presentation }) => {
  const ready = await presentation.present(source);
  await join(page, ready);
  await inspect(page);
  await coverNote(page, 'Saved note');
  await protect(page);
  const posts = observePosts(page);
  // A schema upgrade by another tab closes the active IndexedDB connection.
  // No data is removed and the old client can no longer write its checkpoint.
  await page.evaluate(async () => {
    const { name, version } = (await indexedDB.databases()).find(db => db.name === 'doct-recovery');
    await new Promise((resolve, reject) => {
      const request = indexedDB.open(name, version + 1);
      request.onsuccess = () => { request.result.close(); resolve(); };
      request.onerror = () => reject(request.error);
      request.onblocked = () => reject(new Error('The older connection did not close'));
    });
  });
  await coverNote(page, 'Changed after storage failure');
  await expect(status(page)).toContainText('Unsaved');
  await expect(error(page)).toContainText(/could not save/i);
  await send(page).press('Enter');
  await expect(send(page)).toBeEnabled();
  await expect(error(page)).toContainText(/could not save/i);
  await expect(note(page)).toHaveValue('Changed after storage failure');
  await expect(note(page)).toBeEditable();
  const warning = page.waitForEvent('dialog');
  await page.close({ runBeforeUnload: true });
  const dialog = await warning;
  expect(dialog.type()).toBe('beforeunload');
  await dialog.dismiss();
  expect(posts).toHaveLength(0);
  expect(presentation.cli('feedback', ready.review_id)).toMatchObject({ cursor: 0, events: [] });
});

for (const finish of [false, true]) {
  test(`block a recovered ${finish ? 'finish' : 'note'} until the original review history is restored`,
    { tag: '@journey' }, async ({ page, context, presentation }) => {
      const { present, stop, resume, cli } = presentation;
      const ready = await present(source);
      const { review_id, document_id, revision, url } = ready;
      const sidecar = `${ready.path}.doct.json`;
      const earlier = readFileSync(sidecar);
      await join(page, ready);
      await inspect(page);
      await coverNote(page, 'First round');
      const first = await submit(page);
      const current = readFileSync(sidecar);
      if (finish) await button(page, 'Finish review').press('Enter');
      else {
        await inspect(page);
        await coverNote(page, 'Second round');
      }
      const code = await protect(page);
      // Lose the request before publication, with a frozen cursor floor of 1.
      await page.route('**/api/review', route => route.abort(), { times: 1 });
      await button(preview(page), finish ? 'Confirm finish' : 'Send review').press('Enter');
      await expect(page.locator('#review-error')).toContainText(/not confirmed/i);
      const submission_id = await submissionID(page);
      await page.close();

      async function recover(history) {
        await stop();
        writeFileSync(sidecar, history);
        const resumed = await resume(review_id, new URL(url).host);
        expect(resumed).toMatchObject({ review_id, document_id, revision, url });
        const client = await context.newPage();
        const posts = observePosts(client);
        await join(client, resumed);
        await inspect(client);
        await unlock(client, code);
        await button(preview(client), 'Use this session').press('Enter');
        await expect(retry(client)).toBeEnabled();
        expect(await submissionID(client)).toBe(submission_id);
        expect(posts).toHaveLength(0);
        return { client, posts };
      }

      const older = await recover(earlier);
      await retry(older.client).press('Enter');
      await expect(older.client.locator('#review-error')).toContainText(/review history moved backwards/i);
      expect(older.posts).toHaveLength(0);
      expect(cli('feedback', review_id)).toMatchObject({ cursor: 0, finished: false, events: [] });
      expect(await submissionID(older.client)).toBe(submission_id);
      if (!finish) await expect(note(older.client)).not.toBeEditable();
      await older.client.close();

      const { client, posts } = await recover(current);
      const response = client.waitForResponse('**/api/review');
      await retry(client).press('Enter');
      expect(await (await response).json()).toMatchObject({ submission_id, cursor: 2, finish });
      await expect(preview(client)).toBeHidden();
      expect(posts).toHaveLength(1);
      expect(cli('feedback', review_id)).toMatchObject({ cursor: 2, finished: finish, events: [
        { submission_id: first.submission_id, note: 'First round' },
        { submission_id, ...(finish ? { event: 'review.finished' } : { note: 'Second round' }) },
      ] });
    });

  test(`reconcile a lost ${finish ? 'finish' : 'mixed review'} receipt after reload and listener restart`,
    { tag: '@journey' }, async ({ page, context, presentation }) => {
      const { present, cli, stop, resume } = presentation;
      const ready = await present(source);
      const { review_id, path, revision } = ready;
      const { id } = cli('comment', path, '--quote', 'writer', '--body', 'Ownership?').thread;
      await join(page, ready);
      await inspect(page);
      await coverNote(page, 'Initial round');
      const initial = await submit(page);
      if (finish) {
        await button(page, 'Finish review').press('Enter');
      } else {
        await queueReply(page, id, 'How is ownership transferred?');
        await queue(page, page.locator('#document strong'), 'What if it fills up?');
        await inspect(page);
        await coverNote(page, 'Consider overload');
      }
      const code = await protect(page);
      const posts = observePosts(page);
      const held = Promise.withResolvers();
      await page.route('**/api/review', route => held.resolve(route), { times: 1 });
      await button(preview(page), finish ? 'Confirm finish' : 'Send review').press('Enter');
      const route = await held.promise;
      // Inspect the durable checkpoint before even forwarding the first POST.
      // A checkpoint written only after a network error would be too late.
      const interrupted = await context.newPage();
      await join(interrupted, ready);
      await inspect(interrupted);
      await unlock(interrupted, code);
      await expect(retry(interrupted)).toBeEnabled();
      expect(await submissionID(interrupted)).toBe(await submissionID(page));
      await interrupted.close();
      expect(cli('feedback', review_id).cursor).toBe(initial.cursor);
      const response = await route.fetch();
      expect(response.ok()).toBe(true);
      const receipt = await response.json();
      expect(receipt).toMatchObject({ cursor: 2, finish, review_id, revision, submission_id: await submissionID(page) });
      await route.abort();
      await expect(page.locator('#review-error')).toContainText(/not confirmed/i);
      const original = sealedBytes(route.request(), code, receipt.submission_id, id, 'Consider overload');
      await reload(page);
      await unlock(page, code);
      await expect(retry(page)).toBeEnabled();
      expect(await submissionID(page)).toBe(receipt.submission_id);
      expect(posts).toHaveLength(1);
      if (!finish) {
        await expect(note(page)).not.toBeEditable();
        await expect(items(page).locator('.review-body')).toHaveText(['How is ownership transferred?', 'What if it fills up?']);
        await expect(button(items(page), 'Edit')).toHaveCount(0);
      }

      // A success status is not confirmation. Keep the exact pending request
      // across malformed receipts, including one at the original cursor floor.
      const invalid = [{ ...receipt, cursor: initial.cursor }, { ...receipt, finish: undefined }];
      if (finish) invalid.push({ ...receipt, reply_ids: [] });
      else invalid.push({ ...receipt, reply_ids: undefined }, { ...receipt, reply_ids: [] },
        { ...receipt, reply_ids: receipt.thread_ids }, { ...receipt, reply_ids: [ready.document_id] });
      for (const json of invalid) {
        await page.route('**/api/review', route => route.fulfill({ status: 200, json }), { times: 1 });
        const result = page.waitForResponse('**/api/review');
        await retry(page).press('Enter');
        await (await result).finished();
        await expect(retry(page)).toBeEnabled();
        expect(await submissionID(page)).toBe(receipt.submission_id);
        expect(posts.at(-1).postDataBuffer()).toEqual(original);
      }
      expect(posts).toHaveLength(1 + invalid.length);
      await page.close();
      if (!finish) {
        const peer = await context.newPage();
        await join(peer, ready, 'Lee');
        await button(peer, 'Finish review').press('Enter');
        await submit(peer, true);
        await peer.close();
      }
      const before = readFileSync(`${path}.doct.json`, 'utf8');
      const feedback = cli('feedback', review_id);
      expect(feedback).toMatchObject({ cursor: finish ? 2 : 3, finished: true });
      expect(feedback.events[1]).toMatchObject({ submission_id: receipt.submission_id, cursor: 2,
        event: finish ? 'review.finished' : 'review.submitted' });
      if (!finish) expect(feedback.events[1]).toMatchObject({ note: 'Consider overload',
        comments: [{ thread_id: receipt.thread_ids[0], body: 'What if it fills up?' }],
        replies: [{ index: 0, thread_id: id, message_id: receipt.reply_ids[0], body: 'How is ownership transferred?' }] });
      await stop();
      const changed = source + '\n\nNew revision after delivery.';
      writeFileSync(path, changed);
      const resumed = await resume(review_id, new URL(ready.url).host);
      expect(resumed.revision).not.toBe(revision);
      const fresh = await context.newPage();
      const replays = observePosts(fresh);
      await join(fresh, resumed);
      await expect(fresh.locator('#review-state')).toContainText('Review finished');
      await inspect(fresh);
      await unlock(fresh, code);
      await expect(fresh.locator('#saved-instance')).toHaveText(receipt.instance);
      const instance = await fresh.locator('#current-instance').textContent();
      expect(instance).not.toBe(receipt.instance);
      await expect(retry(fresh)).toBeHidden();
      await button(preview(fresh), 'Use this session').press('Enter');
      await expect(retry(fresh)).toBeEnabled();
      expect(await submissionID(fresh)).toBe(receipt.submission_id);
      expect(replays).toHaveLength(0);
      const replay = fresh.waitForResponse('**/api/review');
      await retry(fresh).press('Enter');
      expect(await (await replay).json()).toEqual({ ...receipt, instance });
      await expect(preview(fresh)).toBeHidden();
      expect(replays).toHaveLength(1);
      expect(sealedBytes(replays[0], code, receipt.submission_id, id, 'Consider overload')).not.toEqual(original);
      expect(readFileSync(`${path}.doct.json`, 'utf8')).toBe(before);
      expect(readFileSync(path, 'utf8')).toBe(changed);
      await reload(fresh);
      await refused(fresh, code);
    });
}
