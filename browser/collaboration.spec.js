const { expect } = require('@playwright/test');
const { randomBytes } = require('node:crypto');
const { readFileSync, renameSync, writeFileSync } = require('node:fs');
const { gotoReview, openLive, painted } = require('./open');
const { test, user, tokenField, signIn, expectReviewCleared, expectSignedOut, agentClient } = require('./sharing');
const { button, card, message, change, openActivity: activity } = require('./discussion');

test.use({ fileName: 'plan.md' });

const proposal = (note, id) => note.locator(`.suggestion[data-suggestion-id="${id}"]`);
const writer = () => ({ ...user('Jo', 'editor'), source_write: true });

async function openForm(page, target, action) {
  await button(target, action).press('Enter');
  const form = page.locator('#collaborate');
  await expect(form).toBeVisible();
  return form;
}

async function expectDiff(root, { id, anchor, replacement }) {
  await expect(root).toContainText(id);
  await expect(root).toContainText(anchor.revision);
  await expect(root).toContainText(`bytes ${anchor.start}–${anchor.start + Buffer.byteLength(anchor.quote)}`);
  await expect(root.locator('.removed-text')).toBeVisible();
  expect(await root.locator('.removed-text').textContent()).toBe(anchor.quote);
  if (replacement) {
    await expect(root.locator('.added-text')).toBeVisible();
    expect(await root.locator('.added-text').textContent()).toBe(replacement);
  } else {
    await expect(root).toContainText(/deletion/i);
    await expect(root.locator('.added-text')).toHaveCount(0);
  }
  await expect(root.locator('img, script, [onerror]')).toHaveCount(0);
}

async function expectHandoff(row, suggestion) {
  await expectDiff(row, suggestion);
  await expect(button(row, 'Accept')).toHaveCount(0);
  await expect(row).toContainText(/local editor/i);
}

test('reverse links distinguish stale reports from fresh evidence after a correction', async ({ page, session }) => {
  const { file, cli, start } = session;
  writeFileSync(file, 'Use a queue.');
  const { thread } = cli('comment', file, '--quote', 'queue', '--body', 'Which queue?');
  const id = thread.messages[0].id;
  const suggestion = cli('suggest', file, thread.id, '--with', 'durable queue').suggestion.id;
  function address(body) {
    const current = cli('thread', file, thread.id);
    return cli('address', file, thread.id, '--message', id, '--revision', current.revision,
      '--guard', current.thread.controls[0].guard, '--body', body, '--suggestion', suggestion).thread.messages.at(-1).id;
  }
  const first = address('Proposed a durable queue.');
  await gotoReview(page, await start());
  const note = card(page, thread.id);
  const feedback = message(note, id);
  const row = proposal(note, suggestion);
  await expect(feedback).toContainText('Reported addressed by 1 evidence reply');
  change(session, 'edit', thread.id, id, 'Should it be durable?');
  await expect(message(note, first)).toContainText('Reported addressed · stale');
  for (const target of [feedback, row]) {
    await expect(target).toContainText('Evidence · 1 stale');
    await expect(target).not.toContainText('Reported addressed by');
  }
  const work = await activity(page, 'Remaining work');
  for (const name of [/Needs response/, /Pending decision/]) {
    await expect(work.getByRole('button', { name })).toContainText('Evidence · 1 stale');
    const detail = work.getByRole('button', { name }).locator('+ details');
    await detail.locator('summary').press('Enter');
    await expect(detail).toContainText(`evidence ${first} (stale)`);
  }
  await expect(work).not.toContainText(`reported addressed by ${first}`);
  await button(work, 'Close').click();

  const second = address('Yes, the proposal keeps the queue durable.');
  await expect(feedback).toContainText('Evidence · 1 current · 1 stale');
  await button(feedback, 'Go to evidence 1 · stale').click();
  await expect(message(note, first)).toBeFocused();
  await button(row, 'Go to evidence 2 · current').click();
  await expect(message(note, second)).toBeFocused();
  change(session, 'delete', thread.id, id);
  await expect(row).toContainText('Evidence · 2 unavailable');
  await expect(row).not.toContainText('Reported addressed by');
});

test('remaining work keeps keyboard focus and open details only for surviving records', async ({ page, session }) => {
  const { file, cli, start } = session;
  writeFileSync(file, 'First queue.\n\nSecond cache.');
  const earlier = cli('comment', file, '--quote', 'queue', '--body', 'Check this.').thread;
  const later = cli('comment', file, '--quote', 'cache', '--body', 'Check this.').thread;
  const reply = cli('reply', file, later.id, '--body', 'Check this.').thread.messages.at(-1);
  await gotoReview(page, await start());
  await expect(page.locator('#connection')).toHaveText('Live');
  const work = await activity(page, 'Remaining work');
  const group = work.locator(`[data-group="${later.id}"]`);
  const thread = group.getByText('Thread details', { exact: true });
  const record = group.locator(`[data-target="${reply.id}"] + details`);
  await thread.press('Enter');
  await record.locator('summary').press('Enter');
  await expect(record.locator('p')).toBeVisible();

  // A new row shifts the identical-looking records down the list.
  cli('reply', file, earlier.id, '--body', 'One more thing.');
  await expect(work).toContainText('One more thing.');
  await expect(record.locator('summary')).toBeFocused();
  await expect(record.locator('p')).toBeVisible();
  await expect(group.getByText(`Thread ${later.id}`, { exact: true })).toBeVisible();
  await expect(work.locator('details[open]')).toHaveCount(2);

  change(session, 'delete', later.id, reply.id);
  await expect(work).not.toContainText(reply.id);
  await expect(button(work, 'Close')).toBeFocused();
  await expect(group.locator('details[open]')).toHaveCount(1);
  await thread.focus();
  cli('reply', file, earlier.id, '--body', 'Last check.');
  await expect(work).toContainText('Last check.');
  await expect(thread).toBeFocused();
  change(session, 'delete-thread', later.id);
  await expect(work).not.toContainText(later.id);
  await expect(button(work, 'Close')).toBeFocused();
});

test('a corrected comment leaves its reported range reachable only on the reported revision', async ({ page, session }) => {
  const { file, cli, start } = session;
  writeFileSync(file, 'Use a queue.');
  const { thread, revision } = cli('comment', file, '--quote', 'queue', '--body', 'Which queue?');
  const id = thread.messages[0].id;
  const { thread: current } = cli('thread', file, thread.id);
  const report = cli('address', file, thread.id, '--message', id, '--revision', revision,
    '--guard', current.controls[0].guard, '--body', 'See this passage.', '--start', '6', '--end', '11').thread.messages.at(-1);
  await gotoReview(page, await start());
  const row = message(card(page, thread.id), report.id);
  await expect(row).toContainText('Reported addressed · current');
  change(session, 'edit', thread.id, id, 'Should it be durable?');
  await expect(row).toContainText('Reported addressed · stale');
  await expect(row).not.toContainText('not on the current revision');
  await button(row, 'Show reported range').click();
  expect(await painted(page, 'match')).toEqual(['queue']);

  writeFileSync(file, 'Use a queue for each worker.');
  await expect(row).toContainText('not on the current revision');
  await expect(button(row, 'Show reported range')).toHaveCount(0);
});

