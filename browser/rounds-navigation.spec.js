const { expect } = require('@playwright/test');
const { readFileSync, renameSync, writeFileSync } = require('node:fs');
const { openLive, painted } = require('./open');
const { test, join, inspect, submit } = require('./present');
const { button, card, change, message, openActivity, useTool } = require('./discussion');

async function command(page, name) {
  await page.keyboard.press('Control+k');
  await button(page.locator('#palette'), name).press('Enter');
}

async function search(page, query, input = 'click') {
  await useTool(page, 'Search', input);
  await page.locator('#query').fill(query);
  await page.locator('#query').press('Enter');
  await expect(page.locator('#comment-match')).toBeFocused();
}

// Hold only pass classification, not the validation of incoming answers.
async function pauseClassification(page) {
  await page.evaluate(() => {
    const digest = crypto.subtle.digest.bind(crypto.subtle);
    const gate = new Promise(resolve => { window.resumeDigests = resolve; });
    const prefix = new TextEncoder().encode('doct-pass-id\0');
    crypto.subtle.digest = async (algorithm, bytes) => {
      const result = await digest(algorithm, bytes);
      if (prefix.every((byte, i) => bytes[i] === byte)) await gate;
      return result;
    };
  });
}

async function livePass(page, session) {
  const { file, cli, start } = session;
  writeFileSync(file, 'Use a cache and queue.\n');
  const earlier = cli('comment', file, '--quote', 'cache', '--body', 'Which cache?').thread;
  await openLive(page, await start());
  await page.locator('#round > summary').press('Enter');
  await button(page, 'Mark reviewed').press('Enter');
  await expect(page.locator('#round-baseline')).toContainText('Baseline: available');
  const later = cli('comment', file, '--quote', 'queue', '--body', 'Which queue?').thread;
  const records = page.locator('#round-records');
  const record = id => records.locator(`button[data-target$="-${id}"]`);
  await expect(record(later.messages[0].id)).toContainText('New message');
  function reply(thread) {
    return cli('reply', file, thread.id, '--author', 'Lee', '--body', 'Check the design.').thread.messages.at(-1);
  }
  return { earlier, later, record, reply };
}

test('Enter follows the focused pass record after replies arrive above and below it', { tag: '@journey' },
  async ({ page, session }) => {
    const { earlier, later, record, reply } = await livePass(page, session);
    const id = later.messages[0].id;
    await record(later.id).focus();
    await page.keyboard.press('Tab');
    await expect(page.locator('#round-records summary:focus')).toHaveText('Record details');
    await page.keyboard.press('Tab');
    await expect(record(id)).toBeFocused();
    const first = reply(earlier);
    const last = reply(later);
    await expect(record(first.id)).toBeVisible();
    await expect(record(last.id)).toBeVisible();
    // Use the real active element: locator.press would refocus a replacement.
    await page.keyboard.press('Enter');
    await expect(message(page, id)).toBeFocused();
    await expect(message(page, id)).toHaveAttribute('aria-current', 'true');
    await expect(message(page, id)).toBeInViewport();

    await record(id).focus();
    const top = (await record(id).boundingBox()).y;
    await expect(record(id)).toBeInViewport();
    await expect(record(id)).toContainText('thread #2');
    change(session, 'delete-thread', earlier.id);
    await expect(record(id)).toContainText('thread #1');
    await expect(record(id)).toBeFocused();
    await expect(record(id)).toBeInViewport();
    expect(Math.abs((await record(id).boundingBox()).y - top)).toBeLessThanOrEqual(1);

    await record(last.id).focus();
    change(session, 'delete', later.id, last.id);
    await expect(record(last.id)).toHaveCount(0);
    const records = page.getByRole('group', { name: 'Since your pass' });
    await expect(records).toBeFocused();
    await page.keyboard.press('Enter');
    await expect(records).toBeFocused();
    await expect(record(id)).toBeVisible();
  });

test('live record details stay open on their own record and retire to a visible summary', async ({ page, session }) => {
  await page.setViewportSize({ width: 390, height: 740 });
  const { earlier, later, record, reply } = await livePass(page, session);
  for (let i = 0; i < 4; i++) reply(later);
  const last = reply(later);
  await record(last.id).focus();
  await page.keyboard.press('Tab');
  await page.keyboard.press('Enter');
  const records = page.getByRole('group', { name: 'Since your pass' });
  const open = records.locator('details[open]');
  await expect(open).toContainText(last.id);
  const above = reply(earlier);
  await expect(record(above.id)).toBeVisible();
  await expect(open).toContainText(last.id);
  await expect(open.locator('summary')).toBeFocused();
  await expect(open.locator('summary')).toBeInViewport();
  change(session, 'delete-thread', earlier.id);
  await expect(record(above.id)).toHaveCount(0);
  await expect(open).toContainText(last.id);
  await expect(open.locator('summary')).toBeFocused();
  await expect(open.locator('summary')).toBeInViewport();

  change(session, 'delete', later.id, last.id);
  await expect(record(last.id)).toHaveCount(0);
  await expect(records).toBeFocused();
  await expect(records.getByText(/^Since your pass:/)).toBeInViewport();
  await page.keyboard.press('Tab');
  await expect(record(later.id)).toBeFocused();
});

test('a request under a different thread retires its comparison focus, details and link', async ({ page, session }) => {
  const { earlier, later, record } = await livePass(page, session);
  const { file, cli } = session;
  const request = cli('request', file, later.id, '--to', 'Sam', '--body', 'Check this.').thread.messages.at(-1);
  const records = page.getByRole('group', { name: 'Since your pass' });
  const link = record(request.id);
  const details = link.locator('+ details');
  await details.locator('summary').press('Enter');
  await expect(details.locator('p')).toContainText(later.id);
  await pauseClassification(page);

  const review = `${file}.doct.json`;
  const saved = JSON.parse(readFileSync(review, 'utf8'));
  [saved.threads[0].id, saved.threads[1].id] = [later.id, earlier.id];
  writeFileSync(`${review}.new`, JSON.stringify(saved));
  renameSync(`${review}.new`, review);
  const entry = message(card(page, earlier.id), request.id);
  await expect(entry).toBeVisible();
  await expect(link).toHaveCount(0);
  await expect(records).toBeFocused();
  await page.keyboard.press('Enter');
  await expect(records).toBeFocused();

  await page.evaluate(() => window.resumeDigests());
  await expect(link).toContainText('Check this.');
  await expect(details.locator('p')).toBeHidden();
  await details.locator('summary').press('Enter');
  await expect(details.locator('p')).toContainText(earlier.id);
  await link.press('Enter');
  await expect(entry).toBeFocused();
  await expect(entry).toHaveAttribute('aria-current', 'true');
});

