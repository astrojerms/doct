// Search the same immutable string as the reader. Advance one UTF-16 unit
// between searches to include overlaps, but measure each source prefix once
// in UTF-8. Keep only page boundaries, not a result per occurrence.
const pageSize = 4;
function matches(text, quote, {index, start}) {
  const page = [];
  let units = index;
  while ((index = text.indexOf(quote, index)) !== -1) {
    while (units < index) {
      const point = text.codePointAt(units++);
      if (point > 0xffff) units++;
      start += point < 128 ? 1 : point < 2048 ? 2 : point < 65536 ? 3 : 4;
    }
    if (page.length === pageSize) return {page, next: {index, start}};
    page.push(start);
    index++;
  }
  return {page};
}

function excerpt(text) {
  if (text.length <= 160) return text;
  const left = text.charCodeAt(79) >= 0xd800 && text.charCodeAt(79) <= 0xdbff ? 79 : 80;
  const right = text.charCodeAt(text.length - 80);
  return text.slice(0, left) + '…' + text.slice(right >= 0xdc00 && right <= 0xdfff ? -79 : -80);
}

function element(tag, text, className) {
  const node = document.createElement(tag);
  if (text) node.textContent = text;
  if (className) node.className = className;
  return node;
}

export function createPlacement({room, button, position, encoder, decoder, attach, select, hasRenderedText}) {
  const dialog = element('dialog');
  dialog.id = 'placement-dialog';
  const modal = room.modal(dialog);
  const header = element('header');
  const title = element('h2', 'Reattach thread');
  title.id = 'placement-title';
  dialog.setAttribute('aria-labelledby', title.id);
  header.append(title);
  button(header, 'Cancel', close).autofocus = true;
  const contents = element('div');
  const navigation = element('footer');
  dialog.append(header, contents, navigation);
  document.body.append(dialog);
  dialog.oncancel = event => {
    event.preventDefault();
    close();
  };

  let pending;
  function close() {
    modal.close();
    contents.replaceChildren();
    navigation.replaceChildren();
    pending = null;
  }

  function show(target, quote, selection, text, source) {
    pending = target;
    const size = encoder.encode(quote).length;
    const previous = [];
    function render(cursor) {
      contents.replaceChildren();
      const {page, next} = matches(text, quote, cursor);
      const first = previous.length * pageSize + 1;
      const last = first + page.length - 1;
      const count = first === 1 && !next ? (last === 1 ? 'One exact match' : `${last} exact matches`) :
        (first === last ? `Match ${first}` : `Matches ${first}–${last}`) + (next ? ' · More available' : ` of ${last}`);
      const status = element('p', page.length ? `${count}. Check the context before attaching.` :
        'No exact matches. Choose a replacement passage in the document.');
      status.setAttribute('role', 'status');
      status.tabIndex = -1;
      contents.append(status);
      if (!page.length) contents.append(element('blockquote', excerpt(quote), 'review-body'));
      const details = element('details', '', 'selection-details');
      details.append(element('summary', 'Source details'), element('p', `Revision ${target.revision}`));

      function choice(label, start, end, value) {
        const row = element('div', '', 'target-context');
        row.id = `placement-${start}-${end}-${contents.childElementCount}`;
        let left = Math.max(0, start - 72), right = Math.min(source.length, end + 72);
        while ((source[left] & 0xc0) === 0x80) left++;
        while ((source[right] & 0xc0) === 0x80) right--;
        const context = element('blockquote', '', 'review-body');
        context.append(left ? '…' : '', decoder.decode(source.subarray(left, start)),
          element('mark', excerpt(value)), decoder.decode(source.subarray(end, right)), right < source.length ? '…' : '');
        const sourceOnly = !hasRenderedText(start, end);
        const location = position(start);
        row.append(element('p', sourceOnly ? `${location} · Source only; no highlight in the document` : location,
          'target-label'), context);
        contents.append(row);
        button(contents, sourceOnly ? `${label} (source only)` : label, () => {
          close();
          attach(target, {start, quote: value});
        }).setAttribute('aria-describedby', row.id);
        details.append(element('p', `${label}: UTF-8 bytes [${start}, ${end})`));
      }
      if (selection && !previous.length) {
        choice('Attach selection', selection.start, selection.start + encoder.encode(selection.quote).length, selection.quote);
      }
      button(contents, 'Select a passage', () => {
        close();
        select(target);
      });
      page.forEach((start, i) => choice(`Attach to match ${first + i}`, start, start + size, quote));
      contents.append(details);
      navigation.replaceChildren();
      if (previous.length) button(navigation, 'Previous matches', () => render(previous.pop()));
      if (next) button(navigation, 'Next matches', () => {
        previous.push(cursor);
        render(next);
      });
      if (dialog.open) status.focus();
      contents.scrollTop = 0;
    }
    render({index: 0, start: 0});
    modal.show();
  }

  return {show, close, get target() { return pending; }};
}
