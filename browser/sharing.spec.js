const { expect } = require('@playwright/test');
const { randomBytes } = require('node:crypto');
const { readFileSync, rmSync, writeFileSync } = require('node:fs');
const { pathToFileURL } = require('node:url');
const { gotoReview } = require('./open');
const { test, user, tokenField, signIn, expectSignedOut } = require('./sharing');
const { button, card, message, edit, confirm, copyLink, change, purge, expand, maintain } = require('./discussion');

test('reject bad credentials, restrict a reader and allow a new editor to resolve', async ({ page, context, session }) => {
  const { file, start, cli } = session;
  const documentText = 'CobaltBrief';
  const feedback = 'Quartz amendment pending';
  writeFileSync(file, `<p>${documentText} <strong>proposal</strong>.</p>`);
  const { thread } = cli('comment', file, '--quote', 'proposal', '--body', feedback);
  async function expectNoReviewText() {
    for (const text of [documentText, feedback]) await expect(page.locator('body')).not.toContainText(text);
  }
  const reader = user('Nia', 'reader');
  const editor = user('Morgan', 'editor');
  const url = await start([reader, editor]);
  const urls = [];
  page.on('request', request => urls.push(request.url()));
  await page.goto(url);
  await expect(tokenField(page)).toHaveAttribute('type', 'password');
  await expectNoReviewText();
  await tokenField(page).fill(randomBytes(32).toString('hex'));
  await button(page, 'Sign in').click();
  await expect(page.locator('#login-error')).toContainText(/token/i);
  await expectNoReviewText();

  await signIn(page, reader);
  await expect(page.locator('#permissions')).toBeVisible();
  await expect(page.locator('#document')).toContainText(documentText);
  await expect(page.locator('#cards')).toContainText(feedback);
  await page.locator('#document strong').dblclick();
  expect(await page.evaluate(() => getSelection().toString())).toBe('proposal');
  for (const action of ['Comment', 'Highlight', 'Reply', 'Resolve', 'Reattach']) {
    await expect(button(page, action)).toBeHidden();
  }
  await button(page, 'Search').press('Enter');
  await page.locator('#query').fill('proposal');
  await page.keyboard.press('ArrowDown');
  await page.keyboard.press('Enter');
  await expect(page.getByRole('article', { name: 'Document' })).toBeFocused();
  await expect(button(page, 'Comment on match')).toBeHidden();
  await expect(page.locator('#composer')).toBeHidden();
  const cookies = await context.cookies(url);
  expect(cookies).toMatchObject([{ secure: true, httpOnly: true, sameSite: 'Strict', domain: '127.0.0.1' }]);
  const storage = await page.evaluate(() => JSON.stringify([location.href, localStorage, sessionStorage]));
  expect(JSON.stringify([urls, cookies, storage]).includes(reader.token)).toBe(false);

  await button(page, 'Sign out').click();
  await expectSignedOut(page);
  await expectNoReviewText();
  await signIn(page, editor);
  await expect(page.locator('#document')).toContainText(documentText);
  await expect(page.locator('#cards')).toContainText(feedback);
  await button(page, 'Resolve').click();
  await expect(button(page, 'Reopen')).toBeVisible();
  expect(cli('thread', file, thread.id).thread.status).toBe('resolved');
});