test('live pass updates keep focused evidence and a typing reviewer in place', { tag: '@journey' },
  async ({ page, session }) => {
    const { earlier, later, record, reply } = await livePass(page, session);
    const { file, cli } = session;
    const { thread, revision } = cli('thread', file, later.id);
    const result = cli('address', file, thread.id, '--message', thread.messages[0].id, '--revision', revision,
      '--guard', thread.controls[0].guard, '--body', 'See the cache.', '--start', '6', '--end', '11');
    const evidence = result.thread.messages.at(-1).id;
    await record(evidence).press('Enter');
    const report = message(page, evidence);
    await expect(report).toBeFocused();
    await expect(report).toBeInViewport();
    async function stayOn(target) {
      const top = (await target.boundingBox()).y;
      reply(later);
      reply(earlier);
      const newest = reply(earlier);
      await expect(record(newest.id)).toBeVisible();
      await expect(target).toBeFocused();
      await expect(target).toBeInViewport();
      expect(Math.abs((await target.boundingBox()).y - top)).toBeLessThanOrEqual(1);
    }
    await stayOn(report);
    await button(card(page, later.id), 'Reply').press('Enter');
    const field = page.locator('#message');
    await field.fill('Keep writing');
    await field.press('Home');
    await stayOn(field);
    await page.keyboard.type('Please ');
    await expect(field).toHaveValue('Please Keep writing');
    await expect(page.locator('#composer blockquote')).toHaveText('queue');
  });

test('live pass updates leave comparison controls and newly chosen focus alone', async ({ page, session }) => {
  const { earlier, later, record, reply } = await livePass(page, session);
  writeFileSync(session.file, 'Use a cache and queue.\n\nNew section.\n');
  await expect(page.locator('#document')).toContainText('New section.');
  const compare = button(page, 'Compare');
  await compare.focus();
  const top = (await compare.boundingBox()).y;
  await expect(record(reply(earlier).id)).toBeVisible();
  await expect(compare).toBeFocused();
  expect(Math.abs((await compare.boundingBox()).y - top)).toBeLessThanOrEqual(1);
  await page.keyboard.press('Enter');
  const source = button(page, 'Source of change 1');
  await source.focus();
  await expect(record(reply(later).id)).toBeVisible();
  await expect(source).toBeFocused();
  await expect(source).toBeInViewport();

  await pauseClassification(page);
  await record(later.messages[0].id).focus();
  const newest = reply(earlier);
  await expect(message(page, newest.id)).toBeVisible();
  await button(page, 'Search').focus();
  await page.evaluate(() => window.resumeDigests());
  await expect(record(newest.id)).toBeVisible();
  await expect(button(page, 'Search')).toBeFocused();
});

for (const [key, kind, nearby, width] of [['.', 'changed', 'Check the plan.', 1280], [',', 'removed', 'Check the date.', 390]]) {
  test(`a save during ${kind} navigation respects the passage or the visible index`, async ({ page, session }) => {
    await page.setViewportSize({ width, height: 740 });
    const section = 'Context.\n\n'.repeat(30);
    const plan = (before, tail) => `${section}${before ? 'Old' : 'New'} plan.\n\nCheck the plan.\n\n` +
      `${section}Keep ${before ? 'these words ' : ''}here.\n\nCheck the date.\n\n${section}${tail}\n`;
    await session.open(plan(true, 'End.'));
    await page.locator('#round > summary').press('Enter');
    await button(page, 'Mark reviewed').press('Enter');
    await expect(page.locator('#round-baseline')).toContainText('available');
    writeFileSync(session.file, plan(false, 'End.'));
    await expect(page.locator('#document')).toContainText('New plan.');
    await button(page, 'Compare').press('Enter');
    await page.keyboard.press(key);
    const selected = page.locator('#changes [aria-current]');
    const inline = page.locator(`#document [data-ghost="${kind}"]`);
    await expect(inline).toBeInViewport();
    await expect(selected).toBeFocused();
    await expect(selected).not.toBeInViewport();
    const passage = page.locator('#document').getByText(nearby, { exact: true });
    await expect(passage).toBeInViewport();
    const top = (await passage.boundingBox()).y;
    writeFileSync(session.file, plan(false, 'End.\n\nPostscript.'));
    const update = button(page, 'Update comparison');
    await expect(update).toBeFocused();
    await expect(passage).toBeInViewport();
    expect(Math.abs((await passage.boundingBox()).y - top)).toBeLessThanOrEqual(1);

    // Return to the very same button, this time reading it in the index.
    await page.keyboard.press('Enter');
    await expect(inline).toBeInViewport();
    await page.keyboard.press('Tab');
    await page.keyboard.press('Shift+Tab');
    await expect(selected).toBeFocused();
    await expect(selected).toBeInViewport();
    writeFileSync(session.file, plan(false, 'End.'));
    await expect(update).toBeFocused();
    await expect(update).toBeInViewport({ ratio: 0.99 });
    await page.keyboard.press('Enter');
    await expect(inline).toBeInViewport();
  });
}

test('an outdated comparison keeps focused records in sight and offers an update for a disappearing change',
  async ({ page, session }) => {
    const { cli, file, start } = session;
    const plan = word => Array.from({ length: 16 }, (_, i) => `Task ${i}: ${word} plan.\n`).join('\n');
    writeFileSync(file, plan('old'));
    cli('init', file);
    await openLive(page, await start());
    await page.locator('#round > summary').press('Enter');
    await button(page, 'Mark reviewed').press('Enter');
    await expect(page.locator('#round-baseline')).toContainText('available');
    writeFileSync(file, plan('new'));
    await expect(page.locator('#document')).toContainText('new plan');
    await button(page, 'Compare').press('Enter');
    const { thread } = cli('comment', file, '--quote', 'Task 0', '--body', 'Why?');
    const reply = () => cli('reply', file, thread.id, '--body', 'Check again.').thread.messages.at(-1);
    for (let i = 0; i < 5; i++) reply();
    const records = page.locator('#round-records');
    await expect(records).toContainText('7 new');
    const details = records.locator('summary').first();
    await details.press('Enter');
    await expect(details).toBeInViewport();
    await pauseClassification(page);
    writeFileSync(file, plan('revised'));
    const update = button(page, 'Update comparison');
    await expect(update).toBeVisible();
    await expect(details).toBeFocused();
    await expect(details).toBeInViewport({ ratio: 0.99 });
    const newest = reply();
    await page.evaluate(() => window.resumeDigests());
    await expect(records.locator(`[data-target="message-${newest.id}"]`)).toBeVisible();
    await expect(details).toBeFocused();
    await expect(details).toBeInViewport({ ratio: 0.99 });
    await expect(records.locator('details p').first()).toBeVisible();
    await expect(records.locator('details p').first()).toContainText(thread.id);

    await update.press('Enter');
    const source = button(page, 'Source of change 12');
    await source.focus();
    await expect(source).toBeInViewport();
    writeFileSync(file, plan('final'));
    await expect(update).toBeVisible();
    await expect(update).toBeFocused();
    await expect(update).toBeInViewport();
    await page.keyboard.press('Enter');
    await expect(source).toBeVisible();
    await expect(button(page, 'Compare')).toBeFocused();
  });

