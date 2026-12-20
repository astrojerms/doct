const $ = selector => document.querySelector(selector);
const encoder = new TextEncoder();
const handle = /^[A-Za-z0-9_][A-Za-z0-9_.-]*$/;
const decimal = /^(0|[1-9][0-9]*)$/;
const revision = /^sha256:[a-f0-9]{64}$/;
const nonblank = /[^\p{White_Space}]/u;
const kinds = {
  document: ['document'], thread: ['document', 'thread'], message: ['document', 'thread', 'id'],
  passage: ['document', 'revision', 'start', 'end']
};
const unavailable = 'This workspace target is unavailable.';
const invalid = 'Invalid workspace link. Paste only the # fragment.';
const stale = 'This passage link is stale. The source revision changed.';
const tooLong = 'Link unavailable: the target ID is too long.';

function fragment({kind, ...fields}) {
  if (fields.thread?.length > 4096 || fields.id?.length > 4096) return;
  // Match the catalog's form encoder even at the 4096-byte boundary.
  const params = new URLSearchParams(fields).toString().replaceAll('%7E', '~').replaceAll('*', '%2A');
  const hash = `#${kind}?${params}`;
  if (hash.length <= 4096) return hash;
}

// URLSearchParams is intentionally tolerant of broken escapes and malformed
// UTF-8. Decode strictly first: a replacement character can itself be an ID.
function parse(hash) {
  if (typeof hash !== 'string' || !hash.startsWith('#') || hash.length > 4096 ||
      /[\ud800-\udfff]/u.test(hash) || encoder.encode(hash).length > 4096) return;
  const split = hash.indexOf('?');
  const kind = hash.slice(1, split);
  if (split < 0 || !Object.hasOwn(kinds, kind)) return;
  const query = hash.slice(split + 1);
  if (/[\x00-\x20\x7f#?;]/.test(query)) return;
  const pairs = query.split('&');
  if (pairs.length !== kinds[kind].length) return;
  const target = {kind};
  const decode = text => decodeURIComponent(text.replaceAll('+', ' '));
  try {
    for (const pair of pairs) {
      const fields = pair.split('=');
      if (fields.length !== 2) return;
      const key = decode(fields[0]);
      if (!kinds[kind].includes(key) || Object.hasOwn(target, key)) return;
      const value = decode(fields[1]);
      if (!nonblank.test(value)) return;
      target[key] = value;
    }
  } catch (error) {
    if (error instanceof URIError) return;
    throw error;
  }
  if (target.document.length > 128 || !handle.test(target.document)) return;
  if (kind === 'passage') {
    if (!revision.test(target.revision) || !decimal.test(target.start) || !decimal.test(target.end)) return;
    target.start = Number(target.start);
    target.end = Number(target.end);
    if (!(target.start < target.end && target.end <= 16777216)) return;
  }
  return target;
}

function label(tag, text) {
  const item = document.createElement(tag);
  item.textContent = text;
  return item;
}

// Isolate names and snippets from the surrounding control labels and make
// control characters inert without altering the underlying target identity.
function display(text) {
  return text.replace(/[\p{Cc}\p{Bidi_Control}]/gu, ' ');
}

function describe(target) {
  if (target.kind === 'document') return 'Document';
  if (target.kind === 'passage') return `Source · bytes ${target.start}–${target.end}`;
  return `Thread ${display(target.thread)}` + (target.id ? ` · Message ${display(target.id)}` : '');
}

const resultKind = {document: 'Document', passage: 'Source passage', thread: 'Discussion', message: 'Message'};

function rowIdentity(row) {
  const {documentId, threadId, messageId, start, end, revision} = row.firstElementChild.dataset;
  if (documentId) return JSON.stringify([documentId, threadId, messageId, start, end, revision]);
}

function targetDetails(doc, target, context) {
  const details = document.createElement('details');
  details.className = 'workspace-target';
  const summary = label('summary', 'Target details');
  summary.setAttribute('aria-label', `Target details for ${context}`);
  details.append(summary);
  details.ontoggle = () => {
    if (!details.open) return;
    details.ontoggle = null;
    details.append(targetFields(doc, target));
  };
  return details;
}

function targetFields(doc, target) {
  const fields = document.createElement('dl');
  function add(name, value) {
    const description = document.createElement('dd');
    const code = document.createElement('code');
    // Mark edge spaces and invisible legacy ID characters without changing
    // the stored ID or the link. Escape backslashes to make this reversible.
    const exact = value.replace(/^\p{White_Space}+|\p{White_Space}+$|[\p{Cc}\p{Default_Ignorable_Code_Point}\\]/gu, chars => {
      if (chars === '\\') return '\\\\';
      let escaped = '';
      for (const ch of chars) {
        const point = ch.codePointAt(0);
        const hex = point.toString(16);
        escaped += point <= 0xffff ? `\\u${hex.padStart(4, '0')}` : `\\u{${hex}}`;
      }
      return escaped;
    });
    code.append(label('bdi', exact));
    description.append(code);
    fields.append(label('dt', name), description);
  }
  add('Document ID', doc.document_id);
  add('Revision', target.revision || doc.revision);
  if (target.thread) add('Thread ID', target.thread);
  if (target.id) add('Message ID', target.id);
  if (target.kind === 'passage') add('UTF-8 byte range (zero-based, end exclusive)', `[${target.start}, ${target.end})`);
  return fields;
}

export function createWorkspace({shared, request, button, copy, notify, connection, account, expired, changed, detachEdit, leave, open, refresh, drafts}) {
  const panel = $('#workspace');
  const title = $('#workspace-title');
  const home = $('#workspace-open');
  const heading = $('#workspace-document');
  const filters = $('#workspace-filters');
  const author = $('#author');
  const link = $('#workspace-link');
  const note = $('#workspace-note');
  const recovery = $('#workspace-drafts');
  const results = $('#workspace-results');
  const previous = $('#workspace-prev');
  const next = $('#workspace-next');
  const tabs = $('#workspace-panels');
  // Only edits and collaboration inputs have no checkpoint of their own.
  // Keep the previous reviewer until their editor has been detached: by
  // the time input fires, Author already contains the next (partial) name.
  const unsent = new Map();
  const copyNotice = 'Return to Workspace to copy your unsent text.';
  let reviewer, shownDrafts = 0;
  let running = false, actor, instance, current, controller, poll, last, personal;
  let mode = 'list', offset = 0, search = {}, warning = '';
  history.scrollRestoration = 'manual';

  // The login is independent of which (if any) review is open. Pin the
  // first authorized response, even if the catalog is empty.
  function accept(data) {
    const user = data.actor;
    if (!data.instance || (instance && instance !== data.instance) ||
        (shared && (!user || user.agent || (actor && (user.name !== actor.name || user.role !== actor.role ||
          !!user.source_write !== !!actor.source_write))))) {
      changed();
      return false;
    }
    instance = data.instance;
    actor = user;
    if (shared) {
      reviewer = user.name;
      account(user);
    }
    return true;
  }

  async function checkLogin(signal) {
    let data;
    try {
      const response = await request('/api/workspace', AbortSignal.any([signal, AbortSignal.timeout(3000)]),
        {op: 'list', allow: [current.document]});
      data = await response.json();
    } catch (error) {
      // Network loss is inconclusive; the document retry stays suspended.
      if (!signal.aborted && error.status === 401) expired();
      return;
    }
    if (!signal.aborted) accept(data);
  }

  function hideUnsent() {
    recovery.hidden = true;
    recovery.replaceChildren();
  }

  function keep(text) {
    if (!text) return;
    if (!unsent.has(reviewer)) unsent.set(reviewer, new Set());
    unsent.get(reviewer).add(text);
  }

  function hasUnsent() {
    return unsent.has(reviewer) || drafts.detachedCount > 0;
  }

  function clearCopyNotice() {
    if ($('#notice span').textContent === copyNotice && !hasUnsent()) notify('');
  }

  // Do not put detached work in the DOM until the navigator has confirmed
  // the same login. No control here can restore a target or submit a write.
  function showUnsent() {
    // A different tab can retire a durable checkpoint between polls.
    const count = drafts.detachedCount;
    if (shownDrafts !== count) hideUnsent();
    shownDrafts = count;
    const texts = unsent.get(reviewer);
    if ((texts || shownDrafts) && !recovery.childElementCount) {
      recovery.append(label('p', 'Copy your unsent text before leaving this session. Check for saved changes before posting again.'));
      function addText(text) {
        const field = document.createElement('textarea');
        field.readOnly = true;
        field.autocomplete = 'off';
        field.setAttribute('aria-label', 'Draft text');
        field.value = text;
        recovery.append(field);
      }
      texts?.forEach(addText);
      for (const text of drafts.detachedText()) addText(text);
      button(recovery, 'Discard unsent text', () => {
        if (!drafts.discardDetached()) notify('Browser storage unavailable. A saved draft may reappear after reloading.');
        unsent.delete(reviewer);
        hideUnsent();
      });
    }
    recovery.hidden = !recovery.childElementCount;
  }

  // Only references survive closing a navigator. Never persist an account,
  // label, search, source snapshot or protected user's personal lists.
  function lists() {
    const key = 'doct.workspace:' + JSON.stringify([location.origin, instance, shared ? actor.name : author.value]);
    if (personal?.key === key) return personal;
    personal = {key, bookmarks: [], recent: []};
    if (shared) return personal;
    try {
      const saved = JSON.parse(localStorage.getItem(key));
      for (const [name, limit] of [['bookmarks', 32], ['recent', 16]]) {
        if (!Array.isArray(saved?.[name])) continue;
        for (const raw of saved[name].slice(0, limit)) {
          const target = parse(raw);
          if (!target || (name === 'recent' && target.kind !== 'document')) continue;
          const hash = fragment(target);
          if (hash && !personal[name].includes(hash)) personal[name].push(hash);
        }
      }
    } catch (error) {
      if (!(error instanceof DOMException || error instanceof SyntaxError)) throw error;
      notify('Browser storage unavailable. Workspace lists may not survive this tab.');
    }
    return personal;
  }

  function remember(name, hash, remove = false) {
    const state = lists();
    const items = state[name];
    const index = items.indexOf(hash);
    if (index >= 0) items.splice(index, 1);
    if (!remove) items.unshift(hash);
    items.splice(name === 'recent' ? 16 : 32);
    if (shared) return;
    try {
      localStorage.setItem(state.key, JSON.stringify({bookmarks: state.bookmarks, recent: state.recent}));
    } catch (error) {
      if (!(error instanceof DOMException)) throw error;
      notify('Could not save workspace lists. Changes may not survive this tab.');
    }
  }

  function bookmark(target) {
    const hash = fragment(target);
    if (!hash) return notify(tooLong);
    notify('Bookmark saved. Find it under Workspace → Bookmarks.');
    remember('bookmarks', hash);
  }

  function share(target) {
    const hash = fragment(target);
    if (!hash) return notify(tooLong);
    copy(target, hash);
  }

  function actions(container, target) {
    button(container, `Copy ${target.kind} link`, () => share(target));
    button(container, `Bookmark ${target.kind}`, () => bookmark(target));
  }

  // These are separate, explicit controls, never links installed in the
  // rendered markup. Only a whole standalone fragment can supply a target.
  function references(container, body) {
    let count = 0;
    for (const [, hash] of body.matchAll(/(?:^|\s)(#(?:document|thread|message|passage)\?\S+)/g)) {
      if (!parse(hash)) continue;
      count++;
      button(container, count === 1 ? 'Follow link' : `Follow link ${count}`, () => go(hash));
      if (count === 8) break;
    }
  }

  function cancel() {
    controller?.abort();
    clearTimeout(poll);
  }

  function clearRows() {
    results.replaceChildren();
    last = null;
    previous.hidden = next.hidden = true;
    next.onclick = null;
    note.textContent = '';
  }

  function row(list, doc, target, detail, snippet, position) {
    // Only this activation carries the submitted search, never the fragment,
    // bookmark, history entry or a newer edit to the search field.
    const searchText = mode === 'search' && target.thread ? search.query : undefined;
    const item = document.createElement('li');
    list.append(item);
    const choice = button(item, '', () => {
      const hash = fragment(target);
      if (!hash) return notify(tooLong);
      go(hash, searchText);
    });
    if (!doc) {
      choice.textContent = 'Unavailable bookmark';
      choice.disabled = true;
      return item;
    }
    choice.dataset.documentId = doc.document_id;
    if (target.kind === 'passage') {
      choice.dataset.revision = target.revision;
      choice.dataset.start = target.start;
      choice.dataset.end = target.end;
    }
    if (target.thread) choice.dataset.threadId = target.thread;
    if (target.id) choice.dataset.messageId = target.id;
    const path = display(doc.path);
    choice.append(label('bdi', path));
    const historyRow = mode === 'bookmarks' || mode === 'recent';
    if (historyRow) choice.append(label('span', doc.document_id));
    choice.append(label('span', detail));
    const preview = snippet ? display(snippet) : '';
    if (preview) choice.append(label('bdi', preview));
    if (historyRow) {
      if (target.revision) choice.append(label('span', target.revision));
    } else {
      const inTree = mode === 'list';
      const ordinal = `${inTree ? 'document' : 'result'} ${position}`;
      const caption = `${path} ${detail}${preview ? ` ${preview}` : ''}`.trimEnd();
      choice.setAttribute('aria-label', `${caption}, ${ordinal}`);
      const context = inTree ? path : `${resultKind[target.kind].toLowerCase()} in ${path}`;
      item.append(targetDetails(doc, target, `${ordinal}: ${context}`));
    }
    return item;
  }

  function tree(root, docs, closed) {
    const branches = new Map();
    let position = 0;
    for (const doc of docs) {
      let list = root, path = '';
      for (const name of doc.path.split('/').slice(0, -1)) {
        path += name + '/';
        if (!branches.has(path)) {
          const branch = document.createElement('li');
          const folder = document.createElement('details');
          const children = document.createElement('ul');
          folder.dataset.path = path;
          folder.open = !closed.has(path);
          folder.append(label('summary', display(name) + '/'), children);
          branch.append(folder);
          list.append(branch);
          branches.set(path, children);
        }
        list = branches.get(path);
      }
      row(list, doc, {kind: 'document', document: doc.document_id},
        `${doc.threads} thread${doc.threads === 1 ? '' : 's'} · ${doc.open} open`, '', ++position);
    }
    return docs.length;
  }

  function historyList(root, docs) {
    const visible = new Map(docs.map(doc => [doc.document_id, doc]));
    let count = 0;
    for (const hash of lists()[mode]) {
      const target = parse(hash);
      const doc = visible.get(target.document);
      if (!doc && mode === 'recent') continue;
      // Show only the saved reference beside a fresh document label. The
      // full destination, including thread visibility, is checked on open.
      const outdated = doc && target.revision && target.revision !== doc.revision;
      const item = row(root, doc, target, describe(target) + (outdated ? ' · Stale passage' : ''));
      if (mode === 'bookmarks') button(item, 'Remove bookmark', () => {
        remember('bookmarks', hash, true);
        load(true);
      });
      count++;
    }
    return count;
  }

  function draw(data, focus) {
    const old = document.activeElement;
    const hadFocus = results.contains(old);
    const closed = new Set([...results.querySelectorAll('details[data-path]:not([open])')].map(item => item.dataset.path));
    const inspected = new Set([...results.querySelectorAll('.workspace-target[open]')].map(item => rowIdentity(item.parentElement)));
    const root = document.createElement('ul');
    let count;
    if (mode === 'list') count = tree(root, data.documents, closed);
    else if (mode === 'bookmarks' || mode === 'recent') count = historyList(root, data.documents);
    else {
      for (const match of data.matches) {
        const target = parse(match.fragment);
        if (!target || target.document !== match.document_id) continue;
        row(root, match, target, [resultKind[target.kind], ...(match.reasons || [])].join(' · '), match.snippet,
          offset + root.childElementCount + 1);
      }
      count = root.childElementCount;
      previous.hidden = !offset;
      next.hidden = !data.has_more;
      const length = data.matches.length;
      next.onclick = () => {
        offset += length;
        load(true);
      };
    }
    const who = mode === 'inbox' ? `Inbox for ${shared ? actor.name : author.value} · ` : '';
    let summary = count ? `${count} ${count === 1 ? 'result' : 'results'}` : 'No results';
    if (count && (offset || data.has_more)) summary = `Results ${offset + 1}–${offset + count}`;
    note.textContent = warning || who + summary + (data.partial ? ' · Partial results: some discussion IDs are too long to link.' : '');
    if (inspected.size) {
      for (const details of root.querySelectorAll('.workspace-target')) {
        details.open = inspected.has(rowIdentity(details.parentElement));
      }
    }
    let same;
    if (!focus && hadFocus) {
      // A new count is still the same document, but a result in the same
      // position or with identical snippet text need not be the same target.
      const path = old.parentElement.dataset.path;
      const isRow = old.tagName === 'BUTTON' && old.matches(':first-child');
      const key = path ? undefined : rowIdentity(old.closest('li'));
      const candidates = old.tagName === 'SUMMARY' ? root.querySelectorAll('summary') : root.querySelectorAll('button');
      for (const item of candidates) {
        const itemPath = item.parentElement.dataset.path;
        if (path ? path === itemPath : !itemPath && key && isRow === (item.tagName === 'BUTTON' && item.matches(':first-child')) &&
          key === rowIdentity(item.closest('li'))) {
          same = item;
          break;
        }
      }
    }
    results.replaceChildren(root);
    const activeTab = () => tabs.querySelector('[aria-pressed="true"]');
    if (focus) (root.querySelector('button:enabled') || activeTab()).focus();
    else if (hadFocus) (same || activeTab()).focus();
  }

  function query() {
    if (mode === 'search') return {op: mode, offset, ...search};
    if (mode === 'inbox') return shared ? {op: mode, offset} : {op: mode, offset, as: author.value};
  }

  function filterError(body) {
    if (!body) return '';
    if (Object.values(body).some(value => typeof value === 'string' && encoder.encode(value).length > 4096)) {
      return 'Use at most 4,096 bytes per field.';
    }
    if (body.assignee && !handle.test(body.assignee)) return 'Use a reviewer handle without @ or spaces for Assignee.';
    if (body.author && !nonblank.test(body.author)) return 'Enter a nonblank author name.';
    if (mode === 'inbox' && !shared && !handle.test(author.value)) return 'Set Author to a reviewer handle without @ or spaces.';
    return '';
  }

  async function load(focus = false, background = false) {
    cancel();
    controller = new AbortController();
    const {signal} = controller;
    if (!background) {
      clearRows();
      note.textContent = warning || 'Loading…';
    }
    const body = query();
    // Keep checking the login even when a local filter is invalid.
    const errorNote = filterError(body);
    try {
      const response = await request('/api/workspace', AbortSignal.any([signal, AbortSignal.timeout(15000)]), errorNote ? undefined : body);
      const text = await response.text();
      if (signal.aborted) return;
      if (text !== last || focus) {
        const data = JSON.parse(text);
        if (!accept(data)) return;
        if (errorNote) note.textContent = errorNote;
        else draw(data, focus);
        last = text;
      }
      showUnsent();
      connection('Live');
    } catch (error) {
      if (signal.aborted) return;
      if (shared && error.status === 401) return expired();
      recovery.hidden = true;
      clearRows();
      note.textContent = error.status === 503 ? 'Workspace busy. Retrying…' : 'Workspace unavailable. Retrying…';
      connection('Retrying');
    }
    if (!signal.aborted) poll = setTimeout(() => load(false, true), 2000);
  }

  function select(name) {
    mode = name;
    warning = '';
    offset = 0;
    for (const tab of tabs.children) tab.setAttribute('aria-pressed', String(tab.id === `workspace-${name}`));
    filters.hidden = mode !== 'search';
    if (!filters.hidden) $('#workspace-query').focus();
    load();
  }

  // A route owns one set of requests, drafts, dialogs and stream subscriptions.
  // Tear it down synchronously before requesting the next authorized view.
  function route({message = '', acknowledge = false, searchText} = {}) {
    if (!running) return;
    cancel();
    hideUnsent();
    keep(detachEdit());
    for (const text of leave(!!message)) keep(text);
    clearRows();
    heading.hidden = true;
    heading.replaceChildren();
    link.value = '';
    warning = message;
    current = parse(location.hash);
    panel.hidden = !!current;
    home.hidden = !current;
    window.scrollTo(0, 0);
    if (shared && actor && !message) account(actor);
    if (current) {
      home.focus();
      open(current, acknowledge, searchText);
    } else {
      if (location.hash) {
        warning = invalid;
        history.replaceState(null, '', location.pathname);
      }
      title.focus();
      load();
    }
  }

  function go(hash, searchText) {
    if (hash && !parse(hash)) {
      warning = note.textContent = invalid;
      return;
    }
    if (location.hash !== hash) history.pushState(null, '', hash || location.pathname);
    route({acknowledge: true, searchText});
  }

  function fail(message = unavailable) {
    history.replaceState(null, '', location.pathname);
    route({message});
  }

  home.onclick = () => go('');
  for (const tab of tabs.children) tab.onclick = () => select(tab.id.slice('workspace-'.length));
  previous.onclick = () => {
    offset = Math.max(0, offset - 200);
    load(true);
  };
  filters.onsubmit = event => {
    event.preventDefault();
    search = {};
    for (const field of ['query', 'author', 'assignee', 'status']) {
      const value = $(`#workspace-${field}`).value;
      if (value) search[field] = value;
    }
    offset = 0;
    warning = '';
    load(true);
  };
  $('#workspace-destination').onsubmit = event => {
    event.preventDefault();
    go(link.value);
  };
  panel.onkeydown = event => {
    if (event.isComposing || !results.contains(event.target) || !['ArrowDown', 'ArrowUp'].includes(event.key)) return;
    const controls = [...results.querySelectorAll('button:enabled, summary')].filter(item => item.getClientRects().length);
    const index = controls.indexOf(event.target);
    if (index < 0) return;
    event.preventDefault();
    controls[index + (event.key === 'ArrowDown' ? 1 : -1)]?.focus();
  };
  function recheck() {
    if (!running || document.hidden) return;
    if (current) refresh();
    else load(false, true);
  }
  window.addEventListener('focus', recheck);
  document.addEventListener('visibilitychange', recheck);
  window.addEventListener('hashchange', () => route());
  if (!shared) window.addEventListener('storage', event => {
    if (!personal || (event.key && event.key !== personal.key)) return;
    personal = null;
    if (running && !current && (mode === 'bookmarks' || mode === 'recent')) load();
  });

  return {
    accept, checkLogin, changed, fail, actions, references, share, bookmark, fragment, clearCopyNotice,
    get instance() { return instance; },
    get target() { return current; },
    start(user) {
      running = true;
      actor = user;
      reviewer = shared ? user?.name : author.value;
      tabs.firstElementChild.setAttribute('aria-pressed', 'true');
      route();
    },
    stop() {
      running = false;
      cancel();
      unsent.clear();
      hideUnsent();
      clearRows();
      panel.hidden = home.hidden = heading.hidden = filters.hidden = true;
      heading.replaceChildren();
      filters.reset();
      link.value = '';
      search = {};
      offset = 0;
      warning = '';
      mode = 'list';
      for (const tab of tabs.children) tab.removeAttribute('aria-pressed');
      personal = current = actor = instance = reviewer = null;
    },
    authorChanged() {
      if (!running || reviewer === author.value) return;
      keep(detachEdit());
      hideUnsent();
      reviewer = author.value;
      personal = null;
      if (current) {
        if (hasUnsent()) notify(copyNotice);
        else clearCopyNotice();
      } else if (['bookmarks', 'recent', 'inbox'].includes(mode)) select(mode);
      else if (hasUnsent()) load(false, true);
    },
    opened(view) {
      const target = {kind: 'document', document: view.document_id};
      heading.hidden = false;
      heading.replaceChildren(label('bdi', display(view.path)), label('code', view.document_id));
      actions(heading, target);
      if (hasUnsent()) notify(copyNotice);
      remember('recent', fragment(target));
    },
    select(target) {
      current = target;
      const hash = fragment(target);
      if (!hash) {
        history.replaceState(null, '', location.pathname);
        return notify(tooLong);
      }
      if (location.hash !== hash) history.pushState(null, '', hash);
    },
    check(view, bytes) {
      if (view.document_id !== current.document) return unavailable;
      if (current.thread) {
        const thread = view.threads.find(item => item.id === current.thread);
        if (!thread || (current.id && !thread.messages.some(item => item.id === current.id && !item.deleted))) return unavailable;
      }
      if (current.kind === 'passage') {
        if (view.revision !== current.revision) return stale;
        const {start, end} = current;
        if (end > bytes.length || (bytes[start] & 192) === 128 || (bytes[end] & 192) === 128) return invalid;
      }
    }
  };
}
