const { expect } = require('@playwright/test');
const { readFileSync, writeFileSync } = require('node:fs');
const { button, change, purge, expand } = require('./discussion');
const { test, queue, queueReply, join, inspect, preview, items, note, coverNote, sealedBytes, submissionID, submit } = require('./present');

const design = `Café: **queue** workers.

~~~doct-question
version: 1
id: goals
kind: rank
prompt: Rank goals
option: fast Fast writes
option: safe Safe writes
option: cheap Cheap writes
~~~

~~~doct-question
version: 1
id: ready
kind: approve
prompt: Ready to deploy?
~~~

~~~doct-question
version: 1
id: retries
kind: parameter
prompt: How many retries?
type: integer
min: 0
max: 10
~~~

~~~doct-question
version: 1
id: tests
kind: checklist
prompt: Which tests passed?
option: replay Replay
~~~

~~~doct-question
version: 1
id: why
kind: clarify
prompt: Why wait?
~~~`.replace('~~~\n', '~~~  \n').replaceAll('\n', '\r\n');

const saved = page => expect(page.locator('#recovery-status')).toHaveText('Saved locally');
const send = page => button(preview(page), 'Send review');
const retry = page => button(preview(page), 'Retry submission');
const editor = page => page.locator('#answer-editor');
const explanation = page => page.locator('#answer-explanation');
const value = page => page.locator('#answer-value');
const closeQuestions = page => page.locator('#close-questions').press('Enter');

async function start(page, id) {
  await button(page, 'Questions').press('Enter');
  await page.locator(`#question-list [data-question-id="${id}"]`).press('Enter');
  await expect(page.locator('#answer-prompt')).toBeFocused();
}

async function accept(page, prompt) {
  await button(editor(page), 'Queue answer').press('Enter');
  await expect(page.locator('#answer-prompt')).toHaveText(prompt);
  await expect(editor(page)).toBeVisible();
  await closeQuestions(page);
}

async function protect(page) {
  await expand(preview(page), 'Local recovery');
  await button(preview(page), 'Protect draft').press('Enter');
  await saved(page);
  return page.locator('#recovery-code').textContent();
}

async function unlock(page, code) {
  await expand(preview(page), 'Local recovery');
  await page.locator('#recovery-input').fill(code);
  await button(preview(page), 'Restore draft').press('Enter');
}

async function reopen(context, ready, code, author) {
  const page = await context.newPage();
  await join(page, ready, author);
  await inspect(page);
  await expect(items(page)).toHaveCount(0);
  await unlock(page, code);
  return page;
}

test('unlock an interrupted ranking edit or cancel back to the same mixed queue position', { tag: '@journey' },
  async ({ page, context, presentation }) => {
    const ready = await presentation.present(design);
    const id = presentation.cli('comment', ready.path, '--quote', 'workers', '--body', 'Concurrency?').thread.id;
    const requests = [];
    context.on('request', request => requests.push(request));
    await join(page, ready);
    await queue(page, page.locator('#document strong'), 'Why a queue?');
    await start(page, 'goals');
    await button(editor(page), 'Move safe up').press('Enter');
    await explanation(page).fill('PRIVATE: no lost claims');
    await accept(page, 'Ready to deploy?');
    await queueReply(page, id, 'One writer');
    await inspect(page);
    await coverNote(page, 'PRIVATE: review ordering');
    const code = await protect(page);
    await items(page).nth(1).locator('.edit-item').press('Enter');
    await button(editor(page), 'Move cheap up').press('Enter');
    const unfinished = 'PRIVATE: fewer writes\nnot ready yet';
    await explanation(page).fill(unfinished);
    await closeQuestions(page);
    await inspect(page);
    await expect(send(page)).toBeDisabled();
    await saved(page);
    const storage = JSON.stringify(await context.storageState({ indexedDB: true }));
    const privateStorage = await page.evaluate(async () => {
      const read = request => new Promise((resolve, reject) => {
        request.onsuccess = () => resolve(request.result);
        request.onerror = () => reject(request.error);
      });
      const db = await read(indexedDB.open('doct-recovery'));
      const [record] = await read(db.transaction('drafts').objectStore('drafts').getAll());
      db.close();
      const bytes = new TextDecoder().decode(record.ciphertext);
      return bytes + JSON.stringify([localStorage, sessionStorage, history.state, location.href]);
    });
    for (const secret of [code, 'PRIVATE', 'One writer', 'Why a queue?']) {
      expect(storage.includes(secret) || privateStorage.includes(secret)).toBe(false);
    }
    await page.close();
    const wrong = await reopen(context, ready, code, 'jo');
    await expect(wrong.locator('#recovery-error')).toContainText(/could not unlock/i);
    await expect(wrong.locator('body')).not.toContainText('PRIVATE');
    await wrong.close();
    const fresh = await reopen(context, ready, (code.startsWith('A') ? 'B' : 'A') + code.slice(1));
    await expect(fresh.locator('#recovery-error')).toContainText(/could not unlock/i);
    await expect(items(fresh)).toHaveCount(0);
    await unlock(fresh, code);
    await expect(send(fresh)).toBeDisabled();
    await expect(note(fresh)).toHaveValue('PRIVATE: review ordering');
    await button(preview(fresh), 'Resume answer').press('Enter');
    await expect(explanation(fresh)).toHaveValue(unfinished);
    await expect(button(editor(fresh), 'Move fast down')).toBeDisabled();
    await expect(button(editor(fresh), 'Move safe up')).toBeDisabled();
    await button(editor(fresh), 'Cancel answer').press('Enter');
    await closeQuestions(fresh);
    await inspect(fresh);
    await saved(fresh);
    expect(requests.some(req => req.method() === 'POST' || req.url().includes(code) ||
      JSON.stringify(req.headers()).includes(code) || req.url().includes('PRIVATE'))).toBe(false);
    expect(presentation.cli('feedback', ready.review_id).events).toEqual([]);
    await submit(fresh);
    expect(presentation.cli('feedback', ready.review_id).events).toMatchObject([{
      note: 'PRIVATE: review ordering', comments: [{ body: 'Why a queue?' }, {
        body: 'PRIVATE: no lost claims', answer: { question_id: 'goals', value: ['safe', 'fast', 'cheap'] },
      }], replies: [{ index: 2, thread_id: id, body: 'One writer' }],
    }]);
  });

