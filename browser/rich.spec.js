const { expect } = require('@playwright/test');
const { mkdirSync, readFileSync, symlinkSync, writeFileSync } = require('node:fs');
const { dirname, join } = require('node:path');
const { pathToFileURL } = require('node:url');
const { test, user, tokenField, signIn, expectSignedOut } = require('./sharing');
const { test: openTest, gotoReview, openLive } = require('./open');
const { test: presentTest } = require('./present');
const { button, card, message } = require('./discussion');

const assets = ['img/plan.png', 'img/photo.jpg', 'img/wire.svg'];
const remote = 'https://outside.invalid/probe';
const active = `<svg xmlns="http://www.w3.org/2000/svg" onload="window.didRun=true"><image href="${remote}"/></svg>`;
const fragment = 'return worker +\r\n\t\t"Cafe\u0301"';
const source = [
  '# Café workers', '',
  '~~~mermaid', 'flowchart LR', '%% Two paths', 'A[Start] --> B{Ready?}',
  'B -->|yes| C[Run] --> D[Done]', 'B -->|no| E[Run]', 'E --> B', '~~~', '',
  '```mermaid', 'sequenceDiagram', 'participant A as App', 'A->>+B: Read',
  'Note right of B: Cached', 'B-->>-A: Result', '```', '',
  '```mermaid', 'stateDiagram-v2', 'state "In progress" as Busy', '[*] --> Busy',
  'Busy --> Failed: timeout', 'Failed --> Busy: retry', 'Busy --> [*]: done', '```', '',
  '```mermaid', 'erDiagram', 'CUSTOMER ||--o{ ORDER : places', 'CUSTOMER {',
  '  int id PK', '}', 'ORDER {', '  int customer_id FK', '}', '```', '',
  '| Worker | Cache | Action |', '| --- | --- | --- |', '| Paris | | Retry |', '',
  '```go', 'func label(worker string) string {', '\tif worker == "" {',
  `\t\t${fragment}`, '\t}', `\t${fragment}`, '}', '```', '',
  '![Plan](img/plan.png) ![Photo](img/photo.jpg) ![Panel](img/wire.svg)', '',
  '![Neighbor](wire.svg) ![Missing](missing.png) ![Active](active.svg)', '',
  `![Remote](${remote}) ![Relative](//outside.invalid/probe) ![Traversal](../img/plan.png)`, '',
  `![Inline](data:image/svg+xml;base64,${Buffer.from(active).toString('base64')})`, '',
  '```mermaid', 'graph LR', 'A --> B', 'B -->', '```', '',
  '```mermaid', 'graph LR', 'A --> B', `click A "${remote}"`, '```', '',
  '```mermaid', '%%{init: {"securityLevel":"loose"}}%%', 'graph LR', 'A --> B', '```', '',
  '```go" onmouseover="window.didRun=true', active, '```', '', active, '', 'End of design.',
].join('\r\n');
const feedback = 'Can we reuse this?\n\n```mermaid\ngraph LR\nClient --> Server\n```\n\n![Panel](img/wire.svg)\n\n' + active;
const wire = '<svg xmlns="http://www.w3.org/2000/svg" width="240" height="80" viewBox="0 0 240 80">' +
  '<rect width="240" height="80" fill="#cdeaff"/><text x="20" y="45">Worker panel</text></svg>';

async function illustrations(page, workDir) {
  mkdirSync(join(workDir, 'img'));
  // Generate actual raster files without checking in binary fixtures or adding an encoder.
  const rasters = await page.evaluate(() => ['png', 'jpeg'].map((type, i) => {
    const canvas = document.createElement('canvas');
    canvas.width = 60 + 20 * i;
    canvas.height = 40;
    const ctx = canvas.getContext('2d');
    ctx.fillStyle = i ? '#426bd3' : '#268658';
    ctx.fillRect(0, 0, canvas.width, canvas.height);
    return canvas.toDataURL(`image/${type}`).split(',')[1];
  }));
  rasters.forEach((data, i) => writeFileSync(join(workDir, assets[i]), Buffer.from(data, 'base64')));
  writeFileSync(join(workDir, 'img/wire.svg'), wire);
  writeFileSync(join(workDir, 'wire.svg'), wire.replace('Worker panel', 'Private neighbor'));
  writeFileSync(join(workDir, 'active.svg'), active);
}