test('changed threads alone attribute identical current and moved answers to their original reviewers',
  async ({ page, presentation }) => {
    const { cli, present } = presentation;
    const ready = await present('~~~doct-question\nversion: 1\nid: go\nkind: approve\nprompt: Proceed?\n~~~\n\nContext');
    const file = ready.path;
    async function answer(author) {
      await join(page, ready, author);
      await button(page, 'Question · Proceed?').press('Enter');
      await page.getByRole('radio', { name: 'No' }).press('Space');
      await button(page, 'Queue answer').press('Enter');
      await button(page, 'Close questions').press('Enter');
      await inspect(page);
      const { thread_ids: [id] } = await submit(page);
      await expect(card(page, id)).toContainText('Current answer: No');
      return id;
    }
    const jo = await answer('Jo');
    const sam = await answer('Sam');
    await page.locator('#round > summary').press('Enter');
    await button(page, 'Mark reviewed').press('Enter');
    await expect(page.locator('#round-baseline')).toContainText('Baseline: available');
    cli('reattach', file, jo, '--quote', 'Context');
    await expect(card(page, jo)).toContainText('Stale answer: No');
    await openActivity(page);
    const group = id => page.locator(`#activity-items [data-group="${id}"] > .review-label`);
    await expect(group(jo)).toContainText('Jo · Proceed? Stale answer: No');
    await expect(group(jo)).toContainText('Context');
    await expect(group(sam)).toContainText('Sam · Proceed? Current answer: No');
    await button(page.locator('#activity'), 'Close').press('Enter');

    for (const id of [jo, sam]) cli('resolve', file, id);
    const records = page.locator('#round-records');
    const row = id => records.locator(`[data-target="thread-${id}"]`);
    await expect(records).toContainText('0 new, 2 changed discussion records');
    await expect(row(jo)).toContainText('Jo · Proceed? Stale answer: No');
    await expect(row(jo)).toContainText('Discussion moved · Line 8');
    await expect(row(jo)).toContainText('Context');
    await expect(row(jo)).not.toContainText('Sam');
    await expect(row(sam)).toContainText('Sam · Proceed? Current answer: No');
    await expect(row(sam)).not.toContainText('Jo');
    await row(jo).press('Enter');
    await expect(card(page, jo)).toBeFocused();
    change({ cli, file }, 'delete-thread', jo);
    await expect(row(jo)).toHaveCount(0);
    await expect(records).not.toContainText('Jo');
    await expect(row(sam)).toContainText('Sam · Proceed? Current answer: No');
  });

test('pass records retire obsolete choices before classification completes', async ({ page, presentation }) => {
  const { cli, present } = presentation;
  const ready = await present('~~~doct-question\nversion: 1\nid: go\nkind: approve\nprompt: Proceed?\n~~~\n\nContext');
  const file = ready.path;
  await join(page, ready);
  await page.locator('#round > summary').press('Enter');
  await button(page, 'Mark reviewed').press('Enter');
  await expect(page.locator('#round-baseline')).toContainText('available');
  await button(page, 'Question · Proceed?').press('Enter');
  await page.getByRole('radio', { name: 'No' }).press('Space');
  await button(page, 'Queue answer').press('Enter');
  await button(page, 'Close questions').press('Enter');
  await inspect(page);
  const { thread_ids: [id] } = await submit(page);
  const opener = cli('thread', file, id).thread.messages[0].id;
  const records = page.locator('#round-records');
  const rows = records.getByRole('button');
  await expect(rows).toHaveText([/Current answer: No/, /Current answer: No/]);
  await pauseClassification(page);
  cli('reattach', file, id, '--quote', 'Context');
  const entry = message(page, opener);
  await expect(entry).toContainText('Stale answer: No');
  await expect(rows).toHaveText([/Stale answer: No/, /Stale answer: No/]);

  await page.route('**/api/document', async route => {
    const response = await route.fetch();
    const json = await response.json();
    delete json.threads[0].messages[0].answer;
    await route.fulfill({ response, json });
  });
  cli('reply', file, id, '--body', 'Why?');
  await expect(entry).toContainText('Could not verify the original answer');
  await expect(rows).toHaveText([/Could not verify/, /Could not verify/]);
  expect(await records.textContent()).not.toContain('answer: No');
  await page.unrouteAll({ behavior: 'wait' });
  change({ cli, file }, 'edit', id, opener, 'Reconsider');
  await expect(entry).toContainText('Stale answer: No');
  expect(await records.textContent()).toContain('Reconsider');
  change({ cli, file }, 'delete', id, opener);
  await expect(records.locator(`[data-target="message-${opener}"]`)).toHaveCount(0);
  expect(await rows.allTextContents()).toEqual([expect.stringContaining('Context')]);
  expect(await records.textContent()).not.toContain('answer: No');
  await page.evaluate(() => window.resumeDigests());
  await expect(records).toContainText('Why?');
});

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

test('range jumps from Remaining work return to the exact report or proposal, not earlier feedback', async ({ page, session }) => {
  const { file, cli, start } = session;
  writeFileSync(file, 'Use a cache and queue.\n');
  const other = cli('comment', file, '--quote', 'cache', '--body', 'Which cache?').thread;
  const { thread } = cli('comment', file, '--quote', 'queue', '--body', 'Should we share it?');
  const { suggestion } = cli('suggest', file, thread.id, '--with', 'shared queue');
  cli('accept', file, suggestion.id);
  function report(note) {
    const { thread: current, revision } = cli('thread', file, note.id);
    return cli('address', file, note.id, '--message', note.messages[0].id, '--revision', revision,
      '--guard', current.controls[0].guard, '--body', 'See the cache.', '--start', '6', '--end', '11').thread.messages.at(-1);
  }
  const earlier = report(other);
  const evidence = report(thread);
  await openLive(page, await start());
  const back = button(page, 'Return to feedback');
  const proposal = page.locator(`[data-suggestion-id="${suggestion.id}"]`);
  for (const [id, origin, action, text] of [
    [evidence.id, message(page, evidence.id), 'Show reported range', 'cache'],
    [suggestion.id, proposal, 'Show applied change', 'shared queue'],
  ]) {
    await button(message(page, other.messages[0].id), 'Go to evidence').press('Enter');
    await expect(message(page, earlier.id)).toBeFocused();
    await openActivity(page);
    await page.locator(`#activity-items [data-target="${id}"]`).press('Enter');
    await expect(origin).toBeFocused();
    await expect(back).toBeHidden();
    await button(origin, action).press('Enter');
    expect(await painted(page, 'match')).toEqual([text]);
    await expect(page.locator('#document')).toBeFocused();
    await back.press('Enter');
    await expect(origin).toBeFocused();
    await expect(origin).toBeInViewport();
    await expect(back).toBeHidden();
    expect(await painted(page, 'match')).toEqual([]);
  }
});

