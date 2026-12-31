import {targetLabel} from './artifacts.js';
import {answerWarning} from './questions.js';
import {firstVisibleFragment} from './room.js';

const $ = selector => document.querySelector(selector);
const article = $('#document');
const finder = $('#finder');
const query = $('#query');
const author = $('#filter-author');
const assignee = $('#filter-assignee');
const status = $('#filter-status');
const unread = $('#filter-unread');
const results = $('#results');
const more = $('#more-results');
const context = $('#source-match');
const pageSize = 50;
const literal = text => text.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
const headingSelector = 'h1,h2,h3,h4,h5,h6';
const closedDisclosure = 'details[data-doct-disclosure]:not([open])';
const annotation = '[data-ghost], .question-link';
export const isHTML = path => /\.html?$/i.test(path);

// Only deliberate visits expand the report. A selection can span several
// disclosures as well as start and end inside the same nested one.
export function revealPassage(range) {
  const root = range.commonAncestorContainer;
  const element = root.nodeType === Node.TEXT_NODE ? root.parentElement : root;
  revealHTMLAncestors(element);
  if (element.matches(closedDisclosure)) element.open = true;
  if (root.nodeType === Node.ELEMENT_NODE) {
    for (const details of root.querySelectorAll(closedDisclosure)) {
      if (range.intersectsNode(details)) details.open = true;
    }
  }
  return revealSource(range);
}

// Resolve only renderer-owned IDs inside the article. Neither author strings
// nor the current URL participate in lookups or in comment placement.
function curatedSections() {
  const markers = article.querySelectorAll('span[hidden][data-doct-outline]');
  if (markers.length !== 1 || markers[0].hasChildNodes()) return [];
  let entries;
  try {
    entries = JSON.parse(markers[0].dataset.doctOutline);
  } catch (error) {
    if (!(error instanceof SyntaxError)) throw error;
    return [];
  }
  if (!Array.isArray(entries)) return [];
  const targets = new Map();
  for (const node of article.querySelectorAll('[id^="doct-html-"]')) {
    targets.set(node.id, targets.has(node.id) ? null : node);
  }
  const sections = [];
  for (const entry of entries) {
    const {label, target, depth = 1} = entry ?? {};
    if (typeof label !== 'string' || !label.trim() || !Number.isSafeInteger(depth) || depth < 1 ||
        typeof target !== 'string' || !/^doct-html-(0|[1-9]\d*)$/.test(target)) continue;
    const node = targets.get(target);
    if (node) sections.push({node, label, depth});
  }
  return sections;
}

function htmlSections() {
  const sections = curatedSections();
  if (sections.length) return sections;
  // A skipped heading level doesn't create an empty parent. Repeated labels
  // remain separate destinations in document order, even in closed details.
  const levels = [];
  for (const node of article.querySelectorAll(headingSelector)) {
    const level = Number(node.tagName[1]);
    while (levels.at(-1) >= level) levels.pop();
    levels.push(level);
    sections.push({node, depth: levels.length});
  }
  return sections;
}

// Offer whole paragraphs and headings, never a best-effort substring of
// one. An entity at either edge has no mapped endpoint. Interior entities
// and markup are preserved by the same source slicing as a drag selection.
function htmlPassages() {
  const passages = [];
  for (const node of article.querySelectorAll(`p,${headingSelector}`)) {
    if (node.closest(annotation) || node.querySelector(`details,p,${headingSelector}`)) continue;
    const walker = document.createTreeWalker(node, NodeFilter.SHOW_TEXT);
    let first, last;
    for (let text = walker.nextNode(); text; text = walker.nextNode()) {
      if (!/[^\t\n\f\r ]/.test(text.data) || text.parentElement.closest(annotation)) continue;
      first ??= text;
      last = text;
    }
    if (first?.parentElement.matches('span[data-start]') && last.parentElement.matches('span[data-start]')) {
      passages.push({node, first, last});
    }
  }
  return passages;
}

