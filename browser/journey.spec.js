const { expect } = require('@playwright/test');
const { existsSync, readFileSync, writeFileSync } = require('node:fs');
const { test, openLive, painted } = require('./open');
const { button, card, message, change, confirm, copyLink, expand, maintain } = require('./discussion');

test('post at the second occurrence, edit a formatted reply and revisit by link', { tag: '@journey' }, async ({ page, session }) => {
  const { open, cli, file } = session;
  const source = 'é queue **shared queue today**.';
  const requests = [], external = [], dialogs = [];
  page.on('request', request => {
    if (new URL(request.url()).hostname !== '127.0.0.1') external.push(request.url());
    if (request.url().endsWith('/api/threads')) requests.push(request.postDataJSON());
  });
  page.on('dialog', dialog => {
    dialogs.push(dialog.message());
    return dialog.dismiss();
  });
  const url = await open(source);
  await page.getByLabel('Author', { exact: true }).fill('Sam');
  // Keep both selection endpoints inside the same text run across engines.
  await page.locator('#document strong').dblclick();
  await button(page, 'Comment').click();
  const question = 'Is this **durable**?';
  await page.getByRole('textbox', { name: 'Comment' }).fill(question);
  await button(page, 'Post comment').click();
  await expect(page.locator('.message-body strong')).toHaveText('durable');
  const { document_id, threads: [thread] } = cli('threads', url);
  const start = Buffer.byteLength('é queue **shared ');
  expect(requests).toMatchObject([{ op: 'comment', expected_document_id: '', start, quote: 'queue' }]);
  expect(thread).toMatchObject({ author: 'Sam', location: { state: 'attached', start, end: start + 5 },
    messages: [{ author: 'Sam', body: question }] });
  const note = card(page, thread.id);
  await button(note, 'Reply').click();
  const raw = '<button data-start="0">Fake control</button>';
  const body = `*shared queue today* via \`flush()\`\n\n${raw}\n\n<script>alert(1)</script>\n\n` +
    '<img src="https://example.invalid/raw">\n\n[bad](javascript:alert(2)) ![remote](https://example.invalid/image)';
  await page.getByRole('textbox', { name: 'Reply' }).fill(body);
  await button(page, 'Post reply').click();
  await expect(note.locator('.message-body code')).toHaveText('flush()');
  expect(requests[1]).toMatchObject({ op: 'reply', id: thread.id, expected_document_id: document_id });
  const reply = cli('thread', file, thread.id).thread.messages[1];
  expect(reply.body).toBe(body);
  const entry = message(note, reply.id);
  const formatted = entry.locator('.message-body');
  await expect(formatted).toContainText(raw);
  await expect(formatted).toContainText('<script>alert(1)</script>');
  await expect(formatted.locator('a, button, img, script, [data-start]')).toHaveCount(0);
  await formatted.locator('em').dblclick();
  expect(await page.evaluate(() => getSelection().toString().trim())).toBe('queue');
  await expect(page.getByRole('group', { name: 'Selection actions' })).toBeHidden();
  await maintain(entry, 'Edit');
  await expect(page.locator('#message')).toHaveValue(body);
  const correction = 'Actually, use `commit()`.';
  await page.locator('#message').fill(correction);
  await button(page, 'Save changes').click();
  await expect(formatted.locator('code')).toHaveText('commit()');
  await expect(entry).toContainText(/edited by/i);
  await confirm(page, entry, 'Delete reply');
  await expect(entry).toContainText('Reply deleted');
  await expect(entry).not.toContainText('commit()');
  await button(entry, 'Undo deletion').click();
  await expect(formatted.locator('code')).toHaveText('commit()');
  await button(note, 'Resolve').click();
  await expect(button(note, 'Reopen')).toBeVisible();
  await page.goto(`${url}/#thread-${thread.id}`);
  await page.reload();
  await expect(note).toHaveAttribute('aria-current', 'true');
  expect(await painted(page, 'active')).toEqual(['queue']);
  await button(note, 'Reopen').click();
  await expect(button(note, 'Resolve')).toBeVisible();
  expect(cli('thread', file, thread.id).thread).toMatchObject({ status: 'open',
    messages: [{ body: question }, { id: reply.id, body: correction }] });
  expect(readFileSync(file, 'utf8')).toBe(source);
  expect(external).toEqual([]);
  expect(dialogs).toEqual([]);
});

