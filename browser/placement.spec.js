const { expect } = require('@playwright/test');
const { readFileSync, writeFileSync } = require('node:fs');
const { openLive, painted } = require('./open');
const { test, join, queue, inspect, items } = require('./present');
const { button, card } = require('./discussion');

const preview = page => page.getByRole('dialog', { name: 'Reattach thread' });
const match = (dialog, number) => dialog.getByRole('radio', { name: `Match ${number}`, exact: true });
const confirm = dialog => button(dialog, 'Attach selected match');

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
  await expect(confirm(dialog)).toBeDisabled();
  await expect(dialog.getByRole('radio', { checked: true })).toHaveCount(0);
  await expect(dialog.getByRole('radio')).toHaveCount(4);
  await match(dialog, 4).check();
  await expect(confirm(dialog)).toBeEnabled();
  expect(await painted(page)).toEqual([]);
  expect(sidecar()).toBe(before);
  expect(writes).toEqual([]);
  await button(dialog, 'Cancel').click();
  await expect(button(note, 'Reattach')).toBeFocused();
  expect(sidecar()).toBe(before);
  expect(writes).toEqual([]);

  await button(note, 'Reattach').click();
  await expect(confirm(dialog)).toBeDisabled();
  await match(dialog, 4).check();
  await button(dialog, 'Next matches').click();
  await expect(confirm(dialog)).toBeDisabled();
  await match(dialog, 8).check();
  await button(dialog, 'Next matches').click();
  await expect(confirm(dialog)).toBeDisabled();
  await button(dialog, 'Previous matches').click();
  await expect(match(dialog, 8)).not.toBeChecked();
  await expect(confirm(dialog)).toBeDisabled();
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
  await match(dialog, 10).check();
  expect(writes).toEqual([]);
  await confirm(dialog).click();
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
  cli('highlight', file, '--quote=First');
  const { thread: { id } } = cli('highlight', file, '--quote=queue', '--start=6');
  writeFileSync(file, 'Second queue.');
  await openLive(page, await start());
  const note = card(page, id);
  const dialog = preview(page);
  const opener = button(note, 'Reattach');
  await opener.click();
  await expect(dialog).toContainText('One exact match');
  await expect(confirm(dialog)).toBeDisabled();
  await match(dialog, 1).check();
  await page.keyboard.press('Escape');
  await expect(opener).toBeFocused();
  await opener.click();
  await expect(match(dialog, 1)).not.toBeChecked();
  await match(dialog, 1).check();
  writeFileSync(file, 'Second queue. More context.');
  await expect(dialog).toBeHidden();
  await expect(page.locator('#notice')).toContainText('Open Reattach again');
  await expect(opener).toBeFocused();
  await expect(note.locator('.placement')).toHaveText(/detached/i);
  expect(await painted(page)).toEqual([]);
  await page.keyboard.press('Enter');
  await expect(dialog).toContainText('More context');
  await expect(confirm(dialog)).toBeDisabled();
  await match(dialog, 1).check();
  cli('reply', file, id, '--body=New evidence');
  await expect(dialog).toBeHidden();
  await expect(opener).toBeFocused();
  expect(cli('thread', file, id).thread.location.state).toBe('detached');
});

test('identify a source-only match before saving it without a rendered highlight', async ({ page, session }) => {
  const { file, cli, start } = session;
  writeFileSync(file, 'Original queue.');
  const { thread: { id } } = cli('comment', file, '--quote=queue', '--body=Which queue?');
  const source = 'Current queue.\n\n' +
    'For additional information about this process, consult the separate reference below.\n\n' +
    '[Reference](https://example.test/queue)';
  writeFileSync(file, source);
  const sidecar = `${file}.doct.json`;
  const before = readFileSync(sidecar, 'utf8');
  await openLive(page, await start());
  const note = card(page, id);
  const dialog = preview(page);
  await button(note, 'Reattach').click();
  await expect(match(dialog, 1)).toBeVisible();
  const sourceOnly = dialog.getByRole('radio', { name: 'Match 2 (source only)' });
  await expect(match(dialog, 1)).toHaveAccessibleDescription(/Line 1, column 9.*Current queue\./);
  await expect(sourceOnly).toHaveAccessibleDescription(/Source only; no highlight in the document.*\[Reference\]/);
  await expect(button(dialog, 'Select a passage')).toBeVisible();
  await sourceOnly.press('Space');
  await expect(sourceOnly).toBeChecked();
  await expect(dialog.getByText('Match 2 · No document highlight')).toBeInViewport({ ratio: 1 });
  expect(readFileSync(sidecar, 'utf8')).toBe(before);
  await confirm(dialog).press('Enter');
  await expect(note.locator('.placement')).toHaveText('Attached · source only');
  expect(await painted(page)).toEqual([]);
  expect(cli('thread', file, id).thread.location.start).toBe(Buffer.byteLength(source.slice(0, source.lastIndexOf('queue'))));
});