test('an applied revision alone cannot authorize highlighting different replacement bytes', async ({ page, session }) => {
  const { file, cli, start } = session;
  writeFileSync(file, 'Un café: cat.');
  const { thread } = cli('comment', file, '--quote', 'cat', '--body', 'Change the animal.');
  const { suggestion } = cli('suggest', file, thread.id, '--with', 'dog');
  cli('accept', file, suggestion.id);
  const review = `${file}.doct.json`;
  const saved = JSON.parse(readFileSync(review, 'utf8'));
  const accepted = saved.threads[0].suggestions[0];
  accepted.replacement = 'fox';
  writeFileSync(review, JSON.stringify(saved));
  await gotoReview(page, await start());
  const row = proposal(card(page, thread.id), suggestion.id);
  await expect(row.locator('.outcome')).toHaveText(`Applied at revision ${accepted.applied_revision}`);
  await expect(row.locator('.added-text')).toHaveText('fox');
  await expect(page.locator('#document')).toContainText('dog');
  await expect(button(row, 'Show applied change')).toHaveCount(0);
  await expect(row).toContainText('replacement does not match');
});

test('distinguish deletion from a replacement named Deletion on the same passage', async ({ page, session }) => {
  const { file, cli, start } = session;
  writeFileSync(file, 'Use a queue.');
  const { thread } = cli('comment', file, '--quote', 'queue', '--body', 'Which queue?');
  await openLive(page, await start());
  await page.locator('#round > summary').press('Enter');
  await button(page, 'Mark reviewed').press('Enter');
  await expect(page.locator('#round-baseline')).toContainText('Baseline: available');
  const propose = text => cli('suggest', file, thread.id, '--author', 'Sam', '--with', text).suggestion;
  const remove = propose('');
  const replace = propose('Deletion');
  const note = card(page, thread.id);
  async function expectChanges(root, prefix = '') {
    const row = suggestion => root.locator(`button[data-target="${prefix}${suggestion.id}"]`);
    await expect(row(remove)).toContainText('Pending decision · Deletion · Original passage');
    await expect(row(replace)).toContainText('Pending decision · Replacement: Deletion · Original passage');
  }
  await expectChanges(page.locator('#round-records'), 'suggestion-');
  await expectChanges(await activity(page, 'Summary'));
  await page.keyboard.press('Escape');
  const work = await activity(page, 'Remaining work');
  await expectChanges(work);
  await work.getByRole('button', { name: /Replacement: Deletion/ }).press('Enter');
  const selected = proposal(note, replace.id);
  await expect(selected).toBeFocused();
  await expect(selected).toHaveAccessibleName(/Replacement/);
  await expect(selected.locator('.added-text')).toHaveText('Deletion');
  await expect(proposal(note, remove.id)).toHaveAccessibleName(/Deletion/);
  await expect(proposal(note, remove.id)).toContainText('Deletion · no replacement');
});

test('a resolved thread still lists changed and new proposal decisions since the pass', async ({ page, session }) => {
  const { file, cli, start } = session;
  writeFileSync(file, 'Use a queue.');
  const { thread } = cli('comment', file, '--quote', 'queue', '--body', 'Which queue?');
  const changed = cli('suggest', file, thread.id, '--with', 'durable queue').suggestion;
  await openLive(page, await start());
  await page.locator('#round > summary').press('Enter');
  await button(page, 'Mark reviewed').click();
  await expect(page.locator('#round-baseline')).toContainText('Baseline: available');
  const added = cli('suggest', file, thread.id, '--with', 'fast queue').suggestion;
  cli('reject', file, added.id);
  cli('accept', file, changed.id);
  cli('resolve', file, thread.id);
  const { revision } = cli('read', file);
  await expect(card(page, thread.id).locator('.status')).toHaveText('resolved');
  const records = page.locator('#round-records');
  const applied = records.locator(`[data-target="suggestion-${changed.id}"]`);
  await expect(applied).toContainText('Applied · Replacement: durable queue');
  await expect(applied).toContainText('Stale · unplaced (detached)');
  const rejected = records.locator(`[data-target="suggestion-${added.id}"]`);
  await expect(rejected).toContainText('Rejected · Replacement: fast queue');
  await expect(rejected).toContainText('Stale · unplaced (detached)');
  for (const technical of [changed.id, added.id, revision]) {
    await expect(records).not.toContainText(technical, { useInnerText: true });
  }
  const details = applied.locator('+ details');
  await details.locator('summary').press('Enter');
  await expect(details).toContainText(`suggestion ${changed.id} · Applied at revision ${revision}`);

  // An older acceptance has no recorded result. Equal current text is not proof.
  const review = `${file}.doct.json`;
  const legacy = JSON.parse(readFileSync(review, 'utf8'));
  delete legacy.threads[0].suggestions[0].applied_revision;
  writeFileSync(review, JSON.stringify(legacy));
  await expect(applied).toContainText('Accepted · result unknown');
  await expect(records).not.toContainText(revision);
});

test('routing distinguishes the same passage on different lines and follows its current placement', async ({ page, session }) => {
  const { file, cli, start } = session;
  writeFileSync(file, 'First worker.\nSecond worker.\n');
  const editor = user('Lee', 'editor');
  const discuss = start => cli('comment', file, '--quote', 'worker', '--start', String(start),
    '--author', 'Sam', '--body', 'Check ownership.').thread;
  const first = discuss(6);
  const second = discuss(21);
  for (const { id } of [first, second]) cli('request', file, id, '--to', editor.name, '--body', 'Who owns this?');
  await gotoReview(page, await start([editor]));
  await signIn(page, editor);
  const context = page.locator('#collaboration-context');
  const visible = { useInnerText: true };
  for (const [thread, where] of [[first, 'Line 1, column 7'], [second, 'Line 2, column 8']]) {
    const form = await openForm(page, card(page, thread.id), 'Assign');
    for (const label of ['Sam', 'worker', where]) await expect(context).toContainText(label, visible);
    await expect(context).not.toContainText(thread.id, visible);
    await expect(context).not.toContainText(/UTF-8 bytes|sha256:/, visible);
    await context.getByText('Thread details').press('Enter');
    await expect(context).toContainText(thread.id, visible);
    await expect(context).toContainText(`UTF-8 bytes ${thread.anchor.start}–${thread.anchor.start + 6}`, visible);
    await form.getByLabel('Reviewer').fill(editor.name);
    await button(form, 'Assign').press('Enter');
    await expect(card(page, thread.id).locator('.assignee')).toContainText(editor.name);
  }
  const heading = thread => page.locator(`#activity [data-group="${thread.id}"] > .review-label`);
  for (const list of ['For me', 'Updates', 'Remaining work', 'Summary']) {
    await activity(page, list);
    await expect(heading(first)).toContainText('Line 1, column 7', visible);
    await expect(heading(second)).toContainText('Line 2, column 8', visible);
    await page.keyboard.press('Escape');
  }
  const note = card(page, second.id);
  const form = await openForm(page, note, 'Unassign');
  await expect(context).toContainText('Assigned to Lee', visible);
  await expect(context).toContainText('Line 2, column 8', visible);
  writeFileSync(file, 'No matching passage.\n');
  await expect(context).toBeEmpty();
  await expect(button(form, 'Unassign')).toBeDisabled();
  await page.keyboard.press('Escape');
  for (const list of ['Remaining work', 'Summary']) {
    await activity(page, list);
    await expect(heading(second)).toContainText(/Unplaced|Not placed/, visible);
    await expect(heading(second)).not.toContainText('Line 2', visible);
    await page.keyboard.press('Escape');
  }
  await openForm(page, note, 'Unassign');
  await expect(context).toContainText(/Unplaced|Not placed/, visible);
  await expect(context).not.toContainText('Line 2', visible);
  await button(form, 'Unassign').press('Enter');
  await expect(note.locator('.assignee')).toBeHidden();
  expect(cli('thread', file, first.id).thread.assignee).toBe(editor.name);
});

