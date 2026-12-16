const { expect } = require('@playwright/test');
const { spawn } = require('node:child_process');
const { once } = require('node:events');
const { existsSync, mkdirSync, readFileSync, writeFileSync } = require('node:fs');
const { join } = require('node:path');
const { createInterface } = require('node:readline');
const { test, openLive } = require('./open');
const { test: present, queue } = require('./present');
const { test: shared, user, signIn, expectSignedOut } = require('./sharing');
const { button, card } = require('./discussion');

const room = page => page.getByRole('dialog', { name: 'Presence', exact: true });
const status = page => room(page).getByRole('status');
const list = page => room(page).getByRole('list', { name: 'Current participants' });
const inspect = page => button(page, 'Presence').click();
const close = page => page.keyboard.press('Escape');
const endpoint = '**/api/presence';
const source = 'Review this passage.';

// Advance only browser timers. Every renewal still uses the real listener,
// whose lease clock runs normally. The clock covers all tabs in this context.
async function pause(page) {
  const now = Date.now();
  await page.clock.install({ time: now });
  await page.clock.pauseAt(now + 10000);
}

const tick = page => page.clock.fastForward(5500);
const receipt = (page, op) => page.waitForResponse(res =>
  res.url().endsWith('/api/presence') && res.request().postDataJSON().op === op);

function observe(page) {
  const traffic = { ops: [], leaks: [], reads: [], writes: [] };
  page.on('request', req => {
    const url = req.url();
    if (url.endsWith('/api/presence')) traffic.ops.push(req.postDataJSON().op);
    else if (req.method() !== 'GET') traffic.writes.push(url);
    if (req.isNavigationRequest() || url.endsWith('/api/document')) traffic.reads.push(url);
    if (/PRIVATE/.test(url + JSON.stringify(req.headers()) + req.postData())) traffic.leaks.push(url);
  });
  return traffic;
}

async function joinRoom(page, name) {
  await inspect(page);
  await expect(room(page).locator('#presence-name')).toHaveText(name);
  await expect(list(page)).toBeHidden();
  await button(room(page), 'Join presence').click();
  await expect(status(page)).toContainText(/Joined/);
  await expect(list(page)).toBeVisible();
}

async function participants(page, self, ...others) {
  const rows = list(page).getByRole('listitem');
  await expect(rows).toHaveCount(others.length + 1);
  await expect.poll(async () => (await rows.locator('bdi').allTextContents()).sort()).toEqual([self, ...others].sort());
  await expect(rows.filter({ hasText: /\bYou\b/i }).locator('bdi')).toHaveText(self);
}

async function leave(page) {
  const response = receipt(page, 'leave');
  await button(room(page), 'Leave presence').click();
  expect((await response).ok()).toBe(true);
  await expect(status(page)).toContainText(/Left/);
  await expect(list(page)).toBeHidden();
}

test.describe('narrow presence controls', () => {
  test.use({ hasTouch: true, viewport: { width: 360, height: 640 } });

  test('cancel, join and leave by keyboard or touch; a saved name is not consent', { tag: '@journey' }, async ({ page, session }) => {
    await pause(page);
    const traffic = observe(page);
    await session.open(source);
    await page.locator('#author').fill('Nia');
    await page.locator('#save-name').click();
    await page.reload();
    await expect(page.locator('#connection')).toHaveText('Live');
    await expect(page.locator('#author')).toHaveValue('Nia');
    const settings = button(page, 'Settings');
    await settings.press('Enter');
    await page.getByLabel('Confirm status changes').uncheck();
    await close(page);
    await expect(settings).toBeFocused();
    const keys = page.keyboard;
    async function choose() {
      await keys.press('Control+k');
      await expect(page.getByLabel('Find a command')).toBeFocused();
      await keys.type('presence');
      await keys.press('Enter');
      await expect(button(room(page), 'Close presence')).toBeFocused();
    }
    await choose();
    await expect(room(page)).toContainText('Nia');
    await expect(room(page)).toContainText(/others who join this document/i);
    await expect(room(page)).toContainText(/unverified/i);
    await expect(status(page)).toContainText(/Not joined/i);
    await close(page);
    await expect(settings).toBeFocused();
    await tick(page);
    expect(traffic.ops).toEqual([]);
    await choose();
    await keys.press('Tab');
    const consent = button(room(page), 'Join presence');
    await expect(consent).toBeFocused();
    await expect(consent).not.toHaveCSS('outline-style', 'none');
    await expect(consent).toBeInViewport();
    await keys.press('Enter');
    await participants(page, 'Nia');
    await expect(list(page)).toBeInViewport();
    await close(page);
    await button(page, 'Presence').tap();
    await button(room(page), 'Leave presence').tap();
    await expect(status(page)).toContainText(/Left/);
    await expect(list(page)).toBeHidden();
    await tick(page);
    expect(traffic.ops).toEqual(['join', 'leave']);
  });
});