test('revoke a login whose cookie arrived without the actor response', async ({ page, context, session }) => {
  const { file, start } = session;
  writeFileSync(file, '<p>Private proposal</p>');
  const reader = user('Nia', 'reader');
  const url = await start([reader]);
  await page.goto(url);
  await tokenField(page).fill(reader.token);
  // Let Chromium handle the real HTTPS response and Set-Cookie, then
  // interrupt delivery of the actor body to the app.
  await page.evaluate(() => {
    const fetch = window.fetch;
    window.fetch = async (...args) => {
      const response = await fetch(...args);
      if (args[0] === '/api/logout') {
        window.fetch = fetch;
        throw new TypeError('Interrupted');
      }
      if (args[0] !== '/api/login' || !response.ok) return response;
      return new Response(new ReadableStream({
        start(controller) {
          window.interruptLogin = () => controller.error(new TypeError('Interrupted'));
        },
      }));
    };
  });
  await button(page, 'Sign in').click();
  await page.waitForFunction(() => !!window.interruptLogin);
  const cookies = await context.cookies(url);
  expect(cookies).toHaveLength(1);
  const documentStatus = () => page.evaluate(async () => (await fetch('/api/document')).status);
  expect(await documentStatus()).toBe(200);
  await expect(tokenField(page)).toHaveValue('');
  await expect(button(page, 'Sign out')).toBeVisible();
  await page.evaluate(() => window.interruptLogin());
  await expect(page.locator('#login-error')).toContainText(/sign out/i);
  await expect(button(page, 'Sign out')).toBeVisible();
  await expect(tokenField(page)).toHaveValue('');
  await expect(page.locator('#name')).toBeEmpty();
  await expect(page.locator('#role')).toBeEmpty();
  await expect(page.locator('main')).toBeHidden();

  await tokenField(page).fill(randomBytes(32).toString('hex'));
  await button(page, 'Sign in').click();
  await expect(page.locator('#login-error')).toContainText(/token.*sign out/i);

  // Lose a logout request, then lose the response after revocation. The
  // final retry has no cookie and must accept an already-ended session.
  await page.route('**/api/logout', route => route.abort(), { times: 1 });
  await button(page, 'Sign out').click();
  await expect(page.locator('#login-error')).toContainText(/clear cookies/i);
  expect(await documentStatus()).toBe(200);
  await button(page, 'Retry sign out').click();
  await expect.poll(async () => (await context.cookies(url)).length).toBe(0);
  await expect(button(page, 'Retry sign out')).toBeVisible();
  await button(page, 'Retry sign out').click();
  await expectSignedOut(page);
  await context.addCookies(cookies);
  await page.reload();
  await expectSignedOut(page);
  await signIn(page, reader);
});

test('keep sign out available when the first snapshot is interrupted on reload', async ({ page, context, session }) => {
  writeFileSync(session.file, '<p>Private proposal</p>');
  const reader = user('Nia', 'reader');
  const url = await session.start([reader]);
  await page.goto(url);
  await signIn(page, reader);
  await page.route('**/api/document', route => route.abort());
  await page.reload();
  await expect(page.locator('#connection')).toHaveText('Retrying');
  await expect(page.locator('#name')).toBeEmpty();
  await expect(page.locator('#role')).toBeEmpty();
  await expect(button(page.getByRole('article', { name: 'Document' }), 'Retry')).toBeVisible();
  await expect(page.locator('main')).not.toContainText('Private proposal');
  await expect(page.getByRole('navigation')).toBeHidden();
  await button(page, 'Sign out').click();
  await expectSignedOut(page);
  expect(await context.cookies(url)).toHaveLength(0);
});

test('sign out before the first readable snapshot and recover only with a new login', async ({ page, context, session }) => {
  const { file, start } = session;
  writeFileSync(file, '<p>Private proposal</p>');
  const reader = user('Nia', 'reader');
  const url = await start([reader]);
  await page.goto(url);
  await tokenField(page).fill(reader.token);
  const review = `${file}.doct.json`;
  writeFileSync(review, '{');
  await button(page, 'Sign in').click();
  await expect(page.locator('#connection')).toHaveText('Retrying');
  await expect(button(page, 'Sign out')).toBeVisible();
  await expect(page.locator('#account')).toContainText(reader.name);
  await expect(button(page.getByRole('article', { name: 'Document' }), 'Retry')).toBeVisible();
  await expect(page.locator('main')).not.toContainText('Private proposal');
  const cookies = await context.cookies(url);
  expect(cookies).toHaveLength(1);
  await button(page, 'Sign out').click();
  await expectSignedOut(page);
  expect(await context.cookies(url)).toHaveLength(0);

  // A copy of the issued cookie must also stop working after repair.
  rmSync(review);
  await context.addCookies(cookies);
  await page.reload();
  await expectSignedOut(page);
  await signIn(page, reader);
  await expect(page.locator('#document')).toHaveText('Private proposal');
});

test('revoke from a new tab while the document is missing and clear the previous view', async ({ page, context, session }) => {
  const { file, start, cli } = session;
  const source = '<p>Private proposal</p>';
  writeFileSync(file, source);
  cli('comment', file, '--quote', 'proposal', '--body', 'Private feedback');
  const commenter = user('Sam', 'commenter');
  const url = await start([commenter]);
  await page.goto(url);
  await signIn(page, commenter);
  await button(page, 'Reply').click();
  await page.getByRole('textbox', { name: 'Reply' }).fill('Private draft');
  rmSync(file);
  const other = await context.newPage();
  await other.goto(url);
  await expect(other.locator('#connection')).toHaveText('Retrying');
  await button(other, 'Sign out').click();
  await expectSignedOut(other);
  await expectSignedOut(page);

  await tokenField(page).fill(commenter.token);
  await button(page, 'Sign in').click();
  await expect(page.locator('#connection')).toHaveText('Retrying');
  writeFileSync(file, source);
  await expect(page.locator('#connection')).toHaveText('Live');
  await expect(page.locator('#cards')).toContainText('Private feedback');
  await expect(page.locator('#message')).toHaveValue('');
});