test('follow a filtered message through Back and Forward without adding it to results', { tag: '@journey' }, async ({ page, session }) => {
  const { file, cli, start } = session;
  writeFileSync(file, 'First and second.');
  const [first, second] = ['First', 'second'].map(quote =>
    cli('comment', file, '--quote', quote, '--body', 'A question').thread);
  cli('resolve', file, first.id);
  const url = await start();
  await openLive(page, url);
  const resolved = card(page, first.id);
  const entry = message(resolved, first.messages[0].id);
  const open = card(page, second.id);
  const link = await copyLink(page, entry);
  await button(page, 'Settings').click();
  await page.getByLabel('Show resolved threads').uncheck();
  await page.keyboard.press('Escape');
  await expect(resolved).toBeHidden();
  await page.goto('about:blank');
  await openLive(page, link);
  await expect(entry).toBeFocused();
  await expect(resolved.locator('.unread')).toBeVisible();
  await expect(page.locator('#total')).toHaveText('1');

  await resolved.getByRole('link').click();
  await expect(resolved).toBeFocused();
  await expect(resolved.locator('.unread')).toBeHidden();
  await page.goBack();
  await expect(entry).toBeFocused();
  await expect(entry).toHaveAttribute('aria-current', 'true');
  cli('reply', url, second.id, '--body', 'Peer response');
  await expect(open).toContainText('Peer response');
  await expect(entry).toBeFocused();
  await page.goForward();
  await expect(resolved).toBeFocused();
  await expect(entry).not.toHaveAttribute('aria-current', 'true');
  await expect(page.locator('#total')).toHaveText('1');
  await page.keyboard.press('j');
  await expect(open).toBeFocused();
  await expect(resolved).toBeHidden();
  await page.goBack();
  await expect(resolved).toBeFocused();
  await page.goBack();
  await expect(entry).toBeFocused();
  await page.goForward();
  await expect(resolved).toBeFocused();
  await page.goForward();
  await expect(open).toBeFocused();
  await expect(resolved).toBeHidden();
});

test('use only the keyboard to find repeated bytes, hidden syntax and headings', { tag: '@journey' }, async ({ page, session }) => {
  const source = `## Plan\n\né Target\n\n${'More context.\n\n'.repeat(24)}## Plan\n\n*Target*\n\n[read](hidden-destination)`;
  const url = await session.open(source);
  const keys = page.keyboard;
  const document = page.getByRole('article', { name: 'Document' });
  const query = page.locator('#query');
  const hits = page.locator('#results button');
  await expect(button(page, 'Commands')).toBeVisible();
  await expect(button(page, 'Commands')).toHaveAttribute('aria-keyshortcuts', /Control\+k/i);
  await keys.press('Control+k');
  const palette = page.getByRole('dialog', { name: 'Commands' });
  const commands = palette.getByLabel('Find a command');
  await expect(commands).toBeFocused();
  await expect(commands).toHaveCSS('outline-style', 'solid');
  await keys.type('search');
  await keys.press('Enter');
  await expect(palette).toBeHidden();
  await expect(query).toBeFocused();
  await expect(query).toHaveAccessibleName(/search|find/i);
  await keys.type('absent');
  await expect(page.locator('#find-count')).toHaveText(/no matches/i);
  await keys.press('Control+a');
  await keys.type('target');
  await expect(hits).toHaveCount(2);
  const first = Buffer.byteLength(source.slice(0, source.indexOf('Target')));
  const second = Buffer.byteLength(source.slice(0, source.lastIndexOf('Target')));
  for (const [i, start] of [first, second].entries()) {
    await expect(hits.nth(i)).toHaveAttribute('data-start', String(start));
    await expect(hits.nth(i)).toHaveAttribute('data-end', String(start + 6));
  }
  await keys.press('Enter');
  await expect(button(page, 'Comment on match')).toBeFocused();
  const target = document.locator('em');
  await expect(target).not.toBeInViewport();
  await keys.press(']');
  await expect(target).toBeInViewport();
  expect(await painted(page, 'match')).toEqual(['Target']);
  await keys.press('[');
  await expect(target).not.toBeInViewport();
  await keys.press('o');
  await expect(hits.first()).toBeFocused();
  await keys.press('ArrowDown');
  await expect(hits.nth(1)).toBeFocused();
  await keys.press('Enter');
  const heading = document.getByRole('heading', { name: 'Plan' }).nth(1);
  await expect(heading).toBeFocused();
  await expect(heading).toBeInViewport();
  await keys.press('/');
  await expect(query).toBeFocused();
  await keys.press('Control+a');
  await keys.type('hidden-destination');
  await expect(hits).toHaveCount(1);
  await keys.press('Enter');
  await expect(page.locator('#source-match')).toBeFocused();
  await expect(page.locator('#source-match')).toContainText('hidden-destination');
  await keys.press('Control+k');
  await expect(commands).toBeFocused();
  await keys.press('Escape');
  await expect(page.locator('#source-match')).toBeFocused();
  expect(page.url()).not.toContain('hidden-destination');
  expect(new URL(page.url()).origin).toBe(url);
  expect(existsSync(`${session.file}.doct.json`)).toBe(false);
  expect(readFileSync(session.file, 'utf8')).toBe(source);
});