test.describe('reported HTML ranges on a phone', () => {
  test.use({ viewport: { width: 360, height: 720 }, hasTouch: true });

  for (const [highlights, landscape] of [[true, false], [false, false], [false, true]]) {
    const orientation = landscape ? ' in landscape' : '';
    test(`reach rendered evidence and its exact source ${highlights ? 'with' : 'without'} CSS Highlights${orientation}`, async ({ page, session }, info) => {
      if (landscape) await page.setViewportSize({ width: 740, height: 360 });
      if (!highlights) await page.addInitScript(() => Object.defineProperty(CSS, 'highlights', { value: undefined }));
      const { cli, start } = session;
      const file = info.outputPath('report.html');
      const prefix = 'When the ', suffix = ', verify ownership.';
      const quote = 'café <em>worker</em> retries';
      const paragraph = `<p>${prefix}${quote}${suffix}</p>`;
      const spacer = '<p>Record the recovery checkpoints.</p>\n'.repeat(30);
      const html = `<h1>Recovery report</h1>${paragraph}${spacer}
<details><summary>Interrupted work</summary>
<details><summary>Response was lost</summary>${spacer}${paragraph}</details>
</details>`;
      writeFileSync(file, html);
      const { thread } = cli('comment', file, '--quote', 'Recovery report', '--body', 'Where is the recovery step?');
      const paragraphStart = Buffer.byteLength(html.slice(0, html.lastIndexOf(paragraph)));
      const from = paragraphStart + Buffer.byteLength(`<p>${prefix}`);
      const to = from + Buffer.byteLength(quote);
      function report(start, end, body) {
        const { thread: current, revision } = cli('thread', file, thread.id);
        const result = cli('address', file, thread.id, '--message', thread.messages[0].id, '--revision', revision,
          '--guard', current.controls[0].guard, '--body', body, '--start', `${start}`, '--end', `${end}`);
        return message(page, result.thread.messages.at(-1).id);
      }
      const partial = report(paragraphStart, to, 'See the original HTML.');
      const exact = report(from, to, 'See the second recovery step.');
      const complete = report(to - Buffer.byteLength('retries'), to, 'See the last word of the recovery step.');
      await openLive(page, await start(undefined, file));

      const document = page.getByRole('article', { name: 'Document' });
      const outer = document.locator('details').first();
      const inner = outer.locator('details');
      const occurrences = document.locator('p').filter({ hasText: 'café worker retries' });
      const target = occurrences.last();
      const evidence = page.getByRole('region', { name: 'Source match' });
      const back = button(page, 'Return to feedback');
      const showSource = button(page, 'Show exact source');
      const showReport = entry => button(entry, 'Show reported range');
      await expect(occurrences).toHaveCount(2);
      await expect(showSource).toBeHidden();
      await showReport(partial).tap();
      await expect(evidence).toBeFocused();
      await expect(showSource).toBeHidden();
      await expect(evidence.locator('mark')).toHaveText(`<p>${prefix}${quote}`);
      await expect(outer).toHaveJSProperty('open', false);
      await expect(inner).toHaveJSProperty('open', false);
      await back.press('Enter');
      await expect(partial).toBeFocused();

      await showReport(exact).tap();
      await expect(outer).toHaveJSProperty('open', true);
      await expect(inner).toHaveJSProperty('open', true);
      await expect(document).toBeFocused();
      await expect(evidence).toBeHidden();
      await expect(showSource).toBeInViewport({ ratio: 1 });
      await expect(occurrences.first()).not.toBeInViewport();
      if (landscape) await expect(page.locator('.bar-content')).not.toBeInViewport();
      if (highlights) expect(await painted(page, 'match')).toEqual(['café worker retries']);
      await expect.poll(() => target.evaluate((paragraph, { prefix, suffix }) => {
        const runs = paragraph.querySelectorAll('span[data-start]');
        const first = runs[0].firstChild, last = runs[runs.length - 1].firstChild;
        const range = new Range();
        range.setStart(first, prefix.length);
        range.setEnd(last, last.length - suffix.length);
        const { top, bottom } = range.getBoundingClientRect();
        return {
          text: range.toString(),
          inView: top >= Math.max(0, window.document.querySelector('.bar').getBoundingClientRect().bottom) &&
            bottom > top && bottom <= innerHeight,
        };
      }, { prefix, suffix })).toEqual({ text: 'café worker retries', inView: true });
      // Hit-test and tap without letting the driver scroll to find the action.
      const { x, y, width, height } = await showSource.boundingBox();
      expect(width).toBeGreaterThanOrEqual(44);
      expect(height).toBeGreaterThanOrEqual(44);
      const center = { x: x + width / 2, y: y + height / 2 };
      expect(await showSource.evaluate((control, { x, y }) =>
        control.contains(window.document.elementFromPoint(x, y)), center)).toBe(true);
      await page.touchscreen.tap(center.x, center.y);
      await expect(evidence).toBeFocused();
      await expect(evidence).toContainText(`UTF-8 bytes ${from}–${to} (end exclusive)`);
      await expect(evidence.locator('mark')).toHaveJSProperty('textContent', quote);
      await back.press('Enter');
      await expect(exact).toBeFocused();
      await expect(back).toBeHidden();
      await expect(showSource).toBeHidden();
      await expect(evidence).toBeHidden();

      await showReport(complete).tap();
      await expect(document).toBeFocused();
      await expect(evidence).toBeHidden();
      if (highlights) {
        expect(await painted(page, 'match')).toEqual(['retries']);
        await expect(showSource).toBeHidden();
      } else {
        await expect(showSource).toBeInViewport({ ratio: 1 });
      }
      if (landscape) {
        await back.press('Enter');
        await expect(complete).toBeFocused();
        await expect(complete).toBeInViewport();
        await expect(showSource).toBeHidden();
        return;
      }

      const heading = document.getByRole('heading', { name: 'Recovery report' });
      await search(page, 'Recovery report', 'touch');
      await button(page, 'Comment on match').tap();
      await expect(page.locator('#composer blockquote')).toHaveText('Recovery report');
      await showReport(exact).tap();
      await expect(showSource).toBeInViewport({ ratio: 1 });
      await button(page, 'Cancel').tap();
      await expect(document).toBeFocused();
      await expect(heading).toBeInViewport({ ratio: 1 });
      if (highlights) await expect(showSource).toBeHidden();
      else await expect(showSource).toBeInViewport({ ratio: 1 });
      await expect(back).toBeVisible();
      await back.press('Enter');
      await expect(exact).toBeFocused();

      await showReport(exact).tap();
      await expect(showSource).toBeInViewport({ ratio: 1 });
      if (!highlights) {
        const notice = page.locator('#notice');
        await expect(notice).toContainText('This browser cannot display passage highlights.');
        await button(notice, 'Dismiss').tap();
      }
      await useTool(page, 'Outline', 'touch');
      await page.locator('#results [data-heading]').first().press('Enter');
      await expect(heading).toBeFocused();
      await expect(showSource).toBeHidden();
      await expect(back).toBeVisible();

      await showReport(exact).tap();
      await expect(showSource).toBeInViewport({ ratio: 1 });
      writeFileSync(file, html.replace('<h1>Recovery report</h1>', '<h1>Revised recovery report</h1>'));
      await expect(showReport(exact)).toHaveCount(0);
      await expect(showSource).toBeHidden();
      await expect(evidence).toBeHidden();
    });
  }
});

