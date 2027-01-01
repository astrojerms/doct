import {createArtifacts, originalSourceRange, targetLabel} from './artifacts.js';
import {appendThreadTarget, createCollaboration} from './collaboration.js';
import {nonblank} from './conversation.js';
import {createDrafts} from './drafts.js';
import {createPlacement} from './placement.js';
import {createPresence} from './presence.js';
import {createPresentation} from './presentation.js';
import {answerDetails, answerSummary, answerText, answerWarning, checkQuestions, createQuestions, documentText, sameAnswerEvidence} from './questions.js';
import {createReader, isHTML, revealPassage} from './reader.js';
import {createRoom, firstFragment, firstVisibleFragment} from './room.js';
import {createRounds} from './rounds.js';
import {createWorkspace} from './workspace.js';

const $ = selector => document.querySelector(selector);
const article = $('#document');
const tools = $('#tools');
const composer = $('#composer');
const composerTarget = $('#composer-target');
const composerDetails = composer.querySelector('.selection-details');
const message = $('#message');
const author = $('#author');
const dialog = $('#action');
const linkField = $('#message-link');
const trash = $('#trash');
const compact = matchMedia('(max-width: 850px)');
const touchOnly = matchMedia('(hover: none)');
const shared = location.protocol === 'https:';
const login = $('#login');
const token = $('#token');
const reviewNav = $('#review-nav');
const reviewTools = $('#review-tools');
const toolsTrigger = reviewTools.querySelector('summary');

function setupReviewTools() {
  const utilities = reviewNav.querySelector('.review-utilities');
  const secondary = reviewNav.querySelector('.review-secondary');
  const activity = $('#review-activity');
  const outline = $('#outline');
  const comments = $('#toggle-threads');
  const panel = reviewTools.querySelector('.bar-popover');
  const labeled = matchMedia('(max-width: 850px), (hover: none)');
  const fitted = matchMedia('(max-width: 1200px)');
  const tip = $('.bar-tooltip');
  const tipLabel = tip.querySelector('span');
  const tipKey = tip.querySelector('kbd');
  const commandKey = /Mac|iPhone|iPad/.test(navigator.platform) ? '⌘ K' : 'Ctrl+K';
  let mode, anchor, delay, activatedTool;

  function hideTip() {
    clearTimeout(delay);
    anchor = null;
    tip.hidden = true;
  }

  function placeTip() {
    const visual = window.visualViewport;
    const left = visual?.offsetLeft ?? 0;
    const top = visual?.offsetTop ?? 0;
    const width = visual?.width ?? document.documentElement.clientWidth;
    const bottom = top + (visual?.height ?? innerHeight);
    const button = anchor.getBoundingClientRect();
    const gap = 6;
    tip.style.maxWidth = `${width - 2 * gap}px`;
    const {offsetWidth: w, offsetHeight: h} = tip;
    const above = button.bottom + gap + h > bottom - gap;
    const y = above ? button.top - gap - h : button.bottom + gap;
    if (y < top + gap) return hideTip();
    const x = (button.left + button.right - w) / 2;
    tip.classList.toggle('above', above);
    tip.style.left = `${Math.max(left + gap, Math.min(x, left + width - w - gap))}px`;
    tip.style.top = `${y}px`;
  }

  function showTip(button, immediately) {
    if (anchor === button && !tip.hidden) return;
    hideTip();
    anchor = button;
    const reveal = () => {
      if (!button.getClientRects().length || $('dialog[open]')) return hideTip();
      tipLabel.textContent = button.getAttribute('aria-label');
      const shortcut = button.id === 'commands' ? commandKey : button.getAttribute('aria-keyshortcuts');
      tipKey.textContent = shortcut || '';
      tipKey.hidden = !shortcut;
      tip.hidden = false;
      placeTip();
    };
    if (immediately) reveal();
    else delay = setTimeout(reveal, 300);
  }

  function visibleOpener(control) {
    if (control === toolsTrigger && !toolsTrigger.getClientRects().length) return utilities.firstElementChild;
    return reviewTools.contains(control) ? toolsTrigger : control;
  }

  function resolveOpener(control) {
    // The viewport can change before its media-query event is delivered.
    arrange();
    return visibleOpener(control);
  }

  function arrange() {
    const next = document.body.classList.contains('html-presentation') ? 'presentation' :
      labeled.matches ? 'labeled' : fitted.matches ? 'fitted' : 'full';
    if (next === mode) return;
    mode = next;
    hideTip();
    const focus = document.activeElement;
    reviewTools.open = false;
    // Move the actual controls, including their state and registered handlers.
    if (mode === 'presentation') {
      reviewTools.before(outline, comments);
      panel.append(utilities, secondary, activity);
    } else {
      if (outline.parentElement !== utilities) {
        $('#search').after(outline);
        secondary.append(comments);
      }
      reviewTools.before(utilities, secondary, activity);
      if (mode === 'labeled') panel.append(utilities, secondary, activity);
      else if (mode === 'fitted') panel.append(secondary);
    }
    if (!reviewNav.contains(focus)) return;
    const target = visibleOpener(focus);
    if (target.getClientRects().length) target.focus({preventScroll: true});
  }

  for (const media of [labeled, fitted]) media.addEventListener('change', arrange);
  arrange();

  reviewNav.addEventListener('click', event => {
    const button = event.target.closest('button');
    if (!button) return;
    hideTip();
    if (reviewTools.open && panel.contains(button) && !button.closest('.identity')) {
      activatedTool = button;
      reviewTools.open = false;
      // Give the native dialog a visible opener without losing the chosen tool.
      toolsTrigger.focus({preventScroll: true});
    }
  }, true);

  reviewNav.addEventListener('click', () => { activatedTool = null; });

  function closeOutside(event) {
    if (!reviewTools.open || reviewTools.contains(event.target) || event.target.closest('dialog[open]')) return;
    const activeInside = panel.contains(document.activeElement);
    reviewTools.open = false;
    if (activeInside) toolsTrigger.focus({preventScroll: true});
  }
  document.addEventListener('pointerdown', closeOutside);
  document.addEventListener('focusin', closeOutside);
  document.addEventListener('keydown', event => {
    if (event.key !== 'Escape' || event.isComposing || $('dialog[open]')) return;
    if (reviewTools.open || !tip.hidden) {
      event.preventDefault();
      event.stopPropagation();
    }
    if (reviewTools.open) {
      reviewTools.open = false;
      toolsTrigger.focus({preventScroll: true});
    }
    hideTip();
  }, true);

  function utility(target) {
    if (mode !== 'labeled' && mode !== 'presentation') return target.closest('.review-utilities button');
  }

  utilities.addEventListener('pointerover', event => {
    if (event.pointerType === 'touch') return;
    const button = utility(event.target);
    if (button && !button.contains(event.relatedTarget) && !tip.contains(event.relatedTarget)) showTip(button, false);
  });
  function leaveTip(event) {
    if (!anchor || anchor.contains(event.relatedTarget) || tip.contains(event.relatedTarget) ||
        anchor.matches(':focus-visible')) return;
    hideTip();
  }
  utilities.addEventListener('pointerout', leaveTip);
  tip.addEventListener('pointerout', leaveTip);
  utilities.addEventListener('focusin', event => {
    const button = utility(event.target);
    if (button?.matches(':focus-visible')) showTip(button, true);
  });
  utilities.addEventListener('focusout', event => {
    if (anchor === event.target && !anchor.matches(':hover') && !tip.matches(':hover')) hideTip();
  });
  function reposition() {
    if (!tip.hidden) placeTip();
  }
  window.addEventListener('scroll', reposition, {passive: true});
  window.addEventListener('resize', reposition);
  window.visualViewport?.addEventListener('resize', reposition);
  window.visualViewport?.addEventListener('scroll', reposition);

  let focusGeneration = 0;
  const changedFocus = () => { focusGeneration++; };
  document.addEventListener('focusin', changedFocus, true);
  const disclosure = new MutationObserver(changedFocus);
  disclosure.observe(reviewTools, {attributeFilter: ['open']});

  return {
    generation() {
      // Include native summary toggles whose observer callback hasn't run yet.
      if (disclosure.takeRecords().length) changedFocus();
      return focusGeneration;
    },
    opener(focused) {
      const control = focused === toolsTrigger && activatedTool || focused;
      if (focused === toolsTrigger || (reviewNav.contains(focused) && focused.matches('button[aria-haspopup="dialog"]'))) {
        return () => resolveOpener(control);
      }
    },
    arrange, visible: resolveOpener
  };
}
const reviewToolFocus = setupReviewTools();
const permissions = {
  reader: 'Read only. You can view the document and its discussion, but cannot post or change threads.',
  commenter: 'You can highlight, comment, reply, manage your own ordinary messages, suggest edits and answer requests addressed to you.',
  editor: 'You can post, moderate discussions, assign reviewers, request and answer reviews, suggest edits and reject proposals.'
};
const protectedReview = () => shared && !!view?.presentation;
const canEdit = () => !shared || (!protectedReview() && view?.actor.role === 'editor');
const canComment = () => canEdit() || (!protectedReview() && view?.actor.role === 'commenter');
const canCompose = () => canComment() || (protectedReview() && view.actor.role === 'commenter' && presentation?.accepting);

let view, selected, moving, draft, presentation, searchHit, draftMatch;
let unconfirmed;
let saving = false, synced = false, submitted = false;

function notify(text) {
  $('#notice span').textContent = text;
  $('#notice').hidden = !text;
}
$('#notice button').onclick = () => notify('');

// This is a display preference for this open origin, never an identity.
if (!shared) {
  const key = 'doct.author';
  const clear = $('#clear-name');
  try {
    const name = localStorage.getItem(key);
    if (name) {
      author.value = name;
      clear.disabled = false;
    }
  } catch {
    $('#save-name').disabled = true;
    $('#save-name').title = 'Browser storage is unavailable.';
  }
  $('#save-name').onclick = () => {
    if (oversizedAuthor(author.value)) return;
    if (!nonblank(author.value)) {
      notify('Enter a display name before saving.');
      return room.focusReviewer();
    }
    try {
      localStorage.setItem(key, author.value);
      clear.disabled = false;
      notify('Display name saved in this browser for this address.');
    } catch {
      notify('Could not save your display name. Check browser storage permissions.');
    }
  };
  clear.onclick = () => {
    if (presentation && !presentation.allowRename()) return;
    try {
      localStorage.removeItem(key);
      author.value = 'local';
      author.oninput();
      clear.disabled = true;
      author.focus();
      notify('Saved display name cleared.');
    } catch {
      notify('Could not clear your display name. Check browser storage permissions.');
    }
  };
}

// Only the renderer's exact text runs carry a source coordinate. DOM offsets
// count UTF-16 units within that node, not characters in flattened prose.
const encoder = new TextEncoder();
const decoder = new TextDecoder('utf-8', {ignoreBOM: true});
const graphemes = new Intl.Segmenter(undefined, {granularity: 'grapheme'});
let source, sourceRuns, runs, placementText;
// Count Unicode characters, not UTF-8 bytes. Cache sparse checkpoints so
// repeated selections in a long document don't each scan from the start.
const positions = [];
function position(start) {
  if (!Number.isSafeInteger(start) || start < 0 || start > source.length) return 'Location unavailable';
  const stride = 4096;
  const block = Math.min(Math.floor(start / stride), positions.length);
  let {line, column} = positions[block - 1] || {line: 1, column: 1};
  for (let i = block * stride; i < start; i++) {
    if (source[i] === 10) {
      line++;
      column = 1;
    } else if ((source[i] & 0xc0) !== 0x80) column++;
    if ((i + 1) % stride === 0) positions.push({line, column});
  }
  return `Line ${line}, column ${column}`;
}

function renderDocument(markdown, html, bytes) {
  source = bytes ?? encoder.encode(markdown);
  positions.length = 0;
  // Only the server's passive document renderer supplies coordinate runs.
  article.innerHTML = html || '';
  prepareDiagrams(article);
  collectRuns();
  sourceRuns = runs;
}

// Comparison splits exact runs around inert removed text. Each piece keeps
// its own byte start, so every selection still maps to current bytes.
function collectRuns() {
  runs = [];
  for (const span of article.querySelectorAll('span[data-start]')) {
    // HTML parsers can split a long run into adjacent text nodes. Join them
    // before measuring bytes or testing grapheme boundaries in either direction.
    span.normalize();
    const node = span.firstChild;
    if (node?.nodeType !== Node.TEXT_NODE || node.nextSibling) continue;
    const text = node.data;
    const start = Number(span.dataset.start);
    runs.push({span, node, text, start, end: start + encoder.encode(text).length});
  }
}

function intact({span, node, text}) {
  return article.contains(span) && span.firstChild === node && !node.nextSibling && node.data === text;
}

function boundary(text, offset) {
  return offset === 0 || offset === text.length || graphemes.segment(text).containing(offset).index === offset;
}

function byteOffset(node, offset) {
  const span = node.nodeType === Node.TEXT_NODE ? node.parentElement : node;
  const start = Number(span?.dataset?.start);
  if (!Number.isInteger(start)) return;
  const run = runs[runAfter(start)];
  if (run?.start !== start || run.span !== span || !intact(run)) return;
  // Element offsets count children, not UTF-16 units.
  if (offset === 0) return run.start;
  if (node === span || offset === run.text.length) return run.end;
  if (!boundary(run.text, offset)) return;
  return run.start + encoder.encode(run.text.slice(0, offset)).length;
}

function selection(range) {
  // A drag across old words is ambiguous. An Added label is not.
  if (rounds.removedIn(range)) return;
  return mappedSelection(range);
}

function mappedSelection(range) {
  const start = byteOffset(range.startContainer, range.startOffset);
  const end = byteOffset(range.endContainer, range.endOffset);
  if (0 <= start && start < end && end <= source.length && runs[runAfter(start)]?.start < end) {
    const quote = decoder.decode(source.subarray(start, end));
    return {start, quote, revision: view.revision};
  }
}

// Find the first run ending after a byte offset. A CLI quote can start or
// end in invisible syntax, so clip projection to the runs it intersects.
function runAfter(offset, mapped = runs) {
  let lo = 0, hi = mapped.length;
  while (lo < hi) {
    const mid = Math.floor((lo + hi) / 2);
    if (mapped[mid].end <= offset) lo = mid + 1;
    else hi = mid;
  }
  return lo;
}

