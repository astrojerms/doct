const $ = selector => document.querySelector(selector);
const encoder = new TextEncoder();

// Match Go's strings.TrimSpace without changing the submitted bytes.
// JavaScript trim() misses NEXT LINE (U+0085) and removes U+FEFF.
export const nonblank = value => typeof value === 'string' && /\P{White_Space}/u.test(value);

export function hostStatus(host, cursor, finished, live) {
  if (!live) return 'No live connection. Host activity unavailable.';
  const last = finished ? cursor - 1 : cursor;
  const phase = host?.phase;
  if (!host || phase === 'disconnected') {
    const state = host ? 'Host disconnected' : 'Manual handoff';
    return `${state} · In the original chat task, say “Check my doct review”.`;
  }
  const at = host.cursor;
  const waiting = phase === 'waiting';
  if (!Number.isSafeInteger(at) || at < (waiting ? 0 : 1) || at > last ||
      (!waiting && phase !== 'reviewing' && phase !== 'responding')) return 'Host activity unavailable.';
  const current = waiting ? `Host waiting after #${at}` : `Host ${phase} #${at}`;
  if (at < last) return `${current} · Awaiting pickup: #${last}`;
  if (!waiting) return current;
  return finished ? `Host waiting after #${at}` : 'Host waiting for feedback';
}

// Count identities, not changed bodies, delivery cursors or host activity.
// Keep no copies of message text and never acknowledge a visit on notification.
export function replyAlerts({getView, navigate, synced, signal, refresh}) {
  const title = document.title;
  const jump = $('#jump-reply');
  const count = $('#reply-alert');
  const seen = new Set(), pending = new Map();
  let previous, name;

  function display() {
    const n = pending.size;
    const text = n ? `${n} new ${n === 1 ? 'reply' : 'replies'}` : '';
    if (text !== count.textContent) {
      count.textContent = text;
      document.title = n ? `(${n}) ${title}` : title;
      // A modal makes the page inert. Only its own live region is exposed.
      $('#preview-alert').textContent = n ? `${text}. Close the preview and choose Go to reply.` : '';
      $('#question-alert').textContent = n ? `${text}. Close questions and choose Go to reply. Reopen Questions to resume an answer.` : '';
    }
    jump.hidden = !n;
    jump.disabled = !n || !synced();
  }

  jump.onclick = async () => {
    const [id] = pending.keys();
    const reviewer = name;
    await refresh();
    if (signal.aborted || !synced() || reviewer !== name || !pending.has(id)) return;
    const thread = pending.get(id);
    pending.delete(id);
    display();
    navigate(thread, id);
  };
  signal.addEventListener('abort', () => {
    jump.onclick = null;
    pending.clear();
    seen.clear();
    display();
  }, {once: true});

  return reviewer => {
    if (signal.aborted) return;
    const view = getView();
    if (previous !== view || name !== reviewer) {
      const initial = !previous || name !== reviewer;
      previous = view;
      name = reviewer;
      if (initial) {
        seen.clear();
        pending.clear();
      }
      const missing = new Set(pending.keys());
      for (const thread of view.threads) {
        const participated = !initial && (thread.author === name ||
          thread.messages.some(m => !m.deleted && m.author === name) ||
          thread.suggestions?.some(s => s.author === name));
        for (const [index, message] of thread.messages.entries()) {
          const {id, deleted, author} = message;
          const opener = index === 0 && author === thread.author && message.created_at === thread.created_at;
          if (participated && !deleted && author !== name && !opener && !message.request && !message.response) {
            if (!seen.has(id)) pending.set(id, thread.id);
            missing.delete(id);
          }
          seen.add(id);
        }
      }
      for (const id of missing) pending.delete(id);
    }
    display();
  };
}

// Only the pinned key may receive the private request. A successful probe
// cannot guarantee which listener will accept the next connection.
export async function seal(submissionKey, bytes) {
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

async function responseText(response) {
  const reader = response.body.getReader();
  const decoder = new TextDecoder('utf-8', {fatal: true});
  let text = '', bytes = 0;
  for (;;) {
    const {done, value} = await reader.read();
    if (done) return text + decoder.decode();
    bytes += value.length;
    if (bytes > 65536) {
      await reader.cancel();
      return '';
    }
    text += decoder.decode(value, {stream: true});
  }
}

// A receipt is flat except for arrays of IDs. Count string tokens as well
// as keys: JSON.parse alone silently keeps the last duplicate member.
export async function checkedResult(response, intent, after) {
  const status = response.status;
  if (!response.body || !/^application\/json(?:;|$)/i.test(response.headers.get('Content-Type'))) return;
  const text = await responseText(response);
  const result = JSON.parse(text);
  const strings = /"(?:[^"\\]|\\.)*"/g;
  if (!response.ok) {
    if ([400, 403, 409, 500, 503].includes(status) && result?.code === 'submission_rejected' &&
        nonblank(result.error) && Object.keys(result).length === 2 &&
        text.match(strings)?.length === 4) return {rejected: true};
    return;
  }
  const replies = intent.replies?.length ?? 0;
  const fields = replies ? 9 : 8;
  if (status !== 200 || result?.review_id !== intent.review_id || result.document_id !== intent.document_id ||
      result.instance !== intent.instance || result.revision !== intent.revision ||
      result.submission_id !== intent.submission_id || result.finish !== !!intent.finish ||
      !Number.isSafeInteger(result.cursor) || result.cursor <= after || result.cursor > 32768 ||
      Object.keys(result).length !== fields || !Array.isArray(result.thread_ids) ||
      result.thread_ids.length !== (intent.comments?.length ?? 0) ||
      (replies ? !Array.isArray(result.reply_ids) || result.reply_ids.length !== replies : 'reply_ids' in result)) return;
  const used = new Set([intent.document_id, intent.review_id]);
  for (const reply of intent.replies || []) used.add(reply.thread_id);
  for (const ids of [result.thread_ids, result.reply_ids || []]) {
    for (const id of ids) {
      if (!nonblank(id) || /\p{Cs}/u.test(id) || encoder.encode(id).length > 256 || used.has(id)) return;
      used.add(id);
    }
  }
  // Reject noninteger syntax even if parsing rounded it to an integer.
  if (text.match(strings)?.length === fields + 5 + result.thread_ids.length + replies &&
      !/\d[.eE]/.test(text.replace(strings, ''))) return result;
}
