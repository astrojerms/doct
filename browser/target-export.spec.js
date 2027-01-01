const { expect } = require('@playwright/test');
const { execFileSync } = require('node:child_process');
const { writeFileSync } = require('node:fs');
const { join } = require('node:path');
const { pathToFileURL } = require('node:url');
const { test } = require('./open');
const { button, change } = require('./discussion');

function review({ cli, file }, ...assets) {
  const grants = assets.flatMap(name => ['--asset', name]);
  const snapshot = cli('artifacts', file, ...grants);
  function comment(target, body) {
    const { document_id, thread } = cli('comment', file, '--author', 'Jo', '--body', body,
      '--target', JSON.stringify(target), '--revision', snapshot.revision,
      '--expected-document-id', snapshot.document_id, ...grants);
    snapshot.document_id = document_id;
    return thread;
  }
  return { artifacts: snapshot.artifacts, comment };
}

function publish(binary, session, output, ...assets) {
  execFileSync(binary, ['export', session.file, '--html', '-o', output, '--with-discussions',
    ...assets.flatMap(name => ['--asset', name])], { timeout: 10000 });
  return pathToFileURL(output).href;
}

const discussion = (page, message) => page.locator('#threads .card').filter({ hasText: message });

test('follow a moved HTML figure inside a disclosure in an offline copy', { tag: '@journey' }, async ({ binary, page, context, session, workDir }, info) => {
  const file = join(workDir, 'report.html');
  const report = { ...session, file };
  const original = '<figure data-doct-artifact="slots"><figcaption>Original worker slots</figcaption></figure>';
  writeFileSync(file, `<h1>Recovery guide</h1>${original}`);
  const { artifacts: [figure], comment } = review(report);
  comment(figure.target, 'Check the middle slot');
  const moved = '<figure data-doct-artifact="slots"><figcaption>Updated worker slots</figcaption>' +
    '<details><summary><strong>Slot notes</strong></summary><p>Second slot is reserved.</p></details></figure>';
  writeFileSync(file, `<h1>Recovery guide</h1><details><summary>Worker placement</summary>${moved}</details>`);
  const url = publish(binary, report, info.outputPath('recovery.html'));
  await context.setOffline(true);
  await page.goto(url);
  const card = discussion(page, 'Check the middle slot');
  const detail = page.locator('#document details').first();
  await expect(detail).not.toHaveAttribute('open');
  await button(card, 'Show target').press('Enter');
  await expect(detail).toHaveJSProperty('open', true);
  const target = detail.locator('figure.artifact-active');
  await expect(target).toBeFocused();
  const caption = target.locator('figcaption');
  await expect(caption).toHaveText('Updated worker slots');
  await target.press('Enter');
  await expect(card).toBeFocused();

  await button(card, 'Show target').press('Enter');
  const notes = target.locator('details');
  const summary = notes.locator('summary');
  await expect(notes).toHaveJSProperty('open', false);
  await summary.locator('strong').click();
  await expect(notes.getByText('Second slot is reserved.')).toBeVisible();
  await expect(card).not.toBeFocused();
  await summary.press('Space');
  await expect(notes).toHaveJSProperty('open', false);
  await expect(summary).toBeFocused();

  await caption.click();
  await expect(card).toBeFocused();
});

