import {artifactStatement, originalSourceRange, targetLabel} from './artifacts.js';
import {answerPlacement, answerState, answerSummary, answerText, answerWarning} from './questions.js';

const $ = selector => document.querySelector(selector);
const author = $('#author');
const activity = $('#activity');
const items = $('#activity-items');
const dialog = $('#collaborate');
const form = dialog.querySelector('form');
const context = $('#collaboration-context');
const reviewer = $('#reviewer');
const contribution = $('#contribution');
const deletion = $('#delete-passage');
const submit = $('#submit-collaboration');
const cancel = $('#cancel-collaboration');
const error = $('#collaboration-error');
const validHandle = name => /^[A-Za-z0-9_][A-Za-z0-9_.-]*$/.test(name);
const encoder = new TextEncoder();
const outcomes = {complete: 'Completion', approve: 'Approval'};
const kinds = {
  needs_response: 'Needs response', awaiting_verification: 'Awaiting verification',
  placement_check: 'Placement check', pending_decision: 'Pending decision'
};
const back = $('#evidence-return');
const exactSource = $('#evidence-source');
const names = {
  assign: 'Assign', unassign: 'Unassign', request: 'Request review', suggest: 'Suggest edit',
  complete: 'Complete', approve: 'Approve', accept: 'Accept', reject: 'Reject'
};
const notes = {
  assign: 'Route this discussion to a reviewer. Assignment does not grant access.',
  unassign: 'Clear this assignment without changing the discussion.',
  request: 'Ask for evidence about this passage on this revision. This does not assign the discussion.',
  complete: 'Record work completed on this revision, without approving it. This does not resolve the discussion or apply edits.',
  approve: 'Endorse this revision. Approval does not resolve the discussion or apply edits.',
  suggest: 'Propose a replacement for this exact passage. The source will not change. New lines use LF.',
  accept: 'This final decision writes the change below to the source. Check the full diff before confirming.',
  reject: 'This final decision rejects the proposal without changing the source.'
};

function element(tag, text, style) {
  const node = document.createElement(tag);
  if (text) node.textContent = text;
  if (style) node.className = style;
  return node;
}

export function reviewDetails(label, ...content) {
  const details = element('details', '', 'review-details');
  details.append(element('summary', label), ...content);
  return details;
}

function excerpt(text) {
  return text.length > 160 ? text.slice(0, 159) + '…' : text;
}

// Cards, activity and comparison read the same snapshot. Never join a
// response to a request from another thread or a previous snapshot.
const reviews = new WeakMap();
function reviewMessages(thread) {
  let index = reviews.get(thread);
  if (!index) {
    index = {requests: new Map(), responses: new Map()};
    for (const message of thread.messages) {
      if (message.deleted) continue;
      if (message.request) index.requests.set(message.id, {message, number: index.requests.size + 1});
      if (message.response) index.responses.set(message.response.request_id, message);
    }
    reviews.set(thread, index);
  }
  return index;
}

export function reviewAuthor({agent, author}) {
  return agent ? `Agent ${author}` : author;
}

// A withdrawal retains the opener's attribution. A highlight's first
// message can instead be a later reply, even from a namesake.
function threadAuthor({author, created_at, messages: [first]}) {
  return first && first.author === author && first.created_at === created_at &&
    !first.request && !first.response && !first.address ? reviewAuthor(first) : author;
}

function threadPlacement(location, position) {
  if (location.state === 'attached') return position(location.start);
  const reason = location.reason || (location.state === 'ambiguous' ? 'multiple matches' : 'no verified match');
  return `Unplaced · ${reason}`;
}

function previewExcerpt(quote) {
  return quote.length > 512 ? quote.slice(0, 512) + '…' : quote;
}

// Describe only the visible snapshot. The composer and preview reread it
// on refresh; an assignment instead expires when its guarded target changes.
export function appendThreadTarget(target, thread, position, revision, evidence, action = 'preview') {
  const {messages: [opener], answer_selection: selected, anchor, original_quote, location} = thread;
  const attached = location.state === 'attached';
  const answer = answerText(thread);
  const prefix = action === 'reply' || action === 'preview' ? 'Reply to ' : answer ? 'Answer by ' : 'Discussion by ';
  target.append(prefix, element('bdi', threadAuthor(thread)), ` · ${thread.status}`);
  if (thread.target) {
    target.append(' · ', element('bdi', targetLabel(thread.target, true)));
    evidence.push(targetLabel(thread.target), originalSourceRange(anchor));
  }
  const range = attached ? `UTF-8 bytes ${location.start}–${location.end} (end exclusive)` : location.state;
  evidence.push(`Current revision ${revision} · ${range}`);
  if (!answer) {
    target.append(` · ${threadPlacement(location, position)}`);
    const display = action === 'preview' ? previewExcerpt : text => text;
    return answerWarning(thread) || (thread.target ? artifactStatement(thread, display) : display(anchor.quote));
  }

  // Only a verified answer can supply an original choice. The discussion
  // may now point to another passage, even at the same byte offsets.
  target.append(` · ${answerPlacement(thread, position)}`);
  evidence.push(`Message ${opener.id}`, `Question ${opener.answer.question_id} · ${opener.answer.digest}`,
    `Answered on ${selected.revision} · UTF-8 bytes ${selected.start}–${selected.end}`, original_quote);
  if (anchor.quote !== original_quote) {
    target.append(element('br'), attached ? 'Current passage: ' : 'Last selected passage: ', element('bdi', previewExcerpt(anchor.quote)));
    evidence.push(anchor.quote);
  }
  return answer;
}

function responseLabel(message) {
  return `${outcomes[message.response.outcome]} by ${reviewAuthor(message)}`;
}

function questionHeading({message, number}) {
  return `Question ${number} · ${reviewAuthor(message)} asked:`;
}