test.describe('narrow open review', () => {
  test.use({ viewport: { width: 360, height: 720 }, hasTouch: true });

  test('inspect review activity and return to the same unfinished reply', { tag: '@journey' }, async ({ page, session }) => {
    const { file, cli, start } = session;
    writeFileSync(file, 'Use a queue.\n\nKeep a cache.');
    const orphan = cli('comment', file, '--quote', 'cache', '--body', 'Still needed?').thread;
    writeFileSync(file, 'Use a queue.');
    const { thread } = cli('comment', file, '--quote', 'queue', '--body', 'Check with @Sam, please.');
    await openLive(page, await start());
    await page.locator('#author').fill('Sam');
    const current = card(page, thread.id);
    await current.getByRole('link').press('Enter');
    const reply = button(current, 'Reply');
    await reply.press('Enter');
    const draft = page.locator('#message');
    await draft.fill('Check the writer');
    await draft.press('ArrowLeft');
    const caret = await draft.evaluate(el => el.selectionStart);
    const opener = page.locator('#review-tools > summary');
    const dialog = await activity(page);
    await expect(dialog).toContainText('Outstanding: 0');
    await expect(dialog.getByRole('button', { name: /Placement check/ })).toBeVisible();
    await button(dialog, 'For me').press('Enter');
    await expect(dialog.getByRole('button', { name: /Mentioned/ })).toBeVisible();
    await button(dialog, 'Updates').press('Enter');
    const other = dialog.locator(`[data-group="${orphan.id}"]`);
    await expect(other.getByRole('button', { name: /Unread discussion/ })).toBeVisible();
    cli('reply', file, orphan.id, '--author', 'Jo', '--body', 'New question for @Sam: keep it?');
    await expect(other.getByRole('button', { name: /Mention/ })).toContainText('New question');
    await page.keyboard.press('Escape');
    await expect(opener).toBeFocused();
    await expect(current).toHaveAttribute('aria-current', 'true');
    await expect(card(page, orphan.id).getByText('Unread', { exact: true })).toBeVisible();
    await expect(draft).toHaveValue('Check the writer');
    expect(await draft.evaluate(el => el.selectionStart)).toBe(caret);

    for (const [command, view] of [['Inbox', 'For me'], ['Notifications', 'Updates'], ['Summary', 'Summary'],
      ['Remaining work', 'Remaining work']]) {
      await reply.press('Control+k');
      const query = page.getByLabel('Find a command');
      await query.fill(command);
      await query.press('Enter');
      await expect(button(dialog, view)).toHaveAttribute('aria-pressed', 'true');
      await page.keyboard.press('Escape');
      await expect(reply).toBeFocused();
    }
    await button(page, 'Post reply').press('Enter');
    await expect(current).toContainText('Check the writer');
    expect(cli('thread', file, orphan.id).thread.messages).toHaveLength(2);
  });

  test('distinguish no remaining work from updates filtered to zero', async ({ page, session }) => {
    const { file, cli, start } = session;
    writeFileSync(file, 'Use a queue.');
    const { thread } = cli('comment', file, '--quote', 'queue', '--body', 'Check with @Sam, please.');
    cli('resolve', file, thread.id);
    await openLive(page, await start());
    await page.locator('#author').fill('Sam');
    const dialog = await activity(page);
    await expect(dialog).toContainText('No remaining work.');
    await button(dialog, 'Updates').press('Enter');
    await dialog.getByRole('button', { name: /Unread discussion/ }).press('Enter');
    await expect(card(page, thread.id)).toBeFocused();
    await activity(page, 'Updates');
    const mention = dialog.getByRole('button', { name: /Mention/ });
    await expect(mention).toContainText('Check with @Sam, please.');
    const filter = dialog.getByLabel('Unread only');
    await filter.press('Space');
    await expect(mention).toBeHidden();
    await expect(dialog).toContainText('Clear Unread only');
    await filter.press('Space');
    await mention.press('Enter');
    await expect(message(page, thread.messages[0].id)).toBeFocused();
  });

  test('route by keyboard, answer a request and decline a literal diff by touch', { tag: '@journey' }, async ({ page, session }) => {
    const { file, cli, start } = session;
    const source = 'Use a queue.';
    writeFileSync(file, source);
    const { thread, revision } = cli('comment', file, '--quote', 'queue', '--body', 'Check with @sam, please.');
    const url = await start();
    const external = [];
    page.on('request', req => {
      if (new URL(req.url()).origin !== url) external.push(req.url());
    });
    await gotoReview(page, url);
    const note = card(page, thread.id);
    const author = page.getByLabel('Author', { exact: true });
    await author.fill('sam');
    await author.press('Tab');
    await expect(page.locator('#connection')).toHaveText('Live');
    await page.keyboard.press('j');
    await expect(note).toBeFocused();
    const command = async name => {
      await page.keyboard.press('Control+k');
      await expect(page.getByLabel('Find a command')).toBeFocused();
      await page.keyboard.type(name);
      await page.keyboard.press('Enter');
    };
    await command('Assign');
    const form = page.locator('#collaborate');
    await form.getByLabel('Reviewer').fill('sam');
    await button(form, 'Assign').press('Enter');
    await expect(note.locator('.assignee')).toContainText('sam');
    expect(cli('thread', file, thread.id).thread.assignee).toBe('sam');
    await expect(form).toBeHidden();

    await command('Inbox');
    const list = page.locator('#activity');
    const inbox = list.getByRole('button', { name: /assigned|mentioned/i });
    await expect(inbox).toHaveCount(1);
    await button(list, 'Close').press('ArrowDown');
    await expect(inbox).toBeFocused();
    await page.keyboard.press('Enter');
    await expect(note).toBeFocused();
    await expect(note).toBeInViewport();
    await activity(page, 'Updates');
    await expect(list.getByRole('button', { name: /assignment/i })).toHaveCount(1);
    await expect(list.getByRole('button', { name: /mention/i })).toHaveCount(1);
    await page.keyboard.press('Escape');
    await openForm(page, note, 'Unassign');
    await button(form, 'Unassign').press('Enter');
    await expect(note.locator('.assignee')).toBeHidden();
    await expect(form).toBeHidden();
    await activity(page, 'For me');
    await expect(inbox).toHaveAccessibleName(/mentioned/i);
    await page.keyboard.press('Escape');

    change(session, 'edit', thread.id, thread.messages[0].id, 'Check with the workers.');
    cli('request', file, thread.id, '--to', 'sam', '--body', 'Which worker owns it?');
    await expect(note).toContainText('Which worker owns it?');
    const question = cli('thread', file, thread.id).thread.messages[1];
    await activity(page, 'For me');
    await expect(list).toContainText('0 open discussions');
    await expect(inbox).toHaveCount(0);
    await expect(list.getByRole('button', { name: /Review request/ })).toContainText(question.body);
    await page.keyboard.press('Escape');
    await activity(page, 'Updates');
    await expect(list.getByRole('button', { name: /mention|assignment/i })).toHaveCount(0);
    await list.getByRole('button', { name: /request/i }).press('Enter');
    const entry = message(note, question.id);
    await expect(entry).toBeFocused();
    await openForm(page, entry, 'Complete');
    await form.getByLabel('Evidence').fill('The queue belongs to worker one.');
    await button(form, 'Complete').press('Enter');
    await expect(note).toContainText('The queue belongs to worker one.');
    await expect(button(entry, 'Approve')).toHaveCount(0);
    const response = note.locator('.message').last().locator('.review-record');
    await expect(response).toContainText('Which worker owns it?', { useInnerText: true });
    await expect(response).not.toContainText(question.id, { useInnerText: true });
    await expect(response).not.toContainText(/UTF-8 bytes|sha256:/, { useInnerText: true });
    await response.locator('summary').press('Enter');
    await expect(response).toContainText(question.id, { useInnerText: true });
    await expect(response).toContainText(revision, { useInnerText: true });
    await activity(page, 'Summary');
    await expect(list.getByRole('button', { name: /completion/i })).toHaveCount(1);
    await expect(list.getByRole('button', { name: /approval|outstanding/i })).toHaveCount(0);
    await page.keyboard.press('Escape');
    const replacement = '  worker one\n<img src="https://example.invalid/queue" onerror="alert(1)">  ';
    await button(note, 'Suggest edit').tap();
    await form.getByLabel('Replacement').fill(replacement);
    await button(form, 'Suggest edit').tap();
    await expect(note.locator('.suggestion')).toBeVisible();
    const { thread: current } = cli('thread', file, thread.id);
    expect(current.messages).toMatchObject([{}, question, {
      author: 'sam', response: { request_id: question.id, outcome: 'complete' },
    }]);
    const [suggestion] = current.suggestions;
    expect(suggestion).toMatchObject({ replacement, author: 'sam', status: 'pending', anchor: { revision } });
    const row = proposal(note, suggestion.id);
    await expectHandoff(row, suggestion);
    await button(row, 'Reject').tap();
    await expectDiff(form, suggestion);
    for (const target of [page.locator('html'), page.locator('#threads'), form]) {
      expect(await target.evaluate(el => el.scrollWidth - el.clientWidth)).toBeLessThanOrEqual(1);
    }
    await button(form, 'Cancel').tap();
    expect(cli('thread', file, thread.id).thread.suggestions).toEqual([suggestion]);
    await button(row, 'Reject').tap();
    await button(form, 'Confirm reject').tap();
    await expect(row).toContainText(/rejected/i);
    expect(cli('thread', url, thread.id).thread.suggestions).toEqual([{ ...suggestion, status: 'rejected' }]);
    expect(cli('read', file).markdown).toBe(source);
    expect(external).toEqual([]);
  });

  test('keep local unread discussions visible on first Updates while notifications are held', async ({ page, session }) => {
    const { file, cli, start } = session;
    writeFileSync(file, 'Use a queue.\n\nKeep a cache.');
    const read = cli('comment', file, '--quote', 'cache', '--body', '@Sam, check the cache.').thread;
    const fresh = cli('comment', file, '--quote', 'queue', '--body', '@Sam, check the queue.').thread;
    await openLive(page, await start());
    await page.getByLabel('Author', { exact: true }).fill('Sam');
    const marker = thread => card(page, thread.id).getByText('Unread', { exact: true });
    await card(page, read.id).getByRole('link').press('Enter');
    await expect(marker(read)).toBeHidden();
    await expect(marker(fresh)).toBeVisible();

    const pending = Promise.withResolvers();
    const release = Promise.withResolvers();
    await page.route('**/api/document', async route => {
      if (route.request().headers()['doct-reviewer'] === 'Sam') {
        pending.resolve();
        await release.promise;
      }
      await route.continue();
    });
    const list = await activity(page, 'Updates');
    await pending.promise;
    const unread = list.getByRole('button', { name: /Unread discussion/ });
    const mention = thread => list.locator(`[data-group="${thread.id}"]`).getByRole('button', { name: /Mention/ });
    const filter = list.getByLabel('Unread only');
    try {
      await expect(list.getByRole('status')).toContainText('Loading for Sam… 1 unread discussion.');
      await expect(list.getByRole('status')).not.toContainText('No notifications');
      await expect(unread).toBeVisible();
      await expect(mention(fresh)).toHaveCount(0);
      await filter.press('Space');
      await expect(filter).toBeChecked();
      await unread.focus();
    } finally {
      release.resolve();
    }
    await expect(mention(fresh)).toContainText('@Sam, check the queue.');
    await expect(unread).toBeFocused();
    await expect(filter).toBeChecked();
    await expect(mention(read)).toHaveCount(0);
    await filter.press('Space');
    await mention(read).press('Enter');
    await expect(message(card(page, read.id), read.messages[0].id)).toBeFocused();
  });

  test('refresh Notifications when a snapshot from between dialogs arrives late', { tag: '@journey' }, async ({ page, session }) => {
    const { file, cli, start } = session;
    writeFileSync(file, 'Use a queue.');
    const { thread } = cli('comment', file, '--quote', 'queue', '--body', 'Check with @sam, please.');
    await gotoReview(page, await start());
    await page.getByLabel('Author', { exact: true }).fill('sam');
    await expect(page.locator('#connection')).toHaveText('Live');
    const list = await activity(page, 'For me');
    await list.getByRole('button', { name: /mentioned/i }).press('Enter');
    await expect(card(page, thread.id)).toBeFocused();

    // Hold the live update issued with no personal list open. Notifications
    // can reuse the Inbox snapshot, but only a fresh query has the assignment.
    const pending = Promise.withResolvers();
    await page.route('**/api/document', route => pending.resolve(route), { times: 1 });
    cli('assign', file, thread.id, '--to', 'sam');
    const update = await pending.promise;
    expect(update.request().headers()['doct-reviewer']).toBeUndefined();
    await activity(page, 'Updates');
    await update.continue();
    await expect(list.getByRole('button', { name: /assignment/i })).toHaveCount(1);
    await expect(list.getByRole('button', { name: /mention/i })).toHaveCount(1);
  });
});