test('distinguish open namesakes and require new consent after renaming', async ({ page, context, session }) => {
  await pause(page);
  const url = await session.open(source);
  const peer = await context.newPage();
  await openLive(peer, url);
  const traffic = observe(peer);
  for (const tab of [page, peer]) {
    await tab.locator('#author').fill('Jo');
    await joinRoom(tab, 'Jo');
  }
  await tick(page);
  for (const tab of [page, peer]) {
    await participants(tab, 'Jo', 'Jo');
    await expect(room(tab)).toContainText(/unverified/i);
  }
  await close(peer);
  const left = receipt(peer, 'leave');
  await peer.locator('#author').fill('Riley');
  expect((await left).ok()).toBe(true);
  await tick(page);
  await participants(page, 'Jo');
  expect(traffic.ops).toEqual(['join', 'refresh', 'leave']);
  await joinRoom(peer, 'Riley');
  await participants(peer, 'Riley', 'Jo');
  await tick(page);
  await participants(page, 'Jo', 'Riley');
  await leave(peer);
  await leave(page);
  expect(existsSync(`${session.file}.doct.json`)).toBe(false);
  expect(readFileSync(session.file, 'utf8')).toBe(source);
});

test('renew while composing without sharing input, reloading or acknowledging other work', { tag: '@journey' }, async ({ page, context, session }) => {
  const { file, cli, start } = session;
  writeFileSync(file, 'Private **passage**.\n\nAnother issue.');
  const ask = quote => cli('comment', file, '--author', 'Lee', '--quote', quote, '--body', 'Why?').thread;
  const target = ask('passage');
  const other = ask('Another');
  const original = readFileSync(`${file}.doct.json`, 'utf8');
  await pause(page);
  const url = await start();
  await openLive(page, url);
  const peer = await context.newPage();
  await openLive(peer, url);
  await page.locator('#author').fill('Sam');
  const hostile = '<img src=x>Pat</img>';
  await peer.locator('#author').fill(hostile);
  const traffic = observe(page);
  const watching = observe(peer);
  await joinRoom(page, 'Sam');
  await participants(page, 'Sam');
  await close(page);
  await button(page, 'Search').click();
  await page.locator('#query').fill('PRIVATE query');
  await expect(page.locator('#find-count')).toContainText(/no matches/i);
  // Closing Search preserves its thread filter. Clear it before replying.
  await page.locator('#clear-filters').click();
  await close(page);
  await page.locator('#document strong').dblclick();
  expect(await page.evaluate(() => getSelection().toString().trim())).toBe('passage');
  await button(card(page, target.id), 'Reply').click();
  const draft = page.locator('#message');
  const text = 'PRIVATE question\nsecond line';
  await draft.pressSequentially('PRIVATE question');
  await draft.press('Enter');
  await draft.pressSequentially('second line');
  await draft.press('Shift+ArrowLeft');
  const selection = () => draft.evaluate(el => [el.selectionStart, el.selectionEnd]);
  const range = [text.length - 1, text.length];
  expect(await selection()).toEqual(range);
  await expect(card(page, other.id).locator('.unread')).toBeVisible();
  expect(traffic.ops).toEqual(['join']);
  await joinRoom(peer, hostile);
  await participants(peer, hostile, 'Sam');
  const renewal = receipt(page, 'refresh');
  await tick(page);
  const response = await renewal;
  expect(Object.keys(response.request().postDataJSON()).sort()).toEqual(['document_id', 'instance', 'lease', 'op']);
  expect((await response.json()).participants).toContainEqual({ name: hostile, self: false });
  await expect(draft).toBeFocused();
  await expect(draft).toHaveValue(text);
  expect(await selection()).toEqual(range);
  await expect(card(page, other.id).locator('.unread')).toBeVisible();
  await inspect(page);
  await participants(page, 'Sam', hostile);
  await expect(list(page).locator('img')).toHaveCount(0);
  await expect(peer.locator('body')).not.toContainText('PRIVATE');
  expect(traffic.ops).toEqual(['join', 'refresh']);
  for (const client of [traffic, watching]) {
    expect(client.reads).toEqual([]);
    expect(client.writes).toEqual([]);
    expect(client.leaks).toEqual([]);
  }
  expect(readFileSync(`${file}.doct.json`, 'utf8')).toBe(original);
  await close(page);
  await draft.fill('Public answer');
  await button(page, 'Post reply').click();
  await expect(card(peer, target.id)).toContainText('Public answer');
  await expect(card(peer, other.id)).not.toContainText('Public answer');
});

