const { expect } = require('@playwright/test');
const { existsSync, mkdirSync, readFileSync, renameSync, writeFileSync } = require('node:fs');
const { test, painted } = require('./open');
const { button, card, message, edit, confirm, copyLink, change, purge, expand, maintain } = require('./discussion');

// Measure the painted text, not the block box. Drag in Chromium so both the
// selection endpoints and selectionchange come from the browser itself.
async function selectLine(page, paragraph, text) {
  await paragraph.scrollIntoViewIfNeeded();
  const { left, right, y } = await paragraph.evaluate(p => {
    const range = document.createRange();
    range.selectNodeContents(p);
    const rect = range.getBoundingClientRect();
    return { left: rect.left, right: rect.right, y: rect.top + rect.height / 2 };
  });
  await page.mouse.move(left + 1, y);
  await page.mouse.down();
  await page.mouse.move(right - 1, y, { steps: 5 });
  await page.mouse.up();
  expect(await page.evaluate(() => getSelection().toString())).toBe(text);
}

test('select exact source, navigate both ways and resume a resolved thread by link', async ({ page, session }) => {
  const { open, cli, file } = session;
  const source = 'é go *go*\r\n\r\na *bold* word';
  const url = await open(source);
  await page.getByLabel('Author', { exact: true }).fill('Sam');
  const go = page.locator('#document em').first();
  await go.dblclick();
  await go.click({ button: 'right' });
  await button(page, 'Comment').click();
  await page.getByRole('textbox', { name: 'Comment' }).fill('Which occurrence?');
  await button(page, 'Post comment').click();
  await expect(page.locator('#threads')).toContainText('Which occurrence?');
  const [comment] = cli('threads', url, '--open').threads;
  expect(comment).toMatchObject({
    original_quote: 'go', author: 'Sam', location: { state: 'attached', start: 7, end: 9 },
  });
  const first = card(page, comment.id);
  await expect(first).toContainText('Sam');
  await expect(first).toContainText('go');
  await button(first, 'Resolve').click();
  await expect(button(first, 'Reopen')).toBeVisible();

  await selectLine(page, page.locator('#document p').last(), 'a bold word');
  await button(page, 'Highlight').click();
  await expect(page.locator('#threads [data-thread-id]')).toHaveCount(2);
  const [, highlight] = cli('threads', file).threads;
  expect(highlight).toMatchObject({ original_quote: 'a *bold* word', messages: [], status: 'open' });
  const second = card(page, highlight.id);
  await first.locator(`a[href="#thread-${comment.id}"]`).click();
  await expect(page).toHaveURL(`${url}/#thread-${comment.id}`);
  await page.reload();
  await expect(first).toHaveAttribute('aria-current', 'true');
  await expect.poll(() => go.evaluate(em => [...(CSS.highlights.get('active') || [])].map(range =>
    [range.toString(), em.contains(range.startContainer)]))).toEqual([['go', true]]);
  await button(first, 'Reopen').click();
  await button(first, 'Reply').click();
  await page.getByRole('textbox', { name: 'Reply' }).fill('The second one.');
  await button(page, 'Post reply').click();
  await expect(first).toContainText('The second one.');
  await button(first, 'Resolve').click();
  await expect(button(first, 'Reopen')).toBeVisible();
  await page.locator('#document em').last().click();
  await expect(second).toHaveAttribute('aria-current', 'true');
  await expect(page).toHaveURL(`${url}/#thread-${highlight.id}`);
  const { thread } = cli('thread', file, comment.id);
  expect(thread.status).toBe('resolved');
  expect(thread.messages.map(m => m.body)).toEqual(['Which occurrence?', 'The second one.']);
  expect(readFileSync(file, 'utf8')).toBe(source);
});

test('keep the open display name across tabs until changed or cleared', async ({ page, context, session }) => {
  const { file, cli, open } = session;
  const url = await open('Use a queue.');
  const { thread } = cli('highlight', file, '--quote', 'queue');
  const original = readFileSync(`${file}.doct.json`, 'utf8');
  await page.getByLabel('Author', { exact: true }).fill('Personal default');
  await button(page, 'Save name').click();
  const tab = await context.newPage();
  await tab.goto(url);
  const author = tab.getByLabel('Author', { exact: true });
  await expect(author).toHaveValue('Personal default');
  await author.fill('Jo');
  await button(tab, 'Save name').click();
  await tab.reload();
  await expect(author).toHaveValue('Jo');
  expect(readFileSync(`${file}.doct.json`, 'utf8')).toBe(original);

  const note = card(tab, thread.id);
  await button(note, 'Reply').click();
  await tab.getByRole('textbox', { name: 'Reply' }).fill('First reply');
  await button(tab, 'Post reply').click();
  await expect(note).toContainText('First reply');
  await expand(note, 'Message actions');
  await expect(button(note, 'Delete reply')).toBeVisible();
  await button(tab, 'Clear saved name').click();
  await page.reload();
  await expect(page.locator('#connection')).toHaveText('Live');
  await expect(page.getByLabel('Author', { exact: true })).toHaveValue('local');
  expect(cli('thread', file, thread.id).thread.messages).toMatchObject([{ author: 'Jo', body: 'First reply' }]);
});

