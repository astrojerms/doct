const { expect } = require('@playwright/test');
const { execFileSync, spawn } = require('node:child_process');
const { once } = require('node:events');
const { readFileSync, renameSync, writeFileSync } = require('node:fs');
const { request } = require('node:https');
const { join } = require('node:path');
const { createInterface } = require('node:readline');
const { button, card, expand, useTool } = require('./discussion');
const { gotoReview } = require('./open');
const { coverNote, items, message, note, preview, submissionID, submit } = require('./present');
const { test: base, user, signIn, tokenField, expectReviewCleared, expectSignedOut } = require('./sharing');

const test = base.extend({
  protectedReview: async ({ tools, workDir }, use) => {
    const home = join(workDir, 'profile');
    const env = { ...process.env, HOME: home, XDG_CONFIG_HOME: home,
      DOCT_AUTHOR: undefined, DOCT_TOKEN: undefined, DOCT_ORIGIN: undefined };
    const cli = (...args) => JSON.parse(execFileSync(tools.binary, [...args, '--json'], { env, timeout: 10000 }));
    const path = join(workDir, 'phone-report.html');
    const access = join(tools.dir, `${workDir.split('/').at(-1)}.json`);
    const source = '<h1>Queue report</h1>\n<p>One worker waits. Café: <strong>worker</strong> owns its writes.</p>\n';
    let server, lines, protectedMode;
    function start(users, { wait = true, content = source, assets = {} } = {}) {
      protectedMode = Boolean(users);
      writeFileSync(path, content);
      if (protectedMode) writeFileSync(access, JSON.stringify({ users }), { mode: 0o600 });
      for (const [name, bytes] of Object.entries(assets)) writeFileSync(join(workDir, name), bytes);
      return launch(['present', path, ...Object.keys(assets).map(name => `--asset=${name}`)], '127.0.0.1:0', wait);
    }
    async function resume(ready) {
      await stop();
      const reopened = await launch(['resume', ready.review_id], `127.0.0.1:${new URL(ready.url).port}`, true);
      expect(reopened).toMatchObject({ url: ready.url, review_id: ready.review_id });
      return reopened;
    }
    async function launch(command, addr, wait) {
      const tls = protectedMode ? ['--public-host', 'localhost', '--access', access, '--cert', tools.cert, '--key', tools.key] : [];
      server = spawn(tools.binary, [...command, ...(wait ? ['--wait'] : []), '--json', '--addr', addr, ...tls],
        { env, stdio: ['ignore', 'pipe', 'inherit'] });
      lines = createInterface({ input: server.stdout })[Symbol.asyncIterator]();
      const ready = await next();
      expect(ready.event).toBe('review.ready');
      expect(ready.url).toMatch(protectedMode ? /^https:\/\/localhost:\d+$/ : /^http:\/\/127\.0\.0\.1:\d+$/);
      if (protectedMode) expect(ready.tui).toBeUndefined();
      return ready;
    }
    async function next() {
      const timer = setTimeout(() => server.kill('SIGKILL'), 10000);
      try {
        const line = await lines.next();
        expect(line.done).toBe(false);
        return JSON.parse(line.value);
      } finally {
        clearTimeout(timer);
      }
    }
    async function stop() {
      if (server && server.exitCode === null && server.signalCode === null) {
        const exited = once(server, 'exit');
        const timer = setTimeout(() => server.kill('SIGKILL'), 5000);
        try {
          server.kill('SIGINT');
          const [code, signal] = await exited;
          // --wait exits normally after finish, or 130 when interrupted.
          expect([0, 130], `presentation stopped by ${signal}`).toContain(code);
        } finally {
          clearTimeout(timer);
        }
      }
    }
    try {
      await use({ start, resume, next, cli, path, source, ca: readFileSync(tools.cert) });
    } finally {
      await stop();
    }
  },
});

test.use({ viewport: { width: 360, height: 720 }, hasTouch: true });

async function openComments(page, input = 'touch') {
  const comments = page.locator('#toggle-threads');
  if (await comments.getAttribute('aria-expanded') !== 'true') {
    if (input === 'keyboard') await comments.press('Enter');
    else await comments.tap();
  }
}

test('review an exact HTML paragraph by keyboard, then return to reading after a reply @journey', async ({ page, protectedReview }, info) => {
  const { start, next, cli, path } = protectedReview;
  const quote = 'The <strong>worker</strong> owns the retry.';
  const paragraph = `<p>${quote}</p>`;
  const spacer = '<p>Keep the recovery step in the journal.</p>'.repeat(22);
  const content = `<h1>Recovery field guide</h1>${paragraph}${spacer}` +
    `<details><summary>Interrupted work</summary>${paragraph}</details>${spacer}`;
  await page.setViewportSize({ width: 1240, height: 820 });
  const ready = await start(null, { content });
  await gotoReview(page, ready.url);
  await expect(page.locator('#connection')).toHaveText('Live');
  const report = page.getByRole('article', { name: 'Document' });
  const heading = report.getByRole('heading', { name: 'Recovery field guide' });
  const details = report.locator('details');
  const target = details.locator('p');
  const comments = page.locator('#toggle-threads');
  const close = page.locator('#close-discussion');
  await expect(heading).toBeInViewport();
  await expect(page.locator('#threads')).toBeHidden();
  await expect(comments).toHaveAttribute('aria-expanded', 'false');
  await page.screenshot({ path: info.outputPath('html-reader-desktop.png') });

  await useTool(page, 'Comment on passage');
  const matches = page.locator('#results button').filter({ hasText: 'The worker owns the retry.' });
  await expect(matches).toHaveCount(2);
  await matches.last().press('Enter');
  await expect(details).toHaveJSProperty('open', true);
  await expect(message(page)).toBeFocused();
  await expect(target).toBeInViewport();
  await expect(page.locator('#composer blockquote')).toHaveJSProperty('textContent', quote);
  const body = 'Is this still true after the lease expires?';
  await message(page).fill(body);
  await page.screenshot({ path: info.outputPath('html-reader-composer.png') });
  await button(page, 'Queue comment').press('Enter');
  expect(cli('feedback', ready.review_id).events).toEqual([]);
  await useTool(page, 'Review & send');
  const receipt = await submit(page);
  const [id] = receipt.thread_ids;
  const offset = Buffer.from(content).lastIndexOf(quote);
  expect(await next()).toMatchObject({
    event: 'review.submitted', revision: ready.revision,
    comments: [{ thread_id: id, quote, start: offset, end: offset + Buffer.byteLength(quote), body }],
  });

  if (await close.isVisible()) await close.press('Enter');
  await report.focus();
  await expect(report).toBeFocused();
  const reading = await page.evaluate(() => scrollY);
  const inspected = cli('thread', path, id);
  const reply = 'The next owner takes over after the lease expires.';
  cli('reply', path, id, '--revision', inspected.revision, '--guard', inspected.thread.controls[0].guard,
    '--author', 'Agent', '--body', reply);
  await expect(comments).toHaveAttribute('data-unread', '1');
  await expect(page.locator('#threads')).toBeHidden();
  await expect(report).toBeFocused();
  expect(await page.evaluate(() => scrollY)).toBe(reading);
  await comments.press('Enter');
  await expect(card(page, id).locator('.message-body')).toHaveText([body, reply]);
  await close.press('Enter');
  await expect(page.locator('#threads')).toBeHidden();
  await expect(comments).toBeFocused();
});

test('protected HTML renders admitted visual content without requesting authored URLs @journey', async ({ page, protectedReview }, info) => {
  const jo = user('Jo', 'reader');
  const image = '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 640 180">' +
    '<title>Worker slots</title><rect x="0" y="0" width="640" height="180" fill="#e6e8ff"/>' +
    '<g fill="#3837a1"><rect x="20" y="20" width="160" height="140" rx="9"/>' +
    '<rect x="460" y="20" width="160" height="140" rx="9"/></g></svg>';
  const ready = await protectedReview.start([jo], {
    wait: false,
    content: `<h1>Worker recovery</h1>
      <figure data-doct-layout="wide">${image}<figcaption>The middle slot is empty.</figcaption></figure>
      <section data-doct-layout="columns"><aside data-doct-layout="callout"><p>Observed: A and C</p></aside>
        <aside><p>Desired: A, B, and C</p></aside></section>
      <figure><img src="allowed.svg" alt="Granted worker slots"></figure>
      <figure><img src="not-granted.svg" alt="No grant for this diagram"><figcaption>Use the caption when unavailable.</figcaption></figure>
      <img src="https://example.invalid/remote-diagram.svg" alt="Remote diagram">`,
    assets: { 'allowed.svg': image },
  });
  const requested = [];
  page.on('request', req => requested.push(req.url()));
  await page.setViewportSize({ width: 320, height: 640 });
  await gotoReview(page, ready.url);
  await signIn(page, jo);
  const report = page.getByRole('article', { name: 'Document' });
  for (const name of ['Worker slots', 'Granted worker slots']) {
    const visual = report.getByRole('img', { name, exact: true });
    await expect(visual).toBeVisible();
    await expect.poll(() => visual.evaluate(el => el.naturalWidth)).toBe(640);
  }
  await expect(report.locator('svg')).toHaveCount(0);
  await expect(report.getByText('The middle slot is empty.')).toBeVisible();
  await expect(report.getByText('Use the caption when unavailable.')).toBeVisible();
  await expect(report.getByRole('img')).toHaveCount(2);
  expect(requested.some(url => /(?:not-granted|remote-diagram|allowed)\.svg/.test(url))).toBe(false);
  const columns = report.locator('.doct-html-columns > aside');
  expect(await columns.nth(1).evaluate(el => el.offsetTop)).toBeGreaterThan(await columns.nth(0).evaluate(el => el.offsetTop));
  await expect.poll(() => page.evaluate(() => document.documentElement.scrollWidth)).toBe(320);
  await page.screenshot({ path: info.outputPath('reconciler-visual-mobile.png') });
  await page.setViewportSize({ width: 1240, height: 820 });
  expect(await columns.nth(1).evaluate(el => el.offsetTop)).toBe(await columns.nth(0).evaluate(el => el.offsetTop));

  const resumed = await protectedReview.resume(ready);
  expect(resumed.revision).toBe(ready.revision);
  await gotoReview(page, resumed.url);
  await signIn(page, jo);
  await expect(report.getByRole('img', { name: 'Worker slots', exact: true })).toBeVisible();
  await expect(report.getByRole('img', { name: 'Granted worker slots' })).toHaveCount(0);
  await expect(report.getByText('Granted worker slots', { exact: true })).toBeVisible();
});

test('a protected HTML reader opens on the document without enabled comment actions @journey', async ({ page, protectedReview }, info) => {
  const jo = user('Jo', 'reader');
  const ready = await protectedReview.start([jo], { wait: false, content:
    '<h1>Recovery field guide</h1><nav data-doct-outline><a href="#retry">Retry policy</a></nav>' +
    '<aside>Check the lease before retrying.</aside>' +
    '<details id="retry"><summary>Interrupted work</summary><p>Look up the previous write.</p></details>' });
  await page.setViewportSize({ width: 320, height: 640 });
  await gotoReview(page, ready.url);
  await signIn(page, jo);
  const report = page.getByRole('article', { name: 'Document' });
  await expect(report.getByRole('heading', { name: 'Recovery field guide' })).toBeInViewport();
  await expect(page.locator('#threads')).toBeHidden();
  await expect(page.locator('#preview-review')).toBeHidden();
  await expect(page.locator('#comment-passage')).toBeHidden();
  await expect(page.locator('#finish-review')).toBeHidden();
  await expect(page.locator('#round')).toBeHidden();
  await expect.poll(() => page.evaluate(() => document.documentElement.scrollWidth)).toBe(320);
  await page.screenshot({ path: info.outputPath('html-reader-protected.png') });

  await useTool(page, 'Comparison pass', 'touch');
  await expect(page.getByRole('region', { name: 'Review pass' })).toBeVisible();
  await page.locator('#round > summary').press('Enter');
  await expect(page.locator('#review-tools > summary')).toBeFocused();

  await useTool(page, 'Outline', 'touch');
  await button(page.locator('#results'), 'Retry policy').tap();
  await expect(report.locator('details')).toHaveJSProperty('open', true);
  await expect(report.getByText('Look up the previous write.')).toBeInViewport();
  await expect(page.locator('#threads')).toBeHidden();
});