for (const manual of [false, true]) {
  test(`a replaced listener cancels ${manual ? 'manual placement' : 'the preview'} without losing private work`, async ({ page, presentation }) => {
    const { present, cli, stop, resume } = presentation;
    const ready = await present('Use a **worker** for the queue.');
    const { thread: { id } } = cli('highlight', ready.path, '--quote=queue');
    // Control whether the next poll sees the outage or the replacement
    // snapshot directly, without an intervening EventSource error.
    await page.addInitScript(() => Object.defineProperty(navigator, 'locks', { value: undefined }));
    const now = Date.now();
    await page.clock.install({ time: now });
    await page.clock.pauseAt(now + 10000);
    await join(page, ready);
    await queue(page, page.locator('#document strong'), 'Private feedback');
    const opener = button(card(page, id), 'Reattach');
    await opener.click();
    await expect(match(preview(page), 1)).toBeVisible();
    if (!manual) await match(preview(page), 1).check();
    if (manual) {
      await button(preview(page), 'Select a passage').click();
      await page.locator('#document strong').dblclick();
      await expect(button(page, 'Attach here')).toBeVisible();
    }
    const notice = page.locator('#notice');
    await stop();
    if (manual) {
      await page.clock.fastForward(2000);
      await expect(page.locator('#connection')).toHaveText('Retrying');
      await expect(page.locator('#tools')).toBeHidden();
      await expect(notice).toContainText('Connection lost');
      await expect(button(notice, 'Dismiss')).toBeFocused();
      await expect(opener).toBeDisabled();
    }
    await resume(ready.review_id, new URL(ready.url).host);
    await page.clock.fastForward(2000);
    await expect(page.locator('#connection')).toHaveText('Session changed');
    await expect(preview(page)).toBeHidden();
    await expect(page.locator('#tools')).toBeHidden();
    await expect(notice).toContainText('Review session changed');
    await expect(button(notice, 'Dismiss')).toBeFocused();
    await expect(opener).toBeDisabled();
    await inspect(page);
    await expect(items(page).locator('.review-body')).toHaveText('Private feedback');
    await expect(button(page, 'Send review')).toBeDisabled();
  });
}

test('compact placement keeps Cancel, paging and confirmation reachable through long matches', { tag: '@journey' }, async ({ page, session }) => {
  await page.setViewportSize({ width: 320, height: 700 });
  const { file, cli, start } = session;
  writeFileSync(file, 'amber');
  const { thread: { id } } = cli('highlight', file, '--quote=amber');
  writeFileSync(file, 'Café: amber indicator — keep these rows separate.\n\n'.repeat(10));
  await openLive(page, await start());
  const opener = button(card(page, id), 'Reattach');
  await opener.click();
  const dialog = preview(page);
  const cancel = button(dialog, 'Cancel');
  const next = button(dialog, 'Next matches');
  const previous = button(dialog, 'Previous matches');
  await expect(cancel).toBeFocused();
  expect(await cancel.evaluate(node => {
    const label = document.createRange();
    label.selectNodeContents(node);
    return label.getClientRects().length;
  })).toBe(1);
  const attach = confirm(dialog);
  await expect(next).toBeInViewport({ ratio: 1 });
  await expect(attach).toBeInViewport({ ratio: 1 });
  await expect(match(dialog, 4)).not.toBeInViewport();
  await page.keyboard.press('Tab');
  await expect(dialog.getByRole('region', { name: 'Placement evidence' })).toBeFocused();
  await page.keyboard.press('Tab');
  await expect(match(dialog, 1)).toBeFocused();
  await page.keyboard.press('Space');
  for (let i = 2; i <= 4; i++) {
    await page.keyboard.press('ArrowDown');
    await expect(match(dialog, i)).toBeFocused();
    await expect(match(dialog, i)).toBeChecked();
    await expect(match(dialog, i)).toBeInViewport({ ratio: 1 });
  }
  await expect(cancel).toBeInViewport({ ratio: 1 });
  await expect(next).toBeInViewport({ ratio: 1 });
  await expect(attach).toBeInViewport({ ratio: 1 });
  await expect(dialog.getByText('Match 4 · Restores highlight')).toBeInViewport({ ratio: 1 });
  await page.keyboard.press('Tab');
  await expect(dialog.getByText('Source details')).toBeFocused();
  await page.keyboard.press('Tab');
  await expect(button(dialog, 'Select a passage')).toBeFocused();
  await page.keyboard.press('Tab');
  await expect(next).toBeFocused();
  await page.keyboard.press('Enter');
  await expect(dialog.getByRole('status')).toBeFocused();
  await expect(match(dialog, 5)).toBeInViewport({ ratio: 1 });
  await expect(previous).toBeInViewport({ ratio: 1 });
  await expect(next).toBeInViewport({ ratio: 1 });
  await expect(attach).toBeDisabled();
  await expect(attach).toBeInViewport({ ratio: 1 });
  await previous.click();
  await expect(match(dialog, 1)).toBeInViewport({ ratio: 1 });
  await cancel.click();
  await expect(opener).toBeFocused();
  expect(cli('thread', file, id).thread.location.state).toBe('ambiguous');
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
  const dialog = preview(page);
  await match(dialog, 1).check();
  await page.route('**/api/threads', route => {
    writeFileSync(file, 'New queue. More evidence.');
    return route.continue();
  }, { times: 1 });
  const response = page.waitForResponse(`${url}/api/threads`);
  await confirm(dialog).click();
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
  const dialog = preview(page);
  await match(dialog, 3).check();
  let winner;
  await page.route('**/api/threads', route => {
    winner = cli('reattach', file, id, '--quote=queue', '--start=20');
    return route.continue();
  }, { times: 1 });
  const response = page.waitForResponse(`${url}/api/threads`);
  await confirm(dialog).click();
  const rejected = await response;
  expect(rejected.request().postDataJSON()).toMatchObject({
    op: 'reattach', id, revision: before.revision, guard: before.thread.controls[0].guard, start: 33,
  });
  expect(rejected.status()).toBe(409);
  expect(winner.revision).toBe(before.revision);
  expect(cli('thread', file, id).thread.anchor).toEqual(winner.thread.anchor);
});

