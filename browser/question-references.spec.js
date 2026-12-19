const { expect, mergeTests } = require('@playwright/test');
const { writeFileSync } = require('node:fs');
const { join: path } = require('node:path');
const { test: present, join, inspect, submit } = require('./present');
const { test: shared } = require('./sharing');
const { openLive } = require('./open');
const { button, card, change, edit, message } = require('./discussion');

const test = mergeTests(present, shared);

async function searchApproval(page, workDir, presentation, session) {
  const file = path(workDir, 'plan.md');
  const review = await presentation.present('~~~doct-question\nversion: 1\nid: go\nkind: approve\nprompt: Proceed?\n~~~', { file });
  await join(page, review);
  await button(page, 'Question · Proceed?').press('Enter');
  await page.getByRole('radio', { name: 'Yes' }).press('Space');
  await button(page, 'Queue answer').press('Enter');
  await button(page, 'Close questions').press('Enter');
  await inspect(page);
  const { thread_ids: [thread] } = await submit(page);
  await presentation.stop();

  const { cli } = session;
  const { messages: [answer, reply] } = cli('reply', file, thread, '--body', 'Another view').thread;
  const documents = [{ path: 'plan.md', document_id: review.document_id }];
  writeFileSync(path(workDir, 'doct.workspace.json'), JSON.stringify({ version: 1, storage: 'adjacent', documents }));
  const url = await session.start(undefined, undefined, workDir);
  await page.setViewportSize({ width: 360, height: 480 });
  await openLive(page, url);
  await button(page, 'Search workspace').press('Enter');
  const query = page.locator('#workspace-query');
  const hit = page.locator(`#workspace-results button[data-thread-id="${thread}"]`);
  const note = card(page, thread);
  const opener = message(note, answer.id);
  const body = opener.locator('.message-body');
  const quote = note.locator(':scope > details > blockquote');
  const opened = note.locator('details[open]');
  const search = async text => {
    await query.fill(text);
    await query.press('Enter');
    await expect(hit).toBeVisible();
  };

  return { file, url, review, thread, answer, reply, query, hit, note, opener, body, quote, opened, search };
}

test('workspace text results reveal only the matching current answer evidence', async ({ page, workDir, presentation, session }) => {
  const { url, review, thread, answer, reply, query, hit, note, opener, body, quote, opened, search } =
    await searchApproval(page, workDir, presentation, session);
  await search('aNSWER TO');
  await expect(hit).toHaveAttribute('data-message-id', answer.id);
  // Unsubmitted edits to the filters must not retarget the displayed result.
  await query.fill('Another view');
  await hit.press('Enter');
  await expect(opener).toBeFocused();
  await expect(body).toBeInViewport();
  await expect(body).toContainText('Answer to go');
  await expect(opened).toHaveCount(1);
  expect(page.url()).toBe(`${url}/#message?document=${review.document_id}&thread=${thread}&id=${answer.id}`);
  expect(await page.evaluate(() => JSON.stringify([history.state, localStorage, sessionStorage]))).not.toContain('aNSWER TO');
  await page.goBack();
  await expect(query).toBeVisible();
  await page.goForward();
  await expect(opener).toBeFocused();
  await expect(opened).toHaveCount(0);

  await button(note, 'Bookmark thread').click();
  await page.locator('#workspace-open').click();
  await search('prompt: Proceed?');
  await hit.press('Enter');
  await expect(note).toBeFocused();
  await expect(quote).toBeInViewport();
  await expect(quote).toContainText('prompt: Proceed?');
  await expect(opened).toHaveCount(1);
  await page.locator('#workspace-open').click();
  await page.locator('#workspace-bookmarks').click();
  await hit.click();
  await expect(note).toBeFocused();
  await expect(opened).toHaveCount(0);

  await page.locator('#workspace-open').click();
  await button(page, 'Search workspace').click();
  await search('Another view');
  await hit.click();
  await expect(message(note, reply.id)).toBeFocused();
  await expect(opened).toHaveCount(0);
});

