const { expect } = require('@playwright/test');
const { randomBytes } = require('node:crypto');
const { chmodSync, existsSync, mkdirSync, readFileSync, renameSync, rmSync, writeFileSync } = require('node:fs');
const { dirname, join } = require('node:path');
const { gotoReview } = require('./open');
const { test: base, user, tokenField, signIn, expectReviewCleared, expectSignedOut, agentClient } = require('./sharing');
const { button, card, message, copyLink, change, fillStorage, maintain, useTool } = require('./discussion');

const source = 'é queue or **shared queue today**?\n\nCapacity and cost.\n';
const second = Buffer.byteLength(source.slice(0, source.lastIndexOf('queue')));
const privateText = 'Confidential routing details';
const rows = page => page.locator('#workspace-results button[data-document-id]');
const row = (page, doc) => page.locator(`#workspace-results button[data-document-id="${doc.id}"]`);
const targetDetails = choice => choice.locator('+ details');
const stored = page => page.evaluate(() => JSON.stringify([localStorage, sessionStorage]));
const live = { timeout: 10000 };

const test = base.extend({
  workspacePaths: [['plan/notes.md', 'design/notes.md'], { option: true }],
  workspace: async ({ session, workDir, workspacePaths }, use) => {
    const root = join(workDir, 'workspace');
    function create(path, text) {
      const file = join(root, path);
      mkdirSync(dirname(file), { recursive: true });
      writeFileSync(file, text);
      const { document_id: id } = session.cli('init', file);
      const doc = (...args) => session.cli('workspace', root, 'doc', id, ...args);
      return { id, path, file, doc };
    }
    const [plan, design] = workspacePaths.map(path => create(path, source));
    const { thread, revision } = session.cli('comment', plan.file, '--quote', 'Capacity',
      '--author', 'Jo', '--body', 'Please double-check.');
    // Deliberately collide *all* other identities, including initial message and
    // thread IDs. Neither the source digest nor the selected card identifies a file.
    const initial = JSON.parse(readFileSync(`${plan.file}.doct.json`));
    writeFileSync(`${design.file}.doct.json`, JSON.stringify({ ...initial, document_id: design.id }));
    const excluded = create('ignored/old.md', privateText);
    const restricted = create('private/forecast.md', privateText);
    session.cli('comment', restricted.file, '--quote', 'routing', '--body', `@Sam ${privateText}`);
    writeFileSync(join(root, 'unrelated.md'), privateText);

    async function start(users, agents) {
      const docs = users ? [plan, design, restricted] : [plan, design];
      writeFileSync(join(root, 'doct.workspace.json'), JSON.stringify({
        version: 1, storage: users ? 'project' : 'adjacent', exclude: ['Ignored'],
        documents: [...docs, excluded].map(({ id, path }) => ({ document_id: id, path })),
      }));
      if (users) {
        for (const doc of docs) session.run('workspace', root, 'migrate', doc.id, '--to', 'project');
      }
      return session.start(users, agents, root);
    }
    const read = doc => doc.doc('thread', thread.id).thread;
    await use({ plan, design, restricted, excluded, thread, revision, start, read, reviews: join(root, '.doct', 'reviews') });
  },
});

async function active(page, doc) {
  const identity = page.locator('#workspace-document');
  await expect(identity).toBeVisible();
  await expect(identity).toContainText(doc.path);
  await expect(identity).toContainText(doc.id);
  await expect(page.locator('#connection')).toHaveText('Live');
}

async function panel(page, tab) {
  await page.locator('#workspace-open').click();
  await page.locator(`#workspace-${tab}`).click();
}

async function follow(page, link) {
  await page.locator('#workspace-link').fill(link);
  await page.locator('#workspace-follow').click();
}

async function reply(page, thread, body) {
  const note = card(page, thread.id);
  await button(note, 'Reply').click();
  await page.locator('#message').fill(body);
  await button(page, 'Post reply').click();
  await expect(note).toContainText(body);
}

test('count current discussions and answer one of two namesakes by keyboard', { tag: '@journey' }, async ({ page, session, workspace }) => {
  const { plan, design, start, thread, read } = workspace;
  const { cli } = session;
  const ask = (quote, body) => cli('comment', plan.file, '--quote', quote, '--body', body, '--author', 'Jo').thread;
  const unmarked = ask('today', 'Keep this note');
  change({ cli, file: plan.file }, 'unhighlight', unmarked.id);
  const resolved = ask('cost', 'Old decision');
  cli('resolve', plan.file, resolved.id);
  const hidden = ask('shared', 'Withdrawn evidence');
  change({ cli, file: plan.file }, 'delete-thread', hidden.id);
  cli('assign', plan.file, thread.id, '--to', 'Sam');
  const mention = cli('reply', plan.file, thread.id, '--body', 'Check @Sam and @Sam', '--author', 'Jo').thread.messages.at(-1);
  cli('request', design.file, thread.id, '--to', 'Sam', '--body', 'Is there enough room?', '--author', 'Jo');
  writeFileSync(plan.file, source.replace('cost', 'price'));
  const urls = [];
  page.on('request', request => urls.push(request.url()));
  const url = await start();
  await gotoReview(page, url);
  await expect(rows(page)).toHaveCount(2);
  await expect(row(page, plan)).toContainText(/3 threads\s*·\s*2 open/);
  for (const doc of [design, plan]) {
    await expect(row(page, doc)).toContainText(doc.path);
    await expect(page.locator('#workspace-results')).not.toContainText(doc.id, { useInnerText: true });
  }
  await expect(page.locator('#workspace-results')).not.toContainText(/private|ignored|unrelated/);
  const origin = page.url();
  const details = targetDetails(row(page, design));
  const inspect = details.locator('summary');
  await row(page, design).focus();
  await page.keyboard.press('Tab');
  await expect(inspect).toBeFocused();
  await page.keyboard.press('Enter');
  await expect(details.locator('dl')).toBeVisible();
  await expect(details).toContainText(design.id);
  await expect(page).toHaveURL(origin);
  // No document stream is open. A changed tree keeps the same inspected row and keyboard focus.
  cli('comment', design.file, '--quote', 'cost', '--body', 'New work');
  await expect(row(page, design)).toContainText(/2 threads\s*·\s*2 open/, live);
  await expect(inspect).toBeFocused();
  await expect(details.locator('dl')).toBeVisible();
  await page.keyboard.press('Space');
  await expect(details.locator('dl')).toBeHidden();
  await page.locator('#author').fill('Sam');
  await page.locator('#workspace-inbox').press('Enter');
  await expect(row(page, design)).toContainText(/request/i);
  await expect(row(page, plan)).toContainText(/assign/i);
  await expect(row(page, plan)).toContainText(/mention/i);
  await expect(rows(page)).toHaveCount(2);
  for (const doc of [design, plan]) await expect(row(page, doc)).toHaveAttribute('data-thread-id', thread.id);

  await page.keyboard.press('Shift+Tab');
  await expect(page.locator('#workspace-search')).toBeFocused();
  await page.keyboard.press('Enter');
  await expect(page.locator('#workspace-query')).toBeFocused();
  await page.locator('#workspace-assignee').fill('Sam');
  await page.locator('#workspace-author').fill('Jo');
  await page.locator('#workspace-status').selectOption('open');
  const query = page.locator('#workspace-query');
  await query.fill('CHECK @sam');
  await query.press('Enter');
  const result = row(page, plan);
  await expect(result).toHaveAttribute('data-message-id', mention.id);
  await expect(rows(page)).toHaveCount(1);
  await expect(result).toBeFocused();
  await expect(result).toBeInViewport();
  await expect(result).not.toHaveCSS('outline-style', 'none');
  await expect(result).toContainText(/Message.*Check @Sam/is);
  const resultDetails = targetDetails(result);
  await expect(resultDetails.locator('dl')).toBeHidden();
  await page.keyboard.press('Tab');
  await expect(resultDetails.locator('summary')).toBeFocused();
  await page.keyboard.press('Enter');
  await expect(resultDetails.locator('dl')).toBeVisible();
  for (const id of [plan.id, thread.id, mention.id]) {
    await expect(resultDetails).toContainText(id);
  }
  await expect(page).toHaveURL(origin);
  expect(urls.some(value => new URL(value).pathname.startsWith('/d/'))).toBe(false);
  await page.keyboard.press('Shift+Tab');
  await expect(result).toBeFocused();
  await page.keyboard.press('Enter');
  await active(page, plan);
  const note = card(page, thread.id);
  await expect(message(note, mention.id)).toBeFocused();
  await page.keyboard.press('r');
  await expect(page.locator('#message')).toBeFocused();
  await page.keyboard.type('Capacity confirmed');
  await button(page, 'Post reply').press('Enter');
  await expect(note).toContainText('Capacity confirmed');
  await page.locator('#workspace-open').press('Enter');
  await expect(page.locator('#workspace')).toBeVisible();
  expect(read(plan).messages.at(-1)).toMatchObject({ author: 'Sam', body: 'Capacity confirmed' });
  expect(read(design).messages.map(m => m.body)).toEqual(['Please double-check.', 'Is there enough room?']);
  expect(urls.every(value => new URL(value).origin === url && !new URL(value).search)).toBe(true);
});

