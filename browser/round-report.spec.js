const { expect } = require('@playwright/test');
const { execFileSync } = require('node:child_process');
const { writeFileSync } = require('node:fs');
const { join } = require('node:path');
const { pathToFileURL } = require('node:url');
const { test } = require('./open');
const { change } = require('./discussion');

test('read only visible proposal decisions since the pass after resolution offline', async ({ binary, page, session, workDir }) => {
  const { file, cli } = session;
  writeFileSync(file, 'Ship the old plan.\n');
  const { thread } = cli('comment', file, '--quote', 'old', '--body', 'Private feedback');
  const propose = (id, text) => cli('suggest', file, id, '--with', text).suggestion.id;
  const earlier = propose(thread.id, 'earlier alternative');
  cli('reject', file, earlier);
  const accepted = propose(thread.id, 'intermediate replacement');
  const { guard } = cli('round', file, '--as', 'Jo');
  cli('round', file, '--as', 'Jo', '--mark-reviewed', guard);

  const hidden = cli('comment', file, '--quote', 'plan', '--body', 'Private comment').thread.id;
  const removed = propose(hidden, 'hidden option');
  cli('reject', file, removed);
  change(session, 'delete-thread', hidden);
  const rejected = propose(thread.id, 'private alternative');
  cli('reject', file, rejected);
  const revision = cli('accept', file, accepted).suggestion.applied_revision;
  cli('resolve', file, thread.id);
  writeFileSync(file, 'Ship the final plan.\n');

  const report = join(workDir, 'round.html');
  const home = join(workDir, 'profile');
  execFileSync(binary, ['round', file, '--as', 'Jo', '--html', '-o', report], {
    env: { ...process.env, HOME: home, XDG_CONFIG_HOME: home, DOCT_AUTHOR: undefined,
      DOCT_TOKEN: undefined, DOCT_ORIGIN: undefined }, timeout: 10000,
  });
  await page.context().setOffline(true);
  await page.setViewportSize({ width: 360, height: 740 });
  await page.goto(pathToFileURL(report).href);
  await page.getByRole('link', { name: 'Decisions' }).click();
  const decisions = page.getByRole('region', { name: 'Proposal decisions since your pass' });
  await expect(decisions).toBeInViewport();
  await expect(decisions.getByRole('heading', { level: 3 })).toHaveText([`Thread ${thread.id}`]);
  await expect(decisions.getByRole('listitem').filter({ hasText: accepted }))
    .toHaveText(`Changed proposal ${accepted}: accepted, produced revision ${revision}`);
  await expect(decisions.getByRole('listitem').filter({ hasText: rejected }))
    .toHaveText(`New proposal ${rejected}: rejected`);
  expect(await page.evaluate(() => document.scrollingElement.scrollWidth <= innerWidth)).toBe(true);
  await page.getByRole('link', { name: 'Work' }).click();
  await expect(page.locator('#work')).toContainText('No outstanding work.');
  const html = await page.content();
  for (const secret of [earlier, hidden, removed, guard, 'Private feedback', 'private alternative', 'intermediate replacement']) {
    expect(html).not.toContain(secret);
  }
});