// Count requests, not successful responses. A denied probe is still a failure.
async function open(page, url) {
  const context = page.context();
  const unexpected = [];
  const { origin, protocol } = new URL(url);
  function record(request) {
    const target = new URL(request.url());
    if (target.protocol === 'data:') return;
    if (protocol === 'file:') {
      if (target.href !== url) unexpected.push(request.url());
      return;
    }
    const readerPath = /^\/(?:[\w-]+\.(?:css|js)|favicon\.ico|api\/(?:document|events|login|logout|threads))?$/;
    if (target.origin !== origin || target.search || !readerPath.test(target.pathname)) unexpected.push(request.url());
  }
  context.on('request', record);
  if (protocol === 'file:') await page.goto(url);
  else await gotoReview(page, url);
  return () => {
    context.off('request', record);
    expect(unexpected).toEqual([]);
  };
}

async function design(page) {
  const doc = page.locator('#document');
  await expect(doc).toContainText('End of design.');
  const drawings = doc.locator('svg.diagram');
  await expect(drawings).toHaveCount(4);
  for (const [i, [kind, label]] of [
    [/flowchart/i, 'Done'], [/sequence/i, 'Cached'], [/state/i, 'retry'], [/entity.relationship/i, 'places'],
  ].entries()) {
    const drawing = drawings.nth(i);
    await expect(drawing).toHaveAccessibleName(kind);
    await expect(drawing.locator('text').filter({ hasText: label }).first()).toBeVisible();
  }
  await expect(drawings.first().locator('text').filter({ hasText: /^Run$/ })).toHaveCount(2);
  await expect(doc.getByRole('columnheader')).toHaveText(['Worker', 'Cache', 'Action']);
  await expect(doc.getByRole('cell')).toHaveText(['Paris', '', 'Retry']);
  await expect(doc.locator('.tok-keyword').filter({ hasText: /^return$/ })).toHaveCount(2);
  await expect(doc.locator('.document-diagram.unavailable pre:visible')).toHaveText([
    /A --> B\s+B -->/, /click A/, /securityLevel/,
  ]);
  await expect(doc.locator('.document-image.unavailable:visible')).toContainText([
    'Neighbor', 'Missing', 'Active', 'Remote', 'Relative', 'Traversal', 'Inline',
  ]);
  await expect(doc.locator('script, style, iframe, image, foreignObject, [onload], [onmouseover], svg [href], svg [data-start]')).toHaveCount(0);
  await expect(doc).not.toContainText('Worker panel');
  expect(await page.evaluate(() => window.didRun)).toBeUndefined();
}

async function images(page) {
  const pictures = page.locator('#document img:visible');
  await expect.poll(() => pictures.evaluateAll(list => list.map(img =>
    [img.alt, img.src.split(';')[0], img.naturalWidth, img.naturalHeight]))).toEqual([
    ['Plan', 'data:image/png', 60, 40], ['Photo', 'data:image/jpeg', 80, 40], ['Panel', 'data:image/svg+xml', 240, 80],
  ]);
  await expect(page.locator('#document img')).toHaveCount(3);
  expect(await pictures.evaluateAll(list => list.every(img =>
    img.width === img.naturalWidth && img.height === img.naturalHeight))).toBe(true);
}

function locationOf(quote) {
  const second = source.indexOf(quote, source.indexOf(quote) + 1);
  const start = Buffer.byteLength(source.slice(0, second));
  return { state: 'attached', start, end: start + Buffer.byteLength(quote) };
}

// Use real DOM endpoints, not source offsets. The two ends can be in different colors and lines.
async function selectLast(code, from, through = from) {
  await code.scrollIntoViewIfNeeded();
  await code.evaluate((el, [from, through]) => {
    const runs = [...el.querySelectorAll('span[data-start]')].map(span => span.firstChild);
    const first = runs.findLast(node => node.data.includes(from));
    const last = runs.findLast(node => node.data.includes(through));
    const range = new Range();
    range.setStart(first, first.data.lastIndexOf(from));
    range.setEnd(last, last.data.lastIndexOf(through) + through.length);
    const selection = getSelection();
    selection.removeAllRanges();
    selection.addRange(range);
  }, [from, through]);
}

async function projected(code, quote, key = 'active') {
  const text = quote.replaceAll('\r\n', '\n');
  const offset = (await code.textContent()).lastIndexOf(text);
  await expect.poll(() => code.evaluate((el, name) => [...(CSS.highlights.get(name) || [])].map(range => {
    if (!el.contains(range.startContainer)) return null;
    const prefix = new Range();
    prefix.selectNodeContents(el);
    prefix.setEnd(range.startContainer, range.startOffset);
    return [prefix.toString().length, range.toString(), range.getBoundingClientRect().width > 0];
  }), key)).toEqual([[offset, text, true]]);
}

