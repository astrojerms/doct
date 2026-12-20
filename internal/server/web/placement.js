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
  const contents = element('div', '', 'placement-body');
  contents.tabIndex = 0;
  contents.setAttribute('role', 'region');
  contents.setAttribute('aria-label', 'Placement evidence');
  const footer = element('footer');
  const navigation = element('div', '', 'placement-pages');
  const decision = element('p', '', 'placement-decision');
  decision.id = 'placement-decision';
  footer.append(navigation, decision);
  const confirm = button(footer, 'Attach selected match', () => {
    if (!selected) return;
    const target = pending, choice = selected;
    close();
    attach(target, choice);
  });
  confirm.className = 'primary';
  confirm.setAttribute('aria-describedby', decision.id);
  dialog.append(header, contents, footer);
  document.body.append(dialog);
  dialog.oncancel = event => {
    event.preventDefault();
    close();
  };

  let pending, selected;
  function clearChoice() {
    selected = null;
    confirm.disabled = true;
    decision.textContent = 'No match selected';
  }
  function close() {
    pending = null;
    clearChoice();
    modal.close();
    contents.replaceChildren();
    navigation.replaceChildren();
  }

  function show(target, quote, selection, text, source) {
    pending = target;
    const size = encoder.encode(quote).length;
    const quoted = element('div', '', 'placement-quote');
    quoted.append(element('p', 'Quote to match'), element('blockquote', excerpt(quote), 'review-body'));
    const previous = [];
    function render(cursor) {
      // A choice is valid only on the page where its evidence is visible.
      clearChoice();
      const {page, next} = matches(text, quote, cursor);
      const first = previous.length * pageSize + 1;
      const last = first + page.length - 1;
      const count = first === 1 && !next ? (last === 1 ? 'One exact match' : `${last} exact matches`) :
        (first === last ? `Match ${first}` : `Matches ${first}–${last}`) + (next ? ' · More available' : ` of ${last}`);
      const preselected = !previous.length && selection;
      const status = element('p', page.length ? `${count}. Check the context before attaching.` : preselected ?
        'No exact matches. Review your current selection or select a passage in the document.' :
        'No exact matches. Choose a replacement passage in the document.');
      status.setAttribute('role', 'status');
      status.tabIndex = -1;
      contents.replaceChildren(status, quoted);
      const details = element('details', '', 'selection-details');
      details.append(element('summary', 'Source details'), element('p', `Revision ${target.revision}`));
      const choices = element('fieldset');
      const evidence = element('div', '', 'placement-evidence');
      choices.append(element('legend', 'Compare surrounding source'), evidence);

      function choice(label, start, end, value) {
        const row = element('label', '', 'placement-choice');
        const input = element('input');
        input.type = 'radio';
        input.name = 'placement-choice';
        const sourceOnly = !hasRenderedText(start, end);
        const choiceName = sourceOnly ? `${label} (source only)` : label;
        const name = element('span', choiceName, 'placement-choice-name');
        name.id = `placement-choice-${evidence.childElementCount}`;
        const location = position(start);
        const metadata = element('span', sourceOnly ? `${location} · Source only; no highlight in the document` : location,
          'placement-location');
        metadata.id = `${name.id}-location`;
        input.setAttribute('aria-labelledby', name.id);
        input.onchange = () => {
          selected = {start, quote: value};
          confirm.disabled = false;
          decision.textContent = `${label} · ${sourceOnly ? 'No document highlight' : 'Restores highlight'}`;
        };

        let left = Math.max(0, start - 72), right = Math.min(source.length, end + 72);
        while ((source[left] & 0xc0) === 0x80) left++;
        while ((source[right] & 0xc0) === 0x80) right--;
        const context = element('span', '', 'review-body');
        context.id = `${name.id}-context`;
        context.append(left ? '…' : '', decoder.decode(source.subarray(left, start)),
          element('mark', excerpt(value)), decoder.decode(source.subarray(end, right)), right < source.length ? '…' : '');
        input.setAttribute('aria-describedby', `${metadata.id} ${context.id}`);
        const proof = element('span');
        proof.append(name, metadata, context);
        row.append(input, proof);
        evidence.append(row);
        details.append(element('p', `${label}: UTF-8 bytes [${start}, ${end})`));
      }
      if (preselected) {
        choice('Current selection', selection.start, selection.start + encoder.encode(selection.quote).length, selection.quote);
      }
      page.forEach((start, i) => choice(`Match ${first + i}`, start, start + size, quote));
      footer.hidden = !evidence.childElementCount;
      if (!footer.hidden) contents.append(choices);
      contents.append(details);
      button(contents, 'Select a passage', () => {
        close();
        select(target);
      }).classList.toggle('primary', footer.hidden);
      navigation.replaceChildren();
      if (previous.length) button(navigation, 'Previous matches', () => render(previous.pop()));
      if (next) button(navigation, 'Next matches', () => {
        previous.push(cursor);
        render(next);
      });
      contents.scrollTop = 0;
      if (dialog.open) status.focus({preventScroll: true});
    }
    render({index: 0, start: 0});
    modal.show();
  }

  return {show, close, get target() { return pending; }};
}
