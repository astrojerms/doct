const { expect } = require('@playwright/test');
const { execFileSync } = require('node:child_process');
const { createHash, randomBytes } = require('node:crypto');
const { mkdirSync, readFileSync, writeFileSync } = require('node:fs');
const { join } = require('node:path');
const { test, gotoReview, openLive, painted } = require('./open');
const { test: presentTest, join: joinReview, inspect, items, submit, queueReply } = require('./present');
const { test: shared, user, signIn, expectSignedOut, agentClient } = require('./sharing');
const { button, card, confirm, useTool } = require('./discussion');

const example = join(__dirname, '..', 'docs', 'examples');
const asset = 'img/queue.svg';
const panel = readFileSync(join(example, asset));
const quarter = { x: 5000, y: 0, width: 5000, height: 5000 };
const live = { timeout: 10000 };

function illustrate(dir) {
  mkdirSync(join(dir, 'img'));
  writeFileSync(join(dir, asset), panel);
}

async function choose(page, kind, name) {
  await button(page, 'Artifacts').press('Enter');
  const query = page.locator('#artifact-query');
  await expect(query).toBeFocused();
  await query.fill(name);
  await query.press('ArrowDown');
  await expect(page.locator(`#artifact-list button[data-kind="${kind}"]`).filter({ hasText: name })).toBeFocused();
  await page.keyboard.press('Enter');
}

async function fillRegion(page, rect) {
  const form = page.locator('#region-form');
  for (const [key, value] of Object.entries(rect)) await form.locator(`[name=${key}]`).fill(String(value));
}

async function selectRegion(page, rect) {
  await choose(page, 'region', 'region');
  await fillRegion(page, rect);
  await button(page, 'Use region').press('Enter');
}

async function post(page, body, identity) {
  await expect(page.locator('#composer .target-label')).toContainText(identity);
  await page.locator('#message').fill(body);
  const submit = button(page, 'Post comment');
  await expect(submit).toBeEnabled();
  const response = page.waitForResponse('**/api/threads');
  await submit.press('Enter');
  const result = await response;
  expect(result.ok()).toBe(true);
  const { thread } = await result.json();
  await expect(card(page, thread.id)).toContainText(body);
  return thread;
}

async function follow(page, thread, mark) {
  const note = card(page, thread.id);
  await note.getByRole('link').first().press('Enter');
  await expect(note).toHaveAttribute('aria-current', 'true');
  await expect(mark).toHaveClass(/\bartifact-active\b/);
  await expect(mark).toBeInViewport();
  expect(await painted(page, 'active')).toEqual([]);
}

// Open a new stdio client against the browser's files. No browser snapshot,
// cookies or rendered coordinates go into either tool call.
function answer(binary, file, workDir, id, revision, body) {
  const requests = [
    { id: 1, method: 'initialize', params: { protocolVersion: '2025-06-18', capabilities: {},
      clientInfo: { name: 'reviewer', version: '1' } } },
    { method: 'notifications/initialized' },
    { id: 2, method: 'tools/call', params: { name: 'threads', arguments: {} } },
    { id: 3, method: 'tools/call', params: { name: 'reply', arguments: { id, revision, body } } },
  ];
  const input = requests.map(item => JSON.stringify({ jsonrpc: '2.0', ...item }) + '\n').join('');
  const raw = execFileSync(binary, ['mcp', file, '--asset', asset, '--as', 'ada', '--role', 'commenter'], {
    env: { ...process.env, HOME: workDir, XDG_CONFIG_HOME: workDir, DOCT_TOKEN: undefined, DOCT_ORIGIN: undefined },
    input, encoding: 'utf8', timeout: 10000,
  });
  const replies = raw.trim().split('\n').map(line => JSON.parse(line));
  expect(replies).toMatchObject([{ id: 1 }, { id: 2 }, { id: 3 }]);
  const [view, receipt] = replies.slice(1).map(({ result }) => {
    expect(result.isError).not.toBe(true);
    return JSON.parse(result.content[0].text);
  });
  expect(receipt.thread.id).toBe(id);
  expect(receipt.thread.messages.at(-1)).toMatchObject({ author: 'ada', body });
  return view;
}