test('recover a lost approval once and follow a separate local handoff', async ({ page, session }) => {
  const { file, cli, start } = session;
  const { thread, revision } = discussSecond(session);
  cli('request', file, thread.id, '--to', 'Sam', '--body', 'Correct destination?');
  const { suggestion } = cli('suggest', file, thread.id, '--with', 'station');
  const question = cli('thread', file, thread.id).thread.messages[1];
  await page.goto(await start());
  await expect(page.locator('#connection')).toHaveText('Live');
  await page.getByLabel('Author', { exact: true }).fill('Sam');
  const note = card(page, thread.id);
  const entry = message(note, question.id);
  const form = await openForm(page, entry, 'Approve');
  const body = 'Verified against the station map.';
  await form.getByLabel('Evidence').fill(body);
  const attempts = [];
  await page.route('**/api/threads', async route => {
    attempts.push(route.request().postDataJSON().op);
    await route.fetch();
    await route.abort();
  });
  await button(form, 'Approve').press('Enter');
  await expect(note).toContainText(body);
  await expect(button(form, 'Approve')).toBeDisabled();
  await page.reload();
  await expect(button(entry, 'View response')).toBeVisible();
  await expect(note.getByText(body, { exact: true })).toHaveCount(1);
  const row = proposal(note, suggestion.id);
  await expectHandoff(row, suggestion);
  const approved = cli('thread', file, thread.id).thread;
  expect(approved).toMatchObject({ status: 'open', suggestions: [suggestion], messages: [thread.messages[0], question,
    { author: 'Sam', body, response: { request_id: question.id, outcome: 'approve' } }] });
  expect(cli('read', file).markdown).toBe(repeated);

  cli('accept', file, suggestion.id, '--revision', revision);
  await expect(row.locator('.suggestion-heading')).toContainText('Proposal · accepted ·');
  await expect(entry).toContainText(/stale/i);
  await expect(page.locator('#document p').last()).toHaveText('Second: station!');
  expect(cli('read', file).markdown).toBe(prefix + 'station!');
  expect(cli('thread', file, thread.id).thread).toMatchObject({
    messages: approved.messages, suggestions: [{ ...suggestion, status: 'accepted' }],
  });
  expect(attempts).toEqual(['approve']);
});

