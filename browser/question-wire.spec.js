const { expect } = require('@playwright/test');
const { test, inspect, items, join, preview, queue, submit } = require('./present');
const { button, card } = require('./discussion');

const question = (id, kind, ...fields) => ['~~~doct-question', 'version: 1', `id: ${id}`, `kind: ${kind}`,
  'prompt: Proceed?', ...fields, '~~~'].join('\n');
const source = ['**Context**', question('go', 'approve'), question('count', 'parameter', 'type: integer',
  'min: -2', 'max: 2', 'recommend: 1'), question('note', 'clarify'),
  question('order', 'rank', 'option: a First', 'option: b Last')].join('\n\n');
const activate = (root, name) => button(root, name).press('Enter');
const unavailable = 'Could not verify the original answer.';

async function start(presentation, request) {
  const ready = await presentation.present(source);
  const { url, document_id, review_id, revision } = ready;
  const response = await request.get(`${url}/api/document`, { headers: { 'Doct-Questions': '1' } });
  const { instance, questions } = await response.json();
  let index = 0;
  async function answer(id, value) {
    const { start, quote, digest, kind } = questions.find(q => q.id === id);
    const result = await request.post(`${url}/api/review`, { data: {
      document_id, review_id, revision, instance, author: 'Lee', submission_id: `wire-answer-evidence-${index++}`,
      comments: [{ start, quote, body: 'Discuss this', answer: { question_id: id, kind, digest, value } }],
    } });
    expect(result.status()).toBe(200);
    return (await result.json()).thread_ids[0];
  }
  return { ready, answer };
}

async function intercept(page, change) {
  await page.route('**/api/document', async route => {
    const response = await route.fetch();
    const snapshot = await response.json();
    await route.fulfill({ response, body: change(JSON.stringify(snapshot), snapshot) });
  });
}

test.afterEach(async ({ page }) => {
  await page.unrouteAll({ behavior: 'wait' });
});

test('only unambiguous answers count, even beside escaped keys, array values and JSON-looking text',
  async ({ page, presentation, request }) => {
    const { ready, answer } = await start(presentation, request);
    const changes = new Map();
    for (const [id, value, before, after] of [
      ['go', false, '"value":false', '"value":false,"value":true'],
      ['go', false, '"value":false', '"v\\u0061lue" : true, "value" : false'],
      ['go', false, '"answer":', '"answ\\u0065r":null,"answer":'],
      ['go', false, '"stale":false', '"stale":true,"stale":false'],
      ['order', ['a', 'b'], '"value":', '"value":["b","a"],"value":'],
      ['count', 1, '"value":1', '"value":1.0'],
      ['count', 1, '"value":1', '"value":1E+0'],
      ['count', 1, '"value":1', '"value":1.00000000000000001'],
      ['count', 0, '"value":0', '"value":-0'],
      ['note', 'text', '"value":"text"', '"value":"\\ud800"'],
      ['note', 'text', '"value":"text"', '"value":"bad byte"'],
    ]) changes.set(await answer(id, value), { before, after });
    const valid = await answer('go', false);
    const rank = await answer('order', ['b', 'a']);
    const text = await answer('note', '� {"value":1.0,"value":true} \\ ["a"]');
    const ordinary = presentation.cli('comment', ready.path, '--quote', 'Context', '--body', 'Ordinary').thread.id;
    await intercept(page, (body, snapshot) => {
      for (const thread of snapshot.threads) {
        const wire = JSON.stringify(thread);
        const change = changes.get(thread.id);
        if (change) body = body.replace(wire, wire.replace(change.before, change.after));
        if (thread.id === rank) {
          const { kind, digest, question_id } = thread.messages[0].answer;
          body = body.replace(JSON.stringify(thread.messages[0].answer), `{
            "v\\u0061lue" : [ "b", "\\u0061" ], "digest": "${digest}", "question_id": "${question_id}", "kind": "${kind}"
          }`);
        }
      }
      const bytes = Buffer.from(body);
      bytes[bytes.indexOf('bad byte')] = 0xff;
      return bytes;
    });
    await join(page, ready);
    for (const [id, { after }] of changes) await expect(card(page, id), after).toContainText(unavailable);
    await expect(card(page, ordinary)).toContainText('Ordinary');
    await expect(card(page, ordinary)).not.toContainText(unavailable);
    await expect(card(page, rank).locator('.answer-result')).toContainText('1. Last (b)', { useInnerText: true });
    await expect(card(page, text).locator('.answer-result')).toContainText('�');
    await activate(page, 'Question · Proceed? (go)');
    await expect(page.locator('#question-list [data-question-id="go"]')).toContainText('1 current answer');
    await expect(page.locator('#question-results button')).toHaveAttribute('data-thread-id', valid);
  });