test('follow the same check, arrow, participant and panel across clients and a redraw', { tag: '@journey' },
  async ({ page, context, binary, workDir, session }) => {
    const { file, cli, start } = session;
    const source = readFileSync(join(example, 'queue.md'), 'utf8');
    writeFileSync(file, source);
    illustrate(workDir);
    const url = await start(undefined, file, [asset]);
    await openLive(page, url);
    await page.locator('#author').fill('Sam');
    const chart = page.locator('svg.diagram').filter({ has: page.locator('[data-node]') }).first();
    const checks = chart.locator('[data-node]').filter({ hasText: 'Check' });
    await expect(checks).toHaveCount(2);
    const question = 'Why this worker?';
    await checks.nth(1).click();
    const node = await post(page, question, /\bB\b/);
    expect(node.target).toMatchObject({ kind: 'node', artifact: { kind: 'flowchart' } });
    expect(node.anchor.quote).toContain('B[Check]');
    if (process.platform === 'linux') {
      const reply = 'This is the replica.';
      execFileSync('python3', ['-I', '-B', join(__dirname, '..', 'e2e', 'artifact_tui.py'),
        binary, workDir, 'answer', url, node.id, question, reply], {
        env: { ...process.env, DOCT_TOKEN: undefined, DOCT_ORIGIN: undefined }, timeout: 20000,
      });
      await expect(card(page, node.id)).toContainText(reply, live);
    }

    // Click the painted arrowhead, not a source label or a synthesized event.
    const arrowhead = chart.locator('[data-edge]').first().locator('polygon');
    await arrowhead.scrollIntoViewIfNeeded();
    const tip = await arrowhead.boundingBox();
    await page.mouse.click(tip.x + tip.width / 2, tip.y + tip.height / 2);
    const edge = await post(page, 'When does this check run?', /compare/);
    expect(edge.target).toMatchObject({ kind: 'edge', artifact: node.target.artifact });
    expect(edge.anchor.quote).toContain('A[Check] --> B[Check]');
    await choose(page, 'participant', 'participant W');
    const worker = await post(page, 'Who holds the token?', /\bW\b/);
    expect(worker.target.kind).toBe('participant');
    expect(worker.anchor.quote).toContain('participant W as Worker');
    await choose(page, 'artifact', 'whole flowchart');
    const whole = await post(page, 'Is this atomic?', /verify/);
    expect(whole.target).toEqual({ kind: 'artifact', artifact: node.target.artifact });
    await choose(page, 'region', 'region');
    await fillRegion(page, { x: quarter.x, y: quarter.y });
    cli('reply', url, worker.id, '--author', 'Pat', '--body', 'The active worker.');
    await expect(card(page, worker.id)).toContainText('The active worker.', live);
    await expect(page.locator('#region-form [name=y]')).toBeFocused();
    await expect(page.locator('#region-form [name=x]')).toHaveValue('5000');
    await expect(page.locator('#region-form [name=y]')).toHaveValue('0');
    await fillRegion(page, { width: quarter.width, height: quarter.height });
    await button(page, 'Use region').press('Enter');
    const corner = await post(page, 'Which attempt?', /5000/);
    expect(corner.target).toMatchObject({ kind: 'region', rect: quarter });
    expect(readFileSync(file, 'utf8')).toBe(source);

    const reader = await context.newPage();
    await openLive(reader, `${url}/#thread-${edge.id}`);
    const flow = reader.locator('figure.document-diagram').first();
    const connection = flow.locator('[data-edge]').first();
    await expect(connection).toHaveClass(/artifact-active/);
    const line = connection.locator('polyline:not(.artifact-hit)').first();
    const before = await line.getAttribute('points');
    await follow(reader, worker, reader.locator('[data-participant]').filter({ hasText: 'Worker' }).first());
    await follow(reader, whole, flow);
    const overlay = reader.locator('#document .region-mark');
    await follow(reader, corner, overlay);
    await checkOverlay(reader.locator('#document img'), overlay, quarter);
    const moved = `# Café operations\n\n${source}`.replace('flowchart LR', 'flowchart TD')
      .replace('    %% edge: compare\n    A[Check] --> B[Check]',
        '    B[Validate token]\n    A[Check]\n    %% edge: compare\n    A --> B');
    writeFileSync(file, moved);
    const renamed = flow.locator('[data-node]').filter({ hasText: 'Validate token' });
    await expect(renamed).toBeVisible(live);
    await follow(reader, node, renamed);
    await follow(reader, edge, connection);
    expect(await line.getAttribute('points')).not.toBe(before);
    await button(flow, 'Zoom in').press('Enter');
    await expect(flow.getByRole('button', { name: /Reset zoom/ })).toHaveText('125%');
    await expect(connection).toHaveClass(/artifact-active/);
    const { revision, threads } = cli('threads', url);
    expect(revision).not.toBe(node.anchor.revision);
    const reply = 'Only after the expiry check.';
    const observed = answer(binary, file, workDir, edge.id, revision, reply);
    expect(observed.revision).toBe(revision);
    for (const original of [node, edge, worker, whole, corner]) {
      const { id, target, anchor } = original;
      const current = threads.find(t => t.id === id);
      expect(current).toMatchObject({ target, anchor, location: { state: 'attached' } });
      expect(observed.threads.find(t => t.id === id)).toMatchObject({ target, anchor, location: current.location });
      const { start, end } = current.location;
      if (id === node.id) expect(Buffer.from(moved).subarray(start, end).toString()).toBe('B[Validate token]');
      if (id === edge.id) expect(Buffer.from(moved).subarray(start, end).toString()).toBe('A --> B');
    }
    await expect(card(page, edge.id)).toContainText(reply, live);
    await expect(card(reader, edge.id)).toContainText(reply, live);
    await expect(card(page, node.id)).not.toContainText(reply);
    const note = card(reader, node.id);
    await expect(note.locator('blockquote[aria-label="Original source"]')).toContainText('B[Check]');
    await note.locator('.target-context summary').click();
    for (const text of ['B[Validate token]', node.anchor.revision, revision]) {
      await expect(note.locator('.target-context')).toContainText(text);
    }

    // A duplicate declaration draws only one box. It must not inherit the mark.
    writeFileSync(file, moved.replace('B[Validate token]', 'B[Validate token]\n    B[Validate token]'));
    await expect(note.locator('.placement')).toContainText(/ambiguous/i, live);
    await note.getByRole('link').first().click();
    await expect(renamed).toBeVisible();
    await expect(flow.locator('[data-node].artifact-mark, [data-node].artifact-active')).toHaveCount(0);
    await expect(note.locator('.reattach')).toBeHidden();
    await expect(connection).toHaveClass(/artifact-mark/);
    const missing = moved.replace('B[Validate token]', 'C[Check]').replace('    %% edge: compare\n    A --> B',
      '    A --> C').replace('B --> Q', 'C --> Q');
    writeFileSync(file, missing);
    for (const original of [node, edge]) {
      await expect(card(reader, original.id).locator('.placement')).toContainText(/detached/i, live);
      const current = cli('thread', url, original.id).thread;
      expect(current).toMatchObject({ anchor: original.anchor, target: original.target, location: { state: 'detached' } });
      expect(current.location).not.toHaveProperty('start');
    }
    await expect(flow.locator('g.artifact-mark')).toHaveCount(0);
    cli('reply', url, node.id, '--author', 'Pat', '--body', 'Replaced by a new step.');
    await expect(note).toContainText('Replaced by a new step.', live);
    expect(readFileSync(file, 'utf8')).toBe(missing);
    writeFileSync(file, moved);
    await expect(note.locator('.placement')).toContainText(/attached/i, live);
    await follow(reader, node, renamed);
    await confirm(reader, note, 'Remove highlight');
    await expect(renamed).not.toHaveClass(/artifact-mark|artifact-active/);
    await expect(connection).toHaveClass(/artifact-mark/);
  });