for (const [width, height] of [[360, 400], [1024, 500]]) test(`close a long protected HTML discussion from a short touch viewport at ${width}×${height} @journey`, async ({ page, protectedReview }) => {
  const { start, cli, path } = protectedReview;
  const jo = user('Jo', 'reader');
  const quote = 'Confirm the lease.';
  const spacer = '<p>Record the recovery checkpoint before retrying.</p>'.repeat(22);
  const ready = await start([jo], { wait: false, content:
    `<h1>Recovery field guide</h1>${spacer}<p>${quote}</p>${spacer}` });
  const body = 'Check who owns the retry before starting another write.\n\n'.repeat(20).trim();
  const { thread } = cli('comment', path, '--quote', quote, '--author', 'Agent', '--body', body);

  await page.setViewportSize({ width, height });
  await gotoReview(page, ready.url);
  await signIn(page, jo);

  const passage = page.getByRole('article', { name: 'Document' }).getByText(quote, { exact: true });
  await passage.scrollIntoViewIfNeeded();
  const reading = await page.evaluate(() => scrollY);
  expect(reading).toBeGreaterThan(400);
  await passage.tap();

  const rail = page.locator('#threads');
  await expect(rail).toBeVisible();
  await expect(card(page, thread.id).locator('.message-body')).toContainText('Check who owns the retry');
  // Move the document as well, so closing must restore rather than merely preserve its offset.
  await page.evaluate(() => window.scrollBy(0, 300));
  expect(await page.evaluate(() => scrollY)).toBeGreaterThan(reading);

  const offset = await rail.evaluate(el => {
    el.scrollTop = el.scrollHeight;
    return el.scrollTop;
  });
  expect(offset).toBeGreaterThan(400);

  // Locator taps can scroll Close comments into view, hiding this regression.
  const { x, y, hit } = await button(rail, 'Close comments').evaluate(el => {
    const { left, top, width, height } = el.getBoundingClientRect();
    const x = Math.round(left + width / 2);
    const y = Math.round(top + height / 2);
    return { x, y, hit: el.contains(document.elementFromPoint(x, y)) };
  });
  expect(hit).toBe(true);
  await page.touchscreen.tap(x, y);
  await expect(rail).toBeHidden();
  await expect.poll(() => page.evaluate(start => Math.abs(scrollY - start), reading)).toBeLessThanOrEqual(1);
  await expect(passage).toBeInViewport();
});

for (const mode of ['loopback', 'protected HTTPS', 'protected HTTPS without CSS Highlights']) test(`navigate a passive HTML outline and re-open exact feedback over ${mode} @journey`, async ({ page, protectedReview }, info) => {
  const https = mode !== 'loopback';
  const withoutHighlights = mode.endsWith('without CSS Highlights');
  if (withoutHighlights) {
    await page.addInitScript(() => Object.defineProperty(CSS, 'highlights', { value: undefined }));
  }
  const { start, next, cli, path } = protectedReview;
  const jo = user('Jo', 'commenter');
  const before = https ? 'e\u0301chec' : 'café';
  const after = https ? ' retries 👩‍💻' : ' retries';
  const quote = `${before} ${withoutHighlights ? 'worker' : '<code>worker</code>'}${after}`;
  const phrase = `${before} worker${after}`;
  const example = `<p>When the ${quote}, verify ownership.</p>`;
  const summaryLabel = 'Retrying after an interruption';
  const spacer = https ? '<p>Record the recovery checkpoints.</p>\n'.repeat(24) : '';
  const source = `<!doctype html><html><head><title>Recovery field guide</title><style>details { display: none }</style></head><body>
<h1>Recovery field guide</h1>
<nav data-doct-outline><ol>
<li><a href="#failures">Interrupted work</a></li>
<li><a href="#overview">The model</a></li>
<li><a href="#missing">Missing target</a></li>
<li><a href="#duplicate">Duplicate target</a></li>
<li><a href="https://example.invalid/">External target</a></li>
</ol></nav>
<section id="overview"><h2>Overview</h2><aside><strong>Check what exists.</strong></aside>${example}
<figure><figcaption>Read after a timeout</figcaption><p>Look for your earlier write.</p></figure></section>
<section id="failures"><h2>Failure paths</h2>
${spacer}<details open><summary>${summaryLabel}</summary>
<details><summary>Response was lost</summary>${example}</details>
</details></section>
<h3 id="duplicate">First use</h3><h3 id="duplicate">Second use</h3>
</body></html>`;
  const activate = control => https ? control.tap() : control.press('Enter');
  const input = https ? 'touch' : 'keyboard';
  if (!https) await page.setViewportSize({ width: 1120, height: 800 });
  const ready = await start(https ? [jo] : null, { content: source });
  await gotoReview(page, ready.url);
  if (https) await signIn(page, jo);
  else {
    await expect(page.locator('#connection')).toHaveText('Live');
    const more = page.locator('#review-tools > summary');
    await more.press('Enter');
    await page.getByRole('textbox', { name: 'Reviewer', exact: true }).fill(jo.name);
    await more.press('Enter');
  }
  const report = page.getByRole('article', { name: 'Document' });
  const primary = report.locator('details').first();
  const nested = report.locator('details').last();
  const target = nested.getByText(phrase, { exact: false });
  await expect(report.locator('aside')).toContainText('Check what exists.');
  await expect(report.locator('figcaption')).toHaveText('Read after a timeout');
  await expect(report.getByText('Interrupted work', { exact: true })).toBeHidden();
  await expect(primary).toHaveJSProperty('open', true);
  await expect(nested).toHaveJSProperty('open', false);

  await useTool(page, 'Outline', input);
  const entries = page.locator('#results').getByRole('button');
  await expect(entries).toHaveCount(2);
  await expect(entries.first()).toContainText('Interrupted work');
  await expect(entries.last()).toContainText('The model');
  await activate(entries.first());
  await expect(report.getByRole('heading', { name: 'Failure paths' })).toBeInViewport();
  if (https) {
    await expect(nested.locator('summary')).not.toBeInViewport();
    const query = page.locator('#query');
    const matches = page.locator('#results button[data-start]');
    const evidence = page.getByRole('region', { name: 'Source match' });
    const excerpt = evidence.locator('mark');
    const exact = button(page, 'Show exact source');
    const comment = button(page, 'Comment on match');
    const partial = `<p>When the ${quote}`;
    await useTool(page, 'Search', input);
    await query.fill(partial);
    await expect(matches).toHaveCount(2);
    await matches.last().tap();
    await expect(excerpt).toHaveText(partial);
    await expect(excerpt).toBeInViewport();
    await expect(exact).toBeHidden();
    await expect(nested).toHaveJSProperty('open', false);
    await expect(comment).toBeFocused();
    await comment.press('Escape');
    await expect(page.locator('#source-match')).toBeFocused();
    await expect(excerpt).toBeInViewport();
    await expect(nested).toHaveJSProperty('open', false);

    async function searchExact() {
      await useTool(page, 'Search', input);
      await query.fill(quote);
      await expect(matches).toHaveCount(2);
      await matches.last().tap();
    }

    // Both exact endpoints are inside text runs, at the edges of multi-codepoint
    // graphemes. Search across code must reveal the second rendered occurrence.
    await searchExact();
    await expect(nested).toHaveJSProperty('open', true);
    await expect(excerpt).toHaveText(quote);
    await expect(excerpt).toBeVisible();
    await expect(comment).toBeFocused();
    await expect(target).toBeInViewport();
    await expect(excerpt).not.toBeInViewport();
    await expect(exact).toBeInViewport({ ratio: 1 });
    if (!withoutHighlights) {
      await expect.poll(() => target.evaluate(paragraph => {
        const [range] = CSS.highlights.get('match') || [];
        if (!range || !paragraph.contains(range.startContainer) || !paragraph.contains(range.endContainer)) return;
        const { top, bottom } = range.getBoundingClientRect();
        const banner = document.querySelector('.bar').getBoundingClientRect().bottom;
        const tools = document.querySelector('#tools').getBoundingClientRect().top;
        return { text: range.toString(), inView: top >= Math.max(0, banner) &&
          bottom > top && bottom <= Math.min(innerHeight, tools) };
      })).toEqual({ text: phrase, inView: true });
    }

    await comment.press('Escape');
    await expect(report).toBeFocused();
    await expect(target).toBeInViewport();
    await expect(excerpt).not.toBeInViewport();

    await searchExact();
    await comment.tap();
    await page.locator('#cancel').tap();
    await expect(report).toBeFocused();
    await expect(target).toBeInViewport();
    await expect(excerpt).not.toBeInViewport();
    await expect(exact).toBeInViewport({ ratio: 1 });
    if (withoutHighlights) {
      const { x, y } = await exact.evaluate(el => {
        const { left, top, width, height } = el.getBoundingClientRect();
        return { x: left + width / 2, y: top + height / 2 };
      });
      await page.touchscreen.tap(x, y);
      const start = Buffer.from(source).lastIndexOf(quote);
      await expect(evidence).toBeFocused();
      await expect(evidence).toContainText(`UTF-8 bytes ${start}–${start + Buffer.byteLength(quote)}`);
      await expect(excerpt).toHaveText(quote);
      await expect(excerpt).toBeInViewport();
      // Opening source should not move the Search cursor off this hit.
      await page.keyboard.press('Control+k');
      await button(page.getByRole('dialog'), 'Previous result').tap();
      const first = Buffer.from(source).indexOf(quote);
      await expect(evidence).toContainText(`Source bytes ${first}–${first + Buffer.byteLength(quote)}`);
    }

    await searchExact();
    await comment.tap();
  } else {
    await nested.locator('summary').press('Enter');
    const { left, right, y } = await target.evaluate(paragraph => {
      const runs = paragraph.querySelectorAll('span[data-start]');
      const range = new Range();
      range.setStart(runs[0].firstChild, 'When the '.length);
      range.setEnd(runs[runs.length - 1].firstChild, ' retries'.length);
      const rect = range.getBoundingClientRect();
      return { left: rect.left, right: rect.right, y: rect.top + rect.height / 2 };
    });
    await page.mouse.move(left + 1, y);
    await page.mouse.down();
    await page.mouse.move(right - 1, y, { steps: 8 });
    await page.mouse.up();
    expect(await page.evaluate(() => getSelection().toString())).toBe(phrase);
    await button(page, 'Comment').click();
  }
  const body = 'How does the retry identify its previous write?';
  if (https) {
    await expect(message(page)).toBeFocused();
    await expect.poll(() => target.evaluate(paragraph => {
      const { top, bottom } = paragraph.getBoundingClientRect();
      const header = document.querySelector('.bar').getBoundingClientRect().bottom;
      const sheet = document.querySelector('#threads').getBoundingClientRect();
      return top >= header && bottom <= sheet.top && sheet.bottom <= innerHeight + 1;
    })).toBe(true);
    await page.screenshot({ path: info.outputPath('html-reader-phone-composer.png') });
  }
  await message(page).fill(body);
  await activate(button(page, 'Queue comment'));
  await useTool(page, 'Review & send', input);
  await expect(items(page).locator('blockquote')).toHaveText([quote]);
  expect(cli('feedback', ready.review_id).events).toEqual([]);
  const acknowledgment = page.waitForResponse('**/api/review');
  await activate(button(preview(page), 'Send review'));
  const response = await acknowledgment;
  expect(response.ok()).toBe(true);
  await expect(preview(page)).toBeHidden();
  const { thread_ids: [id] } = await response.json();
  const startByte = Buffer.from(source).lastIndexOf(quote);
  expect(await next()).toMatchObject({
    event: 'review.submitted', revision: ready.revision, author: jo.name,
    comments: [{ thread_id: id, start: startByte, end: startByte + Buffer.byteLength(quote), quote, body }],
  });

  // Keep the authored open/closed defaults distinct from the reviewer's
  // current choices when a local reply refreshes the live snapshot.
  if (!await nested.evaluate(el => el.open)) await activate(nested.locator('summary'));
  if (await primary.evaluate(el => el.open)) await activate(primary.locator(':scope > summary'));
  const inspected = cli('thread', path, id);
  const reply = 'Look up the stable child ID before attempting the write.';
  cli('reply', path, id, '--revision', inspected.revision, '--guard', inspected.thread.controls[0].guard,
    '--author', 'Agent', '--body', reply);
  const thread = card(page, id);
  await expect(thread.locator('.message-body')).toHaveText([body, reply]);
  await expect(primary).toHaveJSProperty('open', false);
  await expect(nested).toHaveJSProperty('open', true);
  await openComments(page, input);
  await activate(thread.getByRole('link', { name: '#1', exact: true }));
  await expect(primary).toHaveJSProperty('open', true);
  await expect(nested).toHaveJSProperty('open', true);
  await expect(target).toBeInViewport();
  expect(readFileSync(path, 'utf8')).toBe(source);

  writeFileSync(path, source.replace('Interrupted work', 'Failure walkthrough'));
  await expect(thread.locator('.placement')).toHaveText('ambiguous');
  await expect(nested).toHaveJSProperty('open', false);
  await openComments(page, input);
  await activate(thread.getByRole('link', { name: '#1', exact: true }));
  await expect(nested).toHaveJSProperty('open', false);
  await expect(thread.locator('.message-body')).toHaveText([body, reply]);

  if (https) {
    await useTool(page, 'Search', input);
    await activate(page.locator('#clear-filters'));
    await activate(page.locator('#close-finder'));
  }
  const summaryBody = 'Say when to stop retrying.';
  const { thread: summaryFeedback } = cli('comment', path, '--quote', summaryLabel,
    '--author', 'Agent', '--body', summaryBody);
  const summaryThread = card(page, summaryFeedback.id);
  await expect(summaryThread.locator('.placement')).toHaveText('attached');
  const summary = primary.locator(':scope > summary');
  const label = summary.locator('span[data-start]');
  await expect(label).toHaveText(summaryLabel);
  await expect(primary).toHaveJSProperty('open', true);
  if (https) await label.tap();
  else await label.click();
  await expect(primary).toHaveJSProperty('open', false);
  await expect(thread).toHaveAttribute('aria-current', 'true');

  await report.focus();
  await page.keyboard.press('Tab');
  await expect(summary).toBeFocused();
  await page.keyboard.press('Enter');
  await expect(primary).toHaveJSProperty('open', true);

  await openComments(page, input);
  await activate(summaryThread.getByRole('link', { name: '#2', exact: true }));
  const marker = button(page, 'Open thread #2');
  await expect(marker).toBeInViewport();
  await activate(marker);
  await expect(summaryThread).toBeFocused();
  await expect(summaryThread.locator('.message-body')).toHaveText(summaryBody);
});