// Keep the word inside a text run: browsers can place double-click
// selection endpoints on different sides of the surrounding markup.
const proposal = '<p>Use a <strong>shared queue today</strong>.</p>';

async function postComment(page, { cli, file }) {
  await page.locator('#document strong').dblclick();
  await button(page, 'Comment').click();
  await page.getByRole('textbox', { name: 'Comment' }).fill('Which one?');
  await button(page, 'Post comment').click();
  await expect(page.locator('#cards')).toContainText('Which one?');
  const { threads } = cli('threads', file);
  expect(threads).toMatchObject([{ author: 'Sam', original_quote: 'queue', messages: [{ author: 'Sam', body: 'Which one?' }] }]);
  return threads[0];
}

test('save a comment in an open loopback review', { tag: '@origin' }, async ({ page, session }) => {
  writeFileSync(session.file, proposal);
  await page.goto(await session.start());
  await page.getByLabel('Author', { exact: true }).fill('Sam');
  await postComment(page, session);
});

test('attribute comments to the signed-in user and erase another tab’s draft on logout', { tag: '@origin' }, async ({ page, context, session }) => {
  const { file, start, cli } = session;
  writeFileSync(file, proposal);
  const commenter = user('Sam', 'commenter');
  const url = await start([commenter]);
  await page.goto(url);
  await signIn(page, commenter);
  await expect(page.locator('#permissions')).toBeVisible();
  const thread = await postComment(page, session);
  await expand(card(page, thread.id), 'Message actions');
  await expect(card(page, thread.id).getByText('Thread actions', { exact: true })).toBeHidden();
  await expect(button(page, 'Edit')).toBeVisible();
  await expect(button(page, 'Delete comment')).toBeVisible();
  await expect(button(page, 'Delete thread')).toBeHidden();
  await expect(button(page, 'Remove highlight')).toBeHidden();
  await expect(button(page, 'Resolve')).toBeHidden();
  await expect(button(page, 'Reattach')).toBeHidden();

  const other = await context.newPage();
  await other.goto(url);
  await expect(other.locator('#cards')).toContainText('Which one?');
  await button(page, 'Reply').click();
  await page.getByRole('textbox', { name: 'Reply' }).fill('Private draft');
  cli('reply', file, thread.id, '--body', 'The shared queue.');
  await expect(page.locator('#cards')).toContainText('The shared queue.');
  await button(other, 'Sign out').click();
  await expectSignedOut(other);
  await expectSignedOut(page);
  await page.reload();
  await expectSignedOut(page);
  expect(cli('thread', file, thread.id).thread.messages.map(m => m.body)).toEqual(['Which one?', 'The shared queue.']);
});

test('protect drafts across a replacement login and browser history, including reader shortcuts', { tag: '@journey' }, async ({ page, context, session }) => {
  const { file, start, cli } = session;
  writeFileSync(file, proposal);
  const { thread } = cli('comment', file, '--quote', 'queue', '--body', 'Question');
  const before = readFileSync(`${file}.doct.json`, 'utf8');
  const reviewer = user('Sam', 'commenter');
  const reader = user('Jo', 'reader');
  const url = await start([reviewer, reader]);
  const other = await context.newPage();
  await gotoReview(other, url);
  await expect(tokenField(other)).toBeVisible();
  await gotoReview(page, url);
  await signIn(page, reviewer);
  const entry = card(page, thread.id);
  const message = page.locator('#message');
  const checkPrivate = async () => {
    const stored = await page.evaluate(() => JSON.stringify([localStorage, sessionStorage, location.href]));
    for (const text of [reviewer.token, 'Private reply', 'Private comment', 'queue']) {
      expect(stored.includes(text)).toBe(false);
    }
    await expect(page.locator('#drafts')).toBeHidden();
  };

  await button(entry, 'Reply').click();
  await message.fill('Private reply');
  await checkPrivate();
  // A replacement login for the *same* name still has a new instance.
  await signIn(other, reviewer);
  await expect(tokenField(page)).toBeVisible({ timeout: 10000 });
  await expect(message).toHaveValue('');
  await expect(page.locator('#composer blockquote')).toBeEmpty();
  await page.reload();
  await expect(page.locator('#connection')).toHaveText('Live');
  await expect(message).toHaveValue('');
  await page.locator('#document strong').dblclick();
  await button(page, 'Comment').click();
  await message.fill('Private comment');
  await checkPrivate();

  // Leave a protected selection in the history entry, then change accounts.
  await page.goto('about:blank');
  await button(other, 'Sign out').click();
  await expectSignedOut(other);
  await signIn(other, reader);
  await page.goBack();
  await expect(page.locator('#account')).toContainText(reader.name);
  await expect(page.locator('#connection')).toHaveText('Live');
  await expect(message).toHaveValue('');
  await expect(page.locator('#composer blockquote')).toBeEmpty();
  await checkPrivate();
  await entry.getByRole('link').first().click();
  await expect(entry).toHaveAttribute('aria-current', 'true');
  await page.locator('#commands').click();
  const palette = page.locator('#palette');
  await expect(palette).toBeVisible();
  await expect(palette.getByRole('button', { name: /^(reply|resolve|reopen|comment|highlight)\b/i })).toHaveCount(0);
  await page.keyboard.press('Escape');
  await entry.focus();
  await page.keyboard.press('r');
  await expect(page.locator('#composer')).toBeHidden();
  await expect(button(entry, 'Reply')).toHaveCount(0);
  expect(readFileSync(`${file}.doct.json`, 'utf8')).toBe(before);
});