async function checkEdgeDetails(root, details, edge) {
  await expect(root).not.toContainText(/sha256:/, { useInnerText: true });
  const summary = root.locator(`${details} summary`);
  await summary.press('Enter');
  await expect(root.locator(details)).toContainText(edge.key, { useInnerText: true });
  await summary.press('Enter');
}

presentTest('a private reply follows a renamed diagram node without presenting original source as current',
  async ({ page, presentation }) => {
    const { present, cli } = presentation;
    const source = ['~~~mermaid', 'flowchart LR', '%% id: jobs', 'B[Run]', '~~~'].join('\n');
    const ready = await present(source);
    const { path: file } = ready;
    const node = cli('artifacts', file).artifacts[0].elements.find(item => item.kind === 'node');
    const { thread } = cli('comment', file, '--target', JSON.stringify(node.target), '--author', 'Ada', '--body', 'Ready?',
      '--expected-document-id', ready.document_id, '--revision', ready.revision);
    await joinReview(page, ready);
    await button(card(page, thread.id), 'Reply').press('Enter');
    const composer = page.locator('#composer');
    await page.locator('#message').fill('What was renamed?');
    const moved = `# Café\n\n${source.replace('B[Run]', 'B[Wrapped up]')}`;
    writeFileSync(file, moved);
    const visible = { useInnerText: true };
    async function checkTarget(root) {
      await expect(root).toContainText('Current source: B[Wrapped up]', visible);
      await expect(root).toContainText('Original source: B[Run]', visible);
      await expect(root).toContainText('Line 6, column 1', visible);
      await expect(root).not.toContainText(/UTF-8 bytes|sha256:/, visible);
      await root.locator('summary').press('Enter');
      const { location, anchor } = cli('thread', file, thread.id).thread;
      await expect(root).toContainText(`UTF-8 bytes ${location.start}–${location.end}`, visible);
      await expect(root).toContainText(`UTF-8 bytes ${anchor.start}–${anchor.start + Buffer.byteLength(anchor.quote)}`, visible);
      await expect(root).toContainText(anchor.revision, visible);
      await root.locator('summary').press('Enter');
    }
    await checkTarget(composer);
    await expect(button(composer, 'Queue reply')).toBeDisabled();
    await button(composer, 'Inspect thread').press('Enter');
    await button(composer, 'Use current thread').press('Enter');
    await button(composer, 'Queue reply').press('Enter');
    await inspect(page);
    const row = items(page);
    await checkTarget(row);
    await expect(button(page, 'Send review')).toBeEnabled();
    writeFileSync(file, moved.replace('B[Wrapped up]', 'C[Wrapped up]'));
    await expect(row).toContainText(/Stale.*Unplaced/, visible);
    await expect(row).toContainText('Original source: B[Run]', visible);
    await expect(row).not.toContainText(/Line 6|Wrapped up/);
    await expect(button(row, 'Inspect thread')).toBeDisabled();
    writeFileSync(file, moved);
    await checkTarget(row);
    await expect(button(page, 'Send review')).toBeDisabled();
    await button(row, 'Inspect thread').press('Enter');
    await button(row, 'Use current thread').press('Enter');
    await submit(page);
    expect(cli('feedback', ready.review_id).events[0].replies).toMatchObject([{ thread_id: thread.id }]);
  });

