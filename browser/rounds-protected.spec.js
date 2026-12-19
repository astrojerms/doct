const { expect } = require('@playwright/test');
const { randomBytes } = require('node:crypto');
const { renameSync, writeFileSync } = require('node:fs');
const { gotoReview, painted } = require('./open');
const { test: presentTest, join, queue, inspect, items, submit } = require('./present');
const { test, user, signIn, expectSignedOut, agentClient } = require('./sharing');
const { button, card, message, change } = require('./discussion');

test.use({ fileName: 'plan.md' });

async function compareWithPrivateQueue(page, ready) {
  await join(page, ready);
  await page.locator('#round > summary').press('Enter');
  await button(page, 'Mark reviewed').click();
  const baseline = page.locator('#round-baseline');
  await expect(baseline).toContainText('Baseline: available');
  writeFileSync(ready.path, 'New plan for **workers**.\n');
  await expect(page.locator('#document')).toContainText('New plan');
  await queue(page, page.locator('#document strong'), 'Private question about workers');
  await button(page, 'Compare').click();
  await button(page, 'Source of change 1').click();
  await expect(page.locator('#source-before')).toContainText('Old plan');
}

async function expectPassLost(page) {
  await expect(page.locator('#round-baseline')).toContainText('Baseline: missing');
  await expect(page.locator('#change-source')).toBeHidden();
  await expect(page.locator('#source-before')).toBeEmpty();
  await expect(page.locator('#source-after')).toBeEmpty();
  await expect(page.locator('#changes')).toBeEmpty();
  await expect(page.locator('#document')).not.toContainText('Old');
  for (const action of ['Compare', 'Mark reviewed', 'Restore pass…']) {
    await expect(button(page, action)).toBeDisabled();
  }
  await inspect(page);
  await expect(items(page).locator('.review-body')).toHaveText('Private question about workers');
  await expect(button(page, 'Send review')).toBeDisabled();
}

presentTest('a reused presentation address ends comparison but preserves the private queue', async ({ page, presentation }) => {
  const { present, stop, resume } = presentation;
  const ready = await present('Old plan for **workers**.\n');
  await compareWithPrivateQueue(page, ready);
  await stop();
  await resume(ready.review_id, new URL(ready.url).host);
  await expect(page.locator('#connection')).toHaveText('Session changed', { timeout: 10000 });
  await expectPassLost(page);
});

presentTest('a presentation 404 ends the pass but keeps the private queue through recovery', async ({ page, presentation }, info) => {
  const { present, cli } = presentation;
  const ready = await present('Old plan for **workers**.\n');
  const sidecar = `${ready.path}.doct.json`;
  const other = info.outputPath('other.md');
  writeFileSync(other, 'A different review.');
  cli('init', other);
  await compareWithPrivateQueue(page, ready);

  const denied = page.waitForResponse(response =>
    response.url().endsWith('/api/document') && response.status() === 404);
  renameSync(sidecar, `${sidecar}.saved`);
  renameSync(`${other}.doct.json`, sidecar);
  await denied;
  await expectPassLost(page);

  renameSync(`${sidecar}.saved`, sidecar);
  await expect(page.locator('#connection')).toHaveText('Live', { timeout: 10000 });
  await expect(items(page).locator('.review-body')).toHaveText('Private question about workers');
  await button(page, 'Close').click();
  await expect(page.locator('#round-baseline')).toContainText('Baseline: missing');
  await expect(button(page, 'Compare')).toBeDisabled();
  await expect(button(page, 'Mark reviewed')).toBeEnabled();
  await expect(button(page, 'Restore pass…')).toBeEnabled();
});