test('cancel on v1, correct two authors and undo individual withdrawals in place', async ({ page, session }) => {
  const { file, cli, start } = session;
  const source = 'Use the shared queue.';
  writeFileSync(file, source);
  const { thread } = cli('comment', file, '--quote', 'queue', '--body', 'Private opening', '--author', 'Jo');
  cli('reply', file, thread.id, '--body', 'First reply', '--author', 'Sam');
  const before = cli('reply', file, thread.id, '--body', 'Second reply', '--author', 'Lee').thread;
  const [opener, reply, last] = before.messages;
  const original = readFileSync(`${file}.doct.json`, 'utf8');
  expect(JSON.parse(original).version).toBe(1);
  await page.goto(await start());
  const note = card(page, thread.id);
  const first = message(note, opener.id);
  const second = message(note, reply.id);
  await expect(button(first, 'Edit')).toBeHidden();
  await maintain(first, 'Edit');
  await expect(page.locator('#message')).toHaveValue(opener.body);
  await page.locator('#message').fill('Not ready');
  await button(page, 'Cancel').click();
  const dialog = page.getByRole('dialog');
  await expect(button(second, 'Delete reply')).toBeHidden();
  await maintain(second, 'Delete reply');
  await expect(dialog).toContainText(/retained.*recovery/i);
  await button(dialog, 'Cancel').click();
  await maintain(note, 'Delete thread');
  await expect(dialog).toContainText(thread.id);
  await expect(dialog).toContainText(/all 3 messages.*retained/i);
  await button(dialog, 'Cancel').click();
  expect(readFileSync(`${file}.doct.json`, 'utf8')).toBe(original);

  await edit(page, first, 'Corrected question');
  const body = '<img src="https://example.invalid/edit" onerror="alert(1)">';
  await edit(page, second, body);
  await expect(second.locator('img')).toHaveCount(0);
  const edited = cli('thread', file, thread.id).thread.messages;
  for (const [i, entry] of [first, second].entries()) {
    await expect(entry).toContainText(before.messages[i].author);
    await expect(entry).toContainText(/edited/i);
    await expect(entry.locator('.edited time')).toHaveAttribute('datetime', edited[i].edited_at);
  }
  await button(first, 'Undo edit').click();
  await expect(first).toContainText(opener.body);
  await expect(button(first, 'Undo edit')).toBeHidden();
  await confirm(page, first, 'Delete comment');
  await expect(first).toContainText('Comment deleted');
  await expect(button(first, 'Edit')).toBeHidden();
  await expect(button(first, 'Copy link')).toBeHidden();
  await expect(second).toContainText(body);
  await confirm(page, second, 'Delete reply');
  await expect(second).toContainText('Reply deleted');
  await expect(page.locator('body')).not.toContainText(body);
  await expect(message(note, last.id)).toContainText(last.body);
  expect(await painted(page)).toEqual(['queue']);

  cli('reply', file, thread.id, '--body', 'Later reply');
  await page.reload();
  await button(first, 'Undo deletion').click();
  await expect(first).toContainText(opener.body);
  await expect(second).toContainText('Reply deleted');
  await button(second, 'Undo deletion').click();
  await expect(second).toContainText(body);
  await expect(second.locator('img')).toHaveCount(0);
  expect(cli('thread', file, thread.id).thread.messages).toMatchObject([
    opener, { ...reply, body, edited_at: edited[1].edited_at }, last, { body: 'Later reply' },
  ]);
  expect(readFileSync(file, 'utf8')).toBe(source);
});

test('never redirect an unavailable message link to another discussion or identical text', async ({ page, session }) => {
  const { file, cli, start } = session;
  writeFileSync(file, 'Use a queue or a worker.');
  const { thread, document_id } = cli('comment', file, '--quote', 'queue', '--body', 'Same words');
  const other = cli('comment', file, '--quote', 'worker', '--body', 'Same words').thread;
  const id = thread.messages[0].id;
  const url = await start();
  await page.goto(url);
  const entry = message(page, id);
  const link = await copyLink(page, entry);
  const current = page.locator('#cards [aria-current=true]');
  for (const mismatch of [{ document: other.id }, { thread: other.id }, { id: thread.id }]) {
    await page.goto(link);
    await expect(entry).toHaveAttribute('aria-current', 'true');
    const params = new URLSearchParams({ document: document_id, thread: thread.id, id, ...mismatch });
    await page.goto(`${url}/#message?${params}`);
    await expect(page.locator('#link-warning')).toContainText(/not available/i);
    await expect(current).toHaveCount(0);
  }

  await page.goto(link);
  await expect(entry).toHaveAttribute('aria-current', 'true');
  change(session, 'delete', thread.id, id);
  await expect(entry).toContainText('Comment deleted');
  await expect(current).toHaveCount(0);
  await page.reload();
  await expect(page.locator('#link-warning')).toBeVisible();
  await expect(current).toHaveCount(0);
  change(session, 'undo', thread.id, id);
  await expect(entry).toContainText('Same words');
  await page.goto(`${url}/#thread-${thread.id}`);
  await expect(card(page, thread.id)).toHaveAttribute('aria-current', 'true');
  await expect(page.locator('[data-message-id][aria-current=true]')).toHaveCount(0);
  await page.goto(`${url}/${cli('link', file, id).link}`);
  await expect(entry).toHaveAttribute('aria-current', 'true');
});

