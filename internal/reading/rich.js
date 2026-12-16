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

// Projecting marks must not open every disclosure. Only reveal the source
// on navigation or recovery, before focusing or measuring the passage.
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