function quoteHit(thread, re, i) {
  const {anchor, original_quote} = thread;
  let index = re ? anchor.quote.search(re) : 0;
  const original = index < 0 && original_quote !== anchor.quote;
  if (original) index = original_quote.search(re);
  if (index >= 0) return {thread, i, original, index};
  if (thread.target) {
    index = targetLabel(thread.target).search(re);
    if (index >= 0) return {thread, i, index, labelQuery: re};
  }
}

const utf8Width = point => point < 128 ? 1 : point < 2048 ? 2 : point < 65536 ? 3 : 4;

// Count bytes once, in source order, even for many matches in a long run.
// Unicode simple folding can match a different number of bytes than the query.
function sourceMatches(text, pattern) {
  const spans = [];
  let units = 0, bytes = 0;
  function advance(to) {
    while (units < to) {
      const point = text.codePointAt(units++);
      if (point > 0xffff) units++;
      bytes += utf8Width(point);
    }
    return bytes;
  }
  for (const match of text.matchAll(new RegExp(pattern, 'giu'))) {
    const from = match.index, to = from + match[0].length;
    spans.push({from, to, start: advance(from), end: advance(to)});
  }
  return spans;
}

// Comparison labels and deleted words aren't part of the current heading
// or a search hit. Projected hits always start and end in mapped text nodes.
function currentText(root, range) {
  if (root.nodeType === Node.TEXT_NODE || !root.querySelector(annotation)) {
    return range ? range.toString() : root.textContent;
  }
  const walker = document.createTreeWalker(root, NodeFilter.SHOW_TEXT);
  if (range) walker.currentNode = range.startContainer;
  let text = '';
  for (let node = range?.startContainer ?? walker.nextNode(); node; node = walker.nextNode()) {
    if (node.parentElement.closest(annotation)) continue;
    if (node === range?.endContainer) return text + node.data.slice(0, range.endOffset);
    text += node === range?.startContainer ? node.data.slice(range.startOffset) : node.data;
  }
  return text;
}

function snippet(text, index) {
  const start = Math.max(0, index - 36), end = start + 112;
  return (start ? '…' : '') + text.slice(start, end) + (end < text.length ? '…' : '');
}

// A thread guard covers all its message identities and current state. A new
// reply cannot be masked by a simultaneous withdrawal, even on equal clocks.
function visits(shared, notify, changed) {
  // Protected navigation can revisit a document in this login. Thread IDs
  // and guards alone need not distinguish two reviews in the workspace.
  const reviews = shared && new Map();
  let key, volatile, seen = shared ? null : new Map();
  const unread = thread => seen.get(thread.id) !== thread.controls[0].guard;
  function load() {
    if (volatile) return;
    try {
      const saved = JSON.parse(localStorage.getItem(key));
      if (saved && typeof saved === 'object' && !Array.isArray(saved)) seen = new Map(Object.entries(saved));
      else seen.clear();
    } catch (error) {
      if (!(error instanceof DOMException || error instanceof SyntaxError)) throw error;
      volatile = true;
      notify('Read markers are unavailable in browser storage. Visits will only be remembered here.');
    }
  }
  if (!shared) window.addEventListener('storage', event => {
    if (key && (!event.key || event.key === key)) {
      load();
      changed();
    }
  });
  return {
    unread,
    update(view) {
      if (shared) {
        if (key !== view.document_id) {
          key = view.document_id;
          seen = reviews.get(key) ?? new Map();
        }
        return;
      }
      const scope = 'doct.read:' + JSON.stringify([location.pathname, view.path, view.instance, view.document_id, $('#author').value]);
      if (key === scope) return;
      key = scope;
      volatile = false;
      seen.clear();
      load();
    },
    visit(thread) {
      if (!unread(thread)) return;
      if (!shared) load();
      seen.set(thread.id, thread.controls[0].guard);
      if (shared) reviews.set(key, seen);
      else if (!volatile) {
        try {
          localStorage.setItem(key, JSON.stringify(Object.fromEntries(seen)));
        } catch (error) {
          if (!(error instanceof DOMException)) throw error;
          volatile = true;
          notify('Could not save this visit. Read markers may be lost when leaving the page.');
        }
      }
    },
    clear(endSession) {
      key = null;
      if (shared) {
        if (endSession) reviews.clear();
        seen = null;
      } else seen.clear();
    }
  };
}