test.describe('live image refresh', () => {
  test.use({ fileName: 'plan.md', assets: [['grid.svg'], { scope: 'test' }] });

  test('reuse a rendered image through a resync and peer reply, not an edit or revocation', async ({ page, session, workDir }, info) => {
    const { file, access, cli, start } = session;
    // A small drawing with enough encoded bytes to distinguish it from the discussion.
    const cells = Array.from({ length: 768 }, (_, i) =>
      `<rect x="${i % 48 * 5}" y="${Math.floor(i / 48) * 5}" width="4" height="4" fill="#426bd3"/>`);
    writeFileSync(join(workDir, 'grid.svg'), `<svg width="240" height="80">${cells.join('')}</svg>`);
    const text = 'Check the workers.\n\n![Grid](grid.svg)';
    writeFileSync(file, text);
    const { thread } = cli('comment', file, '--quote', 'workers', '--body', 'How many?');
    const commenter = user('Jo', 'commenter');
    const url = await start([commenter]);
    const endpoint = `${url}/api/document`;
    await gotoReview(page, url);
    await expect(tokenField(page)).toBeVisible();

    // The protected reader first authenticates a snapshot, then the stream's
    // initial event requests another one without any change to either file.
    const first = page.waitForResponse(endpoint);
    let reads = 0;
    const resync = page.waitForResponse(r => r.url() === endpoint && ++reads === 2);
    await signIn(page, commenter);
    const full = await first;
    expect(full.request().headers()['doct-article']).toBeUndefined();
    const key = full.headers()['doct-article'];
    expect(key).toBeTruthy();
    expect((await full.json()).html).toContain('data:image/svg+xml;base64,');
    const grid = page.locator('#document img[alt="Grid"]');
    await expect(grid).toHaveJSProperty('naturalWidth', 240);
    const original = await grid.elementHandle();

    async function reused(response) {
      expect(response.status()).toBe(200);
      expect(response.request().headers()['doct-article']).toBe(key);
      expect(response.headers()['doct-article']).toBe(key);
      const body = await response.body();
      expect(body.includes('data:image/')).toBe(false);
      expect(JSON.parse(body)).not.toHaveProperty('html');
      return (await response.request().sizes()).responseBodySize;
    }
    const initialBytes = (await full.request().sizes()).responseBodySize;
    const idleBytes = await reused(await resync);
    const note = card(page, thread.id);
    await button(note, 'Reply').click();
    await page.getByRole('textbox', { name: 'Reply' }).fill('One per worker.');
    const peer = page.waitForResponse(endpoint);
    cli('reply', file, thread.id, '--body', 'Check the grid.');
    const peerBytes = await reused(await peer);
    await info.attach('Document response body bytes', {
      body: JSON.stringify({ initialBytes, idleBytes, peerBytes }), contentType: 'application/json',
    });
    expect(initialBytes).toBeGreaterThan(40000);
    for (const bytes of [idleBytes, peerBytes]) {
      expect(bytes).toBeGreaterThan(0);
      expect(bytes).toBeLessThan(initialBytes / 10);
    }
    await expect(note).toContainText('Check the grid.');
    expect(await original.evaluate(img => img.isConnected && img.naturalWidth === 240)).toBe(true);
    await button(page, 'Post reply').click();
    await expect(note).toContainText('One per worker.');

    const edited = page.waitForResponse(async r => r.url() === endpoint && (await r.json()).markdown.includes('Revised'));
    writeFileSync(file, text.replace('Grid', 'Revised'));
    const changed = await edited;
    expect(changed.request().headers()['doct-article']).toBe(key);
    const nextKey = changed.headers()['doct-article'];
    expect(nextKey).toBeTruthy();
    expect(nextKey).not.toBe(key);
    expect((await changed.json()).html).toContain('data:image/svg+xml;base64,');
    await expect(page.locator('#document img[alt="Revised"]')).toHaveJSProperty('naturalWidth', 240);
    await expect(grid).toHaveCount(0);

    const revoked = page.waitForResponse(r => r.url() === endpoint && r.status() === 401);
    writeFileSync(access, '{}');
    const denied = await revoked;
    expect(denied.request().headers()['doct-article']).toBe(nextKey);
    expect(denied.headers()['doct-article']).toBeUndefined();
    await expectSignedOut(page);
    await expect(page.locator('#document img')).toHaveCount(0);

    // The reader clears the view on 401 without consuming the body. Read it
    // independently with the same revoked cookie and conditional header.
    const probe = await page.request.get(endpoint, {
      headers: { 'Doct-Article': nextKey }, ignoreHTTPSErrors: true, maxRedirects: 0,
    });
    expect(probe.status()).toBe(401);
    expect(probe.headers()['doct-article']).toBeUndefined();
    expect((await probe.body()).includes('data:image/')).toBe(false);
    expect(await probe.json()).toEqual({ error: 'authentication required' });
  });
});

