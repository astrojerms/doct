const $ = selector => document.querySelector(selector);
const article = $('#document');
const rail = $('#threads');
const cards = $('#cards');
const compact = matchMedia('(max-width: 850px)');
const cardFor = id => document.getElementById(`thread-${id}`);
const toggle = $('#toggle-threads');
const composer = $('#composer');
const commentPassage = $('#comment-passage');
const preferences = $('#preferences');
const palette = $('#palette');
const query = $('#command-query');
const commands = $('#command-list');
const overlap = $('#overlap');
const choices = $('#choices');

function settings(onResolved) {
  const key = 'doct.reader';
  const fields = preferences.querySelectorAll('select, input');
  const note = $('#preferences-note');
  const system = matchMedia('(prefers-color-scheme: dark)');
  function apply() {
    const root = document.documentElement;
    const theme = $('#theme').value;
    root.dataset.theme = theme === 'system' ? (system.matches ? 'dark' : 'light') : theme;
    root.dataset.size = $('#size').value;
    root.dataset.width = $('#width').value;
    const enabled = $('#shortcuts').checked;
    for (const [id, key] of [['search', '/'], ['outline', 'O'], ['next-unread', 'U'], ['next', 'J'], ['prev', 'K']]) {
      const button = document.getElementById(id);
      if (!button.closest('#review-nav')) button.title = button.getAttribute('aria-label') + (enabled ? ` (${key})` : '');
      if (enabled) button.setAttribute('aria-keyshortcuts', key);
      else button.removeAttribute('aria-keyshortcuts');
    }
  }
  try {
    const saved = JSON.parse(localStorage.getItem(key));
    for (const field of fields) {
      const value = saved?.[field.id];
      if (field.type === 'checkbox') {
        if (typeof value === 'boolean') field.checked = value;
      } else if ([...field.options].some(option => option.value === value)) field.value = value;
    }
  } catch {
    note.textContent = 'Could not read browser settings. Using defaults.';
  }
  system.onchange = apply;
  apply();
  preferences.onchange = event => {
    apply();
    if (event.target.id === 'show-resolved') onResolved();
    const values = {};
    for (const field of fields) values[field.id] = field.type === 'checkbox' ? field.checked : field.value;
    try {
      localStorage.setItem(key, JSON.stringify(values));
      note.textContent = 'Saved in this browser for this address.';
    } catch {
      note.textContent = 'Browser storage unavailable. These settings only apply until you leave.';
    }
  };
}

// Measure only the first mapped text fragment. Later blocks (even an entire
// illustration) can extend left of or above it. Keep the full highlight intact.
export function firstFragment(range) {
  if (range.startContainer !== range.endContainer) {
    range = range.cloneRange();
    range.setEnd(range.startContainer, range.startContainer.length);
  }
  return range.getClientRects()[0];
}

function nonemptyTextRect(range) {
  for (const rect of range.getClientRects()) {
    if (rect.width > 0 && rect.height > 0) return rect;
  }
}

// Exact HTML ranges start and end in mapped text. Measure one current run at
// a time so generated labels and intervening element boxes cannot win. Keep
// the rest of the passage for horizontal reveal, without changing the highlight.
export function firstVisibleFragment(range) {
  if (range.collapsed) return;
  const {startContainer, startOffset, endContainer, endOffset} = range;
  let fragment = range;
  let walker;
  for (let node = startContainer; node; node = walker.nextNode()) {
    const span = node.parentElement;
    if (span.matches('span[data-start]') &&
        !span.closest('[data-ghost], .question-link, details[data-doct-disclosure]:not([open]) > :not(summary)')) {
      if (startContainer !== endContainer) {
        if (fragment === range) fragment = range.cloneRange();
        fragment.setStart(node, node === startContainer ? startOffset : 0);
        fragment.setEnd(node, node === endContainer ? endOffset : node.length);
      }
      const rect = nonemptyTextRect(fragment);
      if (rect) {
        if (node === startContainer) return {range, rect};
        fragment.setEnd(endContainer, endOffset);
        return {range: fragment, rect};
      }
    }
    if (node === endContainer) break;
    if (!walker) {
      walker = document.createTreeWalker(range.commonAncestorContainer, NodeFilter.SHOW_TEXT);
      walker.currentNode = startContainer;
    }
  }
}

