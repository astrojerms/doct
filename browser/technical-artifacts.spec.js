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
