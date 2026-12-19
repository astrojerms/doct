import {nonblank} from './conversation.js';

// Question discovery belongs to the Markdown renderer. Independently check
// each supplied definition against its exact fence, including in saved work
// where the original inventory is no longer available.
const encoder = new TextEncoder();
const identifier = /^[a-z][a-z0-9-]{0,47}$/;
const decimal = /^(?:0|-?[1-9][0-9]*)$/;
const optionKinds = ['single', 'multiple', 'rank', 'checklist'];

function freeText(text, limit) {
  return typeof text === 'string' && text.length > 0 && text.length <= limit &&
    !/^[\p{White_Space}]|[\p{White_Space}]$|[\p{Cc}\p{Cs}\p{Bidi_Control}\u2028\u2029]/u.test(text) &&
    encoder.encode(text).length <= limit;
}

export function validAnswer(q, value, editing = false) {
  switch (q.kind) {
    case 'approve': return typeof value === 'boolean' || (editing && value === undefined);
    case 'parameter':
      if (q.type === 'integer') return editing ? typeof value === 'string' :
        Number.isInteger(value) && !Object.is(value, -0) && value >= q.min && value <= q.max;
      return editing ? typeof value === 'string' : freeText(value, 1024);
    case 'clarify': return editing ? typeof value === 'string' : freeText(value, 4096);
    case 'single': return (editing && value === undefined) || q.options.some(o => o.id === value);
    case 'rank': return Array.isArray(value) && value.length === q.options.length &&
      new Set(value).size === value.length && value.every(id => q.options.some(o => o.id === id));
    case 'multiple': case 'checklist': {
      if (!Array.isArray(value) || value.length > q.options.length ||
          (!editing && !value.length && q.kind === 'multiple')) return false;
      let i = 0;
      for (const option of q.options) if (value[i] === option.id) i++;
      return i === value.length;
    }
    default: return false;
  }
}

export function parseQuestion(quote) {
  if (typeof quote !== 'string' || quote.length > 8192 || encoder.encode(quote).length > 8192) return null;
  const lines = quote.split(/\r?\n/);
  const open = /^(`{3,}|~{3,})[ \t]*doct-question[ \t]*$/.exec(lines[0]);
  const close = /^ {0,3}(`{3,}|~{3,})[ \t]*$/.exec(lines.pop());
  if (!open || !close || close[1][0] !== open[1][0] || close[1].length < open[1].length || lines[1] !== 'version: 1') return null;
  let i = 2;
  function take(key) {
    const prefix = key + ': ';
    if (lines[i]?.startsWith(prefix)) return lines[i++].slice(prefix.length);
  }
  const q = {version: 1, id: take('id'), kind: take('kind'), prompt: take('prompt')};
  if (!q.id || !identifier.test(q.id) || !freeText(q.prompt, 1024)) return null;
  if (optionKinds.includes(q.kind)) {
    q.options = [];
    let line;
    while ((line = take('option')) !== undefined) {
      const at = line.indexOf(' '), id = line.slice(0, at), label = line.slice(at + 1);
      if (at < 1 || !identifier.test(id) || !freeText(label, 256) || q.options.length === 32 ||
          q.options.some(option => option.id === id)) return null;
      q.options.push({id, label});
    }
    if (q.options.length < (q.kind === 'checklist' ? 1 : 2)) return null;
  } else if (q.kind === 'parameter') {
    q.type = take('type');
    if (q.type === 'integer') {
      const min = take('min'), max = take('max');
      if (!decimal.test(min) || !decimal.test(max)) return null;
      q.min = Number(min);
      q.max = Number(max);
      if (q.min < -2147483648 || q.max > 2147483647 || q.min > q.max) return null;
    } else if (q.type !== 'text') return null;
  } else if (!['approve', 'clarify'].includes(q.kind)) return null;
  const advice = take('recommend');
  if (advice !== undefined) {
    let value = advice;
    if (q.kind === 'approve') value = advice === 'yes' ? true : advice === 'no' ? false : null;
    else if (q.type === 'integer') value = decimal.test(advice) ? Number(advice) : null;
    else if (q.options && q.kind !== 'single') value = advice === '[]' ? [] : advice.split(', ');
    if (!validAnswer(q, value)) return null;
    q.recommend = value;
  }
  return i === lines.length ? q : null;
}

async function digest(bytes) {
  const hash = new Uint8Array(await crypto.subtle.digest('SHA-256', bytes));
  return 'sha256:' + Array.from(hash, b => b.toString(16).padStart(2, '0')).join('');
}

export const questionDigest = quote => digest(encoder.encode(quote));

function sameDefinition(q, {answer, quote}) {
  return q && q.id === answer.question_id && q.kind === answer.kind && q.digest === answer.digest && q.quote === quote;
}

export function matchesQuestion(view, item, editing = false) {
  const q = view.questions?.find(q => q.id === item.answer.question_id);
  return view.question_scan === 'complete' && view.revision === item.revision && sameDefinition(q, item) &&
    q.start === item.start && validAnswer(q, item.answer.value, editing);
}

const decoder = new TextDecoder('utf-8', {ignoreBOM: true});
const utf8 = new TextDecoder('utf-8', {fatal: true});

// Response.text() silently turns malformed bytes into valid answer text.
// On a bad response keep genuine U+FFFDs distinct, and leave an unpaired
// surrogate in each damaged string for the existing Unicode checks. Two
// low surrogates cannot form a pair even after an escaped high surrogate.
export async function documentText(response) {
  const bytes = new Uint8Array(await response.arrayBuffer());
  try {
    return utf8.decode(bytes);
  } catch {
    let start = 0, text = '';
    const part = end => decoder.decode(bytes.subarray(start, end)).replaceAll('\ufffd', '\udc00\udc00');
    for (let i = bytes.indexOf(0xef); i >= 0; i = bytes.indexOf(0xef, i + 1)) {
      if (bytes[i + 1] !== 0xbf || bytes[i + 2] !== 0xbd) continue;
      text += part(i) + '\ufffd';
      start = i + 3;
    }
    return text + part(bytes.length);
  }
}

