const { expect } = require('@playwright/test');
const { createHash } = require('node:crypto');
const { writeFileSync } = require('node:fs');
const { openLive } = require('./open');
const { test, inspect, items, join, queue, queueReply, submit } = require('./present');
const { button, card, change, message, useTool } = require('./discussion');

const quote = '~~~doct-question\nversion: 1\nid: go\nkind: approve\nprompt: Proceed?\n~~~';
const source = `${quote}\n\n**Context**`;
const digest = 'sha256:' + createHash('sha256').update(quote).digest('hex');
const unavailable = 'Could not verify the original answer.';
const row = page => page.locator('#question-list [data-question-id="go"]');
const activate = (root, name) => button(root, name).press('Enter');

async function start(present, { file, markdown = source } = {}) {
  const ready = await present(markdown, { file });
  const { instance, questions: [question] } = await (await fetch(`${ready.url}/api/document`)).json();
  return { ...ready, instance, question };
}

async function answer(request, ready, index = 0, value = false) {
  const { url, document_id, review_id, revision, instance } = ready;
  const { start, quote, id: question_id, kind, digest } = ready.question;
  const response = await request.post(`${url}/api/review`, { data: {
    document_id, review_id, revision, instance, author: 'Lee', submission_id: `browser-answer-evidence-${index}`,
    comments: [{ start, quote, body: `Reason ${index}`, answer: { question_id, kind, digest, value } }],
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

test('conflicting answers keep their own discussion, source and generated message behind readable labels',
  async ({ page, presentation, request }) => {
    const { cli, present } = presentation;
    const ready = await start(present);
    const no = await answer(request, ready);
    const { messages: [first] } = cli('thread', ready.path, no).thread;
    await join(page, ready, 'Lee');
    await activate(page, 'Question · Proceed?');
    await page.getByRole('radio', { name: 'Yes' }).press('Space');
    await activate(page, 'Queue answer');
    await activate(page, 'Close questions');
    await inspect(page);
    const item = items(page);
    const raw = /sha256:|UTF-8 bytes|~~~doct-question|Answer to `go`/;
    await expect(item).toContainText('Proceed? Answer: Yes · Approval', { useInnerText: true });
    await expect(item).not.toContainText(raw, { useInnerText: true });
    await item.locator('summary').press('Enter');
    await expect(item).toContainText(digest, { useInnerText: true });
    await expect(item).toContainText('Answer to `go` (approve): `true`', { useInnerText: true });
    const { thread_ids: [yes] } = await submit(page);
    const { messages: [second] } = cli('thread', ready.path, yes).thread;
    const entry = message(page, second.id);
    await expect(entry).toContainText('Current answer: Yes · Approval', { useInnerText: true });
    await expect(card(page, yes)).not.toContainText(raw, { useInnerText: true });
    await expect(entry.locator('.message-body')).toBeHidden();
    await entry.getByText('Original message', { exact: true }).press('Enter');
    await expect(entry.locator('.message-body')).toContainText('Answer to go (approve): true');
    await activate(page, 'Question · Proceed?');
    const results = page.locator('#question-results');
    const links = results.locator('button');
    await expect(links).toHaveText([/Proceed\?.*answer: No.*Lee.*open.*Line 1/s, /Proceed\?.*answer: Yes.*Lee.*open.*Line 1/s]);
    for (const secret of [first.id, second.id, no, yes, raw]) {
      await expect(results).not.toContainText(secret, { useInnerText: true });
    }
    const details = results.locator('details').first();
    await details.locator('summary').press('Enter');
    for (const value of [first.id, no, digest, ready.revision, `UTF-8 bytes 0–${Buffer.byteLength(quote)}`]) {
      await expect(details).toContainText(value, { useInnerText: true });
    }
    await links.first().press('Enter');
    await expect(message(page, first.id)).toBeFocused();
    cli('reattach', ready.path, no, '--quote', 'Context');
    const decision = message(page, first.id).locator('.answer-result');
    await expect(decision).toContainText('Discussion moved · Line 8', { useInnerText: true });
    await expect(decision).toContainText('Stale answer: No', { useInnerText: true });
    await expect(decision).not.toContainText(raw, { useInnerText: true });
    await decision.locator('summary').press('Enter');
    await expect(decision).toContainText(first.id, { useInnerText: true });
    await expect(decision).toContainText(ready.revision, { useInnerText: true });
    writeFileSync(ready.path, 'No matching source.');
    await expect(decision).toContainText('Not placed', { useInnerText: true });
    await expect(decision).toContainText('Stale answer: No', { useInnerText: true });
    change({ cli, file: ready.path }, 'delete', no, first.id);
    await expect(decision).toHaveCount(0);
    await expect(card(page, no)).not.toContainText(digest);
  });

test('a clarification saying Yes stays distinct from approval after the same prompt and ID are reused',
  async ({ page, presentation, request }) => {
    const ready = await start(presentation.present, { markdown: source.replace('kind: approve', 'kind: clarify') });
    const text = await answer(request, ready, 0, 'Yes');
    writeFileSync(ready.path, source);
    await join(page, ready, 'Lee');
    await activate(page, 'Question · Proceed?');
    await page.getByRole('radio', { name: 'Yes' }).press('Space');
    await page.locator('#answer-explanation').fill('Reason 0');
    await activate(page, 'Queue answer');
    await activate(page, 'Close questions');
    await inspect(page);
    const { thread_ids: [approval] } = await submit(page);
    const visible = { useInnerText: true };
    await expect(card(page, approval)).toContainText('Current answer: Yes', visible);
    writeFileSync(ready.path, `${source}\n\nNew context.`);
    await expect(card(page, approval)).toContainText('Stale answer: Yes', visible);

    await activate(page, 'Question · Proceed?');
    for (const [id, kind] of [[text, 'Clarification'], [approval, 'Approval']]) {
      const decision = `Proceed? Stale answer: Yes · ${kind}`;
      await expect(page.locator(`#question-results [data-thread-id="${id}"]`)).toContainText(decision, visible);
      await expect(card(page, id).locator('.answer-result')).toContainText(decision, visible);
    }
  });

test('a long question keeps keyboard focus visible when earlier and focused answers are withdrawn',
  async ({ page, presentation, request }) => {
    const { cli, present } = presentation;
    const ids = Array.from({ length: 12 }, (_, i) => `policy-${i}`);
    const rank = ['~~~doct-question', 'version: 1', 'id: go', 'kind: rank', 'prompt: Rank policies',
      ...ids.map(id => `option: ${id} Recovery policy for interrupted reviews`), '~~~'].join('\n');
    const ready = await start(present, { markdown: rank });
    const withdraw = thread => {
      const opener = cli('thread', ready.path, thread).thread.messages[0];
      change({ cli, file: ready.path }, 'delete', thread, opener.id);
    };
    const link = id => page.locator(`#question-results [data-thread-id="${id}"]`);
    const details = id => page.locator(`#question-results [data-thread-id="${id}"] + details`);
    const tab = () => page.keyboard.press('Tab');
    await page.setViewportSize({ width: 320, height: 480 });
    await join(page, ready);
    await activate(page, 'Question · Rank policies');
    const explanation = page.locator('#answer-explanation');
    const draft = 'My private ranking';
    await explanation.fill(draft);
    await page.keyboard.press('Shift+ArrowLeft');
    const first = await answer(request, ready, 0, ids);
    await expect(link(first)).toBeVisible();
    await expect(explanation).toBeFocused();
    expect(await explanation.evaluate(el => [el.selectionStart, el.selectionEnd])).toEqual([draft.length - 1, draft.length]);
    await tab(); // Cancel
    await tab(); // Queue
    await tab();
    await expect(link(first)).toBeFocused();
    await tab();
    await page.keyboard.press('Enter');
    await expect(details(first)).toContainText(first, { useInnerText: true });

    const second = await answer(request, ready, 1, ids);
    const last = await answer(request, ready, 2, ids);
    await expect(link(last)).toBeVisible();
    await tab();
    await expect(link(second)).toBeFocused();
    await tab();
    const summary = details(second).locator('summary');
    await expect(summary).toBeFocused();
    await page.keyboard.press('Enter');
    await expect(summary).toBeInViewport();
    withdraw(first);
    await expect(link(first)).toHaveCount(0);
    await expect(summary).toBeFocused();
    await expect(details(second)).toContainText(second, { useInnerText: true });
    await expect(summary).toBeInViewport({ ratio: 0.95 });
    await page.keyboard.press('Shift+Tab');
    await expect(link(second)).toBeFocused();
    await expect(link(second)).toBeInViewport();
    await tab();
    await expect(summary).toBeFocused();
    withdraw(second);
    await expect(details(second)).toHaveCount(0);
    const title = page.getByRole('heading', { name: 'Questions', exact: true });
    await expect(title).toBeFocused();
    await expect(title).toBeInViewport({ ratio: 0.95 });
    await tab();
    await expect(button(page, 'Close questions')).toBeFocused();
    await page.keyboard.press('Escape');
    await inspect(page);
    await activate(page, 'Resume answer');
    await expect(explanation).toHaveValue(draft);
    await expect(page.locator('#question-results button')).toHaveAttribute('data-thread-id', last);
  });

test('incoming answers keep a focused question row visible without pulling the reviewer back to a draft',
  async ({ page, presentation, request }) => {
    const ready = await start(presentation.present);
    await page.setViewportSize({ width: 320, height: 480 });
    await join(page, ready);
    await activate(page, 'Question · Proceed?');
    const explanation = page.locator('#answer-explanation');
    await explanation.fill('Private reasoning');
    const dialog = page.locator('#question-dialog');
    await dialog.hover();
    await page.mouse.wheel(0, -1000);
    await expect.poll(() => dialog.evaluate(el => el.scrollTop)).toBe(0);
    await expect(explanation).not.toBeInViewport();
    await answer(request, ready);
    await expect(row(page)).toContainText('1 current answer');
    await expect(explanation).toBeFocused();
    await expect(explanation).not.toBeInViewport();
    await page.keyboard.press('Tab'); // Cancel
    await page.keyboard.press('Tab'); // Queue
    await page.keyboard.press('Tab'); // Discussion
    await page.keyboard.press('Tab'); // Answer details
    await page.keyboard.press('Tab');
    await expect(row(page)).toBeFocused();
    await expect(row(page)).toBeInViewport();
    await answer(request, ready, 1);
    await expect(row(page)).toContainText('2 current answers');
    await expect(row(page)).toBeFocused();
    await expect(row(page)).toBeInViewport({ ratio: 0.95 });
  });

test('a tab without answer support must reload after an upgrade at the same address',
  async ({ page, session, presentation, request }) => {
    const url = await session.open(source);
    await session.stop();
    const connection = page.locator('#connection');
    await expect(connection).toHaveText('Reconnecting');

    const ready = await start(presentation.present, { file: session.file });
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
    await expect(entry.locator('.answer-result')).toContainText('answer: No');
    await expect(entry.locator('.answer-result')).toContainText('Stale');
  });

test('a missing choice on refresh does not turn an edited rejection into ordinary feedback or silence',
  async ({ page, presentation, request }) => {
    const { cli, present } = presentation;
    const ready = await start(present);
    const id = await answer(request, ready);
    const opener = cli('thread', ready.path, id).thread.messages[0].id;
    await join(page, ready);
    await page.locator('#round > summary').press('Enter');
    await activate(page, 'Mark reviewed');
    await expect(page.locator('#round-baseline')).toContainText('available');
    await activate(page, 'Question · Proceed?');
    await expect(page.locator('#question-results')).toContainText('Current answer: No');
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
    await expect(message(page, opener).locator('.answer-result')).toContainText('Current answer: No');
    await activate(page, 'Question · Proceed?');
    await expect(row(page)).toContainText('1 current answer');
    change({ cli, file: ready.path }, 'delete', id, opener);
    await expect(row(page)).toContainText('Unanswered');
    await expect(card(page, id)).not.toContainText(unavailable);
    await expect(card(page, id)).toContainText('Please explain');
  });

async function expectMatchVisible(element, text) {
  await expect.poll(() => element.evaluate((content, text) => {
    const range = document.createRange();
    const start = content.firstChild.data.indexOf(text);
    range.setStart(content.firstChild, start);
    range.setEnd(content.firstChild, start + text.length);
    const hit = range.getBoundingClientRect();
    const box = content.getBoundingClientRect();
    const header = document.querySelector('.rail-heading').getBoundingClientRect();
    const rail = document.querySelector('#threads').getBoundingClientRect();
    const dock = document.querySelector('#pane-nav');
    const bottom = dock.getClientRects().length ? dock.getBoundingClientRect().top : innerHeight;
    return Math.max(Math.max(0, header.bottom, box.top) - hit.top, hit.bottom - Math.min(bottom, rail.bottom, box.bottom));
  }, text)).toBeLessThanOrEqual(0);
}

test('a quoted search hit reveals the matching option after the question leaves the document',
  async ({ page, presentation, request }) => {
    const { cli, present } = presentation;
    const markdown = ['~~~doct-question', 'version: 1', 'id: route', 'kind: single', 'prompt: Which route?',
      ...Array.from({ length: 20 }, (_, i) => `option: path-${i} Route ${i}`), 'option: bypass Detour', '~~~'].join('\n');
    const ready = await start(present, { markdown });
    const id = await answer(request, ready, 0, 'path-0');
    writeFileSync(ready.path, 'New context.');
    await page.setViewportSize({ width: 360, height: 480 });
    await join(page, ready);
    const note = card(page, id);
    const evidence = note.locator(':scope > details > blockquote');
    await expect(note).toContainText('Stale answer: Route 0');
    await useTool(page, 'Search');
    await page.locator('#filter-author').fill('Lee');
    const result = page.locator('#results button');
    await result.press('Enter');
    await expect(evidence).toBeHidden();
    const opener = await useTool(page, 'Search');
    await page.locator('#query').fill('detour');
    await expect(result).toHaveAttribute('data-thread-id', id);
    await result.focus();
    await page.keyboard.press('Escape');
    await expect(opener).toBeFocused();
    await expect(evidence).toBeHidden();
    await activate(note, 'Collapse thread');
    await page.keyboard.press(']');
    await expect(note).toBeFocused();
    await expect(evidence).toBeVisible();
    await expect(note.locator('details[open]')).toHaveCount(1);
    // The quote has its own scrollport; opening it at the fence still hides the match.
    await expectMatchVisible(evidence, 'Detour');
    cli('reattach', ready.path, id, '--quote', 'New context');
    await expect(note.getByText('Original quote', { exact: true })).toBeVisible();
    await expect(evidence).toBeHidden();
    await page.keyboard.press(']');
    await expectMatchVisible(evidence, 'Detour');
  });

test('activating a generated message hit reveals only that message and follows its current lifetime',
  async ({ page, presentation }) => {
    const { cli, present } = presentation;
    const ready = await start(present, { markdown: source.replace('kind: approve', 'kind: clarify') });
    await join(page, ready);
    await activate(page, 'Question · Proceed?');
    await page.locator('#answer-value').fill('More context. '.repeat(170) + 'Conclusion');
    await activate(page, 'Queue answer');
    await activate(page, 'Close questions');
    await inspect(page);
    const { thread_ids: [id] } = await submit(page);
    const { messages: [opener] } = cli('thread', ready.path, id).thread;
    const note = card(page, id);
    const entry = message(note, opener.id);
    const body = entry.locator('.message-body');
    await expect(body).toBeHidden();
    await activate(page, 'Search');
    await page.locator('#query').fill('Answer to');
    const result = page.locator('#results button');
    await expect(result).toHaveAttribute('data-message-id', opener.id);
    await result.focus();
    cli('reply', ready.path, id, '--body', 'Please clarify');
    await expect(note).toContainText('Please clarify');
    await expect(result).toBeFocused();
    await expect(body).toBeHidden();
    await page.locator('#query').fill('Please clarify');
    await result.press('Enter');
    await expect(note.getByText('Please clarify', { exact: true })).toBeVisible();
    await expect(body).toBeHidden();
    await activate(page, 'Search');
    await page.locator('#query').fill('Answer to');
    await result.press('Enter');
    await expect(entry).toBeFocused();
    await expect(body).toContainText('Answer to go');
    await expectMatchVisible(body.locator('p'), 'Answer to');
    await expect(note.locator('details[open]')).toHaveCount(1);
    await activate(page, 'Search');
    await page.locator('#query').fill('Conclusion');
    await result.press('Enter');
    await expectMatchVisible(body.locator('code').last(), 'Conclusion');
    await activate(page, 'Search');
    change({ cli, file: ready.path }, 'edit', id, opener.id, 'My explanation');
    await expect(result).toHaveCount(0);
    await expect(body).toHaveText('My explanation');
    await page.locator('#query').fill('My explanation');
    await expect(result).toHaveAttribute('data-message-id', opener.id);
    change({ cli, file: ready.path }, 'delete', id, opener.id);
    await expect(result).toHaveCount(0);
    await expect(note).not.toContainText('My explanation');
    await expect(note).not.toContainText('Answer to go');
  });

test('reveal the exact generated message search hit above the compact pane dock', async ({ page, presentation }) => {
  const { cli, present } = presentation;
  const ready = await start(present, { markdown: source.replace('kind: approve', 'kind: clarify') });
  const terms = Array.from({ length: 132 }, (_, i) => `Point${String(i).padStart(3, '0')}`);
  // This line is inside the viewport after centering the answer, but behind the dock.
  const query = terms[110];
  await join(page, ready);
  await activate(page, 'Question · Proceed?');
  await page.locator('#answer-value').fill(terms.join(' '));
  await activate(page, 'Queue answer');
  await activate(page, 'Close questions');
  await inspect(page);
  const { thread_ids: [id] } = await submit(page);
  const { messages: [opener] } = cli('thread', ready.path, id).thread;
  await page.setViewportSize({ width: 320, height: 480 });
  // Wait for the media query to move Search before using it from Tools.
  await expect(page.locator('#review-tools:has(#search) > summary')).toBeVisible();

  const entry = message(card(page, id), opener.id);
  const body = entry.locator('.message-body');
  await expect(body).toBeHidden();
  await useTool(page, 'Search');
  await page.locator('#query').fill(query);
  const result = page.locator('#results button');
  await expect(result).toHaveAttribute('data-message-id', opener.id);
  await result.press('Enter');
  await expect(entry).toBeFocused();
  await expectMatchVisible(body.locator('code').last(), query);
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
    await expect(entry.locator('.answer-result')).toContainText('answer: No');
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
      await expect(card(page, id), name).not.toContainText('answer: No');
    }
    await expect(card(page, ordinary)).not.toContainText(unavailable);
    await activate(page, 'Question · Proceed?');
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
    await expect(inspection).toContainText('Current answer: No');
    await intercept(page, snapshot => { snapshot.threads[0].messages[0].author = 'Not Lee'; });
    cli('comment', ready.path, '--quote', 'Context', '--body', 'Refresh');
    await expect(card(page, id)).toContainText(unavailable);
    await expect(inspection).toContainText(unavailable);
    await expect(inspection).not.toContainText('answer: No');
    await expect(reply).not.toContainText('answer: No');
    await expect(inspection).toContainText('A follow-up');
    await expect(inspection).toBeFocused();
    await expect(reply.locator('.review-body')).toHaveText('Private reply');
    await page.unrouteAll({ behavior: 'wait' });
    cli('comment', ready.path, '--quote', 'Context', '--body', 'Restore');
    await expect(inspection).toContainText('Current answer: No');
    await activate(reply, 'Use current thread');
    await submit(page);
    expect(cli('feedback', ready.review_id).events.at(-1)).toMatchObject({
      comments: [{ body: 'First item' }], replies: [{ thread_id: id, index: 1, body: 'Private reply' }],
    });
  });