const quote = 'café';
const prefix = 'First café.\r\n\r\nSecond: ';
const repeated = prefix + quote + '!';
const second = Buffer.byteLength(prefix);
function discussSecond({ cli, file }) {
  writeFileSync(file, repeated);
  return cli('comment', file, '--quote', quote, '--start', String(second), '--body', 'Check the second location.');
}

test('request agent evidence and separately confirm an exact deletion as a source editor', { tag: '@journey' }, async ({ page, session, tools }) => {
  const { file, cli, start } = session;
  const { thread, document_id, revision } = discussSecond(session);
  const editor = user('Morgan', 'editor');
  const publisher = writer();
  const agent = { name: 'Scout', token: randomBytes(32).toString('hex'), grants: [{ document_id, role: 'proposer' }] };
  const url = await start([editor, publisher], [agent]);
  const act = agentClient(url, tools.cert, agent.token);
  await gotoReview(page, url);
  await tokenField(page).fill(agent.token);
  await button(page, 'Sign in').click();
  await expect(page.locator('#login-error')).toContainText(/token/i);
  await expect(page.locator('#cards')).toBeEmpty();
  await signIn(page, editor);
  const note = card(page, thread.id);
  const form = await openForm(page, note, 'Assign');
  await form.getByLabel('Reviewer').fill(agent.name);
  await button(form, 'Assign').press('Enter');
  await expect(note.locator('.assignee')).toContainText(agent.name);
  const body = 'Does this location match the map?';
  await openForm(page, note, 'Request review');
  await form.getByLabel('Reviewer').fill(agent.name);
  await form.getByLabel('Question').fill(body);
  await button(form, 'Request review').press('Enter');
  await expect(note).toContainText(body);
  const question = cli('thread', file, thread.id).thread.messages[1];
  expect(question).toMatchObject({ author: editor.name, body, request: { to: agent.name, start: second, quote, revision } });
  const entry = message(note, question.id);
  for (const name of ['Approve', 'Complete', 'Edit', 'Delete reply']) await expect(button(entry, name)).toHaveCount(0);

  await act({ op: 'reply', id: thread.id, body: 'Approved in prose.' });
  await expect(note).toContainText('Approved in prose.');
  await button(note, 'Resolve').press('Enter');
  await expect(button(note, 'Reopen')).toBeVisible();
  const list = await activity(page, 'Summary');
  const outstanding = list.getByRole('button', { name: /outstanding/i });
  await expect(outstanding).toContainText(body);
  await expect(outstanding.locator('+ details')).toContainText(question.id);
  await expect(list.getByRole('button', { name: /approval|completion/i })).toHaveCount(0);
  await page.keyboard.press('Escape');
  await button(note, 'Reopen').press('Enter');
  await expect(button(note, 'Resolve')).toBeVisible();
  const evidence = 'Confirmed against map grid B4.';
  const answer = await act({ op: 'approve', id: question.id, body: evidence });
  const response = answer.thread.messages.at(-1);
  expect(response).toMatchObject({ agent: true, author: agent.name, body: evidence,
    response: { request_id: question.id, outcome: 'approve' } });
  const replacement = 'B4\nWest entrance';
  const suggested = await act({ op: 'suggest', id: thread.id, replacement });
  const [first] = suggested.thread.suggestions;
  expect(first).toMatchObject({ agent: true, author: agent.name, replacement, status: 'pending',
    anchor: { start: second, quote, revision } });
  const row = proposal(note, first.id);
  await expect(row).toContainText(/agent/i);
  await expectHandoff(row, first);
  await expect(button(row, 'Reject')).toBeVisible();
  await page.reload();
  await expect(page.locator('#connection')).toHaveText('Live');
  await activity(page, 'Updates');
  await expect(list.getByRole('button', { name: /reply/i })).toBeVisible();
  await list.getByRole('button', { name: /response/i }).press('Enter');
  const answerRow = message(note, response.id);
  await expect(answerRow).toBeFocused();
  await expect(answerRow).toContainText(/agent/i);
  await expect(answerRow).toContainText(evidence);
  await expect(entry).toContainText(`Approval by Agent ${agent.name}`, { useInnerText: true });
  await activity(page, 'Summary');
  await expect(list.getByRole('button', { name: /approval/i })).toContainText(`Agent ${agent.name}`);
  await expect(list.getByRole('button', { name: /outstanding/i })).toHaveCount(0);
  await list.getByRole('button', { name: /pending/i }).press('Enter');
  await expect(row).toBeFocused();
  await button(row, 'Show passage').press('Enter');
  expect(await page.locator('#document p').last().evaluate(paragraph =>
    [...CSS.highlights.get('active')].map(range => [paragraph.contains(range.startContainer), range.toString()])))
    .toEqual([[true, quote]]);
  const reviewed = cli('thread', file, thread.id).thread;
  expect(reviewed).toMatchObject({ status: 'open', assignee: agent.name, suggestions: [first], messages: [
    thread.messages[0], question, { agent: true, body: 'Approved in prose.' }, response,
  ] });
  expect(cli('read', file).markdown).toBe(repeated);

  await button(page, 'Sign out').click();
  await expectSignedOut(page);
  await signIn(page, publisher);
  await openForm(page, note, 'Suggest edit');
  await form.getByLabel('Delete passage').check();
  await button(form, 'Suggest edit').press('Enter');
  await expect(note.locator('.suggestion')).toHaveCount(2);
  const pending = cli('thread', file, thread.id).thread;
  const deletion = pending.suggestions[1];
  expect(deletion).toMatchObject({ replacement: '', author: publisher.name, status: 'pending',
    anchor: { start: second, quote, revision } });
  const selected = proposal(note, deletion.id);
  await expectDiff(row, first);
  await expectDiff(selected, deletion);
  await openForm(page, selected, 'Accept');
  await expectDiff(form, deletion);
  await page.keyboard.press('Escape');
  await expect(button(selected, 'Accept')).toBeFocused();
  expect(cli('thread', file, thread.id).thread).toEqual(pending);
  expect(cli('read', file).markdown).toBe(repeated);
  await openForm(page, selected, 'Accept');
  const decision = page.waitForResponse(res => res.url() === `${url}/api/threads` && res.request().method() === 'POST');
  await button(form, 'Confirm accept').press('Enter');
  const receipt = await decision;
  expect(receipt.request().postDataJSON()).toMatchObject({ op: 'accept', id: deletion.id });
  expect(receipt.ok()).toBe(true);
  await expect(selected.locator('.suggestion-heading')).toContainText('Proposal · accepted ·');
  await expect(row).toContainText(/stale/i);
  await expect(button(row, 'Accept')).toHaveCount(0);
  // Acceptance records the revision it produced; rejection records none.
  const result = cli('read', file);
  const accepted = { ...deletion, status: 'accepted', applied_revision: result.revision };
  expect(result.markdown).toBe(prefix + '!');
  await expect(selected.locator('.outcome')).toHaveText(`Applied at revision ${result.revision}`);
  expect(cli('thread', file, thread.id).thread).toMatchObject({ id: thread.id, status: 'open',
    messages: reviewed.messages, suggestions: [first, accepted] });
  await expect(entry).toContainText(`Approval by Agent ${agent.name}`, { useInnerText: true });
  await activity(page, 'Summary');
  await expect(list.locator(`button[data-target="${response.id}"]`)).toContainText(`Stale · Approval · Agent ${agent.name}`);
  await expect(list.getByRole('button', { name: /stale/i }).locator('+ details').filter({ hasText: question.id })).toHaveCount(1);
  await expect(list.getByRole('button', { name: /approval/i }).filter({ hasNotText: /stale/i })).toHaveCount(0);
  await page.keyboard.press('Escape');
  await openForm(page, row, 'Reject');
  await button(form, 'Confirm reject').press('Enter');
  await expect(row.locator('.suggestion-heading')).toContainText(`Proposal · rejected · Proposed by Agent ${agent.name}`);
  await activity(page, 'Remaining work');
  await expect(list.getByRole('button', { name: /Decided · rejected/ }).locator('+ details')).toContainText(`Proposal ${first.id} · Proposed by Agent ${agent.name}`);
  await expect(list.getByRole('button', { name: /Decided · accepted/ }).locator('+ details')).toContainText(`Proposal ${accepted.id} · Proposed by ${publisher.name}`);
  expect(cli('thread', file, thread.id).thread.suggestions).toEqual([{ ...first, status: 'rejected' }, accepted]);
  expect(cli('read', file).markdown).toBe(prefix + '!');
});

