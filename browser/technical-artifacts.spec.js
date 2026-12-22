const { expect } = require('@playwright/test');
const { execFileSync } = require('node:child_process');
const { mkdirSync, readFileSync, writeFileSync } = require('node:fs');
const { join } = require('node:path');
const { pathToFileURL } = require('node:url');
const { test, openLive } = require('./open');
const { button, card, useTool } = require('./discussion');

const example = join(__dirname, '..', 'docs', 'examples');
const wire = 'img/queue.svg';
const sample = readFileSync(join(example, 'architecture-review.md'), 'utf8');
const fixture = ('# Café 🧰\n\n' + sample.replace('cache: Cache', 'cache: Worker')).replaceAll('\n', '\r\n');
const originalQuote = (source, item) => Buffer.from(source).subarray(item.start, item.end).toString();

async function post(page, body, chosen) {
  const message = page.locator('#message');
  await expect(message).toBeVisible();
  await message.fill(body);
  const committed = page.waitForResponse(r => r.url().endsWith('/api/threads') && r.request().method() === 'POST');
  await button(page, 'Post comment').click();
  const result = await committed;
  expect(result.ok()).toBe(true);
  const { thread } = await result.json();
  expect(thread.target).toEqual(chosen.target);
  await expect(card(page, thread.id)).toContainText(body);
  return thread;
}

test('zoom a D2 diagram and discuss the exact node, chart value and wireframe region', { tag: '@journey' }, async ({ page, session, workDir }) => {
  const { file, cli, start } = session;
  mkdirSync(join(workDir, 'img'));
  writeFileSync(join(workDir, wire), readFileSync(join(example, wire)));
  writeFileSync(file, fixture);
  await page.setViewportSize({ width: 1200, height: 800 });
  const url = await start(undefined, file, [wire]);
  await openLive(page, url);
  const inventory = cli('artifacts', url).artifacts;
  const d2 = inventory.find(a => a.format === 'd2');
  const nodeIndex = d2.elements.findIndex(el => el.kind === 'd2-node' && originalQuote(fixture, el) === 'cache: Worker');
  expect(nodeIndex).toBeGreaterThanOrEqual(0);
  const figure = page.locator(`figure[data-artifact-start="${d2.start}"]`);
  const drawing = figure.locator('svg.diagram');
  await expect(drawing.getByText('Worker', { exact: true })).toHaveCount(2);
  const node = drawing.locator(`[data-element="${nodeIndex}"]`);
  await button(figure, 'Zoom in').press('Enter');
  await expect(figure.getByRole('button', { name: /Reset zoom/ })).toHaveText('125%');
  await node.click();
  const discussed = await post(page, 'Does this cache expire?', d2.elements[nodeIndex]);
  expect(discussed.anchor.quote).toBe('cache: Worker');

  const chart = inventory.find(a => a.format === 'chart-csv');
  const value = chart.elements.find(x => originalQuote(fixture, x).startsWith('miss,Cache miss,28'));
  await useTool(page, 'Artifacts');
  const query = page.locator('#artifact-query');
  await query.fill('Cache miss');
  await page.locator('#artifact-list button[data-kind="chart-value"]:visible').press('Enter');
  const chartThread = await post(page, 'Was this measured under load?', value);
  expect(chartThread.anchor.quote.trimEnd()).toBe('miss,Cache miss,28');

  const image = inventory.find(a => a.kind === 'image');
  await useTool(page, 'Artifacts');
  await query.fill('region');
  await page.locator('#artifact-list button[data-kind="region"]:visible').press('Enter');
  const rect = { x: 4000, y: 1000, width: 3000, height: 3000 };
  for (const [name, n] of Object.entries(rect)) await page.locator(`#region-form [name="${name}"]`).fill(String(n));
  await button(page, 'Use region').press('Enter');
  const region = await post(page, 'Show the retry state here?', { target: { ...image.target, kind: 'region', image: image.image, rect } });
  expect(region.target.image.path).toBe(wire);

  const row = page.locator('#document [data-artifact-start]').filter({ hasText: 'Cache miss' }).first();
  await expect(row).toBeVisible();
  await expect(row.locator('.artifact-mark')).toHaveCount(1);
  const saved = cli('thread', file, discussed.id).thread;
  expect(saved).toMatchObject({ target: discussed.target, anchor: discussed.anchor, location: { state: 'attached' } });
  await expect(page.locator('#document math').first()).toBeVisible();
  const api = inventory.find(a => a.format === 'openapi');
  expect(api.elements.map(e => e.kind)).toEqual(['api-operation', 'api-request-example', 'api-response-example']);
  await expect(page.locator(`figure[data-artifact-start="${api.start}"] [data-element="2"]`)).toContainText('cacheHit');
});