for (const { change, granted, width, edited } of [
  { change: 'replace an image on unchanged source', granted: true, width: 120 },
  { change: 'remove an image on unchanged source', granted: true, width: 0 },
  { change: 'grant an image on unchanged source', granted: false, width: 240 },
  { change: 'grant an image on edited source', granted: false, width: 240, edited: true },
]) {
  openTest(`renew image grants after restart: ${change}`, async ({ page, session, workDir }) => {
    const { file, start, stop } = session;
    const image = join(workDir, 'wire.svg');
    const assets = ['wire.svg'];
    const text = `Check **workers**. ![Remote](${remote})`;
    const illustrated = `${text}\n\n![Panel](wire.svg)`;
    writeFileSync(file, edited ? text : illustrated);
    writeFileSync(image, wire);
    const url = await start(undefined, file, granted ? assets : []);
    const initial = page.waitForResponse(`${url}/api/document`);
    const checkRequests = await open(page, url);
    const originalKey = (await initial).headers()['doct-article'];
    expect(originalKey).toBeTruthy();
    const connection = page.locator('#connection');
    const panel = page.locator('#document img[alt="Panel"]');
    await expect(connection).toHaveText('Live');
    if (granted) await expect(panel).toHaveJSProperty('naturalWidth', 240);
    else {
      await expect(page.locator('#document img')).toHaveCount(0);
      if (!edited) await expect(page.locator('#document')).toContainText('Panel');
    }
    await page.locator('#document strong').dblclick();
    await button(page, 'Comment').click();
    const draft = page.getByRole('textbox', { name: 'Comment' });
    await draft.fill('Which worker?');

    await stop();
    await expect(connection).not.toHaveText('Live');
    if (edited) writeFileSync(file, illustrated);
    if (granted && width) writeFileSync(image, wire.replace('width="240"', `width="${width}"`));
    const reconnect = page.waitForResponse(`${url}/api/document`);
    expect(await start(new URL(url).host, file, width ? assets : [])).toBe(url);
    await expect(connection).toHaveText('Live', { timeout: 15000 });
    const fresh = await reconnect;
    expect(fresh.request().headers()['doct-article']).toBe(originalKey);
    expect(fresh.headers()['doct-article']).toBeTruthy();
    expect(fresh.headers()['doct-article']).not.toBe(originalKey);
    expect((await fresh.json()).html.includes('data:image/svg+xml;base64,')).toBe(!!width);
    await expect(draft).toHaveValue('Which worker?');
    await expect(button(page, 'Post comment')).toBeDisabled();
    if (width) await expect(panel).toHaveJSProperty('naturalWidth', width);
    else {
      await expect(page.locator('#document img')).toHaveCount(0);
      await expect(page.locator('#document')).toContainText('Panel');
    }
    await page.locator('#document strong').dblclick();
    await button(page, 'Use selection').click();
    await expect(button(page, 'Post comment')).toBeEnabled();
    checkRequests();
  });
}

for (const example of [
  { language: 'go', source: 'return worker', quote: 'return', image: 'plan.png', width: 320, height: 1600 },
  { language: 'mermaid', source: 'flowchart LR\nClient --> Server', quote: 'Server', image: 'route.svg', width: 1, height: 1024 },
]) {
  const { language, source, quote, image, width, height } = example;
  openTest(`keep linked ${language} source in view as a tall image loads`, { tag: '@journey' }, async ({ page, session, workDir }) => {
    const { file, start, cli } = session;
    if (image.endsWith('.png')) {
      const png = await page.evaluate(([w, h]) => {
        const canvas = document.createElement('canvas');
        canvas.width = w;
        canvas.height = h;
        canvas.getContext('2d').fillRect(0, 0, w, h);
        return canvas.toDataURL().split(',')[1];
      }, [width, height]);
      writeFileSync(join(workDir, image), Buffer.from(png, 'base64'));
    } else {
      writeFileSync(join(workDir, image), `<svg viewBox="0 0 ${width} ${height}"><rect width="1" height="100"/></svg>`);
    }
    writeFileSync(file, `![The full route from the client to the worker](${image})\n\n~~~${language}\n${source}\n~~~`);
    const { thread } = cli('comment', file, '--quote', quote, '--body', 'Check this step');
    const url = await start(undefined, file, [image]);
    await openLive(page, `${url}/#thread-${thread.id}`);
    await expect(card(page, thread.id)).toHaveAttribute('aria-current', 'true');
    const img = page.locator('#document img');
    expect(await img.evaluate(async el => {
      await el.decode();
      return [el.naturalWidth, el.naturalHeight];
    })).toEqual([width, height]);
    await projected(page.locator('#document pre code'), quote);
    const bounds = await page.evaluate(() => {
      const [range] = CSS.highlights.get('active');
      const rect = range.getBoundingClientRect();
      return { top: rect.top, bottom: rect.bottom, bar: document.querySelector('.bar').getBoundingClientRect().bottom };
    });
    expect(bounds.top).toBeGreaterThanOrEqual(bounds.bar);
    expect(bounds.bottom).toBeLessThanOrEqual(page.viewportSize().height);
    const box = await img.boundingBox();
    expect(box.width).toBeCloseTo(width, 1);
    expect(box.height).toBeCloseTo(height, 1);

    if (width > 1) {
      await page.setViewportSize({ width: 320, height: 640 });
      const scaled = await img.boundingBox();
      expect(scaled.width).toBeLessThan(width);
      expect(scaled.height).toBeCloseTo(scaled.width * height / width, 0);
    }
  });
}