presentTest('assignment shows the verified decision, follows reattachment and clears a withdrawn answer', async ({ page, presentation }) => {
  const { cli, present } = presentation;
  const fence = '~~~doct-question\nversion: 1\nid: rollout\nkind: approve\nprompt: Ship now?\n~~~';
  const ready = await present(`${fence}\n\nOther passage.`);
  await join(page, ready, 'Sam');
  await button(page, 'Question · Ship now?').press('Enter');
  await page.getByRole('radio', { name: 'No' }).press('Space');
  await button(page, 'Queue answer').press('Enter');
  await button(page, 'Close questions').press('Enter');
  await inspect(page);
  const { thread_ids: [id] } = await submit(page);
  const { messages: [opener] } = cli('thread', ready.path, id).thread;
  const note = card(page, id);
  const form = page.locator('#collaborate');
  const context = form.locator('#collaboration-context');
  const visible = { useInnerText: true };
  await button(note, 'Assign').press('Enter');
  await expect(context).not.toContainText(/doct-question|sha256:|UTF-8 bytes/, visible);
  for (const label of ['Sam', 'Ship now?', 'Current answer: No', 'Approval', 'Line 1, column 1']) {
    await expect(context).toContainText(label, visible);
  }
  await context.getByText('Thread details').press('Enter');
  for (const detail of [id, opener.id, opener.answer.digest, ready.revision, fence]) {
    await expect(context).toContainText(detail, visible);
  }
  await form.getByLabel('Reviewer').fill('Lee');
  await button(form, 'Assign').press('Enter');
  await expect(note.locator('.assignee')).toContainText('Lee');
  cli('reattach', ready.path, id, '--quote', 'Other passage');
  await expect(note).toContainText('Discussion moved');
  await button(note, 'Unassign').press('Enter');
  for (const label of ['Stale answer: No', 'Ship now?', 'Discussion moved · Line 8', 'Other passage']) {
    await expect(context).toContainText(label, visible);
  }
  await expect(context).not.toContainText('doct-question', visible);
  await context.getByText('Thread details').press('Enter');
  change({ cli, file: ready.path }, 'delete', id, opener.id);
  await expect(context).toBeEmpty();
  await expect(button(form, 'Unassign')).toBeDisabled();
  await page.keyboard.press('Escape');
  await button(note, 'Unassign').press('Enter');
  await expect(context).toContainText('Other passage', visible);
  await expect(context).not.toContainText(/Ship now|answer: No|doct-question/);
  await expect(context).not.toContainText(opener.answer.digest);
});

test('signing out erases inspected change source and comparison metadata', async ({ page, session }) => {
  const { file, start } = session;
  const jo = user('Jo', 'reader');
  writeFileSync(file, 'Private initial plan.\n');
  await gotoReview(page, await start([jo]));
  await signIn(page, jo);
  await page.locator('#round > summary').press('Enter');
  await button(page, 'Mark reviewed').click();
  await expect(page.locator('#round-baseline')).toContainText('Baseline: available');
  writeFileSync(file, 'Private revised plan.\n');
  await expect(page.locator('#document')).toContainText('revised');
  await button(page, 'Compare').click();
  await button(page, 'Source of change 1').click();
  await expect(page.locator('#source-before')).toContainText('Private initial plan.');
  await expect(page.locator('#source-after')).toContainText('Private revised plan.');
  await button(page, 'Back to change').click();
  await button(page, 'Sign out').click();
  await expectSignedOut(page);
  for (const id of ['source-before', 'source-after', 'source-before-meta', 'source-after-meta',
    'change-source-note', 'change-source-title', 'changes', 'round-baseline', 'round-lifetime']) {
    await expect(page.locator(`#${id}`)).toBeEmpty();
  }
});