test('a brief outage replaces stale names; leaving offline stops renewal', { tag: '@journey' }, async ({ page, context, session }) => {
  await pause(page);
  const url = await session.open(source);
  const peer = await context.newPage();
  await openLive(peer, url);
  await peer.locator('#author').fill('Pat');
  await joinRoom(peer, 'Pat');
  await page.locator('#author').fill('Sam');
  const traffic = observe(page);
  await joinRoom(page, 'Sam');
  await participants(page, 'Sam', 'Pat');
  const interrupt = route => route.abort('internetdisconnected');
  await page.route(endpoint, interrupt);
  await tick(page);
  await expect(status(page)).toContainText(/Unavailable/i);
  await expect(list(page)).toBeHidden();
  await leave(peer);
  await page.unroute(endpoint, interrupt);
  await tick(page);
  await participants(page, 'Sam');
  expect(traffic.ops).toEqual(['join', 'refresh', 'refresh']);
  await page.route(endpoint, interrupt);
  await tick(page);
  await expect(status(page)).toContainText(/Unavailable/i);
  await button(room(page), 'Leave presence').click();
  await expect(status(page)).toContainText(/Left/i);
  await page.unroute(endpoint, interrupt);
  await page.clock.runFor(12000);
  expect(traffic.ops.filter(op => op !== 'leave')).toEqual(['join', 'refresh', 'refresh', 'refresh']);
  await expect(list(page)).toBeHidden();
  await expect(button(room(page), 'Join presence')).toBeEnabled();
});

test('replacement listener and reload each require a deliberate new join', async ({ page, session }) => {
  const url = await session.open(source);
  const traffic = observe(page);
  await page.locator('#author').fill('Sam');
  await joinRoom(page, 'Sam');
  await close(page);
  await session.stop();
  const connection = page.locator('#connection');
  await expect(connection).not.toHaveText('Live');
  expect(await session.start(new URL(url).host)).toBe(url);
  await expect(connection).toHaveText('Live', { timeout: 15000 });
  await joinRoom(page, 'Sam');
  await participants(page, 'Sam');
  await page.reload();
  await expect(connection).toHaveText('Live');
  await inspect(page);
  await expect(list(page)).toBeHidden();
  await expect(button(room(page), 'Join presence')).toBeEnabled();
  expect(traffic.ops.filter(op => op === 'join')).toHaveLength(2);
  expect(existsSync(`${session.file}.doct.json`)).toBe(false);
});

test('see a silent live terminal join and quit, not the author of an earlier discussion', async ({ page, session, binary, workDir }) => {
  test.skip(process.platform !== 'linux', 'Linux PTY');
  const { file, cli, start } = session;
  writeFileSync(file, source);
  const { thread } = cli('comment', file, '--quote', 'passage', '--author', 'Lee', '--body', 'Earlier discussion');
  await pause(page);
  const url = await start();
  await openLive(page, url);
  await expect(card(page, thread.id)).toContainText('Lee');
  await page.locator('#author').fill('Sam');
  await joinRoom(page, 'Sam');
  await participants(page, 'Sam');
  const home = join(workDir, 'terminal');
  mkdirSync(home, { mode: 0o700 });
  const script = join(__dirname, '..', 'e2e', 'presence.py');
  const child = spawn('python3', ['-I', '-B', script, binary, home, 'browser', url, 'Jo', 'Sam'],
    { stdio: ['pipe', 'pipe', 'inherit'] });
  const exit = once(child, 'exit');
  const timer = setTimeout(() => child.kill('SIGKILL'), 15000);
  try {
    const lines = createInterface({ input: child.stdout })[Symbol.asyncIterator]();
    expect((await lines.next()).value).toBe('unjoined');
    const renewal = receipt(page, 'refresh');
    await tick(page);
    expect((await (await renewal).json()).participants).toEqual([{ name: 'Sam', self: true }]);
    child.stdin.write('join\n');
    expect((await lines.next()).value).toBe('joined');
    await tick(page);
    await participants(page, 'Sam', 'Jo');
    child.stdin.end('quit\n');
    const [code, signal] = await exit;
    expect(code, `terminal stopped by ${signal}`).toBe(0);
    await tick(page);
    await participants(page, 'Sam');
  } finally {
    if (!child.stdin.writableEnded) child.stdin.end();
    await exit;
    clearTimeout(timer);
  }
  await leave(page);
  await close(page);
  cli('reply', file, thread.id, '--author', 'Lee', '--body', 'Still reviewing');
  await expect(card(page, thread.id)).toContainText('Still reviewing');
});