test('hidden, partially rendered and empty evidence shows the exact current source', async ({ page, session }) => {
  const { file, cli, start } = session;
  writeFileSync(file, '[Read](oldnew). Café <img src="never">');
  const { thread } = cli('comment', file, '--quote', 'old', '--body', 'Remove the prefix.');
  const { suggestion } = cli('suggest', file, thread.id, '--with', '');
  cli('accept', file, suggestion.id);
  function report(from, to) {
    const { thread: current, revision } = cli('thread', file, thread.id);
    const result = cli('address', file, thread.id, '--message', thread.messages[0].id, '--revision', revision,
      '--guard', current.controls[0].guard, '--body', 'Check this range.', '--start', `${from}`, '--end', `${to}`);
    return message(page, result.thread.messages.at(-1).id);
  }
  const hidden = report(7, 10);
  const clipped = report(7, 12);
  const gap = report(1, 12);
  const point = report(18, 18);
  await openLive(page, await start());
  const source = page.getByRole('region', { name: 'Source match' });
  await button(hidden, 'Show reported range').click();
  await expect(source).toBeFocused();
  await expect(source).toContainText('UTF-8 bytes 7–10');
  await expect(source.locator('mark')).toHaveText('new');
  await expect(source).toContainText('[Read](new). Café <img src="never">');
  await expect(source.locator('img')).toHaveCount(0);
  const back = button(page, 'Return to feedback');
  await back.press('Enter');
  await expect(hidden).toBeFocused();
  await expect(source).toBeHidden();
  for (const [row, quote] of [[clipped, 'new).'], [gap, 'Read](new).']]) {
    await button(row, 'Show reported range').click();
    await expect(source.locator('mark')).toHaveText(quote);
    expect(await painted(page, 'match')).toEqual([]);
  }
  await button(point, 'Show reported range').click();
  await expect(source).toContainText('Insertion point at UTF-8 byte 18');
  await expect(source.getByRole('img', { name: 'Insertion point' })).toBeInViewport();
  await expect(source).toContainText('Café⁁ ');
  await button(page, 'Show applied change').click();
  await expect(source).toContainText('Insertion point at UTF-8 byte 7');
  await expect(source).toContainText('[Read](⁁new).');
  await back.press('Enter');
  await expect(page.locator(`[data-suggestion-id="${suggestion.id}"]`)).toBeFocused();
  await expect(source).toBeHidden();
  await button(page, 'Show applied change').press('Enter');
  await expect(source).toBeFocused();
  writeFileSync(file, '[Read](later).');
  await expect(button(hidden, 'Show reported range')).toHaveCount(0);
  await expect(button(page, 'Show applied change')).toHaveCount(0);
  await expect(page.locator('#source-match')).toBeEmpty();
});

test('comparison splits and rejoins preserve a draft on the second occurrence only', async ({ page, session }) => {
  await session.open('Préface queue old queue.');
  await page.locator('#round > summary').press('Enter');
  await button(page, 'Mark reviewed').click();
  await expect(page.locator('#round-baseline')).toContainText('Baseline: available');
  writeFileSync(session.file, 'Préface queue new queue.');
  const run = page.locator('#document p span[data-start]');
  await expect(run).toHaveText('Préface queue new queue.');
  const box = await run.boundingBox();
  await run.dblclick({ position: { x: box.width - 24, y: box.height / 2 } });
  await button(page, 'Comment').click();
  await page.locator('#message').fill('Only this queue.');
  for (const action of ['Compare', 'Full view', 'Compare']) {
    await button(page, action).click();
    await expect(page.locator('#document [data-ghost]')).toHaveCount(action === 'Compare' ? 1 : 0);
    expect(await painted(page, 'draft')).toEqual(['queue']);
    const byte = await page.evaluate(() => {
      const [range] = CSS.highlights.get('draft');
      const before = range.startContainer.data.slice(0, range.startOffset);
      return Number(range.startContainer.parentElement.dataset.start) + new TextEncoder().encode(before).length;
    });
    expect(byte).toBe(Buffer.byteLength('Préface queue new '));
    await expect(page.locator('#message')).toHaveValue('Only this queue.');
  }
  writeFileSync(session.file, 'Préface queue now queue.');
  await button(page, 'Update comparison').click();
  await expect(page.locator('#post')).toBeDisabled();
  await expect(page.locator('#message')).toHaveValue('Only this queue.');
  expect(await painted(page, 'draft')).toEqual([]);
});