test('only verified authors can manage their own replies; follow a protected message across login', { tag: '@origin' }, async ({ page, context, session }) => {
  const { file, cli, start } = session;
  const commenter = user('Sam', 'commenter');
  const editor = user('Morgan', 'editor');
  const reader = user('Jo', 'reader');
  writeFileSync(file, proposal);
  const { thread, document_id } = cli('comment', file, '--quote', 'queue', '--body', 'Private question', '--author', 'Sam');
  const legacy = cli('reply', file, thread.id, '--body', 'Identical reply', '--author', 'Sam').thread.messages[1];
  const review = `${file}.doct.json`;
  const original = readFileSync(review, 'utf8');
  expect(JSON.parse(original).version).toBe(1);
  const url = await start([commenter, editor, reader]);
  await page.goto(url);
  await signIn(page, commenter);
  const note = card(page, thread.id);
  await expect(note).toContainText('Private question');
  await expect(note.getByText('Message actions', { exact: true })).toHaveCount(0);
  await expect(button(note, 'Edit')).toHaveCount(0);
  await expect(button(note, 'Delete reply')).toHaveCount(0);
  await expect(button(page, 'Save name')).toBeHidden();
  expect(readFileSync(review, 'utf8')).toBe(original);

  await button(note, 'Reply').click();
  await page.locator('#message').fill(legacy.body);
  await button(page, 'Post reply').click();
  await expand(note, 'Message actions');
  await expect(button(note, 'Delete reply')).toBeVisible();
  const own = cli('thread', file, thread.id).thread.messages[2];
  expect(own).toMatchObject({ author: 'Sam', body: legacy.body });
  expect(JSON.parse(readFileSync(review, 'utf8')).version).toBe(2);
  await expect(button(message(note, legacy.id), 'Edit')).toBeHidden();
  const entry = message(note, own.id);
  const link = await copyLink(page, entry);
  const [base, query] = link.split('#message?');
  expect(new URL(base).href).toBe(`${url}/`);
  expect([...new URLSearchParams(query)].sort()).toEqual([
    ['document', document_id], ['id', own.id], ['thread', thread.id],
  ]);
  await edit(page, entry, 'Corrected reply');
  await expect(button(entry, 'Undo edit')).toBeVisible();
  await maintain(entry, 'Edit');
  await page.locator('#message').fill('Private unsent correction');
  const other = await context.newPage();
  await other.goto(url);
  await button(other, 'Sign out').click();
  await expectSignedOut(other);
  await expectSignedOut(page);
  await other.close();

  const moved = `<h1>Updated plan</h1>\n${proposal}`;
  writeFileSync(file, moved);
  cli('resolve', file, thread.id);
  await page.goto(link);
  await expectSignedOut(page);
  await signIn(page, reader);
  await expect(entry).toHaveAttribute('aria-current', 'true');
  await expect(entry).toBeInViewport();
  await expect(entry).toContainText('Corrected reply');
  await expect(message(note, legacy.id)).not.toHaveAttribute('aria-current', 'true');
  await expect(note.locator('.placement')).toHaveText(/attached/i);
  await expect(note.locator('.status')).toHaveText(/resolved/i);
  await expect(button(entry, 'Copy link')).toBeVisible();
  await expect(note.getByText('Message actions', { exact: true })).toHaveCount(0);
  await expect(note.getByText('Thread actions', { exact: true })).toBeHidden();
  for (const action of ['Edit', 'Delete reply', 'Undo edit', 'Delete thread', 'Remove highlight']) {
    await expect(button(page, action)).toHaveCount(0);
  }
  await expect(page.locator('#message')).toHaveValue('');
  await button(page, 'Sign out').click();
  await signIn(page, editor);
  await expand(note, 'Thread actions');
  await expect(button(note, 'Delete thread')).toBeVisible();
  await expect(page.getByRole('button', { name: /purge/i })).toHaveCount(0);
  await button(note, 'Reopen').click();
  await expect(button(note, 'Reply')).toBeVisible();
  await edit(page, entry, 'Moderated reply');
  await page.goto(link);
  await expect(entry).toHaveAttribute('aria-current', 'true');
  await expect(entry).toContainText('Sam');
  await expect(entry.locator('.edited')).toContainText('Morgan');
  await confirm(page, entry, 'Delete reply');
  await expect(button(entry, 'Undo deletion')).toBeVisible();
  await button(page, 'Sign out').click();
  await signIn(page, commenter);
  await expect(entry).toContainText('Reply deleted');
  await expect(button(entry, 'Undo deletion')).toBeHidden();
  await expect(button(entry, 'Edit')).toBeHidden();
  await expect(button(note, 'Delete thread')).toBeHidden();
  await expect(page.locator('body')).not.toContainText('Moderated reply');
  expect(readFileSync(file, 'utf8')).toBe(moved);
});

