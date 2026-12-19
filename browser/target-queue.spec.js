const { expect } = require('@playwright/test');
const { readFileSync, writeFileSync } = require('node:fs');
const { join } = require('node:path');
const { openLive } = require('./open');
const { test, queue } = require('./present');
const { button, card } = require('./discussion');

const design = [
  '# Café', '', 'Check the **shared queue today**.', '',
  '~~~mermaid', 'flowchart LR', '%% id: dispatch', '%% edge: backoff', 'A[Run] --> B[Run]', '~~~', '',
].join('\r\n');
const rows = page => page.locator('#review-items > li');

async function choose(page, kind, rect) {
  await page.locator('#artifacts').press('Enter');
  const choices = page.locator(`#artifact-list button[data-kind="${kind}"]`);
  const choice = kind === 'artifact' ? choices.filter({ hasText: 'dispatch' }) : choices;
  await choice.press('Enter');
  if (rect) {
    const form = page.locator('#region-form');
    for (const [name, value] of Object.entries(rect)) await form.locator(`[name="${name}"]`).fill(String(value));
    await button(form, 'Use region').press('Enter');
  }
}

async function queueTarget(page, kind, body, rect) {
  await choose(page, kind, rect);
  await page.locator('#message').fill(body);
  await button(page, 'Queue comment').press('Enter');
  await expect(page.locator('#message')).toBeHidden();
}

test('retry the same sealed mixed review after the drawing moves and follow the delivered targets', { tag: '@journey' }, async ({ page, presentation, workDir }) => {
  const { present, cli } = presentation;
  const file = join(workDir, 'plan.md');
  const image = 'panel.svg';
  writeFileSync(join(workDir, image), '<svg width="240" height="80"><rect width="120" height="80" fill="#dceaff"/></svg>');
  const source = design + '\r\n![Panel](panel.svg)\r\n';
  const { url, review_id, revision } = await present(source, { file, assets: [image] });
  const peer = cli('comment', file, '--quote', 'Check', '--body', 'Peer question').thread;
  const [drawing, panel] = cli('artifacts', url).artifacts;
  const edge = drawing.elements.find(element => element.kind === 'edge');
  const left = { x: 0, y: 0, width: 4000, height: 10000 };
  const right = { ...left, x: 6000 };
  const region = rect => ({ kind: 'region', artifact: panel.target.artifact, image: panel.image, rect });
  const requests = [];
  page.on('request', req => { if (req.method() === 'POST') requests.push(req); });
  await openLive(page, url);
  await page.locator('#author').fill('Jo');
  await queueTarget(page, 'edge', 'PRIVATE draft');
  await queueTarget(page, 'region', 'PRIVATE left', left);
  await queue(page, page.locator('#document strong'), 'PRIVATE passage');
  await queueTarget(page, 'region', 'PRIVATE right', right);
  await queueTarget(page, 'artifact', 'PRIVATE overview');
  await button(page, 'Preview review').press('Enter');
  const items = rows(page);
  await button(items.first(), 'Edit').press('Enter');
  const edit = items.first().getByLabel('Edit comment');
  await edit.fill('PRIVATE connection');
  cli('reply', url, peer.id, '--body', 'Reply during editing');
  await expect(card(page, peer.id)).toContainText('Reply during editing');
  await expect(edit).toBeFocused();
  await button(items.first(), 'Save comment').press('Enter');
  const labels = items.locator('.review-target');
  await expect(labels).toHaveText([/backoff/, /panel\.svg/, /Line 3, column 20/, /6000/, /dispatch/]);
  await expect(items.nth(2)).not.toContainText('UTF-8 bytes', { useInnerText: true });
  await items.nth(2).locator('summary').press('Enter');
  await expect(items.nth(2)).toContainText('UTF-8 bytes', { useInnerText: true });
  await expect(labels.nth(1)).not.toContainText('6000');
  await expect(items.nth(1).locator('blockquote')).toHaveText('![Panel](panel.svg)');
  await expect(items.nth(3).locator('blockquote')).toHaveText('![Panel](panel.svg)');
  expect(requests).toHaveLength(0);
  expect(await page.evaluate(() => JSON.stringify([localStorage, sessionStorage]))).not.toContain('PRIVATE');
  expect(readFileSync(`${file}.doct.json`, 'utf8')).not.toContain('PRIVATE');
  expect(cli('feedback', review_id)).toMatchObject({ cursor: 0, events: [] });

  // Deliver the real request, losing only the response back to the browser.
  const held = Promise.withResolvers();
  await page.route('**/api/review', route => held.resolve(route), { times: 1 });
  await button(page, 'Send review').click();
  const route = await held.promise;
  const response = await route.fetch();
  const receipt = await response.json();
  await route.abort();
  expect(receipt).toMatchObject({ cursor: 1, review_id, revision, finish: false });
  await expect(page.locator('#review-error')).toContainText(/not confirmed/i);
  const ids = receipt.thread_ids;
  const delivery = cli('feedback', review_id, '--asset', image).events[0];
  expect(delivery.comments).toMatchObject([
    { thread_id: ids[0], target: edge.target, body: 'PRIVATE connection', start: edge.start, end: edge.end },
    { thread_id: ids[1], target: region(left), body: 'PRIVATE left', stale: false },
    { thread_id: ids[2], quote: 'queue', body: 'PRIVATE passage' },
    { thread_id: ids[3], target: region(right), body: 'PRIVATE right', stale: false },
    { thread_id: ids[4], target: drawing.target, body: 'PRIVATE overview' },
  ]);
  expect(delivery.comments[2]).not.toHaveProperty('target');
  expect(cli('feedback', review_id).events[0].comments[1]).toMatchObject({
    target: region(left), stale: true, location: { state: 'detached' },
  });
  const moved = 'Résumé\r\n\r\n' + source.replace('flowchart LR', 'flowchart TD');
  writeFileSync(file, moved);
  await expect(labels.first()).toContainText('Stale');
  await expect(labels.first()).toContainText('backoff');
  await expect(labels.nth(3)).toContainText('6000');
  await expect(button(items.first(), 'Reselect')).toBeHidden();
  const before = readFileSync(`${file}.doct.json`, 'utf8');
  const retry = page.waitForResponse('**/api/review');
  await button(page, 'Retry submission').click();
  expect(await (await retry).json()).toEqual(receipt);
  await expect(page.locator('#review-preview')).toBeHidden();
  await expect(page.locator('#unsent-count')).toHaveText('0 unsent');
  expect(requests).toHaveLength(2);
  const sealed = requests[0].postDataBuffer();
  expect(requests[0].headers()['content-type']).toBe('application/octet-stream');
  for (const secret of ['PRIVATE', 'backoff', panel.image.sha256, receipt.submission_id]) {
    expect(sealed.includes(secret)).toBe(false);
    expect(requests[0].url() + JSON.stringify(requests[0].headers())).not.toContain(secret);
  }
  expect(requests[1].postDataBuffer()).toEqual(sealed);
  expect(readFileSync(`${file}.doct.json`, 'utf8')).toBe(before);

  const current = cli('artifacts', url);
  const relocated = current.artifacts[0].elements.find(element => element.kind === 'edge');
  const feedback = cli('feedback', review_id);
  expect(feedback.events[0].comments[0]).toMatchObject({
    thread_id: ids[0], target: edge.target, start: edge.start, quote: delivery.comments[0].quote,
    current_revision: current.revision, stale: true, location: { state: 'attached', start: relocated.start, end: relocated.end },
  });
  cli('reply', url, ids[0], '--author', 'Host', '--body', 'Back off after failure.');
  const connection = card(page, ids[0]);
  await expect(connection).toContainText('Back off after failure.');
  await expect(connection.locator('.target-label')).toContainText('backoff');
  await connection.getByRole('link').first().click();
  await expect(page.locator('#document g[data-element].artifact-active')).toHaveCount(1);
  await card(page, ids[4]).getByRole('link').first().click();
  await expect(page.locator('#document figure.document-diagram.artifact-active')).toBeVisible();
  await expect(page.locator('#document g[data-element].artifact-active')).toHaveCount(0);
  expect(cli('feedback', review_id, '--after', '1')).toMatchObject({ cursor: 1, events: [] });
  expect(readFileSync(file, 'utf8')).toBe(moved);
});

