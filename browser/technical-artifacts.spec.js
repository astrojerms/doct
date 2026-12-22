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

test('open named D2 node and edge discussions after Artifacts Show', async ({ page, session, browserName }) => {
  const { file, cli } = session;
  const source = '# Architecture\n\n```d2\ncache: Cache\nworker: Worker\ncache -> worker\n```\n';
  writeFileSync(file, source);
  const snapshot = cli('artifacts', file);
  const diagram = snapshot.artifacts.find(a => a.format === 'd2');
  const member = kind => diagram.elements.findIndex(e => e.kind === kind && originalQuote(source, e).startsWith('cache'));
  const nodeIndex = member('d2-node');
  const edgeIndex = member('d2-edge');
  let documentID = snapshot.document_id;
  function comment(index, body) {
    const target = JSON.stringify(diagram.elements[index].target);
    const { thread, document_id } = cli('comment', file, '--author', 'Jo', '--body', body,
      '--target', target, '--revision', snapshot.revision, '--expected-document-id', documentID);
    documentID = document_id;
    return thread.id;
  }
  const cache = comment(nodeIndex, 'Does the cache expire?');
  const warmup = comment(nodeIndex, 'When is the cache warmed?');
  const connection = comment(edgeIndex, 'Is this connection synchronous?');
  await openLive(page, await session.start());

  const figure = page.locator(`figure[data-artifact-start="${diagram.start}"]`);
  const drawing = figure.getByRole('img', { name: 'Flowchart', exact: true });
  await expect(drawing).toBeVisible();
  await button(figure, 'Zoom in').press('Space');
  const zoom = figure.getByRole('button', { name: /Reset zoom/ });
  await expect(zoom).toHaveText('125%');
  const drawingSize = () => figure.locator('.diagram-view').evaluate(el => [el.scrollWidth, el.scrollHeight]);
  const zoomedSize = await drawingSize();

  await button(card(page, cache), 'Reply').press('Enter');
  const message = page.locator('#message');
  await message.fill('Not yet');
  await message.press('Space');

  const cdp = browserName === 'chromium' ? await page.context().newCDPSession(page) : null;
  async function show(kind, term, index, name) {
    await showMember(page, kind, term);
    const control = figure.getByRole('button', { name, exact: true });
    const mark = drawing.locator(`g[data-element="${index}"]`);
    await expect(control).toBeFocused();
    const shape = mark.locator(kind === 'd2-node' ? 'rect' : 'line, polyline').first();
    expect(await shape.evaluate(el => parseFloat(getComputedStyle(el).strokeWidth)))
      .toBeGreaterThan(Number(await shape.getAttribute('stroke-width')));
    await expect(mark).toHaveCSS('outline-width', '2px');
    if (cdp) {
      const { nodes } = await cdp.send('Accessibility.getFullAXTree');
      expect(nodes).toEqual(expect.arrayContaining([
        expect.objectContaining({ ignored: false, role: expect.objectContaining({ value: 'image' }),
          name: expect.objectContaining({ value: 'Flowchart' }) }),
        expect.objectContaining({ ignored: false, role: expect.objectContaining({ value: 'button' }),
          name: expect.objectContaining({ value: name }),
          properties: expect.arrayContaining([expect.objectContaining({
            name: 'focused', value: expect.objectContaining({ value: true }),
          })]) }),
      ]));
    }
    return control;
  }

  const control = await show('d2-node', 'cache', nodeIndex, 'Open discussion for cache: Cache');
  const picker = page.getByRole('dialog', { name: 'Overlapping discussions' });
  for (const activation of [() => page.keyboard.press('Enter'), () => control.evaluate(el => el.click())]) {
    await activation();
    await expect(picker.getByRole('button', { name: /Does the cache expire/ })).toBeVisible();
    await page.keyboard.press('Escape');
    await expect(control).toBeFocused();
  }

  await page.keyboard.press('Space');
  await picker.getByRole('button', { name: /When is the cache warmed/ }).press('Enter');
  await expect(card(page, warmup)).toHaveAttribute('aria-current', 'true');

  await show('d2-edge', 'cache -> worker', edgeIndex, 'Open discussion for cache -> worker');
  await page.keyboard.press('Enter');
  await expect(card(page, connection)).toHaveAttribute('aria-current', 'true');
  await expect(message).toHaveValue('Not yet ');
  await expect(zoom).toHaveText('125%');
  expect(await drawingSize()).toEqual(zoomedSize);
});

async function showMember(page, kind, term) {
  await useTool(page, 'Artifacts');
  await page.locator('#artifact-query').fill(term);
  const choice = page.locator(`#artifact-list button[data-kind="${kind}"]:visible`);
  await expect(choice).toHaveAccessibleName(/^Show /);
  await choice.press('Enter');
}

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

  const focusedControl = member => page.locator('.technical-view').filter({ has: member })
    .getByRole('button', { name: /^Open discussion for / });
  await showMember(page, 'chart-value', 'Cache miss');
  const chartControl = focusedControl(chart);
  await expect(chartControl).toBeFocused();
  await expect(chart).toHaveCSS('outline-style', 'solid');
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
      await expect(chartControl).toBeFocused();
    }
  }
  await expect(card(page, ids.overlap)).toHaveAttribute('aria-current', 'true');
  await indicator(chart, 'double', '4px');

  for (const [kind, term, host, id, key] of [
    ['equation', 'sqrt', equation, ids.equation, 'Enter'],
    ['api-response-example', '', api, ids.api, 'Space'],
  ]) {
    await showMember(page, kind, term);
    await expect(focusedControl(host)).toBeFocused();
    if (kind === 'api-response-example') await expectTechnicalSemantics(page);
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

async function expectTechnicalSemantics(page) {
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
  await cdp.detach();
}

test('browse offline technical discussions without replacing MathML or JSON semantics', async ({ page, binary, session, workDir, browserName }) => {
  test.skip(browserName !== 'chromium', 'Chromium accessibility-tree evidence');
  markTechnicalMembers(session);
  const output = join(workDir, 'technical.html');
  execFileSync(binary, ['export', session.file, '--html', '-o', output, '--with-discussions'], { timeout: 10000 });
  await page.goto(pathToFileURL(output).href);
  await expectTechnicalSemantics(page);

  const math = 'math[data-element].artifact-mark';
  const response = '.technical-openapi [data-element].artifact-mark';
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