test('discard a detached edit on a new protected login even for the same account', async ({ page, context, session }) => {
  const { file, cli, start } = session;
  writeFileSync(file, proposal);
  const { thread } = cli('comment', file, '--quote', 'queue', '--body', 'Original question');
  const review = `${file}.doct.json`;
  const original = readFileSync(review, 'utf8');
  const editor = user('Morgan', 'editor');
  const url = await start([editor]);
  const other = await context.newPage();
  await other.goto(url);
  await expect(tokenField(other)).toBeVisible();
  await page.goto(url);
  await signIn(page, editor);
  const entry = message(page, thread.messages[0].id);
  await maintain(entry, 'Edit');
  const draft = page.locator('#message');
  await draft.fill('Private correction');
  rmSync(review);
  await expect(entry).toHaveCount(0);
  await expect(draft).toHaveValue('Private correction');
  await expect(button(page, 'Save changes')).toBeDisabled();

  // Don't let a stream closure race the replacement cookie: the next
  // successful read must see the new login, not a transient 401.
  await page.route('**/api/document', route => route.abort());
  await signIn(other, editor);
  await page.unroute('**/api/document');
  writeFileSync(review, original);
  await expect(page.locator('#session-note')).toContainText(/session changed/i, { timeout: 10000 });
  await expect(draft).toHaveValue('');
  await expect(page.locator('#composer')).toBeHidden();
  await signIn(page, editor);
  await expect(entry).toContainText('Original question');
  await expect(draft).toHaveValue('');
});

const resource = 'https://127.0.0.1:40123/unsafe';
const source = `<!doctype html><html><head><style>@import url(${resource});</style></head><body>
<script>window.didRun = true</script><img src="${resource}" onerror="window.didRun=true">
<iframe src="${resource}"></iframe><a href="javascript:window.didRun=true">reference</a>
<p>é <em>&amp;</em> go <strong onclick="window.didRun=true">go</strong>.</p>
</body></html>`;
const startOfSecondGo = Buffer.byteLength(source.slice(0, source.lastIndexOf('go')));

async function expectInert(page) {
  const doc = page.locator('#document');
  await expect(doc.locator('p').filter({ hasText: 'é' })).toHaveText('é & go go.');
  await expect(doc.locator('script, style, iframe, [src], [onclick], [onerror], [href^="javascript:" i]')).toHaveCount(0);
  expect(await page.evaluate(() => window.didRun)).toBeUndefined();
}

test('annotate repeated text in inert existing HTML without guessing at entity boundaries', async ({ page, session }) => {
  const { file, start, cli } = session;
  writeFileSync(file, source);
  const url = await start();
  const unexpected = [];
  page.on('request', request => {
    if (new URL(request.url()).origin !== url) unexpected.push(request.url());
  });
  await page.goto(url);
  await expect(page.locator('#document em')).toHaveText('&');
  expect(await page.evaluate(() => window.find('&') && getSelection().toString())).toBe('&');
  await expect(page.locator('#guidance')).toContainText(/cannot use/i);
  await expect(button(page, 'Highlight')).toBeHidden();
  await button(page, 'Clear selection').click();
  const second = page.locator('#document strong');
  await second.dblclick();
  await button(page, 'Highlight').click();
  await expect(page.locator('#cards [data-thread-id]')).toHaveCount(1);
  expect(cli('threads', file).threads).toMatchObject([{
    original_quote: 'go', location: { state: 'attached', start: startOfSecondGo, end: startOfSecondGo + 2 },
  }]);
  expect(await second.evaluate(el => [...CSS.highlights.get('threads')].map(range =>
    [range.toString(), el.contains(range.startContainer)]))).toEqual([['go', true]]);
  await expectInert(page);
  expect(unexpected).toEqual([]);
  expect(readFileSync(file, 'utf8')).toBe(source);
});