// The decoded value stays the same, but the wire evidence contradicts it.
function contradict(body, value) {
  return value === null ? body : body.replace(`"value":${value}`, `"value":${!value},"value":${value}`);
}

// Drive conditional reads without a discussion edit.
async function pausePolling(page) {
  await page.addInitScript(() => Object.defineProperty(navigator, 'locks', { value: undefined }));
  const now = Date.now();
  await page.clock.install({ time: now });
  await page.clock.pauseAt(now + 10000);
}

async function conditionalRead(page, ready) {
  const next = page.waitForResponse(`${ready.url}/api/document`);
  await page.clock.fastForward(5000);
  const response = await next;
  expect(response.request().headers()['doct-article']).toBeTruthy();
  const snapshot = await response.json();
  expect(snapshot).not.toHaveProperty('html');
  return snapshot;
}

for (const action of ['Assign', 'Unassign']) {
  test(`${action} expires when a conditional read withdraws the inspected decision without changing the guard`,
    async ({ page, presentation, request }) => {
      const { ready, answer } = await start(presentation, request);
      const id = await answer('go', false);
      const other = await answer('go', true);
      const assign = action === 'Assign';
      const { cli } = presentation;
      if (!assign) cli('assign', ready.path, id, '--to', 'Kai');
      const original = cli('thread', ready.path, id).thread;
      await pausePolling(page);
      let ambiguous = null;
      await intercept(page, body => contradict(body, ambiguous));
      await join(page, ready);
      const note = card(page, id);
      const form = page.locator('#collaborate');
      const context = form.locator('#collaboration-context');
      const reviewer = form.getByLabel('Reviewer');
      const submit = button(form, action);
      const posts = [];
      page.on('request', req => { if (req.url().endsWith('/api/threads')) posts.push(req.postDataJSON()); });
      await activate(note, action);
      await context.getByText('Thread details').press('Enter');
      await expect(context).toContainText(original.messages[0].answer.digest, { useInnerText: true });
      if (assign) await reviewer.fill('Kai');
      else await submit.focus();

      // Only a change to this discussion's evidence expires the confirmation.
      ambiguous = true;
      await conditionalRead(page, ready);
      await expect(card(page, other)).toContainText(unavailable);
      await expect(context).toContainText('Current answer: No', { useInnerText: true });
      await expect(submit).toBeEnabled();
      ambiguous = false;
      const snapshot = await conditionalRead(page, ready);
      expect(snapshot.revision).toBe(ready.revision);
      expect(snapshot.threads.find(t => t.id === id).controls[0].guard).toBe(original.controls[0].guard);
      await expect(note).toContainText(unavailable);
      await expect(context).toBeEmpty();
      await expect(submit).toBeDisabled();
      await expect(form.locator('#collaboration-error')).toContainText(/changed/i);
      if (assign) {
        await expect(reviewer).toHaveValue('Kai');
        await reviewer.press('Enter');
      } else await expect(button(form, 'Cancel')).toBeFocused();

      ambiguous = null;
      await conditionalRead(page, ready);
      await expect(note.locator('.answer-result')).toContainText('Current answer: No');
      await expect(context).toBeEmpty();
      await expect(submit).toBeDisabled();
      expect(posts).toEqual([]);
      expect(cli('thread', ready.path, id).thread).toEqual(original);
      await activate(form, 'Cancel');
      await activate(note, action);
      await expect(context).toContainText('Current answer: No', { useInnerText: true });
      if (assign) await reviewer.fill('Kai');
      await submit.press('Enter');
      await expect(form).toBeHidden();
      expect(posts).toMatchObject([{ op: action.toLowerCase(), id, guard: original.controls[0].guard }]);
      expect(cli('thread', ready.path, id).thread.assignee).toBe(assign ? 'Kai' : undefined);
    });
}