test('follow moved drawing parts and text separately in an offline copy', { tag: '@journey' }, async ({ binary, page, context, session }, info) => {
  const flow = '```mermaid\nflowchart LR\n%% id: route\nA[Run]\nB[Run]\nA -->|send| B\n```\n';
  const sequence = '```mermaid\nsequenceDiagram\n%% id: trace\nparticipant W as Worker\nW->>Q: Check\n```\n';
  const code = '```go\nreturn done\n```\n';
  const table = '| City | Count |\n| --- | --- |\n| Montréal | 2 |\n';
  const source = [flow, sequence, code, table].join('\n');
  writeFileSync(session.file, source);
  const { artifacts: [graph, trace, sample, counts], comment } = review(session);
  const member = (entry, kind, statement) => entry.elements.find(element => element.kind === kind &&
    Buffer.from(source).subarray(element.start, element.end).toString().includes(statement)).target;
  comment(graph.target, 'Review all routes');
  const node = comment(member(graph, 'node', 'B[Run]'), 'Second step');
  const other = comment(member(graph, 'node', 'A[Run]'), 'First step');
  change(session, 'unhighlight', other.id);
  const edge = member(graph, 'edge', 'send');
  comment(edge, 'Outgoing route');
  comment(edge, 'Same route again');
  comment(member(trace, 'participant', 'Worker'), 'Which worker?');
  comment(sample.target, 'Sample code');
  comment(counts.target, 'Count table');
  const attack = '</script><img src="https://invalid.test/avatar" onerror="window.didRun=true">';
  session.cli('reply', session.file, node.id, '--author', 'Sam', '--body', attack);

  const moved = flow.replace('LR', 'TD').replace('A[Run]\nB[Run]', 'B[Now running]\nA[Run]');
  writeFileSync(session.file, ['# Après\n', table, code, sequence.replace('Worker', 'Dispatcher'), moved,
    '![No fetch](https://invalid.test/picture)\n', 'Further reading.\n\n'.repeat(25)].join('\n'));
  session.cli('comment', session.file, '--author', 'Jo', '--quote', 'send', '--body', 'Just the wording');
  const url = publish(binary, session, info.outputPath('routes.html'));
  await context.setOffline(true);
  const network = [];
  page.on('request', request => { if (request.url() !== url) network.push(request.url()); });
  await page.setViewportSize({ width: 390, height: 720 });
  await page.goto(url);
  const drawing = page.locator('#document .document-diagram').filter({ hasText: 'Now running' });
  const current = page.locator('#threads .card[aria-current]');
  const card = discussion(page, 'Second step');
  await expect(card).toContainText(attack);
  await expect(card.locator('script, img')).toHaveCount(0);
  await expect(card).toContainText(node.target.element);
  await card.locator('summary').click();
  await expect(card.locator('.evidence')).toContainText(node.anchor.revision);
  await expect(card.locator('.evidence')).toContainText('Now running');
  await expect(discussion(page, 'First step')).toContainText('Highlight removed');
  await expect(discussion(page, 'First step').locator('.jump')).toHaveCount(0);
  await button(card, 'Show target').press('Enter');
  const marked = drawing.locator('g[data-node].artifact-mark');
  await expect(marked).toHaveCount(1);
  await expect(marked).toBeFocused();
  await expect(marked).toBeInViewport();
  await expect(marked).toContainText('Now running');
  await marked.press('Space');
  await expect(current).toBeFocused();
  await expect(current).toContainText('Second step');
  await expect(drawing.locator('details')).not.toHaveAttribute('open');

  await button(discussion(page, 'Just the wording'), 'Show passage').click();
  await expect(page.locator('#document mark')).toHaveText('send');
  await expect(drawing.locator('details mark.active')).toBeInViewport();
  await expect(page.locator('.artifact-active')).toHaveCount(0);
  await button(discussion(page, 'Outgoing route'), 'Show target').click();
  const arrow = drawing.locator('g[data-edge].artifact-active');
  await expect(arrow).toContainText('send');
  await expect(page.locator('#document mark.active')).toHaveCount(0);
  await button(drawing, 'Zoom in').click();
  await expect(arrow).toBeInViewport();
  await arrow.locator('text').filter({ hasText: 'send' }).click();
  await expect(current).toContainText('Same route again');
  await arrow.press('Enter');
  await expect(current).toContainText('Outgoing route');
  for (const [body, selector, label] of [
    ['Review all routes', 'figure', 'Now running'],
    ['Which worker?', 'g[data-participant]', 'Dispatcher'],
    ['Sample code', 'pre', 'return done'],
    ['Count table', '.table-view', 'Montréal'],
  ]) {
    await button(discussion(page, body), 'Show target').click();
    const active = page.locator(`#document ${selector}.artifact-active`);
    await expect(active).toBeInViewport();
    await expect(active).toContainText(label);
    await active.press('Enter');
    await expect(current).toContainText(body);
  }
  expect(await page.evaluate(() => window.didRun)).toBeUndefined();
  expect(network).toEqual([]);
});