test('review and navigate HTML after a skipped button containing an SVG title', async ({ page, context, session }, info) => {
  const { file, start, cli, run } = session;
  const html = '<button>Déjà Approved<script>window.didRun=true</script><svg onload="window.didRun=true"><title/></svg></button>' +
    '<h1>Budget</h1><p>Approved</p>';
  writeFileSync(file, html);
  const doc = page.locator('#document');
  const heading = doc.getByRole('heading', { level: 1, name: 'Budget' });
  async function expectReading() {
    await expect(heading).toBeVisible();
    await expect(doc.locator('p')).toHaveText('Approved');
    await expect(doc.locator('p')).toBeVisible();
    await expect(doc).not.toContainText('Déjà');
    await expect(doc.locator('button, svg, script, [onload]')).toHaveCount(0);
    expect(await page.evaluate(() => window.didRun)).toBeUndefined();
  }

  await page.goto(await start());
  await expectReading();
  expect(await page.evaluate(() => window.find('Approved') && getSelection().toString())).toBe('Approved');
  await button(page, 'Highlight').click();
  await expect(page.locator('#cards [data-thread-id]')).toHaveCount(1);
  const offset = Buffer.byteLength(html.slice(0, html.lastIndexOf('Approved')));
  expect(cli('threads', file).threads).toMatchObject([{
    original_quote: 'Approved', location: { state: 'attached', start: offset, end: offset + Buffer.byteLength('Approved') },
  }]);

  const reviewed = info.outputPath('reviewed.html');
  run('export', file, '--html', '-o', reviewed, '--with-discussions');
  await context.setOffline(true);
  await page.goto(pathToFileURL(reviewed).href);
  await expectReading();
  await expect(doc.locator('p mark')).toHaveText('Approved');
  const outline = page.getByLabel('Jump to heading');
  await expect(outline.locator('option')).toHaveText(['Contents', 'Budget']);
  await outline.selectOption({ label: 'Budget' });
  await expect(heading).toBeFocused();
});

test('reveal nested export headings and exact discussion marks only on a jump', async ({ page, context, session }, info) => {
  const { file, cli, run } = session;
  const quote = 'check <strong>the queue</strong> now';
  const body = 'Does this include paused work?';
  const summaryQuote = 'Recovery options';
  const summaryBody = 'When should operators use recovery?';
  const background = '<p>Background notes.</p>'.repeat(24);
  writeFileSync(file, `${background}
<details><summary>${summaryQuote}</summary>
  <details><summary>Queue recovery</summary>
    <h1>Recover queued work</h1><p>To resume, ${quote} before restarting.</p>
  </details>
  <details><summary>Other recovery steps</summary><p>Restore a backup.</p></details>
</details>
<details open><summary>Operator notes</summary><p>Keep this visible.</p></details>
${background}`);
  cli('comment', file, '--quote', quote, '--body', body);
  cli('comment', file, '--quote', summaryQuote, '--body', summaryBody);
  const reviewed = info.outputPath('reviewed.html');
  run('export', file, '--html', '-o', reviewed, '--with-discussions');

  await context.setOffline(true);
  await page.setViewportSize({ width: 390, height: 700 });
  await page.goto(pathToFileURL(reviewed).href);
  const doc = page.locator('#document');
  const outer = doc.locator(':scope > details').first();
  const inner = outer.locator('details').first();
  const unrelated = outer.locator('details').last();
  const openNotes = doc.locator(':scope > details').last();
  const heading = inner.locator('h1');
  const marks = inner.locator('mark');
  const card = page.locator('#threads .card').filter({ hasText: body });
  const summary = outer.locator(':scope > summary');
  const summaryMark = summary.locator('mark');
  const summaryCard = page.locator('#threads .card').filter({ hasText: summaryBody });
  async function expectDisclosures(revealed) {
    await expect(outer).toHaveJSProperty('open', revealed);
    await expect(inner).toHaveJSProperty('open', revealed);
    await expect(unrelated).toHaveJSProperty('open', false);
    await expect(openNotes).toHaveJSProperty('open', true);
  }

  await expectDisclosures(false);
  const outline = page.getByLabel('Jump to heading');
  await outline.selectOption({ label: 'Recover queued work' });
  await expectDisclosures(true);
  await expect(heading).toBeFocused();
  await expect(heading).toBeInViewport();
  await expect(outline.locator('option:checked')).toHaveText('Contents');

  const innerSummary = inner.locator(':scope > summary');
  await innerSummary.click();
  await expect(summaryMark).toHaveText(summaryQuote);
  await summaryMark.click();
  await expectDisclosures(false);
  await expect(page.locator('#threads .card[aria-current]')).toHaveCount(0);

  await doc.focus();
  await page.keyboard.press('Tab');
  await expect(summary).toBeFocused();
  await page.keyboard.press('Enter');
  await expect(outer).toHaveJSProperty('open', true);
  await page.keyboard.press('Tab');
  await expect(innerSummary).toBeFocused();

  await page.getByRole('link', { name: 'Threads (2)', exact: true }).click();
  await expect(summaryCard.locator('.placement')).toHaveText('attached');
  await button(summaryCard, 'Show passage').press('Enter');
  await expect(summary).toBeFocused();
  await expect(summaryMark).toHaveClass('active');
  await expect(summaryMark).toBeInViewport();
  await page.keyboard.press('Enter');
  await expect(card.locator('.placement')).toHaveText('attached');
  await button(page, 'Next thread').click();
  await expect(card).toBeFocused();
  await expectDisclosures(false);

  await button(card, 'Show passage').click();
  await expectDisclosures(true);
  await expect(marks.first()).toBeFocused();
  await expect(marks.first()).toBeInViewport();
  const active = doc.locator('mark.active');
  await expect(active).toHaveText(['check', 'the queue', 'now']);
  expect((await active.allTextContents()).join('')).toBe('check the queue now');
});