test('reject stale edits and whole-thread confirmations without retrying or losing unsent work', async ({ page, session }) => {
  const { file, cli, start } = session;
  writeFileSync(file, 'Use a queue.');
  const { thread } = cli('comment', file, '--quote', 'queue', '--body', 'Question');
  const reply = cli('reply', file, thread.id, '--body', 'Original answer').thread.messages[1];
  await page.goto(await start());
  const note = card(page, thread.id);
  const entry = message(note, reply.id);
  await maintain(entry, 'Edit');
  const draft = page.locator('#message');
  await draft.fill('My unsent correction');

  // Let the editor win after the browser sent its request but before doct receives it.
  const writes = [];
  await page.route('**/api/threads', route => {
    writes.push(route.request().postDataJSON().op);
    if (writes.length === 1) change(session, 'edit', thread.id, reply.id, 'Other correction');
    return route.continue();
  });
  const conflict = page.waitForResponse('**/api/threads');
  await button(page, 'Save changes').click();
  expect((await conflict).status()).toBe(409);
  await expect(entry).toContainText('Other correction');
  await expect(page.locator('#warning')).toContainText(/changed|unavailable/i);
  await expect(draft).toHaveValue('My unsent correction');
  await expect(button(page, 'Save changes')).toBeDisabled();

  change(session, 'delete', thread.id, reply.id);
  await expect(entry).toContainText('Reply deleted');
  await expect(page.locator('body')).not.toContainText('Other correction');
  await expect(draft).toHaveValue('My unsent correction');
  await expect(button(page, 'Save changes')).toBeDisabled();
  await button(page, 'Cancel').click();

  // Unlike unsent work, the untouched copy in a newly opened editor is
  // withdrawn content too. Hiding the form without clearing it is not enough.
  change(session, 'undo', thread.id, reply.id);
  await expect(entry).toContainText('Other correction');
  await maintain(entry, 'Edit');
  await expect(draft).toHaveValue('Other correction');
  change(session, 'delete', thread.id, reply.id);
  await expect(entry).toContainText('Reply deleted');
  await expect(draft).toBeHidden();
  await expect(draft).toHaveValue('');

  await maintain(note, 'Delete thread');
  cli('reply', file, thread.id, '--body', 'Reply after review');
  await expect(note).toContainText('Reply after review');
  const stale = page.waitForResponse('**/api/threads');
  await button(page.getByRole('dialog'), 'Delete thread').click();
  expect((await stale).status()).toBe(409);
  await expect(page.locator('#notice')).toContainText(/check the review/i);
  expect(cli('thread', file, thread.id).thread.messages).toMatchObject([
    { body: 'Question' }, { id: reply.id, deleted: true, body: '' }, { body: 'Reply after review' },
  ]);
  expect(writes).toEqual(['edit', 'delete-thread']);
});

test('keep a reply edit for copying when a review disappears, returns or is replaced', async ({ page, session }) => {
  const { file, cli, start } = session;
  const source = 'Use a queue or a worker.';
  writeFileSync(file, source);
  const { thread } = cli('comment', file, '--quote', 'queue', '--body', 'Question');
  const reply = cli('reply', file, thread.id, '--body', 'Original answer').thread.messages[1];
  const review = `${file}.doct.json`;
  const original = readFileSync(review, 'utf8');
  const writes = [];
  page.on('request', request => {
    if (request.method() === 'POST') writes.push(request.url());
  });
  await page.goto(await start());
  const note = card(page, thread.id);
  const entry = message(note, reply.id);
  const draft = page.locator('#message');
  const expectDetached = async () => {
    await expect(draft).toBeVisible();
    await expect(draft).toHaveValue('Unsent correction');
    await expect(page.locator('#warning')).toContainText(/copy your draft/i);
    await expect(button(page, 'Save changes')).toBeDisabled();
    await expect(page.locator('#composer blockquote')).toBeHidden();
  };
  await maintain(entry, 'Edit');
  await draft.fill('Unsent correction');
  renameSync(review, `${review}.away`);
  await expect(note).toHaveCount(0);
  await expectDetached();
  renameSync(`${review}.away`, review);
  await expect(entry).toContainText('Original answer');
  await expectDetached();
  await button(page, 'Cancel').click();
  expect(readFileSync(review, 'utf8')).toBe(original);

  // A different review can reuse every thread and message ID. Neither its
  // passage nor its reply should become the target of the previous edit.
  await maintain(entry, 'Edit');
  await draft.fill('Unsent correction');
  const other = test.info().outputPath('other.md');
  writeFileSync(other, source);
  const replacement = JSON.parse(original);
  replacement.document_id = cli('init', other).document_id;
  writeFileSync(`${other}.doct.json`, JSON.stringify(replacement));
  cli('reattach', other, thread.id, '--quote', 'worker');
  renameSync(`${other}.doct.json`, review);
  await expect(note.locator(':scope > blockquote')).toHaveText('worker');
  await expect(page.locator('#link-warning')).toBeVisible();
  await expectDetached();
  await button(page, 'Cancel').click();
  await expect(entry).not.toBeFocused();
  await maintain(entry, 'Edit');
  await expect(draft).toHaveValue('Original answer');
  await expect(button(page, 'Save changes')).toBeEnabled();
  expect(writes).toEqual([]);
});

