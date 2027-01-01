const $ = selector => document.querySelector(selector);
const article = $('#document');
const opener = $('#artifacts');
const dialog = $('#artifact-picker');
const query = $('#artifact-query');
const list = $('#artifact-list');
const form = $('#region-form');
const preview = $('#region-preview');
const dimensions = ['x', 'y', 'width', 'height'];
const items = new Map();
const encoder = new TextEncoder();
const htmlKinds = new Map([
  ['html-figure', {tag: 'figure', label: 'figure'}],
  ['html-table', {tag: 'table', label: 'table'}],
  ['html-code', {tag: 'pre', label: 'code block'}],
]);
const htmlStart = 'data-doct-html-artifact-start';

// The current statement is a bounded preview for the attached range.
// Never substitute the original selection when current evidence is absent.
export function artifactStatement({anchor, location, current_quote}, excerpt) {
  const attached = location.state === 'attached';
  if (attached && current_quote === anchor.quote) return `Current source: ${excerpt(current_quote)}`;
  const original = `Original source: ${excerpt(anchor.quote)}`;
  if (!attached) return original;
  const current = current_quote ? `Current source: ${excerpt(current_quote)}` : 'Current source unavailable';
  return `${current} · ${original}`;
}

export function originalSourceRange({start, quote, revision}) {
  const end = start + encoder.encode(quote).length;
  return `Original revision ${revision} · UTF-8 bytes ${start}–${end} (end exclusive)`;
}

export function targetLabel(target, compact = false) {
  const {kind, artifact, element, image, rect} = target;
  const label = htmlKinds.get(artifact.kind)?.label ?? artifact.kind;
  const parent = compact && artifact.key.startsWith('sha256:') ? label : `${label} ${artifact.key}`;
  if (kind === 'artifact') return `Whole ${parent}`;
  if (compact && kind === 'edge' && !element.startsWith('id:')) {
    // Different segments can share a statement and both endpoints. Use
    // the exact connection's description, never another edge's label.
    const connection = items.get(identity(target))?.description ??
      element.replace(/@sha256:[0-9a-f]{64}$/, '').replace('->', ' to ');
    return `${parent} · edge ${connection}`;
  }
  if (kind !== 'region') return `${parent} · ${kind.replaceAll('-', ' ')} ${element}`;
  const bounds = dimensions.map(key => `${key}=${rect[key]}`).join(' ');
  return `${parent} · region ${bounds} · ${image.path}` + (compact ? '' : ` · SHA-256 ${image.sha256}`);
}

function validRect({x, y, width, height}) {
  return Number.isInteger(x) && Number.isInteger(y) && Number.isInteger(width) && Number.isInteger(height) &&
    x >= 0 && y >= 0 && width > 0 && height > 0 && x + width <= 10000 && y + height <= 10000;
}

function fields(value, names) {
  return value && typeof value === 'object' && !Array.isArray(value) &&
    Object.keys(value).length === names.length && names.every(name => Object.hasOwn(value, name));
}

// Regions share the image reference's source, not its placement evidence.
function identity({kind, artifact, element}) {
  return JSON.stringify([artifact.kind, artifact.key, kind === 'region' ? 'artifact' : kind, element]);
}

function regionOverlay() {
  const overlay = document.createElement('span');
  overlay.className = 'region-mark artifact-draft';
  return overlay;
}

