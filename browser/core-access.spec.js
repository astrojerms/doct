const { expect } = require('@playwright/test');
const { writeFileSync } = require('node:fs');
const { join } = require('node:path');
const { test, gotoReview, openLive, painted } = require('./open');
const { button, useTool } = require('./discussion');

async function findSourceMatch(page, text) {
  await useTool(page, 'Search');
  const query = page.locator('#query');
  await query.fill(text);
  await query.press('Enter');
  await expect(button(page, 'Comment on match')).toBeFocused();
}

test('cancel and post on the second exact match in an ordinary review by keyboard', { tag: '@journey' }, async ({ page, session }) => {
  await page.setViewportSize({ width: 320, height: 568 });
  const context = 'Other notes.\n\n'.repeat(22);
  const source = `é queue first.\n\n${context}Use a **queue** here.\n\n${context}`;
  const url = await session.open(source);
  const keys = page.keyboard;
  const article = page.getByRole('article', { name: 'Document' });
  const second = article.getByText('queue', { exact: true });
  const composer = page.locator('#composer');
  const comment = composer.getByRole('textbox', { name: 'Comment' });
  const start = Buffer.byteLength(source.slice(0, source.lastIndexOf('queue')));
  const body = 'Can this queue be shared?';
  await article.focus();

  async function composeOnSecondMatch() {
    await keys.press('/');
    await expect(page.locator('#query')).toBeFocused();
    await keys.insertText('queue');
    await keys.press('ArrowDown');
    await keys.press('ArrowDown');
    await expect(page.getByRole('dialog', { name: 'Search' }).getByRole('button', {
      name: new RegExp(`^Source · bytes ${start}–${start + 5}`),
    })).toBeFocused();
    await keys.press('Enter');
    await expect(button(page, 'Comment on match')).toBeFocused();
    await keys.press('Enter');
    await expect(comment).toBeFocused();
    await expect(composer.locator('blockquote')).toHaveText('queue');
  }

  await composeOnSecondMatch();
  await keys.insertText('Do not post this.');
  await keys.press('Tab');
  await expect(button(composer, 'Cancel')).toBeFocused();
  await keys.press('Enter');
  await expect(composer).toBeHidden();
  await expect(article).toBeFocused();
  await expect(second).toBeInViewport();
  expect(session.cli('threads', url).threads).toEqual([]);

  await composeOnSecondMatch();
  await expect(comment).toHaveValue('');
  await keys.insertText(body);
  await keys.press('Tab');
  await keys.press('Tab');
  await expect(button(composer, 'Post comment')).toBeFocused();
  await keys.press('Enter');
  await expect(page.getByRole('complementary', { name: 'Threads' }).getByText(body)).toBeVisible();
  expect(session.cli('threads', url).threads).toMatchObject([{
    original_quote: 'queue', location: { state: 'attached', start, end: start + 5 }, messages: [{ body }],
  }]);
});

test('reveal an exact HTML Search match after collapsed leading whitespace', async ({ page, session, workDir }) => {
  await page.setViewportSize({ width: 320, height: 568 });
  const file = join(workDir, 'recovery.html');
  const spacer = '<p>Recovery checkpoint.</p>'.repeat(30);
  const quote = '  <p>Check the <strong>worker</strong> lease before retrying.';
  writeFileSync(file, `<h1>Recovery report</h1>${spacer}<details><summary>Retry policy</summary>` +
    `<p>Read the policy first.</p>${quote}</p></details>${spacer}`);
  await openLive(page, await session.start(undefined, file));

  const article = page.getByRole('article', { name: 'Document' });
  const disclosure = article.locator('details');
  const worker = disclosure.locator('strong');
  await expect(disclosure).toHaveJSProperty('open', false);
  await expect(worker).not.toBeInViewport();

  await useTool(page, 'Search');
  const query = page.locator('#query');
  await query.fill(quote);
  await query.press('Enter');

  await expect(disclosure).toHaveJSProperty('open', true);
  await expect(article).toBeFocused();
  await expect(worker).toBeInViewport({ ratio: 1 });
  await expect(disclosure.getByText('lease before retrying.', { exact: true })).toBeInViewport({ ratio: 1 });
});