test('cancel restores the original source-only HTML match without a competing match action @journey', async ({ page, protectedReview }) => {
  const jo = user('Jo', 'commenter');
  const quote = '<p>When the scheduler retries';
  const source = `<h1>Café recovery</h1>${quote}, check the lease.</p>${quote}, write the receipt.</p>`;
  const ready = await protectedReview.start([jo], { wait: false, content: source });
  await gotoReview(page, ready.url);
  await signIn(page, jo);
  const evidence = page.getByRole('region', { name: 'Source match' });
  const bytes = Buffer.from(source);
  const first = bytes.indexOf(quote), second = bytes.lastIndexOf(quote);
  const label = start => `Source bytes ${start}–${start + Buffer.byteLength(quote)}`;
  async function choose(start, query) {
    await useTool(page, 'Search', 'touch');
    await page.locator('#query').fill(query);
    await page.locator(`#results button[data-start="${start}"]`).tap();
    await expect(evidence).toContainText(label(start));
  }
  await choose(first, quote);
  await button(page, 'Comment on match').tap();
  await choose(second, quote.toUpperCase());
  await expect(button(page, 'Use match')).toBeFocused();
  await page.locator('#cancel').tap();
  await expect(evidence).toBeFocused();
  await expect(evidence).toContainText(label(first));
  await expect(evidence.locator('mark')).toHaveText(quote);
  await expect(button(page, 'Comment on match')).toBeHidden();
  await expect(button(page, 'Use match')).toBeHidden();
  await page.keyboard.press('Control+k');
  await button(page.getByRole('dialog'), 'Next result').tap();
  await expect(evidence).toContainText(label(second));
});

for (const rendered of [false, true])
test(`restore ${rendered ? 'rendered' : 'source-only'} HTML search after inspecting a different reported passage @journey`, async ({ page, protectedReview }) => {
  const { start, cli, path } = protectedReview;
  const jo = user('Jo', 'commenter');
  const quote = rendered ? 'When the <strong>scheduler</strong> retries' : '<p>When the scheduler retries';
  const original = 'When the scheduler retries';
  const reported = 'Check the <em>worker</em> lease';
  const spacer = '<p>Recovery checkpoint.</p>\n'.repeat(30);
  const source = `<h1>Field guide</h1>${rendered ? '<p>' : ''}${quote}.</p>${spacer}` +
    `<details><summary>Recovery</summary><p>${reported}.</p></details>`;
  const ready = await start([jo], { wait: false, content: source });
  const { thread, revision } = cli('comment', path, '--quote', 'Field guide', '--body', quote, '--author', 'Agent');
  const from = Buffer.from(source).indexOf(reported);
  const addressed = cli('address', path, thread.id, '--message', thread.messages[0].id, '--revision', revision,
    '--guard', thread.controls[0].guard, '--start', String(from), '--end', String(from + Buffer.byteLength(reported)),
    '--body', 'Inspect the review evidence.', '--author', 'Agent');

  await gotoReview(page, ready.url);
  await signIn(page, jo);
  await useTool(page, 'Search', 'touch');
  await page.locator('#query').fill(quote);
  await page.locator('#results button[data-start]').tap();
  const evidence = page.getByRole('region', { name: 'Source match' });
  const report = page.getByRole('article', { name: 'Document' });
  const exact = button(page, 'Show exact source');
  const feedback = card(page, thread.id).locator(`[data-message-id="${addressed.thread.messages.at(-1).id}"]`);
  const painted = () => page.evaluate(() => [...(CSS.highlights.get('match') ?? [])].map(range => range.toString()));
  await expect(evidence.locator('mark')).toHaveText(quote);
  await button(page, 'Comment on match').tap();

  await openComments(page);
  await button(feedback, 'Show reported range').tap();
  await expect(report.locator('details')).toHaveJSProperty('open', true);
  await expect(exact).toBeInViewport({ ratio: 1 });
  await expect(evidence).toBeHidden();
  await expect.poll(painted).toEqual(['Check the worker lease']);
  await exact.tap();
  await expect(evidence.locator('mark')).toHaveText(reported);

  await page.locator('#cancel').tap();
  await expect(evidence.locator('mark')).toHaveText(quote);
  if (rendered) {
    await expect(report).toBeFocused();
    await expect(report.locator('p').filter({ hasText: original })).toBeInViewport();
    await expect(exact).toBeInViewport({ ratio: 1 });
    await exact.tap();
    await expect(evidence).toContainText('UTF-8 bytes');
    await expect(evidence.locator('mark')).toHaveText(quote);
  } else {
    await expect(exact).toBeHidden();
    await expect(evidence).toBeFocused();
    await expect(evidence.locator('mark')).toBeInViewport();
  }
  await expect.poll(painted).toEqual(rendered ? [original] : []);
  await button(page, 'Return to feedback').tap();
  await expect(feedback).toBeFocused();
  await expect(exact).toBeHidden();
});

test('reveal the first rendered text in a wide HTML table from Search and reported evidence @journey', async ({ page, protectedReview }) => {
  const { start, cli, path } = protectedReview;
  const jo = user('Jo', 'commenter');
  const quote = `  <table><tbody><tr>${'<td></td>'.repeat(64)}<td>Decision`;
  const spacer = '<p>Recovery checkpoint.</p>'.repeat(30);
  const source = `<h1>Field guide</h1><details><summary>Discussion context</summary><p>Review the result.</p></details>` +
    `${spacer}<details open><summary>Reported results</summary><p>Read the results.</p>${quote}</td></tr></tbody></table></details>${spacer}`;
  const ready = await start([jo], { wait: false, content: source });
  const { thread, revision } = cli('comment', path, '--quote', 'Review the result.', '--body', 'Check the reported decision.', '--author', 'Agent');
  const from = Buffer.from(source).indexOf(quote);
  const addressed = cli('address', path, thread.id, '--message', thread.messages[0].id, '--revision', revision,
    '--guard', thread.controls[0].guard, '--start', String(from), '--end', String(from + Buffer.byteLength(quote)),
    '--body', 'The decision is in the last cell.', '--author', 'Agent');

  await gotoReview(page, ready.url);
  await signIn(page, jo);
  const report = page.getByRole('article', { name: 'Document' });
  const table = report.locator('table');
  const decision = table.getByText('Decision', { exact: true });
  // The first text is beyond the table's horizontal clip, not just
  // below the fold. Do not use scrolling actions on the cell itself.
  const position = () => decision.evaluate(span => {
    const scroller = span.closest('table');
    const { left, right, top, bottom } = span.getClientRects()[0];
    const edge = scroller.getBoundingClientRect().left + scroller.clientLeft;
    const bar = document.querySelector('.bar').getBoundingClientRect().bottom;
    const tools = document.querySelector('#tools');
    return {
      clippedRight: left >= edge + scroller.clientWidth,
      inside: left >= Math.max(0, edge) && right <= Math.min(innerWidth, edge + scroller.clientWidth) &&
        top >= Math.max(0, bar) && bottom <= (tools.hidden ? innerHeight : tools.getBoundingClientRect().top),
      scrolled: scroller.scrollLeft > 0
    };
  });
  expect(await position()).toMatchObject({ clippedRight: true, scrolled: false });
  await useTool(page, 'Search', 'touch');
  await page.locator('#query').fill(quote);
  await page.locator('#results button[data-start]').tap();
  await expect.poll(position).toEqual({ clippedRight: false, inside: true, scrolled: true });
  await expect(button(page, 'Show exact source')).toBeInViewport({ ratio: 1 });

  await useTool(page, 'Search', 'touch');
  await page.locator('#clear-filters').tap();
  await page.locator('#close-finder').tap();
  await table.evaluate(el => { el.scrollLeft = 0; });
  expect(await position()).toMatchObject({ clippedRight: true, scrolled: false });
  const threadCard = card(page, thread.id);
  const feedback = threadCard.locator(`[data-message-id="${addressed.thread.messages.at(-1).id}"]`);
  const parentPassage = report.locator('details').first();
  await expect(parentPassage).toHaveJSProperty('open', false);
  await openComments(page);
  await button(feedback, 'Show reported range').tap();
  await expect.poll(position).toEqual({ clippedRight: false, inside: true, scrolled: true });
  await expect(button(page, 'Show exact source')).toBeInViewport({ ratio: 1 });
  await button(page, 'Return to feedback').tap();
  await expect(feedback).toBeFocused();
  await expect(parentPassage).toHaveJSProperty('open', false);
  await threadCard.getByRole('link', { name: '#1', exact: true }).tap();
  await expect(parentPassage).toHaveJSProperty('open', true);
});

test('reopen the exact repeated HTML passage and place its marker on rendered text @journey', async ({ page, protectedReview }) => {
  const { start, next, cli, path } = protectedReview;
  const jo = user('Jo', 'commenter');
  const quote = '  <p>Check the <strong>worker</strong> lease before retrying.';
  const spacer = '<p>Recovery checkpoint.</p>'.repeat(24);
  const example = label => `<details><summary>${label}</summary><p>Read the policy first.</p>${spacer}${quote}</p></details>`;
  const source = `<h1>Field guide</h1>${example('First policy')}${spacer}${example('Second policy')}${spacer}`;
  const ready = await start([jo], { content: source });
  await gotoReview(page, ready.url);
  await signIn(page, jo);
  const report = page.getByRole('article', { name: 'Document' });
  const first = report.locator('details').first(), second = report.locator('details').last();
  const target = second.locator('p').filter({ hasText: 'Check the worker lease before retrying.' });

  await useTool(page, 'Search', 'touch');
  await page.locator('#query').fill(quote);
  const matches = page.locator('#results button[data-start]');
  await expect(matches).toHaveCount(2);
  await matches.last().tap();
  await button(page, 'Comment on match').tap();
  const body = 'When is it safe to retry?';
  await message(page).fill(body);
  await button(page, 'Queue comment').tap();
  await useTool(page, 'Review & send', 'touch');
  await expect(items(page).locator('blockquote')).toHaveJSProperty('textContent', quote);
  const acknowledgment = page.waitForResponse('**/api/review');
  await button(preview(page), 'Send review').tap();
  const response = await acknowledgment;
  expect(response.ok()).toBe(true);
  const { thread_ids: [id] } = await response.json();
  const startByte = Buffer.from(source).lastIndexOf(quote);
  expect(await next()).toMatchObject({
    event: 'review.submitted', revision: ready.revision,
    comments: [{ thread_id: id, start: startByte, end: startByte + Buffer.byteLength(quote), quote, body }]
  });

  const thread = card(page, id);
  const jump = thread.getByRole('link', { name: '#1', exact: true });
  await expect(thread.locator('.placement')).toHaveText('attached');
  await openComments(page);
  await jump.tap();
  await expect(second).toHaveJSProperty('open', true);
  await second.locator('summary').tap();
  await expect(second).toHaveJSProperty('open', false);
  const marker = button(page, 'Open thread #1');
  await expect(marker).toBeHidden();

  const inspected = cli('thread', path, id);
  const reply = 'Retry only after confirming the lease.';
  cli('reply', path, id, '--revision', inspected.revision, '--guard', inspected.thread.controls[0].guard,
    '--author', 'Agent', '--body', reply);
  await expect(thread.locator('.message-body')).toHaveText([body, reply]);
  await expect(second).toHaveJSProperty('open', false);
  await expect(marker).toBeHidden();

  await openComments(page);
  await jump.tap();
  await expect(first).toHaveJSProperty('open', false);
  await expect(second).toHaveJSProperty('open', true);
  await expect(report).toBeFocused();
  await expect(marker).toBeInViewport({ ratio: 1 });
  await expect.poll(() => target.evaluate(paragraph => {
    const [highlight] = CSS.highlights.get('active') ?? [];
    const text = paragraph.querySelector('span[data-start]').getClientRects()[0];
    const marker = document.querySelector('#passage-marker').getBoundingClientRect();
    const bar = document.querySelector('.bar').getBoundingClientRect().bottom;
    return {
      exact: highlight?.startContainer.data.slice(highlight.startOffset).startsWith('  ') &&
        paragraph.contains(highlight.endContainer),
      aligned: Math.abs(marker.top + marker.height / 2 - text.top - text.height / 2) <= 1,
      inView: text.top >= Math.max(0, bar) && text.bottom <= innerHeight
    };
  })).toEqual({ exact: true, aligned: true, inView: true });
  await marker.tap();
  await expect(thread).toBeFocused();
});