test('a private draft spans current runs only and source evidence ends with access', async ({ page, presentation }) => {
  const { present, cli } = presentation;
  const ready = await present('queue old queue.');
  const file = ready.path;
  const { thread } = cli('comment', file, '--quote', 'old', '--body', 'Where does this go?');
  await join(page, ready);
  await page.locator('#round > summary').press('Enter');
  await button(page, 'Mark reviewed').click();
  await expect(page.locator('#round-baseline')).toContainText('Baseline: available');
  writeFileSync(file, 'queue new queue.');
  function report(start, end) {
    const { thread: current, revision } = cli('thread', file, thread.id);
    const result = cli('address', file, thread.id, '--message', thread.messages[0].id, '--revision', revision,
      '--guard', current.controls[0].guard, '--body', 'Here in queue new queue.', '--start', `${start}`, '--end', `${end}`);
    return button(message(page, result.thread.messages.at(-1).id), 'Show reported range');
  }
  const show = report(6, 6);
  const phrase = report(0, 15);
  await expect(show).toBeVisible();
  await search(page, 'queue new queue');
  await button(page, 'Comment on match').click();
  await page.locator('#message').fill('Keep these words.');
  await button(page, 'Compare').click();
  await expect(page.locator('#document [data-ghost] del')).toHaveText('old');
  expect((await painted(page, 'draft')).join('')).toBe('queue new queue');
  await phrase.click();
  expect((await painted(page, 'match')).join('')).toBe('queue new queue');
  await expect(page.locator('#source-match')).toBeHidden();
  await search(page, 'queue new queue');
  expect((await painted(page, 'match')).join('')).toBe('queue new queue');
  await button(page, 'Use match').click();
  expect((await painted(page, 'draft')).join('')).toBe('queue new queue');
  await button(page, 'Full view').click();
  expect(await painted(page, 'draft')).toEqual(['queue new queue']);
  await show.click();
  const context = page.locator('#source-match');
  await expect(context).toContainText('queue ⁁new queue.');
  const back = button(page, 'Return to feedback');
  await expect(back).toBeVisible();
  const sidecar = `${file}.doct.json`;
  renameSync(sidecar, `${sidecar}.saved`);
  await expect(page.locator('#connection')).toHaveText('Retrying');
  await expect(context).toBeEmpty();
  await expect(back).toBeHidden();
  await show.click();
  await expect(context).toBeHidden();
  await expect(back).toBeHidden();
  await expect(page.locator('#message')).toHaveValue('Keep these words.');
});