presentTest('identify implicit connections sharing a statement without exposing generated keys', async ({ page, presentation }) => {
  const literal = `@sha256:${'a'.repeat(64)}`;
  const chain = 'A[Run] -->|yes| B[Run] --> A -->|no| B';
  const source = ['~~~mermaid', 'flowchart LR', chain, '%% edge: sha256', 'B --> sha256[Run]',
    `sha256 -->|"${literal}"| C`, '~~~'].join('\n');
  const ready = await presentation.present(source);
  const [chart] = presentation.cli('artifacts', ready.url).artifacts;
  await joinReview(page, ready);

  const edges = ['yes', 'no'].map(label => chart.elements.find(item => item.description === `A --> B: ${label}`));
  for (const edge of edges) {
    await choose(page, 'edge', edge.description);
    await checkEdgeDetails(page.locator('#composer'), '.selection-details', edge);
    await expect(page.locator('#composer-target')).toContainText(edge.description);
    await page.locator('#message').fill('Why this route?');
    await button(page, 'Queue comment').press('Enter');
  }
  await inspect(page);
  for (const [i, edge] of edges.entries()) {
    const row = items(page).nth(i);
    await expect(row.locator('.review-target')).toContainText(edge.description);
    await checkEdgeDetails(row, '.selection-details', edge);
  }
  const { thread_ids: ids } = await submit(page);
  for (const [i, edge] of edges.entries()) {
    const note = card(page, ids[i]);
    await expect(note.locator('.target-label')).toContainText(edge.description);
    await checkEdgeDetails(note, '.target-context', edge);
    const { thread } = presentation.cli('thread', ready.path, ids[i]);
    expect(thread.target).toEqual(edge.target);
  }

  // A name, node ID and even a literal digest in an authored label are not generated keys.
  for (const [kind, query, label] of [['edge', 'edge id:sha256', 'sha256'], ['node', 'node sha256', 'sha256'],
    ['edge', literal, literal]]) {
    await choose(page, kind, query);
    await expect(page.locator('#composer-target')).toContainText(label);
    await button(page.locator('#composer'), 'Cancel').press('Enter');
  }
  await queueReply(page, ids[1], 'Check this branch.');
  await inspect(page);
  const row = items(page).first();
  await expect(row.locator('.review-target')).toContainText(edges[1].description);
  await checkEdgeDetails(row, '.selection-details', edges[1]);
  writeFileSync(ready.path, source.replace(chain, 'A --> B'));
  await expect(row.locator('.review-target')).toContainText(/Stale.*Unplaced/, live);
  const note = card(page, ids[1]);
  await expect(note.locator('.placement')).toContainText(/detached/i);
  for (const root of [row, note]) {
    await expect(root).toContainText(/edge A.*B/, { useInnerText: true });
    await expect(root).not.toContainText(/sha256:/, { useInnerText: true });
    await expect(root.locator('blockquote')).toContainText(chain);
  }
  await checkEdgeDetails(row, '.selection-details', edges[1]);
});