function questionLabel(question) {
  return `${questionHeading(question)} ${excerpt(question.message.body)}`;
}

// Only the reviewed revision can translate the saved byte offset into a
// line and column. The discussion may now point to a different occurrence.
function reviewedAt(anchor, revision, position) {
  return anchor.revision === revision ? `Original passage · ${position(anchor.start)}` : 'Original passage · different revision';
}

function reviewedPassage(anchor, revision, position) {
  return `${reviewedAt(anchor, revision, position)} · “${excerpt(anchor.quote)}”`;
}

// A report can refer to a different passage even when its discussion
// hasn't moved. The feedback state is independent of the range's revision.
function reportedRange({start, end, revision}, current, position) {
  if (revision !== current) return 'Reported range · different revision';
  if (start === end) return `Insertion point · ${position(start)}`;
  return `Reported range · ${position(start)} to ${position(end)} (end exclusive)`;
}

export function reportedRangeDetails({start, end, revision}) {
  return `Reported range · UTF-8 bytes ${start}–${end} (end exclusive) · revision ${revision}`;
}

function proposedChange({replacement}) {
  return replacement === '' ? 'Deletion' : `Replacement: ${excerpt(replacement)}`;
}

// Use the original validated choice, never a generated message or the
// current question's options, to describe an answer.
export function recordLabel(thread, message, suggestion, revision, position, activityItem) {
  const record = message ?? suggestion;
  const author = `${record ? reviewAuthor(record) : threadAuthor(thread)} · `;
  const answer = (!record || record === thread.messages[0]) && answerText(thread);
  if (answer) {
    const passage = thread.anchor.quote === thread.original_quote ? '' : ` · Discussion passage: “${excerpt(thread.anchor.quote)}”`;
    const body = message && message.body !== answerSummary(message.answer) ? ` · ${excerpt(message.body)}` : '';
    return `${author}${answer} · ${answerPlacement(thread, position)}${passage}${body}`;
  }
  if (!record) {
    const description = answerWarning(thread) || (thread.target ? artifactStatement(thread, excerpt) : excerpt(thread.anchor.quote));
    return author + description;
  }
  if (suggestion) {
    const decision = suggestion.applied_revision ? 'Applied' : outcome(suggestion);
    const stale = staleReason(thread, suggestion.anchor, revision);
    const passage = reviewedPassage(suggestion.anchor, revision, position);
    return `${author}${decision} · ${proposedChange(suggestion)}${stale ? ` · ${stale}` : ''} · ${passage}`;
  }
  const warning = answerWarning(thread, message);
  if (warning) return author + warning;
  const body = excerpt(message.body);
  if (message.address) {
    const range = message.address.start === undefined ? '' : ` · ${reportedRange(message.address, revision, position)}`;
    return `${author}Reported addressed · ${addressState(thread, message.id)}${range} · ${body}`;
  }
  // A summary or direct response names the outcome. A mention of the
  // same message is an independent notification without that decision.
  if (message.response) {
    const question = reviewMessages(thread).requests.get(message.response.request_id);
    const outcome = activityItem?.outcome === message.response.outcome ? '' : `${outcomes[message.response.outcome]} · `;
    if (!question) return `${author}${outcome}Request unavailable · ${body}`;
    const {request} = question.message;
    const stale = staleReason(thread, request, revision);
    return `${author}${outcome}${stale ? `${stale} · ` : ''}${body} · ${questionLabel(question)} · ${reviewedPassage(request, revision, position)}`;
  }
  if (message.request) {
    const stale = staleReason(thread, message.request, revision);
    const recipient = activityItem?.reason ? `To ${message.request.to}` : `Request to ${message.request.to}`;
    const {number} = reviewMessages(thread).requests.get(message.id);
    return `${author}${recipient}${stale ? ` · ${stale}` : ''} · Question ${number}: ${body} · ${reviewedPassage(message.request, revision, position)}`;
  }
  return author + body;
}

function identifier(label, id) {
  const line = element('p', label + ' ', 'review-id');
  line.append(element('code', id));
  return line;
}

function addressState(thread, id) {
  return thread.address_state?.[id] ?? 'unavailable';
}

function reportsFor(thread, id) {
  // Opaque feedback IDs can also name properties of Object.prototype.
  const links = thread.addressed_by;
  if (links && Object.hasOwn(links, id)) return links[id];
}

function evidenceSummary(thread, evidence) {
  let current = 0, stale = 0, unavailable = 0;
  for (const address of evidence) {
    const state = addressState(thread, address);
    if (state === 'current') current++;
    else if (state === 'stale') stale++;
    else unavailable++;
  }
  return current === evidence.length ?
    `Reported addressed by ${current} evidence ${current === 1 ? 'reply' : 'replies'}` :
    'Evidence' + (current ? ` · ${current} current` : '') + (stale ? ` · ${stale} stale` : '') +
      (unavailable ? ` · ${unavailable} unavailable` : '');
}

function evidenceDetail(thread, id) {
  const evidence = reportsFor(thread, id);
  if (!evidence) return '';
  let detail = '';
  for (const report of evidence) {
    detail += ` · evidence ${report} (${addressState(thread, report)})`;
  }
  return detail;
}

function targetReason(thread, anchor, revision) {
  const {location} = thread;
  if (location.state !== 'attached') return 'unplaced';
  if (location.start !== anchor.start || thread.anchor.quote !== anchor.quote) return 'moved';
  if (revision !== anchor.revision) return 'stale';
  return '';
}

function staleReason(thread, anchor, revision) {
  switch (targetReason(thread, anchor, revision)) {
  case 'unplaced': return `Stale · unplaced (${thread.location.state})`;
  case 'moved': return 'Stale · passage moved';
  case 'stale': return 'Stale · source changed';
  default: return '';
  }
}