test.describe('phone passage navigation', () => {
  test.use({ fileName: 'plan.md', viewport: { width: 360, height: 720 }, hasTouch: true });

  for (const offline of [false, true]) {
    test(`reveal the whole highlighted code phrase ${offline ? 'offline' : 'live'}`, { tag: '@journey' }, async ({ page, session }, info) => {
      const { file, cli, run, start } = session;
      const phrase = 'return policy.AllowDelete';
      const wide = `return policy.${'Check'.repeat(20)}`;
      const tall = `return policy.AllowEdit\n}\n${'// More context\n'.repeat(50)}// End`;
      const prefix = `if ${'condition && '.repeat(10)}ready { `;
      writeFileSync(file, [
        '~~~go', `${prefix}${phrase} } // ${'more '.repeat(30)}`, `${prefix}${wide} }`, `${prefix}${tall}`, '~~~',
      ].join('\n'));
      const comment = quote => cli('comment', file, '--quote', quote, '--body', 'Check this decision').thread;
      const short = comment(phrase);
      const long = comment(wide);
      const multiline = comment(tall);
      if (offline) {
        const html = info.outputPath('review.html');
        run('export', file, '--html', '--with-discussions', '-o', html);
        await page.goto(pathToFileURL(html).href);
      } else {
        await openLive(page, await start());
      }

      const code = page.locator('#document pre');
      for (const [thread, fromEnd] of [[short, false], [short, true], [long, false], [multiline, false]]) {
        await code.evaluate((el, end) => { el.scrollLeft = end ? el.scrollWidth : 0; }, fromEnd);
        const link = offline
          ? button(page.locator('#threads .card').filter({ hasText: thread.anchor.quote }), 'Show passage')
          : card(page, thread.id).locator(`a[href="#thread-${thread.id}"]`);
        await link.tap();
        const bounds = await code.evaluate((el, offline) => {
          const marks = el.querySelectorAll('mark.active');
          const range = offline ? new Range() : [...CSS.highlights.get('active')][0];
          if (offline) {
            range.setStartBefore(marks[0]);
            range.setEndAfter(marks[marks.length - 1]);
          }
          const first = range.getClientRects()[0];
          // Later lines start at column zero and end before the first line's phrase.
          const right = range.getBoundingClientRect().right;
          const left = el.getBoundingClientRect().left + el.clientLeft;
          return { text: range.toString(), left: first.left - left, top: first.top, bottom: first.bottom,
            bar: document.querySelector('.bar').getBoundingClientRect().bottom, x: scrollX,
            right: left + el.clientWidth - right, firstRight: left + el.clientWidth - first.right };
        }, offline);
        expect(bounds.text).toBe(thread.anchor.quote);
        expect(bounds.x).toBe(0);
        expect(bounds.top).toBeGreaterThanOrEqual(bounds.bar);
        expect(bounds.bottom).toBeLessThanOrEqual(page.viewportSize().height);
        expect(bounds.left).toBeGreaterThanOrEqual(-0.5);
        expect(thread === long ? bounds.firstRight : bounds.right).toBeGreaterThanOrEqual(-0.5);
      }
    });
  }
});