test('search reveals the image digest only on a deliberate match in Target details', async ({ page, session, workDir }) => {
  const { file, cli, start } = session;
  writeFileSync(file, `Review the panel.\n\n![Panel](${asset})`);
  illustrate(workDir);
  const url = await start(undefined, file, [asset]);
  await openLive(page, url);
  await page.locator('#author').fill('Jo');
  await selectRegion(page, quarter);
  const thread = await post(page, 'Check this corner', /queue\.svg/);
  const digest = createHash('sha256').update(panel).digest('hex');
  const note = card(page, thread.id);
  const details = note.locator('.target-context');
  const result = page.locator(`#results button[data-thread-id="${thread.id}"]`);
  const query = page.locator('#query');
  await note.getByRole('link').first().press('Enter');
  await page.reload();
  await expect(note).toHaveAttribute('aria-current', 'true');
  await expect(details).toHaveJSProperty('open', false);

  // Message, quote, compact label and filter-only hits need no technical evidence.
  for (const text of ['corner', 'queue.svg', 'x=5000', '']) {
    await button(page, 'Search').press('Enter');
    await page.locator('#filter-author').fill('Jo');
    await query.fill(text);
    await result.press('Enter');
    await expect(details).toHaveJSProperty('open', false);
  }
  await button(page, 'Search').press('Enter');
  await query.fill(digest.toUpperCase());
  await expect(result).toContainText(digest);
  await result.focus();
  cli('reply', file, thread.id, '--body', 'Another view');
  await expect(note).toContainText('Another view');
  await expect(result).toBeFocused();
  await page.keyboard.press('Escape');
  await expect(details).toHaveJSProperty('open', false);

  await button(page, 'Search').press('Enter');
  await result.press('Enter');
  await expect(note).toBeFocused();
  await expect(details.getByText(digest)).toBeInViewport();
  await expect(note.locator('details[open]')).toHaveCount(1);
  await details.locator('summary').press('Enter');
  cli('reply', file, thread.id, '--body', 'Refresh without reopening');
  await expect(note).toContainText('Refresh without reopening');
  await expect(details).toHaveJSProperty('open', false);
});

test('a search step reveals the exact implicit edge key on a narrow screen', async ({ page, session }) => {
  const { file, cli } = session;
  await session.open('Review these routes.\n\n~~~mermaid\nflowchart LR\nA -->|yes| B --> C\n~~~');
  await page.locator('#author').fill('Jo');
  const edge = cli('artifacts', file).artifacts[0].elements.find(item => item.kind === 'edge');
  await choose(page, 'edge', edge.description);
  const thread = await post(page, 'Which connection?', edge.description);
  const note = card(page, thread.id);
  await page.setViewportSize({ width: 360, height: 480 });
  // Tools can already be visible before the media query moves Search into it.
  await expect(page.locator('#review-tools:has(#search) > summary')).toBeVisible();
  await useTool(page, 'Search');
  await page.locator('#query').fill(edge.key);
  await expect(page.locator('#results button')).toHaveAttribute('data-thread-id', thread.id);
  await page.keyboard.press('Escape');
  await page.keyboard.press(']');
  await expect(note).toBeFocused();
  await expect(note.locator('.target-context').getByText(edge.key)).toBeInViewport();
  await expect(note.locator('details[open]')).toHaveCount(1);
});

test('compare a new edge discussion and its message by connection, with exact keys on demand', async ({ page, session }) => {
  writeFileSync(session.file, '~~~mermaid\nflowchart LR\nA --> B\n~~~');
  session.cli('init', session.file);
  await openLive(page, await session.start());
  await page.locator('#author').fill('Jo');
  await page.locator('#round > summary').press('Enter');
  await button(page, 'Mark reviewed').press('Enter');
  await expect(page.locator('#round-baseline')).toContainText('available');
  const edge = session.cli('artifacts', session.file).artifacts[0].elements.find(item => item.kind === 'edge');
  await choose(page, 'edge', edge.description);
  const thread = await post(page, 'Why this route?', edge.description);
  for (const target of [`thread-${thread.id}`, `message-${thread.messages[0].id}`]) {
    const record = page.locator(`#round-records button[data-target="${target}"]`);
    await expect(record).toContainText(`edge ${edge.description}`);
    await checkEdgeDetails(record.locator('..'), 'details', edge);
  }
});

async function checkOverlay(image, overlay, rect) {
  await expect(overlay).toBeInViewport();
  // Compare the projected corners to the actual image after scrolling/reflow.
  await expect.poll(async () => {
    const box = await image.boundingBox();
    const mark = await overlay.boundingBox();
    return Math.max(Math.abs(mark.x - box.x - box.width * rect.x / 10000),
      Math.abs(mark.y - box.y - box.height * rect.y / 10000),
      Math.abs(mark.width - box.width * rect.width / 10000),
      Math.abs(mark.height - box.height * rect.height / 10000));
  }).toBeLessThan(2);
}