test('reveal current HTML Search text instead of a comparison annotation', async ({ page, session, workDir }) => {
  await page.setViewportSize({ width: 320, height: 568 });
  const file = join(workDir, 'comparison.html');
  const spacer = '<p>Review checkpoint.</p>'.repeat(30);
  const opening = '  <!-- Retry policy --><p>';
  const source = text => `<h1>Queue report</h1>${spacer}${opening}${text}</p>${spacer}`;
  writeFileSync(file, source(`${'RETIRED '.repeat(120)}END!`));
  await openLive(page, await session.start(undefined, file));

  await page.locator('#round > summary').press('Enter');
  await button(page, 'Mark reviewed').press('Enter');
  await expect(page.locator('#round-baseline')).toContainText('available');
  const current = 'Current worker lease.';
  writeFileSync(file, source(current));
  const article = page.getByRole('article', { name: 'Document' });
  const text = article.getByText(current, { exact: true });
  await expect(text).toBeAttached();

  await button(page, 'Compare').press('Enter');
  const ghost = article.locator('[data-ghost="changed"]');
  await expect(ghost.locator('del')).toContainText('RETIRED');
  await expect(text).not.toBeInViewport();

  await useTool(page, 'Search');
  const query = page.locator('#query');
  await query.fill(opening + current);
  await query.press('Enter');

  await expect(text).toBeInViewport({ ratio: 1 });
  await expect(ghost.locator('.ghost-label')).not.toBeInViewport();
});

test('focus exact source for an HTML Search match with no visible text', async ({ page, session, workDir }) => {
  const file = join(workDir, 'spacing.html');
  const quote = '     </p><p>     ';
  writeFileSync(file, `<h1>Spacing report</h1><p>Before the spacing.${quote}After the spacing.</p>`);
  await openLive(page, await session.start(undefined, file));

  await useTool(page, 'Search');
  const query = page.locator('#query');
  await query.fill(quote);
  await query.press('Enter');

  const evidence = page.getByRole('region', { name: 'Source match' });
  await expect(evidence).toBeFocused();
  await expect(evidence.locator('mark')).toHaveJSProperty('textContent', quote);
  await expect(evidence.locator('mark')).toBeInViewport();
});

test('restore a saved passage while a different exact match is active', async ({ page, session }) => {
  await page.setViewportSize({ width: 320, height: 568 });
  await session.open('Review the **orchard** plan.\n\n```\nrendezvous\n```\n');
  const body = 'Check the planting date.';
  const article = page.getByRole('article', { name: 'Document' });
  const composer = page.locator('#composer');
  const comment = composer.getByRole('textbox', { name: 'Comment' });
  const drafts = page.getByRole('region', { name: 'Saved drafts' });

  await article.getByText('orchard', { exact: true }).dblclick();
  await button(page, 'Comment').click();
  await comment.fill(body);
  await page.reload();
  await expect(drafts).toContainText(body);

  await findSourceMatch(page, 'rendezvous');
  await button(drafts, 'Restore draft').press('Enter');
  await expect(comment).toHaveValue(body);
  await expect(composer.locator('blockquote')).toHaveText('orchard');
  await expect.poll(() => painted(page, 'draft')).toEqual(['orchard']);

  await button(composer, 'Cancel').press('Enter');
  await expect(composer).toBeHidden();
  await expect(article).toBeFocused();
});

for (const action of ['Escape', 'Clear selection']) {
  test(`return to the reading context after ${action} dismisses exact match actions`, async ({ page, session }) => {
    await page.setViewportSize({ width: 320, height: 568 });
    const context = 'Other notes.\n\n'.repeat(22);
    await session.open(`${context}\`\`\`\nrendezvous\n\`\`\`\n\n${context}`);
    const code = page.locator('#document pre');
    const tools = page.getByRole('group', { name: 'Selection actions' });
    await findSourceMatch(page, 'rendezvous');

    const { x, width } = await tools.boundingBox();
    expect(x).toBeGreaterThanOrEqual(0);
    expect(x + width).toBeLessThanOrEqual(320);
    if (action === 'Escape') {
      await page.keyboard.press('Escape');
    } else {
      await page.keyboard.press('Tab');
      await expect(button(tools, 'Clear selection')).toBeFocused();
      await page.keyboard.press('Enter');
    }

    await expect(tools).toBeHidden();
    await expect(code).toBeFocused();
    await expect(code.getByText('rendezvous', { exact: true })).toBeInViewport();
  });
}

