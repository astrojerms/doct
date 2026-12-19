const { expect, mergeTests } = require('@playwright/test');
const { writeFileSync } = require('node:fs');
const { join: path } = require('node:path');
const { test: present, join, inspect, submit } = require('./present');
const { test: shared } = require('./sharing');
const { openLive } = require('./open');
const { button, edit, message } = require('./discussion');

const test = mergeTests(present, shared);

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