test('fall back to rendered HTML headings when no authored target qualifies', async ({ page, protectedReview }) => {
  const content = '<h1>Field guide</h1><nav data-doct-outline><a href="#unknown">Broken</a></nav>' +
    '<section><h2>Failure paths</h2><p>Read after a timeout.</p></section>';
  const ready = await protectedReview.start(null, { wait: false, content });
  await gotoReview(page, ready.url);
  await expect(page.locator('#connection')).toHaveText('Live');
  await useTool(page, 'Outline', 'touch');
  const entries = page.locator('#results').getByRole('button');
  await expect(entries).toHaveCount(2);
  await expect(entries.first()).toContainText('Field guide');
  await expect(entries.last()).toContainText('Failure paths');
  await entries.last().tap();
  await expect(page.getByRole('heading', { name: 'Failure paths' })).toBeFocused();
});

async function composeWorker(page, body) {
  await useTool(page, 'Search', 'touch');
  await page.locator('#query').fill('worker');
  const matches = page.locator('#results button[data-start]');
  await expect(matches).toHaveCount(2);
  await matches.last().tap();
  await button(page, 'Comment on match').tap();
  await message(page).fill(body);
}

async function queueWorker(page, body) {
  await composeWorker(page, body);
  await button(page, 'Queue comment').tap();
  await expect(message(page)).toBeHidden();
}

async function joinPresence(page) {
  await useTool(page, 'Presence', 'touch');
  const presence = page.getByRole('dialog', { name: 'Presence', exact: true });
  await button(presence, 'Join presence').tap();
  await expect(presence.getByRole('status')).toContainText(/Joined/);
  await page.keyboard.press('Escape');
}

async function protectDraft(page) {
  await expand(preview(page), 'Local recovery');
  await button(preview(page), 'Protect draft').tap();
  const code = page.locator('#recovery-code');
  await expect(code).toBeVisible();
  return (await code.textContent()).trim();
}

async function unlockDraft(page, code) {
  await useTool(page, 'Review & send', 'touch');
  await expand(preview(page), 'Local recovery');
  await page.locator('#recovery-input').fill(code);
  await button(preview(page), 'Restore draft').tap();
}

async function pausePolling(page) {
  // Use the polling fallback so only the timers we advance can start reads.
  await page.addInitScript(() => Object.defineProperty(navigator, 'locks', { value: undefined }));
  const now = Date.now();
  await page.clock.install({ time: now });
  await page.clock.pauseAt(now + 10000);
}

// Use an independent HTTPS request: route.fetch would apply Set-Cookie to
// the browser context before the held response reaches the sign-in form.
async function deliver(req, ca, context) {
  // WebKit may omit the HttpOnly cookie from intercepted request headers.
  const cookies = await context.cookies(req.url());
  const cookie = cookies.map(({ name, value }) => `${name}=${value}`).join('; ');
  const post = request(req.url(), { method: 'POST', headers: { ...req.headers(), cookie }, ca });
  const received = once(post, 'response');
  post.end(req.postDataBuffer());
  const [response] = await received;
  expect(response.statusCode).toBe(200);
  const chunks = [];
  for await (const chunk of response) chunks.push(chunk);
  return { headers: response.headers, body: Buffer.concat(chunks) };
}

for (const loss of ['lost receipt', 'expired login', 'presence-first expiry', 'temporary document refusal'])
test(`send from a phone, reconcile after ${loss}, and see the agent reply @journey`, async ({ page, protectedReview }) => {
  const { start, next, cli, path, source, ca } = protectedReview;
  const jo = user('Jo', 'commenter');
  const ready = await start([jo]);
  await gotoReview(page, ready.url);
  await expect(tokenField(page)).toBeVisible();
  await expect(page.locator('#document')).not.toContainText('Queue report');
  await signIn(page, jo);
  await expect(button(page, 'Finish review')).toBeHidden();
  await expect(page.getByRole('heading', { name: 'Queue report' })).toBeVisible();
  const body = 'Which worker owns the retry?';
  await queueWorker(page, body);
  const presenceFirst = loss === 'presence-first expiry';
  const refusal = loss === 'temporary document refusal';
  if (presenceFirst) await joinPresence(page);
  await useTool(page, 'Review & send', 'touch');
  await expect(items(page).locator('.review-body')).toHaveText(body);
  expect(cli('feedback', ready.review_id).events).toEqual([]);

  const send = button(preview(page), 'Send review');
  await page.setViewportSize({ width: 320, height: 568 });
  await expect(send).toBeInViewport({ ratio: 1 });
  const documentEndpoint = '**/api/document';
  let posting = false, refuseDocument = false, sends = 0;
  page.on('request', req => {
    if (req.url().endsWith('/api/review')) sends++;
  });
  if (presenceFirst || refusal) {
    await page.route(documentEndpoint, route => {
      if (!posting) return route.continue(); // The real preflight must pass.
      if (refuseDocument) return route.fulfill({ status: 404 });
      return route.abort(); // Only presence can see the expired cookie.
    });
  }
  const delivered = Promise.withResolvers();
  await page.route('**/api/review', async route => {
    posting = true;
    try {
      delivered.resolve(JSON.parse((await deliver(route.request(), ca, page.context())).body));
    } catch (error) {
      delivered.reject(error);
    } finally {
      if (loss === 'expired login') {
        await page.context().clearCookies();
        await route.fulfill({ status: 401 });
      } else {
        await route.abort();
      }
    }
  }, { times: 1 });
  await send.tap();
  const receipt = await delivered.promise;
  if (loss !== 'expired login') {
    await expect(page.locator('#review-error')).toContainText(/not confirmed/i);
  }
  if (presenceFirst) {
    const expired = page.waitForResponse(res => res.url().endsWith('/api/presence') &&
      res.request().postDataJSON().op === 'refresh' && res.status() === 401);
    await page.context().clearCookies();
    await expired;
  }
  if (refusal) {
    const refused = page.waitForResponse(res => res.url().endsWith('/api/document') && res.status() === 404);
    refuseDocument = true;
    await refused;
  }
  if (loss !== 'lost receipt') {
    await expectReviewCleared(page);
    await expect(preview(page)).toBeHidden();
    await expect(page.locator('body')).not.toContainText(body);
    if (presenceFirst || refusal) await page.unroute(documentEndpoint);
    await signIn(page, jo);
    await useTool(page, 'Review & send', 'touch');
    await expect(items(page).locator('.review-body')).toHaveCount(0);
    await expect(button(preview(page), 'Retry submission')).toBeHidden();
    await button(preview(page), 'Restore unconfirmed submission').tap();
  }
  expect(sends).toBe(1);
  await expect(items(page).locator('.review-body')).toHaveText(body);
  const retryResponse = page.waitForResponse('**/api/review');
  await button(preview(page), 'Retry submission').tap();
  const recovered = await (await retryResponse).json();
  expect(recovered).toMatchObject({ ...receipt, instance: recovered.instance });
  if (loss !== 'lost receipt') expect(recovered.instance).not.toBe(receipt.instance);
  else expect(recovered.instance).toBe(receipt.instance);
  await expect(preview(page)).toBeHidden();

  const event = await next();
  const startByte = Buffer.from(source).lastIndexOf('worker');
  const id = receipt.thread_ids[0];
  expect(event).toMatchObject({ event: 'review.submitted', cursor: 1, author: jo.name,
    review_id: ready.review_id, revision: ready.revision, submission_id: receipt.submission_id,
    comments: [{ start: startByte, end: startByte + 6, quote: 'worker', body, thread_id: id }] });
  expect(cli('feedback', ready.review_id)).toMatchObject({ cursor: 1, events: [event] });
  const inspected = cli('thread', path, id);
  const reply = 'The worker holding the lease.';
  cli('reply', path, id, '--revision', inspected.revision, '--guard', inspected.thread.controls[0].guard,
    '--author', 'Agent', '--body', reply);
  await expect(card(page, id).locator('.message-body')).toHaveText([body, reply]);
  expect(readFileSync(path, 'utf8')).toBe(source);
});

async function signInUnavailable(page, actor, status) {
  const signedIn = page.waitForResponse('**/api/login');
  const refused = page.waitForResponse('**/api/document');
  await tokenField(page).fill(actor.token);
  await button(page, 'Sign in').tap();
  const response = await signedIn;
  expect(response.status()).toBe(200);
  expect((await refused).status()).toBe(status);
  await expectReviewCleared(page);
  await expect(page.locator('#account')).not.toHaveAttribute('hidden', '');
  return response;
}

for (const transition of ['same session', 'protected draft', 'expired login', 'replacement login', 'different account', 'unverified refusal'])
test(`hide unsent work while the document is unavailable: ${transition} @journey`, async ({ page, context, protectedReview }) => {
  const { start, path, cli } = protectedReview;
  const jo = user('Jo', 'commenter');
  const sam = user('Sam', 'commenter');
  const ready = await start([jo, sam], { wait: false });
  // Require the authenticated read itself to catch a changed cookie.
  await page.addInitScript(() => { window.BroadcastChannel = undefined; });
  await gotoReview(page, ready.url);
  await signIn(page, jo);
  const body = 'Queued before the file disappeared';
  const composition = 'Still typing this question';
  const cover = 'Private introduction';
  await queueWorker(page, body);
  await useTool(page, 'Review & send', 'touch');
  await coverNote(page, cover);
  if (transition === 'protected draft') await protectDraft(page);
  await page.keyboard.press('Escape');
  await composeWorker(page, composition);
  let sends = 0;
  page.on('request', req => { if (req.url().endsWith('/api/review')) sends++; });
  const refusal = page.waitForResponse(res => res.url().endsWith('/api/document') && res.status() === 404);
  renameSync(path, `${path}.saved`);
  expect(await (await refusal).headerValue('Doct-Reviewer-ID')).toBeTruthy();
  const retry = button(page, 'Retry');
  await expect(retry).toBeVisible();
  await expect(page.locator('#account')).not.toHaveAttribute('hidden', '');
  await expect(page.locator('#document')).not.toContainText('Queue report');
  await expect(page.locator('#name')).toBeEmpty();
  await expect(preview(page)).toBeHidden();
  await expect(items(page)).toHaveCount(0);
  await expect(message(page)).toHaveValue('');
  await expect(note(page)).toHaveValue('');
  const stored = await page.evaluate(() => JSON.stringify([localStorage, sessionStorage]));
  for (const text of [body, composition, cover]) expect(stored).not.toContain(text);

  if (transition === 'same session' || transition === 'protected draft') {
    renameSync(`${path}.saved`, path);
    await expect(page.locator('#connection')).toHaveText('Live');
    await expect(message(page)).toHaveValue(composition);
    await expect(button(page, 'Queue comment')).toBeEnabled();
    await useTool(page, 'Review & send', 'touch');
    await expect(items(page).locator('.review-body')).toHaveText(body);
    await expect(note(page)).toHaveValue(cover);
    await expect(button(preview(page), 'Send review')).toBeDisabled();
    if (transition === 'protected draft') {
      await coverNote(page, 'A change after reconnecting');
      await expect(page.locator('#recovery-status')).toHaveText('Saved locally');
    }
  } else {
    if (transition === 'expired login') {
      await context.clearCookies();
    } else if (transition === 'unverified refusal') {
      await page.route('**/api/document', route => route.fulfill({ status: 403 }), { times: 1 });
    } else {
      const other = await context.newPage();
      await gotoReview(other, ready.url);
      await expectReviewCleared(other);
      await signInUnavailable(other, transition === 'different account' ? sam : jo, 404);
    }
    await expectReviewCleared(page);
    renameSync(`${path}.saved`, path);
    await signIn(page, jo);
    await expect(message(page)).toHaveValue('');
    await useTool(page, 'Review & send', 'touch');
    await expectEmptyPreview(page, jo);
    await expect(note(page)).toHaveValue('');
  }
  expect(sends).toBe(0);
  expect(cli('feedback', ready.review_id).events).toEqual([]);
});

test('a presence renewal hides an editable draft before the document refusal arrives @journey', async ({ page, protectedReview }) => {
  const { start, path, cli } = protectedReview;
  const jo = user('Jo', 'commenter');
  const ready = await start([jo], { wait: false });
  await pausePolling(page);
  await gotoReview(page, ready.url);
  await signIn(page, jo);
  await joinPresence(page);
  await useTool(page, 'Review & send', 'touch');
  await coverNote(page, 'Still writing when the lease renewed');
  let sends = 0;
  page.on('request', req => { if (req.url().endsWith('/api/review')) sends++; });

  // Hold delivery, not the HTTPS read. Presence must handle the real
  // refusal while the tab is still waiting for a document response.
  await page.evaluate(() => {
    const request = window.fetch;
    const held = new Promise(resolve => { window.releaseDocuments = resolve; });
    window.fetch = async (...args) => {
      const response = await request(...args);
      if (response.url.endsWith('/api/document')) await held;
      return response;
    };
  });
  const missing = page.waitForResponse(res => res.url().endsWith('/api/document') && res.status() === 404);
  renameSync(path, `${path}.saved`);
  await page.clock.fastForward(2000);
  await missing;
  await expect(preview(page)).toBeVisible();
  const renewal = page.waitForResponse(res => res.url().endsWith('/api/presence') && res.request().postDataJSON().op === 'refresh');
  await page.clock.fastForward(3500);
  expect((await renewal).status()).toBe(404);
  await expect(button(page, 'Retry')).toBeVisible();
  await expect(preview(page)).toBeHidden();
  await expect(note(page)).toHaveValue('');
  await expect(page.locator('#document')).not.toContainText('Queue report');
  renameSync(`${path}.saved`, path);
  await page.evaluate(() => window.releaseDocuments());
  await page.clock.resume();
  await expect(page.locator('#connection')).toHaveText('Live');
  await useTool(page, 'Review & send', 'touch');
  await expect(note(page)).toHaveValue('Still writing when the lease renewed');
  await expect(note(page)).toBeEditable();
  expect(sends).toBe(0);
  expect(cli('feedback', ready.review_id).events).toEqual([]);
});

