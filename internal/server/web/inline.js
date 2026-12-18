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

export function utf8Length(text) {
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

// Byte offsets of every extended grapheme cluster boundary, including 0
// and the length. CRLF is one cluster, so it is never split.
function boundaries(bytes) {
  const offsets = new Set([0]);
  let offset = 0;
  for (const {segment} of graphemes.segment(decoder.decode(bytes))) {
    offset += utf8Length(segment);
    offsets.add(offset);
  }
  return offsets;
}

// Trim whole common graphemes from the front, then the longest common byte
// suffix that ends on a grapheme boundary on both remaining sides.
function narrow(before, after, {a, b, n, m}) {
  const left = before.subarray(a, a + n), right = after.subarray(b, b + m);
  let prefix = 0;
  if (left.length && right.length) {
    const x = graphemes.segment(decoder.decode(left))[Symbol.iterator]();
    const y = graphemes.segment(decoder.decode(right))[Symbol.iterator]();
    for (;;) {
      const p = x.next(), q = y.next();
      if (p.done || q.done || p.value.segment !== q.value.segment) break;
      prefix += utf8Length(p.value.segment);
    }
  }
  const x = left.subarray(prefix), y = right.subarray(prefix);
  let suffix = 0;
  while (suffix < x.length && suffix < y.length && x[x.length - 1 - suffix] === y[y.length - 1 - suffix]) suffix++;
  if (suffix) {
    const xs = boundaries(x), ys = boundaries(y);
    while (suffix && !(xs.has(x.length - suffix) && ys.has(y.length - suffix))) suffix--;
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