function project({start, end}, complete = false) {
  const index = runAfter(start);
  const first = runs[index];
  // A deletion leaves a caret, possibly at the very end of a run.
  if (start === end) {
    const run = first?.start <= start ? first : runs[index - 1];
    if (run && start <= run.end) return mappedRange(run, run, start, end);
    return;
  }
  if (!first || first.start >= end) return;
  let i = runAfter(end - 1);
  if (!runs[i] || runs[i].start >= end) i--;
  const last = runs[i];
  // Evidence must include even the hidden syntax between visible endpoints.
  if (complete) {
    if (first.start > start || last.end < end) return;
    for (let j = index; j < i; j++) {
      if (runs[j].end !== runs[j + 1].start) return;
    }
  }
  return mappedRange(first, last, Math.max(start, first.start), Math.min(end, last.end));
}

// Inline HTML may leave gaps in the source mapping. Both visible endpoints
// must still equal the byte boundaries of the exact quoted span.
function projectHTMLPassage(span) {
  const range = project(span);
  if (range && byteOffset(range.startContainer, range.startOffset) === span.start &&
      byteOffset(range.endContainer, range.endOffset) === span.end) return range;
}

// Validate saved bytes against the original renderer runs, never a drag
// through the decorated DOM. Endpoints may include a syntax gap, but the
// selection must also contain current text. Its live projection can change.
function restoreSelection(start, end, quote) {
  const first = sourceRuns[runAfter(start - 1, sourceRuns)];
  const last = sourceRuns[runAfter(end - 1, sourceRuns)];
  if (!first || start < first.start || !last || end < last.start ||
      !(sourceRuns[runAfter(start, sourceRuns)]?.start < end) ||
      decoder.decode(source.subarray(start, end)) !== quote ||
      !boundary(first.text, domOffset(first, start)) || !boundary(last.text, domOffset(last, end))) return;
  return {range: project({start, end})};
}

function domOffset(run, byte) {
  if (byte === run.start) return 0;
  if (byte === run.end) return run.text.length;
  return decoder.decode(source.subarray(run.start, byte)).length;
}

function mappedRange(first, last, start, end) {
  if (!intact(first) || (last !== first && !intact(last))) return;
  const from = domOffset(first, start);
  const to = domOffset(last, end);
  if (!boundary(first.node.data, from) || !boundary(last.node.data, to)) return;
  const range = new Range();
  range.setStart(first.node, from);
  range.setEnd(last.node, to);
  return range;
}

function mark(name, ranges) {
  if (!CSS.highlights) return;
  const highlight = new Highlight();
  if (name === 'draft') highlight.priority = 1;
  if (name === 'match') highlight.priority = 2;
  // A highlight, unlike a drag, can cross a comparison annotation. Paint
  // only the current pieces without changing the range used for navigation.
  const ghosts = rounds.ghosts();
  for (const range of ranges) {
    let piece = range;
    if (range.startContainer !== range.endContainer) for (const node of ghosts) {
      if (!range.intersectsNode(node)) continue;
      const before = piece.cloneRange();
      before.setEndBefore(node);
      highlight.add(before);
      if (piece === range) piece = range.cloneRange();
      piece.setStartAfter(node);
    }
    highlight.add(piece);
  }
  CSS.highlights.set(name, highlight);
}

function showTools(event) {
  if (!view || (!workspace && !canCompose())) return;
  const native = getSelection();
  const range = native.rangeCount && native.getRangeAt(0);
  const inDocument = range && !native.isCollapsed && range.intersectsNode(article);
  selected = inDocument && native.rangeCount === 1 && selection(range);
  if (inDocument || moving) searchHit = null;
  const replacing = (draft?.op === 'comment' && !draft.target) || presentation?.reselectingText;
  const comment = canCompose() && !moving && !draft?.target && !presentation?.reselectingTarget &&
    (!draft || replacing) && (!presentation || presentation.accepting);
  const match = searchHit && comment;
  tools.hidden = !inDocument && !moving && !match;
  if (tools.hidden) return;
  $('#guidance').textContent = selected || match ? '' : inDocument ?
    'Cannot use this selection. Start and end in mapped text.' : 'Select a new passage, then choose Attach here.';
  $('#comment').hidden = !selected || !comment || replacing;
  $('#comment-match').hidden = !match;
  if (match) $('#comment-match').textContent = replacing ? 'Use match' : 'Comment on match';
  $('#highlight').hidden = !selected || moving || !canComment();
  $('#copy-passage').hidden = $('#bookmark-passage').hidden = !workspace || !selected || moving;
  $('#use').hidden = !selected || !comment || !replacing;
  $('#attach').hidden = !selected || !moving;
  tools.classList.toggle('context', !!event);
  if (event) {
    event.preventDefault();
    tools.style.left = `${Math.max(8, Math.min(event.clientX, innerWidth - tools.offsetWidth - 8))}px`;
    tools.style.top = `${Math.max(8, Math.min(event.clientY, innerHeight - tools.offsetHeight - 8))}px`;
  } else {
    tools.style.left = tools.style.top = '';
  }
}

function clearSelection() {
  const wasMoving = moving;
  moving = selected = searchHit = null;
  if (wasMoving) syncTargets();
  tools.hidden = true;
  getSelection().removeAllRanges();
}

document.onselectionchange = () => showTools();
article.oncontextmenu = event => {
  if ((protectedReview() || room.presentingHTML) && (event.pointerType === 'touch' || (!event.pointerType && touchOnly.matches))) {
    // A long press belongs to the browser's native selection handles.
    return;
  }
  showTools(event);
};
// Keep the browser selection alive through the click, including reattachment.
tools.onmousedown = event => event.preventDefault();
tools.onpointerdown = event => {
  if ((protectedReview() || room.presentingHTML) && event.pointerType === 'touch' && event.target.closest('button')) event.preventDefault();
};
$('#dismiss').onclick = () => dismissSelection(true);
document.onkeydown = event => {
  if (event.key === 'Escape' && !event.defaultPrevented && !tools.hidden && !$('dialog[open]')) {
    if (room.presentingHTML) event.preventDefault();
    dismissSelection(tools.contains(document.activeElement));
  }
};
$('#highlight').onclick = () => save({op: 'highlight', ...selected});
function dismissSelection(restoreFocus) {
  if (!restoreFocus || !focusMatch(searchHit, true)) clearSelection();
}

function focusMatch(match, dismiss = false) {
  if (!match || match.target.revision !== view.revision) return false;
  if (isHTML(view.path)) {
    const {span, target} = match;
    if (decoder.decode(source.subarray(span.start, span.end)) !== target.quote) return false;
    clearSelection();
    reader.restoreMatch(match);
    return true;
  }
  if (dismiss) clearSelection();
  let {focus, passage: location} = match;
  let rect = !(location instanceof Range) && location.isConnected && firstFragment(location);
  if (!rect) {
    // A view change can remove the excerpt or replace the mapped runs.
    location = project(match.span, true);
    if (!location) return false;
    focus = revealPassage(location) || article;
    rect = firstFragment(location);
    if (!rect) return false;
  }
  if (!focus.getClientRects().length) return false;
  const cleared = collaboration.clearExactSource(match.target);
  focus.focus({preventScroll: true});
  passage(location, cleared ? undefined : rect);
  return true;
}

function usePassage(target, replace, match) {
  if (!target || draft?.target || presentation?.reselectingTarget || (presentation && !presentation.accepting)) return;
  if (presentation?.reselectingText) return presentation.retarget(target);
  compose({op: 'comment', ...target}, {replace, match});
}
$('#comment').onclick = () => usePassage(selected, false);
$('#use').onclick = () => usePassage(selected, true);
$('#comment-match').onclick = () => usePassage(searchHit?.target, draft?.op === 'comment', searchHit);
$('#attach').onclick = () => attach(moving, selected);

function selectedPassage() {
  const {revision, start, quote} = selected;
  return {kind: 'passage', document: view.document_id, revision, start, end: start + encoder.encode(quote).length};
}
$('#copy-passage').onclick = () => workspace.share(selectedPassage());
$('#bookmark-passage').onclick = () => workspace.bookmark(selectedPassage());

function attach(target, {start, quote}) {
  return save({...target, start, quote});
}

function reattach(thread, opener) {
  if (saving || !canEdit()) return;
  const target = guarded('reattach', thread.controls[0]);
  const selection = selected;
  clearSelection();
  opener.focus({preventScroll: true});
  placement.show(target, thread.anchor.quote, selection, placementText, source);
}

function targetAction() {
  if (!view || !canCompose() || moving || saving || (presentation && !presentation.accepting) ||
      presentation?.reselectingText || (draft && !draft.target)) return false;
  return draft || presentation?.reselectingTarget ? 'replace' : 'comment';
}

function chooseTarget({target, start, end}) {
  if (!targetAction()) return;
  // The private queue and recovery checkpoint need the exact reviewed
  // bytes even when several visual choices share this one source range.
  const selection = {target, start, quote: decoder.decode(source.subarray(start, end)), revision: view.revision};
  if (presentation?.reselectingTarget) {
    clearSelection();
    return presentation.retarget(selection);
  }
  compose({op: 'comment', ...selection}, {replace: !!draft});
}

function restoreTarget(target, start, end, quote) {
  const choice = artifacts.choice(target);
  if (choice && choice.start === start && choice.end === end &&
      decoder.decode(source.subarray(start, end)) === quote) return choice.target;
}

// A draft owns its revision and quote independently of incoming snapshots.
function compose(action, {replace, restored, match, range} = {}) {
  if (saving || !canCompose()) return;
  if (!shared && oversizedAuthor(author.value)) return;
  if (!shared && action.op !== 'edit' && !nonblank(author.value)) {
    notify('Enter an author name.');
    return room.focusReviewer();
  }
  if (draft && !replace) {
    notify(draft.private ? 'Queue or cancel your current draft first.' : 'Post or cancel your current draft first.');
  } else {
    draft = action;
    draftMatch = match;
    composerDetails.open = false;
    if (presentation && draft.op === 'comment') draft.private = true;
    submitted = false;
    if (restored) message.value = restored.record.body;
    else if (draft.op !== 'edit') {
      draft.instance = view.instance;
      draft.expected_document_id = view.document_id;
    }
    if (draft.target) {
      markTargets();
    } else if (draft.op === 'comment') {
      range ??= restored ? restored.range : match ? match.range : getSelection().getRangeAt(0).cloneRange();
      if (restored && range) revealSource(range);
      mark('draft', range ? [range] : []);
      if (room.presentingHTML && !article.contains(document.activeElement)) {
        (match?.focus || article).focus({preventScroll: true});
      }
    } else if (draft.op === 'edit') {
      message.value = currentEdit(view).body;
      selectTarget(draft.parent, draft.id);
    } else if (!draft.private) selectTarget(draft.id);
    const fromSelection = room.presentingHTML && draft.op === 'comment';
    const showTarget = draft.target && !compact.matches;
    if (fromSelection || showTarget) room.reveal(undefined, {fromSelection});
    if (showTarget) artifacts.reveal({target: draft.target});
    clearSelection();
    updateComposer();
    if (draft.private) presentation.changed();
    else drafts.begin(draft, restored);
  }
  room.discuss(range);
}

// A presentation restore runs inside the preview. Rebuild only its private
// composer, without selecting a discussion or moving focus out of the dialog.
function restoreComposition(item) {
  const {thread_id, body, ...selection} = item;
  draftMatch = null;
  draft = {...selection, private: true, instance: view.instance, expected_document_id: view.document_id,
    op: thread_id ? 'reply' : 'comment', id: thread_id};
  message.value = body;
  submitted = false;
  updateComposer();
  room.reveal();
  if (draft.target) markTargets();
  else if (!thread_id && !staleDraft()) {
    const {start, quote} = draft;
    const range = restoreSelection(start, start + encoder.encode(quote).length, quote)?.range;
    if (range) mark('draft', [range]);
  }
}

message.addEventListener('input', () => {
  if (draft?.private) presentation.changed();
});

// Never rebase an edit onto an intervening edit, undo or withdrawal.
function currentEdit(snapshot) {
  if (!draft.id || snapshot.instance !== draft.instance) return;
  const thread = snapshot.threads.find(t => t.id === draft.parent);
  if (!thread) return;
  const index = thread.messages.findIndex(m => m.id === draft.id);
  if (index < 0) return;
  const control = thread.controls[index + 1];
  if (control.manage && control.guard === draft.guard && !thread.messages[index].deleted) return thread.messages[index];
}

// An untouched editor contains a copy of the review, not unsent work.
function untouchedEdit() {
  const original = currentEdit(view);
  return original && message.value === original.body.replace(/\r\n?/g, '\n');
}

function staleDraft() {
  return draft.stale || draft.revision !== view.revision || draft.instance !== view.instance ||
    (draft.op !== 'edit' && draft.expected_document_id !== view.document_id);
}

function targetPlacement({state, reason}) {
  return state === 'attached' ? state : `Unplaced · ${state} · ${reason}`;
}

