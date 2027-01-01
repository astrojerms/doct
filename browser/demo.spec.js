const { expect } = require('@playwright/test');
const { execFileSync, spawn } = require('node:child_process');
const { once } = require('node:events');
const { mkdirSync, readFileSync, realpathSync } = require('node:fs');
const { join } = require('node:path');
const { createInterface } = require('node:readline');
const { test, openLive } = require('./open');
const { button, useTool } = require('./discussion');

// The normal fixture builds the checkout. Time an installed copy without rebuilding it.
if (process.env.DOCT_BINARY) test.use({ binary: realpathSync(process.env.DOCT_BINARY) });

async function browserURL(server) {
  const timer = setTimeout(() => server.kill('SIGKILL'), 10000);
  try {
    for await (const line of createInterface({ input: server.stdout })) {
      if (line.startsWith('Browser: ')) {
        const url = line.slice('Browser: '.length);
        expect(url).toMatch(/^http:\/\/127\.0\.0\.1:\d+$/);
        return url;
      }
    }
    throw new Error('doct demo exited without a browser URL');
  } finally {
    clearTimeout(timer);
  }
}

async function selectPassage(page, quote) {
  // Measure the painted passage, then let the mouse make the actual selection.
  const paragraph = page.locator('#document p').filter({ hasText: 'Retry failed jobs after 30 seconds.' });
  await expect(paragraph).toBeVisible();
  const run = paragraph.locator('span[data-start]').filter({ hasText: quote });
  await run.scrollIntoViewIfNeeded();
  const { left, right, y } = await run.evaluate((span, quote) => {
    const text = span.firstChild;
    const offset = text.textContent.indexOf(quote);
    const range = new Range();
    range.setStart(text, offset);
    range.setEnd(text, offset + quote.length);
    const rect = range.getBoundingClientRect();
    return { left: rect.left, right: rect.right, y: rect.top + rect.height / 2 };
  }, quote);
  await page.mouse.move(left + 1, y);
  await page.mouse.down();
  await page.mouse.move(right - 1, y, { steps: 5 });
  await page.mouse.up();
  expect(await page.evaluate(() => getSelection().toString())).toBe(quote);
}

for (const html of [false, true]) test(`send a first inline comment from doct demo${html ? ' --html' : ''} in a clean browser`, { tag: '@journey' },
  async ({ page, browser, browserName, binary, workDir }) => {
    const cwd = join(workDir, 'empty'), home = join(workDir, 'home');
    for (const dir of [cwd, home]) mkdirSync(dir, { mode: 0o700 });
    const env = { ...process.env, HOME: home, XDG_CONFIG_HOME: home, XDG_STATE_HOME: home,
      DOCT_AUTHOR: undefined, DOCT_TOKEN: undefined, DOCT_ORIGIN: undefined };
    const cli = (...args) => JSON.parse(execFileSync(binary, [...args, '--json'], { cwd, env, timeout: 10000 }));
    const author = 'Jo', quote = '30 seconds', body = 'Why wait that long?';
    const started = performance.now();
    const server = spawn(binary, html ? ['demo', '--html'] : ['demo'], { cwd, env, stdio: ['pipe', 'pipe', 'inherit'] });
    const exited = once(server, 'exit');
    let path, source, saved, elapsed;
    try {
      await openLive(page, await browserURL(server));
      const { sessions } = cli('sessions');
      expect(sessions).toHaveLength(1);
      const { review_id, document_id } = sessions[0];
      path = sessions[0].path;
      source = readFileSync(path);
      const start = source.indexOf(quote), end = start + Buffer.byteLength(quote);
      expect(start).toBeGreaterThanOrEqual(0);
      const reviewer = page.getByRole('textbox', { name: 'Reviewer', exact: true });
      if (html) {
        const more = page.locator('#review-tools > summary');
        await more.press('Enter');
        await reviewer.fill(author);
        await more.press('Enter');
        await page.locator('#document summary').filter({ hasText: 'How to leave feedback' }).press('Enter');
        await expect(page.getByText('Your question is still private.', { exact: false })).toBeVisible();
        await useTool(page, 'Outline');
        await button(page.locator('#results'), 'Retry policy').press('Enter');
        const retry = page.getByRole('heading', { name: 'After a failed job' });
        await expect(page.locator('#document section').filter({ has: retry })).toBeFocused();
        await expect(retry).toBeInViewport();
        const timeline = page.getByRole('img', { name: 'Retry timeline: failure, wait thirty seconds, then retry' });
        await expect(timeline).toBeVisible();
        await expect.poll(() => timeline.evaluate(el => el.naturalWidth)).toBe(480);
        await button(page, 'Comment on figure').press('Enter');
        const composer = page.locator('#composer');
        await expect(composer.locator('blockquote')).toContainText('data-doct-artifact="retry-timeline"');
        await button(composer, 'Cancel').press('Enter');
        await expect(composer).toBeHidden();
      } else await reviewer.fill(author);
      await selectPassage(page, quote);
      await button(page, 'Comment').click();
      await page.locator('#message').fill(body);
      await button(page, 'Queue comment').click();
      await expect(page.locator('#unsent-count')).toContainText('1 unsent');
      await button(page, html ? 'Review & send' : 'Preview review').click();
      const preview = page.locator('#review-preview');
      await expect(preview.locator('blockquote')).toHaveText([quote]);
      await expect(preview.locator('.review-body')).toHaveText([body]);
      expect(cli('threads', path).threads).toEqual([]);
      expect(cli('feedback', review_id).events).toEqual([]);

      await button(preview, 'Send review').click();
      await expect(preview).toBeHidden();
      const feedback = cli('feedback', review_id);
      expect(feedback).toMatchObject({ document_id, cursor: 1, finished: false, events: [{
        event: 'review.submitted', author, comments: [{ start, end, quote, body, stale: false }],
      }] });
      elapsed = performance.now() - started;
      const { revision, comments: [comment] } = feedback.events[0];
      saved = { document_id, revision, threads: [{ id: comment.thread_id, original_quote: quote,
        location: { state: 'attached', start, end }, messages: [{ id: comment.message_id, author, body }] }] };
    } finally {
      const timer = setTimeout(() => server.kill('SIGKILL'), 5000);
      try {
        server.kill('SIGINT');
        const [code, signal] = await exited;
        expect(code, `doct demo stopped by ${signal}`).toBe(0);
      } finally {
        clearTimeout(timer);
      }
    }
    expect(cli('threads', path)).toMatchObject(saved);
    expect(readFileSync(path)).toEqual(source);
    console.log(`Automated doct demo${html ? ' --html' : ''} → ${browserName} ${browser.version()} (${process.platform}/${process.arch})` +
      ` → first saved inline comment: ${(elapsed / 1000).toFixed(3)}s (target <60s)`);
  });
