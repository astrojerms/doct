const { expect } = require('@playwright/test');
const { createHash } = require('node:crypto');
const { writeFileSync } = require('node:fs');
const { openLive } = require('./open');
const { test, inspect, items, join, queue, queueReply, submit } = require('./present');
const { button, card, change, message } = require('./discussion');

const quote = '~~~doct-question\nversion: 1\nid: go\nkind: approve\nprompt: Proceed?\n~~~';
const source = `${quote}\n\n**Context**`;
const digest = 'sha256:' + createHash('sha256').update(quote).digest('hex');
const unavailable = 'Could not verify the original answer.';
const row = page => page.locator('#question-list [data-question-id="go"]');
const activate = (root, name) => button(root, name).press('Enter');

async function start(present, file) {
  const ready = await present(source, { file });
  const { instance } = await (await fetch(`${ready.url}/api/document`)).json();
  return { ...ready, instance };
}

async function answer(request, ready, index = 0) {
  const { url, document_id, review_id, revision, instance } = ready;
  const response = await request.post(`${url}/api/review`, { data: {
    document_id, review_id, revision, instance, author: 'Lee', submission_id: `browser-answer-evidence-${index}`,
    comments: [{ start: 0, quote, body: `Reason ${index}`, answer: { question_id: 'go', kind: 'approve', digest, value: false } }],
  } });
  expect(response.status()).toBe(200);
  return (await response.json()).thread_ids[0];
}

async function intercept(page, alter) {
  await page.route('**/api/document', async route => {
    const response = await route.fetch();
    const json = await response.json();
    alter(json);
    await route.fulfill({ response, json });
  });
}

test.afterEach(async ({ page }) => {
  await page.unrouteAll({ behavior: 'wait' });
});

test('a tab without answer support must reload after an upgrade at the same address',
  async ({ page, session, presentation, request }) => {
    const url = await session.open(source);
    await session.stop();
    const connection = page.locator('#connection');
    await expect(connection).toHaveText('Reconnecting');

    const ready = await start(presentation.present, session.file);
    const id = await answer(request, ready);
    await presentation.stop();
    const opener = session.cli('thread', session.file, id).thread.messages[0].id;
    change(session, 'edit', id, opener, 'Approved');
    writeFileSync(session.file, 'Plain prose.');

    // Reconnect as a pre-questions tab, including its old article key.
    await page.route('**/api/document', route => route.continue({
      headers: { ...route.request().headers(), 'doct-questions': undefined },
    }));
    const refresh = page.waitForResponse(`${url}/api/document`);
    expect(await session.start(new URL(url).host)).toBe(url);
    const response = await refresh;
    expect(response.request().headers()['doct-article']).toBeTruthy();
    expect(response.status()).toBe(400);
    expect(await response.text()).not.toContain('Approved');
    await expect(connection).toHaveAttribute('title', /reload the page/i);
    await expect(page.locator('body')).not.toContainText('Approved');

    await page.unrouteAll({ behavior: 'wait' });
    await openLive(page, url);
    const entry = message(page, opener);
    await expect(entry.locator('.message-body')).toHaveText('Approved');
    await expect(entry.locator('.answer-result')).toContainText('No (false)');
    await expect(entry.locator('.answer-result')).toContainText('Stale');
  });