test('recover lost reading focus on a new revision without disturbing typing', { tag: '@journey' }, async ({ page, session }) => {
  const { file, cli, start } = session;
  const source = '## Plan\n\nFirst\n\n## Plan\n\n[read](hidden-destination)\n\n';
  writeFileSync(file, source);
  const { thread } = cli('comment', file, '--quote', 'First', '--body', 'A question');
  await openLive(page, await start());
  const article = page.locator('#document');
  const keys = page.keyboard;
  await expect(article).toContainText('First');
  await keys.press('o');
  await keys.press('ArrowDown');
  await keys.press('Enter');
  await expect(article.getByRole('heading').nth(1)).toBeFocused();
  writeFileSync(file, source + 'Another paragraph.');
  await expect(article).toContainText('Another paragraph.');
  await expect(button(page, 'Outline')).toBeFocused();
  await expect(button(page, 'Outline')).toBeInViewport();

  await keys.press('/');
  await keys.type('hidden-destination');
  await keys.press('Enter');
  await expect(page.locator('#source-match')).toBeFocused();
  writeFileSync(file, source + 'Changed again.');
  await expect(article).toContainText('Changed again.');
  await expect(button(page, 'Search')).toBeFocused();
  await keys.press('/');
  await page.locator('#query').fill('');
  await keys.press('Escape');
  await page.getByLabel('Author', { exact: true }).fill('Jo');
  await button(card(page, thread.id), 'Reply').press('Enter');
  const editor = page.getByRole('textbox', { name: 'Reply' });
  await expect(editor).toBeFocused();
  await keys.type('Still ');
  writeFileSync(file, source + 'Last change.');
  await expect(article).toContainText('Last change.');
  await expect(editor).toBeFocused();
  await keys.type('typing');
  await expect(editor).toHaveValue('Still typing');
});

test('return from Commands after a live refresh without overriding a chosen destination', { tag: '@journey' }, async ({ page, session }) => {
  const { file, cli, start } = session;
  writeFileSync(file, 'First and second.');
  const [first, second] = ['First', 'second'].map(quote =>
    cli('comment', file, '--quote', quote, '--body', 'A question').thread);
  const url = await start();
  await openLive(page, url);
  const opener = card(page, first.id);
  const destination = card(page, second.id);
  const query = page.getByLabel('Find a command');
  const keys = page.keyboard;
  await expect(opener).toBeVisible();
  await keys.press('j');
  await expect(opener).toBeFocused();
  await keys.press('?');
  await expect(query).toBeFocused();
  cli('reply', url, first.id, '--body', 'Peer response');
  await expect(opener).toContainText('Peer response');
  await expect(query).toBeFocused();
  await keys.press('Escape');
  await expect(opener).toBeFocused();
  await expect(opener).toBeInViewport();

  await keys.press('Control+k');
  await keys.type('next thread');
  cli('reply', url, first.id, '--body', 'Another response');
  await expect(opener).toContainText('Another response');
  await keys.press('Enter');
  await expect(destination).toBeFocused();
  await expect(destination).toHaveAttribute('aria-current', 'true');

  await keys.press('?');
  await expect(query).toBeFocused();
  change(session, 'delete-thread', second.id);
  await expect(destination).toHaveCount(0);
  await button(page.getByRole('dialog'), 'Close').press('Enter');
  await expect(button(page, 'Commands')).toBeFocused();
  await expect(button(page, 'Commands')).toBeInViewport();
  await expect(opener).not.toHaveAttribute('aria-current', 'true');
});

