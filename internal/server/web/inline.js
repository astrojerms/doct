// Inline source edits, computed in the client from two exact byte strings.
// This mirrors the CLI's bounded line alignment (512 edits, 64 MiB searched,
// one exact coarse replacement beyond that) and its grapheme narrowing, so
// a live comparison and `doct compare` describe the same changes.

const NL = 10;
const maxEdits = 512;
const searchBudget = 64 << 20;
const decoder = new TextDecoder('utf-8', {ignoreBOM: true});
const graphemes = new Intl.Segmenter(undefined, {granularity: 'grapheme'});

function compare(a, b) {
  const n = Math.min(a.length, b.length);
  for (let i = 0; i < n; i++) if (a[i] !== b[i]) return a[i] - b[i];
  return a.length - b.length;
}

function firstLine(s) {
  const i = s.indexOf(NL);
  return i >= 0 ? i + 1 : s.length;
}

function lastLine(s) {
  return s.subarray(0, s.length - 1).lastIndexOf(NL) + 1;
}

function commonPrefix(a, b) {
  let same = 0, scanned = 0;
  while (same < a.length && same < b.length) {
    const n = firstLine(a.subarray(same)), m = firstLine(b.subarray(same));
    scanned += n + m;
    if (n !== m || compare(a.subarray(same, same + n), b.subarray(same, same + m)) !== 0) break;
    same += n;
  }
  return [same, scanned];
}

// Myers' frontier over whole lines, keeping only the furthest point on each
// diagonal. Both the trace and the bytes searched are bounded.
function align(a, b) {
  const replacement = [{a: 0, b: 0, n: a.length, m: b.length}];
  if (!a.length || !b.length) return [replacement, false];
  let budget = searchBudget;
  let row = [{x: 0, y: 0, prev: null, equal: 0}];
  for (let d = 1; d <= maxEdits; d++) {
    const next = new Array(d + 1).fill(null);
    for (let i = 0; i < row.length; i++) {
      const p = row[i];
      if (!p || (d > 1 && !p.prev)) continue;
      if (p.x < a.length) {
        const n = firstLine(a.subarray(p.x));
        budget -= n;
        next[i + 1] = {x: p.x + n, y: p.y, prev: p, equal: 0};
      }
      if (p.y < b.length && (!next[i] || p.x > next[i].x)) {
        const n = firstLine(b.subarray(p.y));
        budget -= n;
        next[i] = {x: p.x, y: p.y + n, prev: p, equal: 0};
      }
      if (budget <= 0) return [replacement, true];
    }
    for (const p of next) {
      if (!p) continue;
      const [n, scanned] = commonPrefix(a.subarray(p.x), b.subarray(p.y));
      p.x += n;
      p.y += n;
      p.equal = n;
      if (p.x === a.length && p.y === b.length) return [trace(p), false];
      budget -= scanned;
      if (budget <= 0) return [replacement, true];
    }
    row = next;
  }
  return [replacement, true];
}

// Coalesce adjacent additions and removals into one replacement.
function trace(p) {
  const edits = [];
  while (p.prev) {
    const x = p.x - p.equal, y = p.y - p.equal;
    p = p.prev;
    while (p.prev && p.equal === 0) p = p.prev;
    edits.push({a: p.x, b: p.y, n: x - p.x, m: y - p.y});
  }
  return edits.reverse();
}

function lineChanges(before, after) {
  // Use the same byte order as the CLI for ties and budget exhaustion.
  const order = compare(before, after);
  if (!order) return [[], false];
  if (order > 0) [before, after] = [after, before];
  // Always keep common outer lines, even if detailed alignment fails.
  const [start] = commonPrefix(before, after);
  let a = before.length, b = after.length;
  while (a > start && b > start) {
    const x = start + lastLine(before.subarray(start, a));
    const y = start + lastLine(after.subarray(start, b));
    if (a - x !== b - y || compare(before.subarray(x, a), after.subarray(y, b)) !== 0) break;
    a = x;
    b = y;
  }
  const [changes, coarse] = align(before.subarray(start, a), after.subarray(start, b));
  for (const change of changes) {
    if (order > 0) {
      [change.a, change.b] = [change.b, change.a];
      [change.n, change.m] = [change.m, change.n];
    }
    change.a += start;
    change.b += start;
  }
  return [changes, coarse];
}