openTest('show the first mapped word of a discussion spanning a tall illustration', { tag: '@journey' }, async ({ page, session, workDir }) => {
  const { file, start, cli } = session;
  writeFileSync(join(workDir, 'plan.svg'), '<svg width="320" height="1600"><rect width="320" height="1600"/></svg>');
  const image = '![Plan](plan.svg)';
  const code = `~~~go\n${'x'.repeat(112)}; return\n~~~\n\n${image}`;
  const table = `| Name | Role |\n| --- | --- |\n| ${'W'.repeat(120)} | Worker |\n\n${image}`;
  const inline = `**Before** ${image}`;
  writeFileSync(file, [code, table, inline].join('\n\n'));
  const discuss = (block, word) => {
    const quote = block.slice(block.indexOf(word), block.indexOf('Plan') + 'Plan'.length);
    return cli('comment', file, '--quote', quote, '--body', `Check ${word}`).thread;
  };
  const linked = discuss(code, 'return');
  const cell = discuss(table, 'Worker');
  const prose = discuss(inline, 'Before');
  const url = await start(undefined, file, ['plan.svg']);
  await openLive(page, `${url}/#thread-${linked.id}`);
  await expect(page.locator('#document img').first()).toHaveJSProperty('naturalHeight', 1600);

  for (const [thread, selector, word] of [
    [linked, 'pre .tok-keyword', 'return'],
    [cell, 'td:last-child span', 'Worker'],
    [prose, 'strong span', 'Before'],
  ]) {
    const note = card(page, thread.id);
    if (thread !== linked) await note.locator(`a[href="#thread-${thread.id}"]`).press('Enter');
    await expect(note).toHaveAttribute('aria-current', 'true');
    const first = page.locator(`#document ${selector}`);
    await expect(first).toHaveText(word);
    expect(await first.evaluate(el => el.contains([...CSS.highlights.get('active')][0].startContainer))).toBe(true);
    await expect(first).toBeInViewport({ ratio: 1 });
    const bar = await page.locator('.bar').boundingBox();
    expect(Math.round((await first.boundingBox()).y)).toBeGreaterThanOrEqual(bar.y + bar.height);
  }
});

for (const viewport of [{ width: 1440, height: 1000 }, { width: 360, height: 720 }]) {
  openTest(`keep the Next unread reply visible when diagram source opens at ${viewport.width}px`,
    { tag: '@journey' }, async ({ page, session }) => {
      const { file, cli, start } = session;
      await page.setViewportSize(viewport);
      const edge = 'Client --> Server';
      writeFileSync(file, `${'Earlier notes.\n\n'.repeat(20)}\`\`\`mermaid\nflowchart LR\n${edge}\n\`\`\`\n`);
      const { thread } = cli('comment', file, '--quote', edge, '--body', 'Check the route');
      cli('reply', file, thread.id, '--body', 'First hop');
      const latest = cli('reply', file, thread.id, '--body', 'Second hop').thread.messages.at(-1);
      await openLive(page, await start());
      const note = card(page, thread.id);
      const reply = message(note, latest.id);
      const code = page.locator('#document details code');
      await expect(code).toBeHidden();

      await button(page, 'Next unread').press('Enter');
      await expect(reply).toBeFocused();
      await expect(reply).toHaveAttribute('aria-current', 'true');
      await projected(code, edge);
      await expect(reply).toBeInViewport({ ratio: 1 });
      const heading = await page.locator('.rail-heading').boundingBox();
      expect((await reply.boundingBox()).y).toBeGreaterThanOrEqual(heading.y + heading.height);

      // On a phone the passage and reply share one scroll position.
      if (viewport.width === 360) await note.getByRole('link').press('Enter');
      await expect(code).toBeInViewport({ ratio: 1 });
    });
}