test('reported ranges identify their own passage and revision, not the parent discussion', async ({ page, session }) => {
  const { file, cli, start } = session;
  const source = 'Use a cache and queue.\n';
  writeFileSync(file, source);
  const jo = user('Jo', 'reader');
  const { thread, revision } = cli('comment', file, '--quote', 'queue', '--body', 'Check this.', '--author', jo.name);
  await gotoReview(page, await start([jo]));
  await signIn(page, jo);
  await page.locator('#round > summary').press('Enter');
  await button(page, 'Mark reviewed').press('Enter');
  await expect(page.locator('#round-baseline')).toContainText('Baseline: available');

  function report(from, to) {
    const { guard } = cli('thread', file, thread.id).thread.controls[0];
    return cli('address', file, thread.id, '--message', thread.messages[0].id, '--revision', revision,
      '--guard', guard, '--author', 'Sam', '--body', 'Check here. @Jo', '--start', `${from}`, '--end', `${to}`).thread.messages.at(-1).id;
  }
  const cache = report(6, 11);
  const queue = report(16, 21);
  const both = report(6, 21);
  const point = report(source.length, source.length);
  const records = page.locator('#round-records');
  const row = id => records.locator(`[data-target="message-${id}"]`);
  const label = 'Reported range · Line 1, column 7 to Line 1, column 12';
  await expect(row(cache)).toContainText(label);
  await expect(row(cache)).not.toContainText(/column 17|sha256:|UTF-8 bytes/);
  await expect(row(queue)).toContainText('Reported range · Line 1, column 17 to Line 1, column 22');
  await expect(row(both)).toContainText('Reported range · Line 1, column 7 to Line 1, column 22');
  await expect(row(point)).toContainText('Insertion point · Line 2, column 1');
  const details = row(cache).locator('+ details');
  await details.locator('summary').press('Enter');
  await expect(details).toContainText('UTF-8 bytes 6–11');
  await expect(details).toContainText(revision);
  await row(cache).press('Enter');
  const evidence = message(card(page, thread.id), cache);
  await expect(evidence).toBeFocused();
  await expect(evidence).toContainText(label, { useInnerText: true });
  const activity = page.locator('#activity');
  const reportItem = activity.locator(`[data-target="${cache}"]`).first();
  await button(page, 'Remaining work').press('Enter');
  await expect(reportItem).toContainText(label);
  await button(activity, 'Close').press('Enter');
  await button(page, 'Notifications').press('Enter');
  await expect(reportItem).toContainText(label);
  await reportItem.locator('+ details summary').press('Enter');
  await expect(activity.locator('details[open]')).toContainText('UTF-8 bytes 6–11');

  writeFileSync(file, source + 'Revised.\n');
  for (const target of [reportItem, evidence, row(cache), row(queue), row(both), row(point)]) {
    await expect(target).toContainText('Reported range · different revision', { useInnerText: true });
    await expect(target).not.toContainText(/Line \d+, column/, { useInnerText: true });
  }
  await expect(details).toContainText(revision);
  await expect(button(evidence, 'Show reported range')).toHaveCount(0);
  change(session, 'delete-thread', thread.id);
  for (const root of [records, activity]) {
    await expect(root).not.toContainText(cache);
    await expect(root).not.toContainText('Check here.');
  }
  await expect(evidence).toHaveCount(0);
});

test('standalone comparison rows identify highlights and distinguish an agent opener from an agent reply', async ({ page, session, tools }) => {
  const { file, cli, start } = session;
  writeFileSync(file, 'Check the queue.');
  const { document_id } = cli('init', file);
  const jo = user('Jo', 'reader');
  const agent = { name: 'Scout', token: randomBytes(32).toString('hex'), grants: [{ document_id, role: 'commenter' }] };
  const url = await start([jo], [agent]);
  const act = agentClient(url, tools.cert, agent.token);
  await gotoReview(page, url);
  await signIn(page, jo);
  await page.locator('#round > summary').press('Enter');
  await button(page, 'Mark reviewed').press('Enter');
  await expect(page.locator('#round-baseline')).toContainText('Baseline: available');

  const records = page.locator('#round-records');
  const row = thread => records.locator(`[data-target="thread-${thread.id}"]`);
  const highlight = name => cli('highlight', file, '--quote', 'queue', '--author', name).thread;
  const scout = highlight('Scout');
  const lee = highlight('Lee');
  await expect(row(scout)).toContainText('Scout · queue');
  await expect(row(lee)).toContainText('Lee · queue');
  await act({ op: 'reply', id: scout.id, body: 'A reply.' });
  const { thread: bot } = await act({ op: 'comment', quote: 'queue', start: 10, guard: undefined, body: 'Agent feedback.' });
  await expect(row(bot)).toContainText('Agent Scout · queue');
  await expect(row(scout)).not.toContainText('Agent');
  await expect(records).toContainText('Agent Scout · A reply.');
  change(session, 'delete', bot.id, bot.messages[0].id);
  await expect(records).not.toContainText('Agent feedback.');
  await expect(records).not.toContainText(bot.messages[0].id);
  await expect(row(bot)).toContainText('Agent Scout · queue');
  await button(page, 'Remaining work').press('Enter');
  const group = id => page.locator(`#activity-items [data-group="${id}"] > .review-label`);
  await expect(group(bot.id)).toContainText('Agent Scout · queue');
  await expect(group(scout.id)).not.toContainText('Agent');
  change(session, 'delete-thread', bot.id);
  await expect(group(bot.id)).toHaveCount(0);
  await expect(row(bot)).toHaveCount(0);
  await expect(records).not.toContainText(bot.id);
  await expect(row(lee)).toContainText('Lee · queue');
});