function utf8Length(text) {
  let n = 0;
  for (let i = 0; i < text.length; i++) {
    const c = text.charCodeAt(i);
    if (c < 0x80) n += 1;
    else if (c < 0x800) n += 2;
    else if (c >= 0xd800 && c < 0xdc00 && i + 1 < text.length) {
      n += 4;
      i++;
    } else n += 3;
  }
  return n;
}

// A boundary between ASCII bytes is unambiguous except inside CRLF.
function simpleBreak(bytes, i) {
  return !i || i === bytes.length ||
    (bytes[i - 1] < 128 && bytes[i] < 128 && !(bytes[i - 1] === 13 && bytes[i] === NL));
}

function clusters(bytes) {
  return graphemes.segment(decoder.decode(bytes))[Symbol.iterator]();
}

// Trim whole common graphemes from the front, then the longest common byte
// suffix that ends on a grapheme boundary on both remaining sides.
function narrow(before, after, {a, b, n, m}) {
  const left = before.subarray(a, a + n), right = after.subarray(b, b + m);
  let prefix = 0;
  while (prefix < n && prefix < m && left[prefix] === right[prefix]) prefix++;
  if (!simpleBreak(left, prefix) || !simpleBreak(right, prefix)) {
    prefix = 0;
    const x = clusters(left), y = clusters(right);
    for (;;) {
      const p = x.next(), q = y.next();
      if (p.done || q.done || p.value.segment !== q.value.segment) break;
      prefix += utf8Length(p.value.segment);
    }
  }
  const x = left.subarray(prefix), y = right.subarray(prefix);
  let suffix = 0;
  while (suffix < x.length && suffix < y.length && x[x.length - 1 - suffix] === y[y.length - 1 - suffix]) suffix++;
  if (suffix && (!simpleBreak(x, x.length - suffix) || !simpleBreak(y, y.length - suffix))) {
    // As in revision.narrow, advance only the longer tails until both
    // start on a cluster boundary. Never store a boundary per byte.
    const xs = clusters(x), ys = clusters(y);
    let a = x.length, b = y.length;
    while (suffix && (a > suffix || b > suffix)) {
      if (a > suffix) a -= utf8Length(xs.next().value.segment);
      if (b > suffix) b -= utf8Length(ys.next().value.segment);
      suffix = Math.min(suffix, a, b);
    }
  }
  const edit = {
    before: {start: a + prefix, end: a + n - suffix},
    after: {start: b + prefix, end: b + m - suffix}
  };
  edit.kind = edit.before.start === edit.before.end ? 'added' : edit.after.start === edit.after.end ? 'removed' : 'changed';
  return edit;
}

// Ordered edits with half-open UTF-8 byte ranges on both sides. An empty
// range is the insertion point on that side.
export function inlineEdits(before, after) {
  const [changes, coarse] = lineChanges(before, after);
  if (coarse) {
    return changes.map(({a, b, n, m}) => ({
      kind: !n ? 'added' : !m ? 'removed' : 'changed',
      before: {start: a, end: a + n}, after: {start: b, end: b + m}, coarse: true
    }));
  }
  return changes.map(change => narrow(before, after, change));
}

// Match revision.TouchedSections before decoding the source or collecting
// any headings. Without an ATX marker or setext underline, only the
// preamble can be touched, regardless of document size.
function outline(bytes) {
  if (!bytes.includes(35) && !bytes.includes(61) && !bytes.includes(45)) return [];
  if (bytes.length > (256 << 10)) return null;
  let lines = 0, pipes = 0, tables = true;
  for (let i = 0; i < bytes.length; i++) {
    if (!i || bytes[i - 1] === NL || (bytes[i - 1] === 13 && bytes[i] !== NL)) {
      if (++lines > 4096) return null;
      pipes = 0;
    }
    // The canonical outline disables tables document-wide for wide rows.
    if (bytes[i] === 124 && ++pipes > 32) tables = false;
  }
  return headings(decoder.decode(bytes), tables);
}

// "- - -" and "* * *" take precedence over list items. Find that
// suffix just once, even on a line of deeply nested list markers.
function breakMarker(line) {
  const marker = line.at(-1);
  if (marker !== '-' && marker !== '*') return -1;
  let first = -1, count = 0;
  for (let i = line.length - 1; i >= 0; i--) {
    if (line[i] === marker) {
      first = i;
      count++;
    } else if (line[i] !== ' ' && line[i] !== '\t') break;
  }
  return count >= 3 ? first : -1;
}