function updateComposer() {
  if (presentation) presentation.update();
  else artifacts.sync();
  composer.hidden = !draft;
  $('#empty').hidden = !!draft || view.threads.length > 0;
  const quote = composer.querySelector('blockquote');
  if (!draft) {
    composerDetails.open = false;
    quote.textContent = composerTarget.textContent = composerDetails.querySelector('p').textContent = $('#warning').textContent = '';
    return;
  }
  const reply = draft.op === 'reply';
  const edit = draft.op === 'edit';
  const thread = draft.id && view.threads.find(t => t.id === (edit ? draft.parent : draft.id));
  const stale = staleDraft();
  const showThread = thread && (reply || thread.target || answerText(thread));
  composerTarget.hidden = !draft.target && !showThread;
  composerTarget.textContent = draft.target ? targetLabel(draft.target, true) :
    draft.private && reply && stale ? 'Stale · ' : '';
  message.setAttribute('aria-describedby', composerTarget.hidden ? 'warning' : 'composer-target warning');
  composer.querySelector('label').textContent = edit ? `Edit ${draft.kind}` : reply ? 'Reply' : 'Comment';
  $('#edit-note').hidden = !edit;
  $('#post-mode').hidden = !presentation;
  if (presentation) {
    let label = 'Shared immediately, outside your review.';
    if (draft.private) {
      const selection = reply ? 'Reply' : stale ? 'Previous selection' : position(draft.start);
      label = `Private · ${selection}. Cancel discards this draft.`;
    }
    $('#post-mode').textContent = label;
  }
  let context = draft.quote;
  composerDetails.hidden = !draft.private && composerTarget.hidden;
  if (composerDetails.hidden) {
    composerDetails.open = false;
    composerDetails.querySelector('p').textContent = '';
  } else {
    const evidence = draft.revision ? [`Reviewed revision ${draft.revision}`] : [];
    if (draft.id) evidence.push(`Thread ${edit ? draft.parent : draft.id}`);
    else evidence.push(`UTF-8 byte ${draft.start}`);
    if (draft.target) evidence.push(targetLabel(draft.target));
    if (showThread) context = appendThreadTarget(composerTarget, thread, position, view.revision, evidence, draft.op);
    composerDetails.querySelector('p').textContent = evidence.join('\n');
  }
  quote.textContent = context ?? (thread && (answerWarning(thread) || thread.anchor.quote)) ?? '';
  quote.hidden = !quote.textContent;
  let warning = '';
  if (edit && (stale || !currentEdit(view))) {
    warning = 'The document or message changed, or this message is unavailable. Copy your draft before cancelling and reviewing the latest version.';
  } else if (reply && !thread) warning = 'This thread is no longer available.';
  else if (reply && thread.status === 'resolved') warning = canEdit() ?
    'Reopen this thread to reply.' : 'An editor must reopen this thread before you can reply.';
  else if (reply && draft.private && thread.location.state !== 'attached') warning = 'This thread is unplaced. Check its target before replying.';
  else if (reply && draft.private && stale) warning = 'The document or thread changed. Inspect the thread before queuing your reply.';
  else if (stale) warning = reply ? 'Document changed. Review the new text before replying.' :
    draft.target ? 'Document changed. Choose the target again in Artifacts and select Use target.' :
    'Document changed. Select the passage again and choose Use selection.';
  if (draft.private && !presentation.accepting) {
    warning = 'This review is closed to new submissions. Copy your draft before leaving.';
  }
  $('#warning').textContent = warning;
  const confirm = $('#confirm');
  confirm.hidden = !reply || !stale || thread?.status !== 'open' ||
    (draft.private && (!presentation.accepting || thread.location.state !== 'attached'));
  confirm.textContent = draft.private ? ($('#reply-inspection').hidden ? 'Inspect thread' : 'Use current thread') : 'Use latest revision';
  confirm.disabled = !!draft.private && !synced;
  $('#post').textContent = edit ? 'Save changes' : draft.private ? (reply ? 'Queue reply' : 'Queue comment') :
    reply ? 'Post reply' : 'Post comment';
  $('#post').disabled = !synced || saving || !!warning;
}

function closeComposer() {
  CSS.highlights?.delete('draft');
  composer.style.removeProperty('--composer-space');
  const target = draft?.target;
  draft = draftMatch = null;
  if (target) markTargets();
  message.value = '';
  updateComposer();
}
$('#confirm').onclick = () => {
  if (draft.private) {
    presentation.inspectDraft();
    updateComposer();
    return;
  }
  draft.revision = view.revision;
  draft.instance = view.instance;
  draft.expected_document_id = view.document_id;
  drafts.begin(draft);
  updateComposer();
  room.discuss();
};
$('#cancel').onclick = () => {
  const target = draft.id && (draft.op === 'edit' ? messageFor(draft.id) : cardFor(draft.id));
  const match = draftMatch;
  const queued = draft.private;
  const passage = room.presentingHTML && draft.op === 'comment';
  closeComposer();
  if (queued) presentation.changed();
  else drafts.finish();
  if (passage) room.closeDiscussion();
  if (!focusMatch(match) && !passage) (target?.getClientRects().length ? target : article).focus();
};
composer.onsubmit = event => {
  event.preventDefault();
  if (!draft || $('#post').disabled) return;
  if (!nonblank(message.value)) return notify(presentation ? 'Enter a nonblank message.' : 'Enter a message before posting.');
  if (draft.private) {
    if (presentation.queue(draft, message.value)) {
      const passage = room.presentingHTML && draft.op === 'comment';
      closeComposer();
      presentation.changed();
      if (passage) room.closeDiscussion();
      else $('#preview-review').focus();
    }
    return;
  }
  const {parent, kind, ...action} = draft;
  // Immediate typed comments have exactly one selector. The server
  // derives their source evidence under the mutation lock.
  if (action.target) {
    delete action.start;
    delete action.quote;
  }
  action.body = message.value;
  save(action);
};

const allRanges = new Map(), ranges = new Map();
const passageMarker = $('#passage-marker');
let markedPassage, markerFrame = 0;

function positionMarker() {
  const {range} = markedPassage ?? {};
  const rect = range && (isHTML(view.path) ? firstVisibleFragment(range)?.rect : firstFragment(range));
  if (!rect) {
    if (document.activeElement === passageMarker) article.focus({preventScroll: true});
    passageMarker.hidden = true;
    return;
  }
  const top = rect.top + rect.height / 2 - article.getBoundingClientRect().top;
  passageMarker.style.insetBlockStart = `${top}px`;
  passageMarker.hidden = false;
}

function scheduleMarker() {
  if (!markedPassage || markerFrame) return;
  markerFrame = requestAnimationFrame(() => {
    markerFrame = 0;
    positionMarker();
  });
}

// Keep the control outside the selectable renderer runs. Resize and native
// disclosures can move the line without changing its source coordinates.
new ResizeObserver(scheduleMarker).observe(article);
article.addEventListener('toggle', scheduleMarker, true);
article.addEventListener('load', scheduleMarker, true);
passageMarker.onclick = () => room.openPassage(markedPassage.id);
const timestamp = new Intl.DateTimeFormat(undefined, {month: 'short', day: 'numeric', hour: 'numeric', minute: '2-digit'});
const threadTarget = thread => ({kind: 'thread', document: view.document_id, thread});
const fragment = id => workspace ? workspace.fragment(threadTarget(id)) : `#thread-${encodeURIComponent(id)}`;
const cardFor = id => document.getElementById(`thread-${id}`);
const messageFor = id => document.getElementById(`message-${id}`);
const messageFragment = (thread, id) => `#message?${new URLSearchParams({document: view.document_id, id, thread})}`;

const room = createRoom({
  ranges, navigate: visit, active, notify, canEdit, canComment: canCompose, reviewToolFocus, nextChange: delta => rounds.step(delta),
  sourceOffset: byteOffset, sourceCaret: byte => project({start: byte, end: byte}),
  showPassage(range, expand = true) {
    if (expand) revealPassage(range);
    if (isHTML(view.path)) htmlPassage(range);
    else passage(range);
  },
  onResolved: () => reader.filtersChanged(),
  search: () => reader.search(), outline: () => reader.outline(),
  nextUnread: () => reader.nextUnread(), nextMatch: delta => reader.nextMatch(delta)
});
const placement = createPlacement({
  room, button, position, encoder, decoder, attach,
  hasRenderedText: (start, end) => Boolean(project({start, end})),
  select(target) {
    moving = target;
    syncTargets();
    showTools();
    article.focus({preventScroll: true});
    if (compact.matches) article.scrollIntoView();
  }
});
const presence = createPresence({
  shared, room, request,
  expired: () => signInRequired('Your session ended. Sign in again to continue.')
});
const artifacts = createArtifacts({
  room, notify, canSelect: targetAction, choose: chooseTarget, visit: id => visit(id, 'card')
});
const markedTargets = [];
function markTargets() {
  const pending = draft?.target && !staleDraft() ? draft.target : undefined;
  const activeID = markedTargets.length ? active().thread?.id : undefined;
  artifacts.mark(markedTargets, activeID, pending);
}

const reader = createReader({
  shared, room, navigate: visit, active, cardFor, inspectTarget, project, projectHTMLPassage, mark, passage, notify,
  onPassage(node, range) {
    if (!canChoosePassage()) return notify('Cannot start a new comment. Check the current review and any unfinished draft.');
    // The picker deliberately chooses current text. A ghost between its
    // verified endpoints never contributes bytes to the quote.
    const target = mappedSelection(range);
    if (!target) return notify('Cannot use this passage. Select text with mapped endpoints instead.');
    revealPassage(range);
    node.tabIndex = -1;
    node.focus({preventScroll: true});
    htmlPassage(range);
    compose({op: 'comment', ...target}, {range});
  },
  onMatch(match) {
    if (searchHit) clearSelection();
    if (!match || !canCompose() || moving ||
        (presentation && (!presentation.accepting || presentation.reselectingTarget)) ||
        (draft && (draft.op !== 'comment' || draft.target))) return;
    clearSelection();
    searchHit = match;
    showTools();
    $('#comment-match').focus({preventScroll: true});
  },
  onFilter: filterMarks,
  onExactSource: range => collaboration.setExactSource(range),
  onClearMatch: () => collaboration.clearExactSource(),
  onVisits: () => collaboration.visitsChanged()
});

function canChoosePassage() {
  return room.presentingHTML && presentation?.accepting && !draft && !moving && !saving &&
    !presentation.reselectingText && !presentation.reselectingTarget;
}

function syncTargets() {
  artifacts.sync();
  if (room.presentingHTML) $('#comment-passage').hidden = !canChoosePassage();
}

function filterMarks() {
  ranges.clear();
  for (const [id, range] of allRanges) {
    if (!cardFor(id).hidden) ranges.set(id, range);
  }
  mark('threads', ranges.values());
  markedTargets.length = 0;
  for (const thread of view.threads) {
    if (thread.target && thread.location.state === 'attached' && !thread.unhighlighted &&
        !cardFor(thread.id).hidden) markedTargets.push(thread);
  }
  markTargets();
  focusThread();
  room.layout(view.revision);
}

// Runs were split or rejoined. Project the same discussions onto them again.
function remark() {
  if (!view) return;
  // A search hit holds a live Range into the runs that just changed.
  reader.clearMatch();
  if (draft?.op === 'comment' && !draft.target && !staleDraft()) {
    const {start, quote} = draft;
    const range = project({start, end: start + encoder.encode(quote).length});
    mark('draft', range ? [range] : []);
  }
  drafts.update();
  allRanges.clear();
  for (const thread of view.threads) {
    if (thread.target || thread.location.state !== 'attached' || thread.unhighlighted) continue;
    const range = project(thread.location);
    if (range) allRanges.set(thread.id, range);
  }
  filterMarks();
}
const drafts = createDrafts({
  shared, restoreSelection, restoreTarget, refresh, canComment, preserveMargin,
  getView: () => view, getDraft: () => draft, synced: () => synced,
  restore: (action, restored) => compose(action, {restored}),
  authorChanged() { if (draft) closeComposer(); },
  detachedCleared() { workspace.clearCopyNotice(); }
});
function navigateRecord(id, message, suggestion, origin) {
  selectTarget(id, message, {viaLink: true, acknowledge: true, origin});
  focusThread('card', suggestion);
}
const questions = createQuestions({
  room, button, project, navigate: navigateRecord, getView: () => view, getSource: () => source,
  getReview: () => presentation, position,
  visit({start, end}) {
    reader.clearMatch();
    clearSelection();
    const range = project({start, end});
    if (!range) return showSourceRange(start, end);
    const block = revealPassage(range) || range.startContainer.parentElement.closest('pre') || article;
    if (!block.hasAttribute('tabindex')) block.tabIndex = -1;
    mark('match', [range]);
    block.focus({preventScroll: true});
    passage(range);
  }
});
const collaboration = createCollaboration({
  shared, room, button, getView: () => view, getSource: () => source, canEdit, canComment, save, refresh, notify, position,
  ready: instance => synced && !saving && !!instance && instance === view.instance,
  navigate: navigateRecord, unread: reader.unread,
  showPassage: (id, origin) => visit(id, 'passage', null, origin),
  showRange(evidence, origin) {
    if (!synced) return notify('Wait for the review to reconnect before following evidence.');
    const {start, end, revision} = evidence;
    if (revision !== view.revision) return;
    reader.clearMatch();
    const html = isHTML(view.path);
    const range = start < end && (html ?
      projectHTMLPassage(evidence) : CSS.highlights && project(evidence, true));
    const sourceBlock = range && revealPassage(range);
    const rect = range && (html ? firstVisibleFragment(range)?.rect : firstFragment(range));
    if (!rect?.width) {
      collaboration.setOrigin(origin);
      return showSourceRange(start, end);
    }
    const needsSource = html && (!CSS.highlights || !project(evidence, true));
    collaboration.setOrigin(origin, needsSource ? evidence : null);
    mark('match', [range]);
    (sourceBlock || article).focus({preventScroll: true});
    // The contextual actions can change the layout before the jump.
    if (html) htmlPassage(range);
    else passage(range, rect);
  },
  showExactSource({start, end, revision}) {
    if (!synced) return notify('Wait for the review to reconnect before following evidence.');
    if (revision === view.revision) showSourceRange(start, end);
  }
});
const rounds = createRounds({
  shared, workspace: document.documentElement.hasAttribute('data-workspace'), room, notify, article, reviewToolFocus,
  getView: () => view, getSource: () => source, getRuns: () => runs, collectRuns, project, passage, mark, remark,
  clearMatch: reader.clearMatch, identity: () => shared ? view.actor.name : author.value,
  navigate: navigateRecord, preserveMargin, position
});
// Selection, unlike a fragment's textContent, preserves rendered line breaks
// and skips unselectable runs. Keep comparison markup off the clipboard.
article.addEventListener('copy', event => {
  const ghosts = rounds.ghosts();
  if (!ghosts.length) return;
  const native = getSelection();
  for (let i = 0; i < native.rangeCount; i++) {
    const range = native.getRangeAt(i);
    if (!ghosts.some(node => range.intersectsNode(node))) continue;
    event.clipboardData.setData('text/plain', native.toString());
    event.preventDefault();
    return;
  }
});
author.oninput = () => {
  if (presentation && !presentation.allowRename()) return;
  presence.authorChanged();
  if (view && !workspace) rounds.authorChanged();
  workspace?.authorChanged();
  collaboration.authorChanged();
  drafts.update();
  reader.filtersChanged();
};