for (const recovery of ['in memory', 'with Protect draft'])
test(`an authenticated refusal before posting leaves the draft editable, never pending: ${recovery} @journey`, async ({ page, context, protectedReview }) => {
  const { start, path, cli } = protectedReview;
  const jo = user('Jo', 'commenter');
  const ready = await start([jo], { wait: false });
  await pausePolling(page);
  await gotoReview(page, ready.url);
  await signIn(page, jo);
  await useTool(page, 'Review & send', 'touch');
  const code = recovery === 'with Protect draft' && await protectDraft(page);
  // With the autosave timer paused, Send must flush this latest edit.
  await coverNote(page, 'Check this revision');
  let sends = 0;
  context.on('request', req => { if (req.url().endsWith('/api/review')) sends++; });
  const reread = Promise.withResolvers();
  await page.route('**/api/document', route => reread.resolve(route));
  await page.route('**/api/document', route => {
    renameSync(path, `${path}.saved`);
    return route.continue();
  }, { times: 1 });
  await button(preview(page), 'Send review').tap();
  await expect(button(page, 'Retry')).toBeVisible();
  await expect(note(page)).toHaveValue('');
  const held = await reread.promise;
  renameSync(`${path}.saved`, path);
  if (code) {
    // Inspect the actual checkpoint before the original tab can resave it.
    const other = await context.newPage();
    await gotoReview(other, ready.url);
    await expect(other.locator('#connection')).toHaveText('Live');
    await unlockDraft(other, code);
    await expect(note(other)).toHaveValue('Check this revision');
    await expect(note(other)).toBeEditable();
    await expect(button(preview(other), 'Retry submission')).toBeHidden();
    await other.close();
  }
  await held.continue();
  await page.unrouteAll({ behavior: 'ignoreErrors' });
  await page.clock.resume();
  await expect(page.locator('#connection')).toHaveText('Live');
  await useTool(page, 'Review & send', 'touch');
  await expect(note(page)).toHaveValue('Check this revision');
  await expect(note(page)).toBeEditable();
  await expect(button(preview(page), 'Send review')).toBeEnabled();
  await expect(button(preview(page), 'Retry submission')).toBeHidden();
  if (code) {
    await coverNote(page, 'Keep editing after reconnecting');
    await expect(page.locator('#recovery-status')).toHaveText('Saved locally');
  }
  expect(sends).toBe(0);
  expect(cli('feedback', ready.review_id).events).toEqual([]);
});

for (const stage of ['during encryption', 'after commit', 'after another tab claims the retry'])
test(`a presence refusal interrupts the pending checkpoint ${stage} @journey`, async ({ page, context, protectedReview }) => {
  const { start, path, cli } = protectedReview;
  const jo = user('Jo', 'commenter');
  const ready = await start([jo], { wait: false });
  await pausePolling(page);
  await gotoReview(page, ready.url);
  await signIn(page, jo);
  await joinPresence(page);
  await useTool(page, 'Review & send', 'touch');
  const body = 'Editable until the request starts';
  await coverNote(page, body);
  const code = await protectDraft(page);
  const sends = [];
  context.on('request', req => { if (req.url().endsWith('/api/review')) sends.push(req); });

  // Hold only the next vault write, not the request seal. In the second
  // case the real transaction is already durable when cancellation arrives.
  await page.evaluate(beforeCommit => {
    const held = new Promise(resolve => { window.releaseCheckpoint = resolve; });
    window.checkpointHeld = new Promise(resolve => {
      if (beforeCommit) {
        const encrypt = crypto.subtle.encrypt;
        crypto.subtle.encrypt = async function(params, ...args) {
          const result = await encrypt.call(this, params, ...args);
          if (params.additionalData) {
            crypto.subtle.encrypt = encrypt;
            resolve();
            await held;
          }
          return result;
        };
      } else {
        const put = IDBObjectStore.prototype.put;
        IDBObjectStore.prototype.put = function(...args) {
          if (this.name === 'drafts') {
            IDBObjectStore.prototype.put = put;
            const tx = this.transaction;
            const complete = tx.oncomplete;
            tx.oncomplete = async event => {
              resolve();
              await held;
              complete.call(tx, event);
            };
          }
          return put.apply(this, args);
        };
      }
    });
  }, stage === 'during encryption');
  await button(preview(page), 'Send review').tap();
  await page.evaluate(() => window.checkpointHeld);
  const id = await submissionID(page);

  // Hold the ordinary poll so the real presence refusal arrives first.
  // Keep the next authorized read parked until a separate tab has read
  // the checkpoint, with no opportunity for a resumed autosave to fix it.
  const poll = Promise.withResolvers();
  await page.route('**/api/document', route => poll.resolve(route), { times: 1 });
  await page.clock.fastForward(2000);
  const polling = await poll.promise;
  const reread = Promise.withResolvers();
  await page.route('**/api/document', route => reread.resolve(route));
  renameSync(path, `${path}.saved`);
  const renewal = page.waitForResponse(res => res.url().endsWith('/api/presence') && res.request().postDataJSON().op === 'refresh');
  await page.clock.fastForward(3500);
  const refusal = await renewal;
  expect(refusal.status()).toBe(404);
  expect(await refusal.headerValue('Doct-Reviewer-ID')).toBeTruthy();
  await expect(button(page, 'Retry')).toBeVisible();
  await expect(note(page)).toHaveValue('');
  await polling.abort();
  renameSync(`${path}.saved`, path);
  const competing = stage === 'after another tab claims the retry';
  async function restore() {
    const other = await context.newPage();
    await gotoReview(other, ready.url);
    await expect(other.locator('#connection')).toHaveText('Live');
    await unlockDraft(other, code);
    await expect(note(other)).toHaveValue(body);
    return other;
  }
  if (competing) {
    const claimant = await restore();
    const retry = button(preview(claimant), 'Retry submission');
    await expect(retry).toBeEnabled();
    const attempted = claimant.waitForRequest('**/api/review');
    await claimant.route('**/api/review', route => route.abort());
    await retry.tap();
    await attempted;
    await expect(retry).toBeEnabled();
    await claimant.close();
  }
  await page.evaluate(() => window.releaseCheckpoint());
  const held = await reread.promise;
  const other = await restore();
  if (competing) {
    await expect(note(other)).not.toBeEditable();
    await expect(button(preview(other), 'Retry submission')).toBeEnabled();
    expect(await submissionID(other)).toBe(id);
  } else {
    await expect(note(other)).toBeEditable();
    await expect(button(preview(other), 'Retry submission')).toBeHidden();
  }
  await other.close();
  await held.continue();
  await page.unrouteAll({ behavior: 'ignoreErrors' });
  await page.clock.resume();
  await expect(page.locator('#connection')).toHaveText('Live');
  await useTool(page, 'Review & send', 'touch');
  await expect(note(page)).toHaveValue(body);
  await expect(note(page)).toBeEditable();
  if (competing) {
    await expect(page.locator('#recovery-error')).toContainText(/conflict/i);
    await expect(page.locator('#recovery-status')).toHaveText('Unsaved changes');
  } else {
    await coverNote(page, 'An edit with the same recovery code');
    await expect(page.locator('#recovery-status')).toHaveText('Saved locally');
  }
  expect(sends).toHaveLength(competing ? 1 : 0);
  expect(cli('feedback', ready.review_id).events).toEqual([]);
});

test('a restored encrypted send stays frozen when its retry preflight loses the source @journey', async ({ page, context, protectedReview }) => {
  const { start, path, cli, ca } = protectedReview;
  const jo = user('Jo', 'commenter');
  const ready = await start([jo], { wait: false });
  await pausePolling(page);
  await gotoReview(page, ready.url);
  await signIn(page, jo);
  await useTool(page, 'Review & send', 'touch');
  await coverNote(page, 'Already delivered');
  const code = await protectDraft(page);
  let sends = 0;
  page.on('request', req => { if (req.url().endsWith('/api/review')) sends++; });
  const posted = Promise.withResolvers();
  await page.route('**/api/review', route => posted.resolve(route), { times: 1 });
  await button(preview(page), 'Send review').tap();
  const route = await posted.promise;
  const receipt = JSON.parse((await deliver(route.request(), ca, context)).body);
  await route.abort();
  await expect(button(preview(page), 'Retry submission')).toBeEnabled();

  page.once('dialog', dialog => dialog.accept());
  await page.reload();
  await expect(page.locator('#connection')).toHaveText('Live');
  await unlockDraft(page, code);
  const retry = button(preview(page), 'Retry submission');
  await expect(retry).toBeEnabled();
  await page.route('**/api/document', route => {
    renameSync(path, `${path}.saved`);
    return route.continue();
  }, { times: 1 });
  await retry.tap();
  await expectReviewCleared(page);
  renameSync(`${path}.saved`, path);
  await signIn(page, jo);
  await unlockDraft(page, code);
  await button(preview(page), 'Use this session').tap();
  await expect(retry).toBeEnabled();
  await expect(note(page)).not.toBeEditable();
  expect(await submissionID(page)).toBe(receipt.submission_id);
  expect(sends).toBe(1);
  const result = page.waitForResponse('**/api/review');
  await retry.tap();
  const recovered = await (await result).json();
  expect(recovered).toEqual({ ...receipt, instance: recovered.instance });
  await expect(preview(page)).toBeHidden();
  expect(sends).toBe(2);
  expect(cli('feedback', ready.review_id).events).toMatchObject([{ submission_id: receipt.submission_id }]);
});

for (const action of ['sign out', 'same reviewer', 'different reviewer', 'different reviewer in another tab'])
test(`handle an unavailable review after a pending send: ${action} @journey`, async ({ page, context, protectedReview }) => {
  const { start, path, cli } = protectedReview;
  const jo = user('Jo', 'commenter');
  const sam = user('Sam', 'commenter');
  // The browser listener stays active while the source is unavailable.
  // The independent --wait feedback reader instead exits on a missing source.
  const ready = await start([jo, sam], { wait: false });
  await gotoReview(page, ready.url);
  await signIn(page, jo);
  const body = 'Private until the source returns';
  await queueWorker(page, body);
  await useTool(page, 'Review & send', 'touch');
  const missing = page.waitForResponse(res => res.url().endsWith('/api/document') && res.status() === 404);
  await page.route('**/api/review', route => {
    // Let the preflight succeed and freeze the operation before losing the source.
    renameSync(path, `${path}.saved`);
    return route.abort();
  }, { times: 1 });
  await button(preview(page), 'Send review').tap();
  await missing;
  await expectReviewCleared(page);
  await expect(preview(page)).toBeHidden();
  await expect(page.locator('body')).not.toContainText(body);
  await expect(page.locator('#session-note')).toContainText('unconfirmed submission');
  await expect(page.locator('#account')).not.toHaveAttribute('hidden', '');

  const crossTab = action.endsWith('another tab');
  const login = crossTab ? await context.newPage() : page;
  if (crossTab) {
    await gotoReview(login, ready.url);
    await expectReviewCleared(login);
  }
  const actor = action.startsWith('different') ? sam : jo;
  const signOut = action === 'sign out';
  const status = action === 'same reviewer' ? 403 : 404;
  if (!crossTab && !signOut) {
    // The real login alone must decide a mismatch, even if its first
    // document response supplies no identity or snapshot.
    await login.route('**/api/document', route => route.fulfill({ status }), { times: 1 });
  }
  const changed = crossTab && page.waitForResponse('**/api/document');
  await signInUnavailable(login, actor, status);
  if (crossTab) expect((await changed).status()).toBe(404);
  await expectReviewCleared(page);
  await expect(page.locator('body')).not.toContainText(body);

  if (signOut) {
    const cookies = await context.cookies(ready.url);
    expect(cookies).toHaveLength(1);
    const revoked = page.waitForResponse('**/api/logout');
    await useTool(page, 'Sign out', 'touch');
    expect((await revoked).status()).toBe(200);
    await expectSignedOut(page);
    expect(await context.cookies(ready.url)).toHaveLength(0);
    // Prove revocation at the server, not just deletion in the browser.
    await context.addCookies(cookies);
  }
  renameSync(`${path}.saved`, path);
  if (signOut) {
    const rejected = page.waitForResponse('**/api/document');
    await page.reload();
    expect((await rejected).status()).toBe(401);
    await expectSignedOut(page);
  }
  await signIn(page, jo);
  await useTool(page, 'Review & send', 'touch');
  const restore = button(preview(page), 'Restore unconfirmed submission');
  await expect(items(page).locator('.review-body')).toHaveCount(0);
  await expect(button(preview(page), 'Retry submission')).toBeHidden();
  if (action === 'same reviewer') {
    await restore.tap();
    await expect(items(page).locator('.review-body')).toHaveText(body);
  } else {
    await expect(restore).toBeHidden();
  }
  expect(cli('feedback', ready.review_id).events).toEqual([]);
});

