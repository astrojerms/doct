const { expect } = require('@playwright/test');
const { readFileSync, renameSync, writeFileSync } = require('node:fs');
const { openLive } = require('./open');
const { test, inspect, join, submit } = require('./present');
const { button, card, change, message } = require('./discussion');

const disclosure = (root, label) => root.getByText(label, { exact: true });

async function inspectDetails(root, label) {
  const summary = disclosure(root, label);
  await summary.press('Enter');
  await expect(summary).toBeFocused();
  return summary;
}

test('keep the selected discussion evidence in view when a preceding card grows on a phone', async ({ page, session }) => {
  await page.setViewportSize({ width: 360, height: 720 });
  const { file, cli, start } = session;
  writeFileSync(file, 'Check the worker.\n\nUse a queue.');
  const earlier = cli('comment', file, '--quote', 'worker', '--body', 'Check this.').thread;
  const { thread, revision } = cli('comment', file, '--quote', 'queue', '--body', 'Check this.');
  const ask = () => cli('request', file, thread.id, '--to', 'Sam', '--body', 'Check this.').thread.messages.at(-1);
  const request = ask();
  const approval = cli('approve', file, request.id, '--author', 'Sam', '--revision', revision, '--body', 'Checked.').thread.messages.at(-1);
  const other = ask();
  const first = cli('suggest', file, thread.id, '--with', 'durable queue').suggestion;
  const second = cli('suggest', file, thread.id, '--with', 'durable queue').suggestion;
  const guard = cli('thread', file, thread.id).thread.controls[0].guard;
  const report = cli('address', file, thread.id, '--message', thread.messages[0].id, '--revision', revision,
    '--guard', guard, '--body', 'Proposed it.', '--suggestion', second.id).thread.messages.at(-1);
  await openLive(page, await start());
  const note = card(page, thread.id);
  const proposal = id => note.locator(`[data-suggestion-id="${id}"]`);
  await inspectDetails(message(note, request.id), 'Request details');
  await inspectDetails(message(note, report.id), 'Report details');
  await inspectDetails(note, 'Thread details');
  await inspectDetails(proposal(second.id), 'Proposal details');
  const response = await inspectDetails(message(note, approval.id), 'Request details');
  await expect(response).toBeInViewport({ ratio: 1 });
  const top = (await response.boundingBox()).y;
  cli('reply', file, earlier.id, '--body', 'A long update. '.repeat(120));
  await expect(card(page, earlier.id)).toContainText('A long update.');
  await expect(response).toBeFocused();
  await expect(response).toBeInViewport({ ratio: 1 });
  expect(Math.abs((await response.boundingBox()).y - top)).toBeLessThan(2);
  await expect(note.locator('details[open]')).toHaveCount(5);
  await expect(message(note, request.id)).toContainText(approval.id, { useInnerText: true });
  await expect(message(note, approval.id)).toContainText(request.id, { useInnerText: true });
  await expect(message(note, other.id)).not.toContainText(other.id, { useInnerText: true });
  await expect(message(note, report.id)).toContainText(second.id, { useInnerText: true });
  await expect(proposal(second.id)).toContainText(second.id, { useInnerText: true });
  await expect(proposal(first.id)).not.toContainText(first.id, { useInnerText: true });

  // Closing one side of a request must not close its response on refresh.
  const closed = disclosure(message(note, request.id), 'Request details');
  await closed.press('Enter');
  change(session, 'delete', thread.id, thread.messages[0].id);
  await expect(message(note, report.id)).toContainText('the feedback was withdrawn');
  await expect(closed).toBeFocused();
  await expect(note.locator('details[open]')).toHaveCount(4);
  await expect(message(note, request.id)).not.toContainText(approval.id, { useInnerText: true });
  await expect(message(note, approval.id)).toContainText(request.id, { useInnerText: true });
  await expect(message(note, report.id)).toContainText(second.id, { useInnerText: true });
  await expect(button(message(note, report.id), 'Go to feedback')).toHaveCount(0);
});