function guarded(op, {id, guard, undo}) {
  const action = {op, id, guard, instance: view.instance, revision: view.revision};
  if (op === 'undo') action.undo = undo;
  return action;
}

function button(container, label, activate) {
  const item = document.createElement('button');
  item.textContent = label;
  item.onclick = activate;
  container.append(item);
  return item;
}

// Keep just the displayed intent, not a copy of the target's content.
// Incoming snapshots must not change the guard under a confirmation.
const actionDialog = room.modal(dialog);
let pending, statusGuard;
function closeDialog() {
  actionDialog.close();
  pending = null;
  statusGuard = null;
  linkField.value = $('#action-target').textContent = $('#action-note').textContent = '';
}
$('#back').onclick = closeDialog;
dialog.oncancel = event => {
  event.preventDefault();
  closeDialog();
};
$('#proceed').onclick = () => {
  const action = pending;
  closeDialog();
  save(action);
};

function confirmAction(action, label, note, guard) {
  if (saving) return;
  pending = action;
  statusGuard = guard;
  $('#action-title').textContent = `${label}?`;
  $('#action-target').textContent = action.id;
  $('#action-note').textContent = note;
  $('#back').textContent = 'Cancel';
  $('#proceed').textContent = label;
  $('#proceed').hidden = false;
  linkField.hidden = true;
  actionDialog.show();
}

async function copyLink(target, link) {
  pending = target;
  const label = target.kind[0].toUpperCase() + target.kind.slice(1) + ' link';
  $('#action-title').textContent = label;
  linkField.setAttribute('aria-label', label);
  $('#action-note').textContent = 'Select and copy this link to share it.';
  $('#back').textContent = 'Close';
  $('#proceed').hidden = true;
  linkField.value = link;
  linkField.hidden = false;
  actionDialog.show();
  linkField.focus();
  linkField.select();
  if (!navigator.clipboard) return;
  try {
    await navigator.clipboard.writeText(linkField.value);
    if (pending === target) $('#action-note').textContent = 'Link copied to clipboard.';
  } catch {
    if (pending === target) $('#action-note').textContent = 'Clipboard unavailable. Copy the selected link manually.';
  }
}

function timeLabel(value) {
  const time = document.createElement('time');
  time.dateTime = time.title = value;
  const date = new Date(value);
  time.textContent = Number.isFinite(date.getTime()) ? timestamp.format(date) : 'Time unavailable';
  return time;
}

function maintenance(container, label, key) {
  const details = document.createElement('details');
  details.className = 'maintenance';
  details.dataset.evidenceKey = key;
  const summary = document.createElement('summary');
  summary.textContent = label;
  details.append(summary);
  container.append(details);
  return details;
}

function appendMessage(container, record, parent, control, kind, warning) {
  const row = document.createElement('div');
  const by = document.createElement('strong');
  by.textContent = record.author;
  const body = document.createElement(control && !record.deleted ? 'div' : 'p');
  if (record.agent) {
    const badge = document.createElement('span');
    badge.className = 'agent';
    badge.textContent = 'Agent';
    row.append(badge);
  }
  row.append(by, timeLabel(record.created_at), body);
  container.append(row);
  if (!control) {
    body.textContent = 'Highlighted this passage';
    return;
  }
  const {id, deleted} = record;
  row.className = 'message';
  row.dataset.messageId = id;
  row.id = `message-${id}`;
  row.tabIndex = -1;
  row.setAttribute('role', 'group');
  row.setAttribute('aria-label', kind === 'comment' ? 'Comment' : 'Reply');
  if (record.edited_at) {
    const edit = document.createElement('div');
    const editor = document.createElement('bdi');
    editor.textContent = record.edited_by;
    edit.className = 'edited';
    edit.append('edited by ', editor, timeLabel(record.edited_at));
    row.insertBefore(edit, body);
  }
  if (deleted) {
    row.classList.add('deleted');
    body.textContent = kind === 'comment' ? 'Comment deleted' : 'Reply deleted';
  } else {
    body.className = 'message-body';
    // Never parse a message as HTML. The separate server-rendered fragment
    // contains no controls, IDs or source coordinate runs.
    const html = view.comment_html?.[id];
    if (typeof html === 'string') body.innerHTML = html;
    else body.textContent = record.body;
  }
  const actions = document.createElement('div');
  actions.className = 'message-actions';
  if (!deleted) {
    button(actions, 'Copy link', () => {
      const target = {kind: 'message', document: view.document_id, thread: parent, id};
      if (workspace) workspace.share(target);
      else copyLink(target, `${location.origin}/${messageFragment(parent, id)}`);
    });
    // A generated summary quotes the literal value, not an authored link.
    if (workspace && !warning && record.body.includes('#') && (!record.answer || record.body !== answerSummary(record.answer))) {
      workspace.references(actions, record.body);
    }
    if (!protectedReview() && control.manage && !record.request && !record.response) {
      const manage = maintenance(actions, 'Message actions', `maintenance:${id}`);
      button(manage, 'Edit', () => compose({...guarded('edit', control), parent, kind}));
      const label = `Delete ${kind}`;
      button(manage, label, () => confirmAction(guarded('delete', control), label,
        `Only this ${kind} will be hidden. Its text is retained in the review for recovery. Other messages stay in place.`)).className = 'danger';
    }
  }
  if (!protectedReview() && control.undo) {
    button(actions, deleted ? 'Undo deletion' : 'Undo edit', () => save(guarded('undo', control)));
  }
  if (actions.childElementCount) row.append(actions);
}

function showTrash(open) {
  trash.hidden = !open;
  $('#show-trash').setAttribute('aria-expanded', String(open));
  if (open) {
    room.reveal();
    trash.scrollIntoView({block: 'start'});
  }
}
$('#show-trash').onclick = () => showTrash(trash.hidden);

function renderTrash() {
  const show = $('#show-trash');
  show.hidden = !canEdit();
  const items = $('#recoveries');
  items.replaceChildren();
  if (show.hidden) return;
  const entries = view.trash || [];
  $('#trash-note').textContent = entries.length ?
    'Restore a thread by ID. Messages deleted separately stay deleted.' : 'No deleted threads to restore.';
  for (const entry of entries) {
    const row = document.createElement('div');
    row.dataset.trashId = entry.id;
    const id = document.createElement('code');
    id.textContent = entry.id;
    row.append(id);
    button(row, 'Restore thread', () => save(guarded('undo', entry)));
    items.append(row);
  }
}

// Keep the reviewed statement on the card. Decode current context only
// on inspection: a single block may have many discussions, and its length
// and position can both change independently of the original selection.
function targetContext(card, thread) {
  const label = document.createElement('p');
  label.className = 'target-label';
  label.textContent = targetLabel(thread.target, true);
  const original = card.querySelector('blockquote');
  const caption = document.createElement('p');
  caption.className = 'review-target';
  caption.textContent = 'Original source';
  original.before(label, caption);
  original.tabIndex = 0;
  original.setAttribute('aria-label', caption.textContent);
  if (artifacts.hasHTMLTarget(thread)) {
    button(card.querySelector('.thread-actions'), 'Show target', () => {
      if (room.presentingHTML && compact.matches) room.closeDiscussion();
      selectTarget(thread.id, undefined, {acknowledge: true});
      artifacts.reveal(thread);
    }).classList.add('show-html-artifact');
  }
  const details = card.querySelector('details');
  details.hidden = false;
  details.className = 'target-context';
  const summary = details.querySelector('summary');
  summary.textContent = 'Target details';
  details.replaceChildren(summary);
  // Rebuild an expanded context before restoring its focus and scroll.
  if (details.open) inspectTarget(details, thread);
  else details.ontoggle = () => {
    if (details.open && details.isConnected) inspectTarget(details, thread);
  };
}

// Search needs the same lazy content synchronously to align the exact hit.
function inspectTarget(details, {target, anchor, location, id}) {
  const existing = details.querySelector('.target-identity');
  if (existing) return existing;
  details.ontoggle = null;
  const add = text => {
    const info = document.createElement('p');
    info.textContent = text;
    details.append(info);
    return info;
  };
  add(`Thread ${id}`);
  const label = add(targetLabel(target));
  label.className = 'target-identity';
  add(originalSourceRange(anchor));
  add(`Current revision ${view.revision}`);
  if (location.state !== 'attached') return label;
  const {start, end} = location;
  const choice = artifacts.choice(target);
  if (choice?.description) add(choice.description);
  add(`Current source · UTF-8 bytes ${start}–${end} (end exclusive)`);
  const context = document.createElement('pre');
  context.className = 'review-quote';
  context.tabIndex = 0;
  const current = document.createElement('mark');
  current.textContent = decoder.decode(source.subarray(start, end));
  let from = Math.max(0, start - 96), to = Math.min(source.length, end + 96);
  while ((source[from] & 0xc0) === 0x80) from++;
  while ((source[to] & 0xc0) === 0x80) to++;
  context.append(decoder.decode(source.subarray(from, start)), current, decoder.decode(source.subarray(end, to)));
  details.append(context);
  return label;
}

// Carry only disclosure state across snapshots. The new card supplies
// both the surviving record parts and their currently visible evidence.
function restoreEvidence(card, previous, scrolls) {
  const open = previous.querySelectorAll('details[open][data-evidence-key]');
  if (!open.length) return;
  const expanded = new Map();
  for (const item of open) expanded.set(item.dataset.evidenceKey, item);
  for (const item of card.querySelectorAll('details[data-evidence-key]')) {
    const prior = expanded.get(item.dataset.evidenceKey);
    if (!prior) continue;
    const quote = prior.querySelector(':scope > blockquote');
    if (quote) {
      const next = item.querySelector(':scope > blockquote');
      if (!quote.isEqualNode(next)) continue;
      // The reader may have scrolled away from a match. Restore the
      // actual position, not the search, once the new quote has layout.
      const {scrollTop, scrollLeft} = quote;
      if (scrollTop || scrollLeft) scrolls.push({next, scrollTop, scrollLeft});
    }
    item.open = true;
  }
}

function threadCard(thread, i, previous, scrolls) {
  const {id, status, location, anchor, messages} = thread;
  const card = $('#thread').content.firstElementChild.cloneNode(true);
  const find = selector => card.querySelector(selector);
  card.id = `thread-${id}`;
  card.dataset.threadId = id;
  const sourceDetails = find('details');
  const link = find('a');
  const hash = fragment(id);
  if (hash) link.href = hash;
  link.textContent = `#${i + 1}`;
  link.title = thread.target ? 'Link to thread and target' : 'Link to thread and passage';
  link.onclick = event => {
    if (event.ctrlKey || event.metaKey || event.shiftKey || event.altKey) return;
    event.preventDefault();
    visit(id, 'passage');
  };
  const range = !thread.target && location.state === 'attached' && project(location);
  if (range && !thread.unhighlighted) allRanges.set(id, range);
  if (thread.target) {
    find('.placement').textContent = targetPlacement(location);
    sourceDetails.dataset.evidenceKey = 'target';
  } else {
    find('.placement').textContent = location.state === 'attached' && !range ? 'Attached · source only' : location.state;
  }
  if (thread.unhighlighted) {
    find('.removed').textContent = 'Highlight removed';
    find('.removed').hidden = false;
  }
  card.classList.toggle('unhighlighted', !!thread.unhighlighted);
  find('.status').textContent = status;
  if (thread.assignee) {
    find('.assignee').textContent = `Assigned to ${thread.assignee}`;
    find('.assignee').hidden = false;
  }
  card.classList.toggle('resolved', status === 'resolved');
  card.classList.toggle('unplaced', location.state !== 'attached');
  find('blockquote').textContent = anchor.quote;
  if (!thread.target && thread.original_quote !== anchor.quote) {
    sourceDetails.dataset.evidenceKey = 'quote';
    sourceDetails.hidden = false;
    sourceDetails.querySelector('blockquote').textContent = thread.original_quote;
  }
  const content = find('.messages');
  const opener = messages[0]?.created_at === thread.created_at;
  if (!opener) appendMessage(content, thread);
  const details = answerDetails(thread, view.revision, position);
  messages.forEach((item, index) => {
    appendMessage(content, item, id, thread.controls[index + 1], opener && !index ? 'comment' : 'reply', answerWarning(thread, item));
  });
  if (details) {
    const body = content.querySelector('.message:first-child .message-body');
    if (body) body.before(details);
    else content.prepend(details);
    if (details.classList.contains('answer-result')) {
      const first = messages[0];
      details.querySelector('details').dataset.evidenceKey = `answer:${first.id}`;
      if (thread.original_quote === anchor.quote) {
        find('blockquote').hidden = true;
        sourceDetails.dataset.evidenceKey = `question:${first.id}`;
        sourceDetails.hidden = false;
        sourceDetails.querySelector('summary').textContent = 'Question source';
        sourceDetails.querySelector('blockquote').textContent = thread.original_quote;
      }
      if (first.body === answerSummary(first.answer)) {
        const original = document.createElement('details');
        const summary = document.createElement('summary');
        summary.textContent = 'Original message';
        original.className = 'answer-message';
        original.dataset.evidenceKey = `original:${first.id}`;
        body.before(original);
        original.append(summary, body);
      }
    }
  }
  find('.reply').hidden = !(protectedReview() ? view.actor.role === 'commenter' && !view.presentation.finished : canComment()) ||
    status === 'resolved';
  find('.resolve').hidden = !canEdit();
  find('.reattach').hidden = !canEdit() || !!thread.target;
  find('.reattach').disabled = !synced;
  find('footer').hidden = !canEdit() && find('.reply').hidden;
  const reply = find('.reply');
  const queued = presentation && !view.presentation.finished;
  if (queued && location.state !== 'attached') {
    reply.disabled = true;
    reply.title = 'Queued replies need an attached thread.';
  }
  if (presentation && !queued) reply.textContent = 'Reply now';
  reply.onclick = () => {
    const action = {op: 'reply', id, revision: view.revision};
    if (queued) {
      if (!presentation.accepting) return notify('Check the pending review before starting another reply.');
      action.private = true;
      action.guard = control.guard;
    }
    compose(action);
  };
  find('.resolve').textContent = status === 'open' ? 'Resolve' : 'Reopen';
  find('.resolve').onclick = () => {
    const action = {op: status === 'open' ? 'resolve' : 'reopen', id, revision: view.revision, instance: view.instance};
    if (!room.confirmChanges) return save(action);
    confirmAction(action, find('.resolve').textContent, `This will ${action.op} the discussion.`, control.guard);
  };
  if (!thread.target) {
    find('.reattach').setAttribute('aria-haspopup', 'dialog');
    find('.reattach').onmousedown = event => event.preventDefault();
    find('.reattach').onclick = event => reattach(thread, event.currentTarget);
  }
  const control = thread.controls[0];
  const links = find('.thread-actions');
  workspace?.actions(links, threadTarget(id));
  if (!protectedReview() && control.undo) button(links, 'Undo removal', () => save(guarded('undo', control)));
  if (!protectedReview() && control.manage) {
    const manage = maintenance(card, 'Thread actions', 'maintenance');
    const actions = document.createElement('div');
    actions.className = 'thread-actions';
    manage.append(actions);
    if (!thread.unhighlighted) {
      button(actions, 'Remove highlight', () => confirmAction(guarded('unhighlight', control), 'Remove highlight',
        'Only this mark will be removed. The discussion and its placement are retained.'));
    }
    const blocked = thread.suggestions?.some(s => s.status === 'pending');
    const scope = messages.length === 1 ? 'its only message' : `all ${messages.length} messages`;
    const remove = button(actions, 'Delete thread', () => confirmAction(guarded('delete-thread', control), 'Delete thread',
      `This hides the entire thread and ${scope}. The discussion is retained in the review for recovery from Trash.`));
    remove.className = 'danger';
    if (blocked) {
      remove.disabled = true;
      const reason = document.createElement('p');
      reason.className = 'pending';
      reason.textContent = 'Decide each pending suggestion before deleting this thread.';
      manage.append(reason);
    }
  }
  collaboration.discussion(card, thread, range && !thread.unhighlighted);
  if (previous) restoreEvidence(card, previous, scrolls);
  if (thread.target) targetContext(card, thread);
  room.prepare(card);
  return card;
}

