const { expect } = require('@playwright/test');
const { execFileSync } = require('node:child_process');
const { writeFileSync } = require('node:fs');
const { join } = require('node:path');
const { pathToFileURL } = require('node:url');
const { test, gotoReview, painted, checkContrast } = require('./open');
const { test: sharingTest, user, signIn } = require('./sharing');
const { useTool } = require('./discussion');

const design = `Compare the handoff.

~~~mermaid
flowchart LR
  A[Start] --> B[Inspect] --> C[Confirm] --> D[Done]
  %% ${'context '.repeat(12)}release gate
~~~

| Stage | Owner | Outcome |
| --- | --- | --- |
| ${'x'.repeat(90)} | | Complete |

~~~go
	const retries = 3 // ${'wait '.repeat(24)}
	return "ready"
~~~

After the handoff.
`;

async function inspect(page) {
  const article = page.locator('#document');
  const table = article.getByRole('table');
  await expect(table.getByRole('columnheader')).toHaveText(['Stage', 'Owner', 'Outcome']);
  await expect(table.getByRole('cell')).toHaveText(['x'.repeat(90), '', 'Complete']);
  const svg = article.locator('svg.diagram');
  const width = async () => (await svg.boundingBox()).width;
  const initial = await width();
  const reset = article.getByRole('button', { name: 'Reset zoom' });
  async function checkZoom() {
    const singleLine = () => reset.evaluate(button => {
      const label = document.createRange();
      label.selectNodeContents(button);
      const text = label.getBoundingClientRect();
      const box = button.getBoundingClientRect();
      return text.height < 1.5 * parseFloat(getComputedStyle(button).lineHeight) &&
        text.left >= box.left && text.right <= box.right;
    });
    await expect(reset).toHaveText('100%');
    expect(await singleLine()).toBe(true);
    await article.getByRole('button', { name: 'Zoom in' }).press('Enter');
    await expect(reset).toHaveText('125%');
    expect(await singleLine()).toBe(true);
    expect(await width()).toBeGreaterThan(initial);
    await reset.press('Enter');
    expect(await width()).toBeCloseTo(initial, 1);
  }
  await checkZoom();
  // Compare real painted surfaces, including tokens nested in mapped code.
  const samples = ['.tok-keyword', '.tok-string', '.tok-number', '.tok-comment', 'th', 'td', '.document-diagram summary'];
  const ink = () => article.evaluate(el => getComputedStyle(el).color);
  const light = await ink();
  await checkContrast(page, samples);
  await page.emulateMedia({ colorScheme: 'dark' });
  await expect.poll(ink).not.toBe(light);
  await checkContrast(page, samples);
  const colors = await article.locator('code [class^="tok-"]').evaluateAll(nodes => nodes.map(n => getComputedStyle(n).color));
  expect(new Set(colors).size).toBeGreaterThanOrEqual(4);

  await page.setViewportSize({ width: 375, height: 750 });
  expect(await width()).toBeCloseTo(initial, 1);
  await checkZoom();
  for (const region of [article.locator('.diagram-view'), article.locator('.table-view'), article.locator('pre').filter({ hasText: 'retries' })]) {
    await region.press('ArrowRight');
    await expect(region).toBeFocused();
    await expect.poll(() => region.evaluate(el => el.scrollLeft)).toBeGreaterThan(0);
  }
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(375);
  await expect(article.getByText('After the handoff.')).toBeVisible();
}

test('read and zoom wide examples without widening live or offline prose', { tag: '@journey' }, async ({ binary, page, session }, info) => {
  await page.emulateMedia({ colorScheme: 'light' });
  await session.open(design);
  await inspect(page);

  // Even when the target lies far beyond the first column, the source match
  // must be inside both its code scroller and the visible reading area.
  const source = page.locator('.document-diagram pre');
  await expect(source).toBeHidden();
  await useTool(page, 'Search', 'mouse');
  await page.locator('#query').fill('release gate');
  await page.locator('#query').press('Enter');
  await expect(source).toBeVisible();
  expect(await painted(page, 'match')).toEqual(['release gate']);
  expect(await source.evaluate(el => {
    const [range] = CSS.highlights.get('match');
    const rect = range.getBoundingClientRect();
    const box = el.getBoundingClientRect();
    return el.contains(range.startContainer) && rect.left >= box.left && rect.right <= box.right &&
      rect.top >= document.querySelector('.bar').getBoundingClientRect().bottom && rect.bottom <= innerHeight;
  })).toBe(true);

  const file = info.outputPath('design.html');
  execFileSync(binary, ['export', session.file, '--html', '-o', file]);
  await page.setViewportSize({ width: 1280, height: 800 });
  await page.emulateMedia({ colorScheme: 'light' });
  await page.goto(pathToFileURL(file).href);
  await inspect(page);
});

