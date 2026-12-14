const $ = selector => document.querySelector(selector);
const article = $('#document');
const rail = $('#threads');
const tools = $('#tools');
const composer = $('#composer');
const message = $('#message');
const author = $('#author');
const compact = matchMedia('(max-width: 850px)');
const shared = location.protocol === 'https:';
const login = $('#login');
const token = $('#token');
const permissions = {
  reader: 'Read only. You can view the document and its discussion, but cannot post or change threads.',
  commenter: 'You can highlight, comment and reply. Only editors can resolve, reopen or reattach threads.',
  editor: 'You can highlight, comment, reply, resolve, reopen and reattach threads. Document text is read-only.'
};
const canEdit = () => !shared || view?.actor.role === 'editor';
const canComment = () => canEdit() || view?.actor.role === 'commenter';

let view, selected, moving, draft;
let saving = false, synced = false;

function notify(text) {
  $('#notice span').textContent = text;
  $('#notice').hidden = !text;
}
$('#notice button').onclick = () => notify('');

// Only the renderer's exact text runs carry a source coordinate. DOM offsets
// count UTF-16 units within that node, not characters in flattened prose.
const encoder = new TextEncoder();
const decoder = new TextDecoder('utf-8', {ignoreBOM: true});
const graphemes = new Intl.Segmenter(undefined, {granularity: 'grapheme'});
let source, runs;

function renderDocument(markdown, html) {
  source = encoder.encode(markdown);
  // The server emits a safe, inert source fragment. Discussion fields are
  // never HTML and are assigned with textContent throughout.
  article.innerHTML = html || '';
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
  if (node === span) return offset === 0 ? run.start : run.end;
  if (!boundary(run.text, offset)) return;
  return run.start + encoder.encode(run.text.slice(0, offset)).length;
}

function selection(range) {
  const start = byteOffset(range.startContainer, range.startOffset);
  const end = byteOffset(range.endContainer, range.endOffset);
  if (start < end && range.toString()) {
    const quote = decoder.decode(source.subarray(start, end));
    return {start, quote, revision: view.revision};
  }
}

// Find the first run ending after a byte offset. A CLI quote can start or
// end in invisible syntax, so clip projection to the runs it intersects.
function runAfter(offset) {
  let lo = 0, hi = runs.length;
  while (lo < hi) {
    const mid = Math.floor((lo + hi) / 2);
    if (runs[mid].end <= offset) lo = mid + 1;
    else hi = mid;
  }
  return lo;
}

function project({start, end}) {
  const first = runs[runAfter(start)];
  if (!first || first.start >= end) return;
  let i = runAfter(end - 1);
  if (!runs[i] || runs[i].start >= end) i--;
  const last = runs[i];
  if (!intact(first) || (last !== first && !intact(last))) return;
  const from = start <= first.start ? 0 : decoder.decode(source.subarray(first.start, start)).length;
  const to = end >= last.end ? last.node.length : decoder.decode(source.subarray(last.start, end)).length;
  if (!boundary(first.node.data, from) || !boundary(last.node.data, to)) return;
  const range = new Range();
  range.setStart(first.node, from);
  range.setEnd(last.node, to);
  return range;
}

function mark(name, ranges) {
  if (!CSS.highlights) return;
  const highlight = new Highlight();
  for (const range of ranges) highlight.add(range);
  CSS.highlights.set(name, highlight);
}

function showTools(event) {
  if (!view || !canComment()) return;
  const native = getSelection();
  const range = native.rangeCount && native.getRangeAt(0);
  const inDocument = range && !native.isCollapsed && range.intersectsNode(article);
  selected = inDocument && native.rangeCount === 1 && selection(range);
  tools.hidden = !inDocument && !moving;
  if (tools.hidden) return;
  $('#guidance').textContent = selected ? '' : inDocument ?
    'Cannot use this selection. Start and end in mapped text.' : 'Select a new passage, then choose Attach here.';
  $('#comment').hidden = !selected || moving || draft;
  $('#highlight').hidden = !selected || moving;
  $('#use').hidden = !selected || moving || draft?.op !== 'comment';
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
  moving = selected = null;
  tools.hidden = true;
  getSelection().removeAllRanges();
}