// A legacy #thread- link has no review ID. Bind it to the review that was
// displayed, rather than transferring selection to a reused ID on refresh.
let linkedReview;
function active() {
  if (!view || (linkedReview && linkedReview !== view.document_id)) return {};
  if (workspace) {
    const target = workspace.target;
    if (!target?.thread || target.document !== view.document_id) return {};
    const thread = view.threads.find(t => t.id === target.thread);
    if (target.id && !thread?.messages.some(m => m.id === target.id && !m.deleted)) return {};
    return {thread, id: target.id};
  }
  const hash = location.hash;
  if (hash.startsWith('#thread-')) return {thread: view.threads.find(t => fragment(t.id) === hash)};
  if (!hash.startsWith('#message?')) return {};
  const params = new URLSearchParams(hash.slice('#message?'.length));
  if (params.size !== 3 || params.get('document') !== view.document_id) return {};
  const thread = view.threads.find(t => t.id === params.get('thread'));
  const id = params.get('id');
  if (!thread?.messages.some(m => m.id === id && !m.deleted)) return {};
  return {thread, id};
}

function focusThread(destination, suggestion) {
  const {thread, id} = active();
  for (const item of document.querySelectorAll('#cards [aria-current]')) item.removeAttribute('aria-current');
  const range = thread && ranges.get(thread.id);
  mark('active', range ? [range] : []);
  const card = thread && cardFor(thread.id);
  if (range) {
    markedPassage = {id: thread.id, range};
    const number = card.querySelector('header a').textContent;
    passageMarker.textContent = `[${number.slice(1)}]`;
    passageMarker.setAttribute('aria-label', `Open thread ${number}`);
    passageMarker.setAttribute('aria-controls', card.id);
    scheduleMarker();
  } else if (markedPassage) {
    markedPassage = null;
    positionMarker();
  }
  const warning = $('#link-warning');
  const linked = location.hash.startsWith('#message?');
  warning.hidden = !!thread || !(linked || location.hash.startsWith('#thread-') || workspace?.target?.thread);
  if (!warning.hidden) {
    warning.textContent = `This ${linked ? 'message' : 'thread'} is not available in this review.`;
    if (destination) {
      if (room.presentingHTML) room.reveal();
      warning.scrollIntoView({block: 'nearest'});
    }
  }
  if (!thread) return;
  card.setAttribute('aria-current', 'true');
  const proposal = suggestion && document.getElementById(`suggestion-${suggestion}`);
  const target = proposal && card.contains(proposal) ? proposal : id ? messageFor(id) : card;
  if (target !== card) target.setAttribute('aria-current', 'true');
  if (!destination || card.hidden) return;
  const visitPassage = !compact.matches || destination === 'passage';
  const html = isHTML(view.path);
  // A card-only visit or following a write must not reopen a collapsed HTML passage.
  if (room.presentingHTML) room.reveal(thread.id);
  const sourceBlock = range && (!html || visitPassage) &&
    (destination === 'follow' ? revealSource(range) : revealPassage(range));
  if (!room.presentingHTML) room.reveal(thread.id);
  // The rail's card gaps depend on where the passage lands in the viewport.
  if (visitPassage) {
    if (range) {
      if (html) htmlPassage(range);
      else passage(range);
      if (compact.matches) {
        (sourceBlock || article).focus({preventScroll: true});
        return;
      }
    } else if (thread.target && thread.location.state === 'attached' && !thread.unhighlighted) {
      if (artifacts.reveal(thread) && compact.matches) return;
    }
  }
  target.focus({preventScroll: true});
  room.align(card, target);
}

function htmlPassage(range) {
  const fragment = firstVisibleFragment(range);
  if (fragment) passage(fragment.range, fragment.rect);
}

function passage(range, rect = firstFragment(range)) {
  if (!rect) return;
  revealLine(range, rect);
  const top = Math.max(0, $('.bar').getBoundingClientRect().bottom);
  let bottom = searchHit && !tools.hidden ? tools.getBoundingClientRect().top : innerHeight;
  if (room.presentingHTML && compact.matches && !$('#threads').hidden) {
    bottom = Math.min(bottom, $('#threads').getBoundingClientRect().top);
  }
  if (rect.top < top || rect.bottom > bottom) {
    const space = Math.max(0, bottom - top - rect.height);
    window.scrollBy(0, rect.top - top - space / 3);
  }
}

// Keep the complete range and a little surrounding source outside the
// selectable article. Clip only the context, on UTF-8 character boundaries.
function showSourceRange(start, end) {
  let from = Math.max(0, start - 52), to = Math.min(source.length, end + 52);
  while ((source[from] & 0xc0) === 0x80) from++;
  while ((source[to] & 0xc0) === 0x80) to--;
  const context = $('#source-match');
  const marked = document.createElement('mark');
  const insertion = start === end;
  marked.textContent = insertion ? '⁁' : decoder.decode(source.subarray(start, end));
  if (insertion) {
    marked.setAttribute('role', 'img');
    marked.setAttribute('aria-label', 'Insertion point');
  }
  const label = insertion ? `Insertion point at UTF-8 byte ${start}` : `UTF-8 bytes ${start}–${end} (end exclusive)`;
  const excerpt = document.createElement('pre');
  excerpt.append(decoder.decode(source.subarray(from, start)), marked, decoder.decode(source.subarray(end, to)));
  context.replaceChildren(`Current source · ${label}`, excerpt);
  context.hidden = false;
  context.focus();
  context.scrollIntoView({block: 'start'});
  passage(marked);
}

// A workspace passage is a reference to exact source bytes, not a relocated
// discussion. Always present the source, even for invisible Markdown syntax.
function showPassage(target, focus) {
  const {start, end} = target;
  const context = $('#source-match');
  const quote = decoder.decode(source.subarray(start, end));
  const matched = document.createElement('mark');
  matched.textContent = quote;
  const controls = document.createElement('div');
  workspace.actions(controls, target);
  context.replaceChildren(`Source bytes ${start}–${end}: `, matched, controls);
  context.hidden = false;
  const range = restoreSelection(start, end, quote)?.range;
  if (range) {
    revealPassage(range);
    mark('match', [range]);
  }
  if (focus) {
    context.focus();
    context.scrollIntoView({block: 'start'});
  }
}

// Composing and following a write select a target without visiting it.
function selectTarget(id, messageID, options) {
  collaboration.setOrigin(options?.origin);
  if (workspace) {
    workspace.select(messageID ? {kind: 'message', document: view.document_id, thread: id, id: messageID} : threadTarget(id));
  } else {
    const hash = messageID ? messageFragment(id, messageID) : fragment(id);
    if (location.hash !== hash) history.pushState(null, '', hash);
  }
  linkedReview = view.document_id;
  reader.select(active(), options);
}

function visit(id, destination, messageID, origin) {
  selectTarget(id, messageID, {acknowledge: true, origin});
  focusThread(destination);
}

$('#prev').onclick = () => reader.step(-1);
$('#next').onclick = () => reader.step(1);
window.onhashchange = () => {
  if (workspace || !view) return;
  collaboration.setOrigin();
  linkedReview = view.document_id;
  reader.select(active(), {viaLink: true, acknowledge: true});
  focusThread('card');
};

function showAccount({name, role, source_write}, metadata) {
  $('#name').textContent = $('#name').title = name;
  $('#role').textContent = role;
  const authority = source_write ? ' You can also accept proposals and change the source.' : ' Document text is read-only.';
  $('#permissions').textContent = metadata && role === 'commenter' ?
    'You can send a review with comments and replies. Document text is read-only.' :
    permissions[role] + (role === 'editor' ? authority : '');
  $('#permissions').hidden = false;
  $('#hint').hidden = role === 'reader';
}

// Anchor only a visible focus target. Readers can scroll away from a
// keyboard-focused control without moving focus to what they're reading.
function visibleMarginTop(target) {
  const {top, bottom} = target.getBoundingClientRect();
  if (bottom > Math.max(0, $('.rail-heading').getBoundingClientRect().bottom) &&
      top < Math.min(innerHeight, $('#threads').getBoundingClientRect().bottom)) return top;
}

function keepMarginTop(target, top) {
  if (top === undefined) return;
  const shift = target.getBoundingClientRect().top - top;
  if (shift) (compact.matches && !room.presentingHTML ? window : $('#threads')).scrollBy(0, shift);
}

// Saved drafts and pass records can change independently of a snapshot.
// Anchor the focus at the time of the change, not when the read started.
function preserveMargin(change) {
  const focused = document.activeElement;
  if (!focused.closest('#threads')) return change();
  const top = visibleMarginTop(focused);
  change();
  if (document.activeElement === focused) keepMarginTop(focused, top);
}

// A summary's label can repeat on both sides of a request. Don't follow
// a reused message ID into another discussion when restoring focus.
function marginFocus(control) {
  if (!control.matches('#cards details[data-evidence-key] > summary')) return room.marginFocus(control);
  const {threadId} = control.closest('.card').dataset;
  const {evidenceKey} = control.parentElement.dataset;
  const rowId = control.closest('.message, .suggestion')?.id;
  return () => {
    const card = cardFor(threadId);
    if (!card) return;
    const row = rowId && document.getElementById(rowId);
    if (rowId && !card.contains(row)) return card.querySelector('.toggle-card');
    const container = row || card;
    for (const item of container.querySelectorAll('details[data-evidence-key]')) {
      if (item.dataset.evidenceKey === evidenceKey) return item.querySelector('summary');
    }
    return row || card.querySelector('.toggle-card');
  };
}

function focusLost() {
  const current = document.activeElement;
  return current === document.body || current.disabled || current.closest('[hidden]');
}