test('select a rewritten passage manually when no exact copy remains', async ({ browserName, page, session }) => {
  test.skip(browserName !== 'chromium', 'Exact pointer selection at hidden Markdown delimiters varies by browser');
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

test('compact manual placement keeps Skip to Threads above selection actions', { tag: '@journey' }, async ({ page, session }) => {
  await page.setViewportSize({ width: 320, height: 640 });
  const { file, cli, start } = session;
  writeFileSync(file, 'Original text');
  const { thread: { id } } = cli('highlight', file, '--quote=Original');
  writeFileSync(file, 'Use a worker.');
  await openLive(page, await start());
  const note = card(page, id);
  const dialog = preview(page);
  await button(note, 'Reattach').press('Enter');
  await expect(dialog).toContainText('No exact matches');
  await expect(dialog).toContainText('Original');
  expect(await dialog.evaluate(node => node.scrollWidth <= node.clientWidth)).toBe(true);
  await expect(button(dialog, 'Cancel')).toBeFocused();
  for (const control of [
    dialog.getByRole('region', { name: 'Placement evidence' }),
    dialog.getByText('Source details', { exact: true }),
    button(dialog, 'Select a passage'),
  ]) {
    await page.keyboard.press('Tab');
    await expect(control).toBeFocused();
  }
  await page.keyboard.press('Enter');
  await expect(dialog).toBeHidden();
  const article = page.getByRole('article', { name: 'Document' });
  await expect(article).toBeFocused();
  const actions = page.getByRole('group', { name: 'Selection actions' });
  await expect(actions).toContainText('Select a new passage');

  const skip = button(page, 'Skip to Threads');
  await page.keyboard.press('Shift+Tab');
  await expect(skip).toBeFocused();
  await expect(skip).toBeInViewport({ ratio: 1 });
  // In the overlap, check which control is on top, not merely which has focus.
  const bar = await actions.boundingBox();
  const hit = await skip.evaluate((control, bar) => {
    const { left, right, top, bottom } = control.getBoundingClientRect();
    const x1 = Math.max(left, bar.x), x2 = Math.min(right, bar.x + bar.width);
    const y1 = Math.max(top, bar.y), y2 = Math.min(bottom, bar.y + bar.height);
    const x = (x1 + x2) / 2, y = (y1 + y2) / 2;
    const target = document.elementFromPoint(x, y);
    return { width: x2 - x1, height: y2 - y1, x, y, target: target?.id, reachesSkip: control.contains(target) };
  }, bar);
  expect(hit.width).toBeGreaterThan(0);
  expect(hit.height).toBeGreaterThan(0);
  expect(hit.reachesSkip, `Selection actions overlap: ${JSON.stringify(hit)}`).toBe(true);
  await page.keyboard.press('Tab');
  await expect(article).toBeFocused();
});
