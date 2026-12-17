// Presentation drafts never use the ordinary draft index. The code supplies
// 256 random bits; only its opaque digest identifies a record in IndexedDB.
const encoder = new TextEncoder();
const saveError = 'Could not save the draft locally. Check Web Crypto and browser storage. Changes may be lost.';
const unlockError = 'Could not unlock the draft. Check the code, reviewer, review, and browser storage at this address.';
const removeError = 'Could not remove the local draft. Check browser storage.';
class Conflict extends Error {
  constructor() {
    super('Local recovery conflict. The saved draft changed or was removed. Keep your unsaved work in this tab.');
  }
}

function fail(signal, error, message) {
  if (signal.aborted) throw new DOMException('Recovery cancelled.', 'AbortError');
  if (error instanceof Conflict) throw error;
  throw new Error(message);
}

const string = value => typeof value === 'string';
const nonblank = value => string(value) && !!value.trim();
const index = value => Number.isSafeInteger(value) && value >= 0;
const revision = value => string(value) && /^sha256:[0-9a-f]{64}$/.test(value);
const only = (value, ...keys) => value && typeof value === 'object' && !Array.isArray(value) &&
  Object.keys(value).every(key => keys.includes(key));

function validTarget(target) {
  const {kind, artifact, image, rect, element} = target;
  if (!only(artifact, 'kind', 'key') || !nonblank(artifact.kind) || !nonblank(artifact.key)) return false;
  if (kind === 'artifact') return only(target, 'kind', 'artifact');
  if (kind !== 'region') return only(target, 'kind', 'artifact', 'element') &&
    ['edge', 'node', 'participant'].includes(kind) && nonblank(element);
  return only(target, 'kind', 'artifact', 'image', 'rect') && artifact.kind === 'image' &&
    only(image, 'path', 'sha256') && nonblank(image.path) && string(image.sha256) && /^[0-9a-f]{64}$/.test(image.sha256) &&
    only(rect, 'x', 'y', 'width', 'height') && index(rect.x) && index(rect.y) && index(rect.width) && index(rect.height) &&
    rect.width > 0 && rect.height > 0 && rect.x + rect.width <= 10000 && rect.y + rect.height <= 10000;
}

function validItem(item, composing) {
  if (!revision(item?.revision) || typeof item.stale !== 'boolean' || !(composing ? string : nonblank)(item.body)) return false;
  if (Object.hasOwn(item, 'thread_id')) return only(item, 'revision', 'stale', 'body', 'thread_id', 'guard') &&
    nonblank(item.thread_id) && nonblank(item.guard);
  return only(item, 'revision', 'stale', 'body', 'start', 'quote', 'target') && index(item.start) &&
    string(item.quote) && !!item.quote && (item.target === undefined || validTarget(item.target));
}

function point(encoded, length) {
  if (!string(encoded) || encoded.length !== Math.ceil(length / 3) * 4) return false;
  const raw = atob(encoded);
  return raw.length === length && raw.charCodeAt(0) === 4 && btoa(raw) === encoded;
}

// The editable preview and the frozen request must describe the same work.
// A later revision or a stale target cannot invalidate an *exact retry*.
function validPending({pending, items, note, instance}, subject) {
  if (!only(pending, 'intent', 'after', 'payload') || !index(pending.after)) return false;
  const {intent, payload} = pending;
  if (!only(intent, 'review_id', 'document_id', 'author', 'instance', 'revision', 'submission_id',
      'finish', 'comments', 'replies', 'note') || intent.review_id !== subject.review_id ||
      intent.document_id !== subject.document_id || intent.author !== subject.author || intent.instance !== instance ||
      !revision(intent.revision) || !string(intent.submission_id) || !/^[\w-]{16,64}$/.test(intent.submission_id)) return false;
  const size = encoder.encode(JSON.stringify(intent)).length;
  if (size > 1048576 || !point(payload, size + 93)) return false;
  if (intent.finish === true) return !items.length && !note && intent.note === undefined &&
    intent.comments === undefined && intent.replies === undefined;
  const {comments, replies = []} = intent;
  if (intent.finish !== undefined && intent.finish !== false || !Array.isArray(comments) || !Array.isArray(replies) ||
      comments.length + replies.length !== items.length || intent.note !== (note || undefined) ||
      (note ? !nonblank(note) : !items.length)) return false;
  let c = 0, r = 0;
  return items.every((item, i) => {
    if (item.revision !== intent.revision) return false;
    if (item.thread_id) {
      const reply = replies[r++];
      return only(reply, 'index', 'thread_id', 'guard', 'body') && reply.index === i && reply.thread_id === item.thread_id &&
        reply.guard === item.guard && reply.body === item.body;
    }
    const comment = comments[c++];
    return only(comment, 'start', 'quote', 'body', 'target') && comment.start === item.start &&
      comment.quote === item.quote && comment.body === item.body && JSON.stringify(comment.target) === JSON.stringify(item.target);
  });
}