test('undo removing an empty highlight without guessing between copies, then reattach', async ({ page, session }) => {
  const { file, cli, start } = session;
  const line = 'Use a **queue**.';
  writeFileSync(file, line);
  const { thread } = cli('highlight', file, '--quote', 'queue');
  await page.goto(await start());
  const note = card(page, thread.id);
  await confirm(page, note, 'Remove highlight');
  await expect(note).toContainText('Highlight removed');
  expect(await painted(page)).toEqual([]);
  await button(note, 'Reply').click();
  await page.locator('#message').fill('Which queue?');
  await button(page, 'Post reply').click();
  await expect(note).toContainText('Which queue?');
  writeFileSync(file, `${line}\n\n${line}`);
  await expect(note).toContainText(/ambiguous/i);
  await button(note, 'Undo removal').click();
  await expect(note).not.toContainText('Highlight removed');
  await expect(note).toContainText(/ambiguous/i);
  expect(await painted(page)).toEqual([]);
  const second = page.locator('#document strong').last();
  await second.dblclick();
  await button(note, 'Reattach').click();
  const placement = page.getByRole('dialog', { name: 'Reattach thread' });
  const current = placement.getByRole('radio', { name: 'Current selection' });
  const attach = button(placement, 'Attach selected match');
  await expect(current).not.toBeChecked();
  await expect(attach).toBeDisabled();
  await current.check();
  await expect(note.locator('.placement')).toHaveText(/ambiguous/i);
  expect(await painted(page)).toEqual([]);
  await attach.click();
  await expect(note.locator('.placement')).toHaveText(/attached/i);
  expect(await second.evaluate(el => [...CSS.highlights.get('threads')].map(r => el.contains(r.startContainer))))
    .toEqual([true]);
});

test.describe('phone review', () => {
  test.use({ viewport: { width: 390, height: 760 }, hasTouch: true });

  test('keep an overlapping mark, protect a pending proposal and restore only a deleted thread', async ({ page, session }) => {
    const { file, cli, start, stop } = session;
    const source = 'Use a shared queue today.';
    writeFileSync(file, source);
    const { thread } = cli('comment', file, '--quote', 'shared queue', '--body', 'Recoverable question');
    const reply = cli('reply', file, thread.id, '--body', 'Withdrawn answer').thread.messages[1];
    cli('assign', file, thread.id, '--to', 'jo');
    const { suggestion } = cli('suggest', file, thread.id, '--with', 'private queue');
    cli('highlight', file, '--quote', 'queue');
    const url = await start();
    await page.goto(`${url}/#thread-${thread.id}`);
    const note = card(page, thread.id);
    await expect(button(note, 'Delete thread')).toBeHidden();
    await note.getByText('Thread actions', { exact: true }).tap();
    await expect(button(note, 'Delete thread')).toBeDisabled();
    await expect(note).toContainText(/decide.*pending suggestion/i);
    const link = await copyLink(page, message(note, thread.messages[0].id));
    await button(note, 'Remove highlight').tap();
    await button(page.getByRole('dialog'), 'Remove highlight').tap();
    await expect(note).toContainText('Highlight removed');
    expect(cli('thread', file, thread.id).thread.suggestions).toEqual([suggestion]);
    const moved = `A new heading\n\n${source}`;
    writeFileSync(file, moved);
    await page.goto(link);
    await page.reload();
    await expect(message(note, thread.messages[0].id)).toHaveAttribute('aria-current', 'true');
    await expect(note).toContainText('Highlight removed');
    expect(await painted(page)).toEqual(['queue']);
    expect(await painted(page, 'active')).toEqual([]);
    await confirm(page, message(note, reply.id), 'Delete reply');
    await expect(note).toContainText('Reply deleted');
    cli('reject', file, suggestion.id);
    await expand(note, 'Thread actions');
    await expect(button(note, 'Delete thread')).toBeEnabled();
    await button(note, 'Resolve').tap();
    await expect(button(note, 'Reopen')).toBeVisible();
    await confirm(page, note, 'Delete thread');
    await expect(note).toHaveCount(0);
    await page.goto(link);
    await expect(page.locator('#link-warning')).toBeVisible();
    await expect(page.locator('#cards [aria-current=true]')).toHaveCount(0);
    await expect(page.locator('body')).not.toContainText('Recoverable question');

    await stop();
    await page.goto(await start());
    await page.getByRole('button', { name: /^Trash\b/i }).tap();
    const trash = page.locator(`#trash [data-trash-id="${thread.id}"]`);
    await expect(trash).toContainText(thread.id);
    await expect(trash).not.toContainText('Recoverable question');
    await button(trash, 'Restore thread').tap();
    await expect(note).toContainText('Recoverable question');
    await expect(note).toContainText('Highlight removed');
    await expect(note).toContainText('Reply deleted');
    await expect(button(note, 'Reopen')).toBeVisible();
    expect(await painted(page)).toEqual(['queue']);
    expect(cli('thread', file, thread.id).thread).toMatchObject({
      assignee: 'jo', status: 'resolved', suggestions: [{ ...suggestion, status: 'rejected' }],
      messages: [thread.messages[0], { id: reply.id, body: '', deleted: true }],
    });
    expect(readFileSync(file, 'utf8')).toBe(moved);
  });
});