present('joining a presentation does not send the queue or cover note', async ({ page, presentation }) => {
  const ready = await presentation.present('Use a **queue**.');
  await openLive(page, ready.url);
  await page.locator('#author').fill('Sam');
  const traffic = observe(page);
  await queue(page, page.locator('#document strong'), 'PRIVATE comment');
  await button(page, 'Preview review').click();
  await page.locator('#cover-note').fill('PRIVATE cover');
  await close(page);
  await joinRoom(page, 'Sam');
  await participants(page, 'Sam');
  await leave(page);
  await close(page);
  await button(page, 'Preview review').click();
  await expect(page.locator('#review-items')).toContainText('PRIVATE comment');
  await expect(page.locator('#cover-note')).toHaveValue('PRIVATE cover');
  expect(traffic.leaks).toEqual([]);
  expect(traffic.writes).toEqual([]);
});

shared('share authenticated names once per account without granting a reader write access', async ({ page, context, browser, session }) => {
  const { file, start, cli } = session;
  writeFileSync(file, '<p>Review this passage.</p>');
  cli('comment', file, '--quote', 'passage', '--author', 'Lee', '--body', 'Earlier question');
  const reader = user('Nia', 'reader');
  const commenter = user('Pat', 'commenter');
  const editor = user('Morgan', 'editor');
  const url = await start([reader, commenter, editor]);
  await page.goto(url);
  await signIn(page, reader);
  const second = await context.newPage();
  await openLive(second, url);
  for (const tab of [page, second]) {
    await joinRoom(tab, reader.name);
    await participants(tab, reader.name);
    await expect(room(tab)).not.toContainText(/unverified/i);
    await close(tab);
    await expect(button(tab, 'Reply')).toBeHidden();
    await expect(button(tab, 'Resolve')).toBeHidden();
  }
  const peer = await browser.newPage();
  try {
    await pause(peer);
    await peer.goto(url);
    await signIn(peer, commenter);
    await joinRoom(peer, commenter.name);
    await participants(peer, commenter.name, reader.name);
    await inspect(page);
    await leave(page);
    const renewed = receipt(peer, 'refresh');
    await tick(peer);
    expect((await (await renewed).json()).participants).toContainEqual({ name: reader.name, self: false });
    await participants(peer, commenter.name, reader.name);
    await close(page);
    await button(page, 'Sign out').click();
    await expectSignedOut(page);
    await expectSignedOut(second);
    await expect(second.locator('body')).not.toContainText(commenter.name);
    await tick(peer);
    await participants(peer, commenter.name);
    await signIn(page, editor);
    await joinRoom(page, editor.name);
    await participants(page, editor.name, commenter.name);
    await tick(peer);
    await participants(peer, commenter.name, editor.name);
  } finally {
    await peer.close();
  }
});

shared('a delayed workspace list cannot follow the reviewer to an identical document or back', async ({ page, context, session, workDir }) => {
  const root = join(workDir, 'workspace');
  mkdirSync(root);
  const documents = ['a.md', 'b.md'].map(path => {
    const file = join(root, path);
    writeFileSync(file, source);
    return { path, document_id: session.cli('init', file).document_id };
  });
  writeFileSync(join(root, 'doct.workspace.json'), JSON.stringify({ version: 1, storage: 'adjacent', documents }));
  const [a, b] = documents;
  const url = await session.start(undefined, undefined, root);
  await pause(page);
  async function select(tab, doc) {
    await tab.locator(`#workspace-results button[data-document-id="${doc.document_id}"]`).click();
    await expect(tab.locator('#workspace-document')).toContainText(doc.path);
    await expect(tab.locator('#connection')).toHaveText('Live');
  }
  async function enter(tab, name, doc) {
    await tab.goto(url);
    await tab.locator('#author').fill(name);
    await select(tab, doc);
    await joinRoom(tab, name);
  }
  const first = await context.newPage();
  const second = await context.newPage();
  await enter(first, 'Alex', a);
  await enter(second, 'Bo', b);
  const traffic = observe(page);
  await enter(page, 'Sam', a);
  await participants(page, 'Sam', 'Alex');
  await close(page);
  const pending = Promise.withResolvers();
  await page.route(`${url}/d/${a.document_id}/api/presence`, async route => {
    const response = await route.fetch();
    pending.resolve({ route, response });
  }, { times: 1 });
  await tick(page);
  const { route, response } = await pending.promise;
  expect(response.ok()).toBe(true);
  await page.locator('#workspace-open').click();
  await page.locator('#workspace-list').click();
  await select(page, b);
  await route.fulfill({ response });
  await joinRoom(page, 'Sam');
  await participants(page, 'Sam', 'Bo');
  await tick(page);
  await participants(first, 'Alex');
  await participants(second, 'Bo', 'Sam');
  await close(page);
  await page.locator('#workspace-open').click();
  await page.locator('#workspace-recent').click();
  await select(page, a);
  await inspect(page);
  await expect(button(room(page), 'Join presence')).toBeEnabled();
  await expect(list(page)).toBeHidden();
  await tick(page);
  await participants(first, 'Alex');
  await participants(second, 'Bo');
  expect(traffic.ops.filter(op => op === 'join')).toHaveLength(2);
});