test('open D2 discussions with Enter and Space after Artifacts Show', async ({ page, session }) => {
  const { file, cli } = session;
  const source = '# Architecture\n\n```d2\ncache: Cache\nworker: Worker\ncache -> worker\n```\n';
  writeFileSync(file, source);
  const snapshot = cli('artifacts', file);
  const diagram = snapshot.artifacts.find(a => a.format === 'd2');
  const index = diagram.elements.findIndex(e => e.kind === 'd2-node' && originalQuote(source, e) === 'cache: Cache');
  const target = JSON.stringify(diagram.elements[index].target);
  const notes = ['Does the cache expire?', 'When is the cache warmed?'];
  let documentID = snapshot.document_id;
  const ids = notes.map(body => {
    const { thread, document_id } = cli('comment', file, '--author', 'Jo', '--body', body,
      '--target', target, '--revision', snapshot.revision, '--expected-document-id', documentID);
    documentID = document_id;
    return thread.id;
  });
  await openLive(page, await session.start());

  const figure = page.locator(`figure[data-artifact-start="${diagram.start}"]`);
  await button(figure, 'Zoom in').press('Space');
  await expect(figure.getByRole('button', { name: /Reset zoom/ })).toHaveText('125%');

  await button(card(page, ids[0]), 'Reply').press('Enter');
  const message = page.locator('#message');
  await message.fill('Not yet');
  await message.press('Space');
  await useTool(page, 'Artifacts');
  await page.locator('#artifact-query').fill('cache');
  const choice = page.locator('#artifact-list button[data-kind="d2-node"]:visible');
  await expect(choice).toHaveAccessibleName(/^Show /);
  await choice.press('Enter');
  const mark = figure.locator(`svg.diagram g[data-element="${index}"]`);
  await expect(mark).toBeFocused();
  const picker = page.getByRole('dialog', { name: 'Overlapping discussions' });

  await page.keyboard.press('Enter');
  await expect(picker.getByRole('button', { name: /Does the cache expire/ })).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(mark).toBeFocused();

  await page.keyboard.press('Space');
  await picker.getByRole('button', { name: /When is the cache warmed/ }).press('Enter');
  await expect(card(page, ids[1])).toHaveAttribute('aria-current', 'true');
  await expect(message).toHaveValue('Not yet ');
});

const technicalNotes = {
  chart: 'How many samples?',
  overlap: 'Did this include retries?',
  equation: 'Define the rate.',
  api: 'When is this response cached?',
};

function markTechnicalMembers({ file, cli }) {
  writeFileSync(file, fixture);
  const snapshot = cli('artifacts', file);
  const member = (format, match) => snapshot.artifacts.find(a => a.format === format).elements.find(match);
  const chart = member('chart-csv', e => originalQuote(fixture, e).startsWith('miss,'));
  const equation = member('math', e => originalQuote(fixture, e).startsWith('R ='));
  const api = member('openapi', e => e.kind === 'api-response-example');
  function comment(member, body) {
    const { thread, document_id } = cli('comment', file, '--author', 'Jo', '--body', body,
      '--target', JSON.stringify(member.target), '--revision', snapshot.revision,
      '--expected-document-id', snapshot.document_id);
    snapshot.document_id = document_id;
    return thread.id;
  }
  return {
    chart: comment(chart, technicalNotes.chart),
    overlap: comment(chart, technicalNotes.overlap),
    equation: comment(equation, technicalNotes.equation),
    api: comment(api, technicalNotes.api),
  };
}

