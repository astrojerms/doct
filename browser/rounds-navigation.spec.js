const { expect } = require('@playwright/test');
const { renameSync, writeFileSync } = require('node:fs');
const { painted } = require('./open');
const { test, join } = require('./present');
const { button } = require('./discussion');

async function search(page, query) {
  await button(page, 'Search').click();
  await page.locator('#query').fill(query);
  await page.locator('#query').press('Enter');
  await expect(page.locator('#comment-match')).toBeFocused();
}

test('evidence replaces the search hit without retargeting a private comment', async ({ page, presentation }) => {
  const { present, cli } = presentation;
  const ready = await present('Use a cache and queue **now**.\n');
  const file = ready.path;
  const { thread } = cli('comment', file, '--quote', 'queue', '--body', 'Should the queue be **shared**?');
  const { suggestion } = cli('suggest', file, thread.id, '--with', 'shared queue');
  cli('accept', file, suggestion.id);
  const { thread: current, revision } = cli('thread', file, thread.id);
  cli('address', file, thread.id, '--message', thread.messages[0].id, '--revision', revision,
    '--guard', current.controls[0].guard, '--body', 'See the cache.', '--start', '6', '--end', '11');
  await join(page, ready);

  await search(page, 'queue');
  expect(await painted(page, 'match')).toEqual(['queue']);
  await button(page, 'Show reported range').click();
  expect(await painted(page, 'match')).toEqual(['cache']);
  await expect(page.locator('#comment-match')).toBeHidden();

  await search(page, 'queue');
  await button(page, 'Comment on match').click();
  await page.locator('#message').fill('Keep this question.');
  await search(page, '**');
  await expect(page.locator('#source-match')).toBeVisible();
  await expect(button(page, 'Use match')).toBeFocused();
  await button(page, 'Show applied change').click();
  expect(await painted(page, 'match')).toEqual(['shared queue']);
  await expect(page.locator('#comment-match')).toBeHidden();
  await expect(page.locator('#source-match')).toBeHidden();
  await expect(page.locator('#composer blockquote')).toHaveText('queue');
  await expect(page.locator('#message')).toHaveValue('Keep this question.');
});

test('the open outline contains only current headings before and after presentation loss', async ({ page, presentation }) => {
  const ready = await presentation.present('# Team Secret\n');
  await join(page, ready);
  await button(page, 'Mark reviewed').click();
  await expect(page.locator('#round-baseline')).toContainText('Baseline: available');
  writeFileSync(ready.path, '# Team Public\n');
  await expect(page.locator('#document h1')).toHaveText('Team Public');
  await button(page, 'Compare').click();
  await expect(page.locator('#document h1 [data-ghost] del')).toHaveText('Secret');
  await search(page, 'Team Public');
  await expect(page.locator('#source-match')).toBeHidden();
  await button(page, 'Next change').click();
  await expect(page.locator('#comment-match')).toBeHidden();
  expect(await painted(page, 'match')).toEqual([]);
  await button(page, 'Outline').click();
  const heading = page.locator('#results [data-heading] span');
  await expect(heading).toBeVisible();
  await expect(heading).toHaveText('Team Public');

  const denied = page.waitForResponse(response => response.url().endsWith('/api/document') && response.status() === 404);
  const sidecar = `${ready.path}.doct.json`;
  renameSync(sidecar, `${sidecar}.saved`);
  await denied;
  await expect(page.locator('#round-baseline')).toContainText('Baseline: missing');
  await expect(page.locator('#document h1')).toHaveText('Team Public');
  await expect(heading).toBeVisible();
  await expect(heading).toHaveText('Team Public');
});

test('Full view keeps a selected mid-paragraph change in sight after rejoining runs', async ({ page, session }) => {
  const paragraph = word => 'Préface '.repeat(410) + word + ' after'.repeat(1900) + '.\n';
  await session.open(paragraph('cat'));
  await button(page, 'Mark reviewed').click();
  await expect(page.locator('#round-baseline')).toContainText('Baseline: available');
  writeFileSync(session.file, paragraph('dog'));
  await expect(page.locator('#document')).toContainText('dog');
  await button(page, 'Compare').click();
  await page.locator('#changes .change-item').click();
  expect(await painted(page, 'change-active')).toEqual(['dog']);
  await button(page, 'Full view').click();
  await expect(page.locator('#document [data-ghost]')).toHaveCount(0);
  const visible = await page.locator('#document p span[data-start]').evaluate(span => {
    const range = document.createRange();
    const offset = span.firstChild.data.indexOf('dog');
    range.setStart(span.firstChild, offset);
    range.setEnd(span.firstChild, offset + 3);
    const rect = range.getBoundingClientRect();
    return rect.top >= document.querySelector('.bar').getBoundingClientRect().bottom && rect.bottom <= innerHeight;
  });
  expect(visible).toBe(true);
  await button(page, 'Compare').click();
  expect(await painted(page, 'change-active')).toEqual(['dog']);
});

test('a refused read locks marking and restore even without a pass or an error body', async ({ page, session }) => {
  const source = 'A plan.\n';
  await session.open(source);
  session.cli('init', session.file);
  await expect(button(page, 'Restore pass…')).toBeEnabled();
  await page.route('**/api/document', route => route.fulfill({ status: 403 }));
  writeFileSync(session.file, 'Unavailable.\n');
  await expect(page.locator('#connection')).toHaveText('Retrying');
  await expect(button(page, 'Mark reviewed')).toBeDisabled();
  await expect(button(page, 'Restore pass…')).toBeDisabled();
  // The next authorized snapshot can be identical to the last good one.
  writeFileSync(session.file, source);
  await page.unroute('**/api/document');
  await expect(page.locator('#connection')).toHaveText('Live');
  await expect(button(page, 'Mark reviewed')).toBeEnabled();
  await expect(button(page, 'Restore pass…')).toBeEnabled();
});