test('a changed diagram discussion compares its current statement separately from its original source', async ({ page, session }) => {
  const { file, cli, start } = session;
  const diagram = '~~~mermaid\n%% id: jobs\nflowchart LR\nA[Run] --> B[Run]\n~~~\n';
  writeFileSync(file, diagram);
  const { document_id } = cli('init', file);
  const { artifacts, revision } = cli('artifacts', file);
  const node = artifacts[0].elements.find(item => item.kind === 'node' && item.target.element === 'B');
  const { thread } = cli('comment', file, '--target', JSON.stringify(node.target), '--body', 'Who owns this step?',
    '--expected-document-id', document_id, '--revision', revision);
  const jo = user('Jo', 'reader');
  await gotoReview(page, await start([jo]));
  await signIn(page, jo);
  await page.locator('#round > summary').press('Enter');
  await button(page, 'Mark reviewed').press('Enter');
  await expect(page.locator('#round-baseline')).toContainText('Baseline: available');

  const moved = `Updated plan.\n\n${diagram.replace('B[Run]', 'B[Wrapped up]')}`;
  writeFileSync(file, moved);
  cli('resolve', file, thread.id);
  const record = page.locator(`#round-records button[data-target="thread-${thread.id}"]`);
  await expect(record).toContainText('Line 6, column 1');
  await expect(record).toContainText('node B');
  await expect(record).toContainText('Current source: A[Run] --> B[Wrapped up]');
  await expect(record).toContainText('Original source: A[Run] --> B[Run]');
  writeFileSync(file, 'Updated plan.\n');
  await expect(record).toContainText('Not placed · detached');
  await expect(record).toContainText('Original source: A[Run] --> B[Run]');
  await expect(record).not.toContainText(/Current source:|Wrapped up|Line 6/);
  await record.press('Enter');
  await expect(card(page, thread.id)).toBeFocused();
});