test('a rejected typed queue requires explicit retargeting, never a matching passage', { tag: '@journey' }, async ({ page, presentation }) => {
  const { present, cli } = presentation;
  const { url, path, review_id } = await present(design);
  await openLive(page, url);
  await page.locator('#author').fill('Jo');
  await queueTarget(page, 'edge', 'Why this route?');
  await queueTarget(page, 'artifact', 'Remove this comment');
  await button(page, 'Preview review').click();
  const updated = design.replace('backoff', 'timeout'); // Same statement, same byte offsets, new identity.
  await page.route('**/api/review', route => {
    writeFileSync(path, updated);
    return route.continue();
  }, { times: 1 });
  const rejected = page.waitForResponse('**/api/review');
  const send = button(page, 'Send review');
  await send.click();
  expect((await rejected).status()).toBe(409);
  const items = rows(page);
  await expect(items.first()).toContainText('Stale');
  await expect(items.first()).toContainText('backoff');
  await expect(send).toBeDisabled();
  expect(cli('feedback', review_id)).toMatchObject({ cursor: 0, events: [] });
  await button(items.last(), 'Remove').click();
  await button(items.first(), 'Reselect').click();
  await page.locator('#document strong').dblclick();
  await expect(button(page, 'Use selection')).toBeHidden();
  await button(page, 'Preview review').click();
  await expect(items.first()).toContainText('backoff');
  await expect(send).toBeDisabled();
  await button(items.first(), 'Reselect').click();
  await choose(page, 'edge');
  await expect(items.first().locator('.review-target')).toContainText('timeout');
  await expect(items.first().locator('.review-body')).toHaveText('Why this route?');
  await send.click();
  await expect(page.locator('#review-preview')).toBeHidden();
  const { artifacts, revision } = cli('artifacts', url);
  const edge = artifacts[0].elements.find(element => element.kind === 'edge');
  expect(cli('feedback', review_id).events).toMatchObject([{ revision, comments: [
    { target: edge.target, body: 'Why this route?', stale: false },
  ] }]);
});
