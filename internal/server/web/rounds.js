import {inlineEdits, sourceLocations} from './inline.js';
import {outcome as proposalOutcome, recordLabel, reportedRangeDetails, reviewDetails} from './collaboration.js';
import {targetLabel} from './artifacts.js';
import {protectPass, unlockPass} from './recovery.js';
import {answerWarning} from './questions.js';

// A live review pass is one reviewer's deliberate observation of this open
// client: the inspected Markdown, revision, heading offsets and fingerprints
// of the discussion records then visible. It never leaves the page unless the
// reviewer saves it encrypted, and nothing about it is ever sent to the server.

const $ = selector => document.querySelector(selector);
const encoder = new TextEncoder();
const decoder = new TextDecoder('utf-8', {ignoreBOM: true});
const panel = $('#round');
const stateLabel = $('#round-state');
const revisions = $('#round-revisions');
const scroller = $('#round-panel');
const baselineLabel = $('#round-baseline');
const lifetimeLabel = $('#round-lifetime');
const hint = $('#round-hint');
const records = $('#round-records');
const markButton = $('#mark-reviewed');
const compareButton = $('#compare');
const fullButton = $('#full-view');
const prevButton = $('#prev-change');
const nextButton = $('#next-change');
const saveButton = $('#save-pass');
const restoreButton = $('#restore-pass');
const forgetButton = $('#forget-pass');
const status = $('#compare-status');
const update = $('#update-comparison');
const list = $('#changes');
const imageNote = $('#image-note');
const sourceDialog = $('#change-source');
const saveDialog = $('#pass-save');
const restoreDialog = $('#pass-restore');
const time = new Intl.DateTimeFormat(undefined, {dateStyle: 'medium', timeStyle: 'short'});
const labels = {added: 'Added', changed: 'Changed', removed: 'Removed', source: 'Source only', coarse: 'Coarse'};

function element(tag, text, style) {
  const node = document.createElement(tag);
  if (text) node.textContent = text;
  if (style) node.className = style;
  return node;
}

async function sha256(text) {
  const digest = new Uint8Array(await crypto.subtle.digest('SHA-256', encoder.encode(text)));
  return Array.from(digest, byte => byte.toString(16).padStart(2, '0')).join('');
}

// Each visible record's identity and current state, including decisions and
// applied revisions. Withdrawn messages are absent, never fingerprinted.
function visibleRecords(view) {
  const out = [];
  for (const [index, thread] of view.threads.entries()) {
    out.push({key: `thread:${thread.id}`, index,
      state: [thread.status, thread.assignee ?? '', !!thread.unhighlighted, thread.anchor]});
    for (const m of thread.messages) {
      if (m.deleted) continue;
      const state = [m.author, !!m.agent, m.body, m.edited_at ?? '', m.request ?? null, m.response ?? null, m.address ?? null];
      const warning = answerWarning(thread, m);
      if (warning || m.answer) state.push(warning || m.answer);
      out.push({key: `message:${m.id}`, index, message: m, warning, state});
    }
    for (const s of thread.suggestions ?? []) {
      out.push({key: `suggestion:${s.id}`, index, suggestion: s,
        state: [s.author, s.status, s.replacement, s.applied_revision ?? '', s.anchor]});
    }
  }
  return out;
}

async function fingerprints(visible) {
  return Promise.all(visible.map(async record => ({
    ...record,
    id: await sha256(`doct-pass-id\0${record.key}`),
    fingerprint: await sha256(`doct-pass-state\0${record.key}\0${JSON.stringify(record.state)}`)
  })));
}

function excerpt(bytes, {start, end}) {
  const text = decoder.decode(bytes.subarray(start, Math.min(end, start + 240))).replace(/\s+/g, ' ').trim();
  return text.length > 60 ? `${text.slice(0, 59)}…` : text;
}

function topLevel(article, node) {
  while (node.parentElement && node.parentElement !== article) node = node.parentElement;
  return node.parentElement === article ? node : null;
}

