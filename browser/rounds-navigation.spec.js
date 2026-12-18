const { expect } = require('@playwright/test');
const { writeFileSync } = require('node:fs');
const { test, painted } = require('./open');
const { button } = require('./discussion');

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