document.onselectionchange = () => showTools();
article.oncontextmenu = showTools;
// Keep the browser selection alive through the click, including reattachment.
tools.onmousedown = event => event.preventDefault();
$('#dismiss').onclick = clearSelection;
document.onkeydown = event => {
  if (event.key === 'Escape' && !tools.hidden) clearSelection();
};
$('#highlight').onclick = () => save({op: 'highlight', ...selected});
$('#comment').onclick = () => compose({op: 'comment', ...selected});
$('#use').onclick = () => compose({op: 'comment', ...selected}, true);
$('#attach').onclick = () => save({op: 'reattach', id: moving, ...selected});

function reattach(id) {
  if (selected) return save({op: 'reattach', id, ...selected});
  moving = id;
  showTools();
  if (compact.matches) article.scrollIntoView();
}

// A draft owns its revision and quote independently of incoming snapshots.
function compose(action, replace = false) {
  if (saving) return;
  if (draft && !replace) {
    notify('Post or cancel your current draft first.');
  } else {
    draft = action;
    if (draft.op === 'comment') mark('draft', [getSelection().getRangeAt(0).cloneRange()]);
    else navigate(draft.id);
    clearSelection();
    updateComposer();
  }
  composer.scrollIntoView({block: 'nearest'});
  message.focus({preventScroll: true});
}

function updateComposer() {
  composer.hidden = !draft;
  $('#empty').hidden = !!draft || view.threads.length > 0;
  if (!draft) return;
  const reply = draft.op === 'reply';
  const thread = reply && view.threads.find(t => t.id === draft.id);
  const stale = draft.revision !== view.revision;
  composer.querySelector('label').textContent = reply ? 'Reply' : 'Comment';
  composer.querySelector('blockquote').textContent = reply ? thread?.anchor.quote : draft.quote;
  let warning = '';
  if (reply && !thread) warning = 'This thread is no longer available.';
  else if (reply && thread.status === 'resolved') warning = canEdit() ?
    'Reopen this thread to reply.' : 'An editor must reopen this thread before you can reply.';
  else if (stale) warning = reply ? 'Document changed. Review the new text before replying.' :
    'Document changed. Select the passage again and choose Use selection.';
  $('#warning').textContent = warning;
  $('#confirm').hidden = !stale || thread?.status !== 'open';
  $('#post').textContent = reply ? 'Post reply' : 'Post comment';
  $('#post').disabled = !synced || saving || !!warning;
}

function closeComposer() {
  CSS.highlights?.delete('draft');
  draft = null;
  message.value = '';
  updateComposer();
}
$('#confirm').onclick = () => {
  draft.revision = view.revision;
  updateComposer();
};
$('#cancel').onclick = closeComposer;
composer.onsubmit = event => {
  event.preventDefault();
  if ($('#post').disabled) return;
  if (!message.value.trim()) return notify('Enter a message before posting.');
  save({...draft, body: message.value});
};

const ranges = new Map();
const timestamp = new Intl.DateTimeFormat(undefined, {month: 'short', day: 'numeric', hour: 'numeric', minute: '2-digit'});
const fragment = id => `#thread-${encodeURIComponent(id)}`;
const cardFor = id => document.getElementById(`thread-${id}`);

function appendMessage(container, record) {
  const by = document.createElement('strong');
  by.textContent = record.author;
  const time = document.createElement('time');
  time.dateTime = time.title = record.created_at;
  time.textContent = timestamp.format(new Date(record.created_at));
  const body = document.createElement('p');
  body.textContent = record.body ?? 'Highlighted this passage';
  container.append(by, time, body);
}