test('reconnect after a missed purge and follow a separate remote restoration', async ({ page, session }) => {
  const { file, cli, start, stop } = session;
  writeFileSync(file, 'Queue or worker?');
  const lost = cli('comment', file, '--quote', 'Queue', '--body', 'Private lost payload').thread;
  const kept = cli('comment', file, '--quote', 'worker', '--body', 'Recover me').thread;
  const url = await start();
  await page.goto(url);
  const link = await copyLink(page, message(page, lost.messages[0].id));
  await page.goto(link);
  await expect(card(page, lost.id)).toHaveAttribute('aria-current', 'true');
  await stop();
  await expect(page.locator('#connection')).toHaveText('Reconnecting');
  change(session, 'delete-thread', lost.id);
  purge(session, lost.id);
  change(session, 'delete-thread', kept.id);
  await start(new URL(url).host);
  await expect(page.locator('#connection')).toHaveText('Live', { timeout: 15000 });
  await expect(page.locator('#cards [data-thread-id]')).toHaveCount(0);
  await expect(page.locator('#link-warning')).toBeVisible();
  await page.getByRole('button', { name: /^Trash\b/i }).click();
  await expect(page.locator('#trash [data-trash-id]')).toHaveAttribute('data-trash-id', kept.id);
  await expect(page.getByRole('button', { name: /purge/i })).toHaveCount(0);
  expect(await page.content()).not.toContain('Private lost payload');
  const { trash } = cli('trash', url);
  expect(trash).toMatchObject([{ id: kept.id }]);
  cli('undo', url, kept.id, '--guard', trash[0].guard, '--undo', trash[0].undo);
  await expect(card(page, kept.id)).toContainText('Recover me');
  await expect(card(page, lost.id)).toHaveCount(0);
  expect(await painted(page)).toEqual(['worker']);
});

test('highlight a word after a parser split in a long code line', async ({ page, session }) => {
  // Reproduce WebKit's 65,536 UTF-16 unit text node limit before the
  // application can index the parsed fragment, even if Chromium keeps it whole.
  await page.addInitScript(() => {
    const html = Object.getOwnPropertyDescriptor(Element.prototype, 'innerHTML');
    Object.defineProperty(Element.prototype, 'innerHTML', {
      ...html,
      set(value) {
        html.set.call(this, value);
        if (this.id !== 'document') return;
        const first = this.querySelector('pre code span[data-start]').firstChild;
        if (first.length > 65536) first.splitText(65536);
        window.splitTail = first.nextSibling?.data;
      },
    });
  });

  const prefix = `~~~\n${'x'.repeat(65535)}é `;
  await session.open(`${prefix}target\n~~~\n\nEnd`);
  expect(await page.evaluate(() => window.splitTail)).toBe(' target');
  expect(await page.evaluate(() => {
    window.find('target');
    return getSelection().toString();
  })).toBe('target');
  await button(page, 'Highlight').click();
  await expect(page.locator('#threads [data-thread-id]')).toHaveCount(1);

  const start = Buffer.byteLength(prefix);
  expect(session.cli('threads', session.file).threads).toMatchObject([{
    original_quote: 'target', location: { state: 'attached', start, end: start + 6 },
  }]);
  expect(await page.evaluate(() => [...CSS.highlights.get('threads')].map(range => range.toString())))
    .toEqual(['target']);
});

