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
  if (outline.selectedIndex > 0) jump(headings[outline.value]);
  outline.selectedIndex = 0;
};

if ($('#filter')) browse();

function browse() {
  const cards = Array.from(document.querySelectorAll('#threads .card'));
  const marks = Array.from(document.querySelectorAll('#document mark[data-thread]'));
  const filter = $('#filter');
  let current, visible = cards;

  // Only projectable cards carry offsets. Projection split every overlap at
  // its endpoints, so a piece may belong to several such cards.
  const covers = (card, mark) => card.dataset.start !== undefined &&
    Number(card.dataset.start) <= Number(mark.dataset.offset) &&
    Number(mark.dataset.offset) < Number(card.dataset.end);

  function select(card) {
    current?.removeAttribute('aria-current');
    current = card;
    current?.setAttribute('aria-current', 'true');
    let last;
    for (const mark of marks) {
      if (mark.classList.toggle('active', !!card && covers(card, mark))) last = mark;
    }
    if (card) openDiagramSources($('#document'), source => source.querySelector('mark.active'));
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

  for (const card of cards) {
    const button = card.querySelector('.jump');
    if (!button) continue;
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
      first.focus({preventScroll: true});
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
    mark.tabIndex = 0;
    mark.setAttribute('role', 'button');
    mark.title = 'Show discussion';
  }
  $('#document').onclick = event => {
    const mark = event.target.closest('mark[data-thread]');
    if (!mark) return;
    let matches = visible.filter(card => covers(card, mark));
    if (!matches.length) {
      filter.value = 'all';
      applyFilter();
      matches = cards.filter(card => covers(card, mark));
    }
    select(matches[(matches.indexOf(current) + 1) % matches.length]);
    jump(current);
  };
  $('#document').onkeydown = event => {
    if (event.target.matches('mark[data-thread]') && (event.key === 'Enter' || event.key === ' ')) {
      event.preventDefault();
      event.target.click();
    }
  };
}