test.describe('diagram discussion navigation', () => {
  test.use({ fileName: 'plan.md' });

  function discussions({ file, cli }) {
    const diagram = edge => `\`\`\`mermaid\nflowchart LR\n${edge}\n\`\`\``;
    const passage = ['Follow the request.', diagram('Client --> Proxy'), diagram('Proxy --> Server'),
      'End of request.'].join('\n\n');
    const text = [diagram('Probe --> Monitor'), passage, diagram('Cache --> Store')].join('\n\n');
    writeFileSync(file, text);
    const comment = (quote, body) => cli('comment', file, '--quote', quote, '--body', body).thread;
    const whole = comment(passage, 'Both hops');
    // Every piece of this shorter discussion is shared with the first one.
    const short = comment(passage.slice(0, passage.indexOf('Proxy') + 'Proxy'.length), 'First hop');
    const later = comment(text.slice(text.indexOf('Server'), text.indexOf('Store') + 'Store'.length), 'Storage path');
    comment('Probe', 'Unrelated check');
    return { whole, short, later };
  }

  async function sources(page, ...edges) {
    await expect(page.locator('#document details[open] code')).toHaveText(edges.map(edge => `flowchart LR\n${edge}`));
  }

  async function collapse(page) {
    for (const summary of (await page.locator('#document details[open] summary').all()).reverse()) {
      await summary.press('Enter');
    }
  }

  test('follow live links and overlapping highlights across diagrams', { tag: '@journey' }, async ({ page, session }) => {
    const { whole, short, later } = discussions(session);
    const url = await session.start();
    await openLive(page, `${url}/#thread-${whole.id}`);
    const note = card(page, whole.id);
    await expect(note).toHaveAttribute('aria-current', 'true');
    await sources(page, 'Client --> Proxy', 'Proxy --> Server');

    await collapse(page);
    session.cli('reply', session.file, whole.id, '--body', 'A background reply');
    await expect(note).toContainText('A background reply');
    await sources(page);
    await note.locator(`a[href="#thread-${whole.id}"]`).press('Enter');
    await sources(page, 'Client --> Proxy', 'Proxy --> Server');

    await collapse(page);
    await page.locator('#document p span').first().click();
    const chooser = page.getByRole('dialog', { name: 'Overlapping highlights' });
    await chooser.getByRole('button', { name: /^#2\b/ }).click();
    await expect(card(page, short.id)).toHaveAttribute('aria-current', 'true');
    await sources(page, 'Client --> Proxy');
    await collapse(page);
    await card(page, later.id).locator(`a[href="#thread-${later.id}"]`).click();
    await sources(page, 'Proxy --> Server', 'Cache --> Store');
  });

  test('follow overlapping passages and step between diagrams offline', { tag: '@journey' }, async ({ page, context, session }, info) => {
    discussions(session);
    const html = info.outputPath('review.html');
    session.run('export', session.file, '--html', '--with-discussions', '-o', html);
    await context.setOffline(true);
    await page.goto(pathToFileURL(html).href);
    const first = page.locator('#document p mark').first();
    const short = page.locator('#threads .card').filter({ hasText: 'First hop' });
    const show = button(short, 'Show passage');
    await expect(show).toBeVisible();
    await sources(page);
    for (let i = 0; i < 2; i++) {
      await show.press('Enter');
      await expect(first).toBeFocused();
      await sources(page, 'Client --> Proxy');
      await collapse(page);
    }
    await button(page, 'Next thread').click();
    await expect(page.locator('#threads .card[aria-current=true]')).toContainText('Storage path');
    await sources(page, 'Proxy --> Server', 'Cache --> Store');
    await collapse(page);
    await first.press('Enter');
    await sources(page, 'Client --> Proxy', 'Proxy --> Server');
    await collapse(page);
    await first.click();
    await expect(short).toHaveAttribute('aria-current', 'true');
    await sources(page, 'Client --> Proxy');
  });
});

// Exercise the macOS-style temporary directory alias even on Linux. The
// worker owns the parent and removes the link when it removes the binary.
const protectedTest = test.extend({
  privateRoot: [async ({ binary }, use) => {
    const alias = join(dirname(binary), 'tmp');
    symlinkSync('.', alias);
    await use(alias);
  }, { scope: 'worker' }],
});

test.describe('illustrated Markdown', () => {
  test.use({ fileName: 'plan.md', assets: [assets, { scope: 'test' }] });

  test('restore a colored token, reattach across lines and follow diagram source offline', { tag: '@journey' }, async ({ page, context, session, workDir }) => {
    const { file, start, run, cli } = session;
    await illustrations(page, workDir);
    writeFileSync(file, source);
    const url = await start();
    const checkLive = await open(page, url);
    await design(page);
    await images(page);
    await page.getByLabel('Author', { exact: true }).fill('Sam');
    await button(page, 'Save name').click();
    const code = page.locator('#document pre code').filter({ hasText: 'return worker' });
    const keywords = code.locator('.tok-keyword').filter({ hasText: /^return$/ });
    await keywords.nth(1).dblclick();
    await button(page, 'Comment').click();
    await page.locator('#message').fill(feedback);
    await page.reload();
    await button(page, 'Restore draft').click();
    await projected(code, 'return', 'draft');
    await button(page, 'Post comment').click();
    await expect(page.locator('#threads .message-body')).toContainText('Client --> Server');
    await expect(page.locator('#threads .message-body :is(img, svg, script)')).toHaveCount(0);
    const [thread] = cli('threads', file).threads;
    expect(thread).toMatchObject({ original_quote: 'return', location: locationOf('return') });
    await selectLast(code, 'return', '"Cafe\u0301"');
    await expect(button(page, 'Comment')).toBeVisible();
    const note = card(page, thread.id);
    await button(note, 'Reattach').click();
    const placement = page.getByRole('dialog', { name: 'Reattach thread' });
    await placement.getByRole('radio', { name: 'Current selection' }).check();
    await button(placement, 'Attach selected match').click();
    await expect(note.locator('blockquote').first()).toHaveText(fragment);
    expect(cli('thread', file, thread.id).thread).toMatchObject({
      original_quote: 'return', anchor: { quote: fragment }, location: locationOf(fragment),
    });

    const flow = page.locator('#document .document-diagram').first();
    const toggle = flow.locator('summary');
    const statements = flow.locator('details code');
    await toggle.press('Enter');
    await expect(statements).toContainText('%% Two paths');
    await selectLast(statements, 'Run');
    await button(page, 'Comment').click();
    await page.locator('#message').fill('What stops this loop?');
    await button(page, 'Post comment').click();
    await expect(page.locator('#threads')).toContainText('What stops this loop?');
    const loop = cli('threads', file).threads.find(t => t.id !== thread.id);
    expect(loop).toMatchObject({ original_quote: 'Run', location: locationOf('Run') });
    await note.locator(`a[href="#thread-${thread.id}"]`).click();
    await page.reload();
    await expect(note).toHaveAttribute('aria-current', 'true');
    await projected(code, fragment);
    if (await statements.isVisible()) await toggle.press('Enter');
    await expect(statements).toBeHidden();
    await card(page, loop.id).locator(`a[href="#thread-${loop.id}"]`).click();
    await expect(statements).toBeInViewport();
    await projected(statements, 'Run');
    expect(await page.evaluate(() => window.didRun)).toBeUndefined();
    checkLive();
    await page.goto('about:blank');

    const copy = join(workDir, 'recipient');
    mkdirSync(copy);
    const html = join(copy, 'design.html');
    run('export', file, '--html', '--with-discussions', '-o', html, ...assets.flatMap(path => ['--asset', path]));
    await context.setOffline(true);
    const checkFile = await open(page, pathToFileURL(html).href);
    await design(page);
    await images(page);
    const notes = page.locator('#threads .card');
    await expect(notes.locator('.comment :is(svg, img, script)')).toHaveCount(0);
    await button(notes.filter({ hasText: 'Client --> Server' }), 'Show passage').press('Enter');
    await expect(keywords.first().locator('mark')).toHaveCount(0);
    await expect(keywords.last().locator('mark')).toBeFocused();
    await expect(code.locator('mark').first()).toHaveAttribute('data-offset', String(locationOf(fragment).start));
    expect((await code.locator('mark.active').allTextContents()).join('')).toBe(fragment.replace('\r\n', ''));
    if (await statements.isVisible()) await toggle.press('Enter');
    await button(notes.filter({ hasText: 'What stops this loop?' }), 'Show passage').click();
    const mark = statements.locator('mark');
    await expect(mark).toBeFocused();
    await expect(mark).toBeInViewport();
    await expect(mark).toHaveText('Run');
    await expect(mark).toHaveAttribute('data-offset', String(locationOf('Run').start));
    await expect(flow.locator('svg mark')).toHaveCount(0);
    expect(readFileSync(file, 'utf8')).toBe(source);
    checkFile();
  });

  protectedTest('show only the admitted snapshot to a signed-in reader', { tag: '@journey' }, async ({ page, session, workDir }) => {
    await illustrations(page, workDir);
    writeFileSync(session.file, source);
    const reader = user('Jo', 'reader');
    const check = await open(page, await session.start([reader]));
    await expect(tokenField(page)).toBeVisible();
    await expect(page.locator('#document')).toBeEmpty();
    await signIn(page, reader);
    await design(page);
    await images(page);
    writeFileSync(join(workDir, 'img/wire.svg'), active);
    await page.reload();
    await images(page);
    await button(page, 'Sign out').click();
    await expectSignedOut(page);
    await expect(page.locator('#document img, #document svg')).toHaveCount(0);
    const fresh = page.waitForResponse('**/api/document');
    await signIn(page, reader);
    expect((await fresh).request().headers()['doct-article']).toBeUndefined();
    await images(page);
    await button(page, 'Sign out').click();
    await expectSignedOut(page);
    check();
  });
});

presentTest('present a design and resume without inheriting its illustrations', { tag: '@journey' }, async ({ page, presentation, workDir }) => {
  await illustrations(page, workDir);
  const file = join(workDir, 'design.md');
  const ready = await presentation.present(source, { file, assets });
  const check = await open(page, ready.url);
  await expect(page.locator('#review-title')).toHaveText(ready.title);
  await design(page);
  await images(page);
  check();
  await page.goto('about:blank');
  await presentation.stop();
  const resumed = await presentation.resume(ready.review_id);
  expect(resumed).toMatchObject({ document_id: ready.document_id, revision: ready.revision });
  const checkResume = await open(page, resumed.url);
  await design(page);
  await expect(page.locator('#document img')).toHaveCount(0);
  await expect(page.locator('#document .document-image.unavailable:visible')).toContainText(['Plan', 'Photo', 'Panel']);
  checkResume();
});
