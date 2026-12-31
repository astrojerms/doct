import {targetLabel} from './artifacts.js';
import {appendThreadTarget, reviewAuthor} from './collaboration.js';
import {checkedResult, hostStatus, nonblank, replyAlerts, seal} from './conversation.js';
import {protect, unlock} from './recovery.js';
import {answerSummary, answerText, answerWarning, checkQuestions, documentText, matchesQuestion, previewAnswer} from './questions.js';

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
const noteDetails = $('#review-note');
const recoveryOptions = $('#recovery-options');
const content = $('#preview-content');
const latest = $('#review-latest');
const resumeAnswer = $('#resume-answer');
const resumeSubmission = $('#resume-submission');
const error = $('#review-error');
const protectButton = $('#protect-review');
const restore = $('#restore-review');
const rebind = $('#rebind-review');
const discard = $('#discard-review');
const remove = $('#confirm-discard');
const keep = $('#keep-draft');
const code = $('#recovery-code');
const input = $('#recovery-input');
const storage = $('#recovery-status');
const storageError = $('#recovery-error');
const failures = {
  400: 'Invalid review. Check the text and targets (100 comments and replies, 1 MiB total maximum).',
  403: 'Permission denied. Check access to this review.',
  404: 'Review unavailable. Check that the original presentation is still running.',
  409: 'Review conflict. Check the revision, selections and review status.',
  413: 'This review exceeds the submission size limit.',
  415: 'Unsupported review format. Check the listener version.',
  500: 'The server could not confirm the write.',
  503: 'The review is busy. Try again later.'
};

function warnBeforeLeaving(event) {
  event.preventDefault();
  event.returnValue = true;
}

function base64(bytes) {
  let text = '';
  for (let i = 0; i < bytes.length; i += 8192) text += String.fromCharCode(...bytes.subarray(i, i + 8192));
  return btoa(text);
}

function contribution({id, guard, revision, stale, start, quote, target}, body) {
  const item = {revision, body, stale: !!stale};
  if (id) return {...item, thread_id: id, guard};
  return target ? {...item, start, quote, target} : {...item, start, quote};
}

function eligible(thread) {
  return thread?.status === 'open' && thread.location.state === 'attached' &&
    thread.controls[0].id === thread.id && !!thread.controls[0].guard;
}

// Dock the existing controls, including their handlers and live regions.
// On logout the account must be reachable even if the review nav disappears.
function readerHeader(readOnly) {
  const more = $('#review-tools');
  const label = more.querySelector('summary span');
  const panel = more.querySelector('.bar-popover');
  const heading = $('.review-heading');
  const progress = $('.review-progress');
  const turn = $('.review-turn');
  const host = $('#host-status');
  const jump = $('#jump-reply');
  const back = $('#evidence-return');
  const count = $('#unsent-count');
  const permissions = $('#permissions');
  const help = $('#review-help');
  const queueHelp = $('#queue-help');
  const originalHelp = queueHelp.textContent;
  const originalPreview = preview.textContent;
  const originalLabel = label.textContent;
  const title = $('#review-title');
  const filename = $('#filename');
  const account = $('#account');
  const identity = $('.identity');
  const comparison = $('#round');
  const comparisonAction = $('#open-html-comparison');
  const comparisonSummary = comparison.querySelector('summary');
  const returnFromComparison = () => {
    if (!comparison.open && (document.activeElement === document.body || comparison.contains(document.activeElement))) {
      more.querySelector('summary').focus({preventScroll: true});
    }
  };
  comparisonAction.hidden = false;
  comparisonAction.onclick = () => {
    comparison.open = true;
    comparisonSummary.focus();
  };
  comparison.addEventListener('toggle', returnFromComparison);

  label.textContent = 'More';
  preview.textContent = 'Review & send';
  queueHelp.textContent = 'Select text, choose Comment on passage in More, or reply to a thread. You can also send a note on its own.';
  $('#read-only').hidden = !readOnly;
  filename.before(title);
  heading.prepend(filename);
  $('#comment-passage').after(jump);
  $('#evidence-source').after(back);
  panel.append(identity, account, permissions, heading, help, finish);

  return {
    update({pending, queued, finished, showProgress, showHost}) {
      count.hidden = !queued;
      if (pending !== (preview.parentElement === count.parentElement)) {
        if (document.activeElement === preview) more.querySelector('summary').focus({preventScroll: true});
        if (pending) count.after(preview);
        else jump.after(preview);
      }
      if (showProgress !== (progress.parentElement === count.parentElement)) {
        if (showProgress) count.before(progress);
        else heading.after(progress);
      }
      $('#review-state').hidden = showProgress && !finished;
      if (showHost !== (host.parentElement === turn)) {
        if (showHost) turn.prepend(host);
        else help.before(host);
      }
    },
    clear() {
      label.textContent = originalLabel;
      preview.textContent = originalPreview;
      queueHelp.textContent = originalHelp;
      $('#read-only').hidden = true;
      comparisonAction.hidden = true;
      comparisonAction.onclick = null;
      comparison.removeEventListener('toggle', returnFromComparison);
      $('#review-state').hidden = false;
      $('#connection').before(filename);
      $('#review-nav').before(identity, account);
      heading.prepend(title);
      count.before(heading, progress);
      count.after(preview, finish);
      turn.prepend(host);
      $('.reply-updates').append(jump);
      $('.rail-heading').after(back);
      $('.bar').after(help);
      $('#notice').before(permissions);
    }
  };
}