// Validate before saving too: never advance past a usable checkpoint with a
// partial snapshot. Live placement, permissions and binding are checked by the UI.
function check(snapshot, subject) {
  const {instance, submission_key, items, composition, editing, pending, note, noteStale} = snapshot;
  if (!only(snapshot, 'instance', 'submission_key', 'revision', 'items', 'composition', 'editing', 'note', 'noteStale', 'pending') ||
      !nonblank(instance) || !point(submission_key, 65) || !revision(snapshot.revision) || !string(note) ||
      typeof noteStale !== 'boolean' || !Array.isArray(items) || items.length > 100 || !items.every(item => validItem(item, false)) ||
      (composition !== null && !validItem(composition, true)) ||
      (editing !== null && !(only(editing, 'index', 'body') && index(editing.index) && editing.index < items.length && string(editing.body))) ||
      (pending !== null && (composition || editing || !validPending(snapshot, subject)))) throw new Error('Invalid checkpoint');
}

function database(signal, create) {
  return new Promise((resolve, reject) => {
    signal.throwIfAborted();
    const request = indexedDB.open('doct-recovery', 1);
    let cancelled = false;
    const cancel = () => {
      cancelled = true;
      signal.removeEventListener('abort', cancel);
      reject(new Error('Local storage unavailable'));
    };
    signal.addEventListener('abort', cancel, {once: true});
    request.onerror = request.onblocked = cancel;
    request.onupgradeneeded = () => {
      if (cancelled || !create) request.transaction.abort();
      else request.result.createObjectStore('drafts');
    };
    request.onsuccess = () => {
      signal.removeEventListener('abort', cancel);
      const db = request.result;
      if (cancelled) return db.close();
      db.onversionchange = () => db.close();
      resolve(db);
    };
  });
}

function validRecord(record) {
  return only(record, 'generation', 'iv', 'ciphertext') && index(record.generation) && record.generation > 0 &&
    record.iv instanceof Uint8Array && record.iv.length === 12 && record.ciphertext instanceof ArrayBuffer &&
    record.ciphertext.byteLength > 16;
}

function equalBytes(a, b) {
  if (a.byteLength !== b.byteLength) return false;
  for (let i = 0; i < a.length; i++) if (a[i] !== b[i]) return false;
  return true;
}

// Compare the authenticated record, not just a generation number that could
// have survived corruption. No await between the read and the write/delete.
function transact(db, id, signal, previous, next) {
  const writing = next !== undefined;
  return new Promise((resolve, reject) => {
    signal.throwIfAborted();
    const tx = db.transaction('drafts', writing ? 'readwrite' : 'readonly', {durability: 'strict'});
    const store = tx.objectStore('drafts');
    let result, conflict = false;
    const cancel = () => {
      // Commit can precede delivery of the completion event.
      try { tx.abort(); } catch (error) { if (error.name !== 'InvalidStateError') throw error; }
    };
    tx.onabort = tx.oncomplete = event => {
      signal.removeEventListener('abort', cancel);
      if (signal.aborted || event.type === 'abort') reject(conflict ? new Conflict() : tx.error);
      else resolve(result);
    };
    if (previous === null) store.add(next, id);
    else {
      const read = store.get(id);
      read.onsuccess = () => {
        if (signal.aborted) return;
        result = read.result;
        if (!writing) return;
        if (!validRecord(result) || previous.generation !== result.generation || !equalBytes(previous.iv, result.iv) ||
            !equalBytes(new Uint8Array(previous.ciphertext), new Uint8Array(result.ciphertext))) {
          conflict = true;
          return tx.abort();
        }
        try {
          if (next === null) store.delete(id);
          else store.put(next, id);
        } catch (error) {
          reject(error);
          cancel();
        }
      };
    }
    signal.addEventListener('abort', cancel, {once: true});
  });
}