test('drag, resize and revisit a verified panel without following replacement pixels', { tag: '@journey' },
  async ({ page, session, workDir }) => {
    const { file, cli, start, stop } = session;
    const source = `Check the panel.\n\n![Panel](${asset})\n\n${'Details below.\n\n'.repeat(30)}`;
    writeFileSync(file, source);
    illustrate(workDir);
    const url = await start(undefined, file, [asset]);
    await openLive(page, url);
    await page.locator('#author').fill('Sam');
    const image = page.locator('#document img');
    await expect(image).toBeInViewport({ ratio: 1 });
    const box = await image.boundingBox();
    const fields = page.locator('#region-form');
    // Stay just inside the top and right edges, even with fractional CSS pixels.
    await page.mouse.move(box.x + box.width / 2, box.y + 2);
    await page.mouse.down();
    await page.mouse.move(box.x + box.width - 2, box.y + box.height / 2, { steps: 6 });
    await page.mouse.up();
    await expect(fields).toBeVisible();
    const rect = {};
    for (const key of Object.keys(quarter)) {
      rect[key] = Number(await fields.locator(`[name=${key}]`).inputValue());
      const extent = ['x', 'width'].includes(key) ? box.width : box.height;
      expect(Math.abs(rect[key] - quarter[key]) * extent / 10000).toBeLessThan(4);
    }
    const width = fields.locator('[name=width]');
    await width.fill('10000');
    await width.press('Enter');
    await expect(fields.getByRole('alert')).toContainText(/inside/i);
    await expect(page.locator('#composer')).toBeHidden();
    await width.fill(String(rect.width));
    await button(fields, 'Use region').click();
    const region = await post(page, 'Is this the attempt number?', /queue\.svg/);
    expect(region.target).toMatchObject({ kind: 'region', image: { path: asset,
      sha256: createHash('sha256').update(panel).digest('hex') }, rect });
    const mark = page.locator('#document .region-mark');
    await follow(page, region, mark);
    await checkOverlay(image, mark, rect);
    await choose(page, 'artifact', 'whole image');
    const whole = await post(page, 'How old is this panel?', /image/i);
    expect(whole.target).toEqual({ kind: 'artifact', artifact: region.target.artifact });
    await follow(page, whole, page.locator('.document-image'));
    await image.click({ position: { x: box.width * 0.75, y: box.height * 0.25 } });
    const overlap = page.getByRole('dialog', { name: 'Overlapping discussions' });
    await expect(overlap.locator('button[data-kind=artifact]')).toContainText(whole.id);
    await overlap.locator('button[data-kind=region]').press('Enter');
    await expect(card(page, region.id)).toHaveAttribute('aria-current', 'true');
    await expect(mark).toHaveClass(/artifact-active/);
    await page.setViewportSize({ width: 360, height: 720 });
    await button(page, 'Document').click();
    await expect.poll(async () => (await image.boundingBox()).width).toBeLessThan(box.width);
    await checkOverlay(image, mark, rect);
    expect(await page.locator('html').evaluate(el => el.scrollWidth)).toBeLessThanOrEqual(360);
    await page.getByRole('button', { name: /^Threads\b/ }).click();
    const note = card(page, region.id);
    await button(note, 'Reply').click();
    await page.locator('#message').fill('Yes, attempt two.');
    await button(page, 'Post reply').click();
    await expect(note).toContainText('Yes, attempt two.');
    await button(page, 'Document').click();
    await checkOverlay(image, mark, rect);

    writeFileSync(join(workDir, asset), panel.toString().replace('Attempt 2', 'Attempt 3'));
    expect(cli('thread', url, region.id).thread.location.state).toBe('attached');
    await page.goto('about:blank');
    await stop();
    await page.setViewportSize({ width: 1280, height: 800 });
    const fresh = await start(undefined, file, [asset]);
    await openLive(page, `${fresh}/#thread-${region.id}`);
    await expect(note.locator('.placement')).toContainText(/changed|mismatch/i);
    await expect(note).toContainText('Yes, attempt two.');
    await expect(mark).toHaveCount(0);
    await expect(card(page, whole.id).locator('.placement')).toContainText(/attached/i);
    expect(cli('thread', fresh, region.id).thread).toMatchObject({ target: region.target, location: { state: 'detached' } });
    expect(readFileSync(file, 'utf8')).toBe(source);
  });

test('distinguish a table from its header image at the same source byte', { tag: '@journey' },
  async ({ page, session, workDir }) => {
    const { file, start } = session;
    writeFileSync(file, `![Panel](${asset}) | Cost\n--- | ---\nBasic | 15\n`);
    illustrate(workDir);
    await openLive(page, await start(undefined, file, [asset]));
    await page.locator('#author').fill('Sam');
    await choose(page, 'artifact', 'whole image');
    const picture = await post(page, 'Does the panel show totals?', /image/i);
    await choose(page, 'artifact', 'whole table');
    const prices = await post(page, 'Are these prices monthly?', /table/i);
    expect(picture.anchor.start).toBe(prices.anchor.start);
    const table = page.locator('#document .table-view');
    const image = table.locator('.document-image');
    await follow(page, picture, image);
    await expect(table).not.toHaveClass(/artifact-active/);
    await follow(page, prices, table);
    await expect(image).not.toHaveClass(/artifact-active/);
  });