// The queue belongs to one live binding. Local recovery is deliberately
// separate from ordinary immediate drafts, even when a thread ID matches.
export function createPresentation({signal, login, request, room, notify, refresh, clearSelection, encoder, getView, getDraft, synced, unconfirmed,
  presentationChanged, position, syncTargets, restoreTarget, restoreComposition, closeComposer, updateComposer, questions, sourceText, navigate}) {
  const {document_id, instance, path, presentation, actor} = getView();
  const {review_id, title, author: presenter, submission_key, reviewer_id, can_finish} = presentation;
  const canSubmit = !actor || actor.role === 'commenter';
  const canFinish = !actor || (canSubmit && can_finish);
  const header = document.body.classList.contains('html-presentation') ? readerHeader(!canSubmit) : null;
  const previewName = preview.textContent;
  const modal = room.modal(dialog);
  const alerts = replyAlerts({getView, navigate, synced, signal, refresh});
  const items = [];
  let reviewer = actor?.name ?? author.value;
  let cursor = presentation.cursor, finished = presentation.finished;
  let revision = getView().revision, noteStale = false;
  let editing, selecting, inspection, intent, payload, after, finishRevision;
  let finishing = false, sending = false, posted = false, failure = '', result = '', unavailable = '';
  let vault, candidate, operation, pendingWrite, discarding = false, saveTimer, change = 0, saveState = '';
  let checkedView, threads;
  const scope = () => ({review_id, document_id, author: reviewer, reviewer_id});
  let suspended = unconfirmed, logins = unconfirmed?.logins;
  const dirty = () => items.length || note.value || getDraft() || questions.edit || intent || suspended;
  const accepting = () => canSubmit && !finished && !signal.aborted && !intent && !operation && !candidate && !suspended;
  const current = () => !signal.aborted && (actor ? matches(getView()) : reviewer === author.value);
  const answerFor = id => items.find(item => item.answer?.question_id === id);
  const full = () => items.length >= 100;
  const canAnswer = () => accepting() && current() && !unavailable && !editing && !selecting && !discarding &&
    nonblank(reviewer) && encoder.encode(reviewer).length <= 4096;

  preview.hidden = $('#unsent-count').hidden = !canSubmit;
  finish.hidden = !canFinish;
  $('#preview-identity').textContent = actor ? 'Your review will use your signed-in name.' :
    'Display names are not authenticated. Anyone with access to this local port can participate.';
  $('#recovery-binding-note').textContent = actor ?
    'You signed in to a new session for this review. Choose Use this session to restore this draft. Nothing will be sent automatically.' :
    'The listener changed. Use this session only if you opened the trusted address from the resumed review.';
  $('#finish-explanation').textContent = 'End submissions for everyone? This does not approve changes, resolve threads or delete history.' +
    (actor ? '' : ' The discussion can continue.');
  $('#presentation').hidden = $('#review-help').hidden = false;
  $('.identity label').textContent = 'Reviewer';
  $('#highlight').textContent = 'Highlight now';
  $('#review-title').textContent = $('#review-title').title = $('#preview-document-title').textContent = title;
  $('#presenter').textContent = $('#presenter').title = $('#preview-presenter').textContent = presenter;
  $('#review-id').textContent = review_id;
  $('#review-document').textContent = document_id;
  $('#review-instance').textContent = instance;

  function matches(snapshot) {
    return !!snapshot?.revision && snapshot.presentation?.review_id === review_id &&
      snapshot.presentation.submission_key === submission_key && snapshot.document_id === document_id &&
      snapshot.instance === instance && snapshot.path === path &&
      (actor ? snapshot.actor?.name === actor.name && snapshot.actor.role === actor.role &&
        !snapshot.actor.agent && !snapshot.actor.source_write &&
        snapshot.presentation.reviewer_id === reviewer_id && snapshot.presentation.can_finish === can_finish : !snapshot.actor);
  }

  function byID(view) {
    const index = new Map();
    for (const thread of view.threads) index.set(thread.id, thread);
    return index;
  }

  function threadFor(id) {
    return (threads ??= byID(getView())).get(id);
  }

  function valid(item, index, inventory = getView()) {
    if (item.stale || item.revision !== revision) return false;
    if (item.answer) return matchesQuestion(inventory, item);
    const id = item.thread_id || item.id;
    if (id) {
      const thread = index ? index.get(id) : threadFor(id);
      return eligible(thread) && thread.controls[0].guard === item.guard;
    }
    const end = item.start + encoder.encode(item.quote).length;
    return item.target ? !!restoreTarget(item.target, item.start, end, item.quote) : sourceText(item.start, end) === item.quote;
  }

  function showTarget(item) {
    const {row, start, quote, stale, thread_id} = item;
    const target = row.querySelector('.review-target');
    const block = row.querySelector('blockquote');
    const details = row.querySelector('.selection-details');
    const evidence = [`Reviewed revision ${item.revision}`];
    target.classList.toggle('stale', stale);
    target.textContent = stale ? 'Stale · ' : '';
    if (thread_id) {
      const thread = threadFor(thread_id);
      row.dataset.threadId = thread_id;
      evidence.push(`Thread ${thread_id}`);
      block.hidden = !thread;
      if (!thread) {
        target.append('Reply · Thread unavailable');
        block.textContent = '';
      } else block.textContent = appendThreadTarget(target, thread, position, getView().revision, evidence);
    } else {
      row.dataset.start = start;
      if (item.target) {
        const identity = document.createElement('bdi');
        identity.textContent = targetLabel(item.target, true);
        target.append(identity, ' · ');
        evidence.push(targetLabel(item.target));
      }
      target.append(stale || item.revision !== getView().revision ? 'Previous selection' : position(start));
      evidence.push(`UTF-8 bytes ${start}–${start + encoder.encode(quote).length} (end exclusive)`);
      block.textContent = quote;
      if (item.answer) {
        evidence.push(`Question ${item.answer.question_id} · ${item.answer.digest}`);
        details.append(block);
      }
    }
    details.querySelector('p').textContent = evidence.join('\n');
  }

  function stopInspecting() {
    if (!inspection) return;
    const {box, item} = inspection;
    box.hidden = true;
    box.textContent = '';
    if (item.row) item.row.querySelector('.renew-item').hidden = true;
    else $('#confirm').textContent = 'Inspect thread';
    inspection = null;
  }

  function showInspection(box, thread) {
    const {start, end} = thread.location;
    const current = sourceText(start, end);
    const context = [`Thread ${thread.id} · UTF-8 bytes ${start}–${end}`];
    if (thread.target) {
      context.push(targetLabel(thread.target), `Current source: ${current}`);
      if (current !== thread.anchor.quote) context.push(`Original source: ${thread.anchor.quote}`);
    } else context.push(current);
    const answer = answerText(thread);
    const warning = answerWarning(thread);
    if (answer && thread.original_quote !== thread.anchor.quote) context.push(thread.original_quote);
    if (warning) context.push(warning);
    for (const message of thread.messages) {
      if (message.deleted) continue;
      const author = reviewAuthor(message);
      if (answer && message === thread.messages[0]) {
        context.push(`${author}: ${answer}`);
        if (message.body === answerSummary(message.answer)) continue;
      }
      context.push(`${author}: ${message.body}`);
    }
    const text = context.join('\n\n');
    if (box.textContent !== text) box.textContent = text;
  }

  function inspect(item) {
    const thread = threadFor(item.thread_id || item.id);
    if (!eligible(thread) || !synced() || !accepting()) return;
    stopInspecting();
    const box = item.row ? item.row.querySelector('.thread-inspection') : $('#reply-inspection');
    showInspection(box, thread);
    box.hidden = false;
    inspection = {item, box, revision, guard: thread.controls[0].guard};
    if (item.row) item.row.querySelector('.renew-item').hidden = false;
    box.focus();
  }

  function renew(item) {
    const thread = threadFor(item.thread_id || item.id);
    if (!accepting() || !synced() || !eligible(thread) || inspection?.item !== item ||
        inspection.revision !== revision || inspection.guard !== thread.controls[0].guard) return;
    item.guard = inspection.guard;
    item.revision = revision;
    item.stale = false;
    stopInspecting();
    if (item.row) {
      showTarget(item);
      item.row.querySelector('.reselect-item').focus();
    } else $('#message').focus();
    changed();
    update();
  }

  function editItem(item, body) {
    const {row} = item;
    const field = row.querySelector('textarea');
    const open = body !== undefined;
    editing = open ? item : null;
    row.querySelector('.review-body').hidden = open;
    row.querySelector('.item-editor').hidden = !open;
    field.value = open ? body : '';
    row.querySelector('.save-item').disabled = !nonblank(field.value);
  }

  function showAnswer(item) {
    const {label, message} = previewAnswer(item);
    const choice = item.row.querySelector('.answer-result');
    choice.hidden = false;
    choice.textContent = label;
    const body = item.row.querySelector('.review-body');
    body.textContent = message;
    if (item.body) choice.after(body);
    else item.row.querySelector('.selection-details').append(body);
  }

  function queueAnswer(item) {
    if (!canAnswer() || !synced() || !valid(item)) return false;
    const prior = answerFor(item.answer.question_id);
    if (prior) {
      Object.assign(prior, item);
      showTarget(prior);
      showAnswer(prior);
    } else {
      if (full()) return false;
      add(item);
    }
    return true;
  }

  function add(item) {
    const row = item.row = $('#review-item').content.firstElementChild.cloneNode(true);
    const find = selector => row.querySelector(selector);
    const text = find('.review-body');
    const field = find('textarea');
    const save = find('.save-item');
    const edit = find('.edit-item');
    text.textContent = item.body;
    showTarget(item);
    list.append(row);
    items.push(item);
    if (item.thread_id) {
      field.setAttribute('aria-label', 'Edit reply');
      save.textContent = 'Save reply';
      find('.reselect-item').textContent = 'Inspect thread';
    }
    function editMode(open) {
      stopInspecting();
      editItem(item, open ? item.body : undefined);
      changed();
      update();
      (open ? field : edit).focus();
    }
    if (item.answer) {
      showAnswer(item);
      edit.textContent = 'Edit answer';
      edit.onclick = () => {
        dismiss();
        questions.revise(item);
      };
      find('.reselect-item').hidden = true;
    } else edit.onclick = () => editMode(true);
    field.oninput = () => {
      save.disabled = !nonblank(field.value);
      changed();
    };
    save.onclick = () => {
      text.textContent = item.body = field.value;
      editMode(false);
    };
    find('.cancel-item').onclick = () => editMode(false);
    find('.remove-item').onclick = () => {
      stopInspecting();
      const next = row.nextElementSibling || row.previousElementSibling;
      items.splice(items.indexOf(item), 1);
      row.remove();
      changed();
      update();
      if (questions.edit) resumeAnswer.focus();
      else (next?.querySelector(finished ? '.remove-item' : '.edit-item') ||
        (noteDetails.open ? note : noteDetails.querySelector('summary'))).focus();
    };
    find('.renew-item').onclick = () => renew(item);
    find('.reselect-item').onclick = () => {
      if (item.thread_id) return inspect(item);
      selecting = item;
      dismiss();
      $('#document').focus({preventScroll: true});
    };
  }

  function queue(draft, body) {
    if (!accepting() || !valid(draft)) return false;
    if (full()) {
      notify(`A review can have up to 100 comments and replies. Remove one in ${previewName} first.`);
      return false;
    }
    add(contribution(draft, body));
    return true;
  }

  function retarget(selection) {
    if (!selecting || !accepting() || !valid(selection)) return;
    if (!!selecting.target !== !!selection.target) {
      return notify(selecting.target ? 'Choose an artifact target, not a text passage.' : 'Choose a text passage, not an artifact target.');
    }
    const item = selecting;
    Object.assign(item, contribution(selection, item.body));
    showTarget(item);
    changed();
    open(false);
    item.row.querySelector('.reselect-item').focus();
  }

  // Revalidate every editable target, never just the selected row. Once an
  // item was stale, even a return to the original bytes requires inspection.
  function checkEvidence(view, restored = false) {
    // Bytes and admitted images are fixed for a revision on this listener.
    // A host activity update need not decode every quoted passage again.
    const checkSelections = restored || view.revision !== checkedView?.revision;
    const previous = threads;
    checkedView = view;
    threads = null;
    let altered = false;
    if (revision !== view.revision) {
      if (note.value) noteStale = true;
      revision = view.revision;
      altered = true;
    }
    const draft = getDraft();
    if (draft?.private && !draft.stale && (draft.id || checkSelections) && !valid(draft)) {
      draft.stale = true;
      altered = true;
    }
    const edit = questions.edit;
    if (edit && !edit.stale && !matchesQuestion(view, edit, true)) {
      edit.stale = true;
      altered = true;
    }
    for (const item of items) {
      const id = item.thread_id;
      if (!id && !item.answer && !checkSelections) continue;
      if (!item.stale && !valid(item)) {
        item.stale = true;
        altered = true;
        showTarget(item);
      } else if (id) {
        const before = previous?.get(id);
        const now = threadFor(id);
        if (checkSelections || before?.controls[0].guard !== now?.controls[0].guard ||
            before?.location.state !== now?.location.state || before?.current_quote !== now?.current_quote ||
            before?.answer_selection || now?.answer_selection ||
            answerWarning(before) || answerWarning(now)) showTarget(item);
      }
    }
    if (inspection) {
      const {item, guard} = inspection;
      const thread = threadFor(item.thread_id || item.id);
      if (finished || inspection.revision !== revision || !eligible(thread) || thread.controls[0].guard !== guard) stopInspecting();
      else {
        // Projection evidence can change without changing the guard. Do
        // not leave a previously verified choice in an open inspection.
        const before = previous?.get(thread.id);
        if (thread.answer_selection || before?.answer_selection || answerWarning(thread) || answerWarning(before)) {
          showInspection(inspection.box, thread);
        }
      }
    }
    return altered;
  }

  function snapshot(includePending = false) {
    const draft = getDraft();
    return {
      instance, submission_key, revision, note: note.value, noteStale,
      items: items.map(({row, ...item}) => item),
      ...(questions.edit && {answerEdit: structuredClone(questions.edit)}),
      composition: draft?.private ? contribution(draft, $('#message').value) : null,
      editing: editing ? {index: items.indexOf(editing), body: editing.row.querySelector('textarea').value} : null,
      pending: includePending && intent ? {intent, after, payload: base64(payload)} : null
    };
  }

  function storageStatus() {
    const text = operation?.label || (candidate ? 'Confirm the new listener' : saveState || 'In memory only');
    if (storage.textContent !== text) storage.textContent = text;
    storage.classList.toggle('unsaved', saveState === 'Unsaved changes');
    if (dirty() || saveState === 'Saving…' || saveState === 'Unsaved changes') {
      window.addEventListener('beforeunload', warnBeforeLeaving);
    } else window.removeEventListener('beforeunload', warnBeforeLeaving);
    if (!signal.aborted && !sending && !intent && !unavailable && vault) $('#review-status').textContent = text;
  }

  function checkpoint() {
    if (!vault || !current() || intent || (discarding && operation)) return;
    clearTimeout(saveTimer);
    change++;
    saveState = 'Saving…';
    storageStatus();
    saveTimer = setTimeout(saveCheckpoint, 80);
  }

  function changed() {
    failure = result = '';
    checkpoint();
  }

  // The vault serializes generations. Ignore an older completion even if it
  // succeeded: a newer edit can still be unsaved or have failed to save.
  async function saveCheckpoint(includePending = false) {
    clearTimeout(saveTimer);
    const generation = ++change;
    const active = vault;
    saveState = 'Saving…';
    storageStatus();
    let problem = '';
    try {
      const preparing = includePending && !posted;
      const writing = active.save(snapshot(includePending), preparing ? signal : undefined);
      if (preparing) pendingWrite = writing;
      await writing;
    } catch (err) {
      problem = err.message;
    }
    if (!current() || vault !== active || generation !== change) return false;
    saveState = problem ? 'Unsaved changes' : 'Saved locally';
    storageError.textContent = problem;
    storageStatus();
    return !problem;
  }

  // Only a fresh send can be known not to have posted. If abort lost
  // the race with commit, replace that exact generation before resuming.
  // A retry in another tab must first claim its own generation, so it
  // either defeats this save or cannot dispatch from its obsolete copy.
  async function reconcilePause(saved, writing) {
    try {
      await writing;
      await saved.vault.save(saved.snapshot);
      saved.unsaved = false;
    } catch (err) {
      if (err.name !== 'AbortError') saved.problem = err.message;
    }
  }

  function hideCode() {
    code.textContent = input.value = '';
    $('#recovery-secret').hidden = true;
  }

  function release() {
    clearTimeout(saveTimer);
    change++;
    vault?.close();
    candidate?.vault.close();
    candidate = vault = null;
    saveState = '';
    hideCode();
  }

  function reset() {
    release();
    stopInspecting();
    editing = selecting = intent = payload = null;
    questions.reset();
    items.length = 0;
    list.replaceChildren();
    note.value = '';
    noteDetails.open = recoveryOptions.open = false;
    noteStale = finishing = discarding = false;
    if (getDraft()?.private) closeComposer();
  }

  async function localAction(label, run) {
    if (!current() || operation || sending || !dialog.open) return;
    const active = operation = {label, controller: new AbortController()};
    storageError.textContent = '';
    stopInspecting();
    update();
    try {
      // A completed vault can move with a paused draft. Only an action
      // still in progress is cancelled with the current view.
      await run(active.controller.signal);
    } catch (err) {
      if (current() && operation === active) storageError.textContent = err.message;
    } finally {
      if (current() && operation === active) {
        operation = null;
        if (getDraft()?.private) updateComposer();
        else update();
        if (storageError.textContent) storageError.scrollIntoView({block: 'nearest'});
        else if (code.textContent) code.focus();
        else if (candidate) rebind.focus();
        else if (editing) editing.row.querySelector('textarea').focus();
        else if (questions.edit) resumeAnswer.focus();
        else if (intent) retry.focus();
        else close.focus();
      }
    }
  }

  protectButton.onclick = () => localAction('Saving…', async active => {
    const original = getView();
    const saved = await protect(scope(), snapshot(), active);
    if (active.aborted || !current()) return saved.vault.close();
    vault = saved.vault;
    code.textContent = saved.code;
    $('#recovery-secret').hidden = false;
    saveState = 'Saved locally';
    // A live refresh during enrollment can invalidate a choice, but not
    // change user input while the preview's controls are locked.
    if (original !== getView()) checkpoint();
  });

  function adopt(saved) {
    const state = saved.snapshot;
    const rebound = state.instance !== instance || state.submission_key !== submission_key;
    candidate = null;
    failure = result = '';
    revision = state.revision;
    note.value = state.note;
    noteDetails.open = !!note.value;
    noteStale = state.noteStale;
    for (const item of state.items) add(item);
    if (state.answerEdit) questions.restore(state.answerEdit);
    if (state.editing) editItem(items[state.editing.index], state.editing.body);
    if (state.pending) {
      posted = true;
      intent = {...state.pending.intent, instance};
      after = state.pending.after;
      // A changed binding needs a new seal on explicit retry. All other
      // request fields and the original cursor floor stay frozen.
      payload = rebound || !state.pending.payload ? null : Uint8Array.from(atob(state.pending.payload), char => char.charCodeAt(0));
    }
    finishing = !!intent?.finish;
    let altered = checkEvidence(getView(), true);
    if (state.composition) {
      // Validate before drawing a recovered mark on a same-revision image.
      if (!state.composition.stale && !valid(state.composition)) {
        state.composition.stale = true;
        altered = true;
      }
      restoreComposition(state.composition);
    }
    vault = saved.vault;
    saveState = vault ? 'Saved locally' : '';
    if (saved.problem) {
      saveState = 'Unsaved changes';
      storageError.textContent = saved.problem;
    } else if (altered || rebound || saved.unsaved) checkpoint();
    content.scrollTop = list.scrollTop = 0;
  }

  resumeSubmission.onclick = () => localAction('Restoring…', async active => {
    await refresh();
    if (active.aborted || !current() || !synced() || !suspended) return;
    const saved = suspended;
    suspended = null;
    adopt(saved);
  });

  restore.onclick = () => {
    if (dirty() || vault || !synced()) return;
    const secret = input.value;
    input.value = '';
    localAction('Restoring…', async active => {
      const saved = await unlock(scope(), secret, active);
      if (active.aborted || !current()) return saved.vault.close();
      await refresh();
      if (active.aborted || !current() || !synced() || dirty()) return saved.vault.close();
      if (saved.snapshot.pending?.intent.finish && !canFinish) {
        saved.vault.close();
        throw new Error('This draft contains a finish request. Only a reviewer allowed to finish can restore it.');
      }
      if (saved.snapshot.instance === instance && saved.snapshot.submission_key === submission_key) return adopt(saved);
      candidate = saved;
      $('#saved-instance').textContent = saved.snapshot.instance;
      $('#current-instance').textContent = instance;
    });
  };
  rebind.onclick = () => localAction('Restoring…', async active => {
    await refresh();
    if (!active.aborted && current() && synced() && !dirty()) adopt(candidate);
  });
  discard.onclick = () => {
    discarding = true;
    update();
    keep.focus();
  };
  keep.onclick = () => {
    discarding = false;
    update();
    discard.focus();
  };
  remove.onclick = () => localAction('Removing…', async active => {
    clearTimeout(saveTimer);
    change++;
    try {
      await vault.discard();
    } catch (err) {
      if (current()) {
        discarding = false;
        saveState = 'Unsaved changes';
      }
      throw err;
    }
    if (!active.aborted && current()) reset();
  });

  function problem(stale) {
    if (signal.aborted) return 'Review session changed. Copy any private work before reloading.';
    if (sending) return finishing ? 'Finishing review…' : 'Sending review…';
    if (suspended) return 'A submission from your previous sign-in was not confirmed. Restore it before sending another review.';
    if (intent) return `${failure} Submission not confirmed. Inspect the review before retrying this exact submission.`.trim();
    if (finished) return 'Review finished. No new submissions are possible. Copy any private work before leaving.';
    if (questions.edit) return (questions.edit.stale ? 'Stale answer. ' : '') +
      'Queue or cancel your unfinished answer before sending.';
    if (getDraft()) return 'Complete or cancel your current draft before sending.';
    if (editing) return 'Save or cancel your edit before sending.';
    if (stale || noteStale) return 'Document changed or target stale. ' +
      (stale ? 'Reselect each stale comment, edit each stale answer, inspect each stale reply, or remove it. ' : '') +
      (noteStale ? 'Review your note against the latest revision.' : '');
    if (finishing && finishRevision !== revision) return 'Document changed. Cancel and review the latest revision before finishing.';
    if (note.value && !nonblank(note.value)) return 'Enter a nonblank note or clear it.';
    return failure || unavailable || (!synced() ? 'Wait for the review to reconnect.' : '');
  }

  // Refresh status and availability without replacing an editor or moving
  // focus. The same listener can report several replies in one snapshot.
  function update(opening = false) {
    const view = getView();
    cursor = Math.max(cursor, view.presentation.cursor);
    finished ||= view.presentation.finished;
    if (finished || signal.aborted) selecting = null;
    const newSnapshot = view !== checkedView;
    if (newSnapshot && checkEvidence(view)) checkpoint();
    if (inspection && (!synced() || (!inspection.item.row && inspection.item !== getDraft()))) stopInspecting();
    alerts(reviewer);
    syncTargets();
    // A new snapshot renders the whole question list after this update.
    if (!newSnapshot) questions.sync();
    const stale = items.some(item => item.stale);
    const locked = !!intent || !!suspended || !current() || !!operation || !!candidate || discarding;
    const pending = !!dirty();
    const host = hostStatus(view.presentation.host, cursor, finished, synced());
    if ($('#host-status').textContent !== host) $('#host-status').textContent = host;
    $('#review-state').textContent = finished ? 'Review finished' : 'Review open';
    $('#review-status').textContent = signal.aborted ? 'Session changed' : sending ? 'Sending…' : (intent || suspended) ? 'Not confirmed' :
      unavailable || (selecting ? (selecting.target ? 'Reselect artifact target' : 'Reselect passage') :
      stale || noteStale || questions.edit?.stale ? 'Review stale targets' :
      questions.edit ? 'Answer in progress' : getDraft() ? 'Draft in progress' :
      note.value ? 'Unsent note' : items.length ? 'Private to this tab' : result || (cursor ? `Latest event #${cursor}` : ''));
    const count = $('#unsent-count');
    count.textContent = `${items.length} unsent`;
    count.classList.toggle('pending', pending);
    header?.update({
      pending, queued: items.length > 0, finished,
      showProgress: !!(pending || finished || result || vault || unavailable || signal.aborted),
      showHost: synced() && !!(view.presentation.host || result)
    });
    finish.disabled = !canFinish || finished || pending || !synced() || locked;
    $('#review-help').textContent = (!canSubmit ? 'You can read this presentation and its discussion.' :
      selecting ? `Replacing comment ${items.indexOf(selecting) + 1}. ` +
        (selecting.target ? 'Choose a new target in Artifacts or on the drawing.' :
          'Select text and choose Use selection, or search and choose Use match.') + ` ${previewName} cancels reselection.` :
      finished ? 'No more submissions. Copy any unsent work before leaving.' + (actor ? '' : ' New replies are shared immediately.') :
      'Queue comments and replies privately. ' + (vault ? `Check local recovery in ${previewName}.` :
        actor ? `Protect your draft in ${previewName} to recover it after signing in again or reloading.` :
          `Reloading or closing loses this draft unless you protect it in ${previewName}.`)) +
      (actor ? '' : ' Highlights and other thread changes are shared immediately.');
    $('#hint').hidden = !canSubmit || (!!actor && finished);
    $('#hint').textContent = finished ? 'Select text to highlight a passage.' : `Queue comments privately, then open ${previewName} to send them together.`;
    storageStatus();
    if (!dialog.open && !opening) return;
    $('#preview-title').textContent = finishing ? 'Finish review?' : previewName;
    close.textContent = finishing && !intent ? 'Cancel' : 'Close';
    close.disabled = !!operation && operation.label !== 'Restoring…';
    $('#review-batch').hidden = finishing || !!suspended;
    $('#finish-explanation').hidden = !finishing;
    $('#review-author').textContent = reviewer;
    $('#review-revision').textContent = intent?.revision ?? (finishing ? finishRevision : revision);
    $('#submission-id').textContent = intent ? `Submission ${intent.submission_id}` : '';
    resumeSubmission.hidden = !suspended;
    resumeSubmission.disabled = !current() || !synced() || !!operation;
    $('#queue-help').hidden = !!items.length || finished || locked || !!questions.edit;
    resumeAnswer.hidden = !questions.edit || locked;
    // A comment or reply can fill the last slot while the answer editor is
    // closed. Let the reviewer make space without discarding that edit.
    const makeSpace = questions.edit && full() && !answerFor(questions.edit.answer.question_id);
    for (const {row, thread_id} of items) {
      row.querySelector('.item-actions').hidden = locked || !!editing || (!!questions.edit && !makeSpace);
      row.querySelector('.edit-item').disabled = finished || makeSpace;
      row.querySelector('.reselect-item').disabled = finished || makeSpace || (thread_id ? !synced() || !eligible(threadFor(thread_id)) : !!getDraft());
      row.querySelector('.renew-item').disabled = locked || finished || !synced();
      if (editing?.row === row) {
        const field = row.querySelector('textarea');
        field.readOnly = locked || finished;
        row.querySelector('.save-item').disabled = locked || finished || !nonblank(field.value);
        row.querySelector('.cancel-item').disabled = locked;
      }
    }
    note.readOnly = locked || finished;
    if (noteStale && !locked && !finished && latest.hidden) noteDetails.open = true;
    latest.hidden = locked || !noteStale || finished;
    $('#note-state').textContent = noteStale ? '· Stale' : note.value ? '· Included' : '(optional)';
    noteDetails.classList.toggle('included', !!note.value);
    send.hidden = !canSubmit || finishing || !!intent;
    confirm.hidden = !canFinish || !finishing || !!intent;
    retry.hidden = !canSubmit || !intent || (intent.finish && !canFinish);
    const blocked = !synced() || locked || finished || !!getDraft() || !!questions.edit;
    send.disabled = !canSubmit || blocked || stale || noteStale || !!editing || (note.value ? !nonblank(note.value) : !items.length);
    confirm.disabled = !canFinish || blocked || finishRevision !== revision;
    retry.disabled = retry.hidden || sending || !current() || !synced() || !!operation;
    error.textContent = problem(stale);
    recoveryOptions.hidden = !!vault || !!candidate || !!intent || !!suspended || signal.aborted;
    $('#unlock-review').hidden = pending || finishing;
    protectButton.disabled = locked || (finished && !pending) || (!!getDraft() && !getDraft().private);
    restore.disabled = input.disabled = locked || !synced();
    $('#recovery-binding').hidden = !candidate;
    rebind.disabled = !!operation || !synced() || !current();
    discard.hidden = !vault || locked;
    $('#discard-prompt').hidden = !discarding;
    remove.disabled = keep.disabled = !!operation || !current();
  }

  function open(end) {
    if (!canSubmit || (end && !canFinish) || (actor && !current())) return;
    if (!nonblank(reviewer) || encoder.encode(reviewer).length > 4096) {
      notify('Enter a reviewer name of at most 4,096 bytes.');
      return room.focusReviewer();
    }
    stopInspecting();
    selecting = null;
    finishing = intent ? !!intent.finish : end;
    if (!intent) {
      failure = '';
      if (finishing) finishRevision = revision;
    }
    clearSelection();
    noteDetails.open = !!note.value;
    recoveryOptions.open = $('#review-details').open = false;
    update(true);
    modal.show();
    content.scrollTop = list.scrollTop = 0;
    if (editing) editing.row.querySelector('textarea').focus();
  }

  function dismiss() {
    if (close.disabled) return;
    operation?.controller.abort();
    operation = null;
    candidate?.vault.close();
    candidate = null;
    discarding = false;
    hideCode();
    stopInspecting();
    modal.close();
    if (!intent) finishing = false;
    update();
  }
  resumeAnswer.onclick = () => {
    dismiss();
    questions.resume();
  };
  preview.onclick = () => open(false);
  finish.onclick = () => open(true);
  close.onclick = dismiss;
  dialog.oncancel = event => {
    event.preventDefault();
    dismiss();
  };
  note.oninput = () => {
    if (!note.value) noteStale = false;
    changed();
    update();
  };
  latest.onclick = () => {
    noteStale = false;
    changed();
    update();
    note.focus();
  };

  function submission() {
    const request = {review_id, document_id, instance, revision, submission_id: crypto.randomUUID(), author: reviewer};
    if (finishing) return {...request, finish: true};
    if (note.value) request.note = note.value;
    request.comments = [];
    for (const [index, {thread_id, guard, start, quote, target, body, answer}] of items.entries()) {
      if (thread_id) (request.replies ??= []).push({index, thread_id, guard, body});
      else request.comments.push({start, quote, body: body || undefined, target, answer});
    }
    return request;
  }

  // SSE, a later cursor or a finished snapshot cannot reconcile a lost
  // acknowledgement. Only an explicit retry uses the frozen operation.
  async function submit() {
    if (!canSubmit || (finishing && !canFinish) || !dialog.open || sending || !current() || !synced()) return;
    const replay = !!intent;
    if ((replay ? retry : finishing ? confirm : send).disabled) return;
    stopInspecting();
    sending = true;
    failure = '';
    let attempted = false;
    try {
      if (!replay) {
        intent = submission();
        posted = false;
        after = cursor;
      }
      update();
      // Flush recent edits before the probe, but don't freeze a new
      // operation in recovery until the presentation has authorized it.
      if (vault && !replay && saveState !== 'Saved locally' && !await saveCheckpoint()) return;
      if (!payload) {
        const text = JSON.stringify(intent);
        const bytes = text.length <= 1048576 && encoder.encode(text);
        if (!bytes || bytes.length > 1048576) {
          failure = 'This review exceeds 1 MiB. Shorten the text or send fewer items together.';
          return;
        }
        const sealed = await seal(submission_key, bytes);
        if (!current()) return;
        payload = sealed;
      }
      const deadline = AbortSignal.any([signal, AbortSignal.timeout(15000)]);
      const probe = await request('/api/document', deadline);
      const text = await documentText(probe);
      const snapshot = JSON.parse(text);
      if (!current()) return;
      if (!matches(snapshot)) {
        if (!replay) intent = payload = null;
        return presentationChanged(snapshot);
      }
      if (!synced()) return;
      // An older sidecar can match both identities but publish at a cursor
      // that could never confirm this operation against its original floor.
      if (snapshot.presentation.cursor < after) {
        failure = 'Review history moved backwards. Restore the original history before trying again.';
        return;
      }
      if (!replay) {
        if (items.some(item => item.answer)) {
          await checkQuestions(snapshot, encoder.encode(snapshot.markdown), text);
          if (!current() || !synced()) return;
          if (snapshot.question_scan === 'complete' && snapshot.threads.some(thread => answerWarning(thread))) {
            failure = 'Could not verify existing answer evidence. Check the discussions before trying again. Nothing sent.';
            return;
          }
          const displayed = getView().questions;
          if (snapshot.questions.length !== displayed.length || snapshot.questions.some((q, i) =>
              q.start !== displayed[i].start || q.digest !== displayed[i].digest)) snapshot.question_scan = 'unverified';
        }
        if (finished || snapshot.presentation.finished || revision !== intent.revision) return;
        const changed = snapshot.revision !== intent.revision;
        const index = intent.replies && byID(snapshot);
        for (const item of items) {
          if (changed || !valid(item, index, snapshot)) {
            item.stale = true;
            showTarget(item);
          }
        }
        if (changed && note.value) noteStale = true;
        if (changed && finishing) finishRevision = null;
        if (changed || items.some(item => item.stale)) return;
      }
      // Claim the next generation with the exact sealed bytes just before
      // dispatch. A competing save or discard during preflight must win.
      if (vault) {
        if (!await saveCheckpoint(true) || !synced() || deadline.aborted) return;
        if (!replay && (finished || revision !== intent.revision || noteStale || items.some(item => item.stale))) return;
      }
      // A restore or retry never re-dates the original send. Keep its
      // in-memory login history out of the request and the recovery vault.
      if (!replay && login && !vault) logins = {prepared: login, latest: login};
      pendingWrite = null;
      attempted = posted = true;
      const response = await request('/api/review', deadline, payload);
      if (!current()) return;
      const status = response.status;
      failure = response.ok ? 'The receipt did not match.' : failures[status] || '';
      const receipt = !replay && [400, 403, 404, 413, 415].includes(status) ? {rejected: true} :
        await checkedResult(response, intent, after);
      if (!current() || !receipt) return;
      if (receipt.rejected) {
        intent = payload = null;
        if (status === 500) failure = 'The server could not write the review.';
        return;
      }
      cursor = Math.max(cursor, receipt.cursor);
      finished ||= finishing;
      result = finishing ? `Finished · #${receipt.cursor}` : `Review sent · #${receipt.cursor}`;
      if (vault) {
        try {
          await vault.discard();
        } catch (err) {
          if (current()) notify(`${result}. ${err.message} A remaining local copy still requires the same retry.`);
        }
        if (!current()) return;
      }
      reset();
      modal.close();
    } catch {
      if (!attempted) failure = payload ? 'Could not verify the review session. Check the connection before trying again.' :
        'Could not encrypt this review. Check Web Crypto support and the presentation key. Nothing sent.';
    } finally {
      if (current()) {
        if (!attempted && !replay) intent = payload = null;
        sending = false;
        if (vault && !intent && saveState !== 'Unsaved changes') {
          // The view stayed open but the last dispatch check failed.
          if (pendingWrite) saveCheckpoint();
          else checkpoint();
        }
        update();
        if (dialog.open) {
          (storageError.textContent ? storageError : error).scrollIntoView({block: 'nearest'});
          if (intent) retry.focus();
        }
        refresh();
      }
      pendingWrite = null;
    }
  }
  send.onclick = confirm.onclick = retry.onclick = submit;
  signal.addEventListener('abort', () => {
    operation?.controller.abort();
    release();
    operation = null;
    stopInspecting();
  }, {once: true});

  return {
    update, queue, retarget, changed, matches, answerFor, queueAnswer,
    get full() { return full(); },
    get canAnswer() { return canAnswer(); },
    get ready() { return synced() && canAnswer(); },
    get needsAttention() { return !!problem(items.some(item => item.stale)); },
    inspectDraft() {
      const draft = getDraft();
      if (inspection?.item === draft) renew(draft);
      else inspect(draft);
    },
    set readStatus(status) {
      unavailable = status === 403 ? 'Permission denied' : status === 404 ? 'Review unavailable' : '';
    },
    get accepting() { return accepting(); },
    get reselectingText() { return !!selecting && !selecting.target; },
    get reselectingTarget() { return !!selecting?.target; },
    // A preflight that never posted leaves editable work. A frozen
    // submission instead follows the existing receipt or vault path.
    pauseDraft() {
      if (actor?.role !== 'commenter' || suspended || (intent && posted) || (discarding && operation) ||
          !(items.length || note.value || getDraft() || questions.edit || vault)) return;
      const saved = {matches, snapshot: snapshot(), vault, unsaved: saveState !== 'Saved locally', warnBeforeLeaving};
      if (pendingWrite) saved.settled = reconcilePause(saved, pendingWrite);
      vault = null;
      return saved;
    },
    resumeDraft: adopt,
    // Keep only a non-persisted POST that may have committed, not an
    // unfinished draft. A verified binding still needs an explicit restore.
    get pendingLogins() {
      return suspended || (posted && intent && !vault) ? logins : null;
    },
    suspend() {
      if (suspended) return suspended;
      if (!actor || !posted || !intent || vault) return null;
      return {origin: location.origin, logins, scope: scope(), snapshot: {
        instance, submission_key, revision: intent.revision, note: intent.note ?? '', noteStale: false,
        items: items.map(({row, ...item}) => item),
        pending: {intent, after}
      }};
    },
    allowRename() {
      if (actor) return false;
      if (dirty() || vault || operation || candidate || signal.aborted) {
        author.value = reviewer;
        notify('Send or discard unsent work and close your draft before changing reviewer.');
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
      release();
      items.length = 0;
      editing = selecting = intent = payload = suspended = checkedView = threads = null;
      list.replaceChildren();
      note.value = storageError.textContent = '';
      noteDetails.open = recoveryOptions.open = $('#review-details').open = false;
      for (const field of dialog.querySelectorAll('bdi, code, #submission-id')) field.textContent = '';
      for (const id of ['post-mode', 'review-error', 'review-help', 'review-status', 'unsent-count',
        'preview-alert', 'reply-alert', 'host-status', 'review-title', 'presenter']) {
        const element = $(`#${id}`);
        element.textContent = '';
        element.removeAttribute('title');
      }
      $('#jump-reply').hidden = true;
      $('#jump-reply').onclick = null;
      preview.hidden = finish.hidden = send.hidden = confirm.hidden = retry.hidden = true;
      $('#presentation').hidden = $('#review-help').hidden = true;
      header?.clear();
      $('.identity label').textContent = 'Author';
      $('#highlight').textContent = 'Highlight';
      $('#hint').textContent = 'Select text in the document to leave a comment or highlight a passage.';
      for (const item of [preview, finish, close, latest, send, confirm, retry, protectButton, restore, rebind,
        discard, remove, keep, resumeAnswer, resumeSubmission]) item.onclick = null;
      dialog.oncancel = note.oninput = null;
    }
  };
}