function threadCard(thread, i) {
  const {id, status, location, anchor, messages} = thread;
  const card = $('#thread').content.firstElementChild.cloneNode(true);
  const find = selector => card.querySelector(selector);
  card.id = `thread-${id}`;
  card.dataset.threadId = id;
  const link = find('a');
  link.href = fragment(id);
  link.textContent = `#${i + 1}`;
  link.title = 'Link to thread and passage';
  link.onclick = event => {
    if (event.ctrlKey || event.metaKey || event.shiftKey || event.altKey) return;
    event.preventDefault();
    navigate(id, 'passage');
  };
  const range = location.state === 'attached' && project(location);
  if (range) ranges.set(id, range);
  find('.placement').textContent = location.state === 'attached' && !range ? 'Attached · source only' : location.state;
  find('.status').textContent = status;
  card.classList.toggle('resolved', status === 'resolved');
  card.classList.toggle('unplaced', location.state !== 'attached');
  find('blockquote').textContent = anchor.quote;
  if (thread.original_quote !== anchor.quote) {
    find('details').hidden = false;
    find('details blockquote').textContent = thread.original_quote;
  }
  const content = find('.messages');
  if (messages[0]?.created_at !== thread.created_at) appendMessage(content, thread);
  for (const item of messages) appendMessage(content, item);
  find('.reply').hidden = !canComment() || status === 'resolved';
  find('.resolve').hidden = find('.reattach').hidden = !canEdit();
  find('footer').hidden = !canEdit() && find('.reply').hidden;
  find('.reply').onclick = () => compose({op: 'reply', id, revision: view.revision});
  find('.resolve').textContent = status === 'open' ? 'Resolve' : 'Reopen';
  find('.resolve').onclick = () => save({op: status === 'open' ? 'resolve' : 'reopen', id, revision: view.revision});
  find('.reattach').onmousedown = event => event.preventDefault();
  find('.reattach').onclick = () => reattach(id);
  return card;
}

function active() {
  return view.threads.find(t => fragment(t.id) === location.hash);
}

function focusThread(destination) {
  const thread = active();
  $('#cards [aria-current]')?.removeAttribute('aria-current');
  const range = thread && ranges.get(thread.id);
  mark('active', range ? [range] : []);
  if (!thread) return;
  const card = cardFor(thread.id);
  card.setAttribute('aria-current', 'true');
  if (!destination) return;
  if (!compact.matches || destination !== 'passage' || !range) card.scrollIntoView({block: 'nearest'});
  if (range && (!compact.matches || destination === 'passage')) {
    const rect = range.getBoundingClientRect();
    const table = range.startContainer.parentElement.closest('table');
    if (table) {
      const bounds = table.getBoundingClientRect();
      if (rect.left < bounds.left || rect.right > bounds.right) {
        table.scrollLeft += rect.left - bounds.left - Math.max(0, (bounds.width - rect.width) / 2);
      }
    }
    if (rect.top < $('.bar').offsetHeight || rect.bottom > innerHeight) {
      window.scrollBy(0, rect.top - innerHeight / 3);
    }
  }
}

function navigate(id, destination) {
  if (location.hash !== fragment(id)) history.pushState(null, '', fragment(id));
  focusThread(destination);
}

function step(delta) {
  const threads = view.threads;
  const i = threads.indexOf(active());
  const index = i < 0 ? (delta > 0 ? 0 : threads.length - 1) : (i + delta + threads.length) % threads.length;
  navigate(threads[index].id, 'card');
}
$('#prev').onclick = () => step(-1);
$('#next').onclick = () => step(1);
$('#read').onclick = () => article.scrollIntoView();
$('#discuss').onclick = () => rail.scrollIntoView();
window.onhashchange = () => { if (view) focusThread('card'); };
article.onclick = event => {
  if (!getSelection().isCollapsed) return;
  for (const [id, range] of ranges) {
    for (const rect of range.getClientRects()) {
      if (event.clientX >= rect.left && event.clientX < rect.right &&
          event.clientY >= rect.top && event.clientY < rect.bottom) return navigate(id, 'card');
    }
  }
};