// Leave the rail independently scrollable. Spend only spare space in the
// visible column on alignment; a distant mark must not leave an empty rail.
// Read all geometry before writing gaps so cards never need absolute positions.
function spaceCards(ranges) {
  if (rail.hidden || compact.matches || !cards.childElementCount) return;
  const bounds = rail.getBoundingClientRect();
  const bottom = Math.min(bounds.bottom, innerHeight);
  const gap = parseFloat(getComputedStyle(cards).rowGap);
  let cursor = cards.getBoundingClientRect().top + rail.scrollTop;
  const updates = [];
  for (const card of cards.children) {
    if (card.hidden) continue;
    let space = 0;
    if (cursor < bottom - 96) {
      const range = ranges.get(card.dataset.threadId);
      const top = range && firstFragment(range)?.top;
      if (top > cursor && top < bottom) space = Math.min(top, bottom - 96) - cursor;
      cursor += space + card.getBoundingClientRect().height + gap;
    }
    if (space || card.style.getPropertyValue('--space')) updates.push([card, space]);
  }
  for (const [card, space] of updates) card.style.setProperty('--space', space ? `${space}px` : '');
}

// On a wide screen scroll only the rail, so the passage stays in view.
// Align a card with its passage where it fits, or center the chosen message.
function align(ranges, card, target) {
  const range = ranges.get(card.dataset.threadId);
  if (!range || compact.matches) {
    target.scrollIntoView({block: target === card ? 'nearest' : 'center'});
    return;
  }
  spaceCards(ranges);
  const item = target.getBoundingClientRect();
  const bounds = rail.getBoundingClientRect();
  const start = bounds.top + $('.rail-heading').offsetHeight;
  const end = Math.min(innerHeight, bounds.bottom) - item.height;
  const desired = target === card ? firstFragment(range)?.top ?? start : (start + end) / 2;
  const top = Math.max(start, Math.min(desired, end));
  const tail = Math.max(0, bounds.bottom - top - (cards.getBoundingClientRect().bottom - item.top));
  const scroll = rail.scrollTop + item.top - top;
  rail.style.setProperty('--tail', `${tail}px`);
  rail.scrollTop = scroll;
}

function disclosure(button, expanded, label) {
  button.setAttribute('aria-expanded', String(expanded));
  if (button === toggle) button.textContent = label;
  else {
    button.setAttribute('aria-label', label);
    button.title = label;
  }
}

function fold(card, collapsed) {
  card.classList.toggle('collapsed', collapsed);
  disclosure(card.querySelector('.toggle-card'), !collapsed, collapsed ? 'Expand thread' : 'Collapse thread');
}

// A snapshot replaces the margin, including the browser's remembered dialog
// opener. Keep the row identity and control, not a node from the old review.
function marginFocus(control) {
  const row = control.closest('.card, .message, .suggestion, [data-trash-id]');
  if (!row) return;
  const id = row.id;
  if (!id) {
    const trashId = row.dataset.trashId;
    return () => {
      for (const item of $('#recoveries').children) {
        if (item.dataset.trashId === trashId) return item.querySelector('button');
      }
    };
  }
  if (control === row) return () => document.getElementById(id);
  if (control.matches('.target-context pre, .card > blockquote[tabindex]')) {
    const selector = control.matches('pre') ? '.target-context pre' : 'blockquote[tabindex]';
    return () => {
      const next = document.getElementById(id);
      return next?.querySelector(selector) || next;
    };
  }
  const tag = control.tagName;
  const label = tag === 'A' ? control.href : control.textContent;
  return () => {
    const next = document.getElementById(id);
    if (!next) return;
    for (const item of next.querySelectorAll('button, a, summary')) {
      if (!item.hidden && !item.disabled && item.tagName === tag &&
          (tag === 'A' ? item.href : item.textContent) === label) return item;
    }
    return next;
  };
}