// Observe the receiving tab's actual channel, not a second subscriber that
// could run before the app. Hold only delivery, not the login or cookie.
async function observeLogins(page, hold = false) {
  await page.addInitScript(hold => {
    window.handledLogins = 0;
    window.BroadcastChannel = class extends BroadcastChannel {
      set onmessage(handle) {
        super.onmessage = event => {
          if (this.name !== 'doct:auth-changed' || event.data?.type !== 'login') return handle(event);
          const deliver = () => {
            handle(event);
            window.handledLogins++;
          };
          if (hold) window.deliverLogin = deliver;
          else deliver();
        };
      }
    };
  }, hold);
}

async function expectEmptyPreview(page, reviewer) {
  await expect(preview(page)).toBeVisible();
  await expect(preview(page).locator('#review-author')).toHaveText(reviewer.name);
  await expect(items(page).locator('.review-body')).toHaveCount(0);
  await expect(button(preview(page), 'Restore unconfirmed submission')).toBeHidden();
  await expect(button(preview(page), 'Retry submission')).toBeHidden();
  await expect(preview(page)).toBeVisible();
}

for (const state of ['in Preview', 'already quarantined'])
test(`discard a pending send ${state} when another tab switches accounts and back before a probe completes @journey`, async ({ page, context, protectedReview }) => {
  const { start, path, cli } = protectedReview;
  const jo = user('Jo', 'commenter');
  const sam = user('Sam', 'commenter');
  const ready = await start([jo, sam], { wait: false });
  await observeLogins(page);
  await gotoReview(page, ready.url);
  await signIn(page, jo);
  const body = 'Do not restore after an intervening login';
  await queueWorker(page, body);
  await useTool(page, 'Review & send', 'touch');

  const documentEndpoint = '**/api/document';
  const blocked = Promise.withResolvers();
  const release = Promise.withResolvers();
  const holdProbe = async route => {
    blocked.resolve();
    await release.promise;
    await route.abort();
  };
  await page.route('**/api/review', async route => {
    // Control the immediate post-send refresh, not just later stream updates.
    if (state === 'in Preview') await page.route(documentEndpoint, holdProbe);
    renameSync(path, `${path}.saved`);
    await route.abort();
  }, { times: 1 });
  await button(preview(page), 'Send review').tap();
  if (state === 'in Preview') {
    await expect(page.locator('#review-error')).toContainText(/not confirmed/i);
  } else {
    await expectReviewCleared(page);
    await expect(page.locator('#session-note')).toContainText('unconfirmed submission');
    await page.route(documentEndpoint, holdProbe);
  }

  const login = await context.newPage();
  await gotoReview(login, ready.url);
  await expectReviewCleared(login);
  if (state === 'in Preview') await expect(preview(page)).toBeVisible();
  const switched = await signInUnavailable(login, sam, 404);
  await expect.poll(() => page.evaluate(() => window.handledLogins)).toBe(1);
  await blocked.promise;
  await expect(preview(page)).toBeHidden();
  // The original tab cannot see Sam's cookie, even on an authenticated 404.
  const returned = await signInUnavailable(login, jo, 404);
  await expect.poll(() => page.evaluate(() => window.handledLogins)).toBe(2);
  expect(await switched.headerValue('Doct-Login-Order')).toBe('2');
  expect(await returned.headerValue('Doct-Login-Order')).toBe('3');
  // Reauthentication aborts the held browser requests before the test releases them.
  await page.unrouteAll({ behavior: 'ignoreErrors' });
  release.resolve();
  await expectReviewCleared(page);

  renameSync(`${path}.saved`, path);
  await signIn(page, jo);
  await useTool(page, 'Review & send', 'touch');
  await expectEmptyPreview(page, jo);
  await expect(page.locator('body')).not.toContainText(body);
  const stored = await page.evaluate(() => JSON.stringify([localStorage, sessionStorage]));
  for (const response of [switched, returned]) {
    const id = await response.headerValue('Doct-Reviewer-ID');
    expect(id).toBeTruthy();
    expect(stored).not.toContain(id);
  }
  expect(cli('feedback', ready.review_id).events).toEqual([]);
});

for (const restored of [false, true])
test(`discard a quarantined send on account switch after resume ${restored ? 'after another expiry' : 'before recovery'} @journey`, async ({ page, context, protectedReview }) => {
  const { start, resume, cli } = protectedReview;
  const jo = user('Jo', 'commenter');
  const sam = user('Sam', 'commenter');
  const ready = await start([jo, sam]);
  await observeLogins(page);
  await gotoReview(page, ready.url);
  await signIn(page, jo);
  const body = 'This send belongs to the original login';
  await queueWorker(page, body);
  await useTool(page, 'Review & send', 'touch');

  const attempts = [];
  await page.route('**/api/review', async route => {
    attempts.push(await submissionID(page));
    await context.clearCookies();
    await route.abort(); // The resulting real 401 leaves this tab without a poller.
  });
  async function expire(action) {
    await button(preview(page), action).tap();
    await expectReviewCleared(page);
    await expect(page.locator('#session-note')).toContainText('unconfirmed submission');
    await expect(page.locator('body')).not.toContainText(body);
  }
  await expire('Send review');
  await resume(ready);
  if (restored) {
    await signIn(page, jo);
    await useTool(page, 'Review & send', 'touch');
    await expect(items(page).locator('.review-body')).toHaveCount(0);
    await button(preview(page), 'Restore unconfirmed submission').tap();
    await expect(items(page).locator('.review-body')).toHaveText(body);
    expect(await submissionID(page)).toBe(attempts[0]);
    await expire('Retry submission');
    // The already verified listener must suffice even if the next probe
    // reveals nothing about the login that triggered it.
    await page.route('**/api/document', route => route.fulfill({ status: 401 }), { times: 1 });
  }

  const other = await context.newPage();
  await gotoReview(other, ready.url);
  await signIn(other, sam);
  await expect.poll(() => page.evaluate(() => window.handledLogins)).toBe(1);
  await expectReviewCleared(page);
  if (restored) await expect(page.locator('#session-note')).not.toContainText('unconfirmed submission');
  await expect(other.locator('body')).not.toContainText(body);

  await signIn(page, jo);
  await useTool(page, 'Review & send', 'touch');
  await expectEmptyPreview(page, jo);
  await expect(page.locator('body')).not.toContainText(body);
  expect(attempts).toHaveLength(restored ? 2 : 1);
  expect(cli('feedback', ready.review_id).events).toEqual([]);
});

for (const state of ['new send', 'awaiting restore', 'restored send', 'new send after resume', 'restored send after resume',
  'new send after two resumes', 'restored send after two resumes'])
test(`keep only work prepared after a delayed account switch: ${state} @journey`, async ({ page, context, protectedReview }) => {
  const { start, next, cli } = protectedReview;
  const jo = user('Jo', 'commenter');
  const sam = user('Sam', 'commenter');
  const ready = await start([jo, sam]);
  const body = 'Keep only the submission prepared after the switch';
  const older = !state.startsWith('new send');
  const restart = state.includes('resume');
  const twice = state.endsWith('two resumes');
  await observeLogins(page, true);
  await gotoReview(page, ready.url);
  await expect(tokenField(page)).toBeVisible();

  async function prepare() {
    await queueWorker(page, body);
    await useTool(page, 'Review & send', 'touch');
    await page.route('**/api/review', async route => {
      if (older) await context.clearCookies(); // The real refresh quarantines this send on 401.
      await route.abort();
    }, { times: 1 });
    await button(preview(page), 'Send review').tap();
  }

  if (older) {
    await signIn(page, jo);
    await prepare();
    await expectReviewCleared(page);
    await expect(page.locator('#session-note')).toContainText('unconfirmed submission');
  }
  if (restart && (older || twice)) await protectedReview.resume(ready);
  const other = await context.newPage();
  await gotoReview(other, ready.url);
  await signIn(other, sam);
  await expect.poll(() => page.evaluate(() => !!window.deliverLogin)).toBe(true);
  if (restart && (!older || twice)) {
    await other.close();
    if (older) {
      // Verify this listener for the original send, restore it and lose the
      // login again. Sam's real notice won't arrive until the next resume.
      await signIn(page, jo);
      await useTool(page, 'Review & send', 'touch');
      await button(preview(page), 'Restore unconfirmed submission').tap();
      await expect(items(page).locator('.review-body')).toHaveText(body);
      await page.route('**/api/review', async route => {
        await context.clearCookies();
        await route.abort();
      }, { times: 1 });
      await button(preview(page), 'Retry submission').tap();
      await expectReviewCleared(page);
      await expect(page.locator('#session-note')).toContainText('unconfirmed submission');
    }
    await protectedReview.resume(ready);
  }
  await signIn(page, jo);
  if (older) {
    await useTool(page, 'Review & send', 'touch');
    const restore = button(preview(page), 'Restore unconfirmed submission');
    await expect(restore).toBeVisible();
    if (state.startsWith('restored send')) {
      await restore.tap();
      await expect(items(page).locator('.review-body')).toHaveText(body);
    }
    await page.evaluate(() => window.deliverLogin());
    await expect(page.locator('#connection')).toHaveText('Live');
    if (!await preview(page).isVisible()) await useTool(page, 'Review & send', 'touch');
    await expectEmptyPreview(page, jo);
    expect(cli('feedback', ready.review_id).events).toEqual([]);
    return;
  }

  await prepare();
  await expect(page.locator('#review-error')).toContainText(/not confirmed/i);
  const id = await submissionID(page);
  await page.evaluate(() => window.deliverLogin());
  await expect(preview(page)).toBeVisible();
  await expect(items(page).locator('.review-body')).toHaveText(body);
  expect(await submissionID(page)).toBe(id);
  expect(cli('feedback', ready.review_id).events).toEqual([]);
  await button(preview(page), 'Retry submission').tap();
  await expect(preview(page)).toBeHidden();
  expect(await next()).toMatchObject({ event: 'review.submitted', author: jo.name, cursor: 1,
    submission_id: id, comments: [{ body }] });
});

test('clear a pending send at the verified resume limit even without Web Locks @journey', async ({ page, context, protectedReview }) => {
  const jo = user('Jo', 'commenter');
  const ready = await protectedReview.start([jo]);
  await page.addInitScript(() => Object.defineProperty(navigator, 'locks', { value: undefined }));
  await gotoReview(page, ready.url);
  await signIn(page, jo);
  const body = 'Never recover without the full verified history';
  await queueWorker(page, body);
  await useTool(page, 'Review & send', 'touch');
  await page.route('**/api/review', async route => {
    await context.clearCookies();
    await route.abort();
  }, { times: 1 });
  await button(preview(page), 'Send review').tap();
  await expectReviewCleared(page);

  // Real sign-ins identify each listener, even when no document is available.
  await page.route('**/api/document', route => route.fulfill({ status: 403 }));
  for (let restart = 0; restart < 16; restart++) {
    await protectedReview.resume(ready);
    await signInUnavailable(page, jo, 403);
    await expect(page.locator('#session-note')).toContainText('unconfirmed submission');
  }
  await page.unroute('**/api/document');
  await protectedReview.resume(ready);
  await tokenField(page).fill(jo.token);
  await button(page, 'Sign in').tap();
  await expect(page.locator('#session-note')).toContainText('Ask the host to check feedback');
  await expectReviewCleared(page);
  await signIn(page, jo);
  await useTool(page, 'Review & send', 'touch');
  await expectEmptyPreview(page, jo);
  await expect(page.locator('body')).not.toContainText(body);
  expect(protectedReview.cli('feedback', ready.review_id).events).toEqual([]);
});

for (const stage of ['queued', 'dispatched'])
test(`a peer login discards an older send but not a ${stage} sign-in @journey`, async ({ page, context, protectedReview }) => {
  const jo = user('Jo', 'commenter');
  const sam = user('Sam', 'commenter');
  const ready = await protectedReview.start([jo, sam]);
  await observeLogins(page, true);
  await gotoReview(page, ready.url);
  await signIn(page, jo);
  await queueWorker(page, 'Do not recover this send after a switch');
  await useTool(page, 'Review & send', 'touch');
  await page.route('**/api/review', async route => {
    await context.clearCookies();
    await route.abort();
  }, { times: 1 });
  await button(preview(page), 'Send review').tap();
  await expectReviewCleared(page);
  await expect(page.locator('#session-note')).toContainText('unconfirmed submission');

  const other = await context.newPage();
  await gotoReview(other, ready.url);
  await signIn(other, sam);
  await page.waitForFunction(() => !!window.deliverLogin);
  if (stage === 'queued') {
    await other.evaluate(() => new Promise(held => {
      navigator.locks.request('doct:login', () => new Promise(release => {
        window.releaseLogin = release;
        held();
      }));
    }));
  }
  const posted = Promise.withResolvers();
  await page.route('**/api/login', route => posted.resolve(route));
  await tokenField(page).fill(jo.token);
  await button(page, 'Sign in').tap();
  if (stage === 'queued') {
    await expect.poll(() => page.evaluate(async () => (await navigator.locks.query()).pending.length)).toBe(1);
  } else await posted.promise;
  await page.evaluate(() => window.deliverLogin());
  await expect(page.locator('#session-note')).toHaveText('Signing in…');
  await expect(page.locator('#name')).toBeEmpty();
  await expect(page.locator('#document')).toBeEmpty();
  if (stage === 'queued') await other.evaluate(() => window.releaseLogin());
  const signedIn = page.waitForResponse('**/api/login');
  await (await posted.promise).continue();
  expect(await (await signedIn).headerValue('Doct-Login-Order')).toBe('3');
  await expect(page.locator('#connection')).toHaveText('Live');
  await useTool(page, 'Review & send', 'touch');
  await expectEmptyPreview(page, jo);
  expect(protectedReview.cli('feedback', ready.review_id).events).toEqual([]);
});