function showAccount({name, role}) {
  $('#name').textContent = $('#name').title = name;
  $('#role').textContent = role;
  $('#permissions').textContent = permissions[role];
  $('#permissions').hidden = false;
  $('#hint').hidden = role === 'reader';
}

function render({markdown, html, ...snapshot}) {
  const initial = !view;
  const renamed = snapshot.path !== view?.path;
  // A first write assigns the review its ID. Replacing an existing ID,
  // unlike initializing it, means the draft belongs to another review.
  const replaced = !initial && (renamed || (view.document_id && snapshot.document_id !== view.document_id));
  // A reused address can serve identical Markdown with the same basename
  // and no sidecar. Even a matching review needs confirmation after restart.
  const switched = replaced || (!initial && snapshot.instance !== view.instance);
  const changed = snapshot.revision !== view?.revision;
  if (initial) $('#filename').hidden = $('nav').hidden = $('main').hidden = false;
  if (renamed) {
    $('#filename').textContent = snapshot.path;
    document.title = `${snapshot.path} · doct`;
  }
  if (switched) {
    follow = null;
    if (draft) draft.revision = null;
    if (replaced && draft?.op === 'reply') draft.id = null;
  }
  if (changed || switched) {
    CSS.highlights?.delete('draft');
    if (selected || moving) notify('Document changed. Please select the passage again.');
    if (selected || switched) clearSelection();
  }
  if (changed || renamed) renderDocument(markdown, html);
  view = snapshot;
  updateComposer();
  const count = view.threads.length;
  $('#total').textContent = $('#count').textContent = count;
  $('#prev').disabled = $('#next').disabled = !count;
  ranges.clear();
  const cards = document.createDocumentFragment();
  view.threads.forEach((thread, index) => cards.append(threadCard(thread, index)));
  $('#cards').replaceChildren(cards);
  mark('threads', ranges.values());
  focusThread(initial ? 'card' : null);
}

async function request(path, signal, data) {
  const options = {signal, mode: 'same-origin', redirect: 'error', cache: 'no-store'};
  if (path === '/api/logout') options.keepalive = true;
  if (data) {
    options.method = 'POST';
    // Firefox can send Origin: null on POST under the page's no-referrer policy.
    options.referrerPolicy = 'same-origin';
    options.headers = {'Content-Type': 'application/json'};
    options.body = JSON.stringify(data);
  }
  const response = await fetch(path, options);
  if (response.ok) return response;
  // A rejected credential invalidates the view even if the body is lost.
  const error = new Error(response.status === 401 ? 'Sign in required.' : (await response.json()).error);
  error.status = response.status;
  throw error;
}

function setConnection(status, detail = '') {
  synced = status === 'Live';
  const connection = $('#connection');
  connection.textContent = status;
  connection.title = detail;
  connection.classList.toggle('live', synced);
  if (draft) updateComposer();
}