test('recover only the chosen rectangle, then require fresh selection on changed source', { tag: '@journey' },
  async ({ page, session, workDir }) => {
    const { file, cli, start } = session;
    const source = `Review this.\n\n![Panel](${asset})`;
    writeFileSync(file, source);
    illustrate(workDir);
    cli('init', file);
    const url = await start(undefined, file, [asset]);
    await openLive(page, url);
    await page.locator('#author').fill('Sam');
    await button(page, 'Save name').click();
    const drafts = page.getByRole('region', { name: 'Saved drafts' });
    const message = page.locator('#message');
    for (const [rect, body] of [[quarter, 'Check right'], [{ ...quarter, x: 0 }, 'Check left']]) {
      await selectRegion(page, rect);
      await message.fill(body);
      await page.reload();
      await expect(drafts).toContainText(body);
    }
    await expect(button(drafts, 'Restore draft')).toHaveCount(2);
    expect(cli('threads', url).threads).toEqual([]);
    await button(drafts.locator('div').filter({ hasText: 'Check right' }), 'Restore draft').press('Enter');
    await expect(message).toHaveValue('Check right');
    await button(page, 'Post comment').press('Enter');
    await expect(page.locator('#cards')).toContainText('Check right');
    const [posted] = cli('threads', url).threads;
    expect(posted.target.rect).toEqual(quarter);
    await expect(drafts).not.toContainText('Check right');
    await button(drafts, 'Restore draft').press('Enter');
    await expect(message).toHaveValue('Check left');
    writeFileSync(file, `# New section\n\n${source}`);
    await expect(page.locator('#warning')).toContainText(/changed|stale/i, live);
    await expect(button(page, 'Post comment')).toBeDisabled();
    await expect(message).toHaveValue('Check left');
    await selectRegion(page, { ...quarter, x: 0, y: 5000 });
    await expect(message).toHaveValue('Check left');
    await button(page, 'Post comment').press('Enter');
    await expect(page.locator('#cards')).toContainText('Check left');
    const current = cli('threads', url);
    expect(current.threads).toMatchObject([{ id: posted.id, target: posted.target },
      { target: { rect: { ...quarter, x: 0, y: 5000 } }, anchor: { revision: current.revision } }]);
  });

test('keep hostile table and code evidence inert and distinct from text marks', { tag: '@journey' },
  async ({ page, session }) => {
    const hostile = '<img src="https://outside.invalid/probe" onerror="alert(1)">';
    const source = ['Café plan.', '', '<!-- id: snippet -->', '~~~html', hostile, '~~~', '',
      '<!-- id: prices -->', '| Item | Price |', '| --- | --- |', '| Try **Repeat** now | `</button><script>alert(1)</script>` |', '',
      '<button data-artifact-start="0">Fake target</button>', ''].join('\r\n');
    const unexpected = [];
    page.on('request', req => {
      if (new URL(req.url()).hostname === 'outside.invalid') unexpected.push(req.url());
    });
    page.on('dialog', dialog => { unexpected.push(dialog.message()); return dialog.dismiss(); });
    const url = await session.open(source);
    await page.locator('#author').fill('Sam');
    await choose(page, 'artifact', 'snippet');
    const code = await post(page, 'Is this escaped?', /snippet/);
    await choose(page, 'artifact', 'prices');
    const table = await post(page, 'Who sets the price?', /prices/);
    expect(code.target.artifact.kind).toBe('code');
    expect(table.target.artifact.kind).toBe('table');
    expect(code.anchor.quote).toContain(hostile);
    expect(table.anchor.quote).toContain('</button><script>');
    // Word selection can land outside the emphasis and include both ** delimiters.
    await page.locator('#document td strong span[data-start]').evaluate(span => {
      const range = new Range();
      range.selectNodeContents(span.firstChild);
      const selection = getSelection();
      selection.removeAllRanges();
      selection.addRange(range);
    });
    await button(page, 'Comment').click();
    await page.locator('#message').fill('Text only');
    await button(page, 'Post comment').click();
    await expect(page.locator('#cards')).toContainText('Text only');
    const threads = session.cli('threads', url).threads;
    const text = threads.find(t => t.messages[0].body === 'Text only');
    expect(text).toMatchObject({ original_quote: 'Repeat', anchor: { quote: 'Repeat', start: Buffer.from(source).indexOf('Repeat') } });
    expect(text).not.toHaveProperty('target');
    const moved = `Before.\r\n\r\n${source}`;
    writeFileSync(session.file, moved);
    await expect(page.locator('#document')).toContainText('Before.', live);
    await follow(page, table, page.locator('.table-view'));
    await follow(page, code, page.locator('#document pre'));
    expect(await painted(page)).toEqual(['Repeat']);
    await expect(page.locator('#document, #cards, #artifact-list').locator('script,img,[onerror]')).toHaveCount(0);
    await expect(button(page, 'Fake target')).toHaveCount(0);
    expect(unexpected).toEqual([]);
  });