for (const useHighlights of [true, false]) {
  test(`return to the code match after changing the comparison render${useHighlights ? '' : ' without CSS Highlights'}`, async ({ page, session }) => {
    if (!useHighlights) {
      await page.addInitScript(() => Object.defineProperty(CSS, 'highlights', { value: undefined }));
    }
    await page.setViewportSize({ width: 320, height: 568 });
    const context = 'Other notes.\n\n'.repeat(22);
    const source = word => `${context}\`\`\`\nUse the ${word} route.\n\`\`\`\n`;
    await session.open(source('old'));
    await page.locator('#round > summary').press('Enter');
    await button(page, 'Mark reviewed').press('Enter');
    await expect(page.locator('#round-baseline')).toContainText('available');
    writeFileSync(session.file, source('precise'));
    const code = page.locator('#document pre');
    const excerpt = page.locator('#source-match mark');
    await expect(code).toContainText('precise');
    await button(page, 'Compare').press('Enter');
    await expect(code.locator('[data-ghost="changed"]')).toHaveText(/old/);
    await findSourceMatch(page, 'precise');
    if (!useHighlights) await expect(excerpt).toHaveText('precise');
    await button(page, 'Comment on match').press('Enter');
    await expect(page.locator('#composer blockquote')).toHaveText('precise');
    await button(page, 'Full view').press('Enter');
    await expect(code.locator('[data-ghost]')).toHaveCount(0);
    if (!useHighlights) {
      await expect(excerpt).toHaveCount(0);
      await page.evaluate(() => window.scrollTo(0, 0));
      await expect(code).not.toBeInViewport();
    }
    await button(page.locator('#composer'), 'Cancel').press('Enter');
    await expect(code).toBeFocused();
    await expect(code).toBeInViewport();
  });
}

for (const manual of [true, false]) {
  test(`recover from a first document 503 ${manual ? 'on manual Retry' : 'automatically without moving focus'}`, async ({ page, session }) => {
    await page.setViewportSize({ width: 320, height: 568 });
    const now = Date.now();
    await page.clock.install({ time: now });
    await page.clock.pauseAt(now + 10000);
    const source = 'Read the recovered document.';
    const detail = 'Internal diagnostic should not appear';
    writeFileSync(session.file, source);
    const url = await session.start();
    const endpoint = `${url}/api/document`;
    await page.route(endpoint, route => route.fulfill({ status: 503, json: { error: detail } }), { times: 1 });
    await gotoReview(page, url);

    const article = page.getByRole('article', { name: 'Document' });
    const retry = button(article, 'Retry');
    const skip = button(page, 'Skip to Threads');
    const author = page.getByLabel('Author', { exact: true });
    const navigations = [];
    page.on('framenavigated', frame => {
      if (frame === page.mainFrame()) navigations.push(frame.url());
    });
    await expect(article).toContainText('Could not load the document');
    await expect(retry).toBeVisible();
    await expect(skip).toHaveCount(0);
    await expect(article).not.toContainText('Loading document');
    await expect(page.locator('body')).not.toContainText(detail);
    await expect(page.locator('#connection')).not.toHaveAttribute('title', new RegExp(detail));

    if (manual) {
      // The clock stays paused: automatic backoff cannot account for this recovery.
      await retry.press('Enter');
    } else {
      await author.focus();
      await page.clock.runFor(500);
    }

    await expect(article).toHaveText(source);
    await expect(retry).toBeHidden();
    await expect(skip).toHaveCount(1);
    await expect(page.locator('#connection')).toHaveText('Live');
    await expect(manual ? article : author).toBeFocused();
    expect(navigations).toEqual([]);
  });
}