function render({markdown, html, ...snapshot}, reviewer, bytes) {
  // The first conditional response differs on the wire even when nothing
  // changed. Compare just the review once, without retaining the full HTML.
  if (updates.articleKey && !updates.displayed && !html && reviewer === updates.displayedReviewer &&
      JSON.stringify(snapshot) === JSON.stringify(view) && sameAnswerEvidence(snapshot.threads, view.threads)) return;
  const initial = !view;
  const renamed = snapshot.path !== view?.path;
  // A first write assigns the review its ID. Replacing an existing ID,
  // unlike initializing it, means the draft belongs to another review.
  const replaced = !initial && (renamed || (view.document_id && snapshot.document_id !== view.document_id));
  // A reused address can serve identical Markdown with the same basename
  // and no sidecar. Even a matching review needs confirmation after restart.
  const restarted = !initial && snapshot.instance !== view.instance;
  const switched = replaced || restarted;
  const changed = snapshot.revision !== view?.revision;
  // Keep native disclosure choices and outline focus in the live DOM for
  // discussion-only refreshes, but never carry them into a different review.
  // Image grants also belong to the listener, not the Markdown revision.
  const redraw = changed || renamed || restarted || (replaced && isHTML(snapshot.path));
  let focused = document.activeElement;
  const articleFocus = redraw && article.contains(focused);
  const readFailure = initial ? article.querySelector('.read-error') : null;
  // Workspace parks focus on its back button until the destination loads.
  const focusLink = !readFailure || articleFocus || focused === document.body ||
    (workspace && focused === $('#workspace-open'));
  if (initial) {
    if (readFailure && reviewNav.hidden) $('#threads').hidden = false;
    if (snapshot.presentation && isHTML(snapshot.path)) room.startHTMLPresentation();
    $('#filename').hidden = reviewNav.hidden = $('main').hidden = false;
  }
  if (renamed) {
    $('#filename').textContent = snapshot.path;
    document.title = shared && workspace ? 'Workspace · doct' : `${snapshot.path} · doct`;
  }
  if (draft?.op === 'edit' && (switched || !currentEdit(snapshot))) {
    if (draft.instance !== snapshot.instance || untouchedEdit()) {
      closeComposer();
      if (!saving) notify('The message changed or is unavailable. The editor has been closed.');
    }
  }
  // Preserve a live selection through the first initialization only. Never
  // migrate a recovered draft, or infer the identity of a replacement review.
  if (!switched && !changed && !submitted && draft?.op === 'comment' && !draft.target && !drafts.restored() &&
      draft.revision === snapshot.revision && !view.document_id && snapshot.document_id) {
    draft.expected_document_id = snapshot.document_id;
  }
  const dismissed = switched && $('dialog[open]');
  if (switched) {
    // readUpdates rejects a changed login before render. Losing the review
    // invalidates the target, not the signed-in reviewer's unsent text.
    collaboration.detach(replaced ? 'The review changed.' : 'The review session changed.');
    questions.clear();
    reader.clear();
    room.clear();
    follow = null;
    closeDialog();
    showTrash(false);
    if (draft) draft.revision = null;
    // Keep unsent text for copying, but never bind it to a replacement
    // review, even if the original sidecar or matching IDs reappear.
    if (replaced && draft?.op === 'reply') draft.id = null;
    if (replaced && draft?.op === 'edit') draft.id = draft.parent = null;
  }
  const inspected = placement.target || moving;
  if (inspected && (switched || changed || !snapshot.threads.some(t =>
      t.id === inspected.id && !t.target && t.controls[0].guard === inspected.guard))) {
    if (placement.target) {
      placement.close();
      // The modal has restored its opener. Carry that control, not the
      // dismissed dialog button, across the imminent margin rebuild.
      if (!switched) focused = document.activeElement;
    }
    clearSelection();
    notify('The document or discussion changed. Open Reattach again to review the current text.');
  }
  if (changed || switched) {
    if (draft && draft.op !== 'edit' && !draft.private) draft.revision = null;
    CSS.highlights?.delete('draft');
    if (selected || moving) notify('Document changed. Please select the passage again.');
    if (selected || switched) clearSelection();
  }
  const replacement = !switched && marginFocus(focused);
  const focusTop = replacement && visibleMarginTop(focused);
  if (changed) placementText = markdown;
  if (redraw) {
    draftMatch = null;
    renderDocument(markdown, html, changed ? bytes : source);
  }
  view = snapshot;
  presence.bind(view, updates.prefix);
  artifacts.render(view);
  if (initial && view.presentation) {
    presentation = createPresentation({
      signal: updates.signal, login: updates.login, request, room, notify, refresh, clearSelection, encoder, unconfirmed,
      presentationChanged: shared ? sessionChanged : presentationChanged,
      getView: () => view, getDraft: () => draft, synced: () => synced, position, syncTargets,
      restoreTarget, restoreComposition, closeComposer, updateComposer, questions,
      sourceText: (start, end) => decoder.decode(source.subarray(start, end)),
      navigate(id, messageID) {
        selectTarget(id, messageID, {viaLink: true, acknowledge: true});
        focusThread('card');
      }
    });
  }
  if (initial) unconfirmed = null;
  linkedReview ||= view.document_id;
  // Recheck private work against the verified inventory before showing
  // queued answers beside the current prompts.
  questions.verify(redraw);
  if (updates.paused) {
    presentation.resumeDraft(updates.paused);
    updates.paused = null;
  }
  updateComposer();
  questions.render(redraw);
  if (presentation && !presentation.accepting && (searchHit || selected)) clearSelection();
  renderTrash();
  allRanges.clear();
  const scrolls = [];
  const ordered = view.threads.map((thread, index) => {
    const card = threadCard(thread, index, switched ? null : cardFor(thread.id), scrolls);
    const marked = thread.target ? !thread.unhighlighted && thread.location.state === 'attached' : allRanges.has(thread.id);
    const start = marked ? thread.location.start : Infinity;
    return {card, start};
  });
  ordered.sort((a, b) => a.start - b.start);
  const cards = document.createDocumentFragment();
  for (const {card} of ordered) cards.append(card);
  $('#cards').replaceChildren(cards);
  for (const {next, scrollTop, scrollLeft} of scrolls) next.scrollTo(scrollLeft, scrollTop);
  drafts.update();
  reader.update(view, markdown);
  collaboration.update(reviewer);
  rounds.update(redraw);
  // Invalidate a copied link or prompt if its target disappears. A concurrent
  // change to a still-visible target will be rejected by its original guard.
  if (pending) {
    const isMessage = pending.op === 'delete' || pending.kind === 'message';
    const target = isMessage ? messageFor(pending.id) : cardFor(pending.thread || pending.id);
    const available = pending.kind === 'document' || (pending.kind === 'passage' ?
      pending.revision === view.revision : target && !target.classList.contains('deleted'));
    if (!available) closeDialog();
    else if (statusGuard && view.threads.find(t => t.id === pending.id)?.controls[0].guard !== statusGuard) {
      closeDialog();
      notify('The discussion changed. Review it before trying again.');
    }
  }
  if (replacement) {
    const target = replacement();
    if (target?.getClientRects().length) {
      target.focus({preventScroll: true});
      keepMarginTop(target, focusTop);
    }
  }
  if (initial && workspace) workspace.opened(view);
  if (initial && location.hash) {
    // Only an explicit workspace choice carries a visit through resolution.
    const target = active();
    reader.select(target, {viaLink: true, acknowledge: updates.acknowledge});
    if (workspace?.target.kind === 'passage') showPassage(workspace.target, focusLink);
    else if (workspace?.target.kind === 'document') {
      if (focusLink) article.focus({preventScroll: true});
    } else {
      focusThread(focusLink ? 'card' : null);
      if (updates.searchText) {
        reader.revealWorkspaceHit(target, updates.searchText);
        updates.searchText = undefined;
      }
    }
  }
  if (!initial && changed && workspace?.target.kind === 'passage' && workspace.target.revision !== view.revision) {
    notify('This passage link is stale. The source revision changed.');
  }
  // Restore only lost focus. A heading or source match cannot be identified
  // on a new revision, and a different review may even reuse the card IDs.
  if (readFailure?.contains(focused) && focusLost()) {
    article.focus();
  } else if ((dismissed || (!initial && focused !== document.body)) && focusLost()) {
    reviewToolFocus.visible($(dismissed ? '#commands' : articleFocus ? '#outline' : '#search')).focus();
  }
}

async function request(path, signal, data, reviewer) {
  if (path === '/api/review') checkLogout();
  const options = {signal, mode: 'same-origin', redirect: 'error', cache: 'no-store'};
  const participation = path.endsWith('/api/presence');
  if (reviewer) options.headers = {'Doct-Reviewer': reviewer};
  if (path === '/api/document' && updates?.articleKey) {
    (options.headers ??= {})['Doct-Article'] = updates.articleKey;
  }
  if (path === '/api/logout' || (participation && data.op === 'leave')) options.keepalive = true;
  if (data) {
    options.method = 'POST';
    // Firefox can send Origin: null on POST under the page's no-referrer policy.
    options.referrerPolicy = 'same-origin';
    const sealed = path === '/api/review';
    options.headers = {'Content-Type': sealed ? 'application/octet-stream' : 'application/json'};
    options.body = sealed ? data : JSON.stringify(data);
    if (participation && (options.body.length > 4096 || encoder.encode(options.body).length > 4096)) {
      throw new RangeError('Presence request is too large.');
    }
  }
  if (path.endsWith('/api/document') || path.endsWith('/api/threads')) {
    (options.headers ??= {})['Doct-Questions'] = '1';
    options.headers['Doct-HTML-Artifacts'] = '1';
  }
  const response = await fetch(path, options);
  // Both refresh and a presentation's pre-send probe read this binding.
  // A missing presentation can also be discovered by the submission itself.
  const {status} = response;
  if (path === '/api/document' && !signal?.aborted) checkLogout();
  const denied = status === 403 || status === 404;
  const refused = path === '/api/document' && (status === 401 || denied);
  const missing = path === '/api/review' && status === 404;
  if (!signal?.aborted && shared && (path === '/api/document' || path === '/api/review' ||
      (participation && data.op !== 'leave' && data.instance === view?.instance))) {
    const issued = path === '/api/document' && browserLogin(response.headers);
    const reviewerID = issued?.reviewerID;
    const expected = view?.presentation?.reviewer_id ?? updates?.login?.reviewerID ?? unconfirmed?.scope.reviewer_id;
    if (reviewerID) observeLogin(issued, expected);
    if (!signal?.aborted && updates?.paused && reviewerID && compareLogin(issued, updates.login) !== 0) {
      sessionChanged();
    } else if (!signal?.aborted && denied && (reviewerID || expected)) {
      // Presence may discover source loss first. Its login can justify
      // hiding a draft, never restoring it or advancing a login baseline.
      if (!pauseDraft(participation ? browserLogin(response.headers) : issued)) {
        signInRequired('This review is unavailable. Sign out or sign in again when the review is available.', {mayBeSignedIn: true});
      }
    } else if (status === 401 && !participation && (protectedReview() || updates?.paused || unconfirmed)) {
      signInRequired('Your session ended. Sign in again to continue.');
    }
  }
  if (!signal?.aborted && view && (refused || (presentation && missing))) {
    rounds.accessLost();
    collaboration.setOrigin();
    reader.clearMatch();
    if (presentation) {
      updates.refused = true;
      if (synced) setConnection('Retrying', 'Review unavailable.', status);
    }
  }
  // Submission and presence handle status directly, without trusting an error body.
  if (response.ok || path === '/api/review' || participation) return response;
  // Credential and binding loss invalidate the view even if the body is lost.
  const error = new Error(status === 401 ? 'Sign in required.' :
    status === 404 && workspace ? 'Document unavailable.' :
    refused ? 'Review unavailable.' : (await response.json()).error);
  error.status = status;
  throw error;
}

function setConnection(status, detail = '', readStatus) {
  const live = status === 'Live';
  if (live !== synced) {
    synced = live;
    // A rejected listener can bypass render entirely. Neither the preview
    // nor a manual choice can outlive the source we can still verify.
    if (!live && (placement.target || moving)) {
      placement.close();
      clearSelection();
      notify('Connection lost. Wait for the review to reconnect, then open Reattach again.');
      $('#notice button').focus();
    }
    for (const opener of document.querySelectorAll('#cards .reattach')) opener.disabled = !live;
  }
  if (synced) rounds.accessRestored();
  if (presentation) presentation.readStatus = readStatus;
  const connection = $('#connection');
  connection.textContent = status;
  connection.title = detail;
  connection.classList.toggle('live', synced);
  if (workspace) {
    $('#proceed').disabled = !synced;
    collaboration.connected(synced);
  }
  if (draft) updateComposer();
  else presentation?.update();
  if (view) drafts.update();
}

// Serialize snapshots and coalesce invalidations during a fetch. Never
// replay a POST: a lost response does not imply a failed write.
let controller, updates, follow;
const workspace = document.documentElement.hasAttribute('data-workspace') ? createWorkspace({
  shared, request, button, copy: copyLink, notify, connection: setConnection, refresh: recheck,
  account: showAccount,
  drafts,
  expired: () => signInRequired(workspace.instance ? 'Your session ended. Sign in again to continue.' : ''),
  changed() {
    if (shared) return sessionChanged();
    disconnect();
    clearReview(true);
    workspace.stop();
    notify('Workspace changed. Reload to open a new session.');
  },
  detachEdit() {
    if (draft?.op !== 'edit') return;
    const text = message.value && !untouchedEdit() ? message.value : '';
    closeComposer();
    return text;
  },
  leave(unavailable) {
    // Comments and replies already have scoped recovery unless the review
    // is unavailable. Edits and collaboration inputs have no such checkpoint.
    const unsent = collaboration.unsent();
    if (unavailable) drafts.detach();
    disconnect(!unavailable);
    clearReview();
    $('#account').hidden = !shared;
    setConnection('Connecting');
    return unsent;
  },
  open(target, acknowledge, searchText) {
    controller = new AbortController();
    updates = {signal: controller.signal, documentID: target.document, prefix: `/d/${target.document}`, acknowledge, searchText};
    refresh();
  }
}) : null;
if (!workspace) $('#workspace').remove();

// Focus restoration and a lost subscription supersede any outstanding GET.
// This must not abort a POST or transfer its result to the next review.
function recheck() {
  updates?.read?.abort();
  refresh();
}

async function refresh() {
  checkLogout();
  const current = updates;
  if (!current) return;
  clearTimeout(current.poll);
  current.pending = true;
  current.refreshing ??= Promise.resolve().then(() => readUpdates(current));
  return current.refreshing;
}

// An authenticated refusal can suspend editable work, not authorize its
// display. Retire the old stream, probes and conditional article together.
function pauseDraft(issued) {
  if (compareLogin(issued, updates?.login) !== 0 || issued.reviewerID !== updates.login.reviewerID) return false;
  if (updates.paused) return true;
  const paused = presentation?.pauseDraft();
  if (!paused) return false;
  disconnect();
  clearReview(true);
  controller = new AbortController();
  updates = {signal: controller.signal, login: issued, paused};
  window.addEventListener('beforeunload', paused.warnBeforeLeaving);
  $('#account').hidden = false;
  setConnection('Retrying', 'Review unavailable.');
  showFirstReadError();
  refresh();
  return true;
}

function showFirstReadError() {
  const existing = article.querySelector('.read-error');
  if (existing) {
    existing.querySelector('[role="status"]').textContent = '';
    return;
  }
  const error = $('#read-error-template').content.cloneNode(true);
  if (updates.paused) {
    error.querySelector('[role="alert"] p').textContent =
      'Keep this tab open. Retry now or wait for the document to return. Your private draft can reopen only in this session.';
  }
  const retry = error.querySelector('button');
  const status = error.querySelector('[role="status"]');
  retry.onclick = () => {
    retry.focus({preventScroll: true});
    status.textContent = 'Trying again…';
    if (updates?.resumeRetry) updates.resumeRetry();
    else if (!updates?.refreshing) refresh();
  };
  article.replaceChildren(error);
  const main = $('main');
  if (main.hidden) {
    $('#threads').hidden = true;
    main.hidden = false;
  }
}

function presentationChanged() {
  // A mismatched snapshot never reaches render. End the pass here without
  // clearing the private presentation queue the reviewer may need to copy.
  rounds.listenerChanged();
  reader.clearMatch();
  disconnect();
  setConnection('Session changed');
  notify('Review session changed. Copy any private work before reloading to open the new session.');
}