test('the open outline contains only current headings before and after presentation loss', async ({ page, presentation }) => {
  const ready = await presentation.present('# Team Secret\n');
  await join(page, ready);
  await page.locator('#round > summary').press('Enter');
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

test('keyboard navigation reveals the comparison index without reopening hidden threads', async ({ page, session }) => {
  const plan = (link, word, tail) => `[Guide](${link}.md)\n\n${'Context.\n\n'.repeat(40)}${word} plan.\n\nKeep ${tail}.\n`;
  await session.open(plan('a', 'Old', 'cats'));
  await page.locator('#round > summary').press('Enter');
  await button(page, 'Mark reviewed').press('Enter');
  await expect(page.locator('#round-baseline')).toContainText('Baseline: available');
  writeFileSync(session.file, plan('b', 'New', 'dogs'));
  await expect(page.locator('#document')).toContainText('New plan.');
  await button(page, 'Compare').press('Enter');
  const change = page.locator('#changes .change-item').first();
  await expect(change).toContainText('Source only');
  const rail = page.locator('#threads');
  const hide = button(page, 'Hide threads');
  async function expectChangeInView() {
    await expect(change).toBeFocused();
    // Include clipping by both scroll containers. WebKit rounds the
    // intersection and button bounds differently at fractional pixels.
    await expect.poll(() => change.evaluate(node => new Promise(resolve => {
      const observer = new IntersectionObserver(([{ boundingClientRect: box, intersectionRect: visible }]) => {
        observer.disconnect();
        resolve(Math.max(visible.left - box.left, visible.top - box.top,
          box.right - visible.right, box.bottom - visible.bottom));
      });
      observer.observe(node);
    }))).toBeLessThanOrEqual(1);
  }
  await hide.press('Enter');
  // From the first change the two shortcuts lead to different mapped edits.
  for (const [key, mapped] of [['.', 'New'], [',', 'dog']]) {
    await page.keyboard.press(key);
    await expectChangeInView();
    await expect(change).toHaveAttribute('aria-current', 'true');
    await expect(rail).toBeHidden();
    await page.keyboard.press('Tab');
    await page.keyboard.press('Enter');
    await expect(page.locator('#source-before del')).toHaveText('a');
    await expect(page.locator('#source-after ins')).toHaveText('b');
    await page.keyboard.press('Escape');
    await expectChangeInView();
    await page.locator('#round > summary').press('Enter');
    await expect(change).toBeHidden();
    await page.keyboard.press(key);
    await expect(rail).toBeHidden();
    expect(await painted(page, 'change-active')).toEqual([mapped]);
    await expect(page.locator('#document [data-ghost]').filter({ hasText: key === '.' ? 'Old' : 'cat' })).toBeInViewport();
  }
});

test('keyboard steps reveal the source-only change index on a narrow screen', async ({ page, session }) => {
  await page.setViewportSize({ width: 390, height: 740 });
  const document = (word, link) => `${word} plan.\n\n${'Context.\n\n'.repeat(40)}[Guide](${link}.md)\n`;
  await session.open(document('Old', 'a'));
  await page.locator('#round > summary').press('Enter');
  await button(page, 'Mark reviewed').click();
  await expect(page.locator('#round-baseline')).toContainText('Baseline: available');
  writeFileSync(session.file, document('New', 'b'));
  await expect(page.locator('#document')).toContainText('New plan.');
  await button(page, 'Compare').click();
  const change = page.locator('#changes .change-item').nth(1);
  await expect(change).toContainText('Source only');
  await page.keyboard.press('.');
  const inline = page.locator('#document [data-ghost]');
  await expect(inline).toBeInViewport();
  await page.keyboard.press('.');
  await expect(change).toBeFocused();
  await expect(change).toBeInViewport({ ratio: 1 });
  await page.keyboard.press('Tab');
  await page.keyboard.press('Enter');
  await expect(page.locator('#source-after ins')).toHaveText('b');
  await page.keyboard.press('Escape');
  await expect(change).toBeFocused();
  await expect(change).toBeInViewport({ ratio: 1 });
  await page.keyboard.press(',');
  await expect(inline).toBeInViewport();
});

test('view commands retain a visible discussion or toolbar control below the document', async ({ page, session }) => {
  await page.setViewportSize({ width: 390, height: 560 });
  const { file, cli, start } = session;
  const words = ['cache', 'queue', 'worker', 'timer'];
  writeFileSync(file, `Use a ${words.join(', ')}.\n`);
  const threads = words.map(word => cli('comment', file, '--quote', word, '--body', `Which ${word}?`).thread);
  await openLive(page, await start());
  await command(page, 'Mark reviewed');
  await expect(page.locator('#round-baseline')).toContainText('available');
  const reply = button(card(page, threads.at(-1).id), 'Reply');
  await reply.focus();
  await expect(reply).toBeInViewport();
  await expect(page.locator('#document')).not.toBeInViewport();
  const tools = page.locator('#review-tools > summary');
  for (const [action, origin] of [['Compare', reply], ['Full view', tools]]) {
    await origin.focus();
    const top = (await reply.boundingBox()).y;
    await command(page, action);
    await expect(button(page, action)).toHaveAttribute('aria-pressed', 'true');
    await expect(origin).toBeFocused();
    await expect(origin).toBeInViewport();
    expect(Math.abs((await reply.boundingBox()).y - top)).toBeLessThanOrEqual(1);
  }

  const article = page.locator('#document');
  await article.focus();
  await reply.scrollIntoViewIfNeeded();
  await expect(article).toBeFocused();
  await expect(article).not.toBeInViewport();
  await command(page, 'Compare');
  await expect(button(page, 'Compare')).toHaveAttribute('aria-pressed', 'true');
  await expect(tools).toBeFocused();
  await expect(tools).toBeInViewport();
  await expect(article).not.toBeInViewport();
});

test('replacing an inspected pass keeps Mark reviewed visible in a short panel', async ({ page, session }) => {
  await page.setViewportSize({ width: 320, height: 360 });
  const { file, cli, start } = session;
  writeFileSync(file, 'Use a cache.\n');
  cli('comment', file, '--quote', 'cache', '--body', 'Which cache?');
  await openLive(page, await start());
  await command(page, 'Mark reviewed');
  const mark = button(page, 'Mark reviewed');
  await expect(page.locator('#round-baseline')).toContainText('available');
  await expect(mark).toBeInViewport({ ratio: 0.99 });
  const details = page.locator('#round-revisions');
  await details.locator('summary').press('Enter');
  await expect(details.locator('p')).toBeVisible();
  await pauseClassification(page);
  await command(page, 'Mark reviewed');
  await expect(mark).toBeFocused();
  await expect(mark).toBeInViewport({ ratio: 0.99 });
  const top = (await mark.boundingBox()).y;
  await page.evaluate(() => window.resumeDigests());
  await expect(details.locator('p')).toBeHidden();
  await expect(page.locator('#round-records')).toContainText('0 new, 0 changed');
  await expect(mark).toBeFocused();
  await expect(mark).toBeInViewport({ ratio: 0.99 });
  expect(Math.abs((await mark.boundingBox()).y - top)).toBeLessThanOrEqual(1);
});

test('updating from the short pass panel leaves its replacement control visible', async ({ page, session }) => {
  await page.setViewportSize({ width: 320, height: 360 });
  await session.open('Old plan.');
  await command(page, 'Mark reviewed');
  await expect(page.locator('#round-baseline')).toContainText('available');
  await command(page, 'Compare');
  writeFileSync(session.file, 'New plan.');
  const update = button(page, 'Update comparison');
  await update.focus();
  await expect(update).toBeInViewport({ ratio: 0.99 });
  await command(page, 'Update comparison');
  const compare = button(page, 'Compare');
  await expect(compare).toBeFocused();
  await expect(compare).toBeInViewport({ ratio: 0.99 });
  await expect(page.locator('#document [data-ghost]')).toHaveCount(1);
});

for (const [kind, before, after] of [
  ['removed', 'Retired paragraph.\n\n'.repeat(80), ''],
  ['changed', 'Retired words '.repeat(450) + 'end.\n\n', 'Updated plan.\n\n']
]) {
  test(`Full view from Commands keeps the reading position around a long ${kind} passage`, async ({ page, session }) => {
    const plan = section => `${'Start.\n\n'.repeat(25)}${section}Surviving text.\n\n` +
      `${'More.\n\n'.repeat(45)}Read here.\n\n${'End.\n\n'.repeat(30)}`;
    await session.open(plan(before));
    await command(page, 'Mark reviewed');
    await expect(page.locator('#round-baseline')).toContainText('available');
    writeFileSync(session.file, plan(after));
    const article = page.locator('#document');
    await expect(article).not.toContainText('Retired');
    const old = article.locator(`[data-ghost="${kind}"]`);
    const selected = page.locator('#changes [aria-current]');
    const current = article.getByText(after.trim() || 'Surviving text.', { exact: true });
    const passage = article.getByText('Read here.', { exact: true });
    async function readChange() {
      await command(page, 'Compare');
      await page.keyboard.press('.');
      await expect(selected).toBeFocused();
      await expect(selected).not.toBeInViewport();
      expect(await old.evaluate(node => {
        const { top, bottom } = node.getBoundingClientRect();
        return top < document.querySelector('.bar').getBoundingClientRect().bottom && bottom > innerHeight;
      })).toBe(true);
    }

    await readChange();
    await button(page, 'Full view').click();
    await expect(current).toBeInViewport({ ratio: 1 });

    // The change index still has focus even after scrolling away.
    await readChange();
    await passage.evaluate(node => node.scrollIntoView({ block: 'center' }));
    await expect(selected).toBeFocused();
    const top = (await passage.boundingBox()).y;
    await command(page, 'Full view');
    await expect(old).toHaveCount(0);
    await expect(article).toBeFocused();
    expect(Math.abs((await passage.boundingBox()).y - top)).toBeLessThanOrEqual(1);

    await readChange();
    await command(page, 'Full view');
    await expect(old).toHaveCount(0);
    await expect(current).toBeInViewport({ ratio: 1 });
    await expect(article).toBeFocused();
  });
}

test('view commands keep the current passage after moving away from a selected change', async ({ page, session }) => {
  await page.setViewportSize({ width: 390, height: 740 });
  const plan = word => `${'Start.\n\n'.repeat(25)}${word} plan.\n\n${'More.\n\n'.repeat(30)}Read here.\n\n${'End.\n\n'.repeat(20)}`;
  await session.open(plan('Old'));
  await command(page, 'Mark reviewed');
  await expect(page.locator('#round-baseline')).toContainText('available');
  writeFileSync(session.file, plan('New'));
  const article = page.locator('#document');
  await expect(article).toContainText('New plan.');
  await command(page, 'Compare');
  await page.keyboard.press('.');
  const inline = article.locator('[data-ghost]');
  await expect(inline).toBeInViewport();
  await expect(page.locator('#changes [aria-current]')).toBeFocused();
  await command(page, 'Full view');
  await expect(article.getByText('New plan.')).toBeInViewport();
  await expect(article).toBeFocused();
  await command(page, 'Compare');
  await expect(inline).toBeInViewport();
  await page.keyboard.press('.');
  writeFileSync(session.file, plan('Next'));
  const update = button(page, 'Update comparison');
  await expect(update).toBeFocused();
  await expect(update).not.toBeInViewport();
  const passage = article.getByText('Read here.');
  await passage.evaluate(node => node.scrollIntoView({ block: 'center' }));
  const top = (await passage.boundingBox()).y;
  for (const action of ['Update comparison', 'Full view', 'Compare']) {
    await command(page, action);
    await expect(inline).toHaveCount(action === 'Full view' ? 0 : 1);
    await expect(article).toBeFocused();
    expect(Math.abs((await passage.boundingBox()).y - top), action).toBeLessThanOrEqual(1);
  }
});

for (const [width, height] of [[1280, 900], [390, 740]]) {
  test(`comparison stays outside discussions and works from Commands at ${width}px`, async ({ page, session }) => {
    await page.setViewportSize({ width, height });
    const { file, cli, start } = session;
    writeFileSync(file, 'Use a cache.');
    const { thread, revision } = cli('comment', file, '--quote', 'cache', '--body', 'Which one?');
    await openLive(page, await start());
    const summary = page.locator('#round > summary');
    const panel = page.getByRole('region', { name: 'Review pass' });
    const note = card(page, thread.id);
    await expect(summary).toHaveText('Comparison pass · Not marked');
    await expect(summary).toBeInViewport();
    await expect(panel).toBeHidden();
    await page.keyboard.press('j');
    await expect(note).toBeFocused();
    await expect(note).toBeInViewport();
    await useTool(page, 'Commands');
    await button(page.locator('#palette'), 'Mark reviewed').press('Enter');
    await expect(summary).toHaveText('Comparison pass · This page only');
    await expect(button(panel, 'Mark reviewed')).toBeFocused();
    await expect(button(panel, 'Mark reviewed')).toBeInViewport();
    await expect(panel).not.toContainText(revision, { useInnerText: true });
    await panel.locator('summary').press('Enter');
    await expect(panel).toContainText(revision, { useInnerText: true });
    const box = await panel.boundingBox();
    const rail = await page.locator('#threads').boundingBox();
    expect(box.x + box.width <= rail.x || box.y + box.height <= rail.y).toBe(true);
    await expect(page.locator('body')).toHaveJSProperty('scrollWidth', width);
    await summary.press('Enter');
    await expect(panel).toBeHidden();
    await page.keyboard.press('j');
    await expect(note).toBeInViewport();
  });

  test(`switching views from Commands preserves the passage at ${width}px`, async ({ page, session }) => {
    await page.setViewportSize({ width, height });
    const plan = word => `${word} plan.\n\n${'Context.\n\n'.repeat(50)}Read here.\n\n${'More.\n\n'.repeat(30)}`;
    await session.open(plan('Old'));
    const summary = page.locator('#round > summary');
    await summary.press('Enter');
    await button(page, 'Mark reviewed').press('Enter');
    await expect(page.locator('#round-baseline')).toContainText('available');
    writeFileSync(session.file, plan('New'));
    const article = page.locator('#document');
    await expect(article).toContainText('New plan.');
    await summary.press('Enter');
    const passage = article.getByText('Read here.');
    for (const action of ['Compare', 'Full view']) {
      await article.focus();
      await passage.evaluate(node => node.scrollIntoView({ block: 'center' }));
      const top = (await passage.boundingBox()).y;
      await command(page, action);
      await expect(article.locator('[data-ghost]')).toHaveCount(action === 'Compare' ? 1 : 0);
      expect(Math.abs((await passage.boundingBox()).y - top), action).toBeLessThanOrEqual(1);
    }
  });

  test(`Source of change reveals both marks on long lines at ${width}px`, async ({ page, session }) => {
    await page.setViewportSize({ width, height });
    const context = 'Keep '.repeat(2000);
    const plan = (link, prefix, block) => `${context}[Guide](${link}.md) ${context}\n\n` +
      `${'w'.repeat(2000)}[More](${prefix}other.md) ${context}\n\n${context}${block} end.\n`;
    const tall = 'original\n'.repeat(40) + 'prior';
    await session.open(plan('a', 'x', tall));
    await page.locator('#round > summary').press('Enter');
    await button(page, 'Mark reviewed').click();
    await expect(page.locator('#round-baseline')).toContainText('Baseline: available');
    writeFileSync(session.file, plan('b', '', 'updated'));
    await expect(page.locator('#document')).toContainText('updated end.');
    await button(page, 'Compare').click();

    const position = () => page.evaluate(() => [scrollX, scrollY, document.querySelector('#threads').scrollTop]);
    async function inspect(index, before, after) {
      const source = button(page, `Source of change ${index}`);
      await source.focus();
      const original = await position();
      await source.press('Enter');
      await expect(button(page, 'Back to change')).toBeFocused();
      for (const [selector, text] of [['#source-before del', before], ['#source-after ins', after]]) {
        const mark = page.locator(selector);
        expect(await mark.textContent()).toBe(text);
        // A tall replacement should open at its first line, not its midpoint.
        const clipping = await mark.evaluate(node => {
          const pane = node.parentElement.getBoundingClientRect();
          const dialog = node.closest('dialog').getBoundingClientRect();
          const first = node.getClientRects()[0];
          return Math.max(pane.top - first.top, first.bottom - pane.bottom,
            pane.left - first.left, first.right - pane.right, first.bottom - dialog.bottom, dialog.top - first.top);
        });
        expect(clipping, selector).toBeLessThanOrEqual(1);
      }
      expect(await position()).toEqual(original);
    }

    await page.keyboard.press('.');
    await inspect(1, 'a', 'b');
    expect(await page.locator('#source-before').textContent()).toBe(`${context}[Guide](a.md) ${context}`);
    expect(await page.locator('#source-after').textContent()).toBe(`${context}[Guide](b.md) ${context}`);
    for (const selector of ['#source-before', '#source-after']) await page.locator(selector).press('End');
    await page.keyboard.press('Escape');
    await inspect(1, 'a', 'b');
    await page.keyboard.press('Escape');
    await page.keyboard.press('.');
    await inspect(2, 'x', '⁁');
    await page.keyboard.press('Escape');
    await page.keyboard.press('.');
    await inspect(3, tall, 'updated');
  });
}

test('Full view keeps a selected mid-paragraph change in sight after rejoining runs', async ({ page, session }) => {
  const paragraph = word => 'Préface '.repeat(410) + word + ' after'.repeat(1900) + '.\n';
  await session.open(paragraph('cat'));
  await page.locator('#round > summary').press('Enter');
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
  await page.locator('#round > summary').press('Enter');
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