test('order overlapping form sign-ins through a delayed login response and cookie change @journey', async ({ page, context, protectedReview }) => {
  const { start, ca, next } = protectedReview;
  const sam = user('Sam', 'commenter');
  const jo = user('Jo', 'commenter');
  const ready = await start([sam, jo]);
  const other = await context.newPage();
  await observeLogins(page, true);
  await gotoReview(other, ready.url);
  await gotoReview(page, ready.url);
  await expectSignedOut(other);
  await expectSignedOut(page);

  const first = Promise.withResolvers();
  const second = Promise.withResolvers();
  await other.route('**/api/login', route => first.resolve(route));
  await page.route('**/api/login', route => second.resolve(route));
  await tokenField(other).fill(sam.token);
  await button(other, 'Sign in').tap();
  const delayed = await first.promise;
  const { headers, body } = await deliver(delayed.request(), ca, context);
  expect(headers['doct-login-order']).toBe('1');
  await tokenField(page).fill(jo.token);
  await button(page, 'Sign in').tap();
  // Wait for actual contention, not an arbitrary pause after the second tap.
  await expect.poll(() => page.evaluate(async () => (await navigator.locks.query()).pending.length)).toBe(1);
  expect(await context.cookies(ready.url)).toHaveLength(0);
  await delayed.fulfill({ headers: { ...headers, 'set-cookie': headers['set-cookie'][0] }, body });

  const queued = await second.promise;
  const current = () => page.evaluate(async () => {
    const response = await fetch('/api/document');
    return { order: response.headers.get('Doct-Login-Order'), name: (await response.json()).actor.name };
  });
  await expect.poll(() => page.evaluate(() => !!window.deliverLogin)).toBe(true);
  expect(await current()).toEqual({ order: '1', name: sam.name });
  await queued.continue();
  await expect(page.locator('#connection')).toHaveText('Live');
  expect(await current()).toEqual({ order: '2', name: jo.name });

  // The delayed notice really does predate Jo's send. It must not erase it.
  const comment = 'Prepared only after the second cookie took effect';
  await queueWorker(page, comment);
  await useTool(page, 'Review & send', 'touch');
  await page.route('**/api/review', route => route.abort(), { times: 1 });
  await button(preview(page), 'Send review').tap();
  await expect(page.locator('#review-error')).toContainText(/not confirmed/i);
  const id = await submissionID(page);
  await page.evaluate(() => window.deliverLogin());
  await expect(items(page).locator('.review-body')).toHaveText(comment);
  await button(preview(page), 'Retry submission').tap();
  await expect(preview(page)).toBeHidden();
  expect(await next()).toMatchObject({ event: 'review.submitted', author: jo.name, cursor: 1,
    submission_id: id, comments: [{ body: comment }] });
});

for (const locks of ['with', 'without'])
test(`signing out during a dispatched login revokes its cookie without showing the late actor ${locks} Web Locks @journey`, async ({ page, context, protectedReview }) => {
  const sam = user('Sam', 'commenter');
  const ready = await protectedReview.start([sam]);
  if (locks === 'without') await page.addInitScript(() => Object.defineProperty(navigator, 'locks', { value: undefined }));
  const observer = await context.newPage();
  await observeLogins(observer);
  await gotoReview(observer, ready.url);
  await gotoReview(page, ready.url);
  await expectSignedOut(observer);
  await expectSignedOut(page);
  const posted = Promise.withResolvers();
  await page.route('**/api/login', route => posted.resolve(route));
  await tokenField(page).fill(sam.token);
  await button(page, 'Sign in').tap();
  const login = await posted.promise;
  const revoked = page.waitForResponse('**/api/logout');
  await useTool(page, 'Sign out', 'touch');
  await login.continue();
  expect((await revoked).status()).toBe(200);
  await expect.poll(() => observer.evaluate(() => window.handledLogins)).toBe(1);
  await expectSignedOut(page);
  expect(await context.cookies(ready.url)).toHaveLength(0);
});

for (const [scenario, fromQueue, success, missed] of [
  ['cancel a queued sign-in when the dispatched login fails', true, false, false],
  ['revoke a delayed successful login from the queued tab', true, true, false],
  ['cancel another tab’s earlier queued sign-in', false, true, false],
  ['cancel another tab’s earlier queued sign-in even if it missed logout events', false, true, true],
])
test(`signing out across tabs: ${scenario} @journey`, async ({ page, context, protectedReview }) => {
  const sam = user('Sam', 'commenter');
  const ready = await protectedReview.start([sam]);
  const other = await context.newPage();
  if (missed) {
    await page.addInitScript(() => {
      window.BroadcastChannel = undefined;
      window.addEventListener('storage', event => event.stopImmediatePropagation(), true);
    });
  }
  await gotoReview(other, ready.url);
  await gotoReview(page, ready.url);
  await expectSignedOut(other);
  await expectSignedOut(page);
  const first = Promise.withResolvers();
  await other.route('**/api/login', route => first.resolve(route));
  await tokenField(other).fill(sam.token);
  await button(other, 'Sign in').tap();
  const held = await first.promise;
  const reply = success && await deliver(held.request(), protectedReview.ca, context);
  let attempts = 0;
  page.on('request', req => { if (req.url().endsWith('/api/login')) attempts++; });
  await tokenField(page).fill(sam.token);
  await button(page, 'Sign in').tap();
  await expect.poll(() => page.evaluate(async () => (await navigator.locks.query()).pending.length)).toBe(1);

  const initiator = fromQueue ? page : other;
  const revoked = initiator.waitForResponse('**/api/logout');
  await useTool(initiator, 'Sign out', 'touch');
  await expect(initiator.locator('#session-note')).toHaveText('Signing out…');
  if (!fromQueue && !missed) await expect(page.locator('#session-note')).toContainText('sign-out in another tab');
  expect(await context.cookies(ready.url)).toHaveLength(0);
  if (success) {
    await held.fulfill({ headers: { ...reply.headers, 'set-cookie': reply.headers['set-cookie'][0] }, body: reply.body });
  } else {
    await held.abort();
  }
  // No cookie existed before the held response. Only its installation can
  // turn the real logout into a 200 instead of an already-ended session.
  expect((await revoked).status()).toBe(success ? 200 : 401);
  await expectSignedOut(initiator);
  await expect(tokenField(fromQueue ? other : page)).toBeEnabled();
  expect(attempts).toBe(0);
  expect(await context.cookies(ready.url)).toHaveLength(0);
  expect(await page.evaluate(async () => (await fetch('/api/document')).status)).toBe(401);
  if (missed) await signIn(page, sam);
});

async function expectSignOutRequest(page) {
  await expectReviewCleared(page);
  await expect(page.locator('#session-note')).toContainText('Check that tab for confirmation');
  await expect(page.locator('#account')).not.toHaveAttribute('hidden', '');
}

test('a peer clears private work without claiming a failed sign-out succeeded @journey', async ({ page, context, protectedReview }) => {
  const jo = user('Jo', 'commenter');
  const ready = await protectedReview.start([jo]);
  await gotoReview(page, ready.url);
  await signIn(page, jo);
  const peer = await context.newPage();
  await gotoReview(peer, ready.url);
  await expect(peer.locator('#connection')).toHaveText('Live');
  await queueWorker(peer, 'Remove this work on request');
  const held = Promise.withResolvers();
  await page.route('**/api/logout', route => held.resolve(route));
  await useTool(page, 'Sign out', 'touch');
  const logout = await held.promise;
  await expectSignOutRequest(peer);
  await expect(items(peer)).toHaveCount(0);
  await logout.abort();
  await expect(button(page, 'Retry sign out')).toBeVisible();
  await expectSignOutRequest(peer);
  expect(await peer.evaluate(async () => (await fetch('/api/document')).status)).toBe(200);
  await useTool(peer, 'Sign out', 'touch');
  await expectSignedOut(peer);
  expect(await peer.evaluate(async () => (await fetch('/api/document')).status)).toBe(401);
});

test('a guarded sign-out does not claim success or revoke a replacement login @journey', async ({ page, context, protectedReview }) => {
  const sam = user('Sam', 'commenter');
  const jo = user('Jo', 'commenter');
  const ready = await protectedReview.start([sam, jo]);
  const other = await context.newPage();
  await gotoReview(other, ready.url);
  await expectSignedOut(other);
  await gotoReview(page, ready.url);
  await signIn(page, sam);
  const first = Promise.withResolvers();
  await other.route('**/api/login', route => first.resolve(route));
  await tokenField(other).fill(jo.token);
  await button(other, 'Sign in').tap();
  const held = await first.promise;
  const guarded = page.waitForResponse('**/api/logout');
  await useTool(page, 'Sign out', 'touch');
  await expect(page.locator('#document')).toBeEmpty();
  await expect.poll(() => page.evaluate(async () => (await navigator.locks.query()).pending.length)).toBe(1);
  await held.continue();
  expect((await guarded).status()).toBe(409);
  await expectReviewCleared(page);
  await expect(page.locator('#session-note')).toContainText('active session changed');
  await expectSignOutRequest(other);
  expect(await page.evaluate(async () => (await (await fetch('/api/document')).json()).actor.name)).toBe(jo.name);
  await useTool(page, 'Sign out', 'touch');
  await expectSignedOut(page);
  expect(await page.evaluate(async () => (await fetch('/api/document')).status)).toBe(401);
});

for (const change of ['same reviewer via notification', 'same reviewer via stale snapshot', 'different reviewer', 'logout then immediate reauthentication'])
test(`handle a pending send across tabs after ${change} @journey`, async ({ page, context, protectedReview }) => {
  const { start, next, cli } = protectedReview;
  const jo = user('Jo', 'commenter');
  const sam = user('Sam', 'commenter');
  const ready = await start([jo, sam]);
  const notification = change.endsWith('via notification');
  const switched = change === 'different reviewer';
  const loggedOut = change.startsWith('logout');
  const recover = !switched && !loggedOut;
  if (!notification) {
    await page.addInitScript(() => {
      // Exercise the snapshot path even if the tab missed all auth events.
      window.BroadcastChannel = undefined;
      window.addEventListener('storage', event => event.stopImmediatePropagation(), true);
    });
  }
  const other = await context.newPage();
  if (!loggedOut) {
    await gotoReview(other, ready.url);
    await expect(tokenField(other)).toBeVisible();
  }
  await gotoReview(page, ready.url);
  await signIn(page, jo);
  if (loggedOut) {
    await gotoReview(other, ready.url);
    await expect(other.locator('#connection')).toHaveText('Live');
  }
  const body = 'Private pending content across tabs';
  await queueWorker(page, body);
  await useTool(page, 'Review & send', 'touch');
  let sends = 0;
  page.on('request', req => {
    if (req.url().endsWith('/api/review')) sends++;
  });
  await page.route('**/api/review', route => route.abort(), { times: 1 });
  await button(preview(page), 'Send review').tap();
  await expect(page.locator('#review-error')).toContainText(/not confirmed/i);
  const submission = (await page.locator('#submission-id').textContent()).trim();
  expect(submission).toMatch(/^Submission \S+$/);

  // No stale document response can invalidate the view before the login
  // notification, and no intermediate 401 can be observed during logout.
  const documentEndpoint = '**/api/document';
  await page.route(documentEndpoint, route => route.abort());
  if (loggedOut) {
    await useTool(other, 'Sign out', 'touch');
    await expect(tokenField(other)).toBeEnabled();
  }
  await signIn(other, switched ? sam : jo);
  if (notification) await expect(preview(page)).toBeHidden();
  await page.unroute(documentEndpoint);

  if (notification) {
    await expect(page.locator('#connection')).toHaveText('Live');
  } else {
    await expectReviewCleared(page);
    await expect(page.locator('#session-note')).toContainText(loggedOut ? 'sign-out in another tab' : 'active session changed');
    // Going back to the original account must not resurrect discarded work.
    await signIn(page, jo);
  }

  await expect(preview(page)).toBeHidden();
  await expect(page.locator('body')).not.toContainText(body);
  await useTool(page, 'Review & send', 'touch');
  const restore = button(preview(page), 'Restore unconfirmed submission');
  const retry = button(preview(page), 'Retry submission');
  await expect(items(page).locator('.review-body')).toHaveCount(0);
  await expect(retry).toBeHidden();
  const stored = await page.evaluate(() => JSON.stringify([localStorage, sessionStorage]));
  for (const value of [body, jo.token, sam.token, submission.split(' ').at(-1)]) expect(stored).not.toContain(value);
  expect(sends).toBe(1);
  expect(cli('feedback', ready.review_id).events).toEqual([]);

  if (!recover) {
    await expect(restore).toBeHidden();
    return;
  }
  await restore.tap();
  await expect(items(page).locator('.review-body')).toHaveText(body);
  await expect(page.locator('#submission-id')).toHaveText(submission);
  expect(sends).toBe(1);
  await retry.tap();
  await expect(preview(page)).toBeHidden();
  expect(sends).toBe(2);
  expect(await next()).toMatchObject({ event: 'review.submitted', author: jo.name, cursor: 1,
    submission_id: submission.split(' ').at(-1), comments: [{ body }] });
});