test('activate live technical marks by keyboard and distinguish them in forced colors', async ({ page, session, browserName }) => {
  test.skip(browserName !== 'chromium', 'Chromium native focus and forced-colors evidence');
  const ids = markTechnicalMembers(session);
  await page.setViewportSize({ width: 1280, height: 900 });
  await page.emulateMedia({ forcedColors: 'active' });
  await openLive(page, await session.start());

  const chart = page.locator('.technical-chart [data-element]').filter({ hasText: 'Cache miss' });
  const equation = page.locator('math[data-element]').filter({ has: page.locator('msqrt') });
  const api = page.locator('.technical-openapi [data-element]').filter({ hasText: 'cacheHit' });
  async function indicator(member, style, width) {
    await expect(member).not.toBeFocused();
    await expect(member).toHaveCSS('outline-style', style);
    await expect(member).toHaveCSS('outline-width', width);
    await expect(member).toHaveCSS('box-shadow', 'none');
    const color = await member.evaluate(el => getComputedStyle(el).outlineColor);
    expect(color).not.toBe('rgba(0, 0, 0, 0)');
  }
  await indicator(chart, 'solid', '2px');
  await button(card(page, ids.api), 'Reply').press('Enter');
  const message = page.locator('#message');
  await message.fill('Keep');
  await message.press('Space');
  await message.press('Enter');
  await page.keyboard.insertText('this reply');

  async function show(kind, term) {
    await useTool(page, 'Artifacts');
    await page.locator('#artifact-query').fill(term);
    const choice = page.locator(`#artifact-list button[data-kind="${kind}"]:visible`);
    await expect(choice).toHaveAccessibleName(/^Show /);
    await choice.press('Enter');
  }
  await show('chart-value', 'Cache miss');
  await expect(chart).toBeFocused();
  const picker = page.getByRole('dialog', { name: 'Overlapping discussions' });
  for (const input of ['pointer', 'Enter', 'Space']) {
    if (input === 'pointer') await chart.click();
    else await page.keyboard.press(input);
    const choices = picker.locator('button[data-kind="chart-value"]');
    await expect(choices).toHaveCount(2);
    await expect(choices.filter({ hasText: technicalNotes.chart })).toBeVisible();
    const retries = choices.filter({ hasText: technicalNotes.overlap });
    if (input === 'Space') await retries.press('Enter');
    else {
      await expect(retries).toBeVisible();
      await page.keyboard.press('Escape');
      await expect(chart).toBeFocused();
    }
  }
  await expect(card(page, ids.overlap)).toHaveAttribute('aria-current', 'true');
  await indicator(chart, 'double', '4px');

  for (const [kind, term, host, id, key] of [
    ['equation', 'sqrt', equation, ids.equation, 'Enter'],
    ['api-response-example', '', api, ids.api, 'Space'],
  ]) {
    await show(kind, term);
    await expect(host).toBeFocused();
    await page.keyboard.press(key);
    await expect(card(page, id)).toHaveAttribute('aria-current', 'true');
  }
  await expect(message).toHaveValue('Keep \nthis reply');
  await button(page.locator('#composer'), 'Cancel').press('Enter');
  await useTool(page, 'Artifacts');
  await page.locator('#artifact-query').fill('Cache hit');
  await page.locator('#artifact-list button[data-kind="chart-value"]:visible').press('Enter');
  await expect(message).toBeFocused();
  await indicator(page.locator('.technical-chart [data-element]').filter({ hasText: 'Cache hit' }), 'dashed', '3px');
  await indicator(chart, 'solid', '2px');
  await indicator(api, 'double', '4px');
});