test('export no review by default and navigate an explicitly included review offline', async ({ page, context, session }, info) => {
  const { file, run, cli } = session;
  const deleted = 'Retired access plan';
  writeFileSync(file, `<p>${deleted}</p>`);
  const old = cli('comment', file, '--quote', deleted, '--body', 'No longer relevant.');
  // Separate the mark and the discussion by several screens on a phone.
  writeFileSync(file, source.replace('</body>', '<p>More context.</p>'.repeat(50) + '</body>'));
  const { thread } = cli('comment', file, '--quote', 'go', '--start', String(startOfSecondGo),
    '--author', 'PrivateReviewer', '--body', 'Private question');
  const reply = `Private answer </script><img src="${resource}" onerror="window.didRun=true">`;
  cli('reply', file, thread.id, '--body', reply);
  cli('resolve', file, thread.id);
  const plain = info.outputPath('plain.html');
  const reviewed = info.outputPath('reviewed.html');
  run('export', file, '--html', '-o', plain);
  run('export', file, '--html', '-o', reviewed, '--with-discussions');
  const html = readFileSync(plain, 'utf8');
  for (const privateText of [old.document_id, old.thread.id, thread.id, deleted, 'No longer relevant.',
    'PrivateReviewer', 'Private question', 'Private answer']) {
    expect(html).not.toContain(privateText);
  }

  await context.setOffline(true);
  const network = [];
  page.on('request', request => {
    if (!request.url().startsWith('file:')) network.push(request.url());
  });
  await page.goto(pathToFileURL(plain).href);
  await expectInert(page);
  await expect(page.locator('#threads, #document mark')).toHaveCount(0);

  await page.setViewportSize({ width: 390, height: 700 });
  await page.goto(pathToFileURL(reviewed).href);
  const mark = page.locator('#document mark[data-thread]');
  await expect(mark).toHaveText('go');
  await expect(page.locator('#document strong mark')).toHaveCount(1);
  await mark.press('Enter');
  const active = page.locator('#threads .card[aria-current=true]');
  await expect(active).toBeInViewport();
  await expect(mark).not.toBeInViewport();
  await expect(active.locator('.status')).toHaveText(/resolved/i);
  await expect(active.locator('.placement')).toHaveText(/attached/i);
  await expect(active).toContainText('Private question');
  await expect(active).toContainText(reply);
  await expect(active.locator('img')).toHaveCount(0);
  await button(active, 'Show passage').click();
  await expect(mark).toBeInViewport();
  await page.getByLabel('Filter threads').selectOption('detached');
  const detached = page.locator('#threads .card:visible');
  await expect(detached).toContainText(deleted);
  await expect(detached.locator('.placement')).toHaveText(/detached/i);
  await expect(button(detached, 'Show passage')).toBeHidden();
  await expectInert(page);
  expect(network).toEqual([]);
});