export function createRounds({shared, workspace, room, notify, getView, getSource, identity, getRuns, collectRuns, project, passage, mark, remark, clearMatch, navigate, article, preserveMargin, position, reviewToolFocus}) {
  const saveModal = room.modal(saveDialog);
  const restoreModal = room.modal(restoreDialog);
  const sourceModal = room.modal(sourceDialog);
  const savable = !shared && !workspace;
  let scope = null, pass = null, baseline = 'missing', reason = '';
  let mode = 'full', comparison = null, decoration = null, active = -1;
  let generation = 0;
  let restored = null, pending = null;
  let detached = false;
  if (workspace) panel.remove();

  function currentScope() {
    const view = getView();
    return {reviewer: identity(), instance: view.instance, document_id: view.document_id,
      review_id: view.presentation?.review_id ?? ''};
  }

  // Initializing a review also changes its binding: a pass without a
  // document ID must never be adopted or saved under the new ID.
  function sameScope(next, previous = scope) {
    return previous.reviewer === next.reviewer && previous.instance === next.instance &&
      previous.review_id === next.review_id && previous.document_id === next.document_id;
  }

  function clearSource() {
    for (const field of sourceDialog.querySelectorAll('h2, p, pre')) field.replaceChildren();
  }

  // A modal owns only its in-flight attempt. Once adopted, the vault belongs
  // to the pass and must survive cancellation of a later replacement.
  function cancelPending() {
    pending?.abort();
    pending = null;
  }

  function discard(nextBaseline = 'missing', why = '') {
    undecorate();
    cancelPending();
    pass?.vault?.close();
    restored?.vault.close();
    pass = comparison = restored = null;
    mode = 'full';
    active = -1;
    baseline = nextBaseline;
    reason = why;
    generation++;
    for (const dialog of [saveDialog, restoreDialog, sourceDialog]) if (dialog.open) dialog.close();
    clearSource();
    list.replaceChildren();
    records.replaceChildren();
    for (const badge of document.querySelectorAll('#cards .since')) badge.remove();
    imageNote.replaceChildren();
    imageNote.hidden = true;
    stateLabel.textContent = baselineLabel.textContent = lifetimeLabel.textContent = status.textContent = '';
    revisions.open = false;
    revisions.querySelector('p').textContent = '';
    $('#pass-code').value = $('#pass-restore-code').value = '';
    $('#pass-save-origin').textContent = $('#pass-restore-found').textContent = '';
  }

  function render() {
    if (workspace) return;
    const view = getView();
    panel.hidden = !view;
    if (!view) return;
    const held = !!pass;
    const summary = mode === 'outdated' ? 'Comparison outdated' : mode === 'compare' ? 'Comparing' :
      !held ? (baseline === 'unavailable' ? 'Restore failed' : 'Not marked') :
      pass.lifetime === 'saved' ? 'Saved in this browser' : 'This page only';
    if (stateLabel.textContent !== summary) stateLabel.textContent = summary;
    revisions.hidden = !held;
    if (held) revisions.querySelector('p').textContent = `Your pass: ${pass.revision} · Current: ${view.revision}`;
    baselineLabel.textContent = baseline === 'available' ?
      `Baseline: available · ${pass.revision === view.revision ? 'same source as your pass' : 'source changed since your pass'}` :
      baseline === 'unavailable' ? `Baseline: unavailable · ${reason} Showing the full current document and all remaining work.` :
      'Baseline: missing · no pass for this reviewer in this page. Showing the full current document and all remaining work.';
    lifetimeLabel.textContent = !held ? '' : pass.lifetime === 'saved' ?
      `Saved in this browser · from ${pass.origin} · saved ${time.format(new Date(pass.savedAt))}` :
      `Kept for this page only · from ${pass.origin}`;
    lifetimeLabel.hidden = !held;
    hint.textContent = held ? '' : 'For a served file, its local owner can compare durable passes with doct round PATH --as HANDLE ' +
      'or write a private report with --html -o NEW.';
    hint.hidden = held;
    markButton.disabled = detached || !crypto.subtle || !view.revision;
    compareButton.disabled = !held;
    compareButton.setAttribute('aria-pressed', String(mode !== 'full'));
    fullButton.setAttribute('aria-pressed', String(mode === 'full'));
    const focused = document.activeElement;
    const changes = mode === 'compare' && comparison ? comparison.items.length : 0;
    prevButton.disabled = nextButton.disabled = !changes;
    saveButton.hidden = restoreButton.hidden = !savable;
    saveButton.disabled = !held || !scope.document_id;
    restoreButton.disabled = detached || held || !scope.document_id;
    forgetButton.disabled = !held;
    update.hidden = mode !== 'outdated';
    list.hidden = mode !== 'compare' || !changes;
    if (mode === 'outdated' && (list.contains(focused) || focused === prevButton || focused === nextButton)) {
      update.focus({preventScroll: true});
    } else if (focused === update && update.hidden) compareButton.focus({preventScroll: true});
  }

  function preserveFocus(change) {
    const focused = document.activeElement;
    if (!scroller.contains(focused)) return preserveMargin(change);
    // Mapped changes park focus in the index while the reviewer reads the
    // document. Only reveal a replacement for a control they could see.
    const {top, bottom} = focused.getBoundingClientRect();
    const box = scroller.getBoundingClientRect();
    const edge = Math.max(0, $('.bar').getBoundingClientRect().bottom);
    const visible = Math.min(bottom, box.bottom, innerHeight) > Math.max(top, box.top, edge);
    change();
    if (box.bottom <= edge) {
      // Hiding the index can also shrink the panel above the passage.
      const shift = scroller.getBoundingClientRect().bottom - box.bottom;
      if (shift) window.scrollBy(0, shift);
    } else if (visible) {
      // A view switch can remove the focused row or disable its controls.
      let current = document.activeElement;
      if (current === document.body || current.disabled || !current.getClientRects().length) {
        current = compareButton;
        current.focus({preventScroll: true});
      }
      if (current === focused) scroller.scrollTop += focused.getBoundingClientRect().top - top;
      else if (current === update || current === compareButton) current.scrollIntoView({block: 'nearest'});
      else if (current === records) records.firstElementChild.scrollIntoView({block: 'nearest'});
    }
  }

  function describeRow(row, record) {
    const view = getView();
    const {index, message, suggestion, warning} = record;
    const current = view.threads[index];
    const {location, target} = current;
    const ownPlacement = suggestion || message?.request || message?.response || message?.address?.start !== undefined ||
      (message ? message.answer : current.answer_selection);
    const where = ownPlacement ? '' : location.state === 'attached' ?
      ` · ${message?.address ? 'Discussion · ' : ''}${position(location.start)}` : ` · Not placed · ${location.state}`;
    const artifact = target ? ` · ${targetLabel(target, true)}` : '';
    const what = suggestion ? 'proposal' : warning ? 'message (answer evidence unavailable)' :
      message?.answer ? 'answer' : message ? 'message' : 'thread';
    const description = recordLabel(current, message, suggestion, view.revision, position);
    const label = `${row.dataset.kind} ${what} · thread #${index + 1} · ${current.status}${where}${artifact} · ${description}`;
    if (row.firstChild.textContent !== label) row.firstChild.textContent = label;
    const decision = suggestion ? ` · ${proposalOutcome(suggestion)}` : '';
    let detail = `Thread ${current.id} · ${record.key.replace(':', ' ')}${decision}`;
    if (message?.address?.start !== undefined) detail += ` · ${reportedRangeDetails(message.address)}`;
    if (target) detail += ` · ${targetLabel(target)}`;
    const evidence = row.lastChild.lastChild;
    if (evidence.textContent !== detail) evidence.textContent = detail;
  }

  // A surviving row can depend on other records, notably the thread's
  // opening answer. Refresh it from verified evidence before awaiting any
  // fingerprint, and retire links that no longer have a visible target.
  function refreshRows(visible) {
    const {threads} = getView();
    const remaining = new Map();
    for (const row of records.children) {
      if (row.id) remaining.set(row.id.slice('round-'.length), row);
    }
    for (const record of visible) {
      if (!remaining.size) break;
      const row = remaining.get(record.key);
      // The disclosure and navigation callback belong to the pair, not
      // just the message or proposal ID. Retire a reparented row now.
      if (!row || row.dataset.thread !== threads[record.index].id) continue;
      describeRow(row, record);
      remaining.delete(record.key);
    }
    for (const row of remaining.values()) {
      if (row.contains(document.activeElement)) records.focus({preventScroll: true});
      row.remove();
    }
  }

  function renderRecords(fresh, changed) {
    const summary = records.firstElementChild ?? element('p');
    const counts = `Since your pass: ${fresh.length} new, ${changed.length} changed discussion records.`;
    if (summary.textContent !== counts) summary.textContent = counts;
    const rows = [summary];
    const view = getView();
    for (const [kind, items] of [['New', fresh], ['Changed', changed]]) {
      for (const [index, record] of items.entries()) {
        const thread = view.threads[record.index].id;
        const message = record.message?.id;
        const suggestion = record.suggestion?.id;
        const type = message ? 'message' : suggestion ? 'suggestion' : 'thread';
        const id = message ?? suggestion ?? thread;
        const target = `${type}-${id}`;
        if (index < 50) {
          const key = `round-${record.key}`;
          let row = document.getElementById(key);
          if (!row) {
            row = element('div');
            row.id = key;
            row.dataset.thread = thread;
            row.dataset.kind = kind;
            const item = element('button');
            item.dataset.target = target;
            item.onclick = () => navigate(thread, message, suggestion);
            row.append(item, reviewDetails('Record details', element('p')));
            describeRow(row, record);
          }
          rows.push(row);
        }
        const card = document.getElementById(target);
        const host = type === 'thread' ? card?.querySelector('header') : card;
        host?.append(element('span', `${kind} since your pass`, 'since'));
      }
      if (items.length > 50) rows.push(element('p', `${items.length - 50} more ${kind.toLowerCase()} records are marked on their threads.`));
    }

    // Never detach a surviving focused button. Reconcile around that node
    // even if another thread's new messages changed its place in the list.
    const focused = document.activeElement.closest('#round-records > div');
    if (focused && !rows.includes(focused)) records.focus({preventScroll: true});
    for (const [index, row] of rows.entries()) {
      const current = records.children[index];
      if (row === current) continue;
      if (row === focused) {
        while (records.children[index] !== row) records.children[index].remove();
      } else records.insertBefore(row, current ?? null);
    }
    while (records.childElementCount > rows.length) records.lastElementChild.remove();
  }

  async function classify() {
    if (!pass || !crypto.subtle) return;
    const current = ++generation;
    const visible = visibleRecords(getView());
    refreshRows(visible);
    const listed = await fingerprints(visible);
    if (current !== generation || !pass) return;
    const fresh = [], changed = [];
    for (const record of listed) {
      if (pass.states.has(record.fingerprint)) continue;
      (pass.ids.has(record.id) ? changed : fresh).push(record);
    }
    preserveFocus(() => renderRecords(fresh, changed));
  }

  markButton.onclick = async () => {
    const view = getView();
    if (!view || !crypto.subtle) return;
    const inspected = currentScope();
    const current = ++generation;
    const bytes = getSource().slice();
    // Keep the rendered geometry of the inspected revision (offsets only),
    // so removed text can later be shown as its own rendered runs.
    const blocks = new Map();
    const geometry = getRuns().filter(run => !run.span.closest('[data-ghost]')).map(run => {
      const block = topLevel(article, run.span);
      if (!blocks.has(block)) blocks.set(block, blocks.size);
      return {start: run.start, end: run.end, block: blocks.get(block),
        code: !!run.span.closest('pre'), diagram: !!run.span.closest('.document-diagram'),
        heading: !!run.span.closest('h1,h2,h3,h4,h5,h6')};
    });
    const listed = await fingerprints(visibleRecords(view));
    if (current !== generation) return;
    if (getView()?.revision !== view.revision || !sameScope(currentScope(), inspected)) {
      return notify('The review changed while marking. Inspect it and mark again.');
    }
    // Replacing a pass collapses its revision details above Mark reviewed.
    // Anchor that layout change now, separately from the later record update.
    preserveFocus(() => {
      discard();
      pass = {
        markdown: bytes, revision: view.revision, origin: location.origin, lifetime: 'page', runs: geometry,
        headings: view.headings,
        ids: new Set(listed.map(r => r.id)), states: new Set(listed.map(r => r.fingerprint))
      };
      scope = inspected;
      baseline = 'available';
      status.textContent = 'Marked reviewed in this page. Nothing was sent or recorded in the review.';
      render();
    });
    await classify();
  };

  // Ordered, classified changes between the pass and the displayed source.
  function compute() {
    const view = getView();
    const current = getSource();
    const edits = inlineEdits(pass.markdown, current);
    const images = compareImages(view, current);
    if (!edits.length) return {revision: view.revision, items: [], images};
    const before = sourceLocations(pass.markdown, pass.headings), after = sourceLocations(current, view.headings);
    const runs = getRuns();
    const items = edits.map((edit, index) => {
      const placement = !edit.coarse && locate(edit, runs, current);
      const type = edit.coarse ? 'coarse' : placement ? edit.kind : 'source';
      const where = `before ${before(edit.before)} · current ${after(edit.after)}`;
      const text = edit.kind === 'removed' ? excerpt(pass.markdown, edit.before) : excerpt(current, edit.after);
      return {edit, type, index, placement, label: `Change ${index + 1}: ${labels[type]} · ${where}${text ? ` · “${text}”` : ''}`};
    });
    return {revision: view.revision, items, images};
  }

  // A live pass holds no image evidence, and launch grants cannot reveal an
  // image changed on disk. Say so instead of claiming images are unchanged.
  function compareImages(view, current) {
    const referenced = /!\[|<img\b/i;
    const any = (view.artifacts ?? []).some(entry => entry.kind === 'image') ||
      referenced.test(decoder.decode(current)) || referenced.test(decoder.decode(pass.markdown));
    return any ? ['Image evidence unavailable: images are not verified against this pass. ' +
      'Only Markdown changes to image references appear as source changes.'] : null;
  }

  function runAfter(runs, point) {
    let lo = 0, hi = runs.length;
    while (lo < hi) {
      const mid = (lo + hi) >> 1;
      if (runs[mid].end <= point) lo = mid + 1;
      else hi = mid;
    }
    return lo;
  }

  // Line breaks and the marker before a rendered heading aren't text
  // runs. Other gaps may hide destinations, entities or generated content.
  function layoutGap(bytes, from, to, next) {
    if (from === to) return true;
    const gap = decoder.decode(bytes.subarray(from, to));
    if (/^[ \t\r\n]*$/.test(gap)) return true;
    return (next?.heading || next?.span?.closest('h1,h2,h3,h4,h5,h6')) && /^[ \t\r\n]*#{1,6}[ \t]+$/.test(gap);
  }

  function mapped(runs, bytes, {start, end}, replacement) {
    if (!runs) return;
    const first = runAfter(runs, start);
    let i = first, from = start, text = '';
    for (; i < runs.length && runs[i].start < end; i++) {
      const run = runs[i];
      if (run.diagram || run.span?.closest('.document-diagram')) return;
      if (from < run.start && !layoutGap(bytes, from, run.start, run)) return;
      // Fenced code preserves spaces and tabs in mapped spans. They don't
      // establish a visible edit, even around otherwise unchanged words.
      if (replacement || !text) {
        const part = bytes.subarray(Math.max(start, run.start), Math.min(end, run.end));
        text += decoder.decode(part).replace(/\p{White_Space}+/gu, '');
      }
      from = run.end;
    }
    if (!text || (from < end && !layoutGap(bytes, from, end))) return;
    return {first, limit: i, text};
  }

  // Locate the edit before splitting any runs. Saved passes have no old
  // preview geometry: never use raw Markdown as if it were rendered text.
  function locate(edit, runs, source) {
    const replacement = edit.kind === 'changed';
    const before = edit.kind !== 'added' && mapped(pass.runs, pass.markdown, edit.before, replacement);
    if (edit.kind !== 'added' && !before) return;
    const old = before && {first: before.first, limit: before.limit};
    const p = edit.after.start;
    if (edit.kind !== 'removed') {
      const shown = mapped(runs, source, edit.after, replacement);
      if (shown && (!replacement || shown.text !== before.text)) return {old, point: Math.max(p, runs[shown.first].start)};
      return;
    }

    const i = runAfter(runs, p);
    const next = runs[i], previous = runs[i - 1];
    const multiline = pass.markdown.subarray(edit.before.start, edit.before.end).includes(10);
    // A removed paragraph or section goes between blocks, never before
    // the containing block of an interior line (notably in fenced code).
    const wholeLine = !p || source[p - 1] === 10;
    const code = pass.runs[old.first].code;
    if (!source.length || (p === source.length && !code && (multiline || wholeLine))) {
      return {old, append: true, block: true};
    }
    if (multiline && wholeLine && !code) {
      if (next && p <= next.start && layoutGap(source, p, next.start, next)) {
        const block = topLevel(article, next.span);
        if (block && (!previous || topLevel(article, previous.span) !== block) &&
            !next.span.closest('pre, .document-diagram')) {
          return {old, point: next.start, block: true};
        }
      }
    }
    if (next && next.start <= p && !next.span.closest('.document-diagram')) return {old, point: p};
    if (previous?.end === p && !previous.span.closest('.document-diagram')) return {old, point: p, after: true};
  }

  // Only mapped old runs supply removed text. Keep literal code lines,
  // including the line break before the next surviving line.
  function ghostText(edit, {old, block}) {
    const {start, end} = edit.before;
    const bytes = pass.markdown;
    const parts = [];
    let previous;
    for (let i = old.first; i < old.limit; i++) {
      const run = pass.runs[i];
      const from = Math.max(start, run.start), to = Math.min(end, run.end);
      if (run.code && (!previous || previous.block === run.block)) {
        const gap = bytes.subarray(previous?.end ?? start, from);
        if (gap.length) parts.push(decoder.decode(gap).replace(/[^\n]/g, ''));
      } else if (previous && bytes.subarray(previous.end, run.start).includes(10)) {
        if (block && previous.block !== run.block) parts.push(null);
        else parts.push(' ');
      }
      parts.push(decoder.decode(bytes.subarray(from, to)));
      previous = run;
    }
    if (previous.code && previous.end < end) parts.push(decoder.decode(bytes.subarray(previous.end, end)).replace(/[^\n]/g, ''));
    return parts;
  }

  function ghost(item) {
    const {edit, index} = item;
    const label = edit.kind === 'changed' ? 'Changed from' : edit.kind === 'removed' ? 'Removed' : 'Added';
    if (edit.kind === 'added') {
      const tag = element('span', 'Added', 'ghost ghost-tag');
      tag.dataset.ghost = 'added';
      tag.dataset.change = index;
      tag.inert = true;
      return tag;
    }
    const {block} = item.placement;
    const parts = ghostText(edit, item.placement);
    const container = element(block ? 'div' : 'span', '', `ghost ghost-${edit.kind}${block ? ' ghost-block' : ''}`);
    container.dataset.ghost = edit.kind;
    container.dataset.change = index;
    container.inert = true;
    container.append(element('span', label, 'ghost-label'));
    const removed = element('del');
    if (block) {
      let paragraph = element('p');
      for (const part of parts) {
        if (part === null) {
          removed.append(paragraph);
          paragraph = element('p');
        } else paragraph.append(part);
      }
      removed.append(paragraph);
    } else removed.append(parts.join(''));
    container.append(removed);
    return container;
  }

  // Split exact runs at insertion points so ghosts sit between them. Each
  // piece keeps its exact byte start, so selections map to the same bytes.
  function decorate() {
    if (!comparison) return;
    const runs = getRuns();
    const source = getSource();
    const rendered = comparison.items.filter(item => item.placement);
    const cuts = new Map();
    for (const {placement} of rendered) {
      if (placement.append || placement.after) continue;
      const p = placement.point;
      const run = runs[runAfter(runs, p)];
      if (run.start < p) {
        if (!cuts.has(run)) cuts.set(run, new Set());
        cuts.get(run).add(p);
      }
    }
    const splits = [];
    for (const [run, points] of cuts) {
      const offsets = [run.start, ...[...points].sort((a, b) => a - b), run.end];
      const pieces = [];
      for (let i = 0; i + 1 < offsets.length; i++) {
        const piece = run.span.cloneNode(false);
        piece.dataset.start = offsets[i];
        piece.textContent = decoder.decode(source.subarray(offsets[i], offsets[i + 1]));
        pieces.push(piece);
      }
      run.span.replaceWith(...pieces);
      splits.push({original: run.span, pieces});
    }
    collectRuns();
    const split = getRuns();
    const ghosts = [];
    for (const item of rendered) {
      const {point, append, block, after} = item.placement;
      const node = ghost(item);
      if (append) article.append(node);
      else {
        const i = runAfter(split, point);
        if (after) split[i - 1].span.after(node);
        else if (block) topLevel(article, split[i].span).before(node);
        else split[i].span.before(node);
      }
      item.node = node;
      ghosts.push(node);
    }
    decoration = {splits, ghosts};
    highlight();
    remark();
  }

  function undecorate() {
    if (!decoration) return;
    for (const node of decoration.ghosts) node.remove();
    for (const {original, pieces} of decoration.splits) {
      if (!pieces[0].isConnected) continue;
      pieces[0].replaceWith(original);
      for (const piece of pieces.slice(1)) piece.remove();
    }
    decoration = null;
    CSS.highlights?.delete('change');
    CSS.highlights?.delete('change-active');
    collectRuns();
    remark();
  }

  function highlight() {
    const ranges = [];
    for (const item of comparison?.items ?? []) {
      if (!item.placement || item.edit.kind === 'removed') continue;
      item.range = project(item.edit.after);
      if (item.range) ranges.push(item.range);
    }
    mark('change', ranges);
    const current = comparison?.items[active];
    mark('change-active', current?.range ? [current.range] : []);
  }

  // Keep the reading position across views: the first visible exact run.
  function anchor(leavingComparison) {
    const top = Math.max(0, $('.bar').getBoundingClientRect().bottom);
    const bounds = article.getBoundingClientRect();
    if (bounds.bottom <= top || bounds.top >= innerHeight) return;
    for (const {span, start} of getRuns() ?? []) {
      const rect = span.getBoundingClientRect();
      if (rect.top >= innerHeight) break;
      if (rect.height && rect.bottom > top) return {span, start, top: rect.top};
    }
    // A long deletion or replacement can fill the screen with old text.
    // Use the visible change, not an index selection left behind by scrolling.
    if (leavingComparison && decoration) {
      for (const node of decoration.ghosts) {
        if (node.dataset.ghost === 'added') continue;
        const rect = node.getBoundingClientRect();
        if (rect.height && rect.bottom > top && rect.top < innerHeight) {
          return {change: comparison.items[node.dataset.change]};
        }
      }
    }
  }

  function restorePosition(position) {
    if (!position) return;
    if (position.change) return revealCurrent(position.change);
    // A run that began at a change may now be mid-paragraph.
    const {span, start, top} = position;
    const target = span.isConnected ? span : project({start, end: start});
    const rect = target?.getBoundingClientRect();
    if (rect?.height) window.scrollBy(0, rect.top - top);
  }

  function showIndex() {
    list.replaceChildren();
    for (const item of comparison.items) {
      const row = element('li');
      row.dataset.change = item.index;
      const go = element('button', item.label, 'change-item');
      go.onclick = () => focusChange(item.index);
      if (item.index === active) go.setAttribute('aria-current', 'true');
      const source = element('button', `Source of change ${item.index + 1}`);
      source.setAttribute('aria-haspopup', 'dialog');
      source.onclick = () => showSource(item.index);
      row.append(go, source);
      list.append(row);
    }
    imageNote.replaceChildren();
    imageNote.hidden = !comparison.images;
    for (const line of comparison.images ?? []) imageNote.append(element('p', line));
  }

  function compare() {
    undecorate();
    comparison = compute();
    mode = 'compare';
    if (active >= comparison.items.length) active = -1;
    decorate();
    showIndex();
    const count = comparison.items.length;
    status.textContent = !count ? 'No source changes since your pass. Discussion changes are listed below.' :
      `${count} source change${count === 1 ? '' : 's'} since your pass. Removed text in the preview cannot be selected.`;
    render();
  }

  function full() {
    undecorate();
    mode = pass ? 'full' : mode;
    if (mode === 'outdated') mode = 'full';
    status.textContent = pass ? 'Showing the full current document.' : '';
    render();
  }

  function switchView(show, fromCommand) {
    if (show === compare && !pass) return;
    const item = mode === 'compare' && comparison.items[active];
    // Commands toggle the view where the reader is, even after scrolling
    // away from a selected change. The panel buttons return to the selection.
    const visit = !fromCommand && show === full && item?.placement;
    const position = visit ? null : anchor(fromCommand && show === full);
    preserveFocus(show);
    if (visit) return revealCurrent(item, true);
    if (!fromCommand && show === compare && active >= 0) return focusChange(active);
    restorePosition(position);
    if (!fromCommand) return;
    const focused = document.activeElement;
    const {top, bottom} = focused.getBoundingClientRect();
    const edge = focused.closest('.bar') ? 0 : Math.max(0, $('.bar').getBoundingClientRect().bottom);
    if (focused === document.body || focused.disabled || bottom <= edge || top >= innerHeight) {
      (position ? article : reviewToolFocus.visible($('#commands'))).focus({preventScroll: true});
    }
  }

  function revealCurrent({edit, placement}, visit = false) {
    // An appended ghost was outside every source block. Its destination is
    // the end of the article, not a caret in the last surviving mapped run.
    if (placement.append) return article.scrollIntoView({block: 'end'});

    // Rejoining the split runs collapses their live DOM ranges. Project
    // the selected bytes again, not the paragraph containing the old range.
    const target = edit.kind === 'removed' ? {start: placement.point, end: placement.point} : edit.after;
    const range = project(target);
    if (!range) return;
    if (visit) revealHTMLAncestors(range.startContainer.parentElement);
    passage(range);
  }

  function focusChange(index) {
    if (!comparison?.items.length) return;
    clearMatch();
    active = (index + comparison.items.length) % comparison.items.length;
    const item = comparison.items[active];
    highlight();
    for (const row of list.querySelectorAll('[aria-current]')) row.removeAttribute('aria-current');
    const button = list.querySelector(`li[data-change="${active}"] .change-item`);
    button?.setAttribute('aria-current', 'true');
    status.textContent = item.label;
    const target = item.node || item.range?.startContainer.parentElement || button;
    // The index is the only destination for an unmapped edit. Keep its
    // source action reachable by Tab for mapped changes too.
    panel.open = true;
    if (target && target !== button) revealHTMLAncestors(target);
    target?.scrollIntoView({block: 'center'});
    button?.focus({preventScroll: true});
  }

  function step(delta) {
    if (mode !== 'compare' || !comparison?.items.length) return notify('Compare with your pass to move between changes.');
    focusChange(active < 0 ? (delta > 0 ? 0 : -1) : active + delta);
  }

  function showSource(index) {
    clearMatch();
    const item = comparison.items[index];
    const {edit} = item;
    active = index;
    const view = getView();
    $('#change-source-title').textContent = `Source of change ${index + 1}`;
    $('#change-source-note').textContent = `${labels[item.type]} · exact UTF-8 bytes on each side.` +
      (item.type === 'source' ? ' This change cannot be reliably placed in the preview.' : item.type === 'coarse' ? ' Alignment exceeded its bound, so this is one coarse replacement.' : '');
    fill($('#source-before'), $('#source-before-meta'), pass.markdown, edit.before, `Your pass · revision ${pass.revision}`, 'del');
    fill($('#source-after'), $('#source-after-meta'), getSource(), edit.after, `Current · revision ${view.revision}`, 'ins');
    sourceModal.show();
    $('#back-to-change').focus();
    // Measure after layout. Scroll only the two panes, not the dialog or
    // document. Center short edits and start tall replacements at the top.
    for (const pane of sourceDialog.querySelectorAll('pre')) {
      const mark = pane.firstElementChild.getBoundingClientRect();
      const box = pane.getBoundingClientRect();
      pane.scrollTop += mark.top - box.top - Math.max(0, (pane.clientHeight - mark.height) / 2);
      pane.scrollLeft += mark.left - box.left - Math.max(0, (pane.clientWidth - mark.width) / 2);
    }
  }

  function fill(pre, meta, bytes, {start, end}, title, tag) {
    let from = start, to = end;
    from = bytes.subarray(0, from).lastIndexOf(10) + 1;
    const close = bytes.indexOf(10, to);
    to = close < 0 ? bytes.length : close;
    meta.textContent = `${title} · bytes ${start}–${end} (end exclusive)${start === end ? ' · insertion point' : ''}`;
    const marked = element(tag, decoder.decode(bytes.subarray(start, end)));
    if (start === end) marked.textContent = '⁁';
    pre.replaceChildren(decoder.decode(bytes.subarray(from, start)), marked, decoder.decode(bytes.subarray(end, to)));
  }

  $('#back-to-change').onclick = () => {
    sourceModal.close();
    clearSource();
    if (mode === 'compare' && active >= 0) focusChange(active);
  };
  sourceDialog.oncancel = event => {
    event.preventDefault();
    $('#back-to-change').click();
  };

  for (const [button, show] of [[compareButton, compare], [fullButton, full], [update, compare]]) {
    button.onclick = () => switchView(show, false);
    room.passViews.set(button, () => switchView(show, true));
  }
  prevButton.onclick = () => step(-1);
  nextButton.onclick = () => step(1);
  forgetButton.onclick = async () => {
    const held = pass;
    if (!held) return;
    forgetButton.disabled = true;
    let note = 'Forgot the pass in this page.';
    // Remove a saved copy while its handle is still open.
    if (held.vault) {
      try {
        await held.vault.discard();
        note = 'Forgot the pass in this page and removed its saved copy.';
      } catch (error) {
        note = `Forgot the pass in this page. ${error.message}`;
      }
    }
    if (pass !== held) return;
    discard();
    status.textContent = note;
    render();
  };

  function subject() {
    return {review_id: scope.review_id, document_id: scope.document_id, author: scope.reviewer};
  }

  saveButton.onclick = () => {
    if (!pass) return;
    $('#pass-save-origin').textContent = `Address ${location.origin} · reviewer ${scope.reviewer}`;
    $('#pass-code-field').hidden = true;
    $('#pass-code').value = $('#pass-save-error').textContent = '';
    $('#pass-save-confirm').hidden = false;
    $('#pass-save-confirm').disabled = false;
    $('#pass-save-cancel').textContent = 'Cancel';
    saveModal.show();
  };
  $('#pass-save-cancel').onclick = () => {
    cancelPending();
    $('#pass-code').value = '';
    saveModal.close();
  };
  saveDialog.oncancel = event => {
    event.preventDefault();
    $('#pass-save-cancel').click();
  };
  $('#pass-save-confirm').onclick = async () => {
    const held = pass;
    if (!held || !scope.document_id || !sameScope(currentScope())) return;
    $('#pass-save-confirm').disabled = true;
    $('#pass-save-error').textContent = '';
    const record = {
      reviewer: scope.reviewer, document_id: scope.document_id, review_id: scope.review_id, origin: location.origin,
      saved_at: new Date().toISOString(), revision: held.revision, markdown: decoder.decode(held.markdown),
      headings: held.headings,
      ids: [...held.ids].sort(), states: [...held.states].sort()
    };
    const attempt = pending = new AbortController();
    try {
      const {code, vault} = await protectPass(subject(), record, attempt.signal);
      if (attempt.signal.aborted || pass !== held) return vault.close();
      pending = null;
      const previous = held.vault;
      held.vault = vault;
      held.lifetime = 'saved';
      held.savedAt = record.saved_at;
      $('#pass-code').value = code;
      $('#pass-code-field').hidden = false;
      $('#pass-save-confirm').hidden = true;
      $('#pass-save-cancel').textContent = 'Done';
      $('#pass-code').focus();
      $('#pass-code').select();
      render();
      // Only after the new copy is complete, retire the earlier one.
      if (previous) await previous.discard().catch(() => {});
    } catch (error) {
      if (attempt.signal.aborted || pass !== held) return;
      pending = null;
      $('#pass-save-confirm').disabled = false;
      $('#pass-save-error').textContent = error.message;
    }
  };

  restoreButton.onclick = () => {
    restored = null;
    $('#pass-restore-code').value = $('#pass-restore-error').textContent = '';
    $('#pass-restore-found').hidden = $('#pass-use').hidden = true;
    $('#pass-unlock').hidden = $('#pass-unlock').disabled = false;
    $('#pass-restore-code').readOnly = false;
    restoreModal.show();
    $('#pass-restore-code').focus();
  };
  $('#pass-restore-cancel').onclick = () => {
    cancelPending();
    restored?.vault.close();
    restored = null;
    $('#pass-restore-code').value = '';
    restoreModal.close();
  };
  restoreDialog.oncancel = event => {
    event.preventDefault();
    $('#pass-restore-cancel').click();
  };
  $('#pass-unlock').onclick = async () => {
    const view = getView();
    if (pass || !view?.document_id) return;
    const wanted = currentScope();
    const code = $('#pass-restore-code').value;
    $('#pass-unlock').disabled = true;
    $('#pass-restore-error').textContent = '';
    const attempt = pending = new AbortController();
    try {
      const saved = await unlockPass({review_id: wanted.review_id, document_id: view.document_id, author: wanted.reviewer},
        code, attempt.signal);
      if (attempt.signal.aborted || !sameScope(currentScope(), wanted)) return saved.vault.close();
      pending = null;
      restored = {...saved, scope: wanted};
      const {snapshot} = saved;
      $('#pass-restore-found').textContent = `Saved pass from ${snapshot.origin}, saved ${time.format(new Date(snapshot.saved_at))} ` +
        `for ${snapshot.reviewer}. Use it only if you recognize this address and time.`;
      $('#pass-restore-found').append(reviewDetails('Revision details', element('span', snapshot.revision)));
      $('#pass-restore-found').hidden = $('#pass-use').hidden = false;
      $('#pass-unlock').hidden = true;
      $('#pass-restore-code').readOnly = true;
      $('#pass-use').focus();
    } catch (error) {
      if (attempt.signal.aborted || !sameScope(currentScope(), wanted)) return;
      pending = null;
      // Report the failure without revealing whether any pass exists.
      baseline = 'unavailable';
      reason = 'The saved pass could not be restored.';
      $('#pass-restore-error').textContent = 'Could not restore a pass with this code for this reviewer and review at this address.';
      $('#pass-unlock').disabled = false;
      render();
    }
  };
  $('#pass-use').onclick = async () => {
    if (!restored || pass || !sameScope(currentScope(), restored.scope)) return $('#pass-restore-cancel').click();
    const {snapshot, vault} = restored;
    restored = null;
    pass = {
      markdown: encoder.encode(snapshot.markdown), revision: snapshot.revision, origin: snapshot.origin, lifetime: 'saved',
      headings: snapshot.headings,
      savedAt: snapshot.saved_at, runs: null, vault, ids: new Set(snapshot.ids), states: new Set(snapshot.states)
    };
    scope = currentScope();
    baseline = 'available';
    reason = '';
    mode = 'full';
    $('#pass-restore-code').value = '';
    restoreModal.close();
    status.textContent = 'Restored your saved pass. Nothing was sent or recorded in the review.';
    await classify();
    render();
  };

  return {
    // Called after every displayed snapshot, once the article reflects it.
    update(redrawn) {
      if (workspace) return;
      const view = getView();
      const now = currentScope();
      if (scope && !sameScope(now)) {
        const held = pass;
        discard();
        status.textContent = held ? 'Your pass ended because the reviewer, listener or review changed.' : '';
      }
      scope = now;
      if (!pass) return render();
      const outdated = mode === 'compare' && view.revision !== comparison?.revision;
      // Closing the source dialog restores focus to its index button.
      if (outdated) sourceModal.close();
      preserveFocus(() => {
        if (outdated || (mode === 'compare' && redrawn)) {
          // The article now shows only the newest revision. Never present the
          // earlier current side as today's source; recompute on request.
          decoration = null;
          if (outdated) {
            mode = 'outdated';
            clearSource();
            status.textContent = 'Comparison outdated: the document changed. Update comparison to compare with the newest revision.';
            CSS.highlights?.delete('change');
            CSS.highlights?.delete('change-active');
          } else {
            decorate();
          }
        }
        classify();
        render();
      });
    },
    authorChanged() {
      const now = currentScope();
      if (scope && !sameScope(now)) {
        const held = pass;
        discard();
        status.textContent = held ? 'Your pass ended because the reviewer changed.' : '';
        render();
      }
      scope = now;
    },
    listenerChanged() {
      if (workspace) return;
      detached = true;
      discard();
      status.textContent = 'Your pass ended because the listener changed.';
      render();
    },
    accessLost() {
      if (workspace || detached) return;
      detached = true;
      const held = !!pass;
      discard();
      if (held) status.textContent = 'Your pass ended because this review is no longer available to you.';
      render();
    },
    // A retry may authorize exactly the same snapshot without redrawing.
    accessRestored() {
      if (!detached) return;
      detached = false;
      status.textContent = '';
      render();
    },
    clear() {
      discard();
      scope = null;
      panel.open = false;
      panel.hidden = true;
    },
    removedIn(range) {
      return !!decoration && decoration.ghosts.some(node => node.dataset.ghost !== 'added' && range.intersectsNode(node));
    },
    ghosts: () => decoration?.ghosts ?? [],
    step
  };
}