test('share a message from the second queue, follow from another discussion and return by history', { tag: '@journey' }, async ({ page, context, session, workspace }) => {
  const { plan, design, thread, start, read } = workspace;
  const url = await start();
  await gotoReview(page, url);
  await row(page, design).click();
  await active(page, design);
  const documentLink = await copyLink(page, page, 'Copy document link');
  expect(documentLink).toBe(`#document?document=${design.id}`);
  await page.locator('#document strong').dblclick();
  await button(page, 'Comment').click();
  await page.locator('#message').fill('Use this queue');
  await button(page, 'Post comment').click();
  await expect(page.locator('#cards')).toContainText('Use this queue');
  const target = design.doc('threads').threads.find(item => item.id !== thread.id);
  expect(target.location).toMatchObject({ state: 'attached', start: second, end: second + 5 });
  const original = target.messages[0];
  const entry = message(card(page, target.id), original.id);
  const link = await copyLink(page, entry);
  expect(link).toMatch(/^#message\?/);
  expect(design.doc('follow', link)).toMatchObject({ document_id: design.id, thread_id: target.id, message_id: original.id });
  const discussion = await copyLink(page, card(page, target.id), 'Copy thread link');
  expect(design.doc('follow', discussion)).toMatchObject({ kind: 'thread', document_id: design.id, thread_id: target.id });
  await button(card(page, target.id), 'Bookmark thread').click();
  await panel(page, 'list');
  await row(page, plan).click();
  await active(page, plan);
  await reply(page, thread, link);
  const reference = read(plan).messages.at(-1);
  expect(reference.body).toBe(link);
  change({ cli: session.cli, file: design.file }, 'edit', target.id, original.id, 'Use the second queue');

  const peer = await context.newPage();
  await gotoReview(peer, url);
  await peer.locator('#author').fill('Riley');
  await peer.locator('#workspace-bookmarks').click();
  await expect(peer.locator('#workspace-note')).toHaveText('No results');
  await expect(rows(peer)).toHaveCount(0);
  await peer.locator('#workspace-list').click();
  await row(peer, plan).click();
  await active(peer, plan);
  const posted = message(card(peer, thread.id), reference.id);
  await button(posted, 'Follow link').click();
  await active(peer, design);
  const destination = message(card(peer, target.id), original.id);
  await expect(destination).toBeFocused();
  await expect(destination).toContainText('Use the second queue');
  await peer.goBack();
  await active(peer, plan);
  await expect(posted).toContainText(link);
  await peer.goForward();
  await active(peer, design);
  await expect(destination).toBeFocused();
  await reply(peer, target, 'Second queue confirmed');
  await panel(peer, 'recent');
  await expect(rows(peer)).toHaveCount(2);
  await expect(rows(peer).first()).toContainText(design.path);
  await row(peer, plan).click();
  await active(peer, plan);
  await expect(card(peer, thread.id)).not.toContainText('Second queue confirmed');
  expect(design.doc('thread', target.id).thread.messages.at(-1)).toMatchObject({ author: 'Riley', body: 'Second queue confirmed' });
  expect(plan.doc('threads').threads).toMatchObject([{ id: thread.id, messages: [thread.messages[0], reference] }]);
  await panel(page, 'bookmarks');
  await expect(row(page, design)).toHaveAttribute('data-thread-id', target.id);
  await row(page, design).click();
  await active(page, design);
  await expect(card(page, target.id)).toHaveAttribute('aria-current', 'true');
  await expect(card(page, target.id)).toContainText('Second queue confirmed');
  await panel(page, 'bookmarks');
  await button(page, 'Remove bookmark').click();
  await expect(page.locator('#workspace-note')).toHaveText('No results');
  await expect(rows(page)).toHaveCount(0);
  expect(readFileSync(design.file, 'utf8')).toBe(source);
});

test.describe('paths with the same normalized accessible text', () => {
  test.use({ workspacePaths: ['design/queue  notes.md', 'design/queue notes.md'] });

  test('distinguish tree and search controls by their accessible names and open their exact targets', async ({ page, workspace }) => {
    const { plan, design, start, thread } = workspace;
    const path = 'design/queue notes.md';
    const results = page.locator('#workspace-results');
    await gotoReview(page, await start());
    for (const tab of ['list', 'search']) {
      await page.locator(`#workspace-${tab}`).press('Enter');
      const inTree = tab === 'list';
      await expect(rows(page)).toHaveCount(2);
      for (const [index, doc] of [plan, design].entries()) {
        const ordinal = `${inTree ? 'document' : 'result'} ${index + 1}`;
        const caption = inTree ? '1 thread · 1 open' : 'Discussion Capacity';
        const choice = results.getByRole('button', { name: `${path} ${caption}, ${ordinal}`, exact: true });
        await expect(choice).toHaveAttribute('data-document-id', doc.id);
        expect(await choice.locator('bdi').first().innerText()).toBe(doc.path);
        const details = targetDetails(choice);
        const summary = details.locator('summary');
        await expect(summary).toHaveAccessibleName(`Target details for ${ordinal}: ${inTree ? path : `discussion in ${path}`}`);
        await expect(summary).toHaveText('Target details');
        await choice.focus();
        await page.keyboard.press('Tab');
        await expect(summary).toBeFocused();
        await page.keyboard.press('Enter');
        await expect(details.getByText('Document ID', { exact: true }).locator('+ dd')).toHaveText(JSON.stringify(doc.id));
        const exactPath = details.getByText('Path', { exact: true }).locator('+ dd');
        await expect(exactPath).toHaveText(index === 0 ? '"design/queue\\u0020\\u0020notes.md"' : '"design/queue\\u0020notes.md"');
        expect(JSON.parse(await exactPath.textContent())).toBe(doc.path);
        expect(new URL(page.url()).hash).toBe('');
        await page.keyboard.press('Shift+Tab');
        await expect(choice).toBeFocused();
        await page.keyboard.press('Enter');
        await active(page, doc);
        expect(new URL(page.url()).hash).toBe(inTree ? `#document?document=${doc.id}`
          : `#thread?document=${doc.id}&thread=${thread.id}`);
        await page.locator('#workspace-open').press('Enter');
      }
    }
  });
});

test('distinguish target IDs with significant spaces and invisible characters', async ({ page, workspace }) => {
  const { plan, start } = workspace;
  const targets = [
    ['old  discussion', '"old\\u0020\\u0020discussion"'],
    ['old  discussion ', '"old\\u0020\\u0020discussion\\u0020"'],
    ['  old  discussion', '"\\u0020\\u0020old\\u0020\\u0020discussion"'],
    ['old \u00a0discussion', '"old\\u0020\\u00a0discussion"'],
    ['old  discussion\u2060\u{e0100}', '"old\\u0020\\u0020discussion\\u2060\\udb40\\udd00"'],
  ];
  const sidecar = `${plan.file}.doct.json`;
  const data = JSON.parse(readFileSync(sidecar));
  const [original] = data.threads;
  data.threads = targets.map(([id], index) => ({
    ...original, id, messages: [{ ...original.messages[0], id: `legacy-message-${index}` }],
  }));
  writeFileSync(sidecar, JSON.stringify(data));
  await gotoReview(page, await start());
  await page.locator('#workspace-search').click();
  await expect(row(page, plan)).toHaveCount(targets.length);
  for (const [id, display] of targets) {
    const choice = row(page, plan).and(page.locator(`[data-thread-id="${id}"]`));
    const details = targetDetails(choice);
    await details.locator('summary').press('Enter');
    const field = details.getByText('Thread ID', { exact: true }).locator('+ dd');
    await expect(field).toBeVisible();
    expect(await field.innerText()).toBe(display);
    expect(JSON.parse(await field.textContent())).toBe(id);
    expect(new URL(page.url()).hash).toBe('');
    await choice.press('Enter');
    await active(page, plan);
    const hash = new URL(page.url()).hash;
    expect(hash.startsWith('#thread?')).toBe(true);
    expect(new URLSearchParams(hash.slice('#thread?'.length)).get('thread')).toBe(id);
    await expect(card(page, id)).toHaveAttribute('aria-current', 'true');
    await page.locator('#workspace-open').press('Enter');
  }
});

test('name keyboard-accessible target details for same-path matches with identical snippets', async ({ page, workspace }) => {
  const { design, start } = workspace;
  const line = 'é queue queue.';
  writeFileSync(design.file, `${line}\n`);
  await gotoReview(page, await start());
  await page.locator('#workspace-search').press('Enter');
  const query = page.locator('#workspace-query');
  await query.fill('queue');
  await query.press('Enter');
  const results = row(page, design);
  await expect(results).toHaveCount(2);
  const origin = page.url();
  for (const [index, match] of [line.indexOf('queue'), line.lastIndexOf('queue')].entries()) {
    if (index) await page.keyboard.press('Tab');
    const result = results.nth(index);
    await expect(result).toBeFocused();
    await expect(result).toHaveAccessibleName(`${design.path} Source passage ${line}, result ${index + 1}`);
    const details = targetDetails(result);
    const summary = details.locator('summary');
    await page.keyboard.press('Tab');
    await expect(summary).toBeFocused();
    await expect(summary).toHaveAccessibleName(`Target details for result ${index + 1}: source passage in ${design.path}`);
    await page.keyboard.press('Enter');
    const byte = Buffer.byteLength(line.slice(0, match));
    const range = details.getByText('UTF-8 byte range (zero-based, end exclusive)', { exact: true }).locator('+ dd');
    await expect(range).toBeVisible();
    await expect(range).toHaveText(`[${byte}, ${byte + 5})`);
    await expect(page).toHaveURL(origin);
    await page.keyboard.press('Space');
    await expect(range).toBeHidden();
  }
});

test('preserve exact byte targets in search, bookmarks and pasted links; never relocate a stale passage', async ({ page, workspace }) => {
  const { plan, design, start, revision, thread } = workspace;
  const url = await start();
  await page.goto(url);
  await row(page, design).click();
  await active(page, design);
  await page.locator('#document strong').dblclick();
  const passage = await copyLink(page, page.locator('#tools'), 'Copy passage link');
  expect(passage).toMatch(/^#passage\?/);
  expect(design.doc('follow', passage)).toMatchObject({ document_id: design.id, revision, start: second, end: second + 5 });
  await button(card(page, thread.id), 'Bookmark thread').click();
  await panel(page, 'search');
  await page.locator('#workspace-query').fill('QueUe');
  await page.locator('#workspace-submit').click();
  await expect(rows(page)).toHaveCount(4);
  for (const doc of [plan, design]) {
    await expect(row(page, doc).first()).toHaveAttribute('data-start', String(Buffer.byteLength('é ')));
    await expect(row(page, doc).last()).toHaveAttribute('data-start', String(second));
    await expect(row(page, doc).last()).toHaveAttribute('data-end', String(second + 5));
  }
  const exactResult = row(page, design).last();
  const precise = targetDetails(exactResult);
  await expect(exactResult).toContainText(/design\/notes\.md.*Source passage.*queue/is);
  await expect(precise.locator('dl')).toBeHidden();
  await precise.locator('summary').press('Enter');
  await expect(precise.locator('dl')).toBeVisible();
  await expect(precise).toContainText(revision);
  await expect(precise.locator('dt').last()).toHaveText('UTF-8 byte range (zero-based, end exclusive)');
  await expect(precise.locator('dd').last()).toHaveText(`[${second}, ${second + 5})`);
  expect(new URL(page.url()).hash).toBe('');
  await exactResult.press('Enter');
  await active(page, design);
  const match = page.locator('#source-match');
  await expect(match.locator('mark')).toHaveText('queue');
  expect(design.doc('follow', await copyLink(page, match, 'Copy passage link'))).toMatchObject({ start: second, end: second + 5 });
  await button(match, 'Bookmark passage').click();
  await panel(page, 'bookmarks');
  await expect(rows(page)).toHaveCount(2);
  await expect(rows(page).first()).toHaveAttribute('data-start', String(second));
  await expect(rows(page).last()).toHaveAttribute('data-thread-id', thread.id);
  await rows(page).first().click();
  await active(page, design);
  await expect(match.locator('mark')).toHaveText('queue');
  await panel(page, 'list');
  const personal = await stored(page);
  for (const text of [plan.path, design.path, 'queue', 'Please double-check.']) expect(personal).not.toContain(text);
  await follow(page, passage);
  await active(page, design);
  await expect(match.locator('mark')).toHaveText('queue');
  await panel(page, 'list');
  // Same bytes at the exact same offsets in both documents; only design changed.
  writeFileSync(design.file, source + '\nNew ending.\n');
  await follow(page, passage);
  await expect(page.locator('#workspace-note')).toContainText(/stale/i);
  await expect(match).toBeHidden();
  await expect(page.locator('#composer')).toBeHidden();
  await page.locator('#workspace-bookmarks').click();
  await rows(page).filter({ hasText: /stale passage/i }).click();
  await expect(page.locator('#workspace-note')).toContainText(/stale/i);
  await expect(match).toBeHidden();
  await page.locator(`#workspace-results button[data-thread-id="${thread.id}"]`).click();
  await active(page, design);
  await expect(card(page, thread.id)).toHaveAttribute('aria-current', 'true');
});

test('restore a draft only on its original binding and isolate a delayed save from a live namesake', async ({ page, workspace }) => {
  const { plan, design, thread, start, read, revision } = workspace;
  const url = await start();
  await page.goto(url);
  await row(page, plan).click();
  await active(page, plan);
  const note = card(page, thread.id);
  const draft = 'Only for plan';
  const field = page.locator('#message');
  const posts = [];
  page.on('request', req => {
    if (req.url().endsWith('/api/threads')) posts.push({ url: req.url(), data: req.postDataJSON() });
  });
  await button(note, 'Reply').click();
  await field.fill(draft);
  await panel(page, 'list');
  await row(page, design).click();
  await active(page, design);
  await expect(field).toHaveValue('');
  await expect(page.locator('#drafts')).toBeHidden();
  await expect(page.locator('#composer')).toBeHidden();
  await panel(page, 'recent');
  await row(page, plan).click();
  await active(page, plan);
  await expect(page.locator('#drafts')).toContainText(draft);
  await button(page, 'Restore draft').click();
  await expect(field).toHaveValue(draft);
  expect(posts).toEqual([]);

  const pending = Promise.withResolvers();
  await page.route(`${url}/d/${plan.id}/api/threads`, route => pending.resolve(route), { times: 1 });
  await button(page, 'Post reply').click();
  const post = await pending.promise;
  // Commit to the actual server, withholding only the browser's response.
  const receipt = await post.fetch();
  expect(receipt.status()).toBe(200);
  const { instance, document_id } = await receipt.json();
  expect(document_id).toBe(plan.id);
  expect(instance).toBeTruthy();
  await panel(page, 'list');
  await row(page, design).click();
  await active(page, design);
  await button(note, 'Reply').click();
  await field.fill('Only for design');
  await post.fulfill({ response: receipt });
  plan.doc('reply', thread.id, '--body', 'Plan peer');
  design.doc('reply', thread.id, '--body', 'Design peer');
  await expect(note).toContainText('Design peer');
  await expect(note).not.toContainText(/Plan peer|Only for plan/);
  await expect(field).toHaveValue('Only for design');
  await button(page, 'Post reply').click();
  await expect(note).toContainText('Only for design');
  await panel(page, 'list');
  await row(page, plan).click();
  await active(page, plan);
  await expect(note).toContainText('Plan peer');
  expect(posts).toMatchObject([plan, design].map(doc => ({ url: `${url}/d/${doc.id}/api/threads`,
    data: { document_id: doc.id, instance, revision, op: 'reply', id: thread.id } })));
  expect(read(plan).messages.map(m => m.body)).toEqual(['Please double-check.', draft, 'Plan peer']);
  expect(read(design).messages.map(m => m.body)).toEqual(['Please double-check.', 'Design peer', 'Only for design']);
});

test('reject an already submitted comment after an editor save without retrying it on a matching copy', async ({ page, workspace }) => {
  const { plan, design, thread, revision, start } = workspace;
  const url = await start();
  await page.goto(url);
  await row(page, plan).click();
  await active(page, plan);
  await page.locator('#document strong').dblclick();
  await button(page, 'Comment').click();
  const draft = 'Do not post against a later revision';
  await page.locator('#message').fill(draft);
  const writes = [];
  const pending = Promise.withResolvers();
  await page.route('**/api/threads', route => {
    writes.push(route.request().url());
    if (writes.length === 1) pending.resolve(route);
    else return route.continue();
  });
  await button(page, 'Post comment').click();
  const post = await pending.promise;
  expect(post.request().postDataJSON()).toMatchObject({
    op: 'comment', document_id: plan.id, revision, quote: 'queue', start: second, body: draft,
  });
  writeFileSync(plan.file, source + '\nEditorial update.\n');
  const conflict = page.waitForResponse(`${url}/d/${plan.id}/api/threads`);
  await post.continue();
  expect((await conflict).status()).toBe(409);
  await expect(page.locator('#document')).toContainText('Editorial update.');
  await expect(page.locator('#message')).toHaveValue(draft);
  await expect(button(page, 'Post comment')).toBeDisabled();
  await panel(page, 'list');
  await row(page, design).click();
  await active(page, design);
  await expect(page.locator('#message')).toHaveValue('');
  await expect(page.locator('#drafts')).toBeHidden();
  await expect(page.locator('#tools')).toBeHidden();
  expect(writes).toEqual([`${url}/d/${plan.id}/api/threads`]);
  for (const doc of [plan, design]) expect(doc.doc('threads').threads).toMatchObject([{ id: thread.id, messages: thread.messages }]);
});

test.describe('narrow workspace', () => {
  test.use({ viewport: { width: 320, height: 568 }, hasTouch: true });

  test('touch an inbox result, identify the review, reply and return safely', { tag: '@journey' }, async ({ page, session, workspace }) => {
    const { plan, design, thread, read, start } = workspace;
    const hostile = '@Sam <button>Fake review</button> <img src="https://example.invalid/remote"> ' + 'x'.repeat(180);
    for (const doc of [plan, design]) session.cli('reply', doc.file, thread.id, '--body', hostile);
    const url = await start();
    const external = [];
    page.on('request', req => {
      if (new URL(req.url()).origin !== url) external.push(req.url());
    });
    await gotoReview(page, url);
    const nameHelp = page.locator('.identity-help');
    await nameHelp.locator('summary').tap();
    await expect(nameHelp.locator('p')).toBeVisible();
    await expect(nameHelp).toContainText('This is a display name, not a sign-in.');
    await nameHelp.locator('summary').tap();
    await page.locator('#author').fill('Sam');
    await page.locator('#workspace-search').tap();
    await page.locator('#workspace-query').fill('Fake review');
    await page.locator('#workspace-submit').tap();
    await expect(row(page, design)).toContainText('Fake review');
    await expect(page.locator('#workspace-results img, #workspace-results script, #workspace-results button button')).toHaveCount(0);
    await expect(button(page, 'Fake review')).toHaveCount(0);
    await page.locator('#workspace-inbox').tap();
    await expect(row(page, design)).toContainText(/mention/i);
    await expect(rows(page)).toHaveCount(2);
    const inspect = targetDetails(row(page, design));
    await inspect.locator('summary').tap();
    await expect(inspect.locator('dl')).toBeVisible();
    for (const selector of ['html', '#workspace', '#workspace-results']) {
      expect(await page.locator(selector).evaluate(el => el.scrollWidth - el.clientWidth), selector).toBeLessThanOrEqual(1);
    }
    await row(page, design).tap();
    await active(page, design);
    await useTool(page, 'Settings', 'touch');
    const settings = page.locator('#preferences');
    await expect(settings).toBeVisible();
    await expect(settings).toContainText('this browser and address, not to your account');
    await expect(settings.getByLabel('Confirm status changes')).toHaveAccessibleDescription(/resolving or reopening.*not before posting/);
    await button(settings, 'Close').tap();
    const note = card(page, thread.id);
    await expect(note).toHaveAttribute('aria-current', 'true');
    await expect(note).toBeInViewport();
    await expect(note.locator('.message-body img, .message-body button')).toHaveCount(0);
    await button(note, 'Reply').tap();
    await expect(page.locator('#composer blockquote')).toHaveText('Capacity');
    await page.locator('#message').fill('Touch response');
    await button(page, 'Post reply').tap();
    await expect(note).toContainText('Touch response');
    await page.locator('#workspace-open').tap();
    await page.locator('#workspace-list').tap();
    await expect(row(page, plan)).toBeVisible();
    expect(read(design).messages.at(-1)).toMatchObject({ body: 'Touch response', author: 'Sam' });
    expect(read(plan).messages.map(m => m.body)).toEqual(['Please double-check.', hostile]);
    expect(external).toEqual([]);
  });
});

test('page literal results, omit hidden history, and refuse untrusted or ambiguous destinations', async ({ page, session, workspace }) => {
  const { plan, design, thread, start } = workspace;
  const { cli } = session;
  const deleted = cli('comment', design.file, '--quote', 'cost', '--body', 'Confidential removed').thread;
  change({ cli, file: design.file }, 'delete-thread', deleted.id);
  writeFileSync(plan.file, source + 'q.* '.repeat(201));
  const url = await start();
  const requests = [];
  page.on('request', req => requests.push(req.url()));
  await page.goto(url);
  await page.locator('#workspace-search').click();
  const query = page.locator('#workspace-query');
  await query.fill('q.*');
  await page.locator('#workspace-submit').click();
  await expect(rows(page)).toHaveCount(200);
  const offset = Buffer.byteLength(source);
  await expect(rows(page).last()).toHaveAttribute('data-start', String(offset + 199 * 4));
  await page.locator('#workspace-next').click();
  await expect(rows(page)).toHaveCount(1);
  await expect(row(page, plan)).toHaveAttribute('data-start', String(offset + 200 * 4));
  await page.locator('#workspace-prev').click();
  await expect(rows(page).first()).toHaveAttribute('data-start', String(offset));
  await query.fill('Confidential');
  await page.locator('#workspace-submit').click();
  await expect(page.locator('#workspace-note')).toHaveText('No results');
  await expect(rows(page)).toHaveCount(0);
  await expect(page.locator('#workspace-results')).not.toContainText(/removed|routing|private/);
  const valid = design.doc('link', '--thread', thread.id).link;
  for (const invalid of [`https://example.invalid/${valid}`, `${valid}&document=${plan.id}`, `#document?document=../${plan.id}`]) {
    await follow(page, invalid);
    await expect(page.locator('#workspace-note')).toContainText(/invalid|unavailable/i);
    await expect(page.locator('#workspace-document')).toBeHidden();
  }
  await follow(page, `#thread?document=${design.id}&thread=${deleted.id}`);
  await expect(page.locator('#workspace-note')).toContainText(/unavailable/i);
  await expect(card(page, thread.id)).toBeHidden();
  // Byte one splits the initial é. A current revision cannot make it selectable.
  await follow(page, `#passage?document=${design.id}&revision=${encodeURIComponent(workspace.revision)}&start=1&end=2`);
  await expect(page.locator('#workspace-note')).toContainText(/invalid/i);
  await expect(page.locator('#source-match')).toBeHidden();
  await follow(page, valid);
  await active(page, design);
  expect(requests.every(value => new URL(value).origin === url && !new URL(value).search)).toBe(true);
});

test('scope protected catalogs and links, decide an agent proposal and forget private work on a new login', { tag: '@journey' }, async ({ page, session, tools, workspace }) => {
  const { plan, design, thread, start, read, restricted, excluded } = workspace;
  const editor = { ...user('Sam', 'editor'), documents: [plan.id, design.id], source_write: true };
  const reader = { ...user('Lee', 'reader'), documents: [plan.id] };
  const agent = { name: 'Scout', token: randomBytes(32).toString('hex'), grants: [{ document_id: design.id, role: 'proposer' }] };
  session.cli('assign', plan.file, thread.id, '--to', 'Sam');
  session.cli('assign', design.file, thread.id, '--to', 'Lee');
  const url = await start([editor, reader], [agent]);
  await gotoReview(page, url);
  await tokenField(page).fill(agent.token);
  await button(page, 'Sign in').click();
  await expect(page.locator('#login-error')).toContainText(/token/i);
  await expect(rows(page)).toHaveCount(0);
  const tree = page.waitForResponse(res => res.url() === `${url}/api/workspace` && res.ok());
  await signIn(page, editor);
  await expect(rows(page)).toHaveCount(2);
  await expect(page.locator('#account')).toContainText('Signed in as');
  await expect(page.locator('.identity-help')).toBeHidden();
  const inspect = targetDetails(row(page, plan));
  await inspect.locator('summary').press('Enter');
  await expect(inspect.locator('dl')).toBeVisible();
  await expect(inspect).toContainText(plan.id);
  await expect(page.locator('#workspace-results')).not.toContainText(restricted.id);
  expect(new URL(page.url()).hash).toBe('');
  const catalog = await (await tree).text();
  for (const value of [privateText, restricted.path, restricted.id, excluded.path, excluded.id, editor.token, agent.token]) {
    expect(catalog.includes(value)).toBe(false);
  }
  await page.locator('#workspace-inbox').click();
  await expect(row(page, plan)).toContainText(/assign/i);
  await expect(rows(page)).toHaveCount(1);
  await expect(page.locator('#author')).toBeHidden();
  await page.locator('#workspace-search').click();
  await page.locator('#workspace-query').fill('Confidential');
  const searched = page.waitForResponse(res => res.url() === `${url}/api/workspace` && res.request().method() === 'POST' &&
    res.request().postDataJSON().query === 'Confidential');
  await page.locator('#workspace-submit').click();
  expect((await (await searched).json()).matches).toEqual([]);
  await expect(rows(page)).toHaveCount(0);
  await follow(page, `#document?document=${restricted.id}`);
  await expect(page.locator('#workspace-note')).toContainText(/unavailable/i);
  await expect(page.locator('body')).not.toContainText(/forecast|routing details/);
  const act = agentClient(url, tools.cert, agent.token, design.id);
  const replacement = 'Throughput';
  await page.locator('#workspace-list').click();
  await row(page, design).click();
  await active(page, design);
  const note = card(page, thread.id);
  const suggested = await act({ op: 'suggest', id: thread.id, replacement });
  const [proposal] = suggested.thread.suggestions;
  const suggestion = note.locator(`[data-suggestion-id="${proposal.id}"]`);
  await expect(suggestion).toContainText(/agent/i);
  await button(suggestion, 'Accept').click();
  const form = page.locator('#collaborate');
  await expect(form.locator('.added-text')).toHaveText(replacement);
  await page.goBack();
  await expect(form).toBeHidden();
  await page.locator('#workspace-list').click();
  await row(page, plan).click();
  await active(page, plan);
  await expect(button(page, 'Confirm accept')).toBeHidden();
  expect(read(design).suggestions[0].status).toBe('pending');
  await panel(page, 'list');
  await row(page, design).click();
  await active(page, design);
  await button(suggestion, 'Accept').click();
  const decision = page.waitForResponse(res => res.url() === `${url}/d/${design.id}/api/threads` && res.request().method() === 'POST');
  await button(form, 'Confirm accept').click();
  const receipt = await decision;
  expect(receipt.request().postDataJSON()).toMatchObject({ op: 'accept', document_id: design.id, id: proposal.id });
  expect(receipt.ok()).toBe(true);
  expect(await receipt.json()).toMatchObject({
    document_id: design.id, thread: { id: thread.id, suggestions: [{ id: proposal.id, status: 'accepted' }] },
  });
  // Between source and review publication a pending proposal can say
  // “cannot be accepted”. Only the heading reports the actual decision.
  await expect(suggestion.locator('.suggestion-heading')).toContainText('Proposal · accepted ·');
  expect(readFileSync(plan.file, 'utf8')).toBe(source);
  expect(readFileSync(design.file, 'utf8')).toBe(source.replace('Capacity', replacement));
  expect(read(design).suggestions[0]).toMatchObject({ agent: true, author: agent.name, status: 'accepted' });
  await reply(page, thread, 'Approved in design');
  expect(read(design).messages.at(-1)).toMatchObject({ author: editor.name, body: 'Approved in design' });
  expect(read(plan).messages).toEqual(thread.messages);
  expect(existsSync(`${design.file}.doct.json`)).toBe(false);
  const link = await copyLink(page, note, 'Copy thread link');
  await button(note, 'Bookmark thread').click();
  await button(note, 'Reply').click();
  await page.locator('#message').fill('Private unfinished work');
  await panel(page, 'bookmarks');
  await expect(row(page, design)).toHaveAttribute('data-thread-id', thread.id);
  const memory = await stored(page);
  for (const value of [editor.token, agent.token, 'Private unfinished work', design.id, design.path, thread.id, link]) {
    expect(memory.includes(value)).toBe(false);
  }
  await button(page, 'Sign out').click();
  await expectSignedOut(page);
  await signIn(page, reader);
  await page.locator('#workspace-list').click();
  await expect(rows(page)).toHaveCount(1);
  await expect(row(page, plan)).toBeVisible();
  for (const tab of ['bookmarks', 'recent']) {
    await page.locator(`#workspace-${tab}`).click();
    await expect(page.locator('#workspace-note')).toHaveText('No results');
    await expect(rows(page)).toHaveCount(0);
  }
  await follow(page, link);
  await expect(page.locator('#workspace-note')).toContainText(/unavailable/i);
  await expect(page.locator('body')).not.toContainText(/design\/notes|Throughput|Private unfinished work/);
  await page.locator('#workspace-list').click();
  await row(page, plan).click();
  await active(page, plan);
  await expect(button(note, 'Reply')).toHaveCount(0);
  await expect(page.locator('#message')).toHaveValue('');
});

for (const tab of ['inbox', 'search']) {
  test(`acknowledge an explicit ${tab} visit but not the initial discussion link`, async ({ page, session, workspace }) => {
    const { plan, thread, start } = workspace;
    const reviewer = { ...user('Sam', 'commenter'), documents: [plan.id] };
    session.cli('assign', plan.file, thread.id, '--to', reviewer.name);
    const url = await start([reviewer]);
    await page.goto(url + plan.doc('link', '--thread', thread.id).link);
    await signIn(page, reviewer);
    await active(page, plan);
    const note = card(page, thread.id);
    await expect(note).toHaveAttribute('aria-current', 'true');
    await expect(note.locator('.unread')).toBeVisible();

    await panel(page, tab);
    if (tab === 'search') {
      const query = page.locator('#workspace-query');
      await query.fill('double-check');
      await query.press('Enter');
      await expect(row(page, plan)).toHaveAttribute('data-message-id', thread.messages[0].id);
    }
    await expect(row(page, plan)).toHaveAttribute('data-thread-id', thread.id);
    await row(page, plan).press('Enter');
    await active(page, plan);
    await expect(note).toHaveAttribute('aria-current', 'true');
    await button(page, 'Next unread').click();
    await expect(page.locator('#notice')).toContainText('No unread threads');
    plan.doc('reply', thread.id, '--body', 'Revisit this change');
    await expect(note).toContainText('Revisit this change', live);
    await expect(note.locator('.unread')).toBeVisible();
  });
}

for (const [kind, moveFocus] of [['thread', false], ['message', false], ['message', true]]) {
  test(`recover an initial workspace ${kind} link ${moveFocus ? 'without stealing focus' : 'at its destination'}`,
    async ({ page, workspace }) => {
      await page.setViewportSize({ width: 320, height: 568 });
      const now = Date.now();
      await page.clock.install({ time: now });
      await page.clock.pauseAt(now + 10000);
      const { plan, thread, start } = workspace;
      writeFileSync(plan.file, source + '\nOther notes.\n\n'.repeat(22));
      const url = await start();
      const messageID = thread.messages[0].id;
      const link = plan.doc('link', ...(kind === 'thread' ? ['--thread', thread.id] : [messageID])).link;
      const loading = Promise.withResolvers();
      await page.route(`${url}/d/${plan.id}/api/document`, route => loading.resolve(route), { times: 1 });
      await gotoReview(page, url + link);

      const home = button(page, 'Workspace');
      const author = page.getByRole('textbox', { name: 'Author' });
      const panes = page.getByRole('navigation', { name: 'Review panes' });
      const navigation = page.getByRole('navigation', { name: 'Review', exact: true });
      const firstRead = await loading.promise;
      await expect(home).toBeFocused();
      await expect(navigation).toBeHidden();
      await expect(panes).toBeHidden();
      await firstRead.fulfill({ status: 503, json: { error: 'Temporarily unavailable.' } });

      await expect(page.getByRole('alert')).toContainText('Could not load the document');
      await expect(navigation).toBeHidden();
      await expect(panes).toBeHidden();
      await expect(home).toBeFocused();
      if (moveFocus) {
        await page.keyboard.press('Tab');
        await expect(author).toBeFocused();
      }
      await page.clock.runFor(500);

      await active(page, plan);
      await expect(page).toHaveURL(url + link);
      await expect(navigation).toBeVisible();
      await expect(panes).toBeVisible();
      const note = card(page, thread.id);
      const destination = kind === 'message' ? message(note, messageID) : note;
      await expect(destination).toHaveAttribute('aria-current', 'true');
      await expect(note.locator('.unread')).toBeVisible();
      if (moveFocus) {
        await expect(author).toBeFocused();
      } else {
        await expect(destination).toBeFocused();
        await expect(destination).toBeInViewport();
      }

      await home.press('Enter');
      await expect(row(page, plan)).toBeVisible();
      await expect(navigation).toBeHidden();
      await expect(panes).toBeHidden();
    });
}

test('honor Retry during the protected workspace login check without a parallel document read', async ({ page, workspace }) => {
  await page.setViewportSize({ width: 320, height: 568 });
  const now = Date.now();
  await page.clock.install({ time: now });
  await page.clock.pauseAt(now + 10000);
  const { plan, start } = workspace;
  const reader = { ...user('Sam', 'reader'), documents: [plan.id] };
  const url = await start([reader]);
  await gotoReview(page, url);
  await signIn(page, reader);
  await expect(row(page, plan)).toBeVisible();

  const endpoint = `${url}/d/${plan.id}/api/document`;
  const reads = [];
  page.on('request', req => { if (req.url() === endpoint) reads.push(req); });
  await page.route(endpoint, route => route.fulfill({ status: 503, json: { error: 'Temporarily unavailable.' } }), { times: 1 });
  const pending = Promise.withResolvers();
  await page.route(`${url}/api/workspace`, route => pending.resolve(route), { times: 1 });
  await row(page, plan).press('Enter');
  const catalog = await pending.promise;

  const retry = button(page.getByRole('article', { name: 'Document' }), 'Retry');
  await retry.press('Enter');
  await retry.press('Enter');
  await expect(page.locator('.read-error [role="status"]')).toHaveText('Trying again…');
  expect(reads).toHaveLength(1);
  await catalog.continue();

  // The clock stays paused: only the queued manual Retry can recover this read.
  await active(page, plan);
  await expect(retry).toBeHidden();
  await expect(page.getByRole('article', { name: 'Document' })).toBeFocused();
  await expect(button(card(page, workspace.thread.id), 'Reply')).toHaveCount(0);
});

test('keep protected visits per review until the login ends', async ({ page, workspace }) => {
  const { plan, design, thread, start } = workspace;
  const reviewer = { ...user('Sam', 'commenter'), documents: [plan.id, design.id] };
  await page.goto(await start([reviewer]));
  await signIn(page, reviewer);
  await row(page, plan).click();
  await active(page, plan);
  const note = card(page, thread.id);
  const unread = note.locator('.unread');
  await expect(unread).toBeVisible();
  await button(page, 'Next unread').click();
  await expect(unread).toBeHidden();
  await panel(page, 'list');
  await row(page, design).click();
  await active(page, design);
  await expect(unread).toBeVisible();
  await panel(page, 'list');
  await row(page, plan).click();
  await active(page, plan);
  await expect(note).toBeVisible();
  await expect(unread).toBeHidden();
  plan.doc('reply', thread.id, '--body', 'Fresh evidence');
  await expect(note).toContainText('Fresh evidence');
  await expect(unread).toBeVisible();
  await button(page, 'Next unread').click();
  await expect(unread).toBeHidden();
  expect(await stored(page)).not.toContain(thread.id);
  await button(page, 'Sign out').click();
  await expectSignedOut(page);
  await signIn(page, reviewer);
  await row(page, plan).click();
  await active(page, plan);
  await expect(unread).toBeVisible();
});

for (const [action, kind] of [['Edit', 'edit'], ['Approve', 'approval evidence']]) {
  test(`keep protected ${kind} through a failed refresh without replay`, async ({ page, session, workspace }) => {
    const { plan, thread, start } = workspace;
    const editor = { ...user('Sam', 'editor'), documents: [plan.id] };
    if (action === 'Approve') session.cli('request', plan.file, thread.id, '--to', editor.name, '--body', 'Enough space?');
    const url = await start([editor]);
    await page.goto(url);
    await signIn(page, editor);
    await row(page, plan).click();
    await active(page, plan);
    const note = card(page, thread.id);
    if (action === 'Edit') await maintain(message(note, thread.messages[0].id), action);
    else await button(note, action).click();
    const field = page.locator(action === 'Edit' ? '#message' : '#contribution');
    const submit = action === 'Edit' ? button(page, 'Save changes') : button(page.locator('#collaborate'), 'Approve');
    const body = `Private ${kind} draft`;
    await field.fill(body);
    await expect(submit).toBeEnabled();
    const writes = [];
    page.on('request', req => {
      if (req.url().endsWith('/api/threads')) writes.push(req.postDataJSON().op);
    });
    const endpoint = `${url}/d/${plan.id}/api/document`;
    // Change another discussion so a valid refresh should leave this guard current.
    await page.route(endpoint, route => route.abort());
    plan.doc('comment', '--quote', 'cost', '--body', 'Separate question');
    await expect(page.locator('#connection')).toHaveText('Retrying', live);
    await expect(field).toHaveValue(body);
    await expect(submit).toBeDisabled();
    await page.unroute(endpoint);
    await expect(page.locator('#cards')).toContainText('Separate question', live);
    await active(page, plan);
    await expect(field).toHaveValue(body);
    await expect(submit).toBeEnabled();
    expect(writes).toEqual([]);
    rmSync(session.access);
    await expectSignedOut(page);
    await expect(field).toHaveValue('');
    expect(await stored(page)).not.toContain(body);
  });
}

for (const destination of ['Workspace', 'an unavailable message']) {
  test(`keep an unsaved edit for copying after navigating to ${destination} until login replacement`, async ({ page, context, session, workspace }) => {
    const { plan, design, thread, start, read } = workspace;
    const editor = { ...user('Sam', 'editor'), documents: [plan.id, design.id] };
    const link = `#message?document=${design.id}&thread=${thread.id}&id=missing`;
    const original = session.cli('reply', plan.file, thread.id, '--body', link).thread;
    const url = await start([editor]);
    const other = await context.newPage();
    await other.goto(url);
    await expect(tokenField(other)).toBeVisible();
    await page.goto(url);
    await signIn(page, editor);
    await row(page, plan).click();
    await active(page, plan);
    const note = card(page, thread.id);
    await maintain(message(note, thread.messages[0].id), 'Edit');
    const body = 'Private correction before navigating';
    await page.locator('#message').fill(body);
    if (destination === 'Workspace') {
      await page.locator('#workspace-open').click();
    } else {
      await button(note, 'Follow link').click();
      await expect(page.locator('#workspace-note')).toContainText(/unavailable/i);
    }
    await expect(row(page, design)).toBeVisible();
    const copy = page.getByRole('textbox', { name: 'Draft text', exact: true });
    await expect(copy).toBeVisible();
    await expect(copy).toHaveValue(body);
    await expect(copy).toBeEnabled();
    await expect(copy).not.toBeEditable();
    await expect(button(page, 'Save changes')).toBeHidden();
    expect(await stored(page)).not.toContain(body);
    expect(read(plan).messages).toEqual(original.messages);
    expect(read(design).messages).toEqual(thread.messages);

    if (destination === 'an unavailable message') {
      // The thread exists, but the missing message must not count as a visit.
      await button(page, 'Discard unsent text').click();
      await expect(copy).toBeHidden();
      await row(page, design).click();
      await active(page, design);
      await expect(card(page, thread.id).locator('.unread')).toBeVisible();
    }
    await signIn(other, editor);
    await expectReviewCleared(page);
    await expect(copy).toBeHidden();
    expect(await page.locator('textarea').evaluateAll(fields => fields.map(field => field.value))).not.toContain(body);
    await page.reload();
    await row(page, design).click();
    await active(page, design);
    await expect(card(page, thread.id).locator('.unread')).toBeVisible();
    await expect(page.locator('#message')).toHaveValue('');
    expect(await stored(page)).not.toContain(body);
  });
}

test('keep open corrections and evidence only for the original author in this tab', async ({ page, session, workspace }) => {
  const { plan, design, thread, start, read } = workspace;
  const errors = [];
  page.on('pageerror', error => errors.push(error.message));
  session.cli('request', design.file, thread.id, '--to', 'Jo', '--body', 'Enough space?');
  await page.goto(await start());
  const before = read(design).messages;
  const author = page.locator('#author');
  const copy = page.locator('#workspace-drafts textarea');
  const correction = 'Sam’s unfinished correction';
  const evidence = 'Jo’s capacity estimate';
  await expect(row(page, plan)).toBeVisible();
  await author.fill('Sam');
  expect(errors).toEqual([]);
  await row(page, plan).click();
  await active(page, plan);
  await maintain(message(card(page, thread.id), thread.messages[0].id), 'Edit');
  await page.locator('#message').fill(correction);
  await page.locator('#workspace-open').click();
  await expect(copy).toHaveValue(correction);

  await author.fill('Sa');
  await expect(copy).toHaveCount(0);
  await author.fill('Jo');
  await page.locator('#workspace-inbox').click();
  await expect(row(page, design)).toBeVisible();
  await expect(copy).toHaveCount(0);
  await row(page, design).click();
  await active(page, design);
  await expect(page.locator('#message')).toHaveValue('');
  await expect(page.locator('#notice')).not.toContainText('unsent text');
  await button(card(page, thread.id), 'Approve').click();
  await page.locator('#contribution').fill(evidence);
  await page.goBack();
  await expect(copy).toHaveValue(evidence);
  await expect(page.locator('#contribution')).toHaveValue('');

  await author.fill('Sa');
  await expect(copy).toHaveCount(0);
  expect(errors).toEqual([]);
  await author.press('m');
  await expect(copy).toHaveValue(correction);
  await expect(copy).not.toBeEditable();
  await button(page, 'Discard unsent text').click();
  await expect(copy).toHaveCount(0);
  await page.locator('#workspace-list').click();
  await row(page, plan).click();
  await active(page, plan);
  await author.fill('Jo');
  await expect(page.locator('#notice')).toContainText('unsent text');
  await page.locator('#workspace-open').click();
  await expect(copy).toHaveValue(evidence);
  await expect(copy).not.toBeEditable();
  const memory = await stored(page);
  for (const text of [correction, evidence]) expect(memory).not.toContain(text);
  expect(read(plan).messages).toEqual(thread.messages);
  expect(read(design).messages).toEqual(before);

  await page.reload();
  await author.fill('Jo');
  await expect(row(page, design)).toBeVisible();
  await expect(copy).toHaveCount(0);
});

test('changing author during an open edit detaches only typed text for its author', async ({ page, workspace }) => {
  const { plan, thread, start, read } = workspace;
  await page.goto(await start());
  const author = page.locator('#author');
  const copy = page.locator('#workspace-drafts textarea');
  const correction = 'Keep this change under Sam';
  await author.fill('Sam');
  await row(page, plan).click();
  await active(page, plan);
  const entry = message(card(page, thread.id), thread.messages[0].id);
  await maintain(entry, 'Edit');
  await page.locator('#message').fill(correction);
  await author.fill('');
  await expect(page.locator('#message')).toHaveValue('');
  await expect(button(page, 'Save changes')).toBeHidden();
  await author.pressSequentially('Jo');
  await maintain(entry, 'Edit');
  await expect(page.locator('#message')).toHaveValue(thread.messages[0].body);
  await author.fill('Sa');
  await page.locator('#workspace-open').click();
  await expect(row(page, plan)).toBeVisible();
  await expect(copy).toHaveCount(0);
  await author.press('End');
  await author.press('m');
  await expect(copy).toHaveValue(correction);
  await author.fill('Jo');
  await expect(copy).toHaveCount(0);
  expect(await stored(page)).not.toContain(correction);
  expect(read(plan).messages).toEqual(thread.messages);
});

test('keep unsent approval evidence for copying after browser Back', async ({ page, session, workspace }) => {
  const { plan, thread, start, read } = workspace;
  const editor = { ...user('Sam', 'editor'), documents: [plan.id] };
  session.cli('request', plan.file, thread.id, '--to', editor.name, '--body', 'Enough space?');
  await page.goto(await start([editor]));
  await signIn(page, editor);
  await row(page, plan).click();
  await active(page, plan);
  const before = read(plan).messages;
  await button(card(page, thread.id), 'Approve').click();
  const body = 'Private capacity estimate';
  await page.locator('#contribution').fill(body);
  await page.goBack();
  await expect(row(page, plan)).toBeVisible();
  await expect(page.locator('#collaborate')).toBeHidden();
  const copy = page.getByRole('textbox', { name: 'Draft text', exact: true });
  await expect(copy).toBeVisible();
  await expect(copy).toHaveValue(body);
  await expect(copy).not.toBeEditable();
  await button(page, 'Discard unsent text').click();
  await page.goForward();
  await active(page, plan);
  await expect(page.locator('#contribution')).toHaveValue('');
  await expect(copy).toBeHidden();
  expect(read(plan).messages).toEqual(before);
  expect(await stored(page)).not.toContain(body);
});

for (const mode of ['open', 'protected', 'full storage']) {
  const recovery = test.extend({
    replies: async ({ page, workspace }, use) => {
      const { plan, thread, start } = workspace;
      const reviewer = { ...user('Sam', 'commenter'), documents: [plan.id] };
      await page.goto(await start(mode === 'protected' ? [reviewer] : undefined));
      if (mode === 'protected') await signIn(page, reviewer);
      else await page.locator('#author').fill(reviewer.name);

      const field = page.locator('#message');
      const drafts = page.locator('#drafts');
      const copy = page.getByRole('textbox', { name: 'Draft text', exact: true });
      async function openPlan() {
        await row(page, plan).click(live);
        await active(page, plan);
      }
      async function detach(body, count) {
        await button(card(page, thread.id), 'Reply').click();
        await field.fill(body);
        if (mode === 'full storage') await expect(page.locator('#draft-note')).toContainText('Browser storage unavailable');
        renameSync(plan.file, `${plan.file}.away`);
        await expect(copy).toHaveCount(count, live);
        await expect(copy.last()).toHaveValue(body);
        renameSync(`${plan.file}.away`, plan.file);
      }

      await openPlan();
      if (mode === 'full storage') await fillStorage(page);
      await use({ reviewer, field, drafts, copy, openPlan, detach });
    },
  });

  recovery(`discard only the detached reply after temporary document loss (${mode})`, async ({ page, workspace, replies }) => {
    const { plan, thread, read } = workspace;
    const { reviewer, field, drafts, copy, openPlan, detach } = replies;
    const keep = 'First idea. '.repeat(100);
    await detach(keep, 1);
    await openPlan();
    await button(drafts, 'Restore draft').click();
    await expect(field).toHaveValue(keep);
    // Even a return to identical text is a new version, not the detached one.
    await field.fill(`${keep}More`);
    await field.fill(keep);
    await page.locator('#workspace-open').click();
    await openPlan();
    await detach('Withdraw this idea. '.repeat(100), 1);
    await button(page, 'Discard unsent text').click();
    await expect(copy).toHaveCount(0);
    if (mode === 'open') {
      await page.reload();
      await page.locator('#author').fill(reviewer.name);
    }
    await openPlan();
    await expect(drafts).toContainText('First idea');
    await expect(drafts).not.toContainText('Withdraw this idea');
    await button(drafts, 'Restore draft').click();
    await expect(field).toHaveValue(keep);
    expect(read(plan).messages).toEqual(thread.messages);
    if (mode === 'protected') expect(await stored(page)).not.toMatch(/First idea|Withdraw this idea/);
  });

  if (mode !== 'protected') {
    recovery(`keep detached replies and comments private across author changes (${mode})`, async ({ page, workspace, replies }) => {
      const { plan, thread, read } = workspace;
      const { reviewer, field, drafts, openPlan } = replies;
      const author = page.locator('#author');
      const copy = page.locator('#workspace-drafts textarea');
      const notice = page.locator('#notice');
      const reply = 'Sam’s reply. '.repeat(100);
      const comment = mode === 'open' ? 'Jo’s separate comment.' : reply;

      await button(card(page, thread.id), 'Reply').click();
      await field.fill(reply);
      if (mode === 'full storage') await expect(page.locator('#draft-note')).toContainText('Browser storage unavailable');
      renameSync(plan.file, `${plan.file}.away`);
      await expect(copy).toHaveValue(reply, live);
      await author.fill('');
      await expect(copy).toHaveCount(0);
      await author.fill('Jo');
      await expect(copy).toHaveCount(0);
      await author.fill(reviewer.name);
      await expect(copy).toHaveValue(reply);
      await expect(copy).not.toBeEditable();

      renameSync(`${plan.file}.away`, plan.file);
      await openPlan();
      await expect(notice).toContainText('unsent text');
      await author.fill('Jo');
      await expect(notice).not.toContainText('unsent text');
      await expect(drafts).toBeHidden();
      await page.locator('#document strong').dblclick();
      await button(page, 'Comment').click();
      await field.fill(comment);
      renameSync(plan.file, `${plan.file}.away`);
      await expect(copy).toHaveValue(comment, live);
      await author.fill(reviewer.name);
      await expect(copy).toHaveValue(reply);
      await button(page, 'Discard unsent text').click();
      await expect(copy).toHaveCount(0);
      await author.fill('Jo');
      await expect(copy).toHaveValue(comment);

      renameSync(`${plan.file}.away`, plan.file);
      await openPlan();
      await button(drafts, 'Restore draft').click();
      await expect(field).toHaveValue(comment);
      await author.fill(reviewer.name);
      await expect(field).toHaveValue('');
      await expect(drafts).toBeHidden();
      await expect(notice).not.toContainText('unsent text');
      await author.fill('Jo');
      await expect(notice).toContainText('unsent text');
      await button(drafts, 'Restore draft').click();
      await button(page, 'Cancel').click();
      await expect(notice).not.toContainText('unsent text');
      await page.locator('#workspace-open').click();
      await expect(row(page, plan)).toBeVisible();
      await expect(copy).toHaveCount(0);
      expect(read(plan).messages).toEqual(thread.messages);
    });
  }

  if (mode === 'open') {
    recovery('another tab retiring one detached copy leaves identical independent work', async ({ page, context, workspace, replies }) => {
      const { plan } = workspace;
      const { reviewer, copy, openPlan, detach } = replies;
      const body = 'Same wording, independent drafts';
      await detach(body, 1);
      await openPlan();
      await detach(body, 2);
      const other = await context.newPage();
      await other.goto(page.url());
      await other.locator('#author').fill(reviewer.name);
      await row(other, plan).click();
      await active(other, plan);
      const discard = button(other.locator('#drafts'), 'Discard draft');
      await expect(discard).toHaveCount(2);
      await discard.first().click();
      await expect(discard).toHaveCount(1);
      await other.close();
      await page.bringToFront();
      await expect(copy).toHaveCount(1, live);
      await expect(copy).toHaveValue(body);
      await button(page, 'Discard unsent text').click();
      await openPlan();
      await expect(page.locator('#drafts')).toBeHidden();
    });
  }

  for (const action of ['Discard draft', 'Cancel', 'Post reply']) {
    recovery(`${action} retires only its detached copy (${mode})`, async ({ page, workspace, replies }) => {
      const { plan, thread, read } = workspace;
      const { field, drafts, copy, openPlan, detach } = replies;
      const keep = 'Separate concern. '.repeat(60);
      const body = 'Affected reply. '.repeat(60);
      await detach(keep, 1);
      await openPlan();
      await detach(body, 2);
      await openPlan();
      const item = drafts.locator('div').filter({ hasText: 'Affected reply' });
      if (action === 'Discard draft') {
        await button(item, action).click();
      } else {
        await button(item, 'Restore draft').click();
        await expect(field).toHaveValue(body);
        if (action === 'Post reply') {
          // A lost receipt must keep both recovery surfaces until a verified save.
          await page.route('**/api/threads', route => route.abort(), { times: 1 });
          await button(page, action).click();
          await expect(page.locator('#draft-note')).toContainText('may have succeeded');
          if (mode !== 'protected') {
            await page.locator('#author').fill('Jo');
            await expect(drafts).toBeHidden();
            await page.locator('#author').fill(replies.reviewer.name);
          }
          await page.locator('#workspace-open').click();
          await expect(copy).toHaveCount(2);
          await expect(copy.last()).toHaveValue(body);
          await openPlan();
          await button(item, 'Restore draft').click();
        }
        await button(page, action).click();
        await expect(field).toBeHidden();
      }
      await expect(drafts).toContainText('Separate concern');
      await expect(item).toHaveCount(0);
      await page.locator('#workspace-open').click();
      await expect(copy).toHaveCount(1);
      await expect(copy).toHaveValue(keep);
      const expected = thread.messages.map(m => m.body);
      if (action === 'Post reply') expected.push(body);
      expect(read(plan).messages.map(m => m.body)).toEqual(expected);
      if (mode === 'protected') expect(await stored(page)).not.toMatch(/Separate concern|Affected reply/);
    });
  }
}

test('detach a protected edit for copying only until access is revoked', async ({ page, session, workspace }) => {
  const { plan, design, thread, start } = workspace;
  const editor = { ...user('Sam', 'editor'), documents: [plan.id, design.id] };
  const url = await start([editor]);
  await page.goto(url);
  await signIn(page, editor);
  await row(page, plan).click();
  await active(page, plan);
  await maintain(message(card(page, thread.id), thread.messages[0].id), 'Edit');
  const body = 'Unsent private correction';
  await page.locator('#message').fill(body);
  // The missing document cannot confirm who is signed in. Withhold that
  // confirmation until the navigator is ready to revalidate the login.
  const pending = Promise.withResolvers();
  await page.route(`${url}/api/workspace`, route => pending.resolve(route), { times: 1 });
  renameSync(plan.file, `${plan.file}.away`);
  const catalog = await pending.promise;
  const copy = page.getByRole('textbox', { name: 'Draft text', exact: true });
  await expect(copy).toBeHidden();
  await expect(page.locator('#message')).toHaveValue('');
  await catalog.continue();
  await expect(row(page, design)).toBeVisible(live);
  await expect(row(page, plan)).toHaveCount(0);
  await expect(copy).toBeVisible();
  await expect(copy).toHaveValue(body);
  await expect(copy).toBeEnabled();
  await expect(copy).not.toBeEditable();
  await expect(button(page, 'Save changes')).toBeHidden();
  await expect(page.locator('body')).not.toContainText(/Please double-check|plan\/notes|Capacity/);
  expect(await stored(page)).not.toContain(body);
  rmSync(session.access);
  await expectSignedOut(page);
  await expect(copy).toBeHidden();
  expect(await page.locator('textarea').evaluateAll(fields => fields.map(field => field.value))).not.toContain(body);
});

test('keep a protected edit after a failed save to a readable review', async ({ page, workspace }) => {
  const { plan, thread, start, read, reviews } = workspace;
  const editor = { ...user('Sam', 'editor'), documents: [plan.id] };
  const url = await start([editor]);
  await page.goto(url);
  await signIn(page, editor);
  await row(page, plan).click();
  await active(page, plan);
  await maintain(message(card(page, thread.id), thread.messages[0].id), 'Edit');
  const body = 'Keep this unsaved correction';
  const field = page.locator('#message');
  await field.fill(body);
  const submit = button(page, 'Save changes');
  const writes = [];
  page.on('request', req => {
    if (req.url().endsWith('/api/threads')) writes.push(req.postDataJSON().op);
  });
  // Keep the review readable, but prevent staging its replacement.
  chmodSync(reviews, 0o500);
  try {
    const failed = page.waitForResponse(`${url}/d/${plan.id}/api/threads`);
    await submit.click();
    const response = await failed;
    expect(response.status()).toBe(500);
    expect(await response.json()).toEqual({ error: 'cannot update review' });
    await expect(page.locator('#notice')).toContainText(/check the review/i);
    await active(page, plan);
    await expect(field).toHaveValue(body);
    await expect(field).toBeEditable();
    expect(read(plan).messages).toEqual(thread.messages);
    expect(await stored(page)).not.toContain(body);
    expect(writes).toEqual(['edit']);
  } finally {
    chmodSync(reviews, 0o700);
  }
  await submit.click();
  await expect(card(page, thread.id)).toContainText(body);
  expect(writes).toEqual(['edit', 'edit']);
});

test('a fresh login for the same reviewer cannot inherit a protected draft or previous destinations', async ({ page, context, workspace }) => {
  const { plan, design, thread, start, read } = workspace;
  const reviewer = { ...user('Sam', 'commenter'), documents: [plan.id, design.id] };
  const url = await start([reviewer]);
  // Keep a second login form open before the first cookie exists.
  const other = await context.newPage();
  await other.goto(url);
  await expect(tokenField(other)).toBeVisible();
  await page.goto(url);
  await signIn(page, reviewer);
  await row(page, design).click();
  await active(page, design);
  const note = card(page, thread.id);
  await button(note, 'Bookmark thread').click();
  await button(note, 'Reply').click();
  const body = 'Private until reviewed';
  await page.locator('#message').fill(body);
  await panel(page, 'list');
  await row(page, plan).click();
  await active(page, plan);
  await expect(page.locator('#drafts')).toBeHidden();
  const detached = 'Private detached reply';
  await button(card(page, thread.id), 'Reply').click();
  await page.locator('#message').fill(detached);
  renameSync(plan.file, `${plan.file}.away`);
  const copy = page.getByRole('textbox', { name: 'Draft text', exact: true });
  await expect(copy).toHaveValue(detached, live);
  renameSync(`${plan.file}.away`, plan.file);
  await page.locator('#workspace-bookmarks').click();
  await row(page, design).click();
  await active(page, design);
  await expect(page.locator('#drafts')).toContainText(body);
  await button(page, 'Restore draft').click();
  await expect(page.locator('#message')).toHaveValue(body);
  await signIn(other, reviewer);
  await expectReviewCleared(page);
  await expect(page.locator('#drafts')).toBeEmpty();
  await expect(page.locator('#workspace-drafts')).toBeEmpty();
  expect(await stored(page)).not.toContain(detached);
  await page.reload();
  await expect(page.locator('#account')).toContainText(reviewer.name);
  await expect(row(page, plan)).toBeVisible();
  await expect(copy).toHaveCount(0);
  for (const tab of ['bookmarks', 'recent']) {
    await page.locator(`#workspace-${tab}`).click();
    await expect(page.locator('#workspace-note')).toHaveText('No results');
  }
  await page.locator('#workspace-list').click();
  await row(page, design).click();
  await active(page, design);
  await expect(page.locator('#drafts')).toBeHidden();
  await expect(page.locator('#message')).toHaveValue('');
  expect(await stored(page)).not.toContain(body);
  expect(read(design).messages).toEqual(thread.messages);
});

test('remove a missing review without logging out; revoke an idle search and a composing tab together', async ({ page, context, session, workspace }) => {
  const { plan, design, thread, start, read } = workspace;
  const reviewer = { ...user('Sam', 'commenter'), documents: [plan.id, design.id] };
  const url = await start([reviewer]);
  await page.goto(url);
  await signIn(page, reviewer);
  await row(page, plan).click();
  await active(page, plan);
  await panel(page, 'list');
  await row(page, design).click();
  await active(page, design);
  await button(card(page, thread.id), 'Bookmark thread').click();
  await panel(page, 'recent');
  await expect(rows(page)).toHaveCount(2);
  renameSync(design.file, `${design.file}.away`);
  await expect(rows(page)).toHaveCount(1, live);
  await expect(row(page, plan)).toBeVisible();
  await expect(page.locator('#workspace-results')).not.toContainText(design.path);
  await row(page, plan).click();
  await active(page, plan);
  await button(card(page, thread.id), 'Reply').click();
  await page.locator('#message').fill('Not yet submitted');
  const other = await context.newPage();
  await other.goto(url);
  await other.locator('#workspace-search').click();
  await other.locator('#workspace-query').fill('double-check');
  await other.locator('#workspace-submit').click();
  await expect(row(other, plan)).toHaveAttribute('data-thread-id', thread.id);
  await expect(rows(other)).toHaveCount(1);
  const inspect = targetDetails(row(other, plan));
  await inspect.locator('summary').press('Enter');
  await expect(inspect.locator('dl')).toBeVisible();
  await expect(inspect).toContainText(thread.id);
  rmSync(session.access);
  for (const tab of [other, page]) {
    await expectSignedOut(tab);
    await expect(tab.locator('#workspace-results')).toBeEmpty();
    await expect(tab.locator('#workspace-query')).toHaveValue('');
    await expect(tab.locator('body')).not.toContainText(/double-check|Not yet submitted|notes\.md/);
    const personal = await stored(tab);
    for (const value of [reviewer.token, 'Not yet submitted', plan.id, design.id, thread.id]) expect(personal.includes(value)).toBe(false);
  }
  expect(read(plan).messages).toEqual(thread.messages);
});