test('refresh on CLI writes, editor saves and SSE reconnect without losing a reply', async ({ page, session }) => {
  const { open, cli, file, stop, start } = session;
  const remote = [];
  page.on('request', request => {
    if (new URL(request.url()).hostname !== '127.0.0.1') remote.push(request.url());
  });
  const url = await open('Use a queue.\n\n<script>alert(1)</script>\n\n[bad](javascript:alert(1)) ![remote](https://example.invalid/image)');
  await expect(page.locator('#document script, #document a[href^="javascript:" i], #document img[src]')).toHaveCount(0);
  const { thread } = cli('comment', file, '--quote', 'queue', '--body', 'Why this design?');
  const note = card(page, thread.id);
  await button(note, 'Reply').click();
  const draft = page.getByRole('textbox', { name: 'Reply' });
  await draft.fill('Still thinking');
  const body = '<img src="https://example.invalid/reply" onerror="alert(2)">';
  cli('reply', url, thread.id, '--body', body, '--author', 'Agent');
  await expect(note).toContainText(body);
  await expect(note.locator('img')).toHaveCount(0);
  await expect(draft).toHaveValue('Still thinking');
  writeFileSync(file, 'Use a **worker** instead.');
  await expect(note).toContainText(/detached/i);
  await expect(page.locator('#document strong')).toHaveText('worker');
  await expect(draft).toHaveValue('Still thinking');
  expect(await page.evaluate(() => [...CSS.highlights.values()].some(mark => mark.size > 0))).toBe(false);

  await button(page, 'Use latest revision').click();
  await expect(button(page, 'Post reply')).toBeEnabled();

  // A real disconnect: no HTTP client can observe this write as it happens.
  await stop();
  cli('reply', file, thread.id, '--body', 'Missed while offline');
  // Lose the one snapshot prompted by reconnect. No further edits or SSE
  // invalidations are needed to recover it.
  const failed = page.waitForEvent('requestfailed', req => req.url() === `${url}/api/document`);
  await page.route('**/api/document', route => route.abort(), { times: 1 });
  expect(await start(new URL(url).host)).toBe(url);
  await failed;
  await expect(note).toContainText('Missed while offline', { timeout: 15000 });
  await expect(page.getByRole('alert')).not.toBeVisible();
  await expect(draft).toHaveValue('Still thinking');
  await expect(button(page, 'Post reply')).toBeDisabled();
  await button(page, 'Use latest revision').click();
  await expect(button(page, 'Post reply')).toBeEnabled();
  await button(page, 'Cancel').click();
  await page.locator('#document strong').dblclick();
  await button(note, 'Reattach').click();
  const placement = page.getByRole('dialog', { name: 'Reattach thread' });
  await placement.getByRole('radio', { name: 'Current selection' }).check();
  await button(placement, 'Attach selected match').click();
  await expect(note).toContainText(/attached/i);
  const updated = cli('thread', file, thread.id).thread;
  expect(updated).toMatchObject({ original_quote: 'queue', anchor: { quote: 'worker' }, status: 'open' });
  expect(updated.messages.map(m => m.body)).toEqual(['Why this design?', body, 'Missed while offline']);
  expect(remote).toEqual([]);
});

test('load thread links, post and receive updates in seven tabs without closing any', async ({ page, context, session }) => {
  const { file, start, cli } = session;
  writeFileSync(file, 'Use a queue or a worker.');
  const { thread } = cli('comment', file, '--quote', 'queue', '--body', 'Why this design?');
  cli('reattach', file, thread.id, '--quote', 'worker');
  const url = await start();
  const link = `${url}/#thread-${thread.id}`;
  await page.goto(link);
  await button(card(page, thread.id), 'Reply').click();
  const draft = page.getByRole('textbox', { name: 'Reply' });
  await draft.fill('Still thinking');

  // These pages share Chromium's HTTP/1.1 connection pool. With a permanent
  // stream per tab, even the sixth page cannot fetch its initial snapshot.
  const tabs = [page];
  while (tabs.length < 7) {
    const tab = await context.newPage();
    await tab.goto(link);
    await expect(card(tab, thread.id)).toHaveAttribute('aria-current', 'true');
    tabs.push(tab);
  }
  const writer = tabs.at(-1);
  const note = card(writer, thread.id);
  await note.getByText('Original quote', { exact: true }).click();
  // Wait for an unchanged read to finish and the next poll to start.
  await writer.waitForResponse(res => res.url() === `${url}/api/document`);
  await writer.waitForRequest(req => req.url() === `${url}/api/document`);
  await expect(note.locator('details blockquote')).toBeVisible();

  await button(note, 'Reply').click();
  await writer.getByRole('textbox', { name: 'Reply' }).fill('One per worker.');
  await button(writer, 'Post reply').click();
  await Promise.all(tabs.map(tab => expect(card(tab, thread.id)).toContainText('One per worker.')));
  await expect(draft).toHaveValue('Still thinking');
  expect(cli('thread', file, thread.id).thread.messages.map(m => m.body)).toEqual(['Why this design?', 'One per worker.']);
});