function createModal(dialog, reviewToolFocus, fallback) {
  let margin, tool;
  return {
    show() {
      const focused = document.activeElement;
      tool = reviewToolFocus.opener(focused);
      margin = tool ? null : marginFocus(focused);
      dialog.showModal();
    },
    close() {
      if (!dialog.open) return;
      // Resolve the layout while the dialog still owns focus, then restore
      // synchronously, before a chosen command moves focus elsewhere.
      const opener = tool?.();
      dialog.close();
      const focused = document.activeElement;
      if (opener?.getClientRects().length) {
        if (opener !== focused) opener.focus({preventScroll: true});
      } else if (focused === document.body || focused.disabled || !focused.getClientRects().length) {
        const target = margin?.();
        if (target?.getClientRects().length) {
          target.focus({preventScroll: true});
          target.scrollIntoView({block: 'nearest'});
        } else reviewToolFocus.visible(fallback()).focus();
      }
      margin = tool = null;
    }
  };
}

function pickCommand(commandDialog) {
  query.value = '';
  query.oninput = () => {
    const text = query.value.trim().toLowerCase();
    let count = 0;
    for (const item of commands.children) {
      item.hidden = !item.firstChild.textContent.toLowerCase().includes(text);
      if (!item.hidden) count++;
    }
    $('#command-count').textContent = count ? `${count} command${count === 1 ? '' : 's'}` : 'No matching commands';
  };
  query.oninput();
  commandDialog.show();
}

// Ordinary buttons support Tab, touch and screen readers. Arrow keys are a
// convenience, not a separate keyboard-only selection state.
function picker(dialog, list, closePicker) {
  dialog.querySelector('header button').onclick = () => closePicker(dialog);
  dialog.oncancel = event => {
    event.preventDefault();
    closePicker(dialog);
  };
  dialog.onkeydown = event => {
    if (event.isComposing) return;
    if (event.key === 'Escape') {
      event.preventDefault();
      event.stopPropagation();
      closePicker(dialog);
    } else if (event.key === 'Enter' && event.target === query) {
      event.preventDefault();
      list.querySelector('button:not([hidden])')?.click();
    } else if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
      const items = [...list.querySelectorAll('button:not([hidden])')];
      if (!items.length) return;
      event.preventDefault();
      const index = items.indexOf(event.target);
      if (index === 0 && event.key === 'ArrowUp' && dialog === palette) query.focus();
      else if (event.key === 'ArrowDown') items[(index + 1) % items.length].focus();
      else items[index <= 0 ? items.length - 1 : index - 1].focus();
    }
  };
}

function textCaretAt(x, y) {
  const point = document.caretPositionFromPoint?.(x, y);
  if (!point) return document.caretRangeFromPoint?.(x, y);
  const range = document.createRange();
  range.setStart(point.offsetNode, point.offset);
  return range;
}