test('return from message dialogs to the same control after a peer replies', { tag: '@journey' }, async ({ page, session }) => {
  const { file, cli, start } = session;
  writeFileSync(file, 'First and second.');
  const { thread } = cli('comment', file, '--quote', 'First', '--body', 'Opening question');
  const url = await start();
  await openLive(page, url);
  const note = card(page, thread.id);
  const entry = message(note, thread.messages[0].id);
  const dialog = page.getByRole('dialog');
  for (const action of ['Copy link', 'Delete comment']) {
    if (action === 'Delete comment') await expand(entry, 'Message actions');
    const control = button(entry, action);
    await control.press('Enter');
    await expect(dialog).toBeVisible();
    const body = `Peer reply during ${action}`;
    cli('reply', url, thread.id, '--body', body);
    await expect(note).toContainText(body);
    if (action === 'Copy link') await page.keyboard.press('Escape');
    else await button(dialog, 'Cancel').press('Enter');
    await expect(control).toBeFocused();
    await expect(control).toBeInViewport();
  }
  await expect(entry).toContainText('Opening question');

  // A replacement review can reuse both the thread and message IDs.
  await button(entry, 'Delete comment').press('Enter');
  await expect(dialog).toBeVisible();
  const path = `${file}.doct.json`;
  writeFileSync(path, JSON.stringify({ ...JSON.parse(readFileSync(path, 'utf8')), document_id: 'another-review' }));
  await expect(dialog).toBeHidden();
  await expect(button(page, 'Commands')).toBeFocused();
  await expect(entry).toContainText('Opening question');
});

test('return keyboard focus after filtering out the search opener without stealing a result', { tag: '@journey' }, async ({ page, session }) => {
  const { file, cli, start } = session;
  writeFileSync(file, 'First and second.');
  const first = cli('comment', file, '--quote', 'First', '--body', 'Opening question').thread;
  const second = cli('comment', file, '--quote', 'second', '--body', 'Side topic').thread;
  await openLive(page, await start());
  const opener = card(page, first.id);
  const result = message(card(page, second.id), second.messages[0].id);
  const keys = page.keyboard;
  await expect(opener).toBeVisible();
  await keys.press('j');
  await expect(opener).toBeFocused();
  await keys.press('/');
  await expect(page.locator('#query')).toBeFocused();
  await keys.type('side');
  await expect(opener).toBeHidden();
  await keys.press('Escape');
  const search = button(page, 'Search');
  await expect(search).toBeFocused();
  await expect(search).toBeInViewport();
  await expect(opener).toHaveAttribute('aria-current', 'true');
  await keys.press('Enter');
  await expect(page.locator('#query')).toBeFocused();
  await keys.press('Enter');
  await expect(result).toBeFocused();
  await expect(result).toBeInViewport();
  await keys.press('/');
  await expect(page.locator('#query')).toBeFocused();
  await keys.press('Escape');
  await expect(result).toBeFocused();
});

test('return to Search after editing away the only match by keyboard', { tag: '@journey' }, async ({ page, session }) => {
  const { file, cli, start } = session;
  writeFileSync(file, 'Shared queue.');
  const { thread } = cli('comment', file, '--quote', 'queue', '--body', 'A typpoo');
  await openLive(page, await start());
  const note = card(page, thread.id);
  const entry = message(note, thread.messages[0].id);
  const keys = page.keyboard;
  await expect(entry).toBeVisible();
  await keys.press('/');
  await expect(page.locator('#query')).toBeFocused();
  await keys.type('typpoo');
  await keys.press('Enter');
  await expect(entry).toBeFocused();
  await keys.press('Tab');
  await keys.press('Tab');
  await expect(entry.getByText('Message actions', { exact: true })).toBeFocused();
  await keys.press('Enter');
  await keys.press('Tab');
  await expect(button(entry, 'Edit')).toBeFocused();
  await keys.press('Enter');
  await expect(page.locator('#message')).toBeFocused();
  await keys.press('Control+a');
  await keys.type('Corrected');
  await keys.press('Tab');
  await keys.press('Tab');
  await expect(button(page, 'Save changes')).toBeFocused();
  await keys.press('Enter');
  await expect(entry).toContainText('Corrected');
  await expect(note).toBeHidden();
  const search = button(page, 'Search');
  await expect(search).toBeFocused();
  await expect(search).toBeInViewport({ ratio: 1 });
  expect(await search.evaluate(el => el.matches(':focus-visible'))).toBe(true);
  await keys.press('Enter');
  await expect(page.locator('#query')).toBeFocused();
  await expect(page.locator('#query')).toHaveValue('typpoo');
});

