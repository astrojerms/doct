// Shared by the live reader and the standalone page. The initial drawing and
// source disclosure work without script. Zoom only changes the SVG viewport.
function prepareDiagrams(article) {
  for (const svg of article.querySelectorAll('.diagram-view > svg.diagram')) {
    const view = svg.parentElement;
    const width = svg.width.baseVal.value;
    const height = svg.height.baseVal.value;
    const controls = document.createElement('div');
    controls.className = 'diagram-zoom';
    controls.setAttribute('role', 'group');
    controls.setAttribute('aria-label', 'Diagram zoom');
    let zoom = 100;
    function resize(percent) {
      if (percent < 50 || percent > 200 || percent === zoom) return;
      const factor = percent / zoom;
      // Keep the same point under the center when examining a large diagram.
      const left = (view.scrollLeft + view.clientWidth / 2) * factor - view.clientWidth / 2;
      const top = (view.scrollTop + view.clientHeight / 2) * factor - view.clientHeight / 2;
      zoom = percent;
      svg.setAttribute('width', width * zoom / 100);
      svg.setAttribute('height', height * zoom / 100);
      view.scrollTo(left, top);
      reset.textContent = `${zoom}%`;
      reset.setAttribute('aria-label', `Reset zoom, currently ${zoom}%`);
      smaller.setAttribute('aria-disabled', zoom === 50);
      larger.setAttribute('aria-disabled', zoom === 200);
    }
    function button(label, text, action) {
      const button = document.createElement('button');
      button.type = 'button';
      button.title = label;
      button.setAttribute('aria-label', label);
      button.textContent = text;
      button.onclick = action;
      controls.append(button);
      return button;
    }
    const smaller = button('Zoom out', '−', () => resize(zoom - 25));
    const reset = button('Reset zoom', '100%', () => resize(100));
    reset.setAttribute('aria-live', 'polite');
    const larger = button('Zoom in', '+', () => resize(zoom + 25));
    view.before(controls);
  }
}

// The background is opaque. Insert a single hit layer above it but below
// every drawing group, so a wide hit stroke never steals a painted crossing.
const hitMembers = new WeakMap();
function prepareHits(svg) {
  if (svg.querySelector('.artifact-hit')) return;
  const strokes = svg.querySelectorAll('g[data-element]:not([data-node]) > :is(line, polyline)');
  if (!strokes.length) return;
  const layer = document.createElementNS(svg.namespaceURI, 'g');
  layer.setAttribute('aria-hidden', 'true');
  for (const stroke of strokes) {
    const hit = stroke.cloneNode(false);
    hit.classList.add('artifact-hit');
    hitMembers.set(hit, stroke.parentElement);
    layer.append(hit);
  }
  layer.onpointerover = layer.onpointerout = event => {
    const member = hitMembers.get(event.target);
    const over = event.type === 'pointerover';
    if (over) event.target.style.cursor = getComputedStyle(member).cursor;
    member.classList.toggle('artifact-hover', over);
  };
  svg.querySelector('g').before(layer);
}

function closestArtifact(target, selector) {
  return (hitMembers.get(target) || target).closest(selector);
}

// These hooks identify geometry only within this rendering. Semantic identity
// and eligibility come from the inventory (or the placed export), not the DOM.
function prepareArtifacts(article) {
  const hosts = new Map();
  for (const block of article.querySelectorAll('[data-artifact-start]')) {
    const start = block.dataset.artifactStart;
    // A table without a leading pipe can start with an image in its first
    // header cell. Both objects then begin at the exact same byte.
    hosts.set(block.matches('.document-image') ? `image:${start}` : start, block);
    if (!block.matches('.document-diagram')) continue;
    const svg = block.querySelector('.diagram-view > svg.diagram');
    const preview = svg || block.querySelector('.technical-view');
    if (!preview) continue;
    if (svg) prepareHits(svg);
    for (const member of preview.querySelectorAll('[data-element]')) {
      hosts.set(`${start}:${member.dataset.element}`, member);
    }
  }
  for (const block of article.querySelectorAll('[data-doct-html-artifact-start]')) {
    hosts.set(`html:${block.dataset.doctHtmlArtifactStart}`, block);
  }
  return (start, index, kind) => {
    if (kind?.startsWith('html-')) return hosts.get(`html:${start}`);
    if (kind === 'image') return hosts.get(`image:${start}`);
    return hosts.get(index == null ? String(start) : `${start}:${index}`);
  };
}