export function createArtifacts({room, canSelect, choose, visit, notify}) {
  const modal = room.modal(dialog);
  const hosts = new Map(), hits = new Map(), htmlControls = new Map();
  let binding, entries, mode, drag, image, overlapping;
  let marked = new Map();
  let discussionControl, discussionHost;

  // A saved draft is untrusted. Accept exactly a currently available selection,
  // and return inventory values rather than copying fields from storage.
  function choice(target) {
    const parent = target?.artifact;
    if (!fields(parent, ['kind', 'key']) || typeof parent.kind !== 'string' || typeof parent.key !== 'string') return null;
    const {kind, element, rect, image} = target;
    if (kind === 'region') {
      if (!fields(target, ['kind', 'artifact', 'image', 'rect']) || !fields(image, ['path', 'sha256']) ||
          !fields(rect, dimensions) || !validRect(rect)) return null;
    } else if (kind === 'artifact') {
      if (!fields(target, ['kind', 'artifact'])) return null;
    } else if (typeof kind !== 'string' || typeof element !== 'string' || !fields(target, ['kind', 'artifact', 'element'])) return null;
    const item = items.get(identity(target));
    if (!item) return null;
    const {start, end, description} = item;
    if (kind !== 'region') return {target: item.target, start, end, description};
    if (!item.image || image.path !== item.image.path || image.sha256 !== item.image.sha256) return null;
    const region = {kind, artifact: item.target.artifact, image: item.image, rect: {...rect}};
    return {target: region, start, end, description};
  }

  function close() {
    modal.close();
    list.replaceChildren();
    preview.replaceChildren();
    query.value = $('#artifact-count').textContent = $('#region-title').textContent = $('#region-error').textContent = '';
    form.reset();
    image = null;
    overlapping = false;
  }
  dialog.querySelector('header button').onclick = close;
  dialog.oncancel = event => {
    event.preventDefault();
    close();
  };
  dialog.onkeydown = event => {
    if (event.key === 'Escape' && !event.isComposing) {
      event.preventDefault();
      close();
    }
  };

  function select(target) {
    const selection = choice(target);
    if (!selection) return;
    if (dialog.open) close();
    if (canSelect()) choose(selection);
    else {
      const host = hosts.get(items.get(identity(target)));
      if (host) showTarget(host);
    }
  }

  function addHTMLControls(host, {label}, target) {
    const actions = document.createElement('div');
    actions.className = 'html-artifact-actions';
    const comment = document.createElement('button');
    comment.type = 'button';
    comment.setAttribute('aria-description', target.artifact.key.slice(3));
    comment.onclick = () => {
      if (!canSelect()) return;
      comment.focus({preventScroll: true});
      select(target);
    };
    const discussion = document.createElement('button');
    discussion.type = 'button';
    discussion.textContent = `Open ${label} discussion`;
    discussion.setAttribute('aria-description', target.artifact.key.slice(3));
    discussion.onclick = () => {
      const matches = marked.get(host);
      if (!matches?.length) return;
      discussion.focus({preventScroll: true});
      openDiscussions(matches);
    };
    actions.append(comment, discussion);
    host.after(actions);
    const controls = {actions, comment, discussion, label};
    htmlControls.set(host, controls);
    updateHTMLControls(host, controls);
  }

  function updateHTMLControls(host, {actions, comment, discussion, label}) {
    comment.hidden = !mode;
    if (mode) {
      const text = mode === 'replace' ? `Use ${label} as target` : `Comment on ${label}`;
      if (comment.textContent !== text) comment.textContent = text;
    }
    discussion.hidden = !marked.get(host)?.length;
    actions.hidden = comment.hidden && discussion.hidden;
  }

  function htmlHost(thread) {
    const {target, location} = thread;
    if (target.kind !== 'artifact' || !htmlKinds.has(target.artifact.kind) || location.state !== 'attached') return;
    const item = items.get(identity(target));
    if (item && item.start === location.start && item.end === location.end) return hosts.get(item);
  }

  function option(kind, title, description, run) {
    const button = document.createElement('button');
    button.dataset.kind = kind;
    button.textContent = title;
    const detail = document.createElement('bdi');
    detail.textContent = description;
    button.append(detail);
    if (run) button.onclick = run;
    else button.disabled = true;
    list.append(button);
  }

  function filter() {
    const text = query.value.trim().toLowerCase();
    let count = 0;
    for (const button of list.children) {
      button.hidden = !!text && !button.textContent.toLowerCase().includes(text);
      if (!button.hidden) count++;
    }
    $('#artifact-count').textContent = count ? `${count} result${count === 1 ? '' : 's'}` : 'No matching targets';
  }
  query.oninput = filter;
  $('#artifact-browser').onkeydown = event => {
    if (event.isComposing) return;
    if (event.key === 'Enter' && event.target === query) {
      event.preventDefault();
      if (!event.repeat) list.querySelector('button:enabled:not([hidden])')?.click();
    } else if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
      event.preventDefault();
      const choices = [query, ...list.querySelectorAll('button:enabled:not([hidden])')];
      const next = choices.indexOf(event.target) + (event.key === 'ArrowDown' ? 1 : -1);
      choices[(next + choices.length) % choices.length].focus();
    }
  };

  function browse(title, help) {
    $('#artifact-title').textContent = title;
    $('#artifact-help').textContent = help;
    $('#artifact-browser').hidden = false;
    form.hidden = true;
    filter();
    modal.show();
    query.focus();
    dialog.scrollTop = 0;
  }

  opener.onclick = () => {
    opener.focus({preventScroll: true});
    const action = mode === 'replace' ? 'Use target' : mode ? 'Comment on' : 'Show';
    function add(entry, item) {
      const {target, description, start, end, reason} = item;
      const kind = entry === item ? 'artifact' : item.kind;
      const name = `${entry.kind} ${entry.key}`;
      const label = kind === 'artifact' ? `whole ${name}` : `${name} · ${kind.replaceAll('-', ' ')} ${item.key}`;
      let detail = `${description} · bytes ${start}–${end}`;
      if (entry === item && entry.preview_reason) detail += ` · Source only: ${entry.preview_reason}`;
      if (item.image) detail += ` · ${item.image.path} · SHA-256 ${item.image.sha256}`;
      else if (item.kind === 'image' && target) detail += ' · No verified image for regions';
      if (!target) return option(kind, label, `${detail} · Unavailable: ${reason}`);
      const available = mode || hosts.has(item);
      option(kind, `${action} ${label}`, detail, available ? () => select(target) : null);
      if (entry === item && entry.image && mode) {
        option('region', `${action} region · ${name}`, `${description} · ${entry.image.path}`, () => editRegion(entry));
      }
    }
    for (const entry of entries) {
      add(entry, entry);
      for (const item of entry.elements || []) add(entry, item);
    }
    browse('Artifacts', mode ? 'Choose a target here, select a preview item in the document or drag across a granted image.' :
      'Select a target to find it in the document.');
  };

  function editRegion(entry, rect) {
    image = entry;
    $('#artifact-browser').hidden = true;
    form.hidden = false;
    $('#artifact-title').textContent = 'Image region';
    $('#region-title').textContent = `${entry.key} · ${entry.image.path}`;
    const img = hosts.get(entry)?.querySelector('.image-plane img');
    if (img) preview.replaceChildren(img.cloneNode(false), regionOverlay());
    for (const key of dimensions) form.elements[key].value = rect?.[key] ?? '';
    updatePreview();
    if (!dialog.open) modal.show();
    form.elements.x.focus();
  }

  function updatePreview() {
    const rect = {};
    for (const key of dimensions) rect[key] = form.elements[key].valueAsNumber;
    const valid = validRect(rect);
    const overlay = preview.lastElementChild;
    if (overlay) {
      overlay.hidden = !valid;
      if (valid) positionRegion(overlay, rect);
    }
    $('#region-error').textContent = '';
    return valid ? rect : null;
  }
  form.oninput = updatePreview;
  form.onsubmit = event => {
    event.preventDefault();
    const rect = updatePreview();
    if (!rect) {
      $('#region-error').textContent = 'Keep the entire region inside the image.';
      return;
    }
    select({kind: 'region', artifact: image.target.artifact, image: image.image, rect});
  };

  function point(event, img) {
    const {left, top, width, height} = img.getBoundingClientRect();
    const x = (event.clientX - left) / width, y = (event.clientY - top) / height;
    if (x >= 0 && x <= 1 && y >= 0 && y <= 1) return {x: Math.round(x * 10000), y: Math.round(y * 10000)};
  }

  function cancelDrag() {
    if (!drag) return;
    drag.overlay.remove();
    drag = null;
  }

  let dragged = false;
  article.addEventListener('pointerdown', event => {
    if (!event.isPrimary || event.button !== 0) return;
    dragged = false;
    const img = event.target;
    if (!canSelect() || !img.matches('.image-plane img')) return;
    const entry = hits.get(img.closest('[data-artifact-start]'));
    const start = point(event, img);
    if (!entry?.image || !start) return;
    event.preventDefault();
    img.setPointerCapture(event.pointerId);
    drag = {img, entry, start, id: event.pointerId, overlay: regionOverlay()};
    drag.overlay.hidden = true;
    img.parentNode.append(drag.overlay);
  });
  article.addEventListener('lostpointercapture', event => {
    if (drag?.id === event.pointerId) cancelDrag();
  });
  function draw(event) {
    if (drag?.id !== event.pointerId) return;
    const {start, img, overlay, entry} = drag;
    const end = point(event, img);
    const rect = end && {x: Math.min(start.x, end.x), y: Math.min(start.y, end.y),
      width: Math.abs(start.x - end.x), height: Math.abs(start.y - end.y)};
    dragged ||= !end || rect.width > 0 || rect.height > 0;
    if (event.type === 'pointerup') {
      cancelDrag();
      if (!dragged) return;
      if (!rect || !validRect(rect)) return notify('Drag a rectangle entirely inside the image.');
      editRegion(entry, rect);
    } else {
      overlay.hidden = !rect || !validRect(rect);
      if (!overlay.hidden) positionRegion(overlay, rect);
    }
  }
  article.addEventListener('pointermove', draw);
  article.addEventListener('pointerup', draw);

  article.addEventListener('click', event => {
    // The first click of a double click on code or table text must not move
    // focus away from the word, even when the whole block has a discussion.
    if (event.defaultPrevented || dragged || !getSelection().isCollapsed ||
        event.target.closest('button, summary, details, a[href], span[data-start]')) return;
    const host = closestArtifact(event.target, '[data-element], [data-artifact-start]');
    const item = hits.get(host);
    if (!item) return;
    const matches = [...(marked.get(host) || [])];
    if (item.image) {
      for (const region of host.querySelectorAll('.region-mark.artifact-mark')) {
        const box = region.getBoundingClientRect();
        if (event.clientX >= box.left && event.clientX < box.right && event.clientY >= box.top && event.clientY < box.bottom) {
          matches.push(...marked.get(region));
        }
      }
    }
    if (!matches.length) {
      if (!canSelect() || !(host.hasAttribute('data-element') || event.target.matches('img, figcaption'))) return;
      if (mode === 'replace') {
        option(item.target.kind, `Use target · ${targetLabel(item.target)}`, item.description, () => select(item.target));
        browse('Change target', 'Keep your comment and use this target instead?');
      } else select(item.target);
      return;
    }
    event.preventDefault();
    if (matches.length > 1) controlFor(host)?.focus({preventScroll: true});
    openDiscussions(matches);
  });

  function clearDiscussionControl() {
    discussionHost?.classList.remove('artifact-discussion-focus');
    discussionControl?.remove();
    discussionControl = discussionHost = null;
  }

  function controlFor(host) {
    if (!host?.matches('.document-technical [data-element]') || !marked.get(host)?.length) return;
    if (discussionHost === host) return discussionControl;
    clearDiscussionControl();

    // Keep the action outside the SVG image and the technical member's
    // semantics. The member itself paints the focus cue.
    const control = document.createElement('button');
    control.type = 'button';
    control.tabIndex = -1;
    control.className = 'artifact-discussion-control';
    control.setAttribute('aria-label', `Open discussion for ${hits.get(host).description}`);
    control.onfocus = () => host.classList.add('artifact-discussion-focus');
    control.onblur = () => host.classList.remove('artifact-discussion-focus');
    control.onclick = () => {
      control.focus({preventScroll: true});
      openDiscussions(marked.get(host));
    };
    host.closest('.diagram-view, .technical-view').prepend(control);
    discussionHost = host;
    discussionControl = control;
    return control;
  }

  function showTarget(host) {
    if (htmlControls.has(host)) {
      revealHTMLAncestors(host);
      host.tabIndex = -1;
      host.focus({preventScroll: true});
      host.scrollIntoView({block: 'start', inline: 'nearest'});
    } else showArtifact(host, controlFor(host));
  }

  function openDiscussions(matches) {
    if (matches.length === 1) return visit(matches[0].id);
    overlapping = true;
    for (const {id, target, status, messages} of matches) {
      const opener = messages[0];
      const excerpt = opener && !opener.deleted ? `${opener.body.slice(0, 120)} · ` : '';
      option(target.kind, targetLabel(target), `${excerpt}${status} · ${id}`, () => {
        close();
        visit(id);
      });
    }
    browse('Overlapping discussions', 'Choose a discussion to open.');
  }

  function mark(threads, activeID, draftTarget) {
    if (overlapping) close();
    const previous = marked;
    marked = new Map();
    const hostFor = target => hosts.get(items.get(identity(target)));
    function paint(target, host) {
      const node = artifactMark(host, target);
      if (node && !marked.has(node)) marked.set(node, []);
      return node;
    }
    let active;
    for (const thread of threads) {
      if (!thread.target) continue;
      const {target} = thread;
      const node = paint(target, htmlKinds.has(target.artifact.kind) ? htmlHost(thread) : hostFor(target));
      if (!node) continue;
      marked.get(node).push(thread);
      if (thread.id === activeID) active = node;
    }
    const draft = draftTarget && paint(draftTarget, hostFor(draftTarget));
    for (const [node, matches] of marked) {
      node.classList.toggle('artifact-mark', !!matches.length);
      node.classList.toggle('artifact-active', node === active);
      node.classList.toggle('artifact-draft', node === draft);
      if (matches.length && node.matches('.document-technical [data-element]')) node.removeAttribute('tabindex');
      if (!!matches.length !== !!previous.get(node)?.length && htmlControls.has(node)) {
        updateHTMLControls(node, htmlControls.get(node));
      }
    }
    if (discussionHost && !marked.get(discussionHost)?.length) clearDiscussionControl();
    for (const node of previous.keys()) {
      if (marked.has(node)) continue;
      removeArtifactMark(node);
      if (htmlControls.has(node)) updateHTMLControls(node, htmlControls.get(node));
    }
  }

  function reveal(thread) {
    if (thread.location && htmlKinds.has(thread.target?.artifact.kind)) {
      const host = htmlHost(thread);
      if (!host) return false;
      showTarget(host);
      return true;
    }
    for (const [node, matches] of marked) {
      if (thread.id ? matches.some(match => match.id === thread.id) : node.classList.contains('artifact-draft')) {
        showTarget(node);
        return true;
      }
    }
    return false;
  }

  function sync() {
    if (!binding) return;
    const next = canSelect();
    if (next === mode) return;
    if (dialog.open) close();
    cancelDrag();
    mode = next;
    article.classList.toggle('can-pick-artifacts', !!mode);
    for (const [host, controls] of htmlControls) updateHTMLControls(host, controls);
  }

  function clear() {
    if (dialog.open) close();
    clearDiscussionControl();
    cancelDrag();
    for (const node of marked.keys()) removeArtifactMark(node);
    marked.clear();
    for (const {actions} of htmlControls.values()) actions.remove();
    htmlControls.clear();
    hits.clear();
    items.clear();
    hosts.clear();
    article.classList.remove('can-pick-artifacts');
    binding = entries = mode = null;
    opener.hidden = true;
  }

  function render(view) {
    const current = JSON.stringify([view.instance, view.path, view.document_id, view.revision]);
    if (current !== binding) {
      if (dialog.open || drag) notify('Document changed. Choose an artifact again.');
      dragged = true;
      clear();
      binding = current;
      const inventory = view.artifacts || [];
      const hasHTML = inventory.some(entry => htmlKinds.has(entry.kind));
      entries = hasHTML ? inventory.filter(entry => !htmlKinds.has(entry.kind)) : inventory;
      opener.hidden = !entries.length;
      const lookup = entries.length && prepareArtifacts(article);
      let htmlHosts;
      if (hasHTML) {
        // Match the server's admitted source offsets to renderer-owned
        // nodes. Authored IDs and marker attributes never select a host.
        htmlHosts = new Map();
        for (const host of article.querySelectorAll(`[${htmlStart}]`)) {
          const start = host.getAttribute(htmlStart);
          htmlHosts.set(start, htmlHosts.has(start) ? null : host);
        }
      }
      function add(item, host) {
        if (!item.target) return;
        items.set(identity(item.target), item);
        if (!host) return;
        hits.set(host, item);
        hosts.set(item, host);
        if (item.image || item.target.element) host.classList.add('artifact-choice');
      }
      for (const entry of inventory) {
        const html = htmlKinds.get(entry.kind);
        if (html) {
          const {target} = entry;
          const host = htmlHosts.get(String(entry.start));
          if (target?.kind !== 'artifact' || target.artifact.kind !== entry.kind || host?.localName !== html.tag) continue;
          items.set(identity(target), entry);
          hosts.set(entry, host);
          addHTMLControls(host, html, target);
        } else {
          add(entry, lookup(entry.start, null, entry.kind));
          entry.elements?.forEach((item, index) => add(item, lookup(entry.start, index, entry.kind)));
        }
      }
    }
    sync();
  }

  return {render, mark, reveal, sync, choice, clear, hasHTMLTarget: thread => !!htmlHost(thread)};
}
