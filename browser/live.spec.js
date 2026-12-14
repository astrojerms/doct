const { test: base, expect } = require('@playwright/test');
const { execFileSync, spawn } = require('node:child_process');
const { once } = require('node:events');
const { mkdtempSync, readFileSync, rmSync, writeFileSync } = require('node:fs');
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
    async function start(addr = '127.0.0.1:0') {
      server = spawn(binary, ['serve', file, '--addr', addr], { stdio: ['ignore', 'pipe', 'inherit'] });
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

  // A real disconnect: no HTTP client can observe this write as it happens.
  await stop();
  cli('reply', file, thread.id, '--body', 'Missed while offline');
  expect(await start(new URL(url).host)).toBe(url);
  await expect(note).toContainText('Missed while offline', { timeout: 15000 });
  await expect(draft).toHaveValue('Still thinking');
  await button(page, 'Cancel').click();
  await page.locator('#document strong').dblclick();
  await button(note, 'Reattach').click();
  await expect(note).toContainText(/attached/i);
  const updated = cli('thread', file, thread.id).thread;
  expect(updated).toMatchObject({ original_quote: 'queue', anchor: { quote: 'worker' }, status: 'open' });
  expect(updated.messages.map(m => m.body)).toEqual(['Why this design?', body, 'Missed while offline']);
  expect(remote).toEqual([]);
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