test('workspace search does not reveal a substitute after a correction or withdrawal', async ({ page, workDir, presentation, session }) => {
  const { file, thread, answer, hit, note, opener, opened, search } = await searchApproval(page, workDir, presentation, session);
  const { cli } = session;
  // Both the quote and the edited message match. Revert the edit before the
  // document loads, leaving only the quote, not the chosen message, matching.
  change({ cli, file }, 'edit', thread, answer.id, 'prompt: Proceed?');
  await search('prompt: Proceed?');
  await expect(hit).toHaveAttribute('data-message-id', answer.id);
  await page.route('**/api/document', route => {
    change({ cli, file }, 'undo', thread, answer.id);
    return route.continue();
  }, { times: 1 });
  await hit.click();
  await expect(opener).toBeFocused();
  await expect(opened).toHaveCount(0);

  await page.locator('#workspace-open').click();
  await search('Answer to');
  await page.route('**/api/document', route => {
    change({ cli, file }, 'delete', thread, answer.id);
    return route.continue();
  }, { times: 1 });
  await hit.click();
  await expect(page.locator('#workspace-note')).toContainText(/unavailable/i);
  await expect(hit).toHaveCount(0);
  await expect(note).toHaveCount(0);
});

test('workspace links come from authored discussion, not literal answer values', async ({ page, workDir, presentation, session }) => {
  const design = path(workDir, 'design.md');
  writeFileSync(design, 'Routing design');
  const { document_id: target } = session.cli('init', design);
  const fragment = `#document?document=${target}`;
  const value = `Read ${fragment} now for \`@Jo\``;
  const file = path(workDir, 'plan.md');
  const review = await presentation.present('~~~doct-question\nversion: 1\nid: route\nkind: clarify\nprompt: Which design?\n~~~', { file });
  await join(page, review);
  await button(page, 'Question · Which design?').press('Enter');
  await expect(page.locator('#answer-prompt')).toBeFocused();
  await page.locator('#answer-value').fill(value);
  await button(page, 'Queue answer').press('Enter');
  await button(page, 'Close questions').press('Enter');
  await inspect(page);
  const { thread_ids: [thread] } = await submit(page);
  await presentation.stop();

  const { messages: [answer, reply] } = session.cli('reply', file, thread, '--body', `See ${fragment} first`).thread;
  const encoded = `"Read ${fragment} now for \\u0060\\u0040Jo\\u0060"`;
  expect(answer.body).toBe(`Answer to \`route\` (clarify): \`${encoded}\``);
  const documents = [{ path: 'plan.md', document_id: review.document_id }, { path: 'design.md', document_id: target }];
  writeFileSync(path(workDir, 'doct.workspace.json'), JSON.stringify({ version: 1, storage: 'adjacent', documents }));
  const url = await session.start(undefined, undefined, workDir);
  await openLive(page, `${url}/#document?document=${review.document_id}`);
  const opener = message(page, answer.id);
  await expect(opener.locator('.answer-result')).toContainText(value, { useInnerText: true });
  const body = opener.locator('.message-body');
  await expect(body).toBeHidden();
  await opener.locator('summary').filter({ hasText: /^Original message$/ }).press('Enter');
  await expect(body).toBeVisible();
  await expect(body).toContainText(encoded);
  const follow = button(opener, 'Follow link');
  await expect(follow).toHaveCount(0);

  await edit(page, opener, `Use ${fragment} instead`);
  await expect(follow).toBeVisible();
  await button(opener, 'Undo edit').press('Enter');
  await expect(opener.locator('.message-body')).toContainText(encoded);
  await expect(follow).toHaveCount(0);
  await button(message(page, reply.id), 'Follow link').press('Enter');
  await expect(page.locator('#document')).toContainText('Routing design');
});