test('mention notifications retain each response outcome without duplicating it on the direct response', async ({ page, session }) => {
  const { file, cli, start } = session;
  const { thread, revision } = discussSecond(session);
  const jo = user('Jo', 'reader');
  const respond = (author, op) => {
    const request = cli('request', file, thread.id, '--author', author, '--to', 'Sam', '--body', 'Review this?').thread.messages.at(-1);
    return cli(op, file, request.id, '--author', 'Sam', '--revision', revision, '--body', 'Checked with @Jo!').thread.messages.at(-1);
  };
  const approval = respond('Lee', 'approve');
  const completion = respond('Jo', 'complete');
  await gotoReview(page, await start([jo]));
  await signIn(page, jo);
  const list = await activity(page, 'Updates');
  const row = (reason, reply) => list.locator(`button[data-reason="${reason}"][data-target="${reply.id}"]`);
  await expect(row('mention', approval)).toContainText('Sam · Approval · Checked with @Jo!');
  await expect(row('mention', completion)).toContainText('Sam · Completion · Checked with @Jo!');
  await expect(row('response', approval)).toHaveCount(0);
  await expect(row('response', completion)).toContainText('Response · Completion');
  await expect(row('response', completion)).not.toContainText(/Completion.*Completion/s);
  await row('mention', approval).press('Enter');
  await expect(message(card(page, thread.id), approval.id)).toBeFocused();
  await activity(page, 'Summary');
  const summary = list.locator(`button[data-target="${approval.id}"]`);
  await expect(summary).toContainText('Approval · Sam');
  await expect(summary).not.toContainText(/Approval.*Approval/s);
  await button(list, 'Close').press('Enter');
  await activity(page, 'Updates');
  change(session, 'delete-thread', thread.id);
  await expect(list).toContainText('No notifications.');
  await expect(list).not.toContainText(/Checked with|Review this|Approval|Completion/);
});