sharingTest('read HTML visuals in a protected workspace and its offline export', { tag: '@journey' }, async ({ session, page, context, workDir }, info) => {
  const illustration = `<svg xmlns="http://www.w3.org/2000/svg" width="640" height="180">
    <title>Recovery slots</title><rect width="640" height="180" fill="#e6e8ff"/>
  </svg>`;
  const report = join(workDir, 'recovery.html');
  writeFileSync(report, `<h1>Recovery plan</h1>
    <section data-doct-layout="columns"><h2>Handoff</h2>
      <aside data-doct-layout="callout"><p>Check the lease.</p></aside>
      &#32;
      <aside><p>Record the last write.</p></aside>
    </section>
    <figure data-doct-layout="wide">${illustration}<figcaption>Worker layout</figcaption></figure>
    <section data-doct-layout="columns">${illustration.replace('Recovery slots', 'Lease signal')}
      <aside data-doct-layout="callout">
        <p>Review the worker’s lease before submitting a new write.</p>
        <p>Check the result against the last recorded checkpoint.</p>
        <p>Do not reuse the old lease after ownership moves.</p>
      </aside>
    </section>
    <img src="neighbor.svg" alt="Adjacent sketch">
    <img src="https://example.invalid/remote-sketch.svg" alt="Remote sketch">`);
  writeFileSync(join(workDir, 'neighbor.svg'), illustration);
  const { document_id: id } = session.cli('init', report);
  session.run('workspace', workDir, 'init', 'recovery.html');
  const jo = { ...user('Jo', 'reader'), documents: [id] };
  const origin = await session.start([jo], [], workDir);

  const requested = [];
  page.on('request', request => requested.push(request.url()));
  const article = page.getByRole('article', { name: 'Document' });
  const visual = article.getByRole('img', { name: 'Recovery slots', exact: true });
  const checkLease = article.locator('aside').filter({ hasText: 'Check the lease.' });
  const recordWrite = article.locator('aside').filter({ hasText: 'Record the last write.' });
  async function inspectPhone() {
    await expect(visual).toBeVisible();
    await expect.poll(() => visual.evaluate(el => [el.naturalWidth, el.naturalHeight])).toEqual([640, 180]);
    await expect(visual).toHaveAttribute('width', '640');
    await expect(visual).toHaveAttribute('height', '180');
    const { width, height } = await visual.boundingBox();
    const figure = await article.getByRole('figure').boundingBox();
    expect(width).toBeCloseTo(figure.width, 0);
    expect(width).toBeLessThan(320);
    expect(height / width).toBeCloseTo(180 / 640);
    await expect(article.getByText('Worker layout')).toBeVisible();
    await expect(article.getByText('Adjacent sketch', { exact: true })).toBeVisible();
    await expect(article.getByText('Remote sketch', { exact: true })).toBeVisible();
    await expect(article.getByRole('img')).toHaveCount(2);
    await expect(checkLease).toHaveCSS('border-top-style', 'solid');
    expect((await recordWrite.boundingBox()).y).toBeGreaterThan((await checkLease.boundingBox()).y);
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(320);
  }

  await page.setViewportSize({ width: 320, height: 700 });
  await gotoReview(page, origin);
  await signIn(page, jo);
  await page.locator('#workspace-results button[data-document-id]').filter({ hasText: 'recovery.html' }).click();
  await inspectPhone();
  expect(requested.some(url => /(?:neighbor|remote-sketch)\.svg/.test(url))).toBe(false);

  const file = info.outputPath('copy.html');
  session.run('export', report, '--html', '-o', file);
  await page.goto('about:blank');
  await context.setOffline(true);
  requested.length = 0;
  const copy = pathToFileURL(file).href;
  await page.goto(copy);
  await inspectPhone();
  await page.setViewportSize({ width: 1240, height: 800 });
  const handoff = page.getByRole('heading', { name: 'Handoff', exact: true });
  const section = await article.locator('section').filter({ has: handoff }).boundingBox();
  const heading = await handoff.boundingBox();
  expect(heading.width).toBeCloseTo(section.width, 0);
  const first = await checkLease.boundingBox();
  const last = await recordWrite.boundingBox();
  expect(last.y).toBeCloseTo(first.y, 0);
  expect(last.x).toBeGreaterThan(first.x);
  expect(last.x + last.width).toBeCloseTo(section.x + section.width, 0);
  const signal = await article.getByRole('img', { name: 'Lease signal' }).boundingBox();
  const checklist = await article.locator('aside').filter({ hasText: 'Do not reuse the old lease' }).boundingBox();
  expect(checklist.x).toBeGreaterThan(signal.x);
  expect(checklist.y).toBeLessThan(signal.y + signal.height);
  expect(signal.height / signal.width).toBeCloseTo(180 / 640);
  expect(checklist.height).toBeGreaterThan(signal.height);
  expect(requested.filter(url => url !== copy && !url.startsWith('data:'))).toEqual([]);
});