test('read only current discussion offline and skip an overlapping removed mark', async ({ page, context, session }, info) => {
  const { file, cli, run } = session;
  writeFileSync(file, proposal);
  const { thread } = cli('comment', file, '--quote', 'shared queue', '--body', 'Superseded private text');
  const live = cli('comment', file, '--quote', 'queue', '--body', 'Still marked').thread;
  const hidden = cli('comment', file, '--quote', 'today', '--body', 'Hidden private thread').thread;
  cli('reply', file, thread.id, '--body', 'Withdrawn private reply');
  const { messages } = cli('reply', file, thread.id, '--body', 'Purged private reply').thread;
  const body = `Current </script><img src="${resource}" onerror="window.didRun=true">`;
  const current = change(session, 'edit', thread.id, messages[0].id, body).thread.messages[0];
  change(session, 'delete', thread.id, messages[1].id);
  change(session, 'delete', thread.id, messages[2].id);
  purge(session, messages[2].id);
  change(session, 'unhighlight', thread.id);
  change(session, 'delete-thread', hidden.id);

  const reviewed = info.outputPath('reviewed.html');
  run('export', file, '--html', '-o', reviewed, '--with-discussions');
  const html = readFileSync(reviewed, 'utf8');
  for (const text of [...messages.map(m => m.body), hidden.messages[0].body, hidden.id]) {
    expect(html).not.toContain(text);
  }
  await context.setOffline(true);
  await page.goto(pathToFileURL(reviewed).href);
  const cards = page.locator('#threads .card');
  await expect(cards).toHaveCount(2);
  const unmarked = cards.filter({ hasText: 'Highlight removed' });
  await expect(unmarked.locator('.messages p')).toHaveText([body, 'Message deleted', 'Message deleted']);
  await expect(unmarked.locator('.messages .edit')).toContainText(`Edited by ${current.edited_by}`);
  await expect(unmarked.locator('.edit time')).toHaveAttribute('datetime', /^\d{4}-\d\d-\d\dT/);
  await expect(unmarked.locator('img, script, .jump')).toHaveCount(0);
  expect(await page.evaluate(() => window.didRun)).toBeUndefined();
  const mark = page.locator('#document mark');
  await expect(mark).toHaveText('queue');
  const active = page.locator('#threads .card[aria-current=true]');
  for (let i = 0; i < 2; i++) {
    await mark.click();
    await expect(active).toContainText(live.messages[0].body);
  }
  await button(page, 'Previous thread').click();
  await expect(active).toContainText('Highlight removed');
  await expect(active).toContainText(body);
  await expect(page.locator('#document mark.active')).toHaveCount(0);
});

test('navigate overlapping passages offline without matching a partial grapheme', async ({ page, context, session }, info) => {
  const file = info.outputPath('plan.md');
  const reviewed = info.outputPath('reviewed.html');
  const word = 'Cafe\u0301';
  const sentence = `${word} is open`;
  writeFileSync(file, sentence);
  for (const [quote, body] of [['Cafe', 'Partial glyph'], [sentence, 'Whole sentence'], [word, 'Whole word']]) {
    session.cli('comment', file, '--quote', quote, '--body', body);
  }
  session.run('export', file, '--html', '-o', reviewed, '--with-discussions');

  await context.setOffline(true);
  await page.goto(pathToFileURL(reviewed).href);
  const cards = page.locator('#threads .card');
  const partial = cards.filter({ hasText: 'Partial glyph' });
  const active = page.locator('#threads .card[aria-current=true]');
  const marks = page.locator('#document mark');
  await expect(marks).toHaveText([word, ' is open']);
  for (const body of ['Whole sentence', 'Whole word', 'Whole sentence']) {
    await marks.first().click();
    await expect(active).toContainText(body);
  }

  await button(cards.filter({ hasText: 'Whole word' }), 'Show passage').click();
  await expect(marks.first()).toBeFocused();
  await expect(page.locator('#document mark.active')).toHaveText([word]);
  await button(cards.filter({ hasText: 'Whole sentence' }), 'Show passage').click();
  await expect(page.locator('#document mark.active')).toHaveText([word, ' is open']);
  await button(page, 'Previous thread').click();
  await expect(active).toContainText('Partial glyph');
  await expect(partial).toContainText('Source only');
  await expect(button(partial, 'Show passage')).toBeHidden();
  await expect(page.locator('#document mark.active')).toHaveCount(0);
});