// Serialize snapshots and coalesce invalidations during a fetch. Never
// replay a POST: a lost response does not imply a failed write.
let controller, updates, displayed, follow;
async function refresh() {
  const current = updates;
  if (!current) return;
  clearTimeout(current.poll);
  current.pending = true;
  if (current.refreshing) return;
  current.refreshing = true;
  const {signal} = current;
  const streaming = () => !current.events || current.events.readyState === EventSource.OPEN;
  // A revoked stream looks like a network failure to EventSource. Probe the
  // authenticated endpoint even while waiting for the stream to reconnect.
  const connected = () => !signal.aborted && (shared || streaming());
  let delay = 500;
  while (current.pending && connected()) {
    current.pending = false;
    let snapshot;
    try {
      const response = await request('/api/document', signal);
      const text = await response.text();
      if (!connected()) break;
      // Both polling and stream resyncs can return the same snapshot.
      // Leave the margin, scroll positions and draft controls untouched.
      if (text !== displayed) {
        snapshot = JSON.parse(text);
        displayed = text;
      }
    } catch (error) {
      if (shared && !signal.aborted && error.status === 401) {
        if (view || current.authenticated) return signInRequired('Your session ended. Sign in again to continue.');
        return signInRequired(current.actor ? 'Sign-in failed. Allow cookies for this site and try again.' : '');
      }
      // Retry missed reads even without another edit. A disconnected
      // stream will send a new initial event on reconnect.
      if (connected()) {
        // A server-side read error comes after authentication.
        if (shared && error.status === 500) current.authenticated = true;
        setConnection('Retrying', error.message);
        await new Promise(resolve => setTimeout(resolve, delay));
        delay = Math.min(delay * 2, 10000);
        current.pending = true;
      }
      continue;
    }
    delay = 500;
    if (snapshot) {
      // A cookie belongs to the browser, not the tab. Never transfer a
      // selection or draft to a replacement login, even for the same name.
      const actor = view?.actor || current.actor;
      if (shared && ((view && view.instance !== snapshot.instance) ||
          (actor && (actor.name !== snapshot.actor.name || actor.role !== snapshot.actor.role)))) {
        return sessionChanged();
      }
      if (shared && !actor) showAccount(snapshot.actor);
      render(snapshot);
    }
    if (!synced && !current.pending && streaming()) setConnection('Live');
    if (follow && cardFor(follow)) {
      navigate(follow, 'card');
      follow = null;
    }
  }
  current.refreshing = false;
  if (signal.aborted) return;
  if (!current.started) subscribe(current);
  else if (!current.events) current.poll = setTimeout(refresh, 1500);
}

async function save(action) {
  if (saving) return;
  if (!synced) return notify('Wait for the review to reconnect before saving.');
  const posting = action.op === 'comment' || action.op === 'reply';
  if (!shared && (posting || action.op === 'highlight')) {
    if (!author.value.trim()) {
      notify('Enter an author name.');
      return author.focus();
    }
    action.author = author.value;
  }
  saving = true;
  notify('');
  const originalSelection = selected;
  action.instance = view.instance;
  const signal = shared ? updates.signal : undefined;
  if (posting) message.readOnly = $('#post').disabled = $('#cancel').disabled = true;
  try {
    const response = await request('/api/threads', signal, action);
    const result = await response.json();
    if (signal?.aborted) return;
    if (posting) closeComposer();
    if (originalSelection && originalSelection === selected) clearSelection();
    if (action.instance === view.instance) follow = result.thread.id;
  } catch (error) {
    if (signal?.aborted) return;
    if (shared && error.status === 401) return signInRequired('Your session ended. Sign in again to continue.');
    if (shared && (error.status === 409 || error.status === 403)) setConnection('Reconnecting');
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
        message.readOnly = $('#cancel').disabled = false;
        updateComposer();
      }
      refresh();
    }
  }
}

function disconnect() {
  controller?.abort();
  clearTimeout(updates?.poll);
  updates = null;
  setConnection('Reconnecting');
}

function clearReview() {
  clearSelection();
  ranges.clear();
  CSS.highlights?.clear();
  source = runs = view = displayed = draft = follow = null;
  saving = synced = message.readOnly = $('#cancel').disabled = false;
  composer.hidden = $('main').hidden = $('nav').hidden = $('#filename').hidden = true;
  $('#account').hidden = $('#permissions').hidden = true;
  article.replaceChildren();
  $('#cards').replaceChildren();
  for (const element of [$('#filename'), $('#name'), $('#role'), $('#permissions'), $('#count'),
    $('#total'), $('#warning'), composer.querySelector('blockquote')]) element.textContent = '';
  $('#name').removeAttribute('title');
  document.title = 'doct';
  message.value = token.value = '';
  notify('');
}