test('intersect filters and resurface an active discussion only for the right reader', { tag: '@journey' }, async ({ page, browser, session }) => {
  const { file, cli, start } = session;
  writeFileSync(file, 'Sizing: first, second, third or fourth?');
  function ask(quote, author, assignee) {
    const { thread } = cli('comment', file, '--quote', quote, '--body', 'Capacity?', '--author', 'Ada');
    cli('assign', file, thread.id, '--to', assignee);
    return cli('reply', file, thread.id, '--body', 'Check sizing', '--author', author).thread;
  }
  const wrongOwner = ask('first', 'Jo', 'Sam');
  const resolved = ask('second', 'Jo', 'Lee');
  cli('resolve', file, resolved.id);
  const wrongAuthor = ask('third', 'Kim', 'Lee');
  const target = ask('fourth', 'Jo', 'Lee');
  const review = `${file}.doct.json`;
  const before = readFileSync(review, 'utf8');
  const url = await start();
  await openLive(page, url);
  const note = card(page, target.id);
  const unread = note.locator('.unread');
  const results = page.locator('#results');
  const hits = results.locator('button');
  const filter = async () => {
    await page.keyboard.press('/');
    await expect(page.locator('#query')).toBeFocused();
    await page.locator('#filter-assignee').fill('Lee');
    await page.locator('#filter-status').selectOption('open');
    await expect(results.locator(`[data-thread-id="${wrongOwner.id}"], [data-thread-id="${resolved.id}"]`)).toHaveCount(0);
    await expect(results.locator(`[data-thread-id="${wrongAuthor.id}"]`).first()).toBeVisible();
    await page.locator('#filter-author').fill('Jo');
    await page.locator('#filter-unread').check();
    await page.locator('#query').fill('sizing');
  };
  await expect(unread).toBeVisible();
  await filter();
  await expect(hits).toHaveCount(1);
  await expect(hits).toHaveAttribute('data-thread-id', target.id);
  await expect(hits).toHaveAttribute('data-message-id', target.messages[1].id);
  await page.keyboard.press('Enter');
  await expect(message(note, target.messages[1].id)).toHaveAttribute('aria-current', 'true');
  await expect(unread).toBeHidden();
  await expect(card(page, wrongAuthor.id)).toBeHidden();
  await page.goto('about:blank');
  await openLive(page, url);
  await expect(note).toBeVisible();
  await expect(unread).toBeHidden();
  const author = page.getByLabel('Author', { exact: true });
  const original = await author.inputValue();
  await author.fill('Another reviewer');
  await expect(unread).toBeVisible();
  await author.fill(original);
  await expect(unread).toBeHidden();
  const other = await browser.newPage();
  try {
    await openLive(other, url);
    await expect(card(other, target.id).locator('.unread')).toBeVisible();
  } finally {
    await other.close();
  }
  await note.getByRole('link').click();
  await expect(note).toHaveAttribute('aria-current', 'true');
  expect(readFileSync(review, 'utf8')).toBe(before);
  const latest = cli('reply', url, target.id, '--body', 'New evidence', '--author', 'Jo').thread.messages.at(-1);
  const after = readFileSync(review, 'utf8');
  await expect(note).toContainText('New evidence');
  await expect(note).toHaveAttribute('aria-current', 'true');
  await expect(unread).toBeVisible();
  await filter();
  await expect(hits).toHaveAttribute('data-thread-id', target.id);
  await page.keyboard.press('Escape');
  await page.keyboard.press('u');
  await expect(note).toHaveAttribute('aria-current', 'true');
  await expect(message(note, latest.id)).toBeFocused();
  await expect(message(note, latest.id)).toBeInViewport();
  await expect(unread).toBeHidden();
  await page.keyboard.press('/');
  await expect(page.locator('#filter-unread')).toBeChecked();
  await expect(hits).toHaveCount(0);
  await page.keyboard.press('Escape');
  expect(readFileSync(review, 'utf8')).toBe(after);
});