// A loaded page may reconnect to a pre-work listener. Mirror session.Work
// for its v1–v6 discussion, which has no address reports or applied revisions.
function legacyWork({threads, revision}) {
  const work = [];
  for (const thread of threads) {
    if (thread.deleted) continue;
    const {id, status, location, messages, suggestions = []} = thread;
    const open = status !== 'resolved';
    if (!open && !suggestions.some(s => s.status === 'pending')) continue;

    const items = [], decided = [];
    if (location.state !== 'attached') {
      items.push({kind: 'placement_check', reason: location.state, detail: location.reason});
    }
    if (open) {
      const answered = new Set();
      for (const m of messages) {
        if (!m.deleted && m.response) answered.add(m.response.request_id);
      }
      for (const m of messages) {
        if (m.deleted || m.response || m.address || answered.has(m.id)) continue;
        const item = {kind: 'needs_response', message_id: m.id, author: m.author, agent: m.agent};
        if (m.request) {
          item.request_id = m.id;
          item.to = m.request.to;
          item.revision = m.request.revision;
          item.reason = targetReason(thread, m.request, revision);
          if (item.reason) item.kind = 'placement_check';
        }
        items.push(item);
      }
    }
    for (const s of suggestions) {
      const proposal = {suggestion_id: s.id, author: s.author, agent: s.agent};
      if (s.status !== 'pending') {
        decided.push({...proposal, status: s.status, result: s.status === 'accepted' ? 'unknown' : 'rejected'});
        continue;
      }
      const reason = targetReason(thread, s.anchor, revision);
      if (reason) items.push({...proposal, kind: 'placement_check', reason});
      items.push({...proposal, kind: 'pending_decision', revision: s.anchor.revision, stale: !!reason});
    }
    // A bare highlight or a thread with no visible messages is still open.
    if (!items.length) items.push({kind: 'needs_response'});
    work.push({thread_id: id, status, placement: location.state, items, decided,
      kinds: Object.keys(kinds).filter(kind => items.some(item => item.kind === kind))});
  }
  return work;
}

function target({start, quote, revision}) {
  const end = start + encoder.encode(quote).length;
  const line = element('p', `UTF-8 bytes ${start}–${end} (end exclusive) · revision `, 'review-target');
  line.append(element('code', revision));
  return line;
}

// Keep the original selectable. Use printable ASCII for the exact reading
// instead of guessing which Unicode characters a font will make visible.
const needsLiteral = /[^\x20-\x7e]|\\|^ | $| {2}/;
function diffText(container, label, text, style) {
  container.append(element('p', label, 'diff-label'), element('pre', text, style));
  if (!needsLiteral.test(text)) return;

  // Quote backslashes and controls before introducing our own escapes.
  const literal = JSON.stringify(text).replace(/[^\x20-\x7e]| +/gu, (part, index, quoted) => {
    if (part[0] !== ' ') return `\\u{${part.codePointAt(0).toString(16)}}`;
    // Leave a single space readable unless it touches a delimiting quote.
    if (part === ' ' && index > 1 && index < quoted.length - 2) return part;
    return '\\u{20}'.repeat(part.length);
  });
  container.append(element('code', `Escaped: ${literal}`, 'escaped'));
}

// Accepted proposals report the revision their acceptance produced. Without
// one, the acceptance predates that record and its result is unknown.
export function outcome({status, applied_revision}) {
  if (status === 'pending') return 'Pending decision';
  if (status === 'rejected') return 'Rejected';
  return applied_revision ? `Applied at revision ${applied_revision}` : 'Accepted · result unknown';
}

function proposal(container, suggestion, stale, revision, position) {
  const {id, author, agent, status, anchor, replacement} = suggestion;
  const heading = element('p', `Proposal · ${status} · Proposed by `, 'suggestion-heading');
  if (agent) heading.append(element('span', 'Agent', 'agent'), ' ');
  heading.append(element('bdi', author));
  const details = reviewDetails('Proposal details', identifier('Suggestion', id), target(anchor));
  details.dataset.evidenceKey = `proposal:${id}`;
  container.append(heading, element('p', reviewedAt(anchor, revision, position), 'review-label'), details);
  if (suggestion.applied_revision) container.append(element('p', 'Applied', 'review-label'));
  (suggestion.applied_revision ? details : container).append(element('p', outcome(suggestion), 'outcome'));
  if (stale) container.append(element('p', stale, 'stale'));
  const diff = element('div', '', 'diff');
  diffText(diff, '− Removed', anchor.quote, 'removed-text');
  if (replacement === '') diff.append(element('p', 'Deletion · no replacement', 'diff-label'));
  else diffText(diff, '+ Replacement', replacement, 'added-text');
  container.append(diff);
}