async function readUpdates(current) {
  const {signal} = current;
  const streaming = () => !current.events || current.events.readyState === EventSource.OPEN;
  // Before the first render or in a scoped session, don't let a reconnecting
  // stream block document reads. A revoked stream looks like a network failure.
  const connected = () => !signal.aborted && (!view || workspace || shared || presentation || streaming());
  let delay = 500;
  while (current.pending && connected()) {
    // Verify the login and document *after* settling a paused send.
    // A sign-out or session change meanwhile retires this read as usual.
    if (current.paused?.settled) {
      await current.paused.settled;
      if (!connected()) break;
      current.paused.settled = null;
    }
    current.pending = false;
    current.refused = false;
    let snapshot, text, articleKey, login;
    const reviewer = collaboration.requestedHandle();
    const read = workspace ? new AbortController() : null;
    if (read) current.read = read;
    try {
      const deadline = read ? AbortSignal.any([signal, read.signal, AbortSignal.timeout(15000)]) :
        presentation || current.paused ? AbortSignal.any([signal, AbortSignal.timeout(15000)]) : signal;
      const response = await request(`${current.prefix || ''}/api/document`, deadline, undefined, reviewer);
      text = await documentText(response);
      if (!connected()) break;
      // A presentation refusal in a concurrent probe or send supersedes
      // even a successful read that started before that refusal.
      if (read?.signal.aborted || current.refused) continue;
      // Both polling and stream resyncs can return the same snapshot.
      // Leave the margin, scroll positions and draft controls untouched.
      if (text !== current.displayed || reviewer !== current.displayedReviewer) {
        snapshot = JSON.parse(text);
        articleKey = response.headers.get('Doct-Article');
        if (shared && !view && snapshot.presentation) login = browserLogin(response.headers);
      }
    } catch (error) {
      if (read?.signal.aborted) continue;
      if (shared && !signal.aborted && error.status === 401) {
        if (view || current.authenticated || workspace?.instance) return signInRequired('Your session ended. Sign in again to continue.');
        return signInRequired(current.actor ? 'Sign-in failed. Allow cookies for this site and try again.' : '');
      }
      if (workspace && !signal.aborted && error.status === 404) return workspace.fail();
      // Retry missed reads even without another edit. A disconnected
      // stream will send a new initial event on reconnect.
      if (connected()) {
        // A server-side read error comes after authentication.
        if (shared && error.status === 500) current.authenticated = true;
        presence.unavailable();
        if (!view) showFirstReadError();
        setConnection('Retrying', view ? error.message : 'Could not load the document.', error.status);
        // A closed stream and a failing document endpoint must not leave
        // a revoked login on screen when the workspace is still reachable.
        let retryRequested = false;
        if (shared && workspace?.instance && current.events?.readyState !== EventSource.OPEN) {
          current.resumeRetry = () => { retryRequested = true; };
          await workspace.checkLogin(AbortSignal.any([signal, read.signal]));
          current.resumeRetry = null;
        }
        if (signal.aborted) break;
        if (!retryRequested) await new Promise(resolve => {
          const timer = setTimeout(resume, delay);
          current.resumeRetry = resume;
          function resume() {
            clearTimeout(timer);
            current.resumeRetry = null;
            resolve();
          }
        });
        delay = Math.min(delay * 2, 10000);
        current.pending = true;
      }
      continue;
    }
    delay = 500;
    if (snapshot) {
      let bytes;
      if (workspace) {
        if (!workspace.accept(snapshot)) return;
        if (snapshot.document_id !== current.documentID) return workspace.fail();
        if (!view) {
          bytes = encoder.encode(snapshot.markdown);
          const problem = workspace.check(snapshot, bytes);
          if (problem) return workspace.fail(problem);
        }
      } else if (shared) {
        // A cookie belongs to the browser, not the tab. Never transfer a
        // selection or draft to a replacement login, even for the same name.
        const actor = view?.actor || current.actor;
        if (!view && orderedLogin(current.login) && (compareLogin(login, current.login) !== 0 ||
            login.reviewerID !== current.login.reviewerID)) return sessionChanged(snapshot);
        if (current.paused && (!current.paused.matches(snapshot) || typeof snapshot.markdown !== 'string' ||
            !Array.isArray(snapshot.threads))) return sessionChanged(snapshot);
        if (!snapshot.actor || snapshot.actor.agent || (view && (view.instance !== snapshot.instance ||
            view.actor.source_write !== snapshot.actor.source_write)) ||
            (actor && (actor.name !== snapshot.actor.name || actor.role !== snapshot.actor.role))) {
          return sessionChanged(snapshot);
        }
      }
      // A presentation queue belongs to this tab's original binding. Stop
      // here rather than displaying its private work alongside a new review.
      if (presentation || Object.hasOwn(snapshot, 'presentation')) {
        const metadata = snapshot.presentation;
        const validAccount = shared ? (
          ['reader', 'commenter'].includes(snapshot.actor?.role) && !snapshot.actor.source_write &&
          typeof metadata?.reviewer_id === 'string' && !!metadata.reviewer_id &&
          typeof metadata.can_finish === 'boolean' && (!metadata.can_finish || snapshot.actor.role === 'commenter')
        ) : !snapshot.actor;
        if (!validAccount || workspace || !metadata?.review_id ||
            !snapshot.instance || !snapshot.document_id || !snapshot.revision || (view && !presentation?.matches(snapshot))) {
          return shared ? sessionChanged(snapshot) : presentationChanged();
        }
      }
      if (snapshot.question_scan === 'complete' && snapshot.questions?.length) bytes ??= encoder.encode(snapshot.markdown);
      await checkQuestions(snapshot, bytes, text);
      checkLogout();
      if (!connected()) break;
      if (read?.signal.aborted || current.refused) continue;
      if (shared && !workspace && !view) {
        if (unconfirmed && !samePendingScope(snapshot)) unconfirmed = null;
        // Another tab can replace the cookie between login and this read.
        // Only the login that supplied the accepted view dates new work.
        current.login = login?.reviewerID === snapshot.presentation?.reviewer_id ? login : undefined;
        showAccount(snapshot.actor, snapshot.presentation);
      }
      render(snapshot, reviewer, bytes);
      // Only a rendered article can satisfy a later conditional read. A
      // submission probe, superseded GET or previous login cannot supply it.
      if (snapshot.html) current.articleKey = articleKey;
      else if (articleKey !== current.articleKey) current.articleKey = null;
      current.displayed = articleKey && snapshot.html ? null : text;
      current.displayedReviewer = reviewer;
    }
    if (!synced && !current.pending && streaming()) setConnection('Live');
    if (follow && !current.pending) {
      // A return to the same control can follow another interaction, so only
      // reclaim focus that has stayed parked since the editor closed.
      const parked = follow.posting && !reviewTools.open && document.activeElement === follow.focus &&
        reviewToolFocus.generation() === follow.focusGeneration;
      if (follow.review === view.document_id && follow.hash === location.hash &&
          (!follow.posting || parked) && cardFor(follow.thread)) {
        selectTarget(follow.thread, follow.message);
        focusThread('follow', follow.suggestion);
      }
      follow = null;
    }
  }
  current.refreshing = null;
  if (signal.aborted) return;
  if (!current.started) subscribe(current);
  else if (!current.events) current.poll = setTimeout(refresh, 1500);
}

function oversizedAuthor(name) {
  if ((!workspace && !presentation) || (name.length <= 4096 && encoder.encode(name).length <= 4096)) return false;
  notify(presentation ? 'Use at most 4,096 bytes for the reviewer.' : 'Use at most 4,096 bytes for the workspace author.');
  room.focusReviewer();
  return true;
}

async function save(action) {
  if (saving || !view || protectedReview()) return;
  if (!synced) return notify('Wait for the review to reconnect before saving.');
  const posting = action.op === 'comment' || action.op === 'reply' || action.op === 'edit';
  if (!shared && (action.op === 'comment' || action.op === 'reply' || action.op === 'highlight')) {
    if (!nonblank(author.value)) {
      notify('Enter an author name.');
      return room.focusReviewer();
    }
    action.author = author.value;
  }
  if (action.author && oversizedAuthor(action.author)) return;
  saving = true;
  syncTargets();
  notify('');
  const originalSelection = selected;
  action.instance ??= view.instance;
  const documentID = view.document_id;
  const hash = location.hash;
  const signal = shared || workspace || presentation ? updates.signal : undefined;
  if (workspace) action.document_id = documentID;
  const recoverable = posting && action.op !== 'edit';
  const clearDisabled = $('#clear-name').disabled;
  if (posting) {
    submitted = true;
    message.readOnly = $('#post').disabled = $('#cancel').disabled = true;
    author.disabled = $('#clear-name').disabled = true;
    if (workspace || presentation) updates.clearDisabled = clearDisabled;
    if (recoverable) drafts.sending();
  }
  try {
    const response = await request(`${updates.prefix || ''}/api/threads`, signal, action);
    const result = await response.json();
    if (signal?.aborted) return;
    if (workspace && (result.document_id !== documentID || result.instance !== action.instance)) {
      if (result.instance && result.instance !== action.instance) return workspace.changed();
      if (recoverable) drafts.uncertain();
      setConnection('Reconnecting');
      notify('Could not verify the save. Check this review before trying again.');
      return;
    }
    if (posting) {
      preserveMargin(() => {
        closeComposer();
        drafts.finish();
      });
    }
    if (originalSelection && originalSelection === selected) clearSelection();
    if (action.instance === view.instance && (!documentID || documentID === view.document_id) &&
        hash === location.hash && (!posting || focusLost())) {
      if (action.op === 'delete-thread') {
        showTrash(true);
      } else if (action.op !== 'delete') {
        const target = active();
        const preserve = target.thread?.id === result.thread.id && target.id;
        const suggestion = action.op === 'suggest' ? result.thread.suggestions.at(-1).id :
          action.op === 'accept' || action.op === 'reject' ? action.id : null;
        follow = {review: result.document_id, thread: result.thread.id, hash, posting, suggestion,
          message: action.op === 'edit' ? action.id : suggestion ? null : preserve};
      }
    }
    return true;
  } catch (error) {
    if (signal?.aborted) return;
    if (shared && error.status === 401) return signInRequired('Your session ended. Sign in again to continue.');
    if (workspace && error.status === 404) return workspace.fail();
    if (recoverable) {
      if (error.status >= 400 && error.status < 500) drafts.rejected();
      else drafts.uncertain();
    }
    if (workspace || (shared && (error.status === 409 || error.status === 403))) setConnection('Reconnecting');
    if (error.status === 403 &&
        (error.message === 'untrusted host or origin' || error.message === 'expected same-origin request')) {
      notify('Change not saved. The server could not verify the request origin. Copy any draft before leaving this page. ' +
        'Check the URL printed by doct serve or try another browser.');
    } else {
      notify(`${error.message} Check the review before trying again.`);
    }
  } finally {
    if (!signal?.aborted) {
      saving = false;
      if (posting) {
        message.readOnly = $('#cancel').disabled = author.disabled = false;
        $('#clear-name').disabled = clearDisabled;
        updateComposer();
        if (focusLost()) {
          const target = draft ? message : reviewToolFocus.visible($('#search'));
          target.focus();
          if (!draft && follow?.posting) {
            follow.focus = target;
            follow.focusGeneration = reviewToolFocus.generation();
          }
        }
      } else syncTargets();
      refresh();
    }
  }
}

function disconnect(leavePresence = false) {
  if (updates?.paused) {
    window.removeEventListener('beforeunload', updates.paused.warnBeforeLeaving);
    updates.paused.vault?.close();
    updates.paused = null;
  }
  presence.clear(leavePresence);
  controller?.abort();
  loginAttempt = null;
  if (updates?.clearDisabled !== undefined && author.disabled) {
    author.disabled = false;
    $('#clear-name').disabled = updates.clearDisabled;
  }
  clearTimeout(updates?.poll);
  updates?.resumeRetry?.();
  updates = null;
  setConnection('Reconnecting');
}

function clearReview(endSession = false) {
  presentation?.clear();
  presentation = null;
  questions.clear();
  collaboration.clear();
  rounds.clear();
  reader.clear(endSession);
  drafts.reset(endSession);
  placement.close();
  room.clear();
  closeDialog();
  showTrash(false);
  $('#recoveries').replaceChildren();
  $('#trash-note').textContent = $('#link-warning').textContent = '';
  $('#link-warning').hidden = $('#show-trash').hidden = true;
  clearSelection();
  artifacts.clear();
  markedTargets.length = 0;
  markedPassage = null;
  passageMarker.hidden = true;
  ranges.clear();
  allRanges.clear();
  CSS.highlights?.clear();
  source = sourceRuns = runs = placementText = view = draft = draftMatch = follow = linkedReview = null;
  positions.length = 0;
  composerDetails.open = false;
  composerDetails.querySelector('p').textContent = '';
  saving = submitted = synced = message.readOnly = $('#cancel').disabled = false;
  reviewTools.open = false;
  composer.hidden = $('main').hidden = reviewNav.hidden = $('#filename').hidden = true;
  $('#account').hidden = $('#permissions').hidden = true;
  article.replaceChildren();
  $('#cards').replaceChildren();
  for (const element of [$('#filename'), $('#name'), $('#role'), $('#permissions'), $('#count'),
    $('#total'), $('#warning'), composerTarget, composer.querySelector('blockquote')]) element.textContent = '';
  $('#name').removeAttribute('title');
  document.title = 'doct';
  message.value = token.value = '';
  notify('');
}

function samePendingActor(actor) {
  return actor?.role === 'commenter' && !actor.agent && !actor.source_write && actor.name === unconfirmed.scope.author;
}

function samePendingScope(snapshot) {
  const {origin, scope, snapshot: saved} = unconfirmed;
  const metadata = snapshot.presentation;
  return origin === location.origin && samePendingActor(snapshot.actor) &&
    metadata?.reviewer_id === scope.reviewer_id && metadata.review_id === scope.review_id &&
    snapshot.document_id === scope.document_id && (!saved.pending.intent.finish || metadata.can_finish === true);
}