export function createReader({
  shared, room, navigate, active, cardFor, inspectTarget, project, projectHTMLPassage,
  mark, passage, notify, onFilter, onMatch, onExactSource, onClearMatch, onVisits, onPassage
}) {
  const read = visits(shared, notify, () => {
    filter();
    onVisits();
  });
  const threads = new Set();
  let view, text, pattern, revealed, reading, headings, choosingPassage;
  const finderDialog = room.modal(finder, () => $(choosingPassage ? '#comment-passage' : headings ? '#outline' : '#search'));
  let sources = [], discussions = [];
  let current = -1, limit = pageSize;
  const count = () => headings ? headings.length : sources.length + discussions.length;

  function clearMatch() {
    if (current >= 0) onMatch();
    current = -1;
    CSS.highlights?.delete('match');
    context.replaceChildren();
    context.hidden = true;
    onClearMatch();
  }

  function resetInputs() {
    query.value = author.value = assignee.value = status.value = '';
    unread.checked = false;
  }

  // Search only the current projection. Author and text can match different
  // messages. A text result can address each matching message independently.
  function filter() {
    if (!view) return;
    read.update(view);
    const restricted = author.value || assignee.value || status.value || unread.checked;
    const expression = literal(query.value);
    const next = restricted ? '' : expression;
    if (next !== pattern) {
      clearMatch();
      sources = next ? sourceMatches(text, next) : [];
      pattern = next;
    }
    const re = expression && new RegExp(expression, 'iu');
    threads.clear();
    discussions = [];
    let unreadThreads = 0;
    for (const [i, thread] of view.threads.entries()) {
      const {id, messages} = thread;
      const card = cardFor(id);
      const fresh = read.unread(thread);
      if (fresh) unreadThreads++;
      card.querySelector('.unread').hidden = !fresh;
      const eligible = (status.value ? status.value === thread.status : room.showResolved || thread.status === 'open') &&
        (!assignee.value || thread.assignee === assignee.value) && (!author.value || thread.author === author.value ||
          messages.some(m => !m.deleted && m.author === author.value));
      let matched = false;
      if (eligible && (!unread.checked || fresh || reading === id)) {
        if (re) {
          for (const [position, m] of messages.entries()) {
            if (m.deleted) continue;
            const index = m.body.search(re);
            if (index < 0) continue;
            matched = true;
            if (!unread.checked || fresh) discussions.push({thread, i, message: m, position, index});
          }
        }
        if (!matched) {
          const hit = quoteHit(thread, re, i);
          matched = !!hit;
          if (matched && (!unread.checked || fresh)) discussions.push(hit);
        }
      }
      const included = matched && (!unread.checked || fresh);
      if (included) threads.add(thread);
      // Neither a direct link nor a just-read result adds a filter match.
      // Only the direct link can override filters other than unread.
      card.hidden = !included && revealed !== id && !(reading === id && matched);
    }
    const {thread, id} = active();
    const note = $('#filter-note');
    const excluded = thread && cardFor(thread.id).hidden;
    const lostMessage = id && re && threads.has(thread) && !discussions.some(hit => hit.message?.id === id);
    note.hidden = !excluded && !restricted && !re && threads.size === view.threads.length;
    note.textContent = excluded ? 'Selected thread is outside the current filters.' :
      lostMessage ? 'Selected message is outside the current results.' :
      thread && !threads.has(thread) ? 'Showing the selected thread outside the current results.' :
      `${threads.size} of ${view.threads.length} threads · ${!room.showResolved && !status.value ? 'Resolved hidden' : 'Filtered'}`;
    if (!threads.size && view.threads.length) {
      note.textContent += restricted || re ? ' Open Search to clear filters.' : ' Show resolved threads in Settings.';
    }
    room.setUnread(unreadThreads);
    $('#total').textContent = $('#count').textContent = threads.size;
    $('#prev').disabled = $('#next').disabled = !threads.size;
    if (finder.open && !headings) list();
    onFilter();
  }

  function filtersChanged() {
    revealed = reading = null;
    limit = pageSize;
    filter();
  }

  function select({thread}, {acknowledge, viaLink} = {}) {
    clearMatch();
    // History can move between a message and its already revealed card.
    // Check membership before acknowledging the visit, not DOM visibility.
    if (viaLink) revealed = thread && !threads.has(thread) ? thread.id : null;
    else if (revealed !== thread?.id) revealed = null;
    reading = unread.checked ? thread?.id : null;
    if (thread && acknowledge) read.visit(thread);
    filter();
  }

  // Recheck the selected target against the authorized snapshot. A message
  // may have been edited since the workspace returned its snippet. Never
  // substitute a different message or quote if it no longer matches.
  function revealWorkspaceHit({thread, id}, text) {
    if (!thread) return;
    const re = new RegExp(literal(text), 'iu');
    if (id) {
      const message = thread.messages.find(item => item.id === id);
      const index = message.body.search(re);
      if (index >= 0) revealEvidence({thread, message, index});
    } else {
      const hit = quoteHit(thread, re);
      if (hit) revealEvidence(hit);
    }
  }

  // Resolve the evidence on the current card only after a deliberate visit.
  // A filter-only result has no text to reveal. A reply hit must not open the
  // generated message on the opener, or the separate answer details.
  function revealEvidence({thread, message, original, index, labelQuery}) {
    const card = cardFor(thread.id);
    let content;
    if (labelQuery) {
      // A visible description needs no technical details. Otherwise use
      // the exact label, whose offset can be far below a long asset path.
      if (labelQuery.test(card.querySelector('.target-label').textContent)) return;
      content = inspectTarget(card.querySelector('.target-context'), thread);
    } else {
      content = card.querySelector(message ? '.message[aria-current] .answer-message > .message-body' :
        original ? ':scope > details[data-evidence-key="quote"] > blockquote' :
          ':scope > details[data-evidence-key^="question:"] > blockquote');
    }
    if (!content) return;
    content.parentElement.open = true;
    room.align(card, content);

    // The quote scrolls independently, and a generated answer can be taller
    // than the rail. Measure the exact hit only when the content doesn't fit.
    const rail = $('#threads');
    const top = Math.max(0, $('.rail-heading').getBoundingClientRect().bottom);
    const bottom = Math.min(innerHeight, rail.getBoundingClientRect().bottom);
    const box = content.getBoundingClientRect();
    const clipped = !message && content.scrollHeight > content.clientHeight;
    if (!clipped && box.top >= top && box.bottom <= bottom) return;
    if (message && content.querySelector('code')) {
      // Generated summaries escape literal backticks; only code delimiters
      // disappear when the server renders the message as Markdown.
      for (let i = 0, end = index; i < end; i++) if (message.body[i] === '`') index--;
    }
    const walker = document.createTreeWalker(content, NodeFilter.SHOW_TEXT);
    let node = walker.nextNode();
    while (index >= node.length) {
      index -= node.length;
      node = walker.nextNode();
    }
    const range = document.createRange();
    range.setStart(node, index);
    range.setEnd(node, index + 1);
    let hit = range.getBoundingClientRect();
    if (clipped) {
      content.scrollTop += hit.top - box.top - (content.clientHeight - hit.height) / 2;
      hit = range.getBoundingClientRect();
    }
    if (hit.top < top || hit.bottom > bottom) {
      const scroller = rail.scrollHeight > rail.clientHeight ? rail : window;
      scroller.scrollBy(0, (hit.top + hit.bottom - top - bottom) / 2);
    }
  }

  function showMatch(span, quote, html, offerAction) {
    const range = html ? projectHTMLPassage(span) : project(span);
    const mapped = range && currentText(range.commonAncestorContainer, range) === quote;
    const sourceBlock = range && revealPassage(range);
    let fragment = html && range && firstVisibleFragment(range);
    const rendered = html ? fragment : range;
    let focus = article;
    if (rendered) {
      focus = sourceBlock || article;
      mark('match', [range]);
      focus.focus({preventScroll: true});
    }
    const needsSource = !mapped || !CSS.highlights;
    let destination = range;
    if (needsSource || !rendered) {
      const excerpt = document.createElement('mark');
      excerpt.textContent = quote;
      context.append(`Source bytes ${span.start}–${span.end}: `, text.slice(Math.max(0, span.from - 52), span.from),
        excerpt, text.slice(span.to, span.to + 52));
      context.hidden = false;
      if (html && rendered) {
        onExactSource({start: span.start, end: span.end, revision: view.revision});
      } else {
        destination = excerpt;
        focus = context;
        focus.focus();
        context.scrollIntoView({block: 'center'});
      }
    }
    if (offerAction && (mapped || view.presentation)) {
      onMatch({target: {start: span.start, quote, revision: view.revision}, span, range, focus, passage: destination});
    }
    if (html && rendered) {
      // The exact-source controls change layout without changing the range.
      if (needsSource) fragment = firstVisibleFragment(range);
      if (fragment) passage(fragment.range, fragment.rect);
    } else passage(destination);
  }

  function restoreMatch({span, target}) {
    clearMatch();
    // A changed query can rebuild the same occurrence as a new object.
    current = sources.findIndex(({start, end}) => start === span.start && end === span.end);
    showMatch(span, target.quote, true, false);
  }

  function jump(index) {
    const heading = finder.open && headings?.[index];
    finder.close();
    clearMatch();
    if (heading) {
      if (choosingPassage) {
        const {node, first, last} = heading;
        const range = new Range();
        range.setStart(first, 0);
        range.setEnd(last, last.length);
        return onPassage(node, range);
      }
      const html = isHTML(view.path);
      const node = html ? heading.node : heading;
      if (html) {
        revealHTMLAncestors(node);
        if (node.matches(closedDisclosure)) node.open = true;
      }
      if (!node.matches('summary')) node.tabIndex = -1;
      node.focus({preventScroll: true});
      // A whole section can be much taller than the viewport.
      node.scrollIntoView({block: html ? 'start' : 'center'});
    } else if (index < sources.length) {
      current = index;
      const span = sources[index];
      showMatch(span, text.slice(span.from, span.to), isHTML(view.path), true);
    } else {
      const hit = discussions[index - sources.length];
      navigate(hit.thread.id, 'card', hit.message?.id);
      if (query.value) revealEvidence(hit);
    }
  }

  function result(index) {
    const item = document.createElement('button');
    item.onclick = () => jump(index);
    if (choosingPassage) {
      const {node} = headings[index];
      const title = document.createElement('strong');
      title.textContent = `${index + 1} · ${node.tagName === 'P' ? 'Paragraph' : `Heading ${node.tagName[1]}`}`;
      const detail = document.createElement('span');
      detail.textContent = snippet(currentText(node).trim(), 0);
      item.append(title, detail);
      return item;
    }
    if (headings) item.dataset.heading = index + 1;
    if (headings && isHTML(view.path)) {
      const {node, label, depth} = headings[index];
      item.dataset.depth = depth;
      item.setAttribute('aria-description', `Level ${depth}`);
      item.style.setProperty('--indent', Math.min(depth - 1, 5));
      const name = document.createElement('bdi');
      name.textContent = label ?? (currentText(node).trim() || 'Untitled');
      item.append(name);
      return item;
    }
    const title = document.createElement('strong');
    const detail = document.createElement('span');
    if (headings) {
      const heading = headings[index];
      title.textContent = `${index + 1} · ${heading.tagName}`;
      detail.textContent = currentText(heading) || 'Untitled';
    } else if (index < sources.length) {
      const {start, end, from} = sources[index];
      item.dataset.start = start;
      item.dataset.end = end;
      title.textContent = `Source · bytes ${start}–${end}`;
      detail.textContent = snippet(text, from);
    } else {
      const {thread, i, message, position, original, index: at, labelQuery} = discussions[index - sources.length];
      item.dataset.threadId = thread.id;
      if (message) item.dataset.messageId = message.id;
      const place = thread.unhighlighted ? `${thread.location.state} · highlight removed` : thread.location.state;
      const label = message ? `Message ${position + 1} · ${message.author}` : thread.author;
      title.textContent = `#${i + 1} · ${label} · ${thread.status} · ${place}` +
        (read.unread(thread) ? ' · unread' : '');
      detail.textContent = snippet(message?.body ?? (original ? thread.original_quote : thread.anchor.quote), labelQuery ? 0 : at);
      const warning = message && answerWarning(thread, message);
      if (warning) detail.prepend(`${warning} `);
      if (thread.target) detail.prepend(`${targetLabel(thread.target)} · `);
    }
    item.append(title, detail);
    return item;
  }

  function appendPage() {
    const end = Math.min(count(), limit);
    for (let i = results.childElementCount; i < end; i++) results.append(result(i));
    more.hidden = end === count();
  }

  function list() {
    const focused = document.activeElement;
    const old = results.contains(focused) && focused.dataset;
    results.replaceChildren();
    appendPage();
    const summary = $('#find-count');
    if (choosingPassage) {
      summary.textContent = headings.length ? 'Choose a heading or paragraph to start a private comment.' :
        'No headings or paragraphs with exact endpoints. Select text in the document or use Search.';
    } else if (headings && isHTML(view.path)) {
      summary.textContent = headings.length ? `${headings.length} section${headings.length === 1 ? '' : 's'}` : 'No sections in this document';
    } else if (headings) {
      summary.textContent = headings.length ? `${headings.length} headings` : 'No Markdown headings';
    } else {
      summary.textContent = count() ? `${sources.length} source matches · ${threads.size} threads` : 'No matches';
    }
    if (!old) return;
    const same = [...results.children].find(({dataset: d}) => old.threadId ? d.threadId === old.threadId &&
      d.messageId === old.messageId : old.start ? d.start === old.start && d.end === old.end : d.heading === old.heading);
    if (!same) summary.textContent += ' · The selected result is no longer available.';
    (same || (headings ? $('#close-finder') : query)).focus();
  }

  function open(trigger) {
    if (!view) return;
    choosingPassage = trigger.id === 'comment-passage';
    if (choosingPassage) headings = htmlPassages();
    else if (trigger.id === 'outline') headings = isHTML(view.path) ? htmlSections() : article.querySelectorAll(headingSelector);
    else headings = null;
    $('#finder-title').textContent = trigger.getAttribute('aria-label') || trigger.textContent;
    $('#filters').hidden = !!headings;
    limit = pageSize;
    list();
    finderDialog.show();
    if (headings) (results.firstElementChild || $('#close-finder')).focus();
    else {
      query.focus();
      query.select();
    }
  }

  function nextMatch(delta) {
    if (!view) return;
    const total = sources.length + discussions.length;
    if (!total) return notify('No matches. Try changing the search filters.');
    const {thread, id} = active();
    let i = current;
    if (i < 0 && thread) {
      const at = discussions.findIndex(item => item.thread === thread && item.message?.id === id);
      if (at >= 0) i = sources.length + at;
    }
    jump(i < 0 ? (delta > 0 ? 0 : total - 1) : (i + delta + total) % total);
  }

  function step(delta, onlyUnread = false) {
    if (!view) return;
    const length = view.threads.length;
    let index = view.threads.indexOf(active().thread);
    if (index < 0 && delta < 0) index = 0;
    for (let i = 0; i < length; i++) {
      index = (index + delta + length) % length;
      const thread = view.threads[index];
      if (!threads.has(thread) || (onlyUnread && !read.unread(thread))) continue;
      const latest = onlyUnread ? thread.messages.findLast(message => !message.deleted) : null;
      return navigate(thread.id, 'card', latest?.id);
    }
    notify(onlyUnread ? 'No unread threads match the current filters.' : 'No threads match the current filters.');
  }

  const search = () => open($('#search'));
  const outline = () => open($('#outline'));
  const nextUnread = () => step(1, true);
  $('#search').onclick = event => {
    event.currentTarget.focus();
    search();
  };
  $('#outline').onclick = event => {
    event.currentTarget.focus();
    outline();
  };
  $('#comment-passage').onclick = event => open(event.currentTarget);
  $('#next-unread').onclick = nextUnread;
  $('#filters').oninput = filtersChanged;
  $('#clear-filters').onclick = () => {
    resetInputs();
    filtersChanged();
    query.focus();
  };
  function dismiss() {
    finderDialog.close();
    const opener = document.activeElement;
    if (opener.closest('.card')) opener.scrollIntoView({block: 'nearest'});
  }
  $('#close-finder').onclick = dismiss;
  finder.oncancel = event => {
    event.preventDefault();
    dismiss();
  };
  more.onclick = () => {
    const next = results.childElementCount;
    limit += pageSize;
    appendPage();
    results.children[next].focus();
  };
  finder.onclose = () => {
    if (finder.open) return;
    headings = null;
    choosingPassage = false;
    results.replaceChildren();
  };
  finder.onkeydown = event => {
    if (event.isComposing) return;
    const {target, key} = event;
    if (key === 'Escape') {
      event.preventDefault();
      dismiss();
    } else if (key === 'Enter' && target.tagName === 'INPUT' && target.type !== 'checkbox') {
      event.preventDefault();
      if (count()) jump(0);
    } else if ((key === 'ArrowDown' || key === 'ArrowUp') && target.tagName !== 'SELECT') {
      event.preventDefault();
      const down = key === 'ArrowDown';
      if (down && target === results.lastElementChild && !more.hidden) return more.click();
      const next = results.contains(target) && (down ? target.nextElementSibling : target.previousElementSibling);
      (next || (down ? results.firstElementChild : results.lastElementChild))?.focus();
    }
  };

  return {
    search, outline, nextUnread, nextMatch, step, filtersChanged, select, clearMatch, restoreMatch, revealWorkspaceHit, unread: read.unread,
    update(snapshot, markdown) {
      if (finder.open && choosingPassage && $('#comment-passage').hidden) {
        dismiss();
        notify('This review is closed to new comments.');
      }
      if (view?.revision !== snapshot.revision) {
        // Preserve the query and discussion identity. A source position or
        // heading number alone cannot identify a result on another revision.
        if (finder.open && headings) {
          dismiss();
          notify(choosingPassage ? 'Document changed. Choose a passage again.' :
            isHTML(snapshot.path) ? 'Document changed. Choose a section again.' : 'Document changed. Choose a heading again.');
        } else if (current >= 0 || (finder.open && document.activeElement.dataset.start !== undefined)) {
          if (finder.open) query.focus();
          notify('Document changed. Choose a result again.');
        }
        clearMatch();
        pattern = null;
        text = markdown;
      }
      view = snapshot;
      filter();
    },
    clear(endSession = true) {
      finder.close();
      results.replaceChildren();
      resetInputs();
      clearMatch();
      read.clear(endSession);
      $('#find-count').textContent = $('#filter-note').textContent = '';
      $('#filter-note').hidden = true;
      view = text = pattern = revealed = reading = headings = null;
      choosingPassage = false;
      threads.clear();
      sources = discussions = [];
    }
  };
}
