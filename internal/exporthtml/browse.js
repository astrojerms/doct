const $ = selector => document.querySelector(selector);
prepareDiagrams($('#document'));

function jump(target) {
  target.focus({preventScroll: true});
  target.scrollIntoView({block: 'start', inline: 'nearest'});
}

const outline = $('#outline');
const headings = document.querySelectorAll('#document :is(h1,h2,h3,h4,h5,h6)');
for (const [index, heading] of headings.entries()) {
  const label = heading.textContent.trim();
  if (!label) continue;
  const option = document.createElement('option');
  option.textContent = '· '.repeat(Number(heading.tagName[1]) - 1) + label;
  heading.tabIndex = -1;
  option.value = index;
  outline.add(option);
}
outline.hidden = outline.length === 1;
outline.onchange = () => {
  if (outline.selectedIndex > 0) {
    const heading = headings[outline.value];
    revealHTMLAncestors(heading);
    jump(heading);
  }
  outline.selectedIndex = 0;
};

if ($('#filter')) browse();

function browse() {
  const cards = Array.from(document.querySelectorAll('#threads .card'));
  const marks = Array.from(document.querySelectorAll('#document mark[data-thread]'));
  const filter = $('#filter');
  const targets = new Map();
  const discussionControls = new Map();
  const technicalMember = '.technical-view [data-element]';
  const nativeSummary = 'details[data-doct-disclosure] > summary:first-of-type';
  let current, lookup, visible = cards;

  // Only projectable cards carry offsets. Projection split every overlap at
  // its endpoints, so a piece may belong to several such cards.
  const covers = (card, mark) => card.dataset.start !== undefined &&
    Number(card.dataset.start) <= Number(mark.dataset.offset) &&
    Number(mark.dataset.offset) < Number(card.dataset.end);

  function select(card) {
    current?.removeAttribute('aria-current');
    targets.get(current)?.classList.remove('artifact-active');
    current = card;
    current?.setAttribute('aria-current', 'true');
    targets.get(card)?.classList.add('artifact-active');
    let last;
    for (const mark of marks) {
      if (mark.classList.toggle('active', !!card && covers(card, mark))) last = mark;
    }
    if (last) openDiagramSources($('#document'), source => source.querySelector('mark.active'));
    return last;
  }

  function applyFilter() {
    const value = filter.value;
    visible = cards.filter(card => {
      card.hidden = value !== 'all' && card.dataset.status !== value && card.dataset.placement !== value;
      return !card.hidden;
    });
    if (current?.hidden) select(null);
    $('#count').textContent = visible.length;
    $('#empty').hidden = visible.length !== 0;
    $('#next').disabled = $('#prev').disabled = !visible.length;
  }
  filter.onchange = applyFilter;
  filter.hidden = $('#next').hidden = $('#prev').hidden = false;

  function move(step) {
    const i = current ? visible.indexOf(current) : step > 0 ? -1 : 0;
    select(visible[(i + step + visible.length) % visible.length]);
    jump(current);
  }
  $('#next').onclick = () => move(1);
  $('#prev').onclick = () => move(-1);

  function linkTarget(card, button) {
    lookup ??= prepareArtifacts($('#document'));
    const { host, member, parent, kind, x, y, width, height } = button.dataset;
    const element = lookup(Number(host), member === undefined ? undefined : Number(member), parent);
    const rect = kind === 'region' ? {
      x: Number(x), y: Number(y), width: Number(width), height: Number(height),
    } : undefined;
    const mark = element && artifactMark(element, { kind, rect });
    if (!mark) {
      button.replaceWith('Target not visible in this rendering');
      return;
    }
    targets.set(card, mark);
    let control = mark;
    if (mark.matches(technicalMember)) {
      control = discussionControls.get(mark);
      if (!control) {
        const memberLabel = card.querySelector('.target-member')?.textContent;
        control = document.createElement('button');
        control.type = 'button';
        control.className = 'technical-discussion';
        control.textContent = 'Show discussion';
        if (memberLabel) control.setAttribute('aria-label', `Show discussion: ${memberLabel}`);
        control.onclick = () => visit(mark);
        // Keep the button out of MathML and payload text, and keep it in
        // the list item when its neighbors are other chart values.
        if (mark.matches('li')) mark.append(control);
        else mark.after(control);
        discussionControls.set(mark, control);
      }
    } else {
      mark.tabIndex = 0;
      mark.setAttribute('title', 'Show discussion');
      mark.setAttribute('aria-keyshortcuts', 'Enter Space');
      if (kind !== 'artifact') {
        const memberLabel = card.querySelector('.target-member')?.textContent;
        mark.setAttribute('role', 'button');
        mark.setAttribute('aria-label', memberLabel ? `Show discussion: ${memberLabel}` : `Show ${kind} discussion`);
        mark.ownerSVGElement?.setAttribute('role', 'group');
      }
    }
    button.hidden = false;
    button.onclick = () => {
      select(card);
      if (kind === 'artifact' && parent.startsWith('html-')) {
        for (let disclosure = mark.closest('details'); disclosure; disclosure = disclosure.parentElement.closest('details')) {
          disclosure.open = true;
        }
      }
      showArtifact(control);
    };
  }

  for (const card of cards) {
    const button = card.querySelector('.jump');
    if (!button) continue;
    if (button.dataset.kind) {
      linkTarget(card, button);
      continue;
    }
    let lo = 0, hi = marks.length;
    while (lo < hi) {
      const mid = Math.floor((lo + hi) / 2);
      if (Number(marks[mid].dataset.offset) < Number(card.dataset.start)) lo = mid + 1;
      else hi = mid;
    }
    const first = marks[lo];
    if (!first || !covers(card, first)) {
      button.replaceWith('Source only · not visible in this rendering');
      continue;
    }
    button.hidden = false;
    button.onclick = () => {
      const last = select(card);
      for (let i = lo; i < marks.length && covers(card, marks[i]); i++) {
        revealHTMLAncestors(marks[i]);
      }
      (first.closest(nativeSummary) || first).focus({preventScroll: true});
      const rect = first.getClientRects()[0];
      if (!rect) return;
      const range = new Range();
      range.setStart(first.firstChild, 0);
      range.setEnd(last.lastChild, last.lastChild.length);
      revealLine(range, rect);
      const top = $('.bar').getBoundingClientRect().bottom;
      if (rect.top < top || rect.bottom > innerHeight) {
        window.scrollBy(0, (rect.top + rect.bottom - top - innerHeight) / 2);
      }
    };
  }

  for (const mark of marks) {
    // Inside a native summary, keep the highlight but leave activation to
    // the disclosure. The discussion is still available in Threads.
    if (mark.closest(nativeSummary)) continue;
    mark.tabIndex = 0;
    mark.setAttribute('role', 'button');
    mark.title = 'Show discussion';
  }
  function visit(mark) {
    const matchesMark = mark.matches('mark[data-thread]')
      ? card => covers(card, mark)
      : card => targets.get(card) === mark;
    let matches = visible.filter(matchesMark);
    if (!matches.length) {
      filter.value = 'all';
      applyFilter();
      matches = cards.filter(matchesMark);
    }
    select(matches[(matches.indexOf(current) + 1) % matches.length]);
    jump(current);
  }
  const selector = 'mark[data-thread][role="button"], .artifact-mark';
  $('#document').onclick = event => {
    const mark = closestArtifact(event.target, selector);
    if (!mark) return;
    // Disclosure and zoom controls own their activation, even inside an
    // annotated object. The rest of an HTML object still opens its discussion.
    if (event.target.closest(`button, ${nativeSummary}`) ||
        (mark.matches('.document-diagram') && event.target.closest('details'))) return;
    visit(mark);
  };
  $('#document').onkeydown = event => {
    if ((event.key === 'Enter' || event.key === ' ') && event.target.matches(selector) &&
        !event.target.matches(technicalMember)) {
      event.preventDefault();
      visit(event.target);
    }
  };
}