// JSON.parse has already checked syntax. Check only what it discards:
// repeated names (including escaped spellings) and number spellings.
// Follow the outer threads array so a bad choice doesn't hide its peers.
function ambiguousEvidence(view, text, candidates) {
  const invalid = new Set();
  if (!view.questions?.length && !candidates.size) return invalid;
  const keys = [];
  const tokens = /["{}\[\],]|-?\d[\d.eE+-]*/g;
  const stringEnd = /["\\]/g;
  const colon = /\s*:/y;
  let field, index, match;
  while ((match = tokens.exec(text))) {
    const token = match[0];
    const depth = keys.length;
    if (token === '{' || token === '[') {
      const relevant = depth === 0 || field === 'questions' ||
        (field === 'threads' && candidates.has(view.threads[index]));
      keys.push(relevant && token === '{' ? new Set() : null);
      continue;
    }
    if (token === '}' || token === ']') {
      keys.pop();
      continue;
    }
    if (token === ',') {
      if (depth === 2 && field === 'threads') index++;
      continue;
    }
    if (token === '"') {
      stringEnd.lastIndex = tokens.lastIndex;
      while (stringEnd.exec(text)[0] === '\\') stringEnd.lastIndex++;
      tokens.lastIndex = colon.lastIndex = stringEnd.lastIndex;
      const names = keys.at(-1);
      if (!names || !colon.test(text)) continue;
      const raw = text.slice(match.index + 1, tokens.lastIndex - 1);
      const key = raw.includes('\\') ? JSON.parse(text.slice(match.index, tokens.lastIndex)) : raw;
      if (depth === 1) {
        field = key;
        index = 0;
      }
      if (!names.has(key)) {
        names.add(key);
        continue;
      }
    } else if (decimal.test(token)) continue;
    if (field === 'threads' && depth > 2) invalid.add(view.threads[index]);
    else if (depth === 1 || field === 'questions') invalid.add(view);
  }
  return invalid;
}

// Only verified openers get a definition. A null entry means the snapshot
// supplied contradictory or unverifiable evidence, not an ordinary comment.
const originals = new WeakMap();
const unavailable = 'Could not verify the original answer.';
const revisionID = value => typeof value === 'string' && /^sha256:[a-f0-9]{64}$/.test(value);
const validText = value => nonblank(value) && !/\p{Cs}/u.test(value);

function validTime(value) {
  // Go projects UTC timestamps with up to nine fractional digits. Date
  // alone accepts impossible dates and loses sub-millisecond differences.
  if (typeof value !== 'string' || !/^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d(?:\.\d{1,9})?Z$/.test(value) ||
      /^0001-01-01T00:00:00(?:\.0+)?Z$/.test(value)) return false;
  const date = new Date(value);
  return Number.isFinite(date.getTime()) && date.toISOString().slice(0, 19) === value.slice(0, 19);
}

// As in review.isAnswerID, the first half identifies the parent even if
// both annotations disappear. Length alone doesn't reserve legacy IDs.
async function answerID(parent, id) {
  if (typeof parent !== 'string' || parent.length !== 26 || typeof id !== 'string' || id.length !== 52 || !crypto.subtle) return false;
  const data = encoder.encode(`doct-answer-parent-v1\0${parent}\0${id.slice(26)}`);
  const hash = new Uint8Array(await crypto.subtle.digest('SHA-256', data));
  const alphabet = 'ABCDEFGHIJKLMNOPQRSTUVWXYZ234567';
  let text = '', bits = 0, buffer = 0;
  for (let i = 0; i < 16; i++) {
    buffer = (buffer << 8) | hash[i];
    bits += 8;
    while (bits >= 5) {
      bits -= 5;
      text += alphabet[(buffer >>> bits) & 31];
    }
  }
  return id.startsWith(text + alphabet[(buffer << (5 - bits)) & 31]);
}

function validOpener(thread, opener) {
  const {controls, messages} = thread;
  return !thread.deleted && !thread.target && (thread.status === 'open' || thread.status === 'resolved') &&
    !opener.deleted && !opener.agent && !opener.request && !opener.response && !opener.address &&
    validText(opener.author) && opener.author === thread.author && validText(opener.body) &&
    validTime(opener.created_at) && opener.created_at === thread.created_at &&
    (opener.edited_at === undefined ? opener.edited_by === undefined :
      validTime(opener.edited_at) && validText(opener.edited_by)) &&
    controls?.length === messages.length + 1 && controls[0]?.id === thread.id && nonblank(controls[0].guard) &&
    messages.every((m, i) => controls[i + 1]?.id === m.id && nonblank(controls[i + 1].guard) &&
      !!m.deleted === (m.body === ''));
}

// Verify the current mark separately. A reattachment can be a valid stale
// discussion, but a made-up mark must not turn a contradiction into one.
async function validPlacement({anchor, location, current_quote}, view, source) {
  const {before = 0, after = 0, context = '', start, quote} = anchor;
  if (!revisionID(anchor.revision) || !quote || typeof quote !== 'string' || /\p{Cs}/u.test(quote) ||
      !Number.isSafeInteger(start) || !Number.isInteger(before) || before < 0 || before > 32 || start < before ||
      !Number.isInteger(after) || after < 0 || after > 32 || current_quote || location.reason ||
      (before + after ? !/^[a-f0-9]{64}$/.test(context) : context !== '')) return false;
  const unplaced = state => location.state === state && location.start === undefined && location.end === undefined;
  const length = encoder.encode(quote).length;
  let offset = start;
  if (anchor.revision !== view.revision) {
    const first = view.markdown.indexOf(quote);
    if (first < 0) return unplaced('detached');
    if (view.markdown.indexOf(quote, first + 1) >= 0) return unplaced('ambiguous');
    if (!context) return unplaced('detached');
    // A unique occurrence on a later revision also needs the original
    // context window, exactly as in anchor.Locate.
    offset = location.start ?? encoder.encode(view.markdown.slice(0, first)).length;
    const bytes = source();
    if (offset < before || offset + length + after > bytes.length ||
        await digest(bytes.subarray(offset - before, offset + length + after)) !== `sha256:${context}`) {
      return unplaced('detached');
    }
  }
  return location.state === 'attached' && Number.isSafeInteger(offset) && offset >= 0 &&
    location.start === offset && location.end === offset + length &&
    decoder.decode(source().subarray(offset, offset + length)) === quote;
}

async function checkOriginal(view, thread, hash, source) {
  const {messages, original_quote: quote, answer_selection: selected, location, anchor} = thread;
  const opener = messages[0];
  const answer = opener?.answer;
  let submitted = false, displaced = false;
  for (const [i, m] of messages.entries()) {
    const bound = m.id?.length === 52 && await answerID(thread.id, m.id);
    if (!i) submitted = bound;
    else if (bound || Object.hasOwn(m, 'answer')) displaced = true;
  }
  if (!displaced && !Object.hasOwn(thread, 'answer_selection') && (!opener || !Object.hasOwn(opener, 'answer')) &&
      (!submitted || opener.deleted)) return;
  originals.set(thread, null);
  if (displaced || !submitted || !answer || !selected || !validOpener(thread, opener) ||
      !nonblank(view.document_id) || !revisionID(view.revision) || !view.question_scan) return;
  const q = parseQuestion(quote);
  if (!q || Object.keys(selected).length !== 4 || !Number.isSafeInteger(selected.start) || selected.start < 0 ||
      selected.end !== selected.start + encoder.encode(quote).length || selected.end > 16 << 20 ||
      !revisionID(selected.revision) || typeof selected.stale !== 'boolean' ||
      answer.question_id !== q.id || answer.kind !== q.kind || Object.keys(answer).length !== 4 ||
      !validAnswer(q, answer.value) || answer.digest !== await hash(quote)) return;

  const complete = view.question_scan === 'complete';
  if (complete && selected.revision === view.revision && !matchesQuestion(view, {...selected, quote, answer})) return;
  const stale = !complete || view.revision !== selected.revision || anchor.revision !== selected.revision ||
    anchor.start !== selected.start || anchor.quote !== quote || location.state !== 'attached' ||
    location.start !== selected.start || location.end !== selected.end;
  if (selected.stale !== stale || !await validPlacement(thread, view, source)) return;
  originals.set(thread, {q, stale});
}

function matchesFields(q, parsed) {
  if (!parsed || Object.keys(q).length !== Object.keys(parsed).length + 4) return false;
  for (const [key, value] of Object.entries(parsed)) {
    if (key === 'options') {
      if (!Array.isArray(q.options) || value.length !== q.options.length ||
          value.some(({id, label}, i) => id !== q.options[i]?.id || label !== q.options[i].label ||
            Object.keys(q.options[i]).length !== 2)) return false;
    } else if (Array.isArray(value)) {
      if (!Array.isArray(q[key]) || value.length !== q[key].length || value.some((id, i) => id !== q[key][i])) return false;
    } else if (!Object.is(q[key], value)) return false;
  }
  return true;
}

function startsLine(bytes, start) {
  let i = start;
  while (i > 0 && start - i < 3 && bytes[i - 1] === 32) i--;
  return i === 0 || bytes[i - 1] === 10;
}

function wholeFence(bytes, start, end) {
  return Number.isSafeInteger(start) && start >= 0 && Number.isSafeInteger(end) &&
    end > start && end <= bytes.length && end - start <= 8192 && startsLine(bytes, start) &&
    (end === bytes.length || (bytes[end] === 10 && bytes[end - 1] !== 13) || (bytes[end] === 13 && bytes[end + 1] === 10));
}

function matchesBlock(block, bytes, start, end, closed, project) {
  const code = block.querySelector(':scope > code');
  const range = project({start, end});
  if (!code || (block.dataset.artifactStart !== undefined && block.dataset.artifactStart !== String(start)) ||
      (range && (!code.contains(range.startContainer) || !code.contains(range.endContainer)))) return false;

  // Check the renderer's literal code runs, not just the text: identical
  // bodies elsewhere in the source must not supply this block's bounds.
  // Empty lines, tab padding and normalized characters have no mapped run.
  let span = code.firstElementChild, text = '';
  if (span && !range) return false;
  let indent = 0;
  while (bytes[start - indent - 1] === 32) indent++;
  const stop = closed ? bytes.lastIndexOf(10, end - 1) + 1 : bytes.length;
  for (let line = bytes.indexOf(10, start) + 1; line && line < stop;) {
    let i = line;
    while (i - line < indent && bytes[i] === 32) i++;
    // A full indent alone at EOF leaves no line to render.
    if (i === stop && i - line === indent) break;
    if (i - line < indent && bytes[i] === 9) {
      text += ' '.repeat(4 - indent);
      i++;
    } else if (i - line < indent && (bytes[i] === 10 || i === stop)) {
      // Short, space-only lines retain their spaces.
      i = line;
    }
    while (i < stop && bytes[i] !== 10) {
      if (bytes[i] === 0 || bytes[i] === 13) {
        if (bytes[i] === 0) text += '\ufffd';
        else if (bytes[i + 1] !== 10) text += '\r';
        i++;
        continue;
      }
      const from = i;
      while (i < stop && bytes[i] !== 10 && bytes[i] !== 13 && bytes[i] !== 0) i++;
      const run = decoder.decode(bytes.subarray(from, i));
      if (span?.dataset.start !== String(from) || span.textContent !== run) return false;
      text += run;
      span = span.nextElementSibling;
    }
    text += '\n';
    line = i + 1;
  }
  return !span && code.textContent === text.replace(/\r\n?/g, '\n');
}

// Read only the renderer's top-level candidates, never delimiter-looking
// text inside another block. Count relaxed claims even in malformed fences.
function articleQuestions(bytes, project) {
  const blocks = document.querySelectorAll('#document [data-question-start]');
  if (blocks.length > 64) return null;
  const definitions = [], claims = new Map();
  let previous = 0, total = 0;
  for (const block of blocks) {
    const {questionStart, questionEnd, questionCount, questionClosed} = block.dataset;
    const start = Number(questionStart), end = Number(questionEnd);
    if (block.tagName !== 'PRE' || block.parentElement.id !== 'document' ||
        questionCount !== String(blocks.length) || (questionClosed !== 'true' && questionClosed !== 'false') ||
        String(start) !== questionStart || String(end) !== questionEnd || start < previous ||
        !wholeFence(bytes, start, end) || (total += end - start) > 131072) return null;
    previous = end;
    const quote = decoder.decode(bytes.subarray(start, end));
    const lines = quote.split(/\r?\n/);
    const opener = /^(`{3,}|~{3,})[ \t]*doct-question(?:[ \t]|$)/i.exec(lines[0]);
    if (!opener) return null;
    const closed = questionClosed === 'true';
    if (closed) {
      const closer = /^ {0,3}(`{3,}|~{3,})[ \t\r\v\f]*$/.exec(lines.at(-1));
      if (!closer || closer[1][0] !== opener[1][0] || closer[1].length < opener[1].length) return null;
    } else {
      let eof = bytes.length;
      if (bytes[eof - 1] === 10) eof -= bytes[eof - 2] === 13 ? 2 : 1;
      if (end !== eof) return null;
    }
    if (!matchesBlock(block, bytes, start, end, closed, project)) return null;
    for (const line of lines) {
      const claim = /^[ \t]*id[ \t]*:[ \t]*([a-z][a-z0-9-]{0,47})(?=[ \t]|$)/i.exec(line);
      if (!claim) continue;
      const id = claim[1].toLowerCase();
      claims.set(id, (claims.get(id) || 0) + 1);
    }
    const q = closed && parseQuestion(quote);
    if (q) definitions.push({id: q.id, start, quote, block});
  }
  return definitions.filter(q => claims.get(q.id) === 1);
}

async function validInventory(view, bytes, hash) {
  const {questions} = view;
  if (!Array.isArray(questions) || questions.length > 64) return false;
  if (!questions.length) return true;
  if (!crypto.subtle || bytes.length > 16 << 20 || await digest(bytes) !== view.revision) return false;
  let end = 0, total = 0;
  const ids = new Set();
  for (const q of questions) {
    if (!q || !wholeFence(bytes, q.start, q.end) || q.start < end ||
        (total += q.end - q.start) > 131072 || ids.has(q.id) ||
        decoder.decode(bytes.subarray(q.start, q.end)) !== q.quote ||
        !matchesFields(q, parseQuestion(q.quote))) return false;
    end = q.end;
    ids.add(q.id);
  }
  return (await Promise.all(questions.map(async q => q.digest === await hash(q.quote)))).every(Boolean);
}

// Apply the same checks on conditional reads and preflight. An unusable
// inventory blocks answers, not passage comments or a frozen retry.
export async function checkQuestions(view, bytes, text) {
  const hashes = new Map();
  function hash(quote) {
    if (!hashes.has(quote)) hashes.set(quote, questionDigest(quote));
    return hashes.get(quote);
  }
  const candidates = new Set();
  for (const thread of view.threads) {
    if (Object.hasOwn(thread, 'answer_selection') ||
        thread.messages.some(m => Object.hasOwn(m, 'answer') || m.id?.length === 52)) candidates.add(thread);
  }
  const invalid = ambiguousEvidence(view, text, candidates);
  if (invalid.has(view) || view.question_scan !== 'complete' || !await validInventory(view, bytes, hash)) {
    if (view.question_scan === 'complete') view.question_scan = 'unverified';
    view.questions = [];
  }
  const source = () => bytes ??= encoder.encode(view.markdown);
  const checks = [];
  for (const thread of candidates) {
    if (invalid.has(view) || invalid.has(thread)) originals.set(thread, null);
    else checks.push(checkOriginal(view, thread, hash, source));
  }
  if (!checks.length) return;
  await Promise.all(checks);
  // A duplicate could make a link or an inspection land on another record.
  const owners = new Map();
  function checkID(id, thread) {
    if (!nonblank(id) || owners.has(id)) {
      for (const owner of [thread, owners.get(id)]) if (originals.has(owner)) originals.set(owner, null);
    } else owners.set(id, thread);
  }
  checkID(view.document_id);
  for (const thread of view.threads) {
    checkID(thread.id, thread);
    for (const message of thread.messages) checkID(message.id, thread);
    for (const suggestion of thread.suggestions || []) checkID(suggestion.id, thread);
  }
  for (const item of view.trash || []) checkID(item.id);
}

const kinds = {
  single: 'Single choice', multiple: 'Multiple choice', rank: 'Ranking', approve: 'Approval',
  checklist: 'Checklist', parameter: 'Parameter', clarify: 'Clarification'
};

function optionLabel({label, id}) {
  return `${label} (${id})`;
}

function describe(q, value) {
  if (q.kind === 'approve') return value ? 'Yes' : 'No';
  if (q.kind === 'checklist' && !value.length) return 'Reviewed · no items checked';
  if (!q.options) return String(value);
  const choices = Array.isArray(value) ? value : [value];
  return choices.map((id, i) => (q.kind === 'rank' ? `${i + 1}. ` : '') +
    optionLabel(q.options.find(option => option.id === id))).join('\n');
}

function describeAnswer(q, value) {
  const kind = q.kind === 'parameter' ?
    (q.type === 'integer' ? 'Integer parameter' : 'Text parameter') : kinds[q.kind];
  return `${describe(q, value)} · ${kind}`;
}

export function answerSummary(answer) {
  const value = JSON.stringify(answer.value).replaceAll('`', '\\u0060').replaceAll('@', '\\u0040');
  return `Answer to \`${answer.question_id}\` (${answer.kind}): \`${value}\``;
}

export function previewAnswer({quote, answer, body}) {
  const q = parseQuestion(quote);
  return {
    label: `${q.prompt}\nAnswer: ${describeAnswer(q, answer.value)}`,
    message: body || answerSummary(answer)
  };
}

// Equal decoded threads have the same quotes and choices, but JSON.parse
// can hide contradictory wire evidence even when the guard hasn't changed.
export function answerState(thread) {
  const original = originals.get(thread);
  if (original === undefined) return 'ordinary';
  if (original === null) return 'unavailable';
  return original.stale ? 'stale' : 'current';
}

export function sameAnswerEvidence(threads, previous) {
  return threads.every((thread, i) => answerState(thread) === answerState(previous[i]));
}

export function answerWarning(thread, message) {
  return originals.get(thread) === null && (!message || message === thread.messages[0] ||
    Object.hasOwn(message, 'answer') || message.id?.length === 52) ? unavailable : '';
}

export function answerText(thread) {
  const original = originals.get(thread);
  if (!original) return '';
  const {q, stale} = original;
  return `${q.prompt}\n${stale ? 'Stale' : 'Current'} answer: ${describeAnswer(q, thread.messages[0].answer.value)}`;
}

function node(tag, text, style) {
  const element = document.createElement(tag);
  element.textContent = text;
  if (style) element.className = style;
  return element;
}

export function answerPlacement({location, answer_selection: selected, anchor, original_quote}, position) {
  if (location.state !== 'attached') return location.state === 'ambiguous' ?
    'Not placed · multiple matches' : 'Not placed · no verified match';
  const moved = location.start !== selected.start || location.end !== selected.end || anchor.quote !== original_quote;
  return `${moved ? 'Discussion moved · ' : ''}${position(location.start)}`;
}

function evidence(thread, revision) {
  const {start, end, revision: reviewed} = thread.answer_selection;
  const {location, messages: [opener]} = thread;
  const range = location.state === 'attached' ? `UTF-8 bytes ${location.start}–${location.end}` : location.state;
  const details = node('details', '', 'answer-evidence');
  details.append(node('summary', 'Answer details'),
    node('p', `Question ${opener.answer.question_id} (${opener.answer.kind}) · ${opener.answer.digest}`),
    node('p', `Thread ${thread.id}\nMessage ${opener.id}`),
    node('p', `Reviewed ${reviewed} · UTF-8 bytes ${start}–${end}\nDiscussion now: ${range} on ${revision}`));
  return details;
}

export function answerDetails(thread, revision, position) {
  const original = originals.get(thread);
  if (original === undefined) return null;
  if (!original) return node('p', unavailable, 'stale');
  const result = node('div', '', 'answer-result');
  result.append(node('p', answerText(thread), original.stale ? 'stale' : 'review-label'),
    node('p', answerPlacement(thread, position), 'review-target'), evidence(thread, revision));
  return result;
}

const $ = selector => document.querySelector(selector);
const trigger = $('#questions');
const dialog = $('#question-dialog');
const detail = $('#question-detail');
const prompt = $('#question-prompt');
const list = $('#question-list');
const results = $('#question-results');
const earlier = $('#earlier-answers');
const editStale = $('#edit-stale-answer');
const editor = $('#answer-editor');
const fields = $('#answer-fields');
const choices = $('#answer-choices');
const input = $('#answer-value');
const explanation = $('#answer-explanation');
const error = $('#answer-error');
const explainError = $('#explanation-error');
const queue = $('#queue-answer');
const inspect = $('#inspect-question');
const inspection = $('#question-inspection');
const renew = $('#renew-question');

function instruction(q) {
  switch (q.kind) {
    case 'approve': return 'Feedback only. Yes does not grant permission to act.';
    case 'single': return 'Choose one option.';
    case 'multiple': return 'Choose one or more options.';
    case 'checklist': return 'Check any verified items. Queue with none checked to record an empty checklist.';
    case 'rank': return 'Rank all options, highest priority first.';
    case 'parameter': return q.type === 'integer' ? `Enter an integer from ${q.min} to ${q.max}.` :
      'Enter text on one line, up to 1,024 UTF-8 bytes.';
    case 'clarify': return 'Clarify on one line, up to 4,096 UTF-8 bytes.';
  }
}

function showReviewedTarget(source, {start, quote, revision}) {
  source.querySelector('.review-target').textContent =
    `Revision ${revision} · UTF-8 bytes ${start}–${start + encoder.encode(quote).length}`;
}

function describeQuestion(container, q, selection, editing) {
  const source = node('details', '');
  source.append(node('summary', 'Reviewed source'), node('p', '', 'review-target'), node('pre', selection.quote, 'review-quote'));
  showReviewedTarget(source, selection);
  container.replaceChildren(node('p', kinds[q.kind], 'review-label'));
  if (!editing) {
    container.append(node('p', instruction(q)));
    if (q.options) {
      const options = node('ul', '');
      for (const option of q.options) options.append(node('li', optionLabel(option)));
      container.append(options);
    }
  }
  if (q.recommend !== undefined) container.append(node('p', `Recommendation: ${describe(q, q.recommend)}`, 'review-target'));
  container.append(source);
}

function newEdit(q, revision) {
  const answer = {question_id: q.id, digest: q.digest, kind: q.kind};
  if (q.kind === 'rank') answer.value = q.options.map(o => o.id);
  else if (q.kind === 'multiple' || q.kind === 'checklist') answer.value = [];
  else if (q.kind === 'clarify' || q.kind === 'parameter') answer.value = '';
  return {revision, start: q.start, quote: q.quote, stale: false, answer, body: ''};
}

export function createQuestions({room, button, project, navigate, getView, getSource, getReview, visit, position}) {
  const modal = room.modal(dialog);
  const links = new Map();
  // An untouched form belongs to the view, not the private review. Only
  // promote it to a recoverable, send-blocking edit on actual input.
  let selected, edit, editing, inspected, article;
  let gestureTarget, pointerForm, spaceForm;
  let dirty = false;
  let answers = new Map(), unverified = false;
  const find = id => getView().questions.find(q => q.id === id);

  function close() {
    modal.close();
    if (!dirty) reset();
    inspected = null;
    results.replaceChildren();
    earlier.querySelector('div').replaceChildren();
    $('#private-choice').textContent = prompt.textContent = '';
    $('#question-info').replaceChildren();
    list.replaceChildren();
  }
  $('#close-questions').onclick = close;
  dialog.oncancel = event => {
    event.preventDefault();
    close();
  };

  function answerLinks(container, threads) {
    for (const [index, thread] of threads.entries()) {
      const opener = thread.messages[0];
      const item = button(container, answerText(thread), () => {
        close();
        navigate(thread.id, opener.id);
      });
      item.className = 'answer-link';
      item.dataset.threadId = thread.id;
      item.append(node('bdi', `${opener.author} · ${thread.status} · ${answerPlacement(thread, position)}`),
        node('bdi', threads.length > 1 ? `Open discussion ${index + 1}` : 'Open discussion'));
      container.append(evidence(thread, getView().revision));
    }
  }

  // A preflight or receipt can change the queue without changing the
  // displayed document. Update the labels in place alongside the form.
  function syncLabels(questions, review) {
    for (const [index, q] of questions.entries()) {
      const count = answers.get(q.id)?.current;
      const queued = review?.answerFor(q.id);
      let label = kinds[q.kind];
      if (count) label += ` · ${count} current ${count === 1 ? 'answer' : 'answers'}`;
      else if (unverified) label += ' · Answer evidence unavailable';
      else if (!queued || queued.stale) label += ' · Unanswered';
      if (queued) label += queued.stale ? ' · Stale private answer' : ' · Queued privately';
      const status = list.children[index].lastChild;
      if (status.textContent !== label) status.textContent = label;
    }
  }

  function update(opening = false) {
    const review = getReview();
    const {questions, revision, question_scan} = getView();
    trigger.hidden = !questions.length && !answers.size && !unverified && !dirty &&
      question_scan !== 'unverified' && question_scan !== 'incomplete';
    if (!dialog.open && !opening) return;
    syncLabels(questions, review);
    const q = find(selected);
    const prior = selected && review?.answerFor(selected);
    const limit = !prior && review?.full ? '100-item limit reached. Remove an item in Preview review to make space.' : '';
    const eligible = review?.canAnswer && !limit;
    // A live refresh can retire a clean form, never an unfinished answer.
    if (edit && !dirty && (!eligible || (!edit.stale && (!q || edit.revision !== revision || prior?.stale)))) reset();
    if (!edit && q && eligible && !prior?.stale) {
      edit = prior ? copyAnswer(prior) : newEdit(q, revision);
    }
    editor.hidden = !edit || edit.answer.question_id !== selected;
    $('#resume-question').hidden = !dirty || !editor.hidden;
    if (!editor.hidden && !editing) buildEditor();
    const readOnly = q && editor.hidden;
    if (readOnly && detail.hidden) {
      prompt.textContent = q.prompt;
      describeQuestion($('#question-info'), q, {start: q.start, quote: q.quote, revision}, false);
    }
    detail.hidden = !readOnly;
    editStale.hidden = !readOnly || !eligible || !!edit || !prior?.stale;
    const privateChoice = $('#private-choice');
    let status = q && review?.canAnswer ? limit : '';
    if (prior && readOnly) {
      status = `Private · ${prior.stale ? 'Stale · ' : ''}${previewAnswer(prior).label}`;
    } else if (prior && !editor.hidden) {
      if (dirty) status = 'Changes not queued. Cancel to keep the queued answer.';
      else if (prior.stale) status = 'Stale private answer.';
      else {
        status = 'Answer queued privately.';
        if (q === questions.at(-1)) {
          status += ' Last question.';
          if (!review.needsAttention) status += ' Open Preview review to send.';
        }
      }
    }
    privateChoice.hidden = !status;
    if (privateChoice.textContent !== status) privateChoice.textContent = status;
    if (!editor.hidden) {
      if (inspected && (inspected.revision !== getView().revision || !q ||
          inspected.digest !== q.digest || inspected.start !== q.start || !review.ready)) inspected = null;
      // A disabled fieldset would also take the text value out of the tab
      // order. Keep both textareas selectable even when choices are locked.
      input.readOnly = explanation.readOnly = !review.canAnswer || !q;
      fields.disabled = input.hidden && input.readOnly;
      queue.disabled = !review.ready || edit.stale || !!limit;
      inspect.hidden = !edit.stale || !q || !!inspected || !review.canAnswer;
      inspect.disabled = !review.ready;
      inspection.hidden = !inspected;
      const status = !review.canAnswer ? 'Closed to new answers. Copy your work before leaving.' :
        edit.stale ? (q ? 'Stale answer. Inspect this question on the current revision before queuing.' :
          'Stale answer. No unique current question is available. Copy your work before leaving.') :
        !review.ready ? 'Wait for the review to reconnect before queuing.' : limit;
      if ($('#answer-status').textContent !== status) $('#answer-status').textContent = status;
    }
  }

  function showList(refresh = false) {
    const {questions, question_scan} = getView();
    const current = find(selected);
    if (!current && edit?.answer.question_id !== selected) selected = undefined;
    $('#question-navigation').hidden = !current;
    if (!refresh) detail.hidden = true;
    const status = question_scan === 'complete' ?
      'Visible answers are separate discussions. Only current answers count.' :
      'The current questions could not be verified. You can still read and discuss the source.';
    $('#question-status').textContent = status + (unverified ? ' Some answers could not be verified.' : '');
    results.replaceChildren();
    if (!current) {
      prompt.textContent = '';
      $('#question-info').replaceChildren();
    } else {
      $('#previous-question').disabled = current === questions[0];
      $('#next-question').disabled = current === questions.at(-1);
      answerLinks(results, answers.get(selected)?.threads || []);
    }
    if (!refresh) {
      list.replaceChildren();
      for (const q of questions) {
        const item = button(list, questionTitle(q, questions), () => select(q.id));
        item.dataset.questionId = q.id;
        item.append(node('bdi', ''));
        if (q.id === selected) item.setAttribute('aria-current', 'true');
      }
    }
    const old = earlier.querySelector('div');
    old.replaceChildren();
    for (const [id, {threads}] of answers) if (!find(id)) answerLinks(old, threads);
    earlier.hidden = !old.childElementCount;
    update(true);
  }

  function select(id) {
    // A new view ends the gesture even when it reuses the same controls.
    gestureTarget = null;
    if (edit && !dirty && id !== edit.answer.question_id) reset();
    selected = id;
    showList();
    const heading = !editor.hidden ? $('#answer-prompt') : !detail.hidden ? prompt :
      list.firstElementChild || $('#question-title');
    if (!dialog.open) {
      // WebKit needs the initial focus target before switching dialogs.
      heading.autofocus = true;
      modal.show();
      heading.autofocus = false;
    }
    dialog.scrollTop = 0;
    heading.focus({preventScroll: true});
    heading.scrollIntoView({block: 'nearest'});
  }

  trigger.onclick = event => {
    if (event.isTrusted) trigger.focus();
    if (edit) resume();
    else select(selected);
  };
  $('#resume-question').onclick = resume;
  $('#visit-question').onclick = () => {
    const q = find(selected);
    close();
    visit(q);
  };
  function step(delta) {
    const questions = getView().questions;
    select(questions[questions.findIndex(q => q.id === selected) + delta].id);
  }
  $('#next-question').onclick = () => step(1);
  $('#previous-question').onclick = () => step(-1);

  function questionTitle(q, questions) {
    return questions.some(other => other !== q && other.prompt === q.prompt) ? `${q.prompt} (${q.id})` : q.prompt;
  }

  function verify(redraw) {
    const view = getView();
    const {questions, threads} = view;
    // Conditional reads can omit HTML. Keep the original mapped evidence,
    // never an inventory supplied by an earlier (possibly partial) read.
    if (redraw || !article) article = articleQuestions(getSource(), project);
    if (view.question_scan === 'complete' && (article?.length !== questions.length ||
        questions.some((q, i) => article[i].start !== q.start || article[i].quote !== q.quote))) {
      view.question_scan = 'unverified';
      questions.length = 0;
      for (const thread of threads) {
        const original = originals.get(thread);
        if (original) original.stale = true;
      }
    }
  }

  function render(redraw) {
    const {questions, threads} = getView();
    const same = !redraw && links.size === questions.length && questions.every(q => links.has(q.id));
    if (!same) {
      for (const control of links.values()) control.remove();
      links.clear();
      for (const [index, q] of questions.entries()) {
        const block = article[index].block;
        const control = node('button', `Question · ${questionTitle(q, questions)}`, 'question-link');
        control.dataset.questionId = q.id;
        control.setAttribute('aria-haspopup', 'dialog');
        control.onclick = () => {
          control.focus({preventScroll: true});
          select(q.id);
        };
        block.after(control);
        links.set(q.id, control);
      }
    }
    answers = new Map();
    unverified = false;
    for (const thread of threads) {
      const original = originals.get(thread);
      if (original === null) unverified = true;
      const id = original?.q.id;
      if (!id) continue;
      if (!answers.has(id)) answers.set(id, {threads: [], current: 0});
      const group = answers.get(id);
      group.threads.push(thread);
      if (!original.stale) group.current++;
    }
    if (!dialog.open) return update();
    preserveFocus(() => {
      const expanded = new Set(Array.from(dialog.querySelectorAll('[data-thread-id] + details[open]'),
        el => el.previousElementSibling.dataset.threadId));
      showList(same);
      for (const link of dialog.querySelectorAll('[data-thread-id]')) {
        if (expanded.has(link.dataset.threadId)) link.nextElementSibling.open = true;
      }
    });
  }

  function sync() {
    preserveFocus(update);
  }

  function preserveFocus(refresh) {
    const prior = document.activeElement;
    if (!dialog.open || !dialog.contains(prior)) return refresh();
    const {questionId, threadId} = prior.dataset;
    const disclosure = prior.closest('details')?.previousElementSibling?.dataset.threadId;
    // Only follow a list control the reviewer was looking at. They may have
    // scrolled past an open summary to read its evidence.
    const tracking = questionId || threadId || disclosure;
    const rect = tracking && prior.getBoundingClientRect();
    const bounds = tracking && dialog.getBoundingClientRect();
    refresh();
    // A pending submission can unlock the question being read.
    if (detail.contains(prior) && !editor.hidden) return $('#answer-prompt').focus();
    let target = prior;
    if (tracking && !prior.isConnected) {
      const controls = dialog.querySelectorAll('button[data-question-id], button[data-thread-id]');
      const next = Array.from(controls).find(el => questionId ? el.dataset.questionId === questionId :
        el.dataset.threadId === (threadId || disclosure));
      target = disclosure ? next?.nextElementSibling.querySelector('summary') : next;
    }
    if (!target?.isConnected || target.closest('[hidden]') || target.disabled) return $('#question-title').focus();
    if (target !== prior) target.focus({preventScroll: true});
    if (tracking && rect.bottom > bounds.top && rect.top < bounds.bottom) target.scrollIntoView({block: 'nearest'});
  }

  function changed() {
    error.textContent = explainError.textContent = '';
    fields.removeAttribute('aria-invalid');
    explanation.removeAttribute('aria-invalid');
    const first = !dirty;
    dirty = true;
    getReview().changed();
    if (first) getReview().update();
  }

  function rank(q, order) {
    const rows = node('ol', '');
    choices.append(rows);
    for (const id of order) {
      const option = q.options.find(o => o.id === id);
      const row = node('li', '');
      row.dataset.optionId = id;
      const label = node('p', '');
      label.id = `rank-${id}`;
      label.append(node('span', ''), optionLabel(option));
      row.append(label);
      for (const [direction, delta] of [['up', -1], ['down', 1]]) {
        const move = button(row, `Move ${id} ${direction}`, () => {
          const from = order.indexOf(id), to = from + delta;
          [order[from], order[to]] = [order[to], order[from]];
          if (delta === -1) row.previousElementSibling.before(row);
          else row.nextElementSibling.after(row);
          position();
          (move.disabled ? row.querySelector('button:enabled') : move).focus();
          changed();
        });
        move.setAttribute('aria-describedby', `rank-${id}`);
      }
      rows.append(row);
    }
    function position() {
      for (const [i, row] of Array.from(rows.children).entries()) {
        row.querySelector('span').textContent = `${i + 1} of ${order.length} · `;
        row.querySelector('button').disabled = !i;
        row.lastChild.disabled = i === order.length - 1;
      }
    }
    position();
  }

  function choose(q, answer) {
    const radio = q.kind === 'single' || q.kind === 'approve';
    const options = q.options || [{id: true, label: 'Yes'}, {id: false, label: 'No'}];
    for (const {id, label} of options) {
      const control = document.createElement('input');
      control.autocomplete = 'off';
      control.type = radio ? 'radio' : 'checkbox';
      if (radio) control.name = 'design-answer';
      control.checked = radio ? answer.value === id : answer.value.includes(id);
      control.onchange = () => {
        if (radio) answer.value = id;
        else answer.value = options.filter((_, i) => choices.children[i].firstChild.checked).map(o => o.id);
        changed();
      };
      const row = node('label', '');
      row.append(control, node('bdi', q.options ? optionLabel({id, label}) : label));
      choices.append(row);
    }
  }

  function buildEditor() {
    const q = editing = parseQuestion(edit.quote);
    $('#answer-prompt').textContent = q.prompt;
    describeQuestion($('#answer-info'), q, edit, true);
    error.textContent = explainError.textContent = '';
    fields.removeAttribute('aria-invalid');
    explanation.removeAttribute('aria-invalid');
    fields.querySelector('legend').textContent = instruction(q);
    const text = q.kind === 'clarify' || q.kind === 'parameter';
    const label = fields.querySelector('label[for]');
    label.hidden = input.hidden = !text;
    label.textContent = q.kind === 'clarify' ? 'Clarification' : 'Value';
    choices.replaceChildren();
    input.value = '';
    if (text) input.value = edit.answer.value;
    else if (q.kind === 'rank') rank(q, edit.answer.value);
    else choose(q, edit.answer);
    explanation.value = edit.body;
    inspected = null;
  }

  function resume() {
    select(edit.answer.question_id);
  }

  function copyAnswer({revision, stale, start, quote, body, answer}) {
    const copy = structuredClone(answer);
    if (typeof copy.value === 'number') copy.value = String(copy.value);
    return {revision, stale, start, quote, body, answer: copy};
  }

  function revise(item) {
    edit = copyAnswer(item);
    resume();
  }
  editStale.onclick = () => revise(getReview().answerFor(selected));

  input.oninput = () => {
    edit.answer.value = input.value;
    changed();
  };
  explanation.oninput = () => {
    edit.body = explanation.value;
    changed();
  };
  inspect.onclick = () => {
    const q = find(edit.answer.question_id);
    const revision = getView().revision;
    inspected = {revision, digest: q.digest, start: q.start};
    const unchanged = sameDefinition(q, edit);
    $('#inspection-text').textContent = `Current revision ${revision} · UTF-8 bytes ${q.start}–${q.end}. ` +
      (unchanged ? 'Same definition. Check its context before reselecting.' :
        'Question changed. Starting fresh clears this edit, including its explanation. A queued item remains until replaced.');
    inspection.querySelector('pre').textContent = q.quote;
    renew.textContent = unchanged ? 'Reselect question' : 'Start fresh';
    update();
    $('#inspection-text').focus();
  };
  renew.onclick = () => {
    if (!inspected || !getReview().ready) return;
    const q = find(edit.answer.question_id);
    if (!sameDefinition(q, edit)) {
      edit = newEdit(q, inspected.revision);
      buildEditor();
      changed();
      resume();
      return;
    }
    edit.start = inspected.start;
    edit.revision = inspected.revision;
    edit.stale = false;
    showReviewedTarget($('#answer-info details'), edit);
    inspected = null;
    changed();
    getReview().update();
    $('#answer-prompt').focus();
  };

  function reset() {
    dirty = false;
    edit = editing = inspected = gestureTarget = null;
    choices.replaceChildren();
    $('#answer-info').replaceChildren();
    $('#answer-prompt').textContent = inspection.querySelector('pre').textContent = $('#inspection-text').textContent = '';
    input.value = explanation.value = error.textContent = explainError.textContent = '';
    editor.hidden = true;
  }

  function done(queued) {
    const {questions} = getView();
    const next = queued && questions[questions.findIndex(q => q.id === selected) + 1];
    const updateReview = dirty || queued;
    reset();
    select(next ? next.id : selected);
    if (updateReview) {
      getReview().changed();
      getReview().update();
    }
  }
  $('#cancel-answer').onclick = () => done(false);
  // buildEditor parses a fresh definition even when only the revision
  // changes. Bind a press to that form, not to a button reused across forms.
  dialog.onpointerdown = event => {
    if (event.isPrimary && event.button === 0) pointerForm = editing;
  };
  dialog.onpointercancel = () => { pointerForm = null; };
  // Honor the browser's click count. A repeat may select text in the
  // original field, but must not focus or activate a control exposed by
  // the first click (which may even have come from outside this dialog).
  const retargeted = event => event.detail > 1 && event.target !== gestureTarget;
  dialog.onmousedown = event => {
    if (event.button !== 0) return;
    if (event.detail === 1) gestureTarget = event.target;
    else if (retargeted(event)) event.preventDefault();
  };
  dialog.addEventListener('click', event => {
    if (!event.detail) return; // Keyboard and assistive activation.
    const stale = pointerForm && pointerForm !== editing;
    pointerForm = null;
    if (!stale && !retargeted(event)) return;
    event.preventDefault();
    event.stopPropagation();
  }, true);
  queue.onkeydown = event => {
    if (event.repeat && (event.key === 'Enter' || event.key === ' ')) event.preventDefault();
    else if (event.key === ' ') spaceForm = editing;
  };
  queue.onkeyup = event => {
    if (event.key !== ' ') return;
    if (spaceForm && spaceForm !== editing) event.preventDefault();
    spaceForm = null;
  };
  queue.onclick = () => {
    const q = editing;
    const answer = {...edit.answer};
    if (q.type === 'integer') answer.value = decimal.test(answer.value) ? Number(answer.value) : NaN;
    if (!validAnswer(q, answer.value)) {
      error.textContent = instruction(q) + (q.type === 'integer' ? ' Use decimal digits without a plus sign, leading zeros or negative zero.' :
        input.hidden ? '' : ' Do not use surrounding whitespace, controls or line breaks.');
      fields.setAttribute('aria-invalid', 'true');
      fields.querySelector('input, textarea:not([hidden]), button:enabled').focus();
      return;
    }
    if (edit.body && (!nonblank(edit.body) || /\p{Cs}/u.test(edit.body))) {
      explainError.textContent = 'Enter a nonblank explanation or clear it.';
      explanation.setAttribute('aria-invalid', 'true');
      return explanation.focus();
    }
    if (!getReview().queueAnswer({...edit, answer})) {
      error.textContent = 'Check the target and the 100-item limit in Preview review.';
      return;
    }
    done(true);
  };

  function clear() {
    close();
    reset();
    article = selected = null;
    for (const control of links.values()) control.remove();
    links.clear();
    answers.clear();
    unverified = false;
    trigger.hidden = true;
  }
  return {verify, render, sync, clear, reset, revise, resume,
    get edit() { return dirty ? edit : null; },
    restore(saved) { edit = saved; dirty = true; }
  };
}