test('invalid input survives an interruption, but neither a competing tab nor an aborted checkpoint can send',
  async ({ page, context, presentation }) => {
    const ready = await presentation.present(design);
    const posts = [];
    context.on('request', request => { if (request.method() === 'POST') posts.push(request.url()); });
    await join(page, ready);
    await start(page, 'retries');
    await value(page).fill('0');
    await accept(page, 'Which tests passed?');
    await inspect(page);
    const code = await protect(page);
    const other = await reopen(context, ready, code);
    await items(other).locator('.edit-item').press('Enter');
    await value(other).fill('01e+');
    await explanation(other).fill('   ');
    await closeQuestions(other);
    await inspect(other);
    await saved(other);
    await other.close();
    await send(page).press('Enter');
    await expect(page.locator('#recovery-error')).toContainText(/conflict/i);
    await expect(page.locator('#recovery-status')).toContainText('Unsaved');
    await page.close();

    const working = await reopen(context, ready, code);
    await button(preview(working), 'Resume answer').press('Enter');
    await expect(value(working)).toHaveValue('01e+');
    await expect(explanation(working)).toHaveValue('   ');
    // Abort the actual transaction after IDB accepts the write, before commit.
    await working.evaluate(() => {
      const put = IDBObjectStore.prototype.put;
      IDBObjectStore.prototype.put = function(...args) {
        const request = put.apply(this, args);
        if (this.name === 'drafts') request.addEventListener('success', () => this.transaction.abort());
        return request;
      };
    });
    await value(working).fill('7');
    await explanation(working).fill('Try seven');
    await accept(working, 'Which tests passed?');
    await inspect(working);
    await expect(working.locator('#recovery-status')).toContainText('Unsaved');
    await send(working).press('Enter');
    await expect(working.locator('#recovery-error')).toContainText(/could not save/i);
    await expect(send(working)).toBeEnabled();
    await expect(items(working)).toContainText('Try seven');
    await working.close();
    const recovered = await reopen(context, ready, code);
    await button(preview(recovered), 'Resume answer').press('Enter');
    await expect(value(recovered)).toHaveValue('01e+');
    await button(editor(recovered), 'Cancel answer').press('Enter');
    await closeQuestions(recovered);
    await inspect(recovered);
    expect(posts).toEqual([]);
    await submit(recovered);
    expect(presentation.cli('feedback', ready.review_id).events).toMatchObject([
      { comments: [{ answer: { question_id: 'retries', value: 0 } }] },
    ]);
  });