test('requests and responses identify the reviewed occurrence and question', async ({ page, session }) => {
  const { file, cli, start } = session;
  writeFileSync(file, 'Café worker and worker.\r\n');
  const jo = user('Jo', 'reader');
  const discuss = start => cli('comment', file, '--quote', 'worker', '--start', String(start), '--body', 'Check ownership.');
  const { thread, revision } = discuss(6);
  const other = discuss(17).thread;
  const ask = (note, body) => cli('request', file, note.id, '--to', 'Sam', '--author', jo.name, '--body', body).thread.messages.at(-1);
  const first = ask(thread, 'Which queue?');
  const second = ask(other, first.body);
  const size = ask(other, 'Enough space?');
  await gotoReview(page, await start([jo]));
  await signIn(page, jo);
  await page.locator('#round > summary').press('Enter');
  await button(page, 'Mark reviewed').click();
  await expect(page.locator('#round-baseline')).toContainText('Baseline: available');

  const records = page.locator('#round-records');
  const repeat = ask(other, size.body);
  const repeated = records.locator(`[data-target="message-${repeat.id}"]`);
  await expect(repeated).toContainText('Line 1, column 17');
  await expect(repeated).toContainText(size.body);
  // Answer in a different order with the same author, outcome and evidence.
  const answers = [];
  for (const [note, request, column] of [[other, size, 17], [thread, first, 6], [other, second, 17], [other, repeat, 17]]) {
    const response = cli('approve', file, request.id, '--author', 'Sam', '--revision', revision, '--body', 'Checked.').thread.messages.at(-1);
    const where = `Line 1, column ${column}`;
    const target = records.locator(`[data-target="message-${response.id}"]`);
    await expect(target).toContainText('Approval · Checked.');
    for (const entry of [message(card(page, note.id), request.id), message(card(page, note.id), response.id), target]) {
      await expect(entry).toContainText(where, { useInnerText: true });
      await expect(entry).toContainText(request.body, { useInnerText: true });
      await expect(entry).not.toContainText(/UTF-8 bytes|sha256:/, { useInnerText: true });
    }
    answers.push({ response, request, where, target });
  }
  const original = answers[0];
  const duplicate = answers.at(-1);
  expect(await duplicate.target.innerText()).not.toBe(await original.target.innerText());
  await button(page, 'Summary').press('Enter');
  const summary = page.locator('#activity');
  for (const { response, request, where } of answers) {
    const entry = summary.locator(`button[data-target="${response.id}"]`);
    await expect(entry).toContainText(where);
    await expect(entry).toContainText(request.body);
    await expect(entry).toContainText('Checked.');
  }
  const similar = summary.getByRole('button', { name: /Enough space\?/ });
  await expect(similar).toHaveCount(2);
  expect(new Set(await similar.allInnerTexts()).size).toBe(2);
  await summary.locator(`button[data-target="${duplicate.response.id}"]`).press('Enter');
  const selected = message(card(page, other.id), duplicate.response.id);
  await expect(selected).toBeFocused();
  await button(selected, 'View request').press('Enter');
  await expect(message(card(page, other.id), repeat.id)).toBeFocused();
  await button(page, 'Summary').press('Enter');
  change(session, 'delete-thread', other.id);
  for (const root of [summary, records]) {
    await expect(root).not.toContainText(size.body);
    await expect(root).not.toContainText('Line 1, column 17');
    await expect(root).toContainText(first.body);
  }
});

test('comparison and notifications judge each response against its own request', async ({ page, session, tools }) => {
  const { file, cli, start } = session;
  const source = 'First queue.\n\nSecond queue.\n';
  writeFileSync(file, source);
  const { thread, revision, document_id } = cli('comment', file, '--quote', 'queue', '--start', String(source.lastIndexOf('queue')), '--body', 'Check capacity.');
  const jo = user('Jo', 'reader');
  const ask = () => cli('request', file, thread.id, '--to', 'Sam', '--author', jo.name, '--body', 'Enough space?').thread.messages.at(-1);
  const original = ask();
  const agent = { name: 'Sam', token: randomBytes(32).toString('hex'), grants: [{ document_id, role: 'proposer' }] };
  const url = await start([jo], [agent]);
  const act = agentClient(url, tools.cert, agent.token);
  await gotoReview(page, url);
  await signIn(page, jo);
  await page.locator('#round > summary').press('Enter');
  await button(page, 'Mark reviewed').click();
  await expect(page.locator('#round-baseline')).toContainText('Baseline: available');

  // A local author and an authenticated agent share a display name.
  const approval = cli('approve', file, original.id, '--author', 'Sam', '--revision', revision, '--body', 'Checked.').thread.messages.at(-1);
  const note = card(page, thread.id);
  await expect(message(note, original.id)).toContainText('Approval by Sam', { useInnerText: true });
  const records = page.locator('#round-records');
  const approved = records.locator(`[data-target="message-${approval.id}"]`);
  await expect(approved).toContainText('Approval · Checked.');
  cli('reattach', file, thread.id, '--quote', 'queue', '--start', String(source.indexOf('queue')));
  await expect(approved).toContainText('Approval · Stale · passage moved');
  await expect(approved).toContainText('Line 3, column 8');
  await expect(approved).not.toContainText('Line 1, column 7');
  const current = ask();
  const completion = (await act({ op: 'complete', id: current.id, body: 'Checked.' })).thread.messages.at(-1);
  const completed = records.locator(`[data-target="message-${completion.id}"]`);
  await expect(completed).toContainText('Agent Sam · Completion · Checked.');
  await expect(message(note, current.id)).toContainText('Completion by Agent Sam', { useInnerText: true });
  await expect(message(note, completion.id)).toHaveAccessibleName('Completion by Agent Sam');
  await expect(completed).toContainText('Line 1, column 7');
  await expect(completed).toContainText(original.body);
  await expect(approved).toContainText('Approval · Stale · passage moved');

  writeFileSync(file, source + '\nUnrelated paragraph.\n');
  await expect(completed).toContainText('Completion · Stale · unplaced (ambiguous)');
  // Restoring the exact placement does not restore the reviewed revision.
  cli('reattach', file, thread.id, '--quote', 'queue', '--start', String(source.indexOf('queue')));
  await expect(completed).toContainText('Agent Sam · Completion · Stale · source changed');
  await expect(message(note, current.id)).toContainText('Completion by Agent Sam', { useInnerText: true });
  await expect(message(note, original.id)).toContainText('Approval by Sam', { useInnerText: true });
  await expect(approved).toContainText('Approval · Stale · passage moved');
  await expect(approved).not.toContainText('Line 1, column 7');
  await button(page, 'Notifications').press('Enter');
  const notifications = page.locator('#activity');
  await expect(notifications.getByRole('button', { name: /Response · Approval/ })).toContainText('Stale · passage moved');
  await expect(notifications.getByRole('button', { name: /Response · Completion/ })).toContainText('Agent Sam · Stale · source changed');
  await expect(notifications.getByRole('button', { name: /Response · Completion/ })).toContainText(original.body);
  change(session, 'delete-thread', thread.id);
  await expect(notifications).toContainText('No notifications.');
  await expect(records).not.toContainText('Checked.');
});

