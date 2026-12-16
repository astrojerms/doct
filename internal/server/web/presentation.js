const $ = selector => document.querySelector(selector);
const author = $('#author');
const dialog = $('#review-preview');
const preview = $('#preview-review');
const finish = $('#finish-review');
const send = $('#send-review');
const confirm = $('#confirm-finish');
const retry = $('#retry-review');
const close = $('#close-review');
const list = $('#review-items');
const note = $('#cover-note');
const latest = $('#review-latest');
const error = $('#review-error');
const failures = {
  400: 'Invalid review. Check the text and selections (100 comments and 1 MiB total maximum).',
  403: 'Permission denied. Check access to this review.',
  404: 'Review unavailable. Check that the original presentation is still running.',
  409: 'Review conflict. Check the revision, selections and review status.',
  500: 'The server could not confirm the write.',
  503: 'The review is busy. Try again later.'
};

function confirmed(receipt, intent, after) {
  const ids = receipt?.thread_ids;
  return receipt?.review_id === intent.review_id && receipt.document_id === intent.document_id &&
    receipt.instance === intent.instance && receipt.revision === intent.revision &&
    receipt.submission_id === intent.submission_id && receipt.finish === !!intent.finish &&
    Number.isSafeInteger(receipt.cursor) && receipt.cursor > after &&
    Array.isArray(ids) && ids.length === (intent.comments?.length ?? 0) &&
    ids.every(id => typeof id === 'string' && id.trim() && id !== intent.document_id) && new Set(ids).size === ids.length;
}

function checkedRejection(text) {
  const problem = JSON.parse(text);
  // Exactly two string keys and two string values. JSON.parse alone silently
  // accepts duplicate codes, keeping only the last one.
  return problem?.code === 'submission_rejected' && typeof problem.error === 'string' && problem.error &&
    text.match(/"(?:[^"\\]|\\.)*"/g)?.length === 4;
}

function warnBeforeLeaving(event) {
  event.preventDefault();
  event.returnValue = true;
}

// A fetch can open a new connection even immediately after a successful
// probe. Seal to the original listener, never to a key from a later GET.
async function seal(submissionKey, bytes) {
  const {subtle} = crypto;
  const curve = {name: 'ECDH', namedCurve: 'P-256'};
  const raw = atob(submissionKey);
  if (raw.length !== 65 || raw.charCodeAt(0) !== 4 || btoa(raw) !== submissionKey) throw new Error('Invalid submission key');
  const server = await subtle.importKey('raw', Uint8Array.from(raw, c => c.charCodeAt(0)), curve, false, []);
  const client = await subtle.generateKey(curve, false, ['deriveBits']);
  const secret = await subtle.deriveBits({name: 'ECDH', public: server}, client.privateKey, 256);
  const digest = await subtle.digest('SHA-256', secret);
  const key = await subtle.importKey('raw', digest, 'AES-GCM', false, ['encrypt']);

  // Uncompressed client public key || nonce || ciphertext with 128-bit tag.
  const envelope = new Uint8Array(65 + 12 + bytes.length + 16);
  envelope.set(new Uint8Array(await subtle.exportKey('raw', client.publicKey)));
  const iv = crypto.getRandomValues(envelope.subarray(65, 77));
  const ciphertext = await subtle.encrypt({name: 'AES-GCM', iv}, key, bytes);
  envelope.set(new Uint8Array(ciphertext), 77);
  return envelope;
}