test('only a checked stale rejection releases an interrupted answer; returning to old bytes does not renew it',
  async ({ page, context, presentation }) => {
    const ready = await presentation.present(design);
    await join(page, ready);
    await start(page, 'why');
    await value(page).fill('PRIVATE: wait for rollback');
    await accept(page, 'Why wait?');
    await inspect(page);
    const code = await protect(page);
    const posts = [];
    context.on('request', req => { if (req.url().endsWith('/api/review')) posts.push(req); });
    await page.route('**/api/review', route => route.abort(), { times: 1 });
    await send(page).press('Enter');
    await expect(retry(page)).toBeEnabled();
    const id = await submissionID(page);
    await page.close();
    writeFileSync(ready.path, design + '\n\nNew paragraph.');
    const fresh = await reopen(context, ready, code);
    await expect(retry(fresh)).toBeEnabled();
    await expect(items(fresh).locator('.edit-item')).toBeHidden();
    expect(await submissionID(fresh)).toBe(id);
    expect(posts).toHaveLength(1);
    const rejected = fresh.waitForResponse('**/api/review');
    await retry(fresh).press('Enter');
    expect(await (await rejected).json()).toMatchObject({ code: 'submission_rejected' });
    expect(posts[1].postDataBuffer()).toEqual(sealedBytes(posts[0], code, id, 'PRIVATE: wait for rollback'));
    await expect(retry(fresh)).toBeHidden();
    await expect(send(fresh)).toBeDisabled();
    await saved(fresh);
    await fresh.close();
    writeFileSync(ready.path, design);
    const restored = await reopen(context, ready, code);
    await expect(items(restored).locator('.review-target')).toContainText('Stale');
    await expect(items(restored)).toContainText('PRIVATE: wait for rollback');
    await expect(send(restored)).toBeDisabled();
    await expect(items(restored).locator('.edit-item')).toBeEnabled();
    expect(presentation.cli('feedback', ready.review_id).events).toEqual([]);
  });

test('reconcile the same sealed review after purge and finish, then rebind only on trusted resume', { tag: '@journey' },
  async ({ page, context, presentation }) => {
    const { present, cli, stop, resume } = presentation;
    const ready = await present(design);
    const { review_id, path: file, revision } = ready;
    const id = cli('comment', file, '--quote', 'workers', '--body', 'One worker?').thread.id;
    await join(page, ready);
    await start(page, 'ready');
    await editor(page).getByRole('radio', { name: 'No' }).check();
    await accept(page, 'How many retries?');
    await queueReply(page, id, 'PRIVATE: two workers');
    await start(page, 'tests');
    await explanation(page).fill('PRIVATE: still testing');
    await accept(page, 'Why wait?');
    await inspect(page);
    const code = await protect(page);
    async function loseReceipt(client, action) {
      const held = Promise.withResolvers();
      await client.route('**/api/review', route => held.resolve(route), { times: 1 });
      await action.press('Enter');
      const route = await held.promise;
      const response = await route.fetch({ maxRedirects: 0 });
      expect(response.ok()).toBe(true);
      const receipt = await response.json();
      await route.abort();
      await expect(retry(client)).toBeEnabled();
      expect(await submissionID(client)).toBe(receipt.submission_id);
      return { receipt, bytes: sealedBytes(route.request(), code, 'PRIVATE', receipt.submission_id, id, 'Ready to deploy?') };
    }
    const first = await loseReceipt(page, send(page));
    await page.close();
    const [event] = cli('feedback', review_id).events;
    expect(event).toMatchObject({ revision, comments: [
      { body: 'Answer to `ready` (approve): `false`', answer: { question_id: 'ready', value: false } },
      { body: 'PRIVATE: still testing', answer: { question_id: 'tests', value: [] } },
    ], replies: [{ index: 1, thread_id: id, body: 'PRIVATE: two workers' }] });
    change({ cli, file }, 'delete', event.comments[1].thread_id, event.comments[1].message_id);
    purge({ cli, file }, event.comments[1].message_id);
    writeFileSync(file, 'The questions have been removed.');
    const peer = await context.newPage();
    await join(peer, ready, 'Lee');
    await button(peer, 'Finish review').press('Enter');
    await submit(peer, true);
    await peer.close();
    const before = readFileSync(`${file}.doct.json`, 'utf8');
    expect(before).not.toContain('still testing');
    const replay = await reopen(context, ready, code);
    await expect(retry(replay)).toBeEnabled();
    await expect(items(replay).last()).toContainText('PRIVATE: still testing');
    await expect(items(replay).first().locator('.edit-item')).toBeHidden();
    const second = await loseReceipt(replay, retry(replay));
    expect(second).toEqual(first);
    await replay.close();
    await stop();
    const resumed = await resume(review_id, new URL(ready.url).host);
    const rebound = await reopen(context, resumed, code);
    await expect(rebound.locator('#saved-instance')).toHaveText(first.receipt.instance);
    const instance = await rebound.locator('#current-instance').textContent();
    expect(instance).not.toBe(first.receipt.instance);
    await expect(retry(rebound)).toBeHidden();
    await expect(items(rebound)).toHaveCount(0);
    await button(preview(rebound), 'Use this session').press('Enter');
    await expect(retry(rebound)).toBeEnabled();
    expect(await submissionID(rebound)).toBe(first.receipt.submission_id);
    const result = rebound.waitForResponse('**/api/review');
    await retry(rebound).press('Enter');
    const response = await result;
    expect(await response.json()).toEqual({ ...first.receipt, instance });
    expect(sealedBytes(response.request(), code, 'PRIVATE', id)).not.toEqual(first.bytes);
    await expect(preview(rebound)).toBeHidden();
    expect(readFileSync(`${file}.doct.json`, 'utf8')).toBe(before);
    expect(cli('feedback', review_id)).toMatchObject({ cursor: 2, finished: true, events: [
      { comments: [{ answer: { value: false }, stale: true }] }, { event: 'review.finished' },
    ] });
    await inspect(rebound);
    await unlock(rebound, code);
    await expect(rebound.locator('#recovery-error')).toContainText(/could not unlock/i);
  });