function activityList({shared, room, getView, position, identity, refresh, navigate, unread}) {
  const modal = room.modal(activity);
  const close = activity.querySelector('button');
  const note = $('#activity-note');
  const filter = $('#activity-unread');
  const counts = $('#summary-counts');
  const destinations = activity.querySelectorAll('[data-command]');
  let mode, loadedFor;
  // A display preference is not an authenticated identity. Send it only for
  // an explicit open-session inbox or notifications query, never on HTTPS.
  const personal = () => mode === 'inbox' || mode === 'notifications';
  const requestedHandle = () => !shared && personal() && validHandle(identity()) ? identity() : '';
  function dismiss() {
    modal.close();
    mode = null;
    filter.checked = false;
    items.replaceChildren();
    counts.textContent = note.textContent = '';
  }
  close.onclick = dismiss;
  activity.oncancel = event => {
    event.preventDefault();
    dismiss();
  };
  function group(thread, index) {
    const section = element('section');
    section.dataset.group = thread.id;
    const number = `#${index + 1}`;
    const details = reviewDetails('Thread details', identifier('Thread', thread.id));
    const description = recordLabel(thread, null, null, getView().revision, position);
    const where = thread.answer_selection ? '' : ` · ${threadPlacement(thread.location, position)}`;
    section.append(element('p', `Thread ${number} · ${thread.status} · ${description}${where}`, 'review-label'), details);
    if (thread.target) {
      section.append(element('p', targetLabel(thread.target, true), 'target-label'));
      details.append(element('p', targetLabel(thread.target)));
    }
    items.append(section);
    let messages, suggestions;
    return (reason, label, detail, message, suggestion, activityItem) => {
      const item = element('button', `${number} · ${label}`);
      item.dataset.reason = reason;
      item.dataset.target = message || suggestion || '';
      if (message || suggestion) {
        if (message) messages ??= new Map(thread.messages.map(m => [m.id, m]));
        if (suggestion) suggestions ??= new Map(thread.suggestions.map(s => [s.id, s]));
        const entry = messages?.get(message);
        const description = recordLabel(thread, entry, suggestions?.get(suggestion), getView().revision, position, activityItem);
        item.append(element('span', description));
        if (entry?.address?.start !== undefined) detail += ` · ${reportedRangeDetails(entry.address)}`;
        const evidence = reportsFor(thread, message || suggestion);
        if (evidence?.length) item.append(element('span', evidenceSummary(thread, evidence)));
      } else if (detail) item.append(element('span', detail));
      item.onclick = () => {
        dismiss();
        navigate(thread.id, message, suggestion);
      };
      section.append(item);
      if (message || suggestion) section.append(reviewDetails('Record details', element('p', detail)));
    };
  }
  // A single message can appear for several reasons (e.g. mention and
  // request). Thread details have no preceding record button.
  function activityKey(control) {
    const row = control.matches('summary') ? control.parentElement.previousElementSibling : control;
    return JSON.stringify([row.parentElement.dataset.group, row.dataset.reason, row.dataset.target, control.tagName]);
  }
  function summaryCounts(view) {
    const totals = {outstanding: 0, completions: 0, approvals: 0, stale: 0, pending: 0};
    const keys = Object.keys(totals);
    for (const summary of view.summary) {
      for (const key of keys) totals[key] += summary[key].length;
    }
    counts.textContent = `Outstanding: ${totals.outstanding} · Completions: ${totals.completions} · Approvals: ${totals.approvals} · Stale reviews: ${totals.stale} · Pending proposals: ${totals.pending}`;
    return keys;
  }

  // Inbox membership and requests are independent. A request alone never
  // increments the assignment/mention count or marks the discussion read.
  function forMe(view, name, notifications) {
    const inbox = new Set(view.inbox);
    let requests = 0;
    for (const [index, thread] of view.threads.entries()) {
      const notices = notifications.get(thread.id);
      let row;
      if (inbox.has(thread.id)) {
        const assigned = thread.assignee === name;
        const mentioned = notices?.some(n => n.reason === 'mention');
        row = group(thread, index);
        row('inbox', assigned && mentioned ? 'Assigned and mentioned' : assigned ? 'Assigned' : 'Mentioned');
      }
      if (!notices) continue;
      for (const n of notices) {
        if (n.reason !== 'request' || reviewMessages(thread).responses.has(n.message_id)) continue;
        row ??= group(thread, index);
        row('request', 'Review request', `Message ${n.message_id}`, n.message_id, null, n);
        requests++;
      }
    }
    note.textContent = `${name} · ${inbox.size} open discussion${inbox.size === 1 ? '' : 's'} assigned to you or mentioning you. ` +
      `${requests} unanswered review request${requests === 1 ? '' : 's'}.` +
      (!inbox.size && !requests ? ' Check Updates for other activity.' : '');
  }

  function updates(view, name, routingHint, notifications) {
    const reasons = {assignment: 'Assignment', mention: 'Mention', request: 'Request', response: 'Response', reply: 'Reply'};
    let fresh = 0;
    for (const [index, thread] of view.threads.entries()) {
      const notices = notifications.get(thread.id);
      const isUnread = unread(thread);
      if (!isUnread && (filter.checked || !notices)) continue;
      const row = group(thread, index);
      if (isUnread) {
        row('unread', 'Unread discussion');
        fresh++;
      }
      if (!notices) continue;
      for (const n of notices) {
        const outcome = n.outcome ? ` · ${outcomes[n.outcome]}` : '';
        row(n.reason, `${reasons[n.reason]}${outcome}`, n.message_id && `Message ${n.message_id}`, n.message_id, null, n);
      }
    }
    const routing = routingHint || `${name} · ${notifications.size ? 'Notifications include resolved discussions.' : 'No notifications.'}`;
    note.textContent = `${routing} ${fresh} unread discussion${fresh === 1 ? '' : 's'}.`;
    if (!fresh && filter.checked && notifications.size) note.textContent += ' Clear Unread only to see all notifications.';
    else if (!fresh && !notifications.size && !routingHint) note.textContent += ' Close to return to the document.';
  }

  function list() {
    const view = getView();
    const focused = document.activeElement;
    const old = items.contains(focused) && activityKey(focused);
    const expanded = new Set(Array.from(items.querySelectorAll('details[open] > summary'), activityKey));
    items.replaceChildren();
    const name = identity();
    if (personal()) {
      const handleHint = validHandle(name) ? '' :
        shared ? 'Your account name is not a routing handle.' : 'Set Author to a reviewer handle without @ or spaces.';
      const loading = !shared && !handleHint && name !== loadedFor;
      const routingHint = loading ? `Loading for ${name}…` : handleHint;
      const notifications = new Map();
      // Unread comes from the displayed discussion, even if the snapshot's
      // notifications are missing or belong to a different handle.
      if (!routingHint) {
        for (const section of view.notifications) notifications.set(section.thread_id, section.items);
      }
      if (mode === 'notifications') updates(view, name, routingHint, notifications);
      else if (routingHint) note.textContent = routingHint;
      else forMe(view, name, notifications);
      // A snapshot requested between dialogs can arrive after we reopened
      // with cached activity. Fetch for the handle the dialog now needs.
      if (loading) refresh();
    } else {
      const positions = new Map();
      for (const [index, thread] of view.threads.entries()) positions.set(thread.id, index);
      const keys = summaryCounts(view);
      if (mode === 'summary') {
        for (const summary of view.summary) {
          const index = positions.get(summary.thread_id);
          const row = group(view.threads[index], index);
          for (const key of keys) {
            for (const entry of summary[key]) {
              if (key === 'pending') {
                row(key, `Pending proposal${entry.stale ? ' · Stale' : ''} · ${reviewAuthor(entry)}`,
                  `${entry.suggestion_id} · revision ${entry.revision}`, null, entry.suggestion_id);
              } else {
                const status = entry.outcome ? `${outcomes[entry.outcome]} · ${entry.agent ? 'Agent ' : ''}${entry.responder}` : 'Outstanding';
                const response = entry.response_id ? ` · response ${entry.response_id}` : '';
                row(key, `${key === 'stale' ? 'Stale · ' : ''}${status} · ${entry.author} → ${entry.to}`,
                  `Request ${entry.request_id}${response} · revision ${entry.revision}`, entry.response_id || entry.request_id, null, entry);
              }
            }
          }
        }
        note.textContent = view.summary.length ? 'Review requests, responses, and pending proposals.' :
          'No reviews or pending proposals. Choose Remaining work to check other discussions.';
      } else {
        // The same remaining work the CLI and MCP report, in review order.
        // Following an item never resolves, decides or assigns anything.
        const work = view.work === undefined ? legacyWork(view) : view.work.filter(g => positions.has(g.thread_id));
        for (const g of work) {
          const index = positions.get(g.thread_id);
          const thread = view.threads[index];
          const row = group(thread, index);
          items.lastElementChild.append(element('p', `${g.kinds.map(kind => kinds[kind]).join(' · ') || 'Decided context'} · placement ${g.placement}`, 'review-target'));
          for (const item of g.items) workItem(row, item, thread);
          for (const d of g.decided) {
            const result = d.result === 'applied' ? 'accepted, applied' :
              d.result === 'unknown' ? 'accepted, result unknown' : 'rejected';
            const revision = d.applied_revision ? ` · Applied at revision ${d.applied_revision}` : '';
            row('decided', `Decided · ${result}`, `Proposal ${d.suggestion_id} · Proposed by ${reviewAuthor(d)}${revision}`, null, d.suggestion_id);
          }
        }
        note.textContent = work.length ? `${work.length} thread${work.length === 1 ? '' : 's'} with remaining work. Choose an item to visit its discussion.` :
          'No remaining work. Check Summary or close to return to the document.';
      }
    }
    if (old || expanded.size) {
      let next = close;
      for (const control of items.querySelectorAll('button, summary')) {
        const key = activityKey(control);
        if (expanded.has(key)) control.parentElement.open = true;
        if (key === old) next = control;
      }
      if (old) next.focus();
    }
  }
  function workItem(row, item, thread) {
    const role = item.kind === 'pending_decision' ? 'Proposed by ' : '';
    const by = item.author ? ` · ${role}${reviewAuthor(item)}` : '';
    const link = item.suggestion_id ? ` · proposal ${item.suggestion_id}` : '';
    switch (item.kind) {
    case 'needs_response':
      return row(item.kind, `${kinds[item.kind]}${item.request_id ? ` · request to ${item.to}` : ''}${by}`,
        item.message_id ? `Message ${item.message_id}${evidenceDetail(thread, item.message_id)}` : 'Thread without a message', item.message_id);
    case 'awaiting_verification':
      return row(item.kind, `${kinds[item.kind]} · reported addressed${by}`,
        `Feedback ${item.message_id} · evidence ${item.address_id}${link}`, item.address_id);
    case 'placement_check':
      return row(item.kind, `${kinds[item.kind]} · ${item.reason}${item.detail ? ` · ${item.detail}` : ''}`,
        item.suggestion_id ? `Proposal ${item.suggestion_id}` :
          item.request_id ? `Request ${item.request_id}${evidenceDetail(thread, item.request_id)}` : 'Original quote or target',
        item.suggestion_id ? null : item.request_id, item.suggestion_id);
    default:
      return row(item.kind, `${kinds[item.kind]}${item.stale ? ' · Stale' : ''}${by}`,
        `Proposal ${item.suggestion_id} · revision ${item.revision}${evidenceDetail(thread, item.suggestion_id)}`, null, item.suggestion_id);
    }
  }
  function show(destination) {
    if (!getView()) return;
    mode = destination;
    for (const button of destinations) {
      button.setAttribute('aria-pressed', String(button.id === mode || (button.id === 'work' && mode === 'summary')));
    }
    $('#activity-summary').hidden = personal();
    $('#activity-filter').hidden = mode !== 'notifications';
    if (personal()) counts.textContent = '';
    list();
    if (!activity.open) modal.show();
    activity.scrollTop = 0;
  }
  $('#review-activity').onclick = event => {
    event.currentTarget.focus();
    show('work');
  };
  for (const button of destinations) {
    button.onclick = () => show(button.id === 'summary' && mode === 'summary' ? 'work' : button.id);
  }
  filter.onchange = list;
  activity.onkeydown = event => {
    if (event.key !== 'ArrowDown' && event.key !== 'ArrowUp') return;
    event.preventDefault();
    const buttons = [close, ...items.querySelectorAll('button')];
    const index = Math.max(0, buttons.indexOf(event.target));
    const next = index + (event.key === 'ArrowDown' ? 1 : -1);
    buttons[(next + buttons.length) % buttons.length].focus();
  };
  return {
    requestedHandle,
    visitsChanged() {
      if (mode === 'notifications') list();
    },
    update(handle) {
      loadedFor = handle;
      if (mode) list();
    },
    clear() {
      dismiss();
      loadedFor = null;
    }
  };
}