export function createRoom({ranges, navigate, active, showPassage, sourceOffset, sourceCaret, onResolved, notify, search, outline, nextUnread, nextMatch, nextChange, canComment, canEdit, reviewToolFocus}) {
  const folded = new Set();
  const passViews = new Map();
  const space = () => spaceCards(ranges);
  const modal = (dialog, fallback = () => $('#commands')) => createModal(dialog, reviewToolFocus, fallback);
  const commandDialog = modal(palette);
  const settingsDialog = modal(preferences);
  // A bookmark is a browsed position; null returns to the active passage.
  let ready = false, lastFocus, readingPosition, discussionOffset, layoutRevision;
  let presentingHTML = false, departure;
  settings(onResolved);

  function closePicker(dialog) {
    if (dialog === palette) {
      commandDialog.close();
      query.value = $('#command-count').textContent = '';
      commands.replaceChildren();
    } else {
      dialog.close();
      choices.replaceChildren();
    }
  }

  picker(palette, commands, closePicker);
  picker(overlap, choices, closePicker);
  preferences.querySelector('button').onclick = settingsDialog.close;
  preferences.oncancel = event => {
    event.preventDefault();
    settingsDialog.close();
  };
  $('#settings').onclick = event => {
    event.currentTarget.focus();
    settingsDialog.show();
  };

  const skipToThreads = $('#skip-to-threads');

  function startHTMLPresentation() {
    presentingHTML = true;
    document.body.classList.add('html-presentation');
    reviewToolFocus.arrange();
    rail.hidden = true;
    disclosure(toggle, false, 'Comments');
    toggle.setAttribute('aria-label', 'Comments');
    skipToThreads.textContent = 'Skip to comments';
  }

  function setUnread(count) {
    if (!presentingHTML || count === Number(toggle.dataset.unread || 0)) return;
    if (count) {
      toggle.dataset.unread = count;
      toggle.setAttribute('aria-description', `${count} unread thread${count === 1 ? '' : 's'}`);
    } else {
      delete toggle.dataset.unread;
      toggle.removeAttribute('aria-description');
    }
  }

  function focusReviewer() {
    if (presentingHTML) $('#review-tools').open = true;
    $('#author').focus();
  }

  function layout(revision) {
    if (revision !== layoutRevision) {
      readingPosition = discussionOffset = departure = undefined;
      layoutRevision = revision;
    }
    ready = true;
    skipToThreads.hidden = false;
    // A peer may have withdrawn one of the passages while the picker was up.
    if (overlap.open) closePicker(overlap);
    if (!ranges.has(active().thread?.id)) rail.style.removeProperty('--tail');
    space();
  }

  const bar = $('.bar');
  const resize = new ResizeObserver(() => {
    document.documentElement.style.setProperty('--header', `${bar.offsetHeight}px`);
    space();
  });
  resize.observe(bar);
  resize.observe(article);
  resize.observe(rail);
  rail.addEventListener('toggle', space, true);
  compact.onchange = () => {
    const focused = document.activeElement;
    if (rail.contains(focused)) focused.scrollIntoView({block: 'nearest'});
  };
  // A heading, match or exact passage is a new reading destination.
  article.closest('.paper').addEventListener('focusin', () => { readingPosition = undefined; });
  // Remember stable IDs, not DOM nodes carrying the contents of an old view.
  rail.addEventListener('focusin', event => {
    if (ready && event.target.id !== 'close-discussion') lastFocus = event.target.closest('[id]').id;
  });

  function prepare(card) {
    const id = card.dataset.threadId;
    const control = card.querySelector('.toggle-card');
    control.id = `toggle-${card.id}`;
    card.setAttribute('aria-label', `Thread ${card.querySelector('header a').textContent}`);
    if (folded.has(id)) fold(card, true);
    control.onclick = () => {
      control.focus({preventScroll: true});
      if (!folded.delete(id)) folded.add(id);
      fold(card, folded.has(id));
      space();
      control.scrollIntoView({block: 'nearest'});
    };
  }

  // Record the line before the margin can rewrap the document or a
  // deliberate thread visit can open a disclosure further up.
  function rememberDeparture() {
    departure = {position: readingBookmark(), y: scrollY, focus: document.activeElement};
  }

  function reveal(id) {
    if (rail.hidden) {
      if (presentingHTML) rememberDeparture();
      rail.hidden = false;
      disclosure(toggle, true, presentingHTML ? 'Comments' : 'Hide threads');
      if (departure && !compact.matches) restoreReading(departure.position);
      space();
    }
    if (folded.delete(id)) fold(cardFor(id), false);
  }

  function inDiscussion() {
    return !rail.hidden && rail.getBoundingClientRect().top <= Math.max(0, bar.getBoundingClientRect().bottom) + 13;
  }

  const readingTop = () => Math.max(0, bar.getBoundingClientRect().bottom) + 12;
  function readingBookmark() {
    const bounds = article.getBoundingClientRect();
    const top = readingTop();
    const bottom = Math.min(bounds.bottom, innerHeight);
    const x = bounds.left + Math.min(48, bounds.width / 2);
    // Hit-test the visible column, skipping gaps between blocks. A text
    // offset identifies a line even when its paragraph wraps differently.
    for (let y = Math.max(top, bounds.top) + 1; y < bottom; y += 16) {
      const element = document.elementFromPoint(x, y);
      if (element === article || !article.contains(element)) continue;
      const caret = textCaretAt(x, y);
      const node = caret?.startContainer;
      if (node?.nodeType === Node.TEXT_NODE && article.contains(node)) {
        const rect = caret.getClientRects()[0];
        if (rect?.height && rect.bottom > top && rect.top < bottom) {
          const byte = sourceOffset(node, caret.startOffset);
          return {byte, caret: byte === undefined ? caret : undefined, offset: rect.top - top};
        }
      }
      return {element, offset: element.getBoundingClientRect().top - top};
    }
    // Empty or out of view: return to the start of the document.
    return {};
  }

  function restoreReading({byte, caret, element, offset}) {
    const range = byte === undefined ? caret : sourceCaret(byte);
    const rect = range?.startContainer.nodeType === Node.TEXT_NODE ? range.getClientRects()[0] :
      element?.getBoundingClientRect();
    if (!rect?.height) return false;
    window.scrollBy(0, rect.top - readingTop() - offset);
    return true;
  }

  function rememberReading() {
    if (!compact.matches || inDiscussion()) return false;
    readingPosition = readingBookmark();
    return true;
  }

  function closeDiscussion() {
    if (rail.hidden) return;
    if (!presentingHTML) reviewToolFocus.visible(toggle).focus({preventScroll: true});
    rail.hidden = true;
    disclosure(toggle, false, presentingHTML ? 'Comments' : 'Show threads');
    if (!presentingHTML) return;
    const focus = departure?.focus;
    const target = focus && focus !== document.body && !focus.disabled && focus.getClientRects().length ? focus : toggle;
    target.focus({preventScroll: true});
    if (departure && !restoreReading(departure.position)) window.scrollTo(0, departure.y);
    departure = undefined;
  }

  function read() {
    if (presentingHTML) {
      if (!rail.hidden) closeDiscussion();
      return article.focus({preventScroll: true});
    }
    const position = readingPosition;
    if (compact.matches && !rail.hidden && (position !== undefined || inDiscussion())) {
      discussionOffset = -rail.getBoundingClientRect().top;
    }
    const range = position === null && !rail.hidden ? ranges.get(active().thread?.id) : undefined;
    article.focus({preventScroll: true});
    readingPosition = undefined;
    if (position && restoreReading(position)) return;
    if (range) {
      showPassage(range);
    } else {
      article.scrollIntoView({block: 'start'});
    }
  }
  function discuss({restore = false, navigating = true, range} = {}) {
    const returning = !presentingHTML && (navigating || readingPosition === undefined) && rememberReading();
    // A new selection while Comments is already open replaces the old
    // reading destination, without changing an unfinished draft on reopen.
    if (presentingHTML && range && !rail.hidden) rememberDeparture();
    reveal();
    let target;
    if (!composer.hidden) target = $('#message');
    else if (restore && lastFocus) {
      const previous = document.getElementById(lastFocus);
      if (previous?.matches('[tabindex], button:enabled') && previous.getClientRects().length) target = previous;
    }
    target ||= cards.querySelector('.card[aria-current]:not([hidden])') || rail;
    if (presentingHTML && !composer.hidden) {
      rail.scrollTop = 0;
      if (range) {
        // Re-measure the actual selection after the rail changed the reading
        // width. Spend spare room on alignment, never on pushing actions out.
        composer.style.removeProperty('--composer-space');
        showPassage(range, false);
        if (!compact.matches) {
          const top = firstVisibleFragment(range)?.rect.top;
          const box = composer.getBoundingClientRect();
          const spare = rail.getBoundingClientRect().bottom - box.bottom - 12;
          if (top > box.top && spare > 0) composer.style.setProperty('--composer-space', `${Math.min(top - box.top, spare)}px`);
        }
      }
    }
    if (returning && !restore && composer.hidden && discussionOffset !== undefined) {
      window.scrollBy(0, rail.getBoundingClientRect().top + discussionOffset);
      const top = target.getBoundingClientRect().top;
      if (top < $('.rail-heading').getBoundingClientRect().bottom || top >= innerHeight) target = rail;
      target.focus({preventScroll: true});
      return;
    }
    target.focus({preventScroll: true});
    if (presentingHTML && target === rail) return;
    // Show the whole form when it fits, but prioritize the typing surface
    // over a long quote or warning on a short screen.
    if (!composer.hidden) composer.scrollIntoView({block: 'nearest'});
    target.scrollIntoView({block: target === rail ? 'start' : 'nearest'});
  }
  const readButton = $('#read');
  const discussButton = $('#discuss');
  // The sticky controls already hand off focus. Focusing them on press can
  // scroll the page before the click has a chance to record the departure.
  readButton.onmousedown = discussButton.onmousedown = event => {
    if (event.button === 0) event.preventDefault();
  };
  readButton.onclick = read;
  discussButton.onclick = skipToThreads.onclick = () => discuss();
  toggle.onclick = () => {
    if (!rail.hidden) return closeDiscussion();
    if (presentingHTML) toggle.focus({preventScroll: true});
    discuss({restore: true});
  };
  $('#close-discussion').onclick = closeDiscussion;
  rail.addEventListener('keydown', event => {
    if (!presentingHTML || event.key !== 'Escape' || event.isComposing || event.defaultPrevented ||
        $('dialog[open]') || !$('#tools').hidden) return;
    event.preventDefault();
    closeDiscussion();
  });

  function openPassage(id) {
    if (!presentingHTML && compact.matches) readingPosition = null;
    navigate(id, 'card');
  }

  article.onclick = event => {
    // A summary owns its native activation even when its text has feedback.
    // Otherwise only mapped text, not controls or graphics, is a passage hit.
    if (event.defaultPrevented || event.target.closest('details[data-doct-disclosure] > summary:first-of-type') ||
        !getSelection().isCollapsed || !event.target.closest('span[data-start]')) return;
    const ids = [];
    for (const [id, range] of ranges) {
      for (const rect of range.getClientRects()) {
        if (event.clientX >= rect.left && event.clientX < rect.right &&
            event.clientY >= rect.top && event.clientY < rect.bottom) {
          ids.push(id);
          break;
        }
      }
    }
    if (!ids.length) return;
    event.preventDefault();
    if (ids.length === 1) return openPassage(ids[0]);
    for (const id of ids) {
      const card = cardFor(id);
      const button = document.createElement('button');
      const number = card.querySelector('header a').textContent;
      const quote = card.querySelector('blockquote').textContent;
      button.textContent = `${number} · ${card.querySelector('.status').textContent} · ${quote.slice(0, 120)}`;
      button.onclick = () => {
        closePicker(overlap);
        openPassage(id);
      };
      choices.append(button);
    }
    article.focus({preventScroll: true});
    overlap.showModal();
    choices.firstElementChild.focus();
  };

  function withThread(card, control) {
    // Don't turn an old palette choice into an action on a changed snapshot.
    if (!control.isConnected || active().thread?.id !== card.dataset.threadId || card.hidden) {
      return notify('The thread changed. Review it before choosing that command again.');
    }
    reveal(card.dataset.threadId);
    control.click();
  }
  const shortcuts = {
    '/': ['Search', search],
    o: ['Outline', outline],
    u: ['Next unread', nextUnread],
    ']': ['Next result', () => nextMatch(1)],
    '[': ['Previous result', () => nextMatch(-1)],
    j: ['Next thread', () => $('#next').click()],
    k: ['Previous thread', () => $('#prev').click()],
    '.': ['Next change', () => nextChange(1)],
    ',': ['Previous change', () => nextChange(-1)]
  };
  function currentCard() {
    const {thread} = active();
    const card = thread && cardFor(thread.id);
    if (card && !card.hidden) return card;
  }
  function command(label, run, key) {
    const item = document.createElement('button');
    item.textContent = label;
    if (key && $('#shortcuts').checked) {
      const hint = document.createElement('kbd');
      hint.setAttribute('aria-hidden', 'true');
      hint.textContent = key.toUpperCase();
      item.append(hint);
    }
    item.onclick = () => {
      closePicker(palette);
      run();
    };
    commands.append(item);
  }
  function launch() {
    if (!ready) return;
    for (const [key, [label, run]] of Object.entries(shortcuts)) command(label, run, key);
    const questions = $('#questions');
    if (!questions.hidden) command('Questions', () => questions.click());
    const artifacts = $('#artifacts');
    if (!artifacts.hidden) command('Artifacts', () => artifacts.click());
    const presence = $('#presence');
    if (!presence.hidden) command('Presence', () => presence.click());
    for (const item of document.querySelectorAll('#activity [data-command]')) {
      command(item.dataset.command, () => item.click());
    }
    const round = $('#round:not([hidden])');
    if (round) {
      function showPass(control) {
        round.open = true;
        control.focus({preventScroll: true});
        control.scrollIntoView({block: 'center'});
      }
      command('Comparison pass', () => showPass(round.querySelector('summary')));
      for (const item of round.querySelectorAll('.round-actions button:enabled:not([hidden])')) {
        if (item.id === 'prev-change' || item.id === 'next-change') continue;
        // Switch views at the dialog opener, without visiting the pass panel.
        command(item.textContent, passViews.get(item) || (() => {
          showPass(item);
          item.click();
        }));
      }
    }
    if (!$('#presentation').hidden) {
      for (const item of document.querySelectorAll(':is(#preview-review, #finish-review, #jump-reply):enabled:not([hidden])')) {
        command(item.textContent, () => item.click());
      }
      if (!commentPassage.hidden) command(commentPassage.textContent, () => commentPassage.click());
    }
    const card = currentCard();
    if (card) {
      const reply = card.querySelector('.reply');
      const status = card.querySelector('.resolve');
      const foldButton = card.querySelector('.toggle-card');
      if (canComment() && !reply.hidden && !reply.disabled) command(reply.textContent, () => withThread(card, reply), 'r');
      if (canEdit() && !status.hidden) command(status.textContent, () => withThread(card, status));
      for (const item of card.querySelectorAll('.review-actions button')) {
        command(item.textContent, () => withThread(card, item));
      }
      command(foldButton.title, () => {
        reveal();
        if (foldButton.isConnected) foldButton.click();
      });
    }
    if (!$('#composer').hidden) command('Resume writing', discuss);
    command('Document', read);
    if (!presentingHTML) command('Threads', discuss);
    command(presentingHTML && !rail.hidden ? 'Close comments' : toggle.textContent, () => toggle.click());
    command('Settings', () => $('#settings').click());
    pickCommand(commandDialog);
  }
  $('#commands').onclick = event => {
    event.currentTarget.focus();
    launch();
  };
  document.addEventListener('keydown', event => {
    if (!ready || event.defaultPrevented || event.isComposing || event.altKey ||
        event.target.matches('input, textarea, select') || event.target.isContentEditable || $('dialog[open]')) return;
    const key = event.key.toLowerCase();
    if (event.ctrlKey || event.metaKey) {
      if (key !== 'k' || event.shiftKey) return;
      event.preventDefault();
      return launch();
    }
    if (!$('#shortcuts').checked || (event.shiftKey && key !== '?')) return;
    if (key === '?') {
      event.preventDefault();
      launch();
    } else if (key === 'r' && canComment()) {
      const card = currentCard();
      const reply = card?.querySelector('.reply');
      if (!reply || reply.hidden) return;
      event.preventDefault();
      withThread(card, reply);
    } else if (Object.hasOwn(shortcuts, key)) {
      event.preventDefault();
      shortcuts[key][1]();
    }
  });

  function clear() {
    ready = false;
    if (presentingHTML) {
      setUnread(0);
      presentingHTML = false;
      departure = undefined;
      document.body.classList.remove('html-presentation');
      reviewToolFocus.arrange();
      commentPassage.hidden = true;
      toggle.removeAttribute('aria-label');
      skipToThreads.textContent = 'Skip to Threads';
      composer.style.removeProperty('--composer-space');
    }
    skipToThreads.hidden = true;
    lastFocus = readingPosition = discussionOffset = layoutRevision = undefined;
    folded.clear();
    closePicker(overlap);
    closePicker(palette);
    settingsDialog.close();
    rail.hidden = false;
    rail.style.removeProperty('--tail');
    disclosure(toggle, true, 'Hide threads');
  }
  return {prepare, layout, reveal, clear, marginFocus, modal, passViews, openPassage,
    startHTMLPresentation, closeDiscussion, setUnread, focusReviewer,
    get presentingHTML() { return presentingHTML; },
    discuss: range => discuss({navigating: false, range}),
    align(card, target) {
      if (!presentingHTML && compact.matches) {
        if (readingPosition === undefined) {
          if (ranges.has(card.dataset.threadId)) readingPosition = null;
          else rememberReading();
        }
        discussionOffset = undefined;
      }
      align(ranges, card, target);
    },
    get showResolved() { return $('#show-resolved').checked; },
    get confirmChanges() { return $('#confirm-changes').checked; }
  };
}