test('a missing choice on refresh does not turn an edited rejection into ordinary feedback or silence',
  async ({ page, presentation, request }) => {
    const { cli, present } = presentation;
    const ready = await start(present);
    const id = await answer(request, ready);
    const opener = cli('thread', ready.path, id).thread.messages[0].id;
    await join(page, ready);
    await activate(page, 'Mark reviewed');
    await expect(page.locator('#round-baseline')).toContainText('available');
    await activate(page, 'Question · go');
    await expect(page.locator('#question-results')).toContainText('No (false)');
    await row(page).focus();
    await intercept(page, snapshot => {
      if (!snapshot.html) delete snapshot.threads[0].messages[0].answer;
    });
    change({ cli, file: ready.path }, 'edit', id, opener, 'Yes');
    await expect(message(page, opener).locator('.message-body')).toHaveText('Yes');
    await expect(message(page, opener)).toContainText(unavailable);
    await expect(page.locator(`#round-records [data-target="message-${opener}"]`)).toContainText('answer evidence unavailable');
    await expect(row(page)).toBeFocused();
    await expect(row(page)).toContainText('Answer evidence unavailable');
    await expect(page.locator('#question-results')).toBeEmpty();
    await activate(page, 'Close questions');
    await activate(page, 'Search');
    await page.locator('#query').fill(unavailable);
    await expect(page.locator('#results button')).toHaveCount(0);
    await page.locator('#query').fill('Yes');
    await expect(page.locator('#results')).toContainText(unavailable);
    await page.keyboard.press('Escape');
    await page.unrouteAll({ behavior: 'wait' });
    cli('reply', ready.path, id, '--body', 'Please explain');
    await expect(message(page, opener).locator('.answer-result')).toContainText('No (false)');
    await activate(page, 'Question · go');
    await expect(row(page)).toContainText('1 current answer');
    change({ cli, file: ready.path }, 'delete', id, opener);
    await expect(row(page)).toContainText('Unanswered');
    await expect(card(page, id)).not.toContainText(unavailable);
    await expect(card(page, id)).toContainText('Please explain');
  });

test('search matches authored text, not answer labels, and refreshes warnings on the focused result',
  async ({ page, presentation, request }) => {
    const { cli, present } = presentation;
    const ready = await start(present);
    const id = await answer(request, ready);
    const [opener, reply] = cli('reply', ready.path, id, '--body', 'Why No (false)?').thread.messages;

    // Hold the first unchanged-article poll until the result is focused.
    await page.addInitScript(() => Object.defineProperty(navigator, 'locks', { value: undefined }));
    const now = Date.now();
    await page.clock.install({ time: now });
    await page.clock.pauseAt(now + 10000);
    await join(page, ready);
    await activate(page, 'Search');
    const query = page.locator('#query');
    const hits = page.locator('#results button');
    await query.fill('Current answer');
    expect(cli('search', ready.path, '--query', 'Current answer').threads).toEqual([]);
    await expect(hits).toHaveCount(0);
    await query.fill('No (false)');
    await expect(hits).toHaveAttribute('data-message-id', reply.id);
    await expect(hits).toContainText(reply.body);
    await query.fill('prompt: Proceed?');
    await expect(hits).toHaveCount(2);
    await expect(hits.last()).toHaveAttribute('data-thread-id', id);
    await expect(hits.last()).toContainText('prompt: Proceed?');

    await query.fill(opener.body);
    await query.press('ArrowDown');
    await expect(hits).toHaveAttribute('data-message-id', opener.id);
    await expect(hits).toBeFocused();
    await expect(hits).not.toContainText(unavailable);
    await page.route('**/api/document', async route => {
      const response = await route.fetch();
      const body = (await response.text()).replace('"value":false', '"value":true,"value":false');
      await route.fulfill({ response, body });
    }, { times: 1 });
    await page.clock.fastForward(1500);
    await expect(hits).toContainText(unavailable);
    await expect(hits).toContainText(opener.body);
    await expect(hits).toBeFocused();
    await page.clock.fastForward(1500);
    await expect(hits).not.toContainText(unavailable);
    await expect(hits).toBeFocused();
    await page.keyboard.press('Enter');
    const entry = message(card(page, id), opener.id);
    await expect(entry).toHaveAttribute('aria-current', 'true');
    await expect(entry.locator('.answer-result')).toContainText('No (false)');
  });