for (const [change, initial, refreshed] of [
  ['retire an approval', null, true],
  ['restore an approval', true, null],
  ['switch which answer is verified', false, true],
  ['keep unchanged answers in place', null, null],
]) {
  test(`conditional reads ${change} without changing decoded data`, async ({ page, presentation, request }) => {
    const { ready, answer } = await start(presentation, request);
    const yes = await answer('go', true);
    const no = await answer('go', false);
    await pausePolling(page);
    let ambiguous = initial;
    await intercept(page, body => contradict(body, ambiguous));
    await join(page, ready);
    const article = await page.locator('#document strong').elementHandle();
    await activate(card(page, no), 'Reply');
    await page.locator('#message').fill('Unfinished reply');
    await activate(page, 'Question · Proceed? (go)');
    const row = page.locator('#question-list [data-question-id="go"]');
    await row.focus();

    async function check() {
      await expect(row).toContainText(ambiguous === null ? '2 current answers' : '1 current answer');
      for (const [id, value, label] of [[yes, true, /\bYes\b/], [no, false, /\bNo\b/]]) {
        const result = page.locator(`#question-results [data-thread-id="${id}"]`);
        if (ambiguous === value) {
          await expect(result).toHaveCount(0);
          await expect(card(page, id)).toContainText(unavailable);
          await expect(card(page, id).locator('.answer-result')).toHaveCount(0);
        } else {
          await expect(result).toBeVisible();
          await expect(result).toContainText(label, { useInnerText: true });
          await expect(card(page, id).locator('.answer-result')).toContainText(label, { useInnerText: true });
          await expect(card(page, id)).not.toContainText(unavailable);
        }
      }
      await expect(row).toBeFocused();
    }

    async function poll() {
      await conditionalRead(page, ready);
      await check();
    }

    await check();
    const original = await card(page, yes).elementHandle();
    ambiguous = refreshed;
    await poll();
    const current = await card(page, yes).elementHandle();
    await poll();
    expect(await current.evaluate(el => el.isConnected)).toBe(true);
    if (initial === refreshed) expect(await original.evaluate(el => el.isConnected)).toBe(true);
    else {
      // Change evidence again with the conditional response already cached.
      ambiguous = initial;
      await poll();
    }
    expect(await article.evaluate(el => el.isConnected)).toBe(true);
    await activate(page, 'Close questions');
    await expect(page.locator('#message')).toHaveValue('Unfinished reply');
  });
}

test('conditional reads retire and restore original evidence without changing the discussion',
  async ({ page, presentation, request }) => {
    const { ready, answer } = await start(presentation, request);
    const id = await answer('go', false);
    await join(page, ready);
    await activate(page, 'Question · Proceed? (go)');
    const results = page.locator('#question-results');
    await expect(results).toContainText(/\bNo\b/, { useInnerText: true });
    await intercept(page, (body, snapshot) => snapshot.html ? body :
      body.replace('"value":false', '"value":false,"value":true'));
    presentation.cli('reply', ready.path, id, '--body', 'More detail');
    await expect(card(page, id)).toContainText('More detail');
    await expect(card(page, id)).toContainText(unavailable);
    await expect(results).toBeEmpty();
    await page.unrouteAll({ behavior: 'wait' });
    presentation.cli('reply', ready.path, id, '--body', 'Restored');
    await expect(results).toContainText(/\bNo\b/, { useInnerText: true });
  });