test('an identical record under another thread or review does not inherit disclosure state', async ({ page, session }, info) => {
  const { file, cli, start } = session;
  writeFileSync(file, 'Use a queue.');
  const thread = cli('comment', file, '--quote', 'queue', '--body', 'Check this.').thread;
  const other = cli('comment', file, '--quote', 'queue', '--body', 'Check this.').thread;
  const ask = id => cli('request', file, id, '--to', 'Sam', '--body', 'Check this.').thread.messages.at(-1);
  const request = ask(thread.id);
  const peer = ask(other.id);
  await openLive(page, await start());
  const entry = id => message(card(page, id), request.id);
  await inspectDetails(entry(thread.id), 'Request details');
  const review = `${file}.doct.json`;
  const saved = JSON.parse(readFileSync(review, 'utf8'));
  const replace = () => {
    writeFileSync(`${review}.new`, JSON.stringify(saved));
    renameSync(`${review}.new`, review);
  };
  [saved.threads[0].id, saved.threads[1].id] = [other.id, thread.id];
  replace();
  await expect(entry(other.id)).toBeVisible();
  const substitute = message(card(page, thread.id), peer.id);
  await expect(substitute).not.toContainText(peer.id, { useInnerText: true });
  await expect(disclosure(substitute, 'Request details')).not.toBeFocused();
  await expect(disclosure(entry(other.id), 'Request details')).not.toBeFocused();
  await expect(entry(other.id)).not.toContainText(request.id, { useInnerText: true });

  await inspectDetails(entry(other.id), 'Request details');
  const next = info.outputPath('next.md');
  writeFileSync(next, 'Use a queue.');
  saved.document_id = cli('init', next).document_id;
  saved.threads[1].messages[0].body = 'Replacement review';
  replace();
  await expect(card(page, thread.id)).toContainText('Replacement review');
  await expect(disclosure(entry(other.id), 'Request details')).not.toBeFocused();
  await expect(entry(other.id)).not.toContainText(request.id, { useInnerText: true });
});

const question = '~~~doct-question\nversion: 1\nid: go\nkind: approve\nprompt: Proceed?\n~~~';

async function answerProceed(page, { cli, present }) {
  const ready = await present(`${question}\n\nContext`);
  await join(page, ready);
  await button(page, 'Question · Proceed?').press('Enter');
  await page.getByRole('radio', { name: 'Yes' }).press('Space');
  await button(page, 'Queue answer').press('Enter');
  await button(page, 'Close questions').press('Enter');
  await inspect(page);
  const { thread_ids: [id] } = await submit(page);
  const file = ready.path;
  return { file, id, note: card(page, id), opener: cli('thread', file, id).thread.messages[0] };
}

test('an immediate reply follows a replacement passage at the same coordinates without changing the answer', async ({ page, presentation }) => {
  const { cli } = presentation;
  const { file, id, note, opener } = await answerProceed(page, presentation);
  await button(page, 'Finish review').click();
  await submit(page, true);
  await button(note, 'Reply now').press('Enter');
  const composer = page.locator('#composer');
  const visible = { useInnerText: true };
  await expect(composer).toContainText('Proceed? Current answer: Yes', visible);
  await expect(composer).not.toContainText(/Discussion moved|~~~doct-question/, visible);
  const replacement = 'Revised passage'.padEnd(Buffer.byteLength(question), '.');
  writeFileSync(file, replacement);
  cli('reattach', file, id, '--quote', replacement);
  await expect(composer).toContainText('Discussion moved · Line 1, column 1', visible);
  await expect(composer).toContainText('Revised passage', visible);
  await expect(composer).toContainText('Jo', visible);
  await expect(composer).toContainText('Proceed? Stale answer: Yes', visible);
  await inspectDetails(composer, 'Selection details');
  await expect(composer).toContainText(opener.answer.digest, visible);
  writeFileSync(file, 'A different document.');
  await expect(composer).toContainText('Not placed', visible);
  await expect(composer).not.toContainText('Line 1', visible);
  await expect(composer).toContainText('Stale answer: Yes', visible);
  change({ cli, file }, 'delete', id, opener.id);
  await expect(composer).not.toContainText('answer: Yes');
  await expect(composer).not.toContainText(opener.answer.digest);
  await expect(composer).not.toContainText('Proceed?');
});

test('only surviving parts of an answer stay open after correction and withdrawal', async ({ page, presentation }) => {
  const { cli } = presentation;
  const { file, id, note, opener } = await answerProceed(page, presentation);
  const entry = message(note, opener.id);
  await inspectDetails(note, 'Question source');
  await inspectDetails(entry, 'Original message');
  const answer = await inspectDetails(entry, 'Answer details');
  cli('comment', file, '--quote', 'Context', '--body', 'Another discussion');
  await expect(page.locator('#cards')).toContainText('Another discussion');
  await expect(answer).toBeFocused();
  await expect(note.locator('details[open]')).toHaveCount(3);
  change({ cli, file }, 'edit', id, opener.id, 'With reservations');
  await expect(entry).toContainText('With reservations');
  await expect(answer).toBeFocused();
  await expect(note.locator('details[open]')).toHaveCount(2);
  change({ cli, file }, 'delete', id, opener.id);
  await expect(entry).toContainText('Comment deleted');
  await expect(entry).toBeFocused();
  await expect(entry).toBeInViewport();
  await expect(note).not.toContainText(opener.answer.digest);
  await expect(note.locator('details[open]')).toHaveCount(0);
  change({ cli, file }, 'undo', id, opener.id);
  await expect(entry).toContainText('With reservations');
  await expect(entry).not.toContainText(opener.answer.digest, { useInnerText: true });
  await expect(note.locator('details[open]')).toHaveCount(0);
});