function base64url(bytes) {
  return btoa(String.fromCharCode(...bytes)).replaceAll('+', '-').replaceAll('/', '_').replace(/=+$/, '');
}

async function open({review_id, document_id, author}, raw, parent, initial) {
  const subject = {review_id, document_id, author};
  if (!nonblank(review_id) || !nonblank(document_id) || !nonblank(author) || encoder.encode(author).length > 4096) {
    throw new Error('Invalid reviewer or review');
  }
  if (initial !== undefined) check(initial, subject);
  const text = JSON.stringify(initial);
  const id = base64url(new Uint8Array(await crypto.subtle.digest('SHA-256', raw)));
  const key = await crypto.subtle.importKey('raw', raw, 'AES-GCM', false, ['encrypt', 'decrypt']);
  const controller = new AbortController();
  const signal = AbortSignal.any([parent, controller.signal]);
  const db = await database(signal, text !== undefined);
  if (signal.aborted) db.close();
  signal.addEventListener('abort', () => db.close(), {once: true});
  let previous = null, tail = Promise.resolve();

  function params({generation, iv}) {
    const additionalData = encoder.encode(JSON.stringify(['doct-recovery-v1', location.origin, id, generation, review_id, document_id, author]));
    return {name: 'AES-GCM', iv, additionalData};
  }

  // Serialize this handle's saves only. Other tabs race in the transaction.
  function change(data) {
    async function commit() {
      signal.throwIfAborted();
      let next = null;
      if (data !== null) {
        const generation = (previous?.generation ?? 0) + 1;
        if (!Number.isSafeInteger(generation)) throw new Conflict();
        const iv = crypto.getRandomValues(new Uint8Array(12));
        const ciphertext = await crypto.subtle.encrypt(params({generation, iv}), key, encoder.encode(data));
        next = {generation, iv, ciphertext};
      }
      await transact(db, id, signal, previous, next);
      signal.throwIfAborted();
      previous = next;
      if (!next) controller.abort();
    }
    tail = tail.then(commit, commit);
    return tail;
  }

  const vault = {
    async save(snapshot) {
      try {
        signal.throwIfAborted();
        check(snapshot, subject);
        await change(JSON.stringify(snapshot));
      } catch (error) { fail(signal, error, saveError); }
    },
    async discard() {
      try { await change(null); } catch (error) { fail(signal, error, removeError); }
    },
    close() { controller.abort(); }
  };
  try {
    if (text !== undefined) {
      await change(text);
      return {vault};
    }
    previous = await transact(db, id, signal);
    if (!validRecord(previous)) throw new Error('Invalid local draft');
    const data = await crypto.subtle.decrypt(params(previous), key, previous.ciphertext);
    signal.throwIfAborted();
    const snapshot = JSON.parse(new TextDecoder('utf-8', {fatal: true}).decode(data));
    check(snapshot, subject);
    return {snapshot, vault};
  } catch (error) {
    controller.abort();
    throw error;
  }
}

export async function protect(subject, snapshot, signal) {
  try {
    const raw = crypto.getRandomValues(new Uint8Array(32));
    const {vault} = await open(subject, raw, signal, snapshot);
    return {code: base64url(raw), vault};
  } catch (error) { fail(signal, error, saveError); }
}

export async function unlock(subject, code, signal) {
  try {
    const encoded = code.trim();
    if (!/^[\w-]{43}$/.test(encoded)) throw new Error('Invalid code');
    const raw = Uint8Array.from(atob(encoded.replaceAll('-', '+').replaceAll('_', '/')), c => c.charCodeAt(0));
    if (base64url(raw) !== encoded) throw new Error('Invalid code');
    return await open(subject, raw, signal);
  } catch (error) { fail(signal, error, unlockError); }
}