async function mix(page) {
  await queue(page, page.locator('#document strong'), 'Keep this comment');
  await activate(page, 'Question · Proceed? (go)');
  await expect(page.locator('#answer-prompt')).toBeFocused();
  await page.getByRole('radio', { name: 'No' }).press('Space');
  await page.locator('#answer-explanation').fill('Keep this reason');
  await activate(page, 'Queue answer');
  await expect(page.locator('#answer-value')).toBeEditable();
  await expect(page.locator('#answer-value')).toHaveValue('');
  await activate(page, 'Close questions');
  await inspect(page);
  await expect(items(page)).toHaveCount(2);
  await expect(button(preview(page), 'Send review')).toBeEnabled();
}

test('a contradictory choice in the preflight probe keeps the mixed review private until a clean probe',
  async ({ page, presentation, request }) => {
    const { ready, answer } = await start(presentation, request);
    await answer('go', false);
    await join(page, ready);
    await mix(page);
    const posts = [];
    page.on('request', request => { if (request.url().endsWith('/api/review')) posts.push(request.url()); });
    await intercept(page, body => body.replace('"value":false', '"value":false,"value":true'));
    await activate(preview(page), 'Send review');
    await expect(page.locator('#review-error')).toContainText('answer evidence');
    await expect(items(page).last()).toContainText('Keep this reason');
    expect(posts).toEqual([]);
    await page.unrouteAll({ behavior: 'wait' });
    await submit(page);
    expect(presentation.cli('feedback', ready.review_id).events.at(-1).comments).toMatchObject([
      { body: 'Keep this comment' }, { body: 'Keep this reason', answer: { value: false } },
    ]);
  });

test('an uncertain answer keeps the same sealed retry even when a later probe has ambiguous evidence',
  async ({ page, presentation }) => {
    const ready = await presentation.present(source);
    await join(page, ready);
    await mix(page);
    let sealed;
    await page.route('**/api/review', async route => {
      sealed = route.request().postDataBuffer();
      const committed = await route.fetch();
      expect(committed.status()).toBe(200);
      await route.abort();
    }, { times: 1 });
    await activate(preview(page), 'Send review');
    const retry = button(preview(page), 'Retry submission');
    await expect(retry).toBeEnabled();
    await intercept(page, body => body.replace('"questions":', '"questions":null,"questions":'));
    const receipt = page.waitForResponse('**/api/review');
    await retry.press('Enter');
    expect((await receipt).request().postDataBuffer()).toEqual(sealed);
    await expect(preview(page)).toBeHidden();
    expect(presentation.cli('feedback', ready.review_id).events).toHaveLength(1);
  });

for (const [name, alter] of [
  ['duplicate inventory', body => body.replace('"questions":', '"qu\\u0065stions":[],"questions":')],
  ['fractional recommendation', body => body.replace('"recommend":1', '"recommend":1.0')],
  ['duplicate option label', body => body.replace('"label":"First"', '"label":"Last","label":"First"')],
]) {
  test(`a ${name} stops new typed sends but leaves passage work available`, async ({ page, presentation }) => {
    const ready = await presentation.present(source);
    await join(page, ready);
    await mix(page);
    await intercept(page, alter);
    await activate(preview(page), 'Send review');
    await expect(items(page).last().locator('.stale')).toBeVisible();
    await activate(items(page).last(), 'Remove');
    await submit(page);
    expect(presentation.cli('feedback', ready.review_id).events[0].comments).toMatchObject([{ body: 'Keep this comment' }]);
    await page.reload();
    await expect(page.locator('#connection')).toHaveText('Live');
    await expect(page.locator('#document')).toContainText('id: go');
    await activate(page, 'Questions');
    await expect(page.locator('#question-status')).toContainText('could not be verified');
    await expect(page.locator('#question-list button')).toHaveCount(0);
  });
}
