const { expect } = require('@playwright/test');
const { openLive } = require('./open');
const { test: live } = require('./present');

// Exercise storage in the real browser origin, without putting a recovery
// code in Playwright's arguments, assertions, or test output.
const test = live.extend({
  draft: async ({ page, presentation }, use) => {
    const { url, review_id, document_id, revision } = await presentation.present('One worker.');
    await openLive(page, url);
    const { instance, submission_key } = await page.evaluate(async () => {
      const view = await (await fetch('/api/document')).json();
      return { instance: view.instance, submission_key: view.presentation.submission_key };
    });
    await use({
      subject: { review_id, document_id, author: 'Jo' },
      snapshot: { instance, submission_key, revision, note: 'Original', noteStale: false, pending: null,
        items: [{ revision, stale: false, start: 4, quote: 'worker', body: 'Who?' }],
        editing: { index: 0, body: 'Who coordinates?' }, composition: null },
    });
  },
});

test('only one editor can advance a checkpoint; a loser cannot clear it or revive it after removal',
  { tag: '@journey' }, async ({ page, draft }) => {
    const result = await page.evaluate(async ({ subject, snapshot }) => {
      const { protect, unlock } = await import('/recovery.js');
      const { signal } = new AbortController();
      const { code, vault } = await protect(subject, snapshot, signal);
      const other = await protect(subject, { ...snapshot, note: 'Independent' }, signal);
      const restore = () => unlock(subject, code, signal);
      const editors = [vault, (await restore()).vault];
      const notes = ['Left', 'Right'];
      const writes = await Promise.allSettled(editors.map((editor, i) => editor.save({ ...snapshot, note: notes[i] })));
      const winner = writes.findIndex(write => write.status === 'fulfilled');
      const loser = 1 - winner;
      const stale = await restore();
      const discard = await editors[loser].discard().then(() => '', error => error.message);
      await editors[winner].discard();
      const revive = await stale.vault.save(snapshot).then(() => '', error => error.message);
      return {
        conflict: writes[loser].reason?.message, discard, revive, savedWinner: stale.snapshot.note === notes[winner],
        gone: await restore().then(() => false, () => true),
        other: (await unlock(subject, other.code, signal)).snapshot.note,
      };
    }, draft);
    const conflict = expect.stringMatching(/conflict/i);
    expect(result).toEqual({ conflict, discard: conflict, revive: conflict, savedWinner: true, gone: true, other: 'Independent' });
  });

test('bind ciphertext to the exact reviewer, presentation, document, draft and generation', async ({ page, draft }) => {
  const result = await page.evaluate(async ({ subject, snapshot }) => {
    const { protect, unlock } = await import('/recovery.js');
    const { signal } = new AbortController();
    const { code, vault } = await protect(subject, snapshot, signal);
    const denied = (scope, key = code) => unlock(scope, key, signal).then(() => '', error => error.message);
    const failures = [
      await denied({ ...subject, author: 'jo' }), await denied({ ...subject, author: 'Jo ' }),
      await denied({ ...subject, review_id: subject.review_id + 'x' }),
      await denied({ ...subject, document_id: subject.document_id + 'x' }),
      await denied(subject, (code.startsWith('A') ? 'B' : 'A') + code.slice(1)),
    ];
    const read = request => new Promise((resolve, reject) => {
      request.onsuccess = () => resolve(request.result);
      request.onerror = () => reject(request.error);
    });
    const db = await read(indexedDB.open('doct-recovery'));
    const store = () => db.transaction('drafts').objectStore('drafts');
    const [id] = await read(store().getAllKeys());
    const first = await read(store().get(id));
    const pending = vault.save(snapshot);
    snapshot.editing.body = 'A later keystroke';
    await pending;
    const current = await read(store().get(id));
    const fresh = first.iv.some((byte, i) => byte !== current.iv[i]);
    await protect(subject, snapshot, signal);
    const otherID = (await read(store().getAllKeys())).find(key => key !== id);
    const other = await read(store().get(otherID));
    const replace = record => read(db.transaction('drafts', 'readwrite').objectStore('drafts').put(record, id));
    for (const record of [other, { ...first, generation: current.generation }]) {
      await replace(record);
      failures.push(await denied(subject));
    }
    const damaged = structuredClone(current);
    new Uint8Array(damaged.ciphertext)[0] ^= 1;
    await replace(damaged);
    failures.push(await denied(subject));
    // A live editor must also notice damage, even with the same counter and IV.
    const save = await vault.save(snapshot).then(() => '', error => error.message);
    const discard = await vault.discard().then(() => '', error => error.message);
    const preserved = await read(store().get(id));
    await replace(current);
    db.close();
    const restored = await unlock(subject, code, signal);
    return { fresh, oneError: new Set(failures).size === 1, failure: failures[0], save, discard,
      unmodified: new Uint8Array(preserved.ciphertext)[0] === new Uint8Array(damaged.ciphertext)[0],
      edit: restored.snapshot.editing.body };
  }, draft);
  expect(result).toEqual({ fresh: true, oneError: true, failure: expect.stringMatching(/could not unlock/i),
    save: expect.stringMatching(/conflict/i), discard: expect.stringMatching(/conflict/i),
    unmodified: true, edit: 'Who coordinates?' });
});