// One queue for one live binding. No storage, history state, URL or draft
// checkpoint contains this work; even a second tab starts with an empty list.
export function createPresentation({signal, request, room, notify, refresh, clearSelection, encoder, getView, hasDraft, synced,
  presentationChanged, targetLabel, syncTargets}) {
  const {document_id, instance, path, presentation} = getView();
  const {review_id, title, author: presenter, submission_key} = presentation;
  const modal = room.modal(dialog);
  const items = [];
  let reviewer = author.value;
  let cursor = presentation.cursor, finished = presentation.finished;
  let revision = getView().revision, noteStale = false;
  let editing, selecting, intent, payload, after, finishRevision;
  let finishing = false, sending = false, failure = '', result = '', unavailable = '';
  const dirty = () => items.length || note.value || hasDraft() || intent;
  const accepting = () => !finished && !signal.aborted && !intent;

  $('#presentation').hidden = $('#review-help').hidden = false;
  $('.identity label').textContent = 'Reviewer';
  $('#highlight').textContent = 'Highlight now';
  $('#review-title').textContent = $('#review-title').title = $('#preview-document-title').textContent = title;
  $('#presenter').textContent = $('#presenter').title = $('#preview-presenter').textContent = presenter;
  $('#review-id').textContent = review_id;
  $('#review-document').textContent = document_id;
  $('#review-instance').textContent = instance;

  function showTarget(item) {
    const {row, start, quote, stale} = item;
    row.dataset.start = start;
    const target = row.querySelector('.review-target');
    target.classList.toggle('stale', !!stale);
    target.textContent = stale ? 'Stale · ' : '';
    if (item.target) {
      const identity = document.createElement('bdi');
      identity.textContent = item.label;
      target.append(identity, ' · ');
    }
    target.append(`UTF-8 bytes ${start}–${item.end} (end exclusive)`);
    if (stale) target.append(` · ${item.revision}`);
    else row.querySelector('blockquote').textContent = quote;
  }

  function setTarget(item, {target, start, quote}) {
    // Preserve the original choice even if a later inventory no longer lists it.
    item.target = target;
    item.label = target && targetLabel(target);
    item.revision = revision;
    item.start = start;
    item.quote = quote;
    item.end = start + encoder.encode(quote).length;
    item.stale = false;
    showTarget(item);
  }

  function queue(selection, body) {
    if (!accepting() || selection.revision !== revision) return false;
    if (items.length >= 100) {
      notify('A review can have up to 100 comments. Remove a comment in Preview review first.');
      return false;
    }
    const row = $('#review-item').content.firstElementChild.cloneNode(true);
    const item = {row, body};
    const find = selector => row.querySelector(selector);
    const text = find('.review-body');
    const field = find('textarea');
    const save = find('.save-item');
    const edit = find('.edit-item');
    text.textContent = body;
    setTarget(item, selection);
    list.append(row);
    items.push(item);
    failure = result = '';

    function editMode(open) {
      editing = open ? item : null;
      text.hidden = find('.item-actions').hidden = open;
      find('.item-editor').hidden = !open;
      field.value = open ? item.body : '';
      save.disabled = false;
      update();
      (open ? field : edit).focus();
    }
    edit.onclick = () => editMode(true);
    field.oninput = () => { save.disabled = !field.value.trim(); };
    save.onclick = () => {
      text.textContent = item.body = field.value;
      failure = '';
      editMode(false);
    };
    find('.cancel-item').onclick = () => editMode(false);
    find('.remove-item').onclick = () => {
      const next = row.nextElementSibling || row.previousElementSibling;
      items.splice(items.indexOf(item), 1);
      row.remove();
      failure = '';
      update();
      (next?.querySelector('.edit-item') || note).focus();
    };
    find('.reselect-item').onclick = () => {
      selecting = item;
      modal.close();
      update();
      $('#document').focus({preventScroll: true});
    };
    return true;
  }

  function retarget(selection) {
    if (!selecting || !accepting() || selection.revision !== revision) return;
    if (!!selecting.target !== !!selection.target) {
      return notify(selecting.target ? 'Choose an artifact target, not a text passage.' : 'Choose a text passage, not an artifact target.');
    }
    const item = selecting;
    setTarget(item, selection);
    failure = '';
    open(false);
    item.row.querySelector('.reselect-item').focus();
  }

  function problem(stale) {
    if (signal.aborted) return 'Review session changed. Copy any private work before reloading.';
    if (sending) return finishing ? 'Finishing review…' : 'Sending review…';
    if (intent) return `${failure} Submission not confirmed. Inspect the review before retrying this exact submission.`.trim();
    if (finished) return 'Review finished. No new submissions are possible. Copy any private work before leaving.';
    if (hasDraft()) return 'Complete or cancel your current draft before sending.';
    if (editing) return 'Save or cancel your comment edit before sending.';
    if (stale || noteStale) return 'Document changed. ' +
      (stale ? 'Reselect or remove each stale selection. ' : '') + (noteStale ? 'Review your note against the latest revision.' : '');
    if (finishing && finishRevision !== revision) return 'Document changed. Cancel and review the latest revision before finishing.';
    if (note.value && !note.value.trim()) return 'Enter a nonblank note or clear it.';
    return failure || unavailable || (!synced() ? 'Wait for the review to reconnect.' : '');
  }

  // Refresh only status and availability. An incoming reply must not replace
  // the editor, reset its caret or move focus away from a chosen row.
  function update(opening = false) {
    const view = getView();
    cursor = Math.max(cursor, view.presentation.cursor);
    finished ||= view.presentation.finished;
    if (finished || signal.aborted) selecting = null;
    syncTargets();
    if (revision !== view.revision) {
      for (const item of items) {
        item.stale = true;
        showTarget(item);
      }
      noteStale = !!note.value;
      revision = view.revision;
    }
    const stale = items.some(item => item.stale);
    const locked = !!intent || signal.aborted;
    const pending = !!dirty();
    if (pending) window.addEventListener('beforeunload', warnBeforeLeaving);
    else window.removeEventListener('beforeunload', warnBeforeLeaving);
    $('#review-state').textContent = finished ? 'Review finished' : 'Review open';
    $('#review-status').textContent = signal.aborted ? 'Session changed' : sending ? 'Sending…' : intent ? 'Not confirmed' :
      unavailable || (selecting ? (selecting.target ? 'Reselect artifact target' : 'Reselect passage') :
      stale || noteStale ? 'Document changed' : hasDraft() ? 'Draft in progress' :
      note.value ? 'Unsent note' : items.length ? 'Private to this tab' : result || (cursor ? `Latest event #${cursor}` : ''));
    const count = $('#unsent-count');
    count.textContent = `${items.length} unsent`;
    count.classList.toggle('pending', pending);
    finish.disabled = finished || pending || !synced() || signal.aborted;
    $('#review-help').textContent = (selecting ? `Replacing comment ${items.indexOf(selecting) + 1}. ` +
      (selecting.target ? 'Choose a new target in Artifacts or on the drawing.' :
        'Select text and choose Use selection, or search and choose Use match.') + ' Preview review cancels reselection.' :
      finished ? 'No more submissions. Copy any unsent work before leaving.' :
      'Select text, a source result in Search or an artifact target to queue comments. Unsent reviews are private to this tab and lost on reload or close.') +
      ' Replies, highlights and other thread actions are shared immediately.';
    $('#hint').textContent = finished ? 'Select text to highlight a passage.' : 'Queue comments privately, then open Preview review to send them together.';

    if (!dialog.open && !opening) return;
    $('#preview-title').textContent = finishing ? 'Finish review?' : 'Preview review';
    close.textContent = finishing && !intent ? 'Cancel' : 'Close';
    $('#review-batch').hidden = finishing;
    $('#finish-explanation').hidden = !finishing;
    $('#review-author').textContent = reviewer;
    $('#review-revision').textContent = intent?.revision ?? (finishing ? finishRevision : revision);
    $('#submission-id').textContent = intent ? `Submission ${intent.submission_id}` : '';
    $('#queue-help').hidden = !!items.length || finished || locked;
    for (const {row} of items) {
      const actions = row.querySelector('.item-actions');
      actions.hidden = locked || !!editing;
      row.querySelector('.reselect-item').disabled = finished || hasDraft();
    }
    note.readOnly = locked || finished;
    latest.hidden = locked || !noteStale || finished;
    send.hidden = finishing || !!intent;
    confirm.hidden = !finishing || !!intent;
    retry.hidden = !intent;
    const blocked = !synced() || locked || finished || hasDraft() || reviewer !== author.value;
    send.disabled = blocked || stale || noteStale || !!editing || (note.value ? !note.value.trim() : !items.length);
    confirm.disabled = blocked || finishRevision !== revision;
    retry.disabled = sending || signal.aborted || !synced() || reviewer !== author.value;
    error.textContent = problem(stale);
  }

  function open(end) {
    if (!reviewer.trim() || encoder.encode(reviewer).length > 4096) {
      notify('Enter a reviewer name of at most 4,096 bytes.');
      return author.focus();
    }
    selecting = null;
    finishing = intent ? !!intent.finish : end;
    if (!intent) {
      failure = '';
      if (finishing) finishRevision = revision;
    }
    clearSelection();
    update(true);
    modal.show();
    dialog.scrollTop = 0;
    if (editing) editing.row.querySelector('textarea').focus();
  }

  function dismiss() {
    modal.close();
    if (!intent) finishing = false;
    update();
  }
  preview.onclick = () => open(false);
  finish.onclick = () => open(true);
  close.onclick = dismiss;
  dialog.oncancel = event => {
    event.preventDefault();
    dismiss();
  };
  note.oninput = () => {
    if (!note.value) noteStale = false;
    failure = result = '';
    update();
  };
  latest.onclick = () => {
    noteStale = false;
    failure = '';
    update();
    note.focus();
  };

  function matches(snapshot) {
    return !snapshot?.actor && !!snapshot?.revision && snapshot.presentation?.review_id === review_id &&
      snapshot.presentation.submission_key === submission_key && snapshot.document_id === document_id &&
      snapshot.instance === instance && snapshot.path === path;
  }

  // Keep the exact operation (including the old revision) until a matching
  // receipt or definite rejection. SSE is not an acknowledgement. An exact
  // replay can still succeed after other submissions, source edits or finish.
  async function submit() {
    if (!dialog.open || sending || signal.aborted || !synced() || author.value !== reviewer) return;
    const replay = !!intent;
    if (!replay && (finishing ? confirm : send).disabled) return;
    sending = true;
    failure = '';
    let attempted = false;
    try {
      if (!replay) {
        const submission_id = crypto.randomUUID();
        intent = {review_id, document_id, instance, revision, submission_id, author: reviewer};
        if (finishing) intent.finish = true;
        else {
          if (note.value) intent.note = note.value;
          intent.comments = items.map(({start, quote, body, target}) => ({start, quote, body, target}));
        }
        after = cursor;
      }
      update(); // Lock the displayed intent before the first await.
      if (!replay) {
        const text = JSON.stringify(intent);
        const bytes = text.length <= 1048576 && encoder.encode(text);
        if (!bytes || bytes.length > 1048576) {
          failure = 'This review exceeds 1 MiB. Shorten the text or send fewer comments together.';
          return;
        }
        const sealed = await seal(submission_key, bytes);
        if (signal.aborted) return;
        payload = sealed;
      }
      const deadline = AbortSignal.any([signal, AbortSignal.timeout(15000)]);
      // Check for a known change before sending even the sealed bytes.
      const probe = await request('/api/document', deadline);
      const snapshot = await probe.json();
      if (signal.aborted) return;
      if (!matches(snapshot)) {
        if (!replay) intent = payload = null;
        return presentationChanged();
      }
      if (!synced() || author.value !== reviewer) return;
      if (!replay && (finished || snapshot.presentation.finished ||
          revision !== intent.revision || snapshot.revision !== intent.revision)) return;
      attempted = true;
      const response = await request('/api/review', deadline, payload);
      const media = response.headers.get('Content-Type')?.split(';', 1)[0].trim().toLowerCase();
      if (!response.ok) {
        const status = response.status;
        failure = failures[status] || '';
        // A response before replay reconciliation says nothing about an
        // earlier write. Only a checked rejection rules out both attempts.
        if ((!replay && [400, 403, 404, 409].includes(status)) ||
            (media === 'application/json' && [400, 403, 409, 500, 503].includes(status) && checkedRejection(await response.text()))) {
          if (signal.aborted) return;
          intent = payload = null;
          if (status === 500) failure = 'The server could not write the review.';
        }
        return;
      }
      if (response.status !== 200 || media !== 'application/json') return;
      const receipt = await response.json();
      if (signal.aborted) return;
      if (!confirmed(receipt, intent, after)) {
        failure = 'The receipt did not match.';
        return;
      }
      cursor = Math.max(cursor, receipt.cursor);
      finished ||= finishing;
      result = finishing ? `Finished · #${receipt.cursor}` : `Review sent · #${receipt.cursor}`;
      items.length = 0;
      list.replaceChildren();
      note.value = '';
      noteStale = finishing = false;
      intent = payload = null;
      modal.close();
    } catch {
      if (!attempted) failure = payload ? 'Could not verify the review session. Check the connection before trying again.' :
        'Could not encrypt this review. Check Web Crypto support and the presentation key. Nothing sent.';
    } finally {
      if (!signal.aborted) {
        if (!attempted && !replay) intent = payload = null;
        sending = false;
        update();
        if (dialog.open) {
          error.scrollIntoView({block: 'nearest'});
          if (intent) retry.focus();
        }
        refresh();
      }
    }
  }
  send.onclick = confirm.onclick = retry.onclick = submit;

  return {
    update, queue, retarget,
    set readStatus(status) {
      unavailable = status === 403 ? 'Permission denied' : status === 404 ? 'Review unavailable' : '';
    },
    get accepting() { return accepting(); },
    get reselectingText() { return !!selecting && !selecting.target; },
    get reselectingTarget() { return !!selecting?.target; },
    matches,
    allowRename() {
      if (dirty() || signal.aborted) {
        author.value = reviewer;
        notify('Send or remove unsent work and close your draft before changing reviewer.');
        return false;
      }
      reviewer = author.value;
      result = '';
      update();
      return true;
    },
    clear() {
      window.removeEventListener('beforeunload', warnBeforeLeaving);
      modal.close();
      items.length = 0;
      editing = selecting = intent = payload = null;
      list.replaceChildren();
      note.value = '';
      $('#review-details').open = false;
      for (const field of dialog.querySelectorAll('bdi, code, #submission-id')) field.textContent = '';
      $('#post-mode').textContent = '';
      $('#presentation').hidden = $('#review-help').hidden = true;
      $('.identity label').textContent = 'Author';
      $('#highlight').textContent = 'Highlight';
      $('#hint').textContent = 'Select text in the document to leave a comment or highlight a passage.';
      for (const item of [preview, finish, close, latest, send, confirm, retry]) item.onclick = null;
      dialog.oncancel = note.oninput = null;
    }
  };
}
