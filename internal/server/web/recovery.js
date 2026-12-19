import {nonblank} from './conversation.js';

// Presentation drafts never use the ordinary draft index. The code supplies
// 256 random bits; only its opaque digest identifies a record in IndexedDB.
const encoder = new TextEncoder();
const saveError = 'Could not save the draft locally. Check Web Crypto and browser storage. Changes may be lost.';
const unlockError = 'Could not unlock the draft. Check the code, reviewer, review, and browser storage at this address.';
const removeError = 'Could not remove the local draft. Check browser storage.';
const passSaveError = 'Could not save the pass. It is kept only in this page. Check Web Crypto and browser storage.';
const passUnlockError = 'Could not restore a pass with this code for this reviewer and review at this address.';
const passRemoveError = 'Could not remove the saved pass. Check browser storage.';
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

// Each kind of record has its own database, store and authenticated label.
// A code for one kind looks up a digest that the other kind never stores.
const drafts = {database: 'doct-recovery', store: 'drafts', label: 'doct-recovery-v1'};
const passes = {database: 'doct-passes', store: 'passes', label: 'doct-pass-v1'};

function database(space, signal, create) {
  return new Promise((resolve, reject) => {
    signal.throwIfAborted();
    const request = indexedDB.open(space.database, 1);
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
      else request.result.createObjectStore(space.store);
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
function transact(db, space, id, signal, previous, next) {
  const writing = next !== undefined;
  return new Promise((resolve, reject) => {
    signal.throwIfAborted();
    const tx = db.transaction(space.store, writing ? 'readwrite' : 'readonly', {durability: 'strict'});
    const store = tx.objectStore(space.store);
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

function draftKind({review_id, document_id, author}) {
  const subject = {review_id, document_id, author};
  if (!nonblank(review_id) || !nonblank(document_id) || !nonblank(author) || encoder.encode(author).length > 4096) {
    throw new Error('Invalid reviewer or review');
  }
  return {
    space: drafts, bind: [review_id, document_id, author], check: snapshot => check(snapshot, subject),
    saveError, removeError, invalid: 'Invalid local draft'
  };
}

// A saved comparison pass binds the exact reviewer, review and presentation
// (if any). It holds the inspected Markdown, revision, heading offsets and
// record fingerprints, never images, messages, guards, keys or drafts.
const maxPassBytes = 64 << 20;
const maxPassRecords = 100000;
const fingerprint = value => string(value) && /^[0-9a-f]{64}$/.test(value);
const sorted = list => Array.isArray(list) && list.length <= maxPassRecords &&
  list.every((value, i) => fingerprint(value) && (i === 0 || list[i - 1] < value));

// Validate the offsets, not Markdown syntax. The limits and marker-free
// exception match revision.HeadingIndex. Each heading occupies distinct
// physical lines, with at most one UTF-8 label span per line.
function validHeadings(bytes, headings) {
  if (headings === undefined) return true; // Older encrypted passes had no outline.
  if (!bytes.includes(35) && !bytes.includes(61) && !bytes.includes(45)) {
    return Array.isArray(headings) && !headings.length;
  }
  if (bytes.length > (256 << 10)) return headings === null;
  let lines = 0;
  for (let i = 0; i < bytes.length; i++) {
    if (!i || bytes[i - 1] === 10 || (bytes[i - 1] === 13 && bytes[i] !== 10)) {
      if (++lines > 4096) return headings === null;
    }
  }
  if (!Array.isArray(headings) || headings.length > lines) return false;
  const boundary = i => (bytes[i] & 0xc0) !== 0x80;
  let next = 0;
  for (const heading of headings) {
    if (!only(heading, 'start', 'level', 'label')) return false;
    const {start, level, label} = heading;
    if (!index(start) || start < next || start >= bytes.length ||
        (start && bytes[start - 1] !== 10 && !(bytes[start - 1] === 13 && bytes[start] !== 10)) ||
        !index(level) || level < 1 || level > 6 || !Array.isArray(label) || label.length > lines) return false;
    next = start;
    for (const span of label) {
      if (!Array.isArray(span) || span.length !== 2 || next >= bytes.length) return false;
      const [a, b] = span;
      let end = next;
      while (end < bytes.length && bytes[end] !== 10 && bytes[end] !== 13) end++;
      if (!index(a) || !index(b) || a < next || b < a || b > end || !boundary(a) || !boundary(b)) return false;
      next = end + (bytes[end] === 13 && bytes[end + 1] === 10 ? 2 : 1);
    }
    if (!label.length) next++;
  }
  return true;
}

function checkPass(record, {review_id, document_id, author}) {
  if (!only(record, 'reviewer', 'document_id', 'review_id', 'origin', 'saved_at', 'revision', 'markdown', 'headings', 'ids', 'states') ||
      record.reviewer !== author || record.document_id !== document_id || record.review_id !== review_id ||
      record.origin !== location.origin || !string(record.saved_at) || !Number.isFinite(Date.parse(record.saved_at)) ||
      !revision(record.revision) || !string(record.markdown) || record.markdown.length > maxPassBytes ||
      !sorted(record.ids) || !sorted(record.states) || record.ids.length !== record.states.length) {
    throw new Error('Invalid pass');
  }
  const bytes = encoder.encode(record.markdown);
  if (bytes.length > maxPassBytes || !validHeadings(bytes, record.headings)) throw new Error('Invalid pass');
}

function passKind({review_id, document_id, author}) {
  const subject = {review_id, document_id, author};
  if (!string(review_id) || !nonblank(document_id) || !nonblank(author) || encoder.encode(author).length > 4096) {
    throw new Error('Invalid reviewer or review');
  }
  return {
    space: passes, bind: [review_id, document_id, author], check: record => checkPass(record, subject),
    saveError: passSaveError, removeError: passRemoveError, invalid: 'Invalid saved pass'
  };
}

async function open(kind, raw, parent, initial) {
  const {space, bind, check} = kind;
  if (initial !== undefined) check(initial);
  const text = JSON.stringify(initial);
  const id = base64url(new Uint8Array(await crypto.subtle.digest('SHA-256', raw)));
  const key = await crypto.subtle.importKey('raw', raw, 'AES-GCM', false, ['encrypt', 'decrypt']);
  const controller = new AbortController();
  const signal = AbortSignal.any([parent, controller.signal]);
  const db = await database(space, signal, text !== undefined);
  if (signal.aborted) db.close();
  signal.addEventListener('abort', () => db.close(), {once: true});
  let previous = null, tail = Promise.resolve();

  function params({generation, iv}) {
    const additionalData = encoder.encode(JSON.stringify([space.label, location.origin, id, generation, ...bind]));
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
      await transact(db, space, id, signal, previous, next);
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
        check(snapshot);
        await change(JSON.stringify(snapshot));
      } catch (error) { fail(signal, error, kind.saveError); }
    },
    async discard() {
      try { await change(null); } catch (error) { fail(signal, error, kind.removeError); }
    },
    close() { controller.abort(); }
  };
  try {
    if (text !== undefined) {
      await change(text);
      return {vault};
    }
    previous = await transact(db, space, id, signal);
    if (!validRecord(previous)) throw new Error(kind.invalid);
    const data = await crypto.subtle.decrypt(params(previous), key, previous.ciphertext);
    signal.throwIfAborted();
    const snapshot = JSON.parse(new TextDecoder('utf-8', {fatal: true}).decode(data));
    check(snapshot);
    return {snapshot, vault};
  } catch (error) {
    controller.abort();
    throw error;
  }
}

function decodeCode(code) {
  const encoded = code.trim();
  if (!/^[\w-]{43}$/.test(encoded)) throw new Error('Invalid code');
  const raw = Uint8Array.from(atob(encoded.replaceAll('-', '+').replaceAll('_', '/')), c => c.charCodeAt(0));
  if (base64url(raw) !== encoded) throw new Error('Invalid code');
  return raw;
}

async function seal(kind, snapshot, signal) {
  const raw = crypto.getRandomValues(new Uint8Array(32));
  const {vault} = await open(kind, raw, signal, snapshot);
  return {code: base64url(raw), vault};
}

export async function protect(subject, snapshot, signal) {
  try { return await seal(draftKind(subject), snapshot, signal); } catch (error) { fail(signal, error, saveError); }
}

export async function unlock(subject, code, signal) {
  try { return await open(draftKind(subject), decodeCode(code), signal); } catch (error) { fail(signal, error, unlockError); }
}

export async function protectPass(subject, record, signal) {
  try { return await seal(passKind(subject), record, signal); } catch (error) { fail(signal, error, passSaveError); }
}

export async function unlockPass(subject, code, signal) {
  try { return await open(passKind(subject), decodeCode(code), signal); } catch (error) { fail(signal, error, passUnlockError); }
}