test('keep a comment draft for manual retry when the server rejects its origin', async ({ page, session }) => {
  const { open, cli, file } = session;
  await open('Use a **queue**.');
  await page.locator('#document strong').dblclick();
  await button(page, 'Comment').click();
  const draft = page.getByRole('textbox', { name: 'Comment' });
  await draft.fill('Which one?');

  // Send the first write to doct with an opaque origin; let a manual retry through unchanged.
  let posts = 0;
  await page.route('**/api/threads', async route => {
    if (++posts > 1) return route.continue();
    const response = await route.fetch({ headers: { ...route.request().headers(), origin: 'null' } });
    await route.fulfill({ response });
  });
  const denied = page.waitForResponse('**/api/threads');
  const post = button(page, 'Post comment');
  await post.click();
  expect((await denied).status()).toBe(403);
  await expect(page.getByRole('alert')).toContainText(/not saved.*origin.*doct serve.*browser/i);
  await expect(draft).toHaveValue('Which one?');
  await expect(draft).toBeEditable();
  await expect(post).toBeEnabled();
  expect(posts).toBe(1);
  expect(existsSync(`${file}.doct.json`)).toBe(false);

  await post.click();
  await expect(page.locator('#cards')).toContainText('Which one?');
  expect(posts).toBe(2);
  expect(cli('threads', file).threads).toMatchObject([{ original_quote: 'queue', messages: [{ body: 'Which one?' }] }]);
});

test('retry reads without reposting when a comment response is lost', async ({ page, session }) => {
  const { open, cli, file } = session;
  await open('Use a **queue**.');
  await page.locator('#document strong').dblclick();
  await button(page, 'Comment').click();
  const draft = page.getByRole('textbox', { name: 'Comment' });
  await draft.fill('Which one?');
  let posts = 0;
  await page.route('**/api/threads', async route => {
    posts++;
    await route.fetch();
    await route.abort();
  });
  await page.route('**/api/document', route => route.abort(), { times: 2 });
  await button(page, 'Post comment').click();
  await expect(page.locator('#cards')).toContainText('Which one?');
  await expect(draft).toHaveValue('Which one?');
  await expect(page.getByRole('alert')).toContainText('Check the review');
  expect(posts).toBe(1);
  expect(cli('threads', file).threads).toHaveLength(1);
});

test('keep an unsent review request for copying after an open server restart', async ({ page, session }) => {
  const { file, cli, start, stop } = session;
  writeFileSync(file, 'Use a queue.');
  const { thread } = cli('comment', file, '--quote', 'queue', '--body', 'Check the design.');
  const url = await start();
  await page.goto(url);
  const connection = page.locator('#connection');
  await expect(connection).toHaveText('Live');
  await page.getByLabel('Author', { exact: true }).fill('Jo');
  const note = card(page, thread.id);
  await button(note, 'Request review').click();
  const form = page.locator('#collaborate');
  const reviewer = form.getByLabel('Reviewer');
  const question = form.getByLabel('Question');
  const text = 'Which worker owns it?\nPlease check both paths.';
  await reviewer.fill('Sam');
  await question.fill(text);
  const submit = button(form, 'Request review');
  await expect(submit).toBeEnabled();

  await stop();
  await expect(connection).not.toHaveText('Live');
  expect(await start(new URL(url).host)).toBe(url);
  await expect(connection).toHaveText('Live', { timeout: 15000 });
  await expect(question).toHaveValue(text);
  await expect(reviewer).toHaveValue('Sam');
  await expect(form.getByRole('alert')).toContainText(/session changed.*copy/is);
  await expect(submit).toBeDisabled();
  for (const field of [reviewer, question]) {
    await expect(field).toBeVisible();
    await expect(field).toBeEnabled();
    await expect(field).not.toBeEditable();
    await field.press('Control+a');
    expect(await field.evaluate(el => el.value.slice(el.selectionStart, el.selectionEnd))).toBe(await field.inputValue());
  }
  await button(form, 'Cancel').click();
  await expect(form).toBeHidden();
  await button(note, 'Request review').click();
  await expect(question).toHaveValue('');
  expect(cli('thread', file, thread.id).thread.messages).toEqual(thread.messages);
});

test('reconnect to identical Markdown in a different file without retargeting a draft', async ({ page, session }) => {
  const { open, cli, file, stop, start } = session;
  const source = 'Keep the **queue** or use a *worker*?';
  const url = await open(source);
  await page.locator('#document strong').dblclick();
  await button(page, 'Comment').click();
  const draft = page.getByRole('textbox', { name: 'Comment' });
  await draft.fill('How many?');
  await stop();
  await expect(button(page, 'Post comment')).toBeDisabled();
  const other = test.info().outputPath('other.md');
  writeFileSync(other, source);
  expect(await start(new URL(url).host, other)).toBe(url);
  await expect(page.locator('#filename')).toHaveText('other.md', { timeout: 15000 });
  await expect(page).toHaveTitle('other.md · doct');
  await expect(draft).toHaveValue('How many?');
  await expect(button(page, 'Post comment')).toBeDisabled();
  await expect(page.locator('#warning')).toContainText('Use selection');
  expect(await page.evaluate(() => CSS.highlights.has('draft'))).toBe(false);
  await page.locator('#document em').dblclick();
  await button(page, 'Use selection').click();
  await button(page, 'Post comment').click();
  await expect(page.locator('#threads [data-thread-id]')).toContainText('How many?');
  expect(cli('threads', file).threads).toEqual([]);
  expect(cli('threads', other).threads).toMatchObject([{ original_quote: 'worker' }]);
});

