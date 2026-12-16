const $ = selector => document.querySelector(selector);
const author = $('#author');
const trigger = $('#presence');
const dialog = $('#presence-dialog');
const name = $('#presence-name');
const joinAction = $('#presence-join');
const leaveAction = $('#presence-leave');
const status = $('#presence-status');
const current = $('#presence-current');
const list = current.querySelector('ul');
const encoder = new TextEncoder();
const interval = 5000, lifetime = 60000;
const left = 'Left in this tab. Your entry may take up to a minute to disappear.';
const stale = 'Left. Participation expired or the review changed. Check the review before joining again.';

function validName(value) {
  return typeof value === 'string' && value.length > 0 && value.length <= 256 &&
    !/^\p{White_Space}|\p{White_Space}$|[\p{Cc}\p{Cs}\p{Bidi_Control}\u2028\u2029]/u.test(value) &&
    encoder.encode(value).length <= 256;
}

// A new listener may now own the address. Bound the body before parsing it,
// and never display names or renew a lease from a mismatched response.
async function readList(response, entry) {
  if (!response.body || !/^application\/json(?:;|$)/i.test(response.headers.get('Content-Type')) ||
      response.headers.get('Cache-Control')?.toLowerCase() !== 'no-store') return;
  const reader = response.body.getReader();
  const decoder = new TextDecoder('utf-8', {fatal: true});
  let text = '', bytes = 0;
  for (;;) {
    const {done, value} = await reader.read();
    if (done) break;
    bytes += value.length;
    if (bytes > 256 * 1024) {
      await reader.cancel();
      return;
    }
    text += decoder.decode(value, {stream: true});
  }
  text += decoder.decode();
  const result = JSON.parse(text);
  if (result?.instance !== entry.scope.instance || result.document_id !== entry.scope.document_id ||
      Object.keys(result).length !== 4 || typeof result.lease !== 'string' || !/^[a-f0-9]{64}$/.test(result.lease) ||
      (entry.lease && entry.lease !== result.lease) || !Array.isArray(result.participants) || result.participants.length > 128) return;
  const accounts = entry.scope.actor && new Set();
  let self = false;
  for (const person of result.participants) {
    if (!validName(person?.name) || typeof person.self !== 'boolean' || Object.keys(person).length !== 2 ||
        person.name.includes(result.lease) || accounts?.has(person.name)) return;
    accounts?.add(person.name);
    if (person.self) {
      if (self || person.name !== entry.name) return;
      self = true;
    }
  }
  // JSON.parse silently keeps the last duplicate key. The checked shape
  // above has four keys and three strings, plus two keys and a name per row.
  const strings = /"(?:[^"\\]|\\.)*"/g;
  let count = 0;
  while (strings.test(text)) count++;
  if (self && count === 7 + result.participants.length * 3) return result;
}

function showList(people) {
  current.hidden = !people;
  list.replaceChildren();
  if (!people) return;
  for (const person of people) {
    const item = document.createElement('li');
    const label = document.createElement('bdi');
    label.textContent = person.name;
    item.append(label);
    if (person.self) {
      const badge = document.createElement('span');
      badge.textContent = 'You';
      item.append(' ', badge);
    }
    list.append(item);
  }
}