// Strip quote and list markers, retaining list indentation for continuation
// lines (including nested headings). A tab stops every four columns.
function blockLine(raw, parents, opaque, paragraph) {
  let extra = 0;
  const line = raw.replace(/^[ \t>+*\d.)-]+/, prefix => prefix.replace(/\t/g, (_, i) => {
    const width = 4 - (i + extra) % 4;
    extra += width - 1;
    return ' '.repeat(width);
  }));
  const quote = / {0,3}> ?/y;
  const list = / {0,3}([-+*]|\d{1,9}[.)])( {1,4}(?! )| |$)/y;
  let pos = 0, depth = 0;
  while (depth < parents.length) {
    const width = parents[depth];
    if (width) {
      if (!line.startsWith(' '.repeat(width), pos)) break;
      pos += width;
    } else {
      quote.lastIndex = pos;
      if (!quote.test(line)) break;
      pos = quote.lastIndex;
    }
    depth++;
  }
  // Empty lines continue list items but not unmarked block quotes.
  if (depth < parents.length && !line.slice(pos).trim()) {
    const missingQuote = parents.indexOf(0, depth);
    depth = missingQuote < 0 ? parents.length : missingQuote;
  }
  const closed = depth !== parents.length;
  // A leaf block can end with its container. While still in that container
  // its contents are literal: e.g. "> ```" is not a closing code fence.
  if (opaque && !closed) return {text: line.slice(pos), changed: false};
  parents.length = depth;
  let tail, rule;
  for (;;) {
    quote.lastIndex = list.lastIndex = pos;
    if (quote.test(line)) {
      parents.push(0);
      pos = quote.lastIndex;
      continue;
    }
    const item = list.exec(line);
    if (!item) break;
    tail ??= line.trimEnd();
    rule ??= breakMarker(tail);
    const end = list.lastIndex - item[2].length;
    if (end - item[1].length === rule) break;
    // An empty marker or a number other than one cannot start a list
    // mid-paragraph. An empty item reserves one column after its marker.
    const empty = end === tail.length;
    if (paragraph && !closed && depth === parents.length &&
        (empty || (item[1].length > 1 && parseInt(item[1], 10) !== 1))) break;
    parents.push((empty ? end + 1 : list.lastIndex) - pos);
    pos = list.lastIndex;
  }
  return {text: line.slice(pos), changed: closed || depth !== parents.length};
}

// Goldmark HTML block types 6 and 7 continue until a blank line, even
// past a closing tag. Only a block tag can interrupt an open paragraph.
const blockTags = new Set(`address article aside base basefont blockquote body caption center col colgroup
  dd details dialog dir div dl dt fieldset figcaption figure footer form frame frameset h1 h2 h3 h4 h5 h6
  head header hr html iframe legend li link main menu menuitem meta nav noframes ol optgroup option p
  param search section summary table tbody td tfoot th thead title tr track ul`.split(/\s+/));

