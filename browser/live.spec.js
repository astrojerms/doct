const { test: base, expect } = require('@playwright/test');
const { execFileSync, spawn } = require('node:child_process');
const { once } = require('node:events');
const { existsSync, mkdirSync, mkdtempSync, readFileSync, renameSync, rmSync, writeFileSync } = require('node:fs');
const { tmpdir } = require('node:os');
const { join } = require('node:path');
const { createInterface } = require('node:readline');

const test = base.extend({
  binary: [async ({}, use) => {
    const dir = mkdtempSync(join(tmpdir(), 'doct-browser-'));
    const binary = join(dir, 'doct');
    try {
      execFileSync('go', ['build', '-o', binary, './cmd/doct'], { cwd: join(__dirname, '..') });
      await use(binary);
    } finally {
      rmSync(dir, { recursive: true, force: true });
    }
  }, { scope: 'worker' }],

  session: async ({ binary, page }, use, info) => {
    const file = info.outputPath('plan.md');
    const cli = (...args) => JSON.parse(execFileSync(binary, [...args, '--json'], { timeout: 10000 }));
    let server;
    async function start(addr = '127.0.0.1:0', path = file) {
      server = spawn(binary, ['serve', path, '--addr', addr], { stdio: ['ignore', 'pipe', 'inherit'] });
      const timer = setTimeout(() => server.kill('SIGKILL'), 10000);
      try {
        for await (const url of createInterface({ input: server.stdout })) return url;
        throw new Error('doct serve exited without printing a URL');
      } finally {
        clearTimeout(timer);
      }
    }
    async function stop() {
      if (!server || server.exitCode !== null || server.signalCode !== null) return;
      const exited = once(server, 'exit');
      const timer = setTimeout(() => server.kill('SIGKILL'), 5000);
      try {
        server.kill('SIGINT');
        const [code, signal] = await exited;
        expect(code, `doct serve stopped by ${signal}`).toBe(0);
      } finally {
        clearTimeout(timer);
      }
    }
    async function open(source) {
      writeFileSync(file, source);
      const url = await start();
      await page.goto(url);
      await expect(page.locator('#document p').first()).toBeVisible();
      return url;
    }
    try {
      await use({ file, cli, open, start, stop });
    } finally {
      await stop();
    }
  },
});

const button = (root, name) => root.getByRole('button', { name, exact: true });
const card = (page, id) => page.locator(`#threads [data-thread-id="${id}"]`);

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
  await page.getByLabel('Author').fill('Sam');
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
  await note.locator('summary').click();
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