export function createCollaboration({shared, room, button, getView, getSource, position, canEdit, canComment, ready, save, refresh, navigate, showPassage, showRange, showExactSource, notify, unread}) {
  const identity = () => shared ? getView().actor.name : author.value;
  const lists = activityList({shared, room, getView, position, identity, refresh, navigate, unread});
  const modal = room.modal(dialog);
  let intent, decidedOn, origin, exactRange;

  // The stream may show the decision before its receipt, or refresh only
  // unrelated discussions. Lock decisions while the submitted proposal is
  // still pending in the displayed snapshot, not until just any refresh.
  function syncDecisions() {
    if (!decidedOn) return;
    const thread = getView().threads.find(t => t.id === decidedOn.thread);
    if (!thread?.suggestions?.some(s => s.id === decidedOn.id && s.status === 'pending')) {
      decidedOn = null;
      return;
    }
    for (const item of document.querySelectorAll('.suggestion-actions button[aria-haspopup]')) item.disabled = true;
  }

  // Keep the origin by ID across card redraws. Search can replace the
  // exact source destination without changing the feedback return.
  function setOrigin(from, range) {
    origin = from;
    back.hidden = !from;
    setExactSource(range);
  }
  function setExactSource(range) {
    exactRange = range;
    exactSource.hidden = !range;
  }
  function clearExactSource(destination) {
    if (!exactRange || (destination?.revision === exactRange.revision &&
        destination.start === exactRange.start &&
        destination.start + encoder.encode(destination.quote).length === exactRange.end)) return false;
    setExactSource();
    return true;
  }
  back.onclick = () => {
    if (origin) navigate(origin.thread, origin.message, origin.suggestion);
  };
  exactSource.onclick = () => {
    if (exactRange) showExactSource(exactRange);
  };
  function close() {
    modal.close();
    intent = null;
    form.reset();
    reviewer.readOnly = contribution.readOnly = deletion.disabled = false;
    context.replaceChildren();
    error.textContent = '';
  }
  cancel.onclick = close;
  dialog.oncancel = event => {
    event.preventDefault();
    if (!cancel.disabled) close();
  };
  deletion.onchange = () => { contribution.disabled = deletion.checked; };

  function open(thread, op, record) {
    const {instance, revision, document_id} = getView();
    if (!ready(instance)) return notify('Wait for the review to be live and finish saving first.');
    const decision = op === 'accept' || op === 'reject';
    if (decision && decidedOn) return notify('Wait for the refreshed review before the next decision.');
    const fields = {suggest: 'Replacement', request: 'Question', complete: 'Evidence', approve: 'Evidence'};
    if (fields[op] && !identity().trim()) {
      notify('Enter an author name.');
      return room.focusReviewer();
    }
    const action = {op, id: record?.id ?? thread.id, guard: thread.controls[0].guard, instance, revision, expected_document_id: document_id};
    if (!shared && fields[op]) action.author = identity();
    // No snapshot updates this captured action, even after an undo or a failed POST.
    intent = {thread: thread.id, action};
    $('#collaboration-title').textContent = decision ? `${names[op]} proposal?` : names[op];
    $('#collaboration-note').textContent = notes[op];
    const details = reviewDetails('Thread details', identifier('Thread', thread.id));
    context.append(details);
    if (decision) proposal(context, record, staleReason(thread, record.anchor, revision), revision, position);
    else if (op === 'assign' || op === 'unassign') {
      intent.answerState = answerState(thread);
      if (thread.assignee) context.append(element('p', `Assigned to ${thread.assignee}`));
      const heading = element('p', '', 'review-label');
      const evidence = [];
      const description = appendThreadTarget(heading, thread, position, revision, evidence, op);
      details.append(element('pre', evidence.join('\n'), 'review-quote'));
      context.append(heading, element('pre', description, 'review-quote'));
    } else {
      if (record) {
        details.append(identifier('Request', record.id));
        const question = reviewMessages(thread).requests.get(record.id);
        context.append(element('p', questionHeading(question), 'review-label'),
          element('pre', record.body, 'review-quote'));
      }
      const selection = record?.request ?? {start: thread.location.start, quote: thread.anchor.quote, revision};
      details.append(target(selection));
      context.append(element('p', position(selection.start), 'review-label'), element('pre', selection.quote, 'review-quote'));
    }
    reviewer.required = op === 'assign' || op === 'request';
    $('#routing').hidden = !reviewer.required;
    $('#content-label').textContent = fields[op] || '';
    $('#content-label').hidden = contribution.hidden = !fields[op];
    contribution.required = !!fields[op];
    contribution.disabled = false;
    $('#deletion').hidden = op !== 'suggest';
    submit.textContent = decision ? `Confirm ${op}` : names[op];
    submit.disabled = cancel.disabled = false;
    modal.show();
    if (reviewer.required) reviewer.focus();
    else if (fields[op]) contribution.focus();
    else dialog.scrollTop = 0;
  }

  function invalidate(reason) {
    if (intent) intent.invalid = true;
    context.replaceChildren();
    error.textContent = reason;
    if (document.activeElement === submit) cancel.focus();
    submit.disabled = true;
  }
  form.onsubmit = async event => {
    event.preventDefault();
    if (!intent || submit.disabled) return;
    if (!ready(intent.action.instance)) {
      error.textContent = 'Wait for the review to reconnect before saving.';
      return;
    }
    const current = intent;
    const action = {...current.action};
    if (reviewer.required) {
      if (!validHandle(reviewer.value)) {
        error.textContent = 'Start the handle with a letter, number or underscore. Use only A–Z, a–z, 0–9, underscores, periods and hyphens.';
        return reviewer.focus();
      }
      action.assignee = reviewer.value;
    }
    if (action.op === 'suggest') action.replacement = deletion.checked ? '' : contribution.value;
    else if (!contribution.hidden) {
      if (!contribution.value.trim()) {
        error.textContent = 'Enter a nonblank message.';
        return contribution.focus();
      }
      action.body = contribution.value;
    }
    reviewer.readOnly = contribution.readOnly = deletion.disabled = submit.disabled = cancel.disabled = true;
    const saved = await save(action);
    if (current !== intent) return;
    reviewer.readOnly = contribution.readOnly = deletion.disabled = cancel.disabled = false;
    if (saved && (action.op === 'accept' || action.op === 'reject')) {
      decidedOn = {thread: current.thread, id: action.id};
      syncDecisions();
    }
    if (saved) return close();
    invalidate(`${$('#notice span').textContent} Copy any draft before cancelling.`);
    cancel.focus();
  };

  function control(container, thread, op, record) {
    const item = button(container, names[op], () => {
      if (!item.isConnected) return;
      item.focus({preventScroll: true});
      open(thread, op, record);
    });
    item.setAttribute('aria-haspopup', 'dialog');
  }

  function addProposal(container, thread, suggestion, mapped) {
    const view = getView();
    const stale = staleReason(thread, suggestion.anchor, view.revision);
    const row = element('section', '', 'suggestion');
    row.id = `suggestion-${suggestion.id}`;
    row.dataset.suggestionId = suggestion.id;
    row.tabIndex = -1;
    row.setAttribute('aria-label', `Proposal by ${reviewAuthor(suggestion)} · ${suggestion.status} · ${proposedChange(suggestion)}`);
    proposal(row, suggestion, stale, view.revision, position);
    const actions = element('div', '', 'suggestion-actions');
    const from = {thread: thread.id, suggestion: suggestion.id};
    if (!stale && mapped) button(actions, 'Show passage', () => showPassage(thread.id, from));
    if (suggestion.status === 'accepted' && suggestion.applied_revision) {
      if (suggestion.applied_revision !== view.revision) {
        row.append(element('p', 'The source changed after this acceptance, so the applied text is not shown. It may no longer be current.', 'handoff'));
      } else {
        const source = getSource();
        const start = suggestion.anchor.start;
        const replacement = encoder.encode(suggestion.replacement);
        const end = start + replacement.length;
        // Even an empty replacement needs a valid UTF-8 insertion point.
        if (end > source.length || (source[start] & 0xc0) === 0x80 ||
            !replacement.every((byte, i) => source[start + i] === byte)) {
          row.append(element('p', 'The recorded replacement does not match the current source at this position, so it is not shown.', 'handoff'));
        } else {
          if (start === end) row.append(element('p', 'Applied as a deletion in the current revision.', 'handoff'));
          button(actions, 'Show applied change', () => showRange({start, end, revision: suggestion.applied_revision}, from));
        }
      }
    }
    addressedBy(row, actions, thread, suggestion.id, from);
    if (suggestion.status === 'pending') {
      const sourceWrite = shared && canEdit() && view.actor.source_write === true;
      if (sourceWrite && !stale) control(actions, thread, 'accept', suggestion);
      if (canEdit()) control(actions, thread, 'reject', suggestion);
      if (!sourceWrite) {
        const target = document.documentElement.hasAttribute('data-workspace') ?
          'the matching review with doct workspace ROOT tui' : 'the original file with doct tui PATH';
        row.append(element('p', `Ask a local editor to open ${target}, find the suggestion ID from Proposal details in Summary and check the revision and diff before deciding.`, 'handoff'));
      }
      if (stale) row.append(element('p', 'This proposal cannot be accepted. An editor can reject it so a reviewer can propose again on the current passage.', 'handoff'));
    }
    row.append(actions);
    container.append(row);
  }

  // Reports name an earlier message and optionally a proposal or range.
  // Each side links to the other by ID; nothing is inferred from text.
  function addressedBy(row, actions, thread, id, from) {
    const evidence = reportsFor(thread, id);
    if (!evidence?.length) return;
    evidence.forEach((address, i) => {
      const label = evidence.length === 1 ? 'Go to evidence' : `Go to evidence ${i + 1} · ${addressState(thread, address)}`;
      button(actions, label, () => navigate(thread.id, address, null, from));
    });
    row.append(element('p', evidenceSummary(thread, evidence), 'review-label'));
  }

  function evidence(card, thread) {
    const view = getView();
    const rows = card.querySelectorAll('.message');
    for (const [index, message] of thread.messages.entries()) {
      const row = rows[index];
      if (!row || message.deleted) continue;
      let tools = row.querySelector('.message-actions');
      if (!tools) {
        tools = element('div', '', 'message-actions');
        row.append(tools);
      }
      const from = {thread: thread.id, message: message.id};
      const report = message.address;
      if (report) {
        const state = addressState(thread, message.id);
        row.setAttribute('aria-label', `Reported addressed · ${state}`);
        const info = element('div', '', 'review-record evidence');
        const details = reviewDetails('Report details', identifier('Feedback', report.message_id));
        details.dataset.evidenceKey = `report:${message.id}`;
        info.append(element('p', `Reported addressed · ${state}`, 'review-label'));
        if (report.suggestion_id) details.append(identifier('Linked proposal', report.suggestion_id));
        if (report.start !== undefined) {
          info.append(element('p', reportedRange(report, view.revision, position), 'review-label'));
          details.append(element('p', reportedRangeDetails(report), 'review-target'));
        }
        info.append(details);
        const oldRange = report.start !== undefined && report.revision !== view.revision;
        if (state === 'unavailable') {
          info.append(element('p', 'Unavailable · the feedback was withdrawn.', 'stale'));
        } else if (state === 'stale' && !oldRange) {
          info.append(element('p', 'Stale · the feedback changed since this report.', 'stale'));
        }
        info.append(element('p', 'Reported by its author, not verified as applied. It does not resolve the discussion.', 'handoff'));
        row.querySelector('.message-body')?.before(info);
        if (state !== 'unavailable') button(tools, 'Go to feedback', () => navigate(thread.id, report.message_id, null, from));
        if (report.suggestion_id) button(tools, 'Go to linked proposal', () => navigate(thread.id, null, report.suggestion_id, from));
        if (oldRange) {
          info.append(element('p', 'The reported range is not on the current revision, so it is not shown.', 'handoff'));
        } else if (report.start !== undefined) {
          button(tools, 'Show reported range', () => showRange(report, from));
        }
      }
      addressedBy(row, tools, thread, message.id, from);
    }
  }

  function discussion(card, thread, mapped) {
    const actions = card.querySelector('.review-actions');
    const open = !thread.target && thread.status === 'open' && thread.location.state === 'attached';
    if (canEdit()) {
      control(actions, thread, 'assign');
      if (thread.assignee) control(actions, thread, 'unassign');
      if (open) control(actions, thread, 'request');
    }
    if (open && canComment()) control(actions, thread, 'suggest');
    if (thread.suggestions?.length) {
      const suggestions = card.querySelector('.suggestions');
      const details = reviewDetails('Thread details', identifier('Thread', thread.id));
      details.dataset.evidenceKey = 'thread';
      suggestions.append(details);
      for (const suggestion of thread.suggestions) addProposal(suggestions, thread, suggestion, mapped);
    }
    evidence(card, thread);
    if (!thread.messages.some(m => m.request || m.response)) return;
    const {requests, responses} = reviewMessages(thread);
    const {revision} = getView();
    const rows = card.querySelectorAll('.message');
    for (const [index, message] of thread.messages.entries()) {
      if (message.deleted || (!message.request && !message.response)) continue;
      const row = rows[index];
      const question = requests.get(message.response?.request_id ?? message.id);
      const label = message.request ? `Review request to ${message.request.to}` : outcomes[message.response.outcome];
      row.setAttribute('aria-label', message.response ? responseLabel(message) : label);
      const info = element('div', '', 'review-record');
      info.append(element('p', label, 'review-label'));
      row.querySelector('.message-body').before(info);
      if (!question) {
        info.append(element('p', 'Request unavailable', 'stale'));
        continue;
      }
      const {id, request} = question.message;
      const answer = responses.get(id);
      const stale = staleReason(thread, request, revision);
      const details = reviewDetails('Request details', identifier('Request', id), target(request));
      details.dataset.evidenceKey = `${message.request ? 'request' : 'response'}:${message.id}`;
      if (message.request) info.append(element('p', `Question ${question.number}`));
      if (answer) {
        details.append(identifier(outcomes[answer.response.outcome], answer.id));
        info.append(element('p', message.request ? responseLabel(answer) : questionLabel(question)));
      } else info.append(element('p', 'Outstanding'));
      if (stale) info.append(element('p', stale, 'stale'));
      info.append(element('p', reviewedAt(request, revision, position), 'review-label'),
        element('pre', request.quote, 'review-quote'), details);
      const tools = row.querySelector('.message-actions');
      if (answer) {
        const from = {thread: thread.id, message: message.id};
        button(tools, message.request ? 'View response' : 'View request', () => navigate(thread.id, message.request ? answer.id : id, null, from));
      } else if (canComment() && open && !stale && (!shared || identity() === request.to)) {
        const choices = element('div', '', 'response-actions');
        choices.dataset.recipient = request.to;
        choices.hidden = identity() !== request.to;
        control(choices, thread, 'complete', question.message);
        control(choices, thread, 'approve', question.message);
        tools.append(choices);
      }
    }
  }

  return {
    discussion, setOrigin, setExactSource, clearExactSource, requestedHandle: lists.requestedHandle, visitsChanged: lists.visitsChanged,
    unsent() {
      return dialog.open ? [contribution.value, reviewer.value].filter(Boolean) : [];
    },
    connected(live) {
      // Reconnecting cannot revive a stale intent or a submitted decision.
      if (!intent || intent.invalid || cancel.disabled) return;
      submit.disabled = !live;
      error.textContent = live ? '' : 'Wait for the review to reconnect before saving.';
    },
    authorChanged() {
      for (const choices of document.querySelectorAll('.response-actions')) choices.hidden = identity() !== choices.dataset.recipient;
    },
    update(handle) {
      syncDecisions();
      lists.update(handle);
      if (origin) {
        const thread = getView().threads.find(t => t.id === origin.thread);
        const visible = origin.message ? thread?.messages.some(m => m.id === origin.message && !m.deleted) :
          thread?.suggestions?.some(s => s.id === origin.suggestion);
        if (!visible) setOrigin();
      }
      if (!intent) return;
      const {action} = intent;
      const view = getView();
      const thread = view.threads.find(t => t.id === intent.thread);
      if (action.revision !== view.revision || action.guard !== thread?.controls[0].guard ||
          (intent.answerState && intent.answerState !== answerState(thread))) {
        invalidate('The source or discussion changed. Copy any draft, cancel and review the latest version before trying again.');
      }
    },
    clear() {
      lists.clear();
      setOrigin();
      decidedOn = null;
      close();
    },
    detach(reason) {
      lists.clear();
      setOrigin();
      decidedOn = null;
      if (!dialog.open || (!reviewer.value && !contribution.value)) return close();
      // Detach even an in-flight action. A late response must not close this
      // draft or revive it if the same review and thread IDs reappear.
      intent = null;
      cancel.disabled = contribution.disabled = false;
      if (document.activeElement === deletion) contribution.focus();
      reviewer.readOnly = contribution.readOnly = deletion.disabled = true;
      invalidate(`${reason} Copy your draft before cancelling and reviewing the latest version.`);
    }
  };
}