function htmlBlockEnd(line, paragraph) {
  if (!/^ {0,3}</.test(line)) return null;
  line = line.trimStart();
  // Types 1–5 include the entire terminator line, even on a one-line block.
  if (/^<(?:script|pre|style|textarea)(?=[ \t>]|\/>|$)/i.test(line)) return /<\/(?:script|pre|style|textarea)>/i;
  if (line.startsWith('<!--')) return /-->/;
  if (line.startsWith('<?')) return /\?>/;
  if (/^<![A-Z]/.test(line)) return />/;
  if (line.startsWith('<![CDATA[')) return /\]\]>/;

  const tag = /^<(\/ *)?([A-Za-z][A-Za-z0-9-]*)(?=[ \t>]|\/>|$)/.exec(line);
  if (!tag) return null;
  let pos = tag[0].length;
  const name = tag[2].toLowerCase();
  const blank = /^[ \t]*$/;
  const block = blockTags.has(name);
  if (block && line[pos] !== '\t') return blank;
  if (!block && (paragraph || /^(?:script|pre|style)$/.test(name))) return null;

  // Other tags must occupy the whole line. Scan attributes once, without
  // interpreting the markup or treating a quoted '>' as the tag's end.
  if (!tag[1] || block) {
    const attribute = /[ \t]+[A-Za-z_:][\w:.-]*(?:[ \t]*=[ \t]*(?:[^"'=<>`\x00-\x20]+|'[^']*'|"[^"]*"))?/y;
    attribute.lastIndex = pos;
    while (attribute.test(line)) pos = attribute.lastIndex;
  }
  return /^ *\/?> *$/.test(line.slice(pos)) ? blank : null;
}

// Goldmark transforms the tail of a paragraph into a table before trying
// a setext underline. Short headers are padded; extra columns reject it.
function tableHeader(header, delimiter) {
  if (!/[|:]/.test(delimiter) || /^ {4}/.test(delimiter)) return false;
  const cells = row => row.trim().replace(/^\||\|$/g, '').split(/(?<!\\)\|/);
  const columns = cells(delimiter);
  return columns.every(cell => /^[ \t]*:?-+:?[ \t]*$/.test(cell)) && cells(header).length <= columns.length;
}

function headings(text, tables) {
  const out = [], parents = [], containers = [], seen = new Map();
  function add(start, level, text) {
    const title = text.trim().replace(/\s+/g, ' ') || 'Untitled';
    const ordinal = (seen.get(title) ?? 0) + 1;
    seen.set(title, ordinal);
    while (parents.at(-1)?.level >= level) parents.pop();
    const heading = {start, level, title, ordinal, parent: parents.at(-1)};
    out.push(heading);
    parents.push(heading);
  }

  let offset = 0, fence, html, paragraph;
  for (const match of text.matchAll(/[^\r\n]*(?:\r\n?|\n|$)/g)) {
    const start = offset;
    offset += utf8Length(match[0]);
    const {text: line, changed} = blockLine(match[0].replace(/[\r\n]+$/, ''), containers, fence || html, paragraph);
    if (changed) paragraph = fence = html = null;
    if (fence) {
      const close = /^ {0,3}(`{3,}|~{3,})[ \t]*$/.exec(line);
      if (close && close[1][0] === fence[0] && close[1].length >= fence.length) fence = null;
      continue;
    }
    html ??= htmlBlockEnd(line, paragraph);
    if (html) {
      if (html.test(line)) html = null;
      paragraph = null;
      continue;
    }
    const marker = /^ {0,3}(`{3,}|~{3,})(.*)$/.exec(line);
    const atx = /^ {0,3}(#{1,6})(?=[ \t]|$)(.*)$/.exec(line);
    const setext = paragraph && /^ {0,3}(=+|-+)[ \t]*$/.exec(line);
    if (marker && !(marker[1][0] === '`' && marker[2].includes('`'))) fence = marker[1];
    else if (atx) add(start, atx[1].length, atx[2].trimEnd().replace(/[ \t]#+$/, ''));
    else if (setext) {
      if (!paragraph.table) add(paragraph.start, setext[1][0] === '=' ? 1 : 2, paragraph.lines.join(' '));
    } else if (line.trim() && !/^ {0,3}([-*_])(?:[ \t]*\1){2,}[ \t]*$/.test(line) && (paragraph || !/^ {4}/.test(line))) {
      paragraph ??= {start, lines: [], table: false};
      if (tables && paragraph.lines.length && !paragraph.table) {
        paragraph.table = tableHeader(paragraph.lines.at(-1), line);
      }
      if (!paragraph.table) paragraph.lines.push(line);
      continue;
    }
    paragraph = null;
  }
  for (const heading of out) heading.total = seen.get(heading.title);
  return out;
}

function sections(list, {start, end}) {
  if (!list) return 'sections not listed: outline limit';
  // Include the containing section and its ancestors at the insertion
  // point, then each new section up to (but not including) the end.
  let lo = 0, hi = list.length;
  while (lo < hi) {
    const mid = (lo + hi) >> 1;
    if (list[mid].start <= start) lo = mid + 1;
    else hi = mid;
  }
  const touched = [];
  for (let h = list[lo - 1]; h; h = h.parent) touched.unshift(h);
  for (let i = lo; i < list.length && list[i].start < end; i++) touched.push(list[i]);
  const labels = touched.map(h => {
    const title = h.title.length > 120 ? h.title.slice(0, 119) + '…' : h.title;
    return h.total > 1 ? `§ ${title} (${h.ordinal} of ${h.total})` : `§ ${title}`;
  });
  if (!lo) labels.unshift('preamble');
  return labels.join(', ');
}

// Edits arrive in source order. Count lines once without an array of every
// line start, even for a coarse change after millions of matching lines.
export function sourceLocations(bytes) {
  const list = outline(bytes);
  let offset = 0, line = 1;
  return range => {
    for (; offset < range.start; offset++) if (bytes[offset] === NL) line++;
    return `line ${line} (${bytes.length ? sections(list, range) : 'empty document'})`;
  };
}