test('contradictory openers cannot supply choices, authors or counts alongside valid and ordinary discussions',
  async ({ page, presentation, request }) => {
    const { cli, present } = presentation;
    const ready = await start(present);
    const changes = {
      author: (t, m) => { m.author = 'Different reviewer'; },
      created: (t, m) => { m.created_at = '2030-07-01T00:00:00Z'; },
      impossible: (t, m) => { m.created_at = t.created_at = '2026-02-30T00:00:00Z'; },
      agent: (t, m) => { m.agent = true; },
      typed: (t, m) => { m.request = { to: 'Jo', revision: t.anchor.revision, quote }; },
      edited: (t, m) => { m.edited_by = 'Not the author'; },
      control: t => { t.controls[1].id = t.id; },
      placement: t => { t.anchor.start++; t.location.start++; t.location.end++; t.answer_selection.stale = true; },
      identity: (t, m) => { m.id = t.controls[1].id = 'A'.repeat(52); },
      selection: t => { delete t.answer_selection; },
      stripped: (t, m) => { delete t.answer_selection; delete m.answer; },
      absent: t => { t.messages.length = 0; t.controls.length = 1; },
      displaced: (t, m) => { t.messages[1].answer = m.answer; delete m.answer; },
      extra: (t, m) => { t.messages[1].answer = m.answer; },
      offset: t => { t.answer_selection.start++; t.answer_selection.end++; t.answer_selection.stale = true; },
      stale: t => { t.answer_selection.stale = true; },
    };
    const altered = new Map();
    for (const [name, change] of Object.entries(changes)) {
      const id = await answer(request, ready, altered.size);
      if (name === 'displaced' || name === 'extra') cli('reply', ready.path, id, '--body', 'Still discussing');
      altered.set(id, { name, change });
    }
    const valid = await answer(request, ready, altered.size);
    const ordinary = cli('comment', ready.path, '--quote', quote, '--body', 'Yes').thread.id;
    await intercept(page, snapshot => {
      for (const thread of snapshot.threads) altered.get(thread.id)?.change(thread, thread.messages[0]);
    });
    await join(page, ready);
    for (const [id, { name }] of altered) {
      await expect(card(page, id), name).toContainText(unavailable);
      await expect(card(page, id), name).not.toContainText('No (false)');
    }
    await expect(card(page, ordinary)).not.toContainText(unavailable);
    await activate(page, 'Question · go');
    await expect(row(page)).toContainText('1 current answer');
    await expect(page.locator('#question-status')).toContainText('could not be verified');
    await expect(page.locator('#question-results button')).toHaveAttribute('data-thread-id', valid);
  });

test('a mixed queue inspects current evidence, not a previously verified answer or its explanation alone',
  async ({ page, presentation, request }) => {
    const { cli, present } = presentation;
    const ready = await start(present);
    const id = await answer(request, ready);
    await join(page, ready);
    await queue(page, page.locator('#document strong'), 'First item');
    await queueReply(page, id, 'Private reply');
    await inspect(page);
    const reply = items(page).last();
    const inspection = reply.locator('.thread-inspection');
    cli('reply', ready.path, id, '--body', 'A follow-up');
    await expect(reply.locator('.review-target')).toContainText('Stale');
    await activate(reply, 'Inspect thread');
    await expect(inspection).toContainText('No (false)');
    await intercept(page, snapshot => { snapshot.threads[0].messages[0].author = 'Not Lee'; });
    cli('comment', ready.path, '--quote', 'Context', '--body', 'Refresh');
    await expect(card(page, id)).toContainText(unavailable);
    await expect(inspection).toContainText(unavailable);
    await expect(inspection).not.toContainText('No (false)');
    await expect(inspection).toContainText('A follow-up');
    await expect(inspection).toBeFocused();
    await expect(reply.locator('.review-body')).toHaveText('Private reply');
    await page.unrouteAll({ behavior: 'wait' });
    cli('comment', ready.path, '--quote', 'Context', '--body', 'Restore');
    await expect(inspection).toContainText('No (false)');
    await activate(reply, 'Use current thread');
    await submit(page);
    expect(cli('feedback', ready.review_id).events.at(-1)).toMatchObject({
      comments: [{ body: 'First item' }], replies: [{ thread_id: id, index: 1, body: 'Private reply' }],
    });
  });
