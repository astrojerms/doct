const { expect } = require('@playwright/test');
const { readFileSync, writeFileSync } = require('node:fs');
const { test, openLive, painted } = require('./open');
const { button, card } = require('./discussion');

const preview = page => page.getByRole('dialog', { name: 'Reattach thread' });

test('inspect overlapping copies, then move the resolved thread to a later match', async ({ page, session }) => {
  const { file, cli, start } = session;
  writeFileSync(file, 'Original 界界');
  const { thread: { id } } = cli('comment', file, '--quote=Original', '--body=Why?');
  cli('reply', file, id, '--body=Evidence');
  cli('reattach', file, id, '--quote=界界');
  const { thread } = cli('resolve', file, id);
  const prefix = 'Café 𐐀\r\n\r\nBefore ';
  const source = prefix + '界'.repeat(11) + ' after';
  writeFileSync(file, source);
  const sidecar = () => readFileSync(`${file}.doct.json`, 'utf8');
  const before = sidecar();
  const writes = [];
  page.on('request', request => {
    if (request.method() === 'POST' && request.url().endsWith('/api/threads')) writes.push(request.postDataJSON());
  });
  await openLive(page, await start());
  const note = card(page, id);
  const dialog = preview(page);
  await expect(note.locator('.placement')).toHaveText(/ambiguous/i);
  await button(note, 'Reattach').click();
  await expect(button(dialog, 'Cancel')).toBeFocused();
  await expect(dialog.locator('mark').first()).toHaveText('界界');
  await expect(dialog).toContainText('Before');
  await expect(dialog).not.toContainText('Original');
  await expect(dialog.getByText(/UTF-8 bytes/).first()).toBeHidden();
  await button(dialog, 'Next matches').click();
  await button(dialog, 'Next matches').click();
  await button(dialog, 'Previous matches').click();
  await button(dialog, 'Next matches').click();
  await expect(button(dialog, 'Next matches')).toBeHidden();
  await expect(dialog).toContainText('Line 3, column 17');
  const startByte = Buffer.byteLength(prefix + '界'.repeat(9));
  const end = startByte + Buffer.byteLength('界界');
  await dialog.getByText('Source details').click();
  const { revision, candidates } = cli('reattach-candidates', file, id);
  expect(candidates[9]).toMatchObject({ start: startByte, end });
  await expect(dialog).toContainText(`UTF-8 bytes [${startByte}, ${end})`);
  await expect(dialog).toContainText(revision);
  expect(await painted(page)).toEqual([]);
  expect(sidecar()).toBe(before);
  expect(writes).toEqual([]);
  await button(dialog, 'Attach to match 10').click();
  await expect(note.locator('.placement')).toHaveText(/attached/i);
  expect(writes).toEqual([expect.objectContaining({ op: 'reattach', id, start: startByte, quote: '界界', revision })]);
  expect(cli('thread', file, id).thread).toMatchObject({
    id, original_quote: 'Original', status: 'resolved', messages: thread.messages,
    location: { state: 'attached', start: startByte, end },
  });
  expect(readFileSync(file, 'utf8')).toBe(source);
});

test('a surviving copy is only a candidate and changes invalidate the preview', async ({ page, session }) => {
  const { file, cli, start } = session;
  writeFileSync(file, 'First queue. Second queue.');
  const { thread: { id } } = cli('highlight', file, '--quote=queue', '--start=6');
  writeFileSync(file, 'Second queue.');
  await openLive(page, await start());
  const note = card(page, id);
  const dialog = preview(page);
  const opener = button(note, 'Reattach');
  await opener.click();
  await expect(dialog).toContainText('One exact match');
  await page.keyboard.press('Escape');
  await expect(opener).toBeFocused();
  await opener.click();
  await expect(button(dialog, 'Attach to match 1')).toBeVisible();
  writeFileSync(file, 'Second queue. More context.');
  await expect(dialog).toBeHidden();
  await expect(page.locator('#notice')).toContainText('Open Reattach again');
  await expect(note.locator('.placement')).toHaveText(/detached/i);
  expect(await painted(page)).toEqual([]);
  await opener.click();
  await expect(dialog).toContainText('More context');
  cli('reply', file, id, '--body=New evidence');
  await expect(dialog).toBeHidden();
  expect(cli('thread', file, id).thread.location.state).toBe('detached');
});

test('an edit in flight cannot move the thread even when the bytes still match', async ({ page, session }) => {
  const { file, cli, start } = session;
  writeFileSync(file, 'Use queue.');
  const { thread: { id } } = cli('highlight', file, '--quote=queue');
  writeFileSync(file, 'New queue.');
  const url = await start();
  await openLive(page, url);
  const before = cli('thread', file, id);
  await button(card(page, id), 'Reattach').click();
  await page.route('**/api/threads', route => {
    writeFileSync(file, 'New queue. More evidence.');
    return route.continue();
  }, { times: 1 });
  const response = page.waitForResponse(`${url}/api/threads`);
  await button(preview(page), 'Attach to match 1').click();
  const rejected = await response;
  expect(rejected.request().postDataJSON()).toMatchObject({ op: 'reattach', revision: before.revision, start: 4 });
  expect(rejected.status()).toBe(409);
  expect(cli('thread', file, id).thread.anchor).toEqual(before.thread.anchor);
});

test('a competing placement wins while the inspected choice is in flight', async ({ page, session }) => {
  const { file, cli, start } = session;
  writeFileSync(file, 'First queue. Second queue. Third queue.');
  const { thread: { id } } = cli('highlight', file, '--quote=queue', '--start=6');
  const url = await start();
  await openLive(page, url);
  const before = cli('thread', file, id);
  await button(card(page, id), 'Reattach').click();
  let winner;
  await page.route('**/api/threads', route => {
    winner = cli('reattach', file, id, '--quote=queue', '--start=20');
    return route.continue();
  }, { times: 1 });
  const response = page.waitForResponse(`${url}/api/threads`);
  await button(preview(page), 'Attach to match 3').click();
  const rejected = await response;
  expect(rejected.request().postDataJSON()).toMatchObject({
    op: 'reattach', id, revision: before.revision, guard: before.thread.controls[0].guard, start: 33,
  });
  expect(rejected.status()).toBe(409);
  expect(winner.revision).toBe(before.revision);
  expect(cli('thread', file, id).thread.anchor).toEqual(winner.thread.anchor);
});

test('select a rewritten passage manually when no exact copy remains', async ({ page, session }) => {
  await page.setViewportSize({ width: 320, height: 640 });
  const { file, cli, start } = session;
  writeFileSync(file, 'Original text');
  const { thread: { id } } = cli('highlight', file, '--quote=Original');
  writeFileSync(file, 'Use a **worker**.');
  await openLive(page, await start());
  const note = card(page, id);
  const dialog = preview(page);
  await button(note, 'Reattach').click();
  await expect(dialog).toContainText('No exact matches');
  await expect(dialog).toContainText('Original');
  expect(await dialog.evaluate(node => node.scrollWidth <= node.clientWidth)).toBe(true);
  await button(dialog, 'Select a passage').click();
  await page.locator('#document strong').dblclick();
  await button(page, 'Attach here').click();
  await expect(note.locator('.placement')).toHaveText(/attached/i);
  expect(cli('thread', file, id).thread).toMatchObject({
    id, original_quote: 'Original', anchor: { quote: 'worker', start: 8 },
  });
});