export function createPresence({shared, room, request, expired}) {
  const modal = room.modal(dialog);
  let scope, active;
  $('#presence-mode').textContent = shared ? 'Your signed-in name appears once, even if you join from several places.' :
    'Names are unverified. Each joined tab or terminal has its own entry, even with the same name.';

  function update(text, state = '') {
    if (status.textContent === text) return;
    status.textContent = text;
    trigger.title = `Presence · ${text}`;
    trigger.dataset.state = state;
    // A pending Space or pointer release belongs to the original button.
    // Transfer keyboard focus, not the activation, when the choice changes.
    const previous = active ? joinAction : leaveAction;
    const next = active ? leaveAction : joinAction;
    if (next.hidden) {
      const focused = document.activeElement === previous;
      previous.hidden = true;
      next.hidden = false;
      if (focused) next.focus();
    }
  }

  function post({scope, lease, name}, signal, op) {
    const {path, instance, document_id, actor} = scope;
    const proof = lease ? {lease} : shared ? {expected_actor: actor} : {name};
    return request(path, signal, {op, instance, document_id, ...proof});
  }

  // Leave is local first. Never retry it, replay a join, or wait for a
  // departing tab's response before allowing the next explicit choice.
  async function leave(entry) {
    try {
      await post(entry, AbortSignal.timeout(interval), 'leave');
    } catch {
      // Unconfirmed entries expire without another renewal.
    }
  }

  function end(text, send = false) {
    const entry = active;
    active = null;
    if (entry) {
      clearTimeout(entry.timer);
      if (send && entry.lease) leave(entry);
      else if (send) entry.cancelled = true;
      showList();
    }
    update(text);
  }

  function unavailable() {
    if (!active) return;
    active.interrupted = true;
    active.people = null;
    showList();
    update('Unavailable. Retrying while your participation is current.', 'interrupted');
  }

  // One timer and at most one renewal per active entry. Bound our deadline
  // from the start of the last confirmed request, including across sleep.
  async function contact(entry) {
    const start = Date.now();
    if (start >= entry.until) return end(stale);
    const signal = AbortSignal.timeout(Math.min(interval, entry.until - start));
    entry.interrupted = false;
    let response, result;
    try {
      response = await post(entry, signal, entry.lease ? 'refresh' : 'join');
      if (response.status === 200) result = await readList(response, entry);
    } catch (error) {
      if (entry !== active) return;
      if (error instanceof RangeError) return end('Unavailable. This review is too large for a presence request.');
      // A network loss may interrupt the body as well as the request.
      if (signal.aborted || error instanceof TypeError) response = null;
      else if (!(error instanceof SyntaxError)) throw error;
    }
    if (entry !== active) {
      // A cancelled join can return after a switch or even a new join.
      if (entry.cancelled && result) leave({...entry, lease: result.lease});
      return;
    }
    if (shared && response?.status === 401) return expired();
    const now = Date.now();
    if (now >= entry.until || response?.status === 409) return end(stale);
    if (response?.status === 429) return end('Not joined. Presence is full. Try joining again later.');
    if (response && !result && ![408, 500, 502, 503, 504].includes(response.status)) {
      return end('Unavailable. Check your access to this review before joining again.');
    }
    if (result && entry.interrupted) {
      // Keep only the handle needed to refresh or leave a pending join.
      // A pre-interruption reply can't restore the list or extend our deadline.
      entry.lease ??= result.lease;
    } else if (result) {
      entry.lease = result.lease;
      entry.until = start + lifetime;
      const people = result.participants;
      const previous = entry.people;
      if (!previous || previous.length !== people.length ||
          people.some(({name, self}, i) => name !== previous[i].name || self !== previous[i].self)) {
        entry.people = people;
        if (dialog.open) showList(people);
      }
      update('Joined. Closing this panel keeps you present.', 'joined');
    } else if (entry.lease) unavailable();
    else return end('Unavailable. Could not confirm joining. An unconfirmed entry expires within a minute.');
    entry.timer = setTimeout(() => contact(entry), Math.min(interval, entry.until - now));
  }

  function checkExpiry() {
    if (active && Date.now() >= active.until) end(stale);
  }
  window.addEventListener('offline', unavailable);
  document.addEventListener('visibilitychange', checkExpiry);

  trigger.onclick = event => {
    if (!scope) return;
    checkExpiry();
    const proposed = shared ? scope.actor.name : author.value;
    joinAction.disabled = !validName(proposed);
    name.textContent = joinAction.disabled ? 'Unavailable' : proposed;
    if (joinAction.disabled) update(shared ? 'Not joined. This account name cannot be used for presence.' :
      'Not joined. Enter an Author of 1–256 UTF-8 bytes, without control characters or surrounding spaces.');
    if (active?.people) showList(active.people);
    if (event.isTrusted) trigger.focus();
    modal.show();
  };
  dialog.addEventListener('keydown', event => {
    if (event.repeat && (event.key === 'Enter' || event.key === ' ')) event.preventDefault();
  });
  joinAction.onclick = () => {
    active = {scope, name: name.textContent, until: Date.now() + lifetime};
    update('Joining…');
    contact(active);
  };
  leaveAction.onclick = () => end(left, true);
  function close() {
    modal.close();
    showList();
    name.textContent = '';
  }
  dialog.querySelector('header button').onclick = close;
  dialog.oncancel = event => {
    event.preventDefault();
    close();
  };

  function clear(send) {
    end('Not joined.', send);
    close();
    scope = null;
    trigger.hidden = true;
  }
  return {
    clear, unavailable,
    bind({instance, document_id, actor}, prefix = '') {
      if (scope && instance === scope.instance && document_id === scope.document_id) return;
      if (scope) clear(false);
      scope = {instance, document_id, actor, path: `${prefix}/api/presence`};
      trigger.hidden = false;
    },
    authorChanged() {
      if (!shared && active && author.value !== active.name) end(left, true);
      else if (!active) update('Not joined.');
    }
  };
}