test('offer explicit draft restore only to the same authenticated account and finish only to the designated reviewer @journey', async ({ page, protectedReview }) => {
  const { start, next, cli } = protectedReview;
  const jo = user('Jo', 'commenter');
  const reader = user('Sam', 'reader');
  const finisher = { ...user('Ada', 'commenter'), review_finish: true };
  const ready = await start([jo, reader, finisher]);
  await gotoReview(page, ready.url);
  await signIn(page, jo);
  const body = 'Unpublished phone draft';
  await queueWorker(page, body);
  await useTool(page, 'Review & send', 'touch');
  const secret = await protectDraft(page);
  await page.keyboard.press('Escape');
  await useTool(page, 'Sign out', 'touch');
  await expect(tokenField(page)).toBeVisible();

  await signIn(page, reader);
  await expect(button(page, 'Review & send')).toBeHidden();
  await expect(button(page, 'Finish review')).toBeHidden();
  await expect(page.locator('body')).not.toContainText(body);
  await useTool(page, 'Sign out', 'touch');
  await signIn(page, jo);
  await unlockDraft(page, secret);
  const rebind = button(preview(page), 'Use this session');
  await expect(rebind).toBeVisible();
  await rebind.tap();
  await expect(items(page).locator('.review-body')).toHaveText(body);
  await submit(page);
  expect(await next()).toMatchObject({ event: 'review.submitted', author: jo.name, cursor: 1 });
  await useTool(page, 'Sign out', 'touch');

  await signIn(page, finisher);
  await useTool(page, 'Finish review', 'touch');
  await submit(page, true);
  expect(await next()).toMatchObject({ event: 'review.finished', author: finisher.name, cursor: 2 });
  expect(cli('feedback', ready.review_id)).toMatchObject({ finished: true, cursor: 2 });
});

const wholeHTML = (kind, id) => ({ kind: 'artifact', artifact: { kind: `html-${kind}`, key: `id:${id}` } });
const byteRange = (content, quote) => {
  const start = Buffer.from(content).indexOf(quote);
  expect(start).toBeGreaterThanOrEqual(0);
  return { start, end: start + Buffer.byteLength(quote) };
};

test('queue whole HTML objects by touch and keyboard and deliver exact source over HTTPS @journey', async ({ page, protectedReview }) => {
  const { start, next, cli, path } = protectedReview;
  const jo = user('Jo', 'commenter');
  const passage = 'Café <strong>workers</strong> hand over the lease.';
  const selections = [
    { label: 'figure', target: wholeHTML('figure', 'handoff'), quote:
      `<figure data-doct-artifact="handoff"><p>${passage}</p><figcaption>Lease handoff</figcaption></figure>` },
    { label: 'table', target: wholeHTML('table', 'limits'), quote:
      '<table data-doct-artifact="limits"><caption>Retry limits</caption><tr><th>Worker</th><td>2</td></tr></table>' },
    { label: 'code block', target: wholeHTML('code', 'backoff'), quote:
      '<pre data-doct-artifact="backoff"><code>wait(2)\r\nretry()</code></pre>' },
  ];
  const heading = '<h1>Café 🧰 recovery</h1>\r\n';
  const content = heading + selections.map(selection => selection.quote).join('\r\n') +
    `\r\n<figure data-doct-html-artifact-start="${Buffer.byteLength(heading)}"><figcaption>Unidentified figure</figcaption></figure>`;
  const ready = await start([jo], { content });
  await gotoReview(page, ready.url);
  await signIn(page, jo);
  const article = page.getByRole('article', { name: 'Document' });
  await expect(button(page, 'Artifacts')).toBeHidden();
  const figureAction = button(article, 'Comment on figure');
  await expect(figureAction).toHaveCount(1);
  await article.focus();
  await page.keyboard.press('Tab');
  await expect(figureAction).toBeFocused();

  for (const [index, selection] of selections.entries()) {
    const action = button(article, `Comment on ${selection.label}`);
    await expect(action).toBeVisible();
    // Firefox can report an exact CSS 44px target as 43.999984px.
    expect((await action.boundingBox()).height).toBeGreaterThanOrEqual(44 - 1 / 1024);
    if (index === 0) await action.tap();
    else {
      await action.focus();
      await expect(action).toBeFocused();
      await page.keyboard.press('Space');
    }
    await expect(message(page)).toBeFocused();
    await expect(page.locator('#composer-target')).toHaveText(`Whole ${selection.label} ${selection.target.artifact.key}`);
    await expect(page.locator('#composer blockquote')).toHaveJSProperty('textContent', selection.quote);
    await expect.poll(() => page.evaluate(() => {
      const sheetTop = document.querySelector('#threads').getBoundingClientRect().top;
      const toolbarBottom = document.querySelector('.bar').getBoundingClientRect().bottom;
      return sheetTop > toolbarBottom && document.documentElement.scrollWidth === innerWidth;
    })).toBe(true);
    await message(page).fill(`Review the entire ${selection.label}.`);
    if (index === 0) await button(page, 'Queue comment').tap();
    else await button(page, 'Queue comment').press('Enter');
    await expect(page.locator('#threads')).toBeHidden();
  }

  // A passage inside the indexed figure still uses the ordinary text path.
  await useTool(page, 'Comment on passage', 'touch');
  await page.locator('#results button').filter({ hasText: 'Café workers hand over the lease.' }).tap();
  await expect(page.locator('#composer blockquote')).toHaveJSProperty('textContent', passage);
  await message(page).fill('Also check the exact wording.');
  await button(page, 'Queue comment').tap();
  expect(cli('feedback', ready.review_id).events).toEqual([]);

  await useTool(page, 'Review & send', 'touch');
  await expect(items(page).locator('.review-body')).toHaveText([
    ...selections.map(({ label }) => `Review the entire ${label}.`), 'Also check the exact wording.',
  ]);
  const receipt = await submit(page);
  expect(receipt.thread_ids).toHaveLength(4);
  const delivery = await next();
  expect(delivery).toMatchObject({
    event: 'review.submitted', revision: ready.revision, author: jo.name, submission_id: receipt.submission_id,
    comments: selections.map(({ label, quote, target }, index) => {
      const range = byteRange(content, quote);
      return { thread_id: receipt.thread_ids[index], body: `Review the entire ${label}.`, quote, target, ...range,
        location: { state: 'attached', ...range } };
    }).concat({ thread_id: receipt.thread_ids[3], quote: passage, ...byteRange(content, passage) }),
  });
  expect(delivery.comments[3].target).toBeUndefined();
  expect(readFileSync(path, 'utf8')).toBe(content);
});

for (const [width, finish] of [[360, 'queue'], [1240, 'cancel']]) {
  test(`${finish} an HTML object comment and return to its control when Comments was already open @journey`, async ({ page, protectedReview }) => {
    const jo = user('Jo', 'commenter');
    const spacer = '<p>Record the checkpoint.</p>'.repeat(32);
    const ready = await protectedReview.start([jo], { content:
      `<h1>Recovery guide</h1>${spacer}<figure data-doct-artifact="handoff"><figcaption>Lease handoff</figcaption></figure>${spacer}` });
    await page.setViewportSize({ width, height: 720 });
    await gotoReview(page, ready.url);
    await signIn(page, jo);
    const article = page.getByRole('article', { name: 'Document' });
    const heading = article.getByRole('heading', { name: 'Recovery guide' });
    const action = button(article, 'Comment on figure');
    const rail = page.locator('#threads');
    await expect(heading).toBeInViewport();
    await openComments(page);
    await expect(rail).toBeVisible();
    const earlier = await page.evaluate(() => scrollY);

    await action.evaluate(el => el.scrollIntoView({ block: 'center' }));
    expect(await page.evaluate(start => scrollY - start, earlier)).toBeGreaterThan(400);
    if (finish === 'queue') await action.tap();
    else await action.press('Enter');
    await expect(message(page)).toBeFocused();
    await expect(page.locator('#composer-target')).toContainText('id:handoff');
    await message(page).fill('Check the whole figure.');
    if (finish === 'queue') await button(page, 'Queue comment').tap();
    else await page.locator('#cancel').press('Enter');

    await expect(rail).toBeHidden();
    await expect(action).toBeFocused();
    await expect(action).toBeInViewport();
    await expect(heading).not.toBeInViewport();
  });
}

test('show the uniquely moved HTML object to a reader but refuse duplicate and missing claims @journey', async ({ page, protectedReview }) => {
  const { start, next, cli, path } = protectedReview;
  const jo = user('Jo', 'commenter');
  const reader = user('Sam', 'reader');
  const target = wholeHTML('figure', 'handoff');
  const quote = '<figure data-doct-artifact="handoff"><figcaption>Lease handoff</figcaption></figure>';
  const content = `<h1>Café recovery</h1>${quote}`;
  const ready = await start([jo, reader], { content });
  await gotoReview(page, ready.url);
  await signIn(page, jo);
  const article = page.getByRole('article', { name: 'Document' });
  await button(article, 'Comment on figure').tap();
  await message(page).fill('Who hands over this lease?');
  await button(page, 'Queue comment').tap();
  await useTool(page, 'Review & send', 'touch');
  const { thread_ids: [id] } = await submit(page);
  expect(await next()).toMatchObject({ comments: [{ thread_id: id, quote, target }] });

  const decoy = '<figure><figcaption>Lease handoff</figcaption></figure>';
  const moved = '<figure data-doct-artifact="handoff"><figcaption>New owner signs off</figcaption></figure>';
  const nested = `<details><summary>Protocol</summary><details><summary>Handoff</summary>${moved}</details></details>`;
  const current = (title, objects) => `<h1>${title}</h1>${decoy}` +
    '<p>Review the next recorded checkpoint.</p>'.repeat(16) + objects;
  const movedSource = current('Updated café recovery', nested);
  writeFileSync(path, movedSource);
  await expect(article.getByRole('heading', { name: 'Updated café recovery' })).toBeVisible();
  const evidence = cli('feedback', ready.review_id).events[0].comments[0];
  const currentRange = byteRange(movedSource, moved);
  expect(evidence).toMatchObject({
    thread_id: id, quote, target, ...byteRange(content, quote), current_quote: moved,
    location: { state: 'attached', ...currentRange },
  });

  await useTool(page, 'Sign out', 'touch');
  await signIn(page, reader);
  await expect(button(article, 'Comment on figure')).toHaveCount(0);
  await expect(button(page, 'Review & send')).toBeHidden();
  await expect(page.locator('#composer')).toBeHidden();
  await openComments(page);
  const entry = card(page, id);
  const show = button(entry, 'Show target');
  await expect(entry.locator('blockquote').first()).toHaveJSProperty('textContent', quote);
  await expand(entry, 'Target details');
  await expect(entry.locator('mark')).toHaveText(moved);
  const details = article.locator('details');
  await expect(details.nth(0)).toHaveJSProperty('open', false);
  await expect(details.nth(1)).toHaveJSProperty('open', false);
  await show.press('Enter');
  await expect(details.nth(0)).toHaveJSProperty('open', true);
  await expect(details.nth(1)).toHaveJSProperty('open', true);
  const live = article.locator('figure').filter({ hasText: 'New owner signs off' });
  await expect(live).toBeFocused();
  await expect(live).toBeInViewport();
  await expect(page.locator('#threads')).toBeHidden();
  await button(article, 'Open figure discussion').tap();
  await expect(entry).toContainText('Who hands over this lease?');

  await useTool(page, 'Sign out', 'touch');
  await signIn(page, jo);
  for (const [title, objects, state] of [
    ['Duplicate claim', nested + '<pre data-doct-artifact="handoff">A different kind claims the same ID.</pre>', 'ambiguous'],
    ['Missing claim', '', 'detached'],
  ]) {
    writeFileSync(path, current(title, objects));
    await expect(article.getByRole('heading', { name: title })).toBeVisible();
    await openComments(page);
    await expect(entry.locator('.placement')).toContainText(`Unplaced · ${state}`);
    await expect(show).toHaveCount(0);
    await expect(button(article, 'Comment on figure')).toHaveCount(0);
    await expect(button(article, 'Comment on code block')).toHaveCount(0);
    await expect(button(article, 'Open figure discussion')).toHaveCount(0);
    expect(cli('feedback', ready.review_id).events[0].comments[0]).toMatchObject({ quote, target, location: { state } });
  }
});