for (const state of ['collapsed', 'filtered']) {
  test(`restore a draft without reading a new reply in a ${state} thread`, { tag: '@journey' }, async ({ page, session }) => {
    const { file, cli, start } = session;
    writeFileSync(file, 'Use a shared queue.');
    const { thread } = cli('comment', file, '--quote', 'queue', '--body', 'Which one?', '--author', 'Ada');
    await openLive(page, await start());
    const note = card(page, thread.id);
    const unread = note.locator('.unread');
    const draft = page.getByRole('textbox', { name: 'Reply' });
    const authorFilter = page.locator('#filter-author');
    await note.getByRole('link').click();
    await button(note, 'Reply').click();
    await draft.fill('My suggestion');
    await page.reload();
    await expect(page.getByRole('region', { name: 'Saved drafts' })).toContainText('My suggestion');
    await expect(unread).toBeHidden();

    if (state === 'collapsed') {
      await button(note, 'Collapse thread').click();
    } else {
      await button(page, 'Search').click();
      await authorFilter.fill('Kim');
      await page.keyboard.press('Escape');
      await expect(note).toBeHidden();
    }
    const latest = cli('reply', file, thread.id, '--body', 'New evidence', '--author', 'Jo').thread.messages.at(-1);
    const entry = message(note, latest.id);
    await expect(entry).toContainText('New evidence');
    await expect(entry).toBeHidden();
    await button(page, 'Restore draft').click();
    await expect(draft).toBeFocused();
    await expect(draft).toHaveValue('My suggestion');
    await expect(entry).toBeHidden();

    if (state === 'filtered') {
      await button(page, 'Search').click();
      await authorFilter.fill('Jo');
      await page.locator('#filter-unread').check();
      await expect(page.locator('#results button')).toHaveAttribute('data-thread-id', thread.id);
      await page.keyboard.press('Escape');
    }
    await expect(unread).toBeVisible();
    await button(page, 'Next unread').click();
    await expect(entry).toBeFocused();
    await expect(entry).toBeInViewport();
    await expect(unread).toBeHidden();
    await expect(draft).toHaveValue('My suggestion');
    await page.reload();
    await expect(entry).toBeVisible();
    await expect(unread).toBeHidden();
  });
}

test('keep a detached result by identity and never redirect its pending reply', { tag: '@journey' }, async ({ page, session }) => {
  const { file, cli, start } = session;
  writeFileSync(file, 'Use a pool, a queue or a worker.');
  const [first, selected, last] = ['pool', 'queue', 'worker'].map(quote =>
    cli('comment', file, '--quote', quote, '--body', 'Review item').thread);
  await openLive(page, await start());
  const note = card(page, selected.id);
  await expect(note).toBeVisible();
  await page.keyboard.press('/');
  await page.locator('#query').fill('Review item');
  const hits = page.locator('#results button');
  await expect(hits).toHaveCount(3);
  await hits.nth(1).click();
  await expect(note).toHaveAttribute('aria-current', 'true');
  change(session, 'edit', first.id, first.messages[0].id, 'Superseded');
  writeFileSync(file, 'An unrelated queue now exists.\n\nUse a worker.');
  await expect(note.locator('.placement')).toHaveText(/detached/i);
  await expect(note).toHaveAttribute('aria-current', 'true');
  expect(await painted(page, 'active')).toEqual([]);
  await page.keyboard.press('/');
  await expect(hits).toHaveCount(2);
  await expect(hits.first()).toHaveAttribute('data-thread-id', selected.id);
  await hits.first().click();
  await page.keyboard.press('r');
  const draft = page.getByRole('textbox', { name: 'Reply' });
  await expect(draft).toBeFocused();
  await page.keyboard.type('rjku/o[]?');
  await expect(page.locator('#composer blockquote')).toHaveText('queue');
  change(session, 'delete-thread', selected.id);
  await expect(note).toHaveCount(0);
  await expect(page.locator('#link-warning')).toBeVisible();
  await expect(card(page, last.id)).not.toHaveAttribute('aria-current', 'true');
  await expect(draft).toHaveValue('rjku/o[]?');
  await expect(button(page, 'Post reply')).toBeDisabled();
  await button(page, 'Cancel').click();
  await page.keyboard.press('/');
  await expect(hits).toHaveCount(1);
  await expect(hits).toHaveAttribute('data-thread-id', last.id);
  change(session, 'delete', last.id, last.messages[0].id);
  await expect(hits).toHaveCount(0);
  await expect(page.locator('#query')).toBeFocused();
  await page.locator('#query').fill('Superseded');
  await expect(hits).toHaveAttribute('data-thread-id', first.id);
});