test('browse offline technical discussions without replacing MathML or JSON semantics', async ({ page, binary, session, workDir, browserName }) => {
  test.skip(browserName !== 'chromium', 'Chromium accessibility-tree evidence');
  markTechnicalMembers(session);
  const output = join(workDir, 'technical.html');
  execFileSync(binary, ['export', session.file, '--html', '-o', output, '--with-discussions'], { timeout: 10000 });
  await page.goto(pathToFileURL(output).href);

  const cdp = await page.context().newCDPSession(page);
  const { root } = await cdp.send('DOM.getDocument');
  async function accessibilityNodes(selector) {
    const { nodeId } = await cdp.send('DOM.querySelector', { nodeId: root.nodeId, selector });
    const { nodes } = await cdp.send('Accessibility.getPartialAXTree', { nodeId });
    return nodes;
  }

  const math = 'math[data-element].artifact-mark';
  const response = '.technical-openapi [data-element].artifact-mark';
  const [mathNode] = await accessibilityNodes(math);
  expect(mathNode).toMatchObject({
    ignored: false, role: { value: 'MathMLMath' }, name: { value: expect.stringMatching(/^Equation: R =/) },
  });
  const payload = await accessibilityNodes(`${response} pre code`);
  expect(payload).toEqual(expect.arrayContaining([expect.objectContaining({
    ignored: false, role: expect.objectContaining({ value: 'StaticText' }),
    name: expect.objectContaining({ value: expect.stringContaining('"cached": true') }),
  })]));
  await expect(page.locator(response)).not.toHaveAttribute('role', 'button');

  const notes = page.locator('#threads .card');
  for (const [selector, body, key] of [[math, technicalNotes.equation, 'Space'], [response, technicalNotes.api, 'Enter']]) {
    const note = notes.filter({ hasText: body });
    const control = page.locator(`${selector} + button`).and(page.getByRole('button', { name: /^Show discussion\b/ }));
    await expect(control).toBeVisible();
    await button(note, 'Show target').press('Enter');
    await expect(control).toBeFocused();
    await page.keyboard.press(key);
    await expect(note).toBeFocused();
  }

  const chart = page.locator('.technical-chart li.artifact-mark');
  const control = chart.getByRole('button', { name: /^Show discussion\b/ });
  await expect(control).toHaveCount(1);
  await control.press('Enter');
  const current = page.locator('#threads .card[aria-current]');
  await expect(current).toBeFocused();
  await expect(current).toContainText(/How many samples\?|Did this include retries\?/);
  const first = await current.textContent();
  await control.press('Space');
  const other = first.includes(technicalNotes.chart) ? technicalNotes.overlap : technicalNotes.chart;
  await expect(notes.filter({ hasText: other })).toBeFocused();
});

test('compare technical revisions offline and keep unsafe or ungranted evidence passive', async ({ page, binary, session, workDir }) => {
  const { file, cli } = session;
  const unresolved = '{"openapi":"3.1.0","paths":{},"components":{"schemas":{"X":{"$ref":"https://outside.invalid/missing.json"}}}}';
  const source = `${fixture}\r\n\r\n~~~openapi\r\n${unresolved}\r\n~~~\r\n\r\n` +
    '~~~math\r\n\\unsupported{x}\r\n~~~\r\n\r\n' +
    '~~~chart-csv\r\nid,label,value\r\none,Invalid,NaN\r\n~~~\r\n\r\n' +
    '~~~d2\r\nx ->\r\n~~~\r\n\r\nEvidence after fallbacks.\r\n';
  writeFileSync(file, source);
  cli('comment', file, '--author', 'Jo', '--quote', 'Evidence after fallbacks', '--body', 'Review this evidence');
  const first = cli('checkpoint', file).entry.id;
  writeFileSync(file, source.replace('cache: Worker', 'cache: Read cache'));
  const second = cli('checkpoint', file).entry.id;
  const exported = join(workDir, 'compare.html');
  const home = join(workDir, 'profile');
  execFileSync(binary, ['compare', file, first, second, '--html', '-o', exported], {
    env: { ...process.env, HOME: home, XDG_CONFIG_HOME: home, DOCT_TOKEN: undefined, DOCT_ORIGIN: undefined }, timeout: 10000,
  });
  const requested = [];
  const url = pathToFileURL(exported).href;
  page.context().on('request', req => { if (req.url() !== url) requested.push(req.url()); });
  await page.setViewportSize({ width: 1280, height: 800 });
  await page.goto(url);
  const drawings = page.locator('#before svg.diagram, #after svg.diagram');
  await expect(drawings).toHaveCount(2);
  await expect(drawings.first().getByText('Worker', { exact: true })).toHaveCount(2);
  await expect(drawings.last().getByText('Read cache', { exact: true })).toBeVisible();
  const [left, right] = await drawings.evaluateAll(items => items.map(el => el.getBoundingClientRect().left));
  expect(right).toBeGreaterThan(left);
  await expect(page.locator('#before, #after').getByText('Evidence after fallbacks.', { exact: true })).toHaveCount(2);
  await expect(page.getByText(unresolved, { exact: true }).first()).toBeVisible();
  await expect(page.locator('img')).toHaveCount(0);
  expect(requested).toEqual([]);
});