function signInRequired(note, {signingOut = false, discard = false, changed = false, mayBeSignedIn = changed, snapshot} = {}) {
  const protectedCommenter = protectedReview() && view.actor.role === 'commenter';
  const epoch = logoutEpoch();
  // Do this before disconnect releases the vault and clears the active UI.
  // A new login can supersede the cookie without undoing an explicit logout.
  discard ||= signingOut || epoch !== seenLogout;
  seenLogout = epoch;
  if (discard) unconfirmed = null;
  else {
    if (protectedCommenter) unconfirmed = presentation.suspend();
    // A snapshot can also prove a document or capability mismatch.
    if (unconfirmed && snapshot?.actor && !samePendingScope(snapshot)) unconfirmed = null;
  }
  if (unconfirmed) {
    note += ` To recover the unconfirmed submission, sign in with the same account and open ${$('#preview-review').textContent}.`;
  } else if (protectedCommenter && !discard && !changed) {
    note += ` To recover a protected draft, sign in with the same account and use your recovery code in ${$('#preview-review').textContent}.`;
  }
  disconnect(signingOut);
  if (workspace ? workspace.instance : view && (location.hash.startsWith('#thread-') || location.hash.startsWith('#message?'))) {
    history.replaceState(null, '', location.pathname + location.search);
  }
  workspace?.stop();
  clearReview(true);
  // A refused read doesn't revoke the cookie. No stale account label or
  // instance survives clearReview; sign-out targets the current cookie.
  $('#account').hidden = !mayBeSignedIn;
  $('#connection').hidden = true;
  $('#session-note').textContent = note;
  $('#login-error').textContent = '';
  $('#retry-logout').hidden = true;
  $('#retry-logout').onclick = null;
  login.hidden = false;
  $('#credentials').hidden = $('#signin').disabled = token.disabled = signingOut;
  if (!signingOut) token.focus();
}

function sessionChanged(snapshot, discard = false) {
  signInRequired('The active session changed. Reload to use it, sign out or sign in again.', {changed: true, snapshot, discard});
}

// Only the opaque logout marker is persisted. Unlike a notification, it
// is still observable if a tab next sees the cookie after another login.
const logoutKey = 'doct:logout';
let authChanges, seenLogout, settlingLogin, loginAttempt;

function reviewerBinding(value) {
  return typeof value === 'string' && /^[0-9a-f]{64}$/.test(value) ? value : null;
}

function browserLogin(headers) {
  const reviewerID = reviewerBinding(headers.get('Doct-Reviewer-ID'));
  if (!reviewerID) return;
  return {reviewerID, listener: headers.get('Doct-Listener'), order: Number(headers.get('Doct-Login-Order'))};
}

function orderedLogin(login) {
  return typeof login?.listener === 'string' && login.listener.length > 0 && login.listener.length <= 128 &&
    Number.isSafeInteger(login.order) && login.order > 0;
}

// Orders are comparable only within one listener. A notice is never a
// credential or evidence that the current cookie belongs to its sender.
function compareLogin(notice, login) {
  if (!orderedLogin(login) || !orderedLogin(notice) || notice.listener !== login.listener) return null;
  return notice.order - login.order;
}

function pendingLogins() {
  return unconfirmed?.logins ?? presentation?.pendingLogins;
}

// Only authenticated login and document responses establish a new baseline,
// including a read that identified the reviewer but couldn't load the file.
function observeLogin(issued, expected, signingIn = false) {
  const pending = pendingLogins();
  if ((expected && issued.reviewerID !== expected) || pending?.mismatches?.has(issued.listener)) {
    if (signingIn) unconfirmed = null;
    else sessionChanged(undefined, true);
    return;
  }
  if (!pending || !orderedLogin(issued)) return;
  // Keep the evidence with this send, including across restores. Don't let
  // an older response move the current baseline back to a prior listener.
  if (issued.listener === pending.prepared.listener || pending.resumed?.has(issued.listener)) {
    if (compareLogin(issued, pending.latest) > 0) pending.latest = issued;
    return;
  }
  const resumed = pending.resumed ??= new Set();
  if (resumed.size >= 16) {
    signInRequired('Too many restarts to recover this submission. Ask the host to check feedback before sending again. Reload to continue or sign out.',
      {discard: true, mayBeSignedIn: true});
    return;
  }
  resumed.add(issued.listener);
  pending.latest = issued;
}

function switchAfterSend(notice, pending) {
  const reviewerID = reviewerBinding(notice.reviewerID);
  if (!pending || !reviewerID || reviewerID === pending.prepared.reviewerID || !orderedLogin(notice)) return false;
  if (notice.listener === pending.prepared.listener) return compareLogin(notice, pending.prepared) > 0;
  // Even the first login on a verified resume is newer than the send.
  if (pending.resumed?.has(notice.listener)) return true;
  // A quarantined tab may have no active reads. Keep only bounded, discard-only
  // hints for this send: a delayed notice from a previous listener is harmless
  // unless an authenticated response identifies that listener after the send.
  const hints = pending.mismatches ??= new Set();
  hints.add(notice.listener);
  if (hints.size > 8) hints.delete(hints.values().next().value);
  return false;
}

function logoutEpoch() {
  if (!shared) return;
  try {
    return localStorage.getItem(logoutKey);
  } catch (error) {
    if (error.name !== 'SecurityError') throw error;
  }
}

function checkLogout() {
  const epoch = logoutEpoch();
  // A queued form has its own baseline, even on a blank sign-in screen.
  // A storage event or refresh can advance seenLogout while it waits.
  if (epoch === (loginAttempt ? loginAttempt.epoch : seenLogout)) return false;
  seenLogout = epoch;
  if (protectedReview() || updates?.paused || unconfirmed || loginAttempt) {
    forgetOtherTabLogin();
    return true;
  }
  invalidateFirstRead();
  return false;
}

function forgetOtherTabLogin() {
  signInRequired('Someone requested a sign-out in another tab. Check that tab for confirmation or choose Sign out here.',
    {discard: true, mayBeSignedIn: true});
}

function invalidateFirstRead() {
  if (!view && !workspace && updates) {
    // Don't display an initial response sent under the previous cookie.
    updates.refused = updates.pending = true;
  }
}

if (shared) window.addEventListener('storage', event => {
  if (event.key === logoutKey || event.key === null) {
    checkLogout();
    if (updates?.pending) refresh();
  }
});

// Queue both kinds of cookie change through response headers. Document
// reads and parsing the actor body don't need to hold the origin lock.
async function changeCookie(waiting, submit) {
  let started = false;
  function run() {
    waiting.throwIfAborted();
    started = true;
    return submit();
  }
  try {
    if (navigator.locks) return await navigator.locks.request('doct:login', {signal: waiting}, run);
  } catch (error) {
    // Storage policy may deny the lock. Never replay a dispatched POST.
    if (started || error.name !== 'SecurityError') throw error;
  }
  return run();
}

function signInRequest(credentials, signal) {
  const waiting = AbortSignal.any([signal, AbortSignal.timeout(15000)]);
  return changeCookie(waiting, async () => {
    if (checkLogout()) return;
    // Once sent, UI teardown can't undo Set-Cookie. Finish the bounded
    // request and publish its notice before releasing the next change.
    const channel = authChanges;
    try {
      settlingLogin = request('/api/login', AbortSignal.timeout(15000), credentials);
      const response = await settlingLogin;
      const issued = browserLogin(response.headers);
      channel?.postMessage(issued ? {type: 'login', ...issued} : 'login');
      if (!signal.aborted && issued) {
        observeLogin(issued, unconfirmed?.scope.reviewer_id, true);
      } else if (issued && channel === authChanges) {
        const pending = pendingLogins();
        if (pending) observeLogin(issued, pending.prepared.reviewerID);
      }
      return {response, issued};
    } finally {
      if (channel !== authChanges) channel?.close();
      settlingLogin = null;
    }
  });
}

login.onsubmit = async event => {
  event.preventDefault();
  if (!shared || token.disabled) return;
  const credentials = {token: token.value};
  // Discard work predating a missed logout, not this new explicit sign-in.
  checkLogout();
  const attempt = loginAttempt = {epoch: seenLogout};
  $('#login-error').textContent = '';
  $('#session-note').textContent = 'Signing in…';
  token.disabled = $('#signin').disabled = true;
  // Set-Cookie can take effect before fetch or the actor body completes.
  // A rejected retry also says nothing about an earlier uncertain login.
  const previousSession = !$('#account').hidden;
  $('#account').hidden = false;
  controller = new AbortController();
  const {signal} = controller;
  const pending = signInRequest(credentials, signal);
  token.value = '';
  try {
    const result = await pending;
    if (signal.aborted || checkLogout()) return;
    const actor = await result.response.json();
    if (signal.aborted || checkLogout()) return;
    loginAttempt = null;
    if (unconfirmed && !samePendingActor(actor)) unconfirmed = null;
    start(actor, result.issued);
  } catch (error) {
    if (signal.aborted || checkLogout()) return;
    signInRequired('');
    if (error.status === 401 && !previousSession && !attempt.peerLogin) {
      $('#login-error').textContent = 'That access token was not accepted. Check it and try again.';
      return;
    }
    $('#account').hidden = false;
    $('#login-error').textContent = (error.status === 401 ? 'That access token was not accepted.' : 'Could not confirm sign-in.') +
      ' A session may be active. Reload to check or sign out before leaving.';
  }
};

async function signOut(instance) {
  try {
    localStorage.setItem(logoutKey, crypto.randomUUID());
  } catch (error) {
    if (error.name !== 'SecurityError' && error.name !== 'QuotaExceededError') throw error;
    authChanges?.postMessage('logout-without-storage');
  }
  signInRequired('Signing out…', {signingOut: true});
  controller = new AbortController();
  const {signal} = controller;
  try {
    // Queue now, before any subsequent sign-in. Allow a dispatched login
    // its full 15 s to settle. Page teardown cancels only the UI, never
    // the keepalive POST, and a queue timeout must not bypass the lock.
    await changeCookie(AbortSignal.timeout(30000), async () => {
      // Without Web Locks this tab can still have a POST in flight.
      // Only a dispatched request sets settlingLogin, never a lock waiter.
      if (settlingLogin) await Promise.allSettled([settlingLogin]);
      await request('/api/logout', AbortSignal.timeout(15000), {instance});
    });
    authChanges?.postMessage('logout');
    if (!signal.aborted) signInRequired('You signed out.');
  } catch (error) {
    if (signal.aborted) return;
    if (error.status === 401) return signInRequired('Your session ended.');
    if (error.status === 409) return sessionChanged();
    $('#session-note').textContent = '';
    $('#login-error').textContent = 'Could not confirm sign-out. Try again or clear cookies for this site before leaving.';
    $('#retry-logout').hidden = false;
    $('#retry-logout').onclick = () => signOut(instance);
  }
}
// Guard against a changed login whenever a snapshot supplied an instance.
// Before that, logout revokes the browser's current cookie.
$('#logout').onclick = () => signOut(view?.instance ?? updates?.paused?.snapshot.instance ?? workspace?.instance);

function start(actor, issued) {
  if (!authChanges && shared && typeof BroadcastChannel === 'function') {
    authChanges = new BroadcastChannel('doct:auth-changed');
    authChanges.onmessage = ({data}) => {
      if (checkLogout()) return;
      if (protectedReview() || updates?.paused || unconfirmed || loginAttempt) {
        if (data === 'logout-without-storage') {
          forgetOtherTabLogin();
        } else if (data === 'login' || data?.type === 'login') {
          // A switch can outlive its cookie but arrive after a newer view.
          // Date the frozen send separately, even after an explicit restore.
          const pending = pendingLogins();
          const discard = switchAfterSend(data, pending);
          // A peer can invalidate an older send, but it doesn't cancel
          // this form or select an account for the person signing in.
          if (loginAttempt) {
            if (discard) unconfirmed = null;
            loginAttempt.peerLogin = true;
            return;
          }
          if (!discard) {
            const difference = compareLogin(data, updates?.login ?? pending?.latest);
            if (difference === null) return refresh();
            if (difference <= 0) return;
          }
          sessionChanged(undefined, discard);
          start();
        }
      } else {
        invalidateFirstRead();
        if (updates?.pending) refresh();
      }
    };
  }
  login.hidden = true;
  $('#connection').hidden = false;
  $('.identity').hidden = shared;
  // A fresh tab may already have an HttpOnly cookie. Keep sign-out
  // available even if the first snapshot stalls or never arrives.
  $('#account').hidden = !shared;
  if (actor && !issued) showAccount(actor);
  if (workspace) return workspace.start(actor);
  if (!shared) $('#filename').hidden = reviewNav.hidden = $('main').hidden = false;
  if (!CSS.highlights) notify('This browser cannot display passage highlights. Use a browser with CSS Highlight support.');
  setConnection('Connecting');
  controller = new AbortController();
  updates = {signal: controller.signal, actor, login: issued};
  // Don't open a stream until the shared session has been authenticated.
  if (shared) refresh();
  else subscribe(updates);
}

window.onpageshow = () => {
  seenLogout = logoutEpoch();
  start();
};
window.onpagehide = () => {
  // A dispatched sign-in still owns its outgoing notice until settlement.
  if (authChanges && settlingLogin) authChanges.onmessage = null;
  else authChanges?.close();
  authChanges = unconfirmed = null;
  disconnect(true);
  // The back/forward cache must not restore another user's document.
  workspace?.stop();
  if (shared || workspace || presentation) clearReview(true);
};
document.onvisibilitychange = () => {
  if (!workspace && shared && !document.hidden) refresh();
};

// HTTP/1.1 browsers commonly share six connections across tabs. Reserve
// room for page loads, snapshots and writes by limiting long-lived streams.
async function subscribe(current) {
  current.started = true;
  const {signal} = current;
  try {
    for (let slot = 0; navigator.locks && slot < 4; slot++) {
      const held = await navigator.locks.request(`doct:events:${slot}`, {ifAvailable: true}, lock => {
        if (!lock || signal.aborted) return;
        const events = new EventSource(`${current.prefix || ''}/api/events`);
        current.events = events;
        events.onmessage = event => {
          if (signal.aborted) return;
          if (workspace) {
            const binding = JSON.parse(event.data);
            if (binding.instance !== workspace.instance) return workspace.changed();
            if (binding.document_id !== current.documentID) return workspace.fail();
          }
          refresh();
        };
        // Keep the lock through native reconnects. Release it when leaving
        // (including back/forward caching) or if the stream fails permanently.
        return new Promise(release => {
          signal.addEventListener('abort', () => {
            events.close();
            release(true);
          });
          events.onerror = () => {
            if (signal.aborted) return;
            presence.unavailable();
            setConnection('Reconnecting');
            if (events.readyState === EventSource.CLOSED) release(true);
            if (workspace) recheck();
            else if (protectedReview() || ((shared || presentation) && events.readyState !== EventSource.CLOSED)) refresh();
          };
        });
      });
      if (held || signal.aborted) break;
    }
  } catch (error) {
    // Storage policy can deny Web Locks even where the API is present.
    if (error.name !== 'SecurityError') throw error;
  }
  if (!signal.aborted) {
    current.events = null;
    refresh();
  }
}