function signInRequired(note, signingOut = false) {
  disconnect();
  if (view && location.hash.startsWith('#thread-')) history.replaceState(null, '', location.pathname + location.search);
  clearReview();
  $('#connection').hidden = true;
  $('#session-note').textContent = note;
  $('#login-error').textContent = '';
  $('#retry-logout').hidden = true;
  $('#retry-logout').onclick = null;
  login.hidden = false;
  $('#credentials').hidden = $('#signin').disabled = token.disabled = signingOut;
  if (!signingOut) token.focus();
}

function sessionChanged() {
  signInRequired('The active session changed. Reload to use it, sign out or sign in again.');
  $('#account').hidden = false;
}

login.onsubmit = async event => {
  event.preventDefault();
  if (!shared || token.disabled) return;
  $('#login-error').textContent = '';
  $('#session-note').textContent = 'Signing in…';
  token.disabled = $('#signin').disabled = true;
  // Set-Cookie can take effect before fetch or the actor body completes.
  // A rejected retry also says nothing about an earlier uncertain login.
  const previousSession = !$('#account').hidden;
  $('#account').hidden = false;
  controller = new AbortController();
  const {signal} = controller;
  const pending = request('/api/login', AbortSignal.any([signal, AbortSignal.timeout(15000)]), {token: token.value});
  token.value = '';
  try {
    const actor = await (await pending).json();
    if (!signal.aborted) start(actor);
  } catch (error) {
    if (signal.aborted) return;
    signInRequired('');
    if (error.status === 401 && !previousSession) {
      $('#login-error').textContent = 'That access token was not accepted. Check it and try again.';
      return;
    }
    $('#account').hidden = false;
    $('#login-error').textContent = (error.status === 401 ? 'That access token was not accepted.' : 'Could not confirm sign-in.') +
      ' A session may be active. Reload to check or sign out before leaving.';
  }
};

async function signOut(instance) {
  signInRequired('Signing out…', true);
  controller = new AbortController();
  const {signal} = controller;
  try {
    // Leaving the page must not cancel revocation. Only ignore the result
    // if this page is no longer responsible for the sign-out UI.
    await request('/api/logout', AbortSignal.timeout(15000), {instance});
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
$('#logout').onclick = () => signOut(view?.instance);

function start(actor) {
  login.hidden = true;
  $('#connection').hidden = false;
  $('.identity').hidden = shared;
  // A fresh tab may already have an HttpOnly cookie. Keep sign-out
  // available even if the first snapshot stalls or never arrives.
  $('#account').hidden = !shared;
  if (actor) showAccount(actor);
  if (!shared) $('#filename').hidden = $('nav').hidden = $('main').hidden = false;
  if (!CSS.highlights) notify('This browser cannot display passage highlights. Use a browser with CSS Highlight support.');
  setConnection('Connecting');
  controller = new AbortController();
  updates = {signal: controller.signal, actor};
  // Don't open a stream until the shared session has been authenticated.
  if (shared) refresh();
  else subscribe(updates);
}

window.onpageshow = () => start();
window.onpagehide = () => {
  disconnect();
  // The back/forward cache must not restore another user's document.
  if (shared) clearReview();
};
document.onvisibilitychange = () => {
  if (shared && !document.hidden) refresh();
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
        const events = new EventSource('/api/events');
        current.events = events;
        events.onmessage = refresh;
        // Keep the lock through native reconnects. Release it when leaving
        // (including back/forward caching) or if the stream fails permanently.
        return new Promise(release => {
          signal.addEventListener('abort', () => {
            events.close();
            release(true);
          });
          events.onerror = () => {
            if (signal.aborted) return;
            setConnection('Reconnecting');
            if (events.readyState === EventSource.CLOSED) release(true);
            else if (shared) refresh();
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