shared('scope artifact comments, agent answers and unverified inbox regions to one protected document', { tag: '@journey' },
  async ({ page, session, workDir, tools }) => {
    const { cli, run, start } = session;
    const root = join(workDir, 'workspace');
    mkdirSync(root);
    illustrate(root);
    const source = `Review the flow.\n\n~~~mermaid\nflowchart LR\nA[Run] --> B[Run]\n~~~\n\n![Panel](${asset})`;
    const documents = ['plan.md', 'other.md'].map(path => {
      const file = join(root, path);
      writeFileSync(file, source);
      return { path, document_id: cli('init', file).document_id };
    });
    const [{ document_id: id }, other] = documents;
    const file = join(root, documents[0].path);
    const { artifacts, revision } = cli('artifacts', file, '--asset', asset);
    const { target, image } = artifacts.find(entry => entry.kind === 'image');
    const region = { ...target, kind: 'region', image, rect: quarter };
    const { thread } = cli('comment', file, '--target', JSON.stringify(region), '--asset', asset,
      '--expected-document-id', id, '--revision', revision, '--body', 'Is this current?', '--author', 'Jo');
    cli('assign', file, thread.id, '--to', 'Sam');
    writeFileSync(join(root, 'doct.workspace.json'), JSON.stringify({ version: 1, storage: 'project', documents }));
    for (const doc of documents) run('workspace', root, 'migrate', doc.document_id, '--to', 'project');
    const reviewer = { ...user('Sam', 'commenter'), documents: [id, other.document_id] };
    const reader = { ...user('Pat', 'reader'), documents: [id] };
    const agent = { name: 'Scout', token: randomBytes(32).toString('hex'), grants: [{ document_id: id, role: 'commenter' }] };
    const url = await start([reviewer, reader], [agent], root);
    await gotoReview(page, url);
    await signIn(page, reviewer);
    await page.locator('#workspace-inbox').click();
    const row = page.locator(`#workspace-results [data-document-id="${id}"]`);
    await expect(row).toHaveAttribute('data-thread-id', thread.id);
    await row.press('Enter');
    const note = card(page, thread.id);
    await expect(note.locator('.placement')).toContainText(/unverified/i);
    await expect(note.locator('.target-label')).toContainText('5000');
    await expect(page.locator('#document img, #document .region-mark')).toHaveCount(0);
    await button(note, 'Reply').click();
    await page.locator('#message').fill('Please share the original.');
    await button(page, 'Post reply').click();
    await expect(note).toContainText('Please share the original.');
    const nodes = page.locator('#document [data-node]');
    await nodes.nth(1).click();
    const node = await post(page, 'Which one runs last?', /\bB\b/);
    expect(node.messages[0].author).toBe('Sam');
    const act = agentClient(url, tools.cert, agent.token, id);
    const answer = await act({ op: 'reply', id: node.id, body: 'The second one.' });
    expect(answer.thread.messages.at(-1)).toMatchObject({ author: 'Scout', agent: true });
    await expect(card(page, node.id)).toContainText('The second one.', live);
    const inspect = key => cli('workspace', root, 'doc', key, 'threads').threads;
    expect(inspect(other.document_id)).toEqual([]);
    expect(inspect(id)).toMatchObject([{ target: region, messages: [{ author: 'Jo' }, { author: 'Sam' }] },
      { id: node.id, target: node.target }]);
    await button(page, 'Sign out').click();
    await expectSignedOut(page);
    await signIn(page, reader);
    await page.locator('#workspace-list').click();
    await expect(page.locator('#workspace-results button[data-document-id]')).toHaveCount(1);
    await row.click();
    await expect(card(page, node.id)).toContainText('The second one.');
    await expect(button(page, 'Reply')).toHaveCount(0);
    await button(page, 'Artifacts').press('Enter');
    const choices = page.locator('#artifact-list');
    await expect(choices.locator('[data-kind=node]')).toHaveCount(2);
    await expect(choices.locator('button[data-kind=region]')).toHaveCount(0);
    await expect(choices.getByRole('button', { name: /^Comment on/i })).toHaveCount(0);
    await page.keyboard.press('Escape');
    await nodes.first().click();
    await expect(button(page, 'Post comment')).toBeHidden();
    expect(readFileSync(file, 'utf8')).toBe(source);
  });