test('offline regions use only the exported grant and follow the image through resize', { tag: '@journey' }, async ({ binary, page, context, session, workDir }, info) => {
  const image = label => `<svg xmlns="http://www.w3.org/2000/svg" width="900" height="450"><text x="5" y="30">${label}</text></svg>`;
  writeFileSync(join(workDir, 'panel.svg'), image('Before'));
  writeFileSync(join(workDir, 'other.svg'), image('Other'));
  // Without an initial pipe, the table and its first image start at the same byte.
  writeFileSync(session.file, '![Panel](panel.svg)\n\n![Alternate](other.svg) | Status\n--- | ---\nPlan | OK\n');
  const { artifacts: [panel, table, other], comment } = review(session, 'panel.svg', 'other.svg');
  const region = entry => ({ kind: 'region', artifact: entry.target.artifact, image: entry.image,
    rect: { x: 5000, y: 0, width: 5000, height: 5000 } });
  comment(region(panel), 'Upper right');
  comment(region(other), 'No preview');
  comment(other.target, 'Entire reference');
  comment(table.target, 'Comparison table');
  const url = publish(binary, session, info.outputPath('design.html'), 'panel.svg');
  writeFileSync(join(workDir, 'panel.svg'), image('After'));
  const replacement = publish(binary, session, info.outputPath('after.html'), 'panel.svg');
  await context.setOffline(true);
  const requests = [];
  page.on('request', request => {
    if (![url, replacement].includes(request.url()) && !request.url().startsWith('data:')) requests.push(request.url());
  });
  await page.goto(url);
  await expect(page.locator('#document img')).toHaveCount(1);
  await expect(discussion(page, 'No preview').locator('.reason')).toContainText(/unverified/i);
  await expect(discussion(page, 'No preview').locator('.jump')).toHaveCount(0);
  await button(discussion(page, 'Comparison table'), 'Show target').click();
  await expect(page.locator('#document .table-view.artifact-active')).toContainText('Status');
  await button(discussion(page, 'Entire reference'), 'Show target').click();
  await expect(page.locator('#document .document-image.artifact-active')).toContainText('Alternate');
  await button(discussion(page, 'Upper right'), 'Show target').click();
  const rect = page.locator('#document .region-mark.artifact-active');
  await expect(rect).toBeFocused();
  for (const width of [1280, 360]) {
    await page.setViewportSize({ width, height: 700 });
    const frame = await page.locator('#document img').boundingBox();
    const box = await rect.boundingBox();
    expect(Math.abs(box.x - frame.x - frame.width / 2)).toBeLessThan(1);
    expect(Math.abs(box.y - frame.y)).toBeLessThan(1);
    expect(Math.abs(box.width - frame.width / 2)).toBeLessThan(1);
    expect(Math.abs(box.height - frame.height / 2)).toBeLessThan(1);
  }
  await rect.click();
  await expect(page.locator('#threads .card[aria-current]')).toBeFocused();
  await expect(page.locator('#threads .card[aria-current]')).toContainText('Upper right');

  await page.goto(replacement);
  await expect(page.locator('#document .region-mark, #document mark')).toHaveCount(0);
  await page.getByLabel('Filter threads').selectOption('detached');
  await expect(page.locator('#threads .card:visible')).toHaveCount(2);
  const changed = discussion(page, 'Upper right');
  await expect(changed.locator('.jump')).toHaveCount(0);
  await expect(changed.locator('.reason')).toContainText(/changed/i);
  await expect(changed).toContainText('width=5000');
  await changed.locator('summary').click();
  await expect(changed.locator('.evidence')).toContainText(panel.image.sha256);
  expect(requests).toEqual([]);
});