// Focus the member or its native discussion control. For a routed connection,
// the center of its bounds can be far from any painted stroke.
function showArtifact(host, control = host) {
  if (!control.hasAttribute('tabindex')) control.setAttribute('tabindex', '-1');
  control.focus({preventScroll: true});
  let target = host;
  if (host.matches('g[data-participant]')) {
    target = host.querySelector('rect');
  } else if (host.matches('g[data-edge], g[data-event]')) {
    target = host.querySelector('polygon');
    if (!target) {
      // Open connections have no arrowhead. Center the destination in the
      // diagram's own scroll port, using the current SVG zoom.
      const stroke = host.querySelector('line, polyline');
      const tip = stroke.getPointAtLength(stroke.getTotalLength()).matrixTransform(stroke.getScreenCTM());
      target = host.ownerSVGElement.parentElement;
      const box = target.getBoundingClientRect();
      target.scrollBy(tip.x - box.left - box.width / 2, tip.y - box.top - box.height / 2);
    }
  }
  target.scrollIntoView({block: host.hasAttribute('data-artifact-start') ? 'start' : 'center', inline: 'center'});
}

function positionRegion(mark, {x, y, width, height}) {
  mark.style.left = `${x / 100}%`;
  mark.style.top = `${y / 100}%`;
  mark.style.width = `${width / 100}%`;
  mark.style.height = `${height / 100}%`;
}

// Reuse one painted rectangle for every thread on the exact same region.
const regionMarks = new WeakMap();
function artifactMark(host, target, active = false) {
  if (!host) return null;
  let mark = host;
  if (target.kind === 'region') {
    const plane = host.querySelector('.image-plane');
    if (!plane) return null;
    if (!regionMarks.has(plane)) regionMarks.set(plane, new Map());
    const marks = regionMarks.get(plane);
    const {x, y, width, height} = target.rect;
    const key = `${x},${y},${width},${height}`;
    mark = marks.get(key);
    if (!mark) {
      mark = document.createElement('span');
      mark.className = 'region-mark';
      mark.dataset.rect = key;
      positionRegion(mark, target.rect);
      plane.append(mark);
      marks.set(key, mark);
    }
  }
  if (!mark.hasAttribute('tabindex')) mark.setAttribute('tabindex', '-1');
  mark.classList.add('artifact-mark');
  if (active) mark.classList.add('artifact-active');
  return mark;
}

function removeArtifactMark(mark) {
  if (mark.classList.contains('region-mark')) {
    regionMarks.get(mark.parentNode).delete(mark.dataset.rect);
    mark.remove();
  } else {
    mark.classList.remove('artifact-mark', 'artifact-active', 'artifact-draft');
  }
}

function revealHTMLAncestors(node) {
  const closed = 'details[data-doct-disclosure]:not([open])';
  for (let details = node.parentElement?.closest(closed); details; details = details.parentElement.closest(closed)) {
    details.open = true;
  }
}

// Projecting marks must not open every preview's source disclosure. Only
// reveal source on navigation or recovery, before measuring the passage.
function openDiagramSources(root, covered) {
  for (const source of root.querySelectorAll('.document-diagram details:not([open])')) {
    if (covered(source)) source.open = true;
  }
}

function revealSource(range) {
  const start = range.startContainer.parentElement;
  // Both endpoints are mapped text. A passage can be inside one disclosure
  // or cross several, including whole diagrams between paragraphs.
  const root = range.startContainer === range.endContainer ? start : range.commonAncestorContainer;
  const source = root.closest('.document-diagram details');
  if (source) source.open = true;
  else if (root !== start) openDiagramSources(root, details => range.intersectsNode(details));
  return start.closest('.table-view, pre[tabindex]');
}

// Only the first mapped line belongs in the scroll target. Walk its text runs
// rather than including boxes for intervening images, controls or later blocks.
function revealLine(range, first) {
  const start = range.startContainer?.parentElement;
  const scroller = start?.closest('.table-view, pre[tabindex]') || start?.closest('table');
  if (!scroller || scroller.scrollWidth <= scroller.clientWidth) return;
  const width = scroller.clientWidth;
  const edge = scroller.getBoundingClientRect().left + scroller.clientLeft;
  const middle = (first.top + first.bottom) / 2;
  let left = first.left, right = first.right;
  const walker = document.createTreeWalker(scroller, NodeFilter.SHOW_TEXT);
  walker.currentNode = range.startContainer;
  const part = new Range();
  line: for (let node = walker.currentNode; node; node = walker.nextNode()) {
    if (!node.parentElement.matches('span[data-start], mark.active')) continue;
    part.setStart(node, node === range.startContainer ? range.startOffset : 0);
    part.setEnd(node, node === range.endContainer ? range.endOffset : node.length);
    for (const rect of part.getClientRects()) {
      if (rect.top >= middle || rect.bottom <= middle) break line;
      left = Math.min(left, rect.left);
      right = Math.max(right, rect.right);
      if (right - left > width) {
        // An oversized line cannot be centered without losing its first word.
        scroller.scrollLeft += Math.floor(first.left - edge);
        return;
      }
    }
    if (node === range.endContainer) break;
  }
  if (left < edge || right > edge + width) {
    scroller.scrollLeft += (left + right - width) / 2 - edge;
  }
}