test('invalid editor, fence, queued choice or pending intent cannot replace a good checkpoint', async ({ page, presentation }) => {
  const ready = await presentation.present(design);
  await join(page, ready);
  const result = await page.evaluate(async () => {
    const { protect, unlock } = await import('/recovery.js');
    const { seal } = await import('/conversation.js');
    const { document_id, instance, revision, presentation, questions } = await (await fetch('/api/document')).json();
    const { review_id, submission_key } = presentation;
    const subject = { review_id, document_id, author: 'Jo' };
    const { id, kind, digest, start, quote } = questions[0];
    const answer = { question_id: id, digest, kind, value: ['safe', 'cheap', 'fast'] };
    const item = { revision, stale: false, body: '', start, quote, answer };
    const snapshot = { instance, submission_key, revision, note: '', noteStale: false,
      items: [item], editing: null, composition: null, pending: null };
    const { signal } = new AbortController();
    const { vault, code } = await protect(subject, snapshot, signal);
    const accepted = [];
    const refuse = async (label, changes) => {
      try {
        await vault.save({ ...snapshot, ...changes });
        accepted.push(label);
      } catch (error) {
        if (!/could not save/i.test(error.message)) throw error;
      }
    };
    await refuse('changed quote', { items: [{ ...item, quote: quote.replace('Fast', 'Quick') }] });
    await refuse('duplicate', { items: [item, item] });
    await refuse('blank body', { items: [{ ...item, body: '\u0085' }] });
    await refuse('invalid edit', { answerEdit: { ...item, answer: { ...answer, value: ['safe', 'fast'] } } });
    await refuse('ordinary edit', { editing: { index: 0, body: '' } });
    await refuse('artifact', { items: [{ ...item, target: { kind: 'artifact', artifact: { kind: 'code', key: id } } }] });
    for (const change of [{ kind: 'multiple' }, { digest: revision }, { value: ['safe', 'safe', 'fast'] },
      { question_id: 'different' }, { value: null }, { value: undefined }, { extra: true }]) {
      await refuse(Object.keys(change)[0], { items: [{ ...item, answer: { ...answer, ...change } }] });
    }

    // Seal each variant for real so envelope length alone can't reject it.
    const pending = async comment => {
      const intent = { ...subject, instance, revision, submission_id: crypto.randomUUID(), comments: [comment] };
      const bytes = await seal(submission_key, new TextEncoder().encode(JSON.stringify(intent)));
      return { intent, after: 0, payload: btoa(String.fromCharCode(...bytes)) };
    };
    const comment = { start, quote, answer };
    for (const body of ['', null, 'Answer to `goals` (rank): `["safe","cheap","fast"]`']) {
      await refuse('body presence', { pending: await pending({ ...comment, body }) });
    }
    await refuse('reordered', { pending: await pending({ ...comment, answer: { ...answer, value: ['cheap', 'safe', 'fast'] } }) });
    await refuse('unfinished', { pending: await pending(comment), answerEdit: item });
    const restored = await unlock(subject, code, signal);
    return { accepted, original: restored.snapshot };
  });
  expect(result.accepted).toEqual([]);
  expect(result.original).toMatchObject({ pending: null, items: [
    { body: '', answer: { value: ['safe', 'cheap', 'fast'] } },
  ] });
});

