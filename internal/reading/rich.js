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
function revealSource(target) {
  const element = target instanceof Range ? target.startContainer.parentElement : target;
  const source = element.closest('.document-diagram details');
  if (source) source.open = true;
  if (target instanceof Range && target.endContainer !== target.startContainer) {
    revealSource(target.endContainer.parentElement);
  }
  return element.closest('.table-view, pre[tabindex]');
}