test('routing does not grant controls; a commenter approves only their question, without deciding', async ({ page, session }) => {
  const { file, cli, start, access } = session;
  const reader = user('Lee', 'reader');
  const commenter = user('Sam', 'commenter');
  const { thread } = discussSecond(session);
  const { suggestion } = cli('suggest', file, thread.id, '--with', 'the station');
  cli('assign', file, thread.id, '--to', reader.name);
  for (const actor of [reader, commenter]) {
    cli('request', file, thread.id, '--to', actor.name, '--body', `Can @${actor.name} verify this?`);
  }
  const before = cli('thread', file, thread.id).thread;
  const [, forReader, forCommenter] = before.messages;
  await page.goto(await start([reader, commenter]));
  const note = card(page, thread.id);
  const denied = async names => {
    for (const name of names) await expect(button(note, name)).toHaveCount(0);
  };
  const restricted = ['Assign', 'Unassign', 'Request review', 'Accept', 'Reject'];
  await signIn(page, reader);
  await expectHandoff(proposal(note, suggestion.id), suggestion);
  await denied([...restricted, 'Suggest edit', 'Approve', 'Complete']);
  const list = await activity(page, 'Updates');
  await expect(list.getByRole('button', { name: /assignment/i })).toHaveCount(1);
  const mention = list.getByRole('button', { name: /^#1 · Mention\b/ });
  const request = list.getByRole('button', { name: /^#1 · Request\b/ });
  await expect(mention).toContainText(forReader.body);
  await expect(mention).not.toContainText('Request to');
  await expect(request).toContainText(forReader.body);
  await request.press('Enter');
  await expect(message(note, forReader.id)).toBeFocused();
  await button(page, 'Sign out').click();
  await expectSignedOut(page);
  await signIn(page, commenter);
  await denied(restricted);
  await expect(button(message(note, forReader.id), 'Approve')).toHaveCount(0);
  const entry = message(note, forCommenter.id);
  await expect(button(entry, 'Complete')).toBeVisible();
  const form = await openForm(page, entry, 'Approve');
  const evidence = 'Checked grid B4.';
  await form.getByLabel('Evidence').fill(evidence);
  await button(form, 'Approve').press('Enter');
  await expect(note).toContainText(evidence);
  await expect(button(entry, 'View response')).toBeVisible();
  await button(entry, 'View response').press('Enter');
  const reviewed = cli('thread', file, thread.id).thread;
  expect(reviewed).toMatchObject({ status: 'open', assignee: reader.name, suggestions: [suggestion],
    messages: [...before.messages, { author: commenter.name, body: evidence,
      response: { request_id: forCommenter.id, outcome: 'approve' } }] });
  await expect(message(note, reviewed.messages.at(-1).id)).toBeFocused();
  await denied([...restricted, 'Approve', 'Complete']);
  expect(cli('read', file).markdown).toBe(repeated);

  // No save or event should be needed to lose access to a protected draft.
  await openForm(page, note, 'Suggest edit');
  await form.getByLabel('Replacement').fill('Private wording');
  writeFileSync(access, '{');
  await expectSignedOut(page);
  await expect(form).toBeHidden();
  await expect(form.locator('textarea')).toHaveValue('');
  await expect(form).not.toContainText(quote);
  writeFileSync(access, JSON.stringify({ users: [reader, commenter] }));
  await tokenField(page).fill(commenter.token);
  await button(page, 'Sign in').click();
  await expect(page.locator('#login-error')).not.toBeEmpty();
  await expect(page.locator('#cards')).toBeEmpty();
  expect(cli('thread', file, thread.id).thread).toEqual(reviewed);
});

// Preserve the source and all target IDs while replacing the review atomically.
function replaceReview({ cli, file }, info, source) {
  const review = `${file}.doct.json`;
  const next = info.outputPath('next.md');
  writeFileSync(next, source);
  const replacement = JSON.parse(readFileSync(review, 'utf8'));
  replacement.document_id = cli('init', next).document_id;
  writeFileSync(`${next}.doct.json`, JSON.stringify(replacement));
  renameSync(`${next}.doct.json`, review);
}

for (const event of ['loss', 'replacement']) {
  test(`keep evidence copy-only after protected sidecar ${event} but erase it on login change`, async ({ page, context, session }, info) => {
    const { file, cli, start, access } = session;
    const { thread } = discussSecond(session);
    const editor = writer();
    cli('request', file, thread.id, '--to', editor.name, '--body', 'Correct destination?');
    const question = cli('thread', file, thread.id).thread.messages[1];
    const review = `${file}.doct.json`;
    const original = readFileSync(review, 'utf8');
    const backup = info.outputPath('original.json');
    const url = await start([editor]);
    const other = event === 'replacement' ? await context.newPage() : null;
    if (other) {
      await other.goto(url);
      await expect(tokenField(other)).toBeVisible();
    }
    await page.goto(url);
    await signIn(page, editor);
    const note = card(page, thread.id);
    const form = await openForm(page, message(note, question.id), 'Approve');
    const evidence = form.getByLabel('Evidence');
    const body = 'Private evidence\nChecked grid B4.';
    await evidence.fill(body);
    const expectDetached = async () => {
      await expect(page.locator('#account')).toContainText(editor.name);
      await expect(evidence).toHaveValue(body);
      await expect(evidence).toBeVisible();
      await expect(evidence).not.toBeEditable();
      await evidence.press('Control+a');
      expect(await evidence.evaluate(el => [el.selectionStart, el.selectionEnd])).toEqual([0, body.length]);
      await expect(form.locator('#collaboration-context')).toBeEmpty();
      await expect(form).toContainText(/copy your draft/i);
      await expect(button(form, 'Approve')).toBeDisabled();
      await expect(button(form, 'Cancel')).toBeEnabled();
    };

    if (event === 'loss') {
      renameSync(review, backup);
      await expect(note).toHaveCount(0);
      await expectDetached();
      renameSync(backup, review);
      await expect(note).toContainText(question.body);
    } else {
      writeFileSync(backup, original);
      replaceReview(session, info, repeated);
      const marker = cli('comment', file, '--quote', 'Second', '--body', 'New review').thread;
      await expect(card(page, marker.id)).toContainText('New review');
      await expectDetached();
      renameSync(backup, review);
      await expect(card(page, marker.id)).toHaveCount(0);
    }
    // Even the exact original review must not revive the old approval.
    await expectDetached();
    if (event === 'loss') {
      writeFileSync(access, '{');
      await expectSignedOut(page);
    } else {
      await page.route('**/api/document', route => route.abort());
      await signIn(other, editor);
      await page.unroute('**/api/document');
      await expectReviewCleared(page);
      await expect(page.locator('#session-note')).toContainText(/session changed/i);
    }
    await expect(form).toBeHidden();
    await expect(evidence).toHaveValue('');
    expect(readFileSync(review, 'utf8')).toBe(original);
  });
}

for (const [description, replacement, escaped] of [
  ['a nonbreaking space', '#\u00a0Heading', '#\\u{a0}Heading'],
  ['a combining grapheme joiner', '#\u034f Heading', '#\\u{34f} Heading'],
  ['a literal backslash', '#\\u{34f} Heading', '#\\\\u{34f} Heading'],
]) {
  test(`expose ${description} in the proposal and acceptance confirmation`, async ({ page, session }) => {
    const { file, cli, start } = session;
    writeFileSync(file, '# Heading\n');
    const { thread } = cli('comment', file, '--quote', '# Heading', '--body', 'Keep this heading?');
    const { suggestion } = cli('suggest', file, thread.id, '--with', replacement);
    const editor = writer();
    await page.goto(await start([editor]));
    await signIn(page, editor);
    const row = proposal(card(page, thread.id), suggestion.id);
    const inspect = async root => {
      await expectDiff(root, suggestion);
      await expect.soft(root.getByText(`Escaped: "${escaped}"`, { exact: true })).toBeVisible();
    };
    await inspect(row);
    const form = await openForm(page, row, 'Accept');
    await inspect(form);
    await button(form, 'Cancel').click();
    expect(cli('read', file).markdown).toBe('# Heading\n');
  });
}

for (const early of ['the decision', 'an unrelated comment']) {
  test(`decide another proposal when ${early} arrives before the first receipt`, async ({ page, session }) => {
    const { file, cli, start } = session;
    const { thread } = discussSecond(session);
    const { suggestion: first } = cli('suggest', file, thread.id, '--with', 'station');
    const { suggestion: second } = cli('suggest', file, thread.id, '--with', 'platform');
    await gotoReview(page, await start());
    await expect(page.locator('#connection')).toHaveText('Live');
    const note = card(page, thread.id);
    const form = await openForm(page, proposal(note, first.id), 'Reject');
    const next = proposal(note, second.id);
    const pending = Promise.withResolvers();
    await page.route('**/api/threads', route => pending.resolve(route), { times: 1 });
    await button(form, 'Confirm reject').click();
    const post = await pending.promise;

    // A refresh before the receipt only counts if it reflects this decision.
    let refresh;
    if (early === 'an unrelated comment') {
      const { thread: other } = cli('comment', file, '--quote', 'First', '--body', 'Independent note');
      await expect(card(page, other.id)).toContainText('Independent note');
      refresh = Promise.withResolvers();
      await page.route('**/api/document', route => refresh.resolve(route), { times: 1 });
    }
    const receipt = await post.fetch();
    expect(receipt.status()).toBe(200);
    if (!refresh) await expect(proposal(note, first.id)).toContainText(/rejected/i);
    await post.fulfill({ response: receipt });
    await expect(form).toBeHidden();
    if (refresh) {
      await expect(button(next, 'Reject')).toBeDisabled();
      await (await refresh.promise).continue();
      await expect(proposal(note, first.id)).toContainText(/rejected/i);
    }

    await expect(button(next, 'Reject')).toBeEnabled();
    await openForm(page, next, 'Reject');
    await expectDiff(form, second);
    await button(form, 'Confirm reject').click();
    await expect(next).toContainText(/rejected/i);
    expect(cli('thread', file, thread.id).thread.suggestions).toEqual([
      { ...first, status: 'rejected' }, { ...second, status: 'rejected' },
    ]);
  });
}

test('invalidate a confirmation when the same quote moves on unchanged source', { tag: '@journey' }, async ({ page, session }) => {
  const { file, cli, start } = session;
  const { thread, revision } = discussSecond(session);
  const { thread: first } = cli('comment', file, '--quote', quote, '--start', String(Buffer.byteLength('First ')), '--body', 'Check here too.');
  const propose = id => cli('suggest', file, id, '--author', 'Sam', '--with', 'station').suggestion;
  const suggestion = propose(thread.id);
  const other = propose(first.id);
  const editor = writer();
  await gotoReview(page, await start([editor]));
  await signIn(page, editor);
  await page.locator('#round > summary').press('Enter');
  await button(page, 'Mark reviewed').click();
  await expect(page.locator('#round-baseline')).toContainText('Baseline: available');
  const note = card(page, thread.id);
  const row = proposal(note, suggestion.id);
  const form = await openForm(page, proposal(card(page, first.id), other.id), 'Accept');
  await expect(form).toContainText('Line 1, column 7', { useInnerText: true });
  await button(form, 'Cancel').press('Enter');
  await openForm(page, row, 'Accept');
  await expectDiff(form, suggestion);
  await expect(form).toContainText('Line 3, column 9', { useInnerText: true });
  await expect(form).not.toContainText(/UTF-8 bytes|sha256:/, { useInnerText: true });
  cli('reattach', file, thread.id, '--quote', quote, '--start', String(Buffer.byteLength('First ')));
  await expect(row).toContainText(/stale.*moved/i);
  await expect(button(form, 'Confirm accept')).toBeDisabled();
  await button(form, 'Cancel').press('Enter');
  await expect(button(row, 'Accept')).toHaveCount(0);
  await expectDiff(row, suggestion);
  expect(cli('thread', file, thread.id)).toMatchObject({ revision, thread: {
    location: { start: Buffer.byteLength('First ') }, suggestions: [suggestion],
  } });
  await openForm(page, row, 'Reject');
  await expect(form).toContainText('Stale · passage moved', { useInnerText: true });
  await expect(form).toContainText('Line 3, column 9', { useInnerText: true });
  await button(form, 'Confirm reject').press('Enter');
  const record = page.locator(`#round-records [data-target="suggestion-${suggestion.id}"]`);
  for (const target of [row, record]) {
    await expect(target).toContainText(/rejected/i, { useInnerText: true });
    await expect(target).toContainText('Stale · passage moved', { useInnerText: true });
    await expect(target).toContainText('Line 3, column 9', { useInnerText: true });
    await expect(target).not.toContainText(/Line 1, column 7|sha256:/, { useInnerText: true });
  }
  expect(cli('thread', file, thread.id).thread.suggestions).toEqual([{ ...suggestion, status: 'rejected' }]);
  expect(cli('read', file).markdown).toBe(repeated);
});

for (const race of ['reply', 'source save', 'replacement review', 'competing rejection']) {
  test(`do not replay an in-flight acceptance after a ${race}`, async ({ page, session }, info) => {
    const { file, cli, start } = session;
    const source = 'Use one queue per worker.\n\nOther notes.';
    writeFileSync(file, source);
    const { thread, revision, document_id } = cli('comment', file, '--quote', 'queue', '--body', 'Shared?');
    const { suggestion } = cli('suggest', file, thread.id, '--with', 'database');
    const guard = cli('thread', file, thread.id).thread.controls[0].guard;
    const editor = writer();
    await page.goto(await start([editor]));
    await signIn(page, editor);
    const row = proposal(card(page, thread.id), suggestion.id);
    const form = await openForm(page, row, 'Accept');
    const review = `${file}.doct.json`;
    const writes = [];
    let preserved;
    // Interpose a real writer after the browser commits to its request, but
    // before the server can check it. Never substitute a simulated response.
    await page.route('**/api/threads', route => {
      writes.push(route.request().postDataJSON());
      if (writes.length === 1) {
        switch (race) {
          case 'reply':
            cli('reply', file, thread.id, '--body', 'Wait for my changes.');
            break;
          case 'source save':
            writeFileSync(file, source + ' More notes.');
            break;
          case 'replacement review':
            replaceReview(session, info, source);
            break;
          case 'competing rejection':
            cli('reject', file, suggestion.id);
            break;
        }
        preserved = readFileSync(review, 'utf8');
      }
      return route.continue();
    });
    const conflict = page.waitForResponse('**/api/threads');
    await button(form, 'Confirm accept').press('Enter');
    expect((await conflict).status()).toBe(409);
    await expect(page.locator('#connection')).toHaveText('Live');
    if (race === 'reply') await expect(card(page, thread.id)).toContainText('Wait for my changes.');
    if (race === 'source save') await expect(row).toContainText(/stale.*source changed/i);
    if (race === 'replacement review') await expect(form).toBeHidden();
    if (race === 'competing rejection') await expect(row).toContainText(/rejected/i);
    expect(writes).toMatchObject([{ op: 'accept', id: suggestion.id, revision, expected_document_id: document_id,
      guard, instance: expect.any(String) }]);
    expect(readFileSync(review, 'utf8')).toBe(preserved);
    expect(cli('read', file).markdown).toBe(race === 'source save' ? source + ' More notes.' : source);
  });
}

test('a replacement login clears the inspected edit even for the same source editor', async ({ page, context, session }) => {
  const { file, cli, start } = session;
  const { thread } = discussSecond(session);
  const { suggestion } = cli('suggest', file, thread.id, '--with', 'Private proposal');
  const editor = writer();
  const url = await start([editor]);
  const other = await context.newPage();
  await other.goto(url);
  await expect(tokenField(other)).toBeVisible();
  await page.goto(url);
  await signIn(page, editor);
  const form = await openForm(page, proposal(card(page, thread.id), suggestion.id), 'Accept');
  await expectDiff(form, suggestion);
  const drafting = await context.newPage();
  await drafting.goto(url);
  const draft = await openForm(drafting, card(drafting, thread.id), 'Request review');
  await draft.getByLabel('Reviewer').fill('Sam');
  await draft.getByLabel('Question').fill('Private question');
  // Let the replacement cookie arrive before the old tabs probe the closed
  // stream. A transient 401 would exercise logout rather than login replacement.
  for (const tab of [page, drafting]) await tab.route('**/api/document', route => route.abort());
  await signIn(other, editor);
  for (const tab of [page, drafting]) await tab.unroute('**/api/document');
  await expectReviewCleared(drafting);
  await expect(drafting.locator('#session-note')).toContainText(/session changed/i);
  await expect(draft).toBeHidden();
  await expect(draft.locator('#reviewer')).toHaveValue('');
  await expect(draft.locator('#contribution')).toHaveValue('');
  await expectReviewCleared(page);
  await expect(page.locator('#session-note')).toContainText(/session changed/i);
  await expect(form).toBeHidden();
  await expect(form.locator('#collaboration-context')).toBeEmpty();
  await expect(form).not.toContainText(suggestion.replacement);
  await expect(button(page, 'Confirm accept')).toHaveCount(0);
  // The new session is still live. The old tab can revoke it, not act on it.
  await button(page, 'Sign out').click();
  await expectSignedOut(page);
  await expectSignedOut(other);
  expect(cli('thread', file, thread.id).thread.suggestions).toEqual([suggestion]);
  expect(cli('read', file).markdown).toBe(repeated);
});