test('v0.19 and v0.20 draft and pending records retain comments on a fence, replies and blank unfinished edits',
  async ({ page, presentation }) => {
    const ready = await presentation.present(design);
    const id = presentation.cli('comment', ready.path, '--quote', 'workers', '--body', 'Concurrency?').thread.id;
    await join(page, ready);
    // Write the shared old v1 envelope independently of today's recovery codec.
    const legacy = await page.evaluate(async () => {
      const { seal } = await import('/conversation.js');
      const { document_id, instance, revision, presentation, questions, threads } = await (await fetch('/api/document')).json();
      const { review_id, submission_key } = presentation;
      const { start, quote } = questions[1];
      const comment = { start, quote, body: 'Answer to `ready` (approve): `false`' };
      const reply = { thread_id: threads[0].id, guard: threads[0].controls[0].guard, body: 'One writer' };
      const note = 'Check concurrency';
      const state = { instance, submission_key, revision, note, noteStale: false, composition: null,
        items: [comment, reply].map(item => ({ ...item, revision, stale: false })) };
      const author = 'Jo';
      const encode = object => new TextEncoder().encode(JSON.stringify(object));
      const base64 = bytes => btoa(String.fromCharCode(...bytes));
      const url64 = bytes => base64(bytes).replaceAll('+', '-').replaceAll('/', '_').replace(/=+$/, '');
      const db = await new Promise((resolve, reject) => {
        const open = indexedDB.open('doct-recovery', 1);
        open.onupgradeneeded = () => open.result.createObjectStore('drafts');
        open.onerror = () => reject(open.error);
        open.onsuccess = () => resolve(open.result);
      });
      async function store(snapshot) {
        const raw = crypto.getRandomValues(new Uint8Array(32));
        const key = await crypto.subtle.importKey('raw', raw, 'AES-GCM', false, ['encrypt']);
        const id = url64(new Uint8Array(await crypto.subtle.digest('SHA-256', raw)));
        const generation = 1;
        const iv = crypto.getRandomValues(new Uint8Array(12));
        const additionalData = encode(['doct-recovery-v1', location.origin, id, generation, review_id, document_id, author]);
        const ciphertext = await crypto.subtle.encrypt({ name: 'AES-GCM', iv, additionalData }, key, encode(snapshot));
        await new Promise((resolve, reject) => {
          const tx = db.transaction('drafts', 'readwrite');
          tx.oncomplete = resolve;
          tx.onabort = () => reject(tx.error);
          tx.objectStore('drafts').add({ generation, iv, ciphertext }, id);
        });
        return url64(raw);
      }
      const edit = await store({ ...state, editing: { index: 1, body: '' }, pending: null });
      const submission_id = crypto.randomUUID();
      const intent = { review_id, document_id, instance, revision, submission_id, author, note,
        comments: [comment], replies: [{ index: 1, ...reply }] };
      const payload = base64(await seal(submission_key, encode(intent)));
      const retry = await store({ ...state, editing: null, pending: { intent, after: 0, payload } });
      db.close();
      return { edit, retry, submission_id, payload };
    });
    await inspect(page);
    await unlock(page, legacy.edit);
    const field = items(page).last().getByRole('textbox');
    await expect(field).toBeEditable();
    await expect(field).toHaveValue('');
    await expect(send(page)).toBeDisabled();
    await button(items(page).last(), 'Cancel edit').press('Enter');
    await expect(items(page).last()).toContainText('One writer');
    await saved(page);
    await button(preview(page), 'Discard draft').press('Enter');
    await page.locator('#confirm-discard').press('Enter');
    await expect(items(page)).toHaveCount(0);
    await expect(page.locator('#recovery-status')).toHaveText('In memory only');
    await unlock(page, legacy.retry);
    await expect(retry(page)).toBeEnabled();
    expect(await submissionID(page)).toBe(legacy.submission_id);
    const response = page.waitForResponse('**/api/review');
    await retry(page).press('Enter');
    expect((await response).request().postDataBuffer()).toEqual(Buffer.from(legacy.payload, 'base64'));
    await expect(preview(page)).toBeHidden();
    const { events } = presentation.cli('feedback', ready.review_id);
    expect(events).toMatchObject([{ note: 'Check concurrency', submission_id: legacy.submission_id,
      comments: [{ body: 'Answer to `ready` (approve): `false`' }],
      replies: [{ index: 1, thread_id: id, body: 'One writer' }] }]);
    expect(events[0].comments[0]).not.toHaveProperty('answer');
  });