test('reject an in-flight comment and clear selection on an identical namesake without a review', async ({ page, session }) => {
  const { open, file, stop, start, cli } = session;
  const source = 'Keep the **queue** or use a *worker*?';
  const url = await open(source);
  await page.locator('#document strong').dblclick();
  await button(page, 'Comment').click();
  const draft = page.getByRole('textbox', { name: 'Comment' });
  await draft.fill('How many?');

  // Hold the actual browser request until the same port serves another plan.md.
  const { promise: pending, resolve } = Promise.withResolvers();
  await page.route('**/api/threads', route => resolve(route), { times: 1 });
  await button(page, 'Post comment').click();
  const post = await pending;
  await page.locator('#document em').dblclick();
  await expect(button(page, 'Use selection')).toBeVisible();
  await stop();
  await expect(page.locator('#connection')).toHaveText('Reconnecting');
  mkdirSync(test.info().outputPath('other'));
  const other = test.info().outputPath('other', 'plan.md');
  writeFileSync(other, source);
  expect(await start(new URL(url).host, other)).toBe(url);
  const response = page.waitForResponse(res => res.url() === `${url}/api/threads`);
  await post.continue();
  expect((await response).status()).toBe(409);
  await expect(page.locator('#connection')).toHaveText('Live', { timeout: 15000 });
  await expect(draft).toHaveValue('How many?');
  await expect(page.locator('#warning')).toContainText('Use selection');
  await expect(button(page, 'Post comment')).toBeDisabled();
  await expect(button(page, 'Use selection')).toBeHidden();
  expect(await page.evaluate(() => getSelection().isCollapsed)).toBe(true);
  expect(existsSync(`${file}.doct.json`)).toBe(false);
  expect(existsSync(`${other}.doct.json`)).toBe(false);

  await page.locator('#document em').dblclick();
  await button(page, 'Use selection').click();
  await button(page, 'Post comment').click();
  await expect(page.locator('#cards')).toContainText('How many?');
  expect(cli('threads', other).threads).toMatchObject([{ original_quote: 'worker' }]);
});

test('keep a selection on review initialization but invalidate it on review replacement', async ({ page, session }) => {
  const { open, cli, file } = session;
  const source = 'Use a **queue**.';
  await open(source);
  await page.locator('#document strong').dblclick();
  await button(page, 'Comment').click();
  const draft = page.getByRole('textbox', { name: 'Comment' });
  await draft.fill('How many?');
  cli('comment', file, '--quote', 'queue', '--body', 'First review');
  await expect(page.locator('#cards')).toContainText('First review');
  await expect(button(page, 'Post comment')).toBeEnabled();

  const other = test.info().outputPath('other.md');
  writeFileSync(other, source);
  cli('comment', other, '--quote', 'queue', '--body', 'New review');
  renameSync(`${other}.doct.json`, `${file}.doct.json`);
  await expect(page.locator('#cards')).toContainText('New review');
  await expect(draft).toHaveValue('How many?');
  await expect(button(page, 'Post comment')).toBeDisabled();
  await expect(page.locator('#warning')).toContainText('Use selection');
});

test('reveal a passage in a horizontally overflowing table from the margin', async ({ page, session }) => {
  const { open, cli, file } = session;
  await page.setViewportSize({ width: 900, height: 720 });
  await open(`Results\n\n|${' a |'.repeat(20)} Z |\n|${' --- |'.repeat(21)}`);
  const target = page.locator('#document table').getByText('Z', { exact: true });
  const { thread } = cli('highlight', file, '--quote', 'Z');
  await expect(target).toHaveCount(1);
  await expect(target).not.toBeInViewport();
  await card(page, thread.id).getByRole('link').click();
  await expect(target).toBeInViewport({ ratio: 1 });
});

test('decline unmapped endpoints and require a fresh selection after a stale draft', async ({ page, session }) => {
  const { open, cli, file } = session;
  await open('&amp;\n\nUse a **queue**.');
  await selectLine(page, page.locator('#document p').first(), '&');
  await expect(page.locator('#guidance')).toContainText(/cannot use/i);
  await button(page, 'Clear selection').click();
  await page.locator('#document strong').dblclick();
  await button(page, 'Comment').click();
  const draft = page.getByRole('textbox', { name: 'Comment' });
  await draft.fill('How many?');
  writeFileSync(file, 'Keep the queue. Add a **worker**.');
  await expect(page.locator('#warning')).toContainText(/document changed/i);
  await expect(button(page, 'Post comment')).toBeDisabled();
  await expect(draft).toHaveValue('How many?');
  expect(cli('threads', file).threads).toEqual([]);
  await page.locator('#document strong').dblclick();
  await button(page, 'Use selection').click();
  await button(page, 'Post comment').click();
  await expect(page.locator('#threads [data-thread-id]')).toContainText('How many?');
  expect(cli('threads', file).threads).toMatchObject([{ original_quote: 'worker' }]);
});