test('a recovery code does not unlock protected work for a different account with the same name', async ({ page, draft }) => {
  const result = await page.evaluate(async ({ subject, snapshot }) => {
    const { protect, unlock } = await import('/recovery.js');
    const { signal } = new AbortController();
    const account = { ...subject, reviewer_id: 'original-principal' };
    const { code, vault } = await protect(account, snapshot, signal);
    vault.close();
    const denied = async scope => unlock(scope, code, signal).then(
      ({ vault }) => { vault.close(); return false; }, () => true);
    const restored = await unlock(account, code, signal);
    restored.vault.close();
    return [await denied({ ...account, reviewer_id: 'replacement-principal' }), await denied(subject),
      restored.snapshot.editing.body];
  }, draft);
  expect(result).toEqual([true, true, 'Who coordinates?']);
});

test('aborted writes and late callbacks leave the last complete checkpoint recoverable', async ({ page, draft }) => {
  const result = await page.evaluate(async ({ subject, snapshot }) => {
    const { protect, unlock } = await import('/recovery.js');
    const controller = new AbortController();
    const { code, vault } = await protect(subject, snapshot, controller.signal);
    const later = { ...snapshot, note: 'Changed' };
    const invalid = await vault.save({ ...later, editing: { index: 1, body: '' } }).then(() => '', error => error.message);
    // Interrupt real requests just after IndexedDB accepts each change, but
    // before its transaction commits. Request success is not durability.
    async function interrupt(method, run, stop) {
      const original = IDBObjectStore.prototype[method];
      IDBObjectStore.prototype[method] = function(...args) {
        const request = original.apply(this, args);
        request.addEventListener('success', () => stop(this.transaction));
        return request;
      };
      try {
        return await run().then(() => '', error => error.name === 'AbortError' ? error.name : error.message);
      } finally {
        IDBObjectStore.prototype[method] = original;
      }
    }
    const write = await interrupt('put', () => vault.save(later), tx => tx.abort());
    const remove = await interrupt('delete', () => vault.discard(), () => controller.abort());
    const { signal } = new AbortController();
    const restored = await unlock(subject, code, signal);
    const queued = restored.vault.save(later);
    restored.vault.close();
    const cancelled = await queued.then(() => '', error => error.name);
    return { invalid, write, remove, cancelled, note: (await unlock(subject, code, signal)).snapshot.note };
  }, draft);
  const unsaved = expect.stringMatching(/could not save/i);
  expect(result).toEqual({ invalid: unsaved, write: unsaved, remove: 'AbortError', cancelled: 'AbortError', note: 'Original' });
});