test('a source-writing HTTPS editor follows evidence, decides separately and asks again without saving a pass', async ({ page, session, tools }) => {
  const { file, cli, start } = session;
  writeFileSync(file, '# Plan\n\nUse a queue here.\n\nKeep a cache there.\n');
  const first = cli('comment', file, '--quote', 'queue', '--body', 'Which queue?', '--author', 'Lee').thread;
  const second = cli('comment', file, '--quote', 'cache', '--body', 'How big?', '--author', 'Lee').thread;
  const { document_id } = cli('thread', file, first.id);
  const jo = { ...user('Jo', 'editor'), source_write: true };
  const agent = { name: 'Scout', token: randomBytes(32).toString('hex'), grants: [{ document_id, role: 'proposer' }] };
  const url = await start([jo], [agent]);

  // A remote agent proposes twice and reports the comment addressed over HTTP.
  const act = agentClient(url, tools.cert, agent.token);
  const durable = (await act({ op: 'suggest', id: first.id, replacement: 'durable queue' })).thread.suggestions[0];
  const fast = (await act({ op: 'suggest', id: first.id, replacement: 'fast queue' })).thread.suggestions[1];
  const feedback = first.messages[0].id;
  const reported = await act({ op: 'address', id: first.id, message_id: feedback, body: 'Proposed a durable queue.', suggestion_id: durable.id });
  const evidence = reported.thread.messages.at(-1);
  expect(evidence).toMatchObject({ agent: true, author: agent.name, address: { message_id: feedback, suggestion_id: durable.id } });
  expect(reported.thread.status).toBe('open');

  await gotoReview(page, url);
  await signIn(page, jo);
  await page.locator('#round > summary').press('Enter');
  const panel = page.getByRole('region', { name: 'Review pass' });
  const baseline = page.locator('#round-baseline');
  // Protected reviews keep a pass for this page only. Nothing is offered for storage.
  await expect(button(panel, 'Save pass…')).toBeHidden();
  await expect(button(panel, 'Restore pass…')).toBeHidden();
  const inspected = cli('read', file).revision;
  await button(panel, 'Mark reviewed').click();
  await expect(baseline).toHaveText(/^Baseline: available/);
  await expect(page.locator('#round-revisions p')).toContainText(`Your pass: ${inspected}`);
  await expect(page.locator('#round-lifetime')).toHaveText(`Kept for this page only · from ${url}`);

  // Follow evidence by ID in both directions and return.
  const note = card(page, first.id);
  const report = message(note, evidence.id);
  await expect(report).toContainText('Reported addressed · current');
  await expect(report).toContainText('not verified as applied');
  const row = note.locator(`.suggestion[data-suggestion-id="${durable.id}"]`);
  const other = note.locator(`.suggestion[data-suggestion-id="${fast.id}"]`);
  await button(report, 'Go to linked proposal').click();
  await expect(row).toBeFocused();
  await button(row, 'Go to evidence').click();
  await expect(report).toBeFocused();
  await button(report, 'Go to feedback').click();
  await expect(message(note, feedback)).toBeFocused();
  await button(page, 'Return to feedback').click();
  await expect(report).toBeFocused();

  const decisions = [];
  page.on('request', request => {
    if (request.method() === 'POST' && request.url().endsWith('/api/threads')) decisions.push(request.postDataJSON());
  });
  const form = page.locator('#collaborate');
  await button(row, 'Accept').click();
  await expect(form).toContainText('Accept proposal?');
  await button(form, 'Confirm accept').click();
  await expect(row.locator('.outcome')).toHaveText(/^Applied at revision sha256:/);
  const applied = cli('read', file);
  expect(applied.markdown).toBe('# Plan\n\nUse a durable queue here.\n\nKeep a cache there.\n');
  await expect(row.locator('.outcome')).toHaveText(`Applied at revision ${applied.revision}`);

  // The other proposal targeted the replaced bytes. It can only be rejected,
  // with the guard and revision shown after the acceptance.
  await expect(button(other, 'Accept')).toHaveCount(0);
  await button(other, 'Reject').click();
  await button(form, 'Confirm reject').click();
  await expect(other.locator('.outcome')).toHaveText('Rejected');
  const [accept, reject] = decisions;
  expect(accept).toMatchObject({ op: 'accept', id: durable.id, revision: inspected });
  expect(reject).toMatchObject({ op: 'reject', id: fast.id, revision: applied.revision });
  expect(reject.guard).not.toBe(accept.guard);
  expect(cli('read', file).markdown).toBe(applied.markdown);

  // Ask for another round on the passage still in place.
  const next = card(page, second.id);
  await button(next, 'Request review').click();
  await form.getByLabel('Reviewer').fill(agent.name);
  await form.getByLabel('Question').fill('Please size the cache.');
  await button(form, 'Request review').click();
  await expect(next).toContainText('Please size the cache.');
  const asked = cli('thread', file, second.id).thread.messages.at(-1);
  expect(asked.request).toMatchObject({ to: agent.name, revision: applied.revision });
  for (const id of [first.id, second.id]) expect(cli('thread', file, id).thread.status).toBe('open');

  // Deciding and requesting did not move the pass. The comparison shows the
  // applied bytes and the changed records.
  await expect(baseline).toHaveText(/^Baseline: available/);
  await expect(page.locator('#round-revisions p')).toContainText(`Your pass: ${inspected}`);
  await button(panel, 'Compare').click();
  await expect(page.locator('#document [data-ghost="added"]')).toHaveText('Added');
  expect(await painted(page, 'change')).toEqual(['durable ']);
  const records = page.locator('#round-records');
  await expect(records.locator(`[data-target="suggestion-${durable.id}"]`)).toContainText('Applied · Replacement: durable queue');
  await expect(records.locator(`[data-target="suggestion-${fast.id}"]`)).toContainText('Rejected · Replacement: fast queue');
  await expect(records).toContainText(`suggestion ${durable.id} · Applied at revision ${applied.revision}`);

  // Losing the login ends the pass. Signing in again starts without one.
  await button(page, 'Sign out').click();
  await expectSignedOut(page);
  await signIn(page, jo);
  await expect(baseline).toHaveText(/^Baseline: missing/);
  await page.locator('#round > summary').press('Enter');
  await expect(button(panel, 'Compare')).toBeDisabled();
  await expect(page.locator('#document [data-ghost]')).toHaveCount(0);
  await expect(button(panel, 'Save pass…')).toBeHidden();
});
