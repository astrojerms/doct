import {targetLabel} from './artifacts.js';

const prefix = 'doct.draft.v1:';
const encoder = new TextEncoder();

// Keep independent editors (even two replies to the same thread) independent
// in storage too. The key names a piece of work, not a target or an account.
export function createDrafts({shared, restoreSelection, restoreTarget, restore, getView, getDraft, canComment, synced, authorChanged, detachedCleared, refresh, preserveMargin}) {
  const list = document.querySelector('#drafts');
  const note = document.querySelector('#draft-note');
  const author = document.querySelector('#author');
  const message = document.querySelector('#message');
  // A tab-only edit and a newer durable edit may have the same starting
  // checkpoint. Keep the former by object identity, never over the latter.
  const memory = new Set();
  // Workspace projects each author's detached checkpoints by identity, not
  // by target or text. A protected login has just one owner until reset.
  const detached = new Map();
  const owner = () => shared ? null : author.value;
  const copies = () => detached.get(owner());
  // A protected workspace can revisit a review in this login, but must
  // never read or write durable drafts, including drafts from open mode.
  const volatile = shared && document.documentElement.hasAttribute('data-workspace');
  const rows = new Map();
  let active, unavailable = false, name = author.value;

  function scope(view, id = view.document_id) {
    return JSON.stringify([location.origin, location.pathname, view.path, view.instance, id, name]);
  }

  function status() {
    const warnings = [];
    if (unavailable) warnings.push('Browser storage unavailable. Changes may not survive leaving this tab. Copy your draft before leaving.');
    if (active?.record.uncertain && !active.sending) warnings.push('Your post may have succeeded. Check the review before posting again.');
    if (active?.changed) warnings.push('This draft changed in another tab. Check the review before posting.');
    note.textContent = warnings.join(' ');
    note.hidden = !warnings.length;
  }

  function storageError(error) {
    if (!(error instanceof DOMException)) throw error;
    unavailable = true;
    status();
  }

  function read(key) {
    if (typeof key !== 'string') return memory.has(key) ? key.raw : null;
    try {
      return localStorage.getItem(key);
    } catch (error) {
      storageError(error);
      return null;
    }
  }

  function checkpoint(key, raw) {
    if (typeof key !== 'string') return key;
    const work = copies();
    if (work) for (const copy of work.keys()) {
      if (!memory.has(copy) && copy.key === key && copy.saved === raw) return copy;
    }
    return {key, saved: raw, raw};
  }

  function retire({key, saved}) {
    if (!key || localStorage.getItem(key) !== saved) return false;
    localStorage.removeItem(key);
    return true;
  }

  // Finish synchronously: reloading can cancel a queued Web Lock request.
  // Every edit publishes a fresh key and retires only its exact predecessor.
  // Even simultaneous edits (or a return to identical text) can't clobber
  // one another, and a failed edit never becomes proof of ownership.
  function publish(copy, raw) {
    const key = prefix + crypto.randomUUID();
    try {
      localStorage.setItem(key, raw);
    } catch (error) {
      // A smaller replacement can still fit at quota. Reclaim space only
      // from the exact checkpoint we're replacing, never for a larger edit.
      if (error.name !== 'QuotaExceededError' || !copy.key ||
          key.length + raw.length > copy.key.length + copy.saved.length || !retire(copy)) throw error;
      localStorage.setItem(key, raw);
      return key;
    }
    retire(copy);
    return key;
  }

  function forget(reviewer, copy) {
    const work = detached.get(reviewer);
    if (!work?.delete(copy) || work.size) return;
    detached.delete(reviewer);
    if (reviewer === owner()) detachedCleared();
  }

  function change(copy, raw, receiptOnly = false) {
    // Receipt bookkeeping rewrites storage but isn't a new edit. Keep the
    // projection until a confirmed finish, deliberate discard or user edit.
    if (!receiptOnly && detached.size) forget(owner(), copy);
    copy.raw = raw;
    if (volatile) {
      if (raw === null) memory.delete(copy);
      else memory.add(copy);
      return;
    }
    try {
      if (raw === null) retire(copy);
      else {
        copy.key = publish(copy, raw);
        copy.saved = raw;
      }
      memory.delete(copy);
    } catch (error) {
      memory.add(copy);
      storageError(error);
    }
  }

  function save(receiptOnly = false) {
    if (!active) return;
    const {record, copy} = active;
    if (!message.value) {
      active.copy = null;
      if (copy) change(copy, null);
      return;
    }
    record.body = message.value;
    change(active.copy ??= {}, JSON.stringify(record), receiptOnly);
  }

  function begin({op, revision, id, start, quote, target}, restored) {
    if (shared && !volatile) return;
    if (restored) {
      active = {copy: restored.copy, record: restored.record, restored: true};
    } else if (op === 'comment' || op === 'reply') {
      active ??= {};
      active.restored = false;
      active.record = {scope: scope(getView()), op, revision, uncertain: active.record?.uncertain || false};
      if (op === 'comment') {
        Object.assign(active.record, {start, end: start + encoder.encode(quote).length, quote});
        // A checkpoint missing its typed evidence must never be restored
        // as a passage, even when its exact bytes are selectable as text.
        if (target) Object.assign(active.record, {op: 'artifact', target});
      } else active.record.id = id;
      save();
    }
    reconcile();
  }

  function input() {
    if (!active) return;
    // Only subsequent typing in a live, newly composed comment can use a
    // just-initialized review. Never promote a cached draft on refresh.
    const view = getView();
    const draft = getDraft();
    if (!active.restored && draft.op === 'comment' && view.document_id && draft.expected_document_id === view.document_id &&
        draft.revision === view.revision && active.record.scope === scope(view, '')) active.record.scope = scope(view);
    save();
  }

  // The cache is data, not a request. Reconstruct intent only from known
  // fields, verifying byte offsets via the very same mapping as a selection.
  function inspect(raw) {
    let record;
    try {
      record = JSON.parse(raw);
    } catch (error) {
      if (error instanceof SyntaxError) return;
      throw error;
    }
    const view = getView();
    if (record?.scope !== scope(view)) return;
    const {op, revision, body, uncertain, id, start, end, quote, target} = record;
    if ((op === 'artifact') !== Object.hasOwn(record, 'target')) return;
    if (typeof body !== 'string' || !body || typeof uncertain !== 'boolean' ||
        typeof revision !== 'string' || !/^sha256:[0-9a-f]{64}$/.test(revision)) return;
    let stale = revision !== view.revision ? 'Document changed.' : '';
    let range, label;
    const action = {op, revision, instance: view.instance, expected_document_id: view.document_id};
    if (op === 'comment' || op === 'artifact') {
      if (view.presentation) return;
      if (!Number.isSafeInteger(start) || start < 0 || !Number.isSafeInteger(end) || typeof quote !== 'string' ||
          !quote || end - start !== encoder.encode(quote).length) return;
      Object.assign(action, {op: 'comment', start, quote});
      if (op === 'artifact') {
        label = `Artifact comment at byte ${start}`;
        if (!stale) {
          action.target = restoreTarget(target, start, end, quote);
          if (action.target) label = targetLabel(action.target);
          else stale = 'Target unavailable or changed.';
        }
      } else {
        label = `Comment at byte ${start}`;
        if (!stale) {
          const selection = restoreSelection(start, end, quote);
          if (!selection) return;
          range = selection.range;
          if (!range) stale = 'Selection unavailable in this view.';
        }
      }
    } else if (op === 'reply') {
      if (view.presentation && !view.presentation.finished) return;
      if (!view.document_id || typeof id !== 'string' || !id) return;
      const thread = view.threads.find(t => t.id === id);
      if (!thread) stale = 'Thread unavailable.';
      else if (thread.status !== 'open') stale = 'Thread resolved.';
      action.id = id;
      label = `Reply to ${id}`;
    } else return;
    return {record, action, range, label, stale};
  }

  async function resume(key, raw, button) {
    button.disabled = true;
    await refresh();
    if (!button.isConnected) return;
    button.disabled = false;
    if (!getDraft() && synced() && canComment() && name === author.value && read(key) === raw) {
      const item = inspect(raw);
      if (item && !item.stale) {
        return restore(item.action, {copy: checkpoint(key, raw), record: item.record, range: item.range});
      }
    }
    update();
  }

  function row(key, raw, {label, stale, record}) {
    const item = document.createElement('div');
    const summary = document.createElement('p');
    const preview = record.body.length > 100 ? record.body.slice(0, 100) + '…' : record.body;
    summary.textContent = `${label}: ${preview}`;
    if (record.uncertain) summary.append(' Your post may have succeeded. Check the review before posting again.');
    item.append(summary);
    if (stale) {
      summary.append(` ${stale} Copy the text to a new draft.`);
      const details = document.createElement('details');
      const title = document.createElement('summary');
      title.textContent = 'View text';
      const field = document.createElement('textarea');
      field.rows = 3;
      field.readOnly = true;
      field.autocomplete = 'off';
      field.setAttribute('aria-label', 'Draft text');
      field.value = record.body;
      details.append(title, field);
      item.append(details);
    } else {
      const button = document.createElement('button');
      button.textContent = 'Restore draft';
      button.onclick = () => resume(key, raw, button);
      item.append(button);
    }
    const discard = document.createElement('button');
    discard.textContent = 'Discard draft';
    discard.className = 'danger';
    discard.onclick = () => {
      change(checkpoint(key, raw), null);
      reconcile();
      (list.querySelector('button, summary') || document.querySelector('#document')).focus();
    };
    item.append(discard);
    return item;
  }

  function hideList() {
    rows.clear();
    list.hidden = true;
    list.replaceChildren();
  }

  // Background changes keep the reader in place. Starting, finishing and
  // discarding work position their own destination after the list settles.
  function update() {
    if (!shared || volatile) preserveMargin(reconcile);
  }

  function reconcile() {
    if (name !== author.value) {
      name = author.value;
      if (active) {
        active = null;
        authorChanged();
      }
    }
    status();
    if (!getView() || getDraft() || !synced() || !canComment() || !name.trim()) return hideList();
    const keys = new Set();
    try {
      if (!shared) for (const key of Object.keys(localStorage)) if (key.startsWith(prefix)) keys.add(key);
    } catch (error) {
      storageError(error);
    }
    for (const copy of memory) {
      if (copy.key && read(copy.key) === copy.saved) keys.delete(copy.key);
      if (copy.raw !== null) keys.add(copy);
    }
    // Leave unrelated rows in place. A refresh or typing in another tab
    // must not steal focus or close the text someone is trying to copy.
    for (const [key, previous] of rows) {
      if (keys.has(key)) continue;
      previous.node.remove();
      rows.delete(key);
    }
    for (const key of keys) {
      const raw = read(key);
      const item = raw && inspect(raw);
      const previous = rows.get(key);
      if (!item) {
        previous?.node.remove();
        rows.delete(key);
        continue;
      }
      if (raw === previous?.raw && item.stale === previous.stale) continue;
      if (list.hidden) {
        const heading = document.createElement('h3');
        heading.textContent = 'Saved drafts';
        list.append(heading);
        list.hidden = false;
      }
      const node = row(key, raw, item);
      if (previous) previous.node.replaceWith(node);
      else list.append(node);
      rows.set(key, {node, raw, stale: item.stale});
    }
    if (!rows.size) hideList();
  }

  if (!shared || volatile) message.addEventListener('input', input);
  if (!shared) {
    window.addEventListener('storage', event => {
      if (event.key && !event.key.startsWith(prefix)) return;
      // A different tab can retire work while its author isn't selected.
      for (const [reviewer, work] of detached) {
        for (const copy of work.keys()) {
          if (memory.has(copy)) continue;
          if (!event.key || (event.key === copy.key && event.oldValue === copy.saved)) forget(reviewer, copy);
        }
      }
      const copy = active?.copy;
      if (copy?.key && read(copy.key) !== copy.saved) active.changed = true;
      update();
    });
  }

  return {
    begin, update,
    restored: () => !!active?.restored,
    finish() {
      if (shared && !volatile) return;
      if (active?.copy) change(active.copy, null);
      active = null;
      reconcile();
    },
    detach() {
      if (!active?.copy) return;
      const reviewer = owner();
      if (!detached.has(reviewer)) detached.set(reviewer, new Map());
      detached.get(reviewer).set(active.copy, active.record.body);
    },
    get detachedCount() { return copies()?.size ?? 0; },
    *detachedText() {
      const work = copies();
      if (work) yield* work.values();
    },
    discardDetached() {
      const work = copies();
      if (!work) return true;
      let removed = true;
      for (const copy of work.keys()) {
        change(copy, null);
        if (memory.has(copy)) removed = false;
      }
      return removed;
    },
    reset(endSession = false) {
      if (endSession) {
        detached.clear();
        memory.clear();
      }
      active = null;
      hideList();
      status();
    },
    // Persist uncertainty *before* the request: closing the tab can lose the
    // response just as easily as losing the network. Only a rejection clears
    // this attempt's warning; a previous uncertain attempt stays uncertain.
    sending() {
      if (!active) return;
      active.sending = true;
      active.previous = active.record.uncertain;
      active.record.uncertain = true;
      save(true);
    },
    rejected() {
      if (!active) return;
      active.sending = false;
      active.record.uncertain = active.previous;
      save(true);
      status();
    },
    uncertain() {
      if (!active) return;
      active.sending = false;
      status();
    },
  };
}
