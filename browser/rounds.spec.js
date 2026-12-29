const { expect } = require('@playwright/test');
const { readFileSync, renameSync, writeFileSync } = require('node:fs');
const { join } = require('node:path');
const { test, openLive, painted } = require('./open');
const { button, card, message, change, openActivity } = require('./discussion');

const fixtures = JSON.parse(readFileSync(join(__dirname, '..', 'internal', 'revision', 'testdata', 'inline.json'), 'utf8'));
const panel = page => page.getByRole('region', { name: 'Review pass' });
const baseline = page => page.locator('#round-baseline');
const changes = page => page.getByRole('list', { name: 'Changes since your pass' });

// Select exact characters of one rendered text node (or across two nodes).
async function select(page, from, to) {
  await page.evaluate(([from, to]) => {
    const find = ({ text, occurrence = 0 }) => {
      const walker = document.createTreeWalker(document.querySelector('#document'), NodeFilter.SHOW_TEXT);
      let seen = 0;
      for (let node = walker.nextNode(); node; node = walker.nextNode()) {
        if (node.data.includes(text) && seen++ === occurrence) return node;
      }
      throw new Error(`no text node with ${text}`);
    };
    const range = new Range();
    range.setStart(find(from), from.offset);
    range.setEnd(find(to), to.offset);
    const selection = getSelection();
    selection.removeAllRanges();
    selection.addRange(range);
  }, [from, to]);
}

async function reloadAndOpenPass(page) {
  await page.reload();
  // The first live snapshot reveals the review controls. Enter needs a focusable summary.
  await expect(page.locator('#connection')).toHaveText('Live');
  await page.locator('#round > summary').press('Enter');
  await expect(panel(page)).toBeVisible();
}

async function mark(page) {
  if (!await page.locator('#round').evaluate(node => node.open)) await page.locator('#round > summary').press('Enter');
  await button(panel(page), 'Mark reviewed').click();
  await expect(baseline(page)).toHaveText(/^Baseline: available/);
}

// Drag the current sentence up to (but not including) the period. Let
// Chromium decide which intervening decorations are selected.
async function dragSentence(page) {
  const paragraph = page.locator('#document p');
  await paragraph.scrollIntoViewIfNeeded();
  const { left, right, y } = await paragraph.evaluate(p => {
    const runs = p.querySelectorAll('span[data-start]');
    const last = runs[runs.length - 1].firstChild;
    const range = new Range();
    range.setStart(runs[0].firstChild, 0);
    range.setEnd(last, last.length - 1);
    const rect = range.getBoundingClientRect();
    return { left: rect.left, right: rect.right, y: rect.top + rect.height / 2 };
  });
  await page.mouse.move(left + 1, y);
  await page.mouse.down();
  await page.mouse.move(right - 1, y, { steps: 8 });
  await page.mouse.up();
}

test('inline edits match the shared CLI fixtures', async ({ page, session }) => {
  const url = await session.open('# Plan\n\nShip it.\n');
  // Use actual rendered snapshots, not fixture-provided headings. Exercise
  // the canonical parser on each side, including container and table cases.
  const read = async source => {
    writeFileSync(session.file, source);
    const response = await page.request.get(new URL('/api/document', url).href);
    const snapshot = await response.json();
    expect(snapshot.markdown).toBe(source);
    return snapshot.headings;
  };
  const cases = [];
  for (const fixture of fixtures) {
    const { before, after, sections } = fixture;
    cases.push(sections ? { before, after, left: await read(before), right: await read(after) } : { before, after });
  }
  const results = await page.evaluate(async fixtures => {
    const { inlineEdits, sourceLocations } = await import('/inline.js');
    const encoder = new TextEncoder();
    return fixtures.map(({ before, after, left, right }) => {
      const a = encoder.encode(before), b = encoder.encode(after);
      const forward = inlineEdits(a, b), reverse = inlineEdits(b, a);
      const locations = left && [sourceLocations(a, left)(forward[0].before), sourceLocations(b, right)(forward[0].after)];
      return { forward, reverse, locations };
    });
  }, cases);
  const swap = { added: 'removed', removed: 'added', changed: 'changed' };
  fixtures.forEach(({ name, inline, sections }, i) => {
    if (sections) {
      const titles = sections.map(s => `§ ${s.replace(/\s+/g, ' ')}`).join(', ');
      for (const location of results[i].locations) expect(location, name).toContain(`(${titles})`);
    }
    expect(results[i].forward, name).toEqual(inline);
    expect(results[i].reverse, `reverse: ${name}`).toEqual(inline.map(edit =>
      ({ ...edit, kind: swap[edit.kind], before: edit.after, after: edit.before })));
  });
});

test('narrow a full 16 MiB line in Chromium without indexing every grapheme', async ({ page, session }) => {
  await session.open('Large line comparison.\n');
  const length = 16 << 20;
  const edits = await page.evaluate(async n => {
    const { inlineEdits } = await import('/inline.js');
    const before = new Uint8Array(n).fill(97);
    const after = before.slice();
    after[0] = 98;
    return [inlineEdits(before, after), inlineEdits(before, after.subarray(0, 2))];
  }, length);
  for (const [i, end] of [1, length - 1].entries()) {
    expect(edits[i]).toEqual([{ kind: 'changed', before: { start: 0, end }, after: { start: 0, end: 1 } }]);
  }
});

test('compare a replacement and a final deletion without making removed text selectable', async ({ page, session }) => {
  const { file, cli } = session;
  const requests = [];
  page.on('request', request => requests.push({ url: request.url(), headers: request.headers(), body: request.postData() ?? '' }));
  const url = await session.open('# Plan\n\nShip the old plan today.\n\nMiddle stays.\n\nFinal words stay.');
  const origin = new URL(url).origin;
  await expect(baseline(page)).toHaveText(/^Baseline: missing/);
  await page.locator('#round > summary').press('Enter');
  await expect(page.locator('#round-hint')).toContainText('doct round PATH --as HANDLE');
  await expect(button(panel(page), 'Compare')).toBeDisabled();
  await mark(page);
  // A first write gives the file its review ID. The original page-only
  // pass cannot be saved under that ID even when no source bytes changed.
  cli('init', file);
  await expect(baseline(page)).toHaveText(/^Baseline: missing/);
  await expect(button(panel(page), 'Save pass…')).toBeDisabled();
  await mark(page);
  await expect(page.locator('#round-lifetime')).toHaveText(`Kept for this page only · from ${origin}`);

  writeFileSync(file, '# Plan\n\nShip the new plan today.\n\nMiddle stays.\n');
  await expect(page.locator('#document')).toContainText('new plan');
  await button(panel(page), 'Compare').click();
  await expect(changes(page).getByRole('listitem')).toHaveCount(2);
  const changed = page.locator('#document [data-ghost="changed"]');
  const removed = page.locator('#document [data-ghost="removed"]');
  await expect(changed).toHaveText('Changed fromold');
  await expect(removed).toContainText('Removed');
  await expect(removed).toContainText('Final words stay.');
  // The removed paragraph sits at the end-of-document insertion point.
  expect(await page.locator('#document').evaluate(article => article.lastElementChild.dataset.ghost)).toBe('removed');
  expect(await changed.evaluate(node => node.inert && getComputedStyle(node).userSelect)).toBe('none');
  expect(await painted(page, 'change')).toEqual(['new']);

  // Jump to the exact source of each side, then return to the same change.
  await button(changes(page), 'Source of change 1').click();
  const source = page.getByRole('dialog', { name: 'Source of change 1' });
  await expect(source.locator('#source-before del')).toHaveText('old');
  await expect(source.locator('#source-after ins')).toHaveText('new');
  await expect(source.locator('#source-before-meta')).toContainText('bytes 17–20');
  await button(source, 'Back to change').click();
  await expect(changes(page).locator('[aria-current] ')).toHaveCount(1);
  await expect(page.locator('#changes li[data-change="0"] .change-item')).toBeFocused();
  await button(changes(page), 'Source of change 2').click();
  await expect(page.locator('#source-before del')).toHaveText(/Final words stay\.$/);
  expect(await page.locator('#source-before del').textContent()).toBe('\nFinal words stay.');
  await expect(page.locator('#source-after-meta')).toContainText('insertion point');
  await button(page.getByRole('dialog'), 'Back to change').click();

  // A drag across removed text and current words cannot become a comment.
  await select(page, { text: 'Ship the ', offset: 5 }, { text: 'new plan', offset: 3 });
  await expect(page.locator('#guidance')).toHaveText('Cannot use this selection. Start and end in mapped text.');
  await expect(button(page, 'Comment')).toBeHidden();
  await expect(button(page, 'Highlight')).toBeHidden();

  // Current words select exactly as in the full view.
  await select(page, { text: 'new plan', offset: 0 }, { text: 'new plan', offset: 8 });
  await button(page, 'Comment').click();
  await page.locator('#message').fill('Why new?');
  await button(page, 'Post comment').click();
  await expect(page.locator('#cards .card')).toHaveCount(1);
  const [thread] = cli('threads', file).threads;
  expect(thread.anchor.start).toBe(17);
  expect(thread.anchor.quote).toBe('new plan');

  // The full view shows only current content, with marks on the same bytes.
  await button(panel(page), 'Full view').click();
  await expect(page.locator('#document [data-ghost]')).toHaveCount(0);
  expect(await painted(page)).toEqual(['new plan']);
  expect(await page.locator('#document').innerText()).not.toContain('old');

  // Nothing about the pass or the earlier source reached the listener.
  for (const { headers, body } of requests) {
    expect(body).not.toContain('Final words');
    expect(body).not.toContain('old plan');
    expect(Object.keys(headers).some(name => /pass|round|baseline/i.test(name))).toBe(false);
  }
});

test('copy a partial comparison as rendered, including breaks but not old text or collapsed source', async ({ page, session }) => {
  const before = [
    'Prefix A old item.', '', 'Next', 'soft  ', 'hard.', '', 'More words.', '',
    '~~~mermaid', 'flowchart LR', 'Client --> Server', '~~~', '', 'Last suffix.'
  ].join('\n');
  await session.open(before);
  await mark(page);
  writeFileSync(session.file, before.replace('old', 'new').replace('More words', 'More fresh words'));
  const first = page.locator('#document p').first();
  await expect(first).toHaveText('Prefix A new item.');
  const end = { text: 'Last suffix.', offset: 4 };
  await select(page, { text: end.text, offset: 0 }, end);
  await button(page, 'Comment').click();
  const draft = page.locator('#message');
  const selection = () => page.evaluate(() => getSelection().getRangeAt(0).toString());
  async function copy() {
    await draft.fill('Keep this draft.');
    await first.click();
    await select(page, { text: 'Prefix A ', offset: 7 }, end);
    const selected = await selection();
    await page.keyboard.press('ControlOrMeta+c');
    expect(await selection()).toBe(selected);
    await expect(page.locator('#composer blockquote')).toHaveText('Last');
    await expect(draft).toHaveValue('Keep this draft.');
    await draft.press('ControlOrMeta+a');
    await draft.press('ControlOrMeta+v');
    return draft.inputValue();
  }

  const current = await copy();
  expect(current).toContain('A new item.\n\nNext soft\nhard.\n\nMore fresh words.');
  expect(current).not.toContain('Client --> Server');
  expect(current).toMatch(/Last$/);
  await button(panel(page), 'Compare').click();
  await expect(page.locator('#document [data-ghost="changed"] del')).toHaveText('old');
  await expect(page.locator('#document [data-ghost="added"]')).toHaveText('Added');
  expect(await copy()).toBe(current);
  const details = page.locator('#document details');
  await expect(details.locator('code')).toBeHidden();
  await details.locator('summary').click();
  expect(await copy()).toContain('flowchart LR\nClient --> Server');
  await expect(details.locator('code')).toBeVisible();
});

test('restore a draft from another tab across a replacement but refuse a drag across old words', async ({ page, session }) => {
  const url = await session.open('Use old queue.');
  await mark(page);
  writeFileSync(session.file, 'Use new queue.');
  await expect(page.locator('#document p')).toHaveText('Use new queue.');
  const other = await page.context().newPage();
  await openLive(other, url);
  await dragSentence(other);
  await button(other, 'Comment').click();
  await other.locator('#message').fill('Check the replacement.');
  const restore = button(page, 'Restore draft');
  await expect(restore).toBeVisible();
  await button(panel(page), 'Compare').click();
  await expect(page.locator('#document del')).toHaveText('old');
  await restore.click();
  await expect(page.locator('#message')).toHaveValue('Check the replacement.');
  await expect(page.locator('#composer blockquote')).toHaveText('Use new queue');
  expect((await painted(page, 'draft')).join('')).toBe('Use new queue');
  await button(page.locator('#composer'), 'Cancel').click();
  await expect(restore).toBeHidden();
  await expect(page.locator('#cards .card')).toHaveCount(0);
  await expect(other.locator('#message')).toHaveValue('Check the replacement.');
  await other.close();

  for (const kind of ['changed', 'removed']) {
    if (kind === 'removed') {
      writeFileSync(session.file, 'Use queue.');
      await button(panel(page), 'Update comparison').click();
    }
    await expect(page.locator(`#document [data-ghost="${kind}"] del`)).toContainText('old');
    await dragSentence(page);
    await expect(page.locator('#guidance')).toContainText('Cannot use this selection');
    await expect(button(page, 'Comment')).toBeHidden();
    await expect(button(page, 'Highlight')).toBeHidden();
    await page.keyboard.press('Escape');
    await expect(page.locator('#tools')).toBeHidden();
  }
});

test('select across an addition label and save only the current bytes', async ({ page, session }) => {
  await session.open('Use queue.');
  await mark(page);
  writeFileSync(session.file, 'Use new queue.');
  await expect(page.locator('#document p')).toHaveText('Use new queue.');
  await button(panel(page), 'Compare').click();
  await expect(page.locator('#document [data-ghost]')).toHaveText('Added');
  await dragSentence(page);
  await expect(button(page, 'Highlight')).toBeVisible();
  await button(page, 'Comment').click();
  await expect(page.locator('#composer blockquote')).toHaveText('Use new queue');
  expect((await painted(page, 'draft')).join('')).toBe('Use new queue');
  await page.locator('#message').fill('Where is the new queue?');
  await button(page, 'Post comment').click();
  await expect(page.locator('#cards .card')).toHaveCount(1);
  expect(session.cli('threads', session.file).threads).toMatchObject([
    { anchor: { start: 0, quote: 'Use new queue' } }
  ]);
});

test('an external save outdates the comparison until the reviewer continues', async ({ page, session }) => {
  const { file } = session;
  await session.open('Alpha one gamma.\n');
  await mark(page);
  writeFileSync(file, 'Alpha two gamma.\n');
  await expect(page.locator('#document')).toContainText('two');
  await button(panel(page), 'Compare').click();
  await expect(page.locator('#document [data-ghost="changed"]')).toHaveText('Changed fromone');
  await button(changes(page), 'Source of change 1').click();
  await expect(page.locator('#source-after ins')).toHaveText('two');
  writeFileSync(file, 'Alpha six gamma.\n');
  await expect(page.locator('#document')).toContainText('six');
  await expect(page.locator('#compare-status')).toContainText('Comparison outdated');
  await page.locator('#round > summary').press('Enter');
  await expect(page.locator('#round-state')).toHaveText('Comparison outdated');
  await page.locator('#round > summary').press('Enter');
  await expect(page.locator('#change-source')).toBeHidden();
  await expect(page.locator('#source-before')).toBeEmpty();
  await expect(page.locator('#source-after')).toBeEmpty();
  await expect(page.locator('#document [data-ghost]')).toHaveCount(0);
  await expect(changes(page)).toBeHidden();
  await button(panel(page), 'Update comparison').click();
  await expect(page.locator('#document [data-ghost="changed"]')).toHaveText('Changed fromone');
  expect(await painted(page, 'change')).toEqual(['six']);
  await button(changes(page), 'Source of change 1').click();
  await expect(page.locator('#source-after ins')).toHaveText('six');
});

test('visit a mapped HTML change inside closed disclosures without opening unrelated details', async ({ page, session, workDir }) => {
  const file = join(workDir, 'comparison.html');
  const spacer = '<p>Review the recovery checkpoints.</p>\n'.repeat(30);
  const html = (word, style) => `<h1>Recovery report</h1>
<details><summary>Recovery notes</summary>
<details><summary>Retry policy</summary>
${spacer}<p>Use the ${word} queue.</p>
</details>
<details><summary>Backups</summary>
${spacer}<p class="${style}">Restore a backup.</p>
</details>
</details>
${spacer}`;
  writeFileSync(file, html('amber', 'draft'));
  await openLive(page, await session.start(undefined, file));
  await mark(page);

  writeFileSync(file, html('violet', 'final'));
  const article = page.getByRole('article', { name: 'Document' });
  const outer = article.locator(':scope > details');
  const retry = outer.locator(':scope > details').first();
  const backups = outer.locator(':scope > details').last();
  const target = retry.locator('p').last();
  await expect(target).toHaveText('Use the violet queue.');
  await button(panel(page), 'Compare').click();
  const items = changes(page).locator('.change-item');
  await expect(items).toHaveText([/^Change 1: Changed/, /^Change 2: Source only/]);

  async function expectClosed() {
    await expect(outer).toHaveJSProperty('open', false);
    await expect(retry).toHaveJSProperty('open', false);
    await expect(backups).toHaveJSProperty('open', false);
    await expect(target).toBeHidden();
  }
  async function expectRevealed() {
    await expect(outer).toHaveJSProperty('open', true);
    await expect(retry).toHaveJSProperty('open', true);
    await expect(backups).toHaveJSProperty('open', false);
    await expect(target).toBeInViewport();
  }
  async function closeTarget() {
    await retry.locator(':scope > summary').click();
    await outer.locator(':scope > summary').click();
    await expectClosed();
  }

  await expectClosed();
  await button(panel(page), 'Next change').click();
  await expectRevealed();
  await expect(items.first()).toBeFocused();
  await closeTarget();

  await button(panel(page), 'Next change').click();
  await expect(items.last()).toBeFocused();
  await expectClosed();
  await button(panel(page), 'Previous change').click();
  await expectRevealed();
  await closeTarget();

  await button(changes(page), 'Source of change 1').click();
  const source = page.getByRole('dialog', { name: 'Source of change 1' });
  await expect(source.locator('#source-after ins')).toHaveText('violet');
  await expectClosed();
  await button(source, 'Back to change').click();
  await expectRevealed();
  await expect(items.first()).toBeFocused();
  await closeTarget();

  await button(panel(page), 'Full view').click();
  await expectRevealed();
  await expect(target).toHaveText('Use the violet queue.');
  await expect(changes(page)).toBeHidden();
});

test('return to the document end after a trailing HTML removal without opening the last disclosure', async ({ page, session, workDir }) => {
  const file = join(workDir, 'trailing-removal.html');
  const html = word => `<h1>Recovery report</h1>\n<p>Use the ${word} queue.</p>\n` +
    '<p>Review the recovery checkpoints.</p>\n'.repeat(30) +
    '<details><summary>Archived notes</summary><p>Previous procedures.</p></details>';
  // With no trailing whitespace in the current source, the last mapped
  // run is in the closed disclosure, not at the append location.
  const deleted = 'Retired recovery procedure.';
  writeFileSync(file, `${html('amber')}\n${deleted}`);
  await openLive(page, await session.start(undefined, file));
  await mark(page);
  writeFileSync(file, html('violet'));

  const article = page.getByRole('article', { name: 'Document' });
  const details = article.locator('details');
  const summary = details.locator('summary');
  await expect(article).not.toContainText(deleted);
  await button(panel(page), 'Compare').click();
  const items = changes(page).locator('.change-item');
  const removed = article.locator(':scope > [data-ghost="removed"]:last-child');
  await expect(items).toHaveText([/^Change 1: Changed/, /^Change 2: Removed/]);
  await expect(removed.locator('del')).toHaveText(deleted);

  const next = button(panel(page), 'Next change');
  await next.press('Enter');
  await expect(items.first()).toBeFocused();
  await next.press('Enter');
  await expect(items.last()).toBeFocused();
  await expect(removed).toBeInViewport();
  await expect(details).toHaveJSProperty('open', false);

  await button(changes(page), 'Source of change 2').click();
  const source = page.getByRole('dialog', { name: 'Source of change 2' });
  expect(await source.locator('#source-before del').textContent()).toBe(`\n${deleted}`);
  await expect(source.locator('#source-after-meta')).toContainText(
    `bytes ${Buffer.byteLength(html('violet'))}–${Buffer.byteLength(html('violet'))} (end exclusive) · insertion point`
  );
  await button(source, 'Back to change').press('Enter');
  await expect(items.last()).toBeFocused();
  await expect(removed).toBeInViewport();

  await button(panel(page), 'Full view').click();
  await expect(changes(page)).toBeHidden();
  await expect(article.locator('[data-ghost]')).toHaveCount(0);
  await expect(summary).toBeInViewport({ ratio: 1 });
  await expect(details).toHaveJSProperty('open', false);
  await expect(details.locator('p')).toBeHidden();
});

test('keep multiline code deletions at their exact line and prose deletions out of the next heading', async ({ page, session }) => {
  await session.open('A old\n\n# Next\n\n```\nfirst\nsecond\nthird\nfourth\n```\n');
  await mark(page);
  writeFileSync(session.file, 'A\n\n# Next\n\n```\nfirst\nfourth\n```\n');
  const code = page.locator('#document pre code');
  await expect(code).toHaveText('first fourth');
  await button(panel(page), 'Compare').click();
  await expect(page.locator('#document p [data-ghost="removed"] del')).toHaveText('old');
  expect(await code.textContent()).toBe('first\nRemovedsecond\nthird\nfourth\n');
  await button(changes(page), 'Source of change 2').click();
  expect(await page.locator('#source-before del').textContent()).toBe('second\nthird\n');
  await button(page, 'Back to change').click();
  await button(panel(page), 'Full view').click();
  expect(await code.textContent()).toBe('first\nfourth\n');

  // Without a surviving line after the deletion, the closing fence is
  // not a mapped insertion point. Don't borrow the enclosing block.
  await mark(page);
  writeFileSync(session.file, 'A\n\n# Next\n\n```\nfirst\n```\n');
  await expect(code).toHaveText('first');
  await button(panel(page), 'Compare').click();
  await expect(changes(page).locator('.change-item')).toHaveText(/^Change 1: Source only/);
  await expect(page.locator('#document [data-ghost]')).toHaveCount(0);
  await button(changes(page), 'Source of change 1').click();
  expect(await page.locator('#source-before del').textContent()).toBe('fourth\n');
});

test('place an entire single-line deletion at the end of the empty document', async ({ page, session }) => {
  await session.open('Only words.');
  await mark(page);
  writeFileSync(session.file, '');
  const article = page.locator('#document');
  await expect(article).toBeEmpty();
  await button(panel(page), 'Compare').click();
  await expect(changes(page).locator('.change-item')).toContainText('current line 1 (empty document)');
  await expect(article.locator(':scope > [data-ghost="removed"] del')).toHaveText('Only words.');
  await button(panel(page), 'Full view').click();
  await expect(article).toBeEmpty();
});

test('name all overlapping sections on both sides, including repeated setext headings', async ({ page, session }) => {
  const before = '# Root\n\nIntro.\n\nPart\n----\nOld text\n## Part\nOld end\n\n# Stable\n';
  const after = '# Root\n\nIntro.\n\n### New\nNew text\nLast\n====\nFinal words\n\n# Stable\n';
  await session.open(before);
  await mark(page);
  writeFileSync(session.file, after);
  await expect(page.locator('#document')).toContainText('Final words');
  await button(panel(page), 'Compare').click();
  const item = changes(page).locator('.change-item');
  await expect(item).toHaveCount(1);
  expect(await item.innerText()).toMatch(/before line 5 \(§ Root, § Part \(1 of 2\), § Part \(2 of 2\)\) · current line 5 \(§ Root, § New, § New text Last\)/);
});

test('list the whole outline for coarse replacements, not heading lookalikes in code', async ({ page, session }) => {
  const sections = name => `# ${name}\n\n${(name + ' line\n').repeat(260)}\n~~~\n# Fake\n~~~\n\n${name} end\n===\n`;
  await session.open(sections('Old'));
  await mark(page);
  writeFileSync(session.file, sections('New'));
  await expect(page.locator('#document h1').last()).toHaveText('New end');
  await button(panel(page), 'Compare').click();
  const item = changes(page).locator('.change-item');
  await expect(item).toHaveCount(1);
  expect(await item.innerText()).toMatch(/Coarse · before line 1 \(§ Old, § Old end\) · current line 1 \(§ New, § New end\)/);
});

test('a table before a thematic break stays in its parent section', async ({ page, session }) => {
  const { before, after } = fixtures.find(f => f.name === 'table before thematic break');
  await session.open(before);
  await mark(page);
  writeFileSync(session.file, after);
  await expect(page.locator('#document td').last()).toHaveText('12');
  await button(panel(page), 'Compare').click();
  await expect(changes(page).locator('.change-item')).toContainText(
    'before line 9 (§ Pricing, § Costs) · current line 9 (§ Pricing, § Costs)');
});

for (const [name, line] of [
  ['heading in a Markdown HTML comment', 7],
  ['reference definition before a thematic break', 6],
  ['quoted multiline setext after a reference definition', 7],
  ['nested list continuation', 6],
]) {
  test(`in-memory and restored sections: ${name}`, async ({ page, session }) => {
    const { before, after, sections } = fixtures.find(f => f.name === name);
    const titles = sections.map(s => `§ ${s.replace(/\s+/g, ' ')}`).join(', ');
    await compareSaved(page, session, before, after, 'new', `before line ${line} (${titles}) · current line ${line} (${titles})`);
  });
}

async function compareSaved(page, session, before, after, currentText, expected) {
  writeFileSync(session.file, before);
  session.cli('init', session.file);
  await openLive(page, await session.start());
  await page.locator('#author').fill('Jo');
  await mark(page);
  await button(panel(page), 'Save pass…').click();
  const save = page.getByRole('dialog', { name: 'Save pass' });
  await button(save, 'Save encrypted pass').click();
  const code = await save.getByRole('textbox', { name: 'Recovery code' }).inputValue();
  await button(save, 'Done').click();

  const compare = async () => {
    await expect(page.locator('#document')).toContainText(currentText);
    await button(panel(page), 'Compare').click();
    await expect(changes(page).locator('.change-item')).toContainText(expected);
  };
  writeFileSync(session.file, after);
  await compare();
  await reloadAndOpenPass(page);
  await page.locator('#author').fill('Jo');
  await button(panel(page), 'Restore pass…').click();
  const restore = page.getByRole('dialog', { name: 'Restore pass' });
  await restore.getByLabel('Recovery code').fill(code);
  await button(restore, 'Unlock').click();
  await button(restore, 'Use this pass').click();
  await compare();
}

test('limit dense outlines independently without losing source or line numbers', async ({ page, session }) => {
  const dense = '# A\n'.repeat(4097);
  await compareSaved(page, session, 'Intro.\n\n' + dense, 'Intro.\n\n# End\n', 'End',
    'Coarse · before line 3 (sections not listed: outline limit) · current line 3 (§ End)');
  await button(changes(page), 'Source of change 1').click();
  expect(await page.locator('#source-before del').textContent()).toBe(dense);
  expect(await page.locator('#source-after ins').textContent()).toBe('# End\n');
});

test('end the pass when an existing review replaces an uninitialized document', async ({ page, session, workDir }) => {
  const source = 'Same source.\n';
  const other = join(workDir, 'other.md');
  writeFileSync(other, source);
  session.cli('comment', other, '--quote', 'Same', '--body', 'Another review');
  await session.open(source);
  await mark(page);
  renameSync(`${other}.doct.json`, `${session.file}.doct.json`);
  await expect(page.locator('#cards')).toContainText('Another review');
  await expect(baseline(page)).toHaveText(/^Baseline: missing/);
  await expect(button(panel(page), 'Compare')).toBeDisabled();
  await expect(button(panel(page), 'Save pass…')).toBeDisabled();
});

test('label syntax-only changes as source and keep navigation by keyboard', async ({ page, session }) => {
  const { file } = session;
  await session.open('# Plan\n\nRead [the guide](a.md) now.\n\nKeep this.\n\nSome *text* here.\n\n[Old](secret) next.\n');
  await mark(page);
  writeFileSync(file, '# Plan\n\nRead [the guide](b.md) now.\n\nKeep that.\n\nSome **text** here.\n\n[New]() next.\n');
  await expect(page.locator('#document')).toContainText('Keep that');
  await button(panel(page), 'Compare').click();
  const items = changes(page).locator('.change-item');
  await expect(items).toHaveCount(4);
  await expect(items.nth(0)).toHaveText(/^Change 1: Source only · before line 3 \(§ Plan\) · current line 3 \(§ Plan\)/);
  await expect(items.nth(1)).toHaveText(/^Change 2: Changed/);
  await expect(items.nth(2)).toHaveText(/^Change 3: Source only/);
  await expect(items.nth(3)).toHaveText(/^Change 4: Source only/);
  expect(await painted(page, 'change')).toEqual(['at']);
  await expect(page.locator('#document [data-ghost]')).toHaveCount(1);
  await button(panel(page), 'Next change').press('Enter');
  await expect(items.nth(0)).toBeFocused();
  await page.keyboard.press('Tab');
  await button(panel(page), 'Next change').press('Enter');
  await expect(items.nth(1)).toBeFocused();
  await expect(items.nth(1)).toHaveAttribute('aria-current', 'true');
});

test('show whitespace-only fenced edits in source on both sides, not as visible changes', async ({ page, session }) => {
  const code = body => `Example.\n\n\`\`\`\n${body}\n\`\`\`\n`;
  await session.open(code('foo\nsame\nbar\t\nsame\n \t\nsame\none two three'));
  await mark(page);
  writeFileSync(session.file, code('foo  \nsame\nbar\nsame\nsame\none\ttwo\tthree'));
  await expect(page.locator('#document pre')).toHaveText(/foo  \n/);
  await button(panel(page), 'Compare').click();
  const items = changes(page).locator('.change-item');
  await expect(items).toHaveCount(4);
  const edits = [['⁁', '  '], ['\t', '⁁'], [' \t\n', '⁁'], [' two ', '\ttwo\t']];
  for (const [index, [old, current]] of edits.entries()) {
    await expect(items.nth(index)).toContainText('Source only');
    await button(changes(page), `Source of change ${index + 1}`).click();
    expect(await page.locator('#source-before del').textContent()).toBe(old);
    expect(await page.locator('#source-after ins').textContent()).toBe(current);
    await button(page.getByRole('dialog'), 'Back to change').click();
  }
  await expect(page.locator('#document [data-ghost]')).toHaveCount(0);
  expect(await painted(page, 'change')).toEqual([]);
});

test('save, fail to restore and restore a pass apart from drafts', async ({ page, session }) => {
  const { file } = session;
  const url = await session.open('Alpha one gamma.\n\n[Read](old) next.\n\nTail.\n');
  const origin = new URL(url).origin;
  await page.locator('#author').fill('Jo');
  // A review gets its ID on its first write.
  await select(page, { text: 'Tail.', offset: 0 }, { text: 'Tail.', offset: 4 });
  await button(page, 'Highlight').click();
  await expect(page.locator('#cards .card')).toHaveCount(1);
  await expect(baseline(page)).toHaveText(/^Baseline: missing/);
  await page.locator('#round > summary').press('Enter');
  await expect(button(panel(page), 'Save pass…')).toBeDisabled();
  await mark(page);

  await button(panel(page), 'Save pass…').click();
  const save = page.getByRole('dialog', { name: 'Save pass' });
  await expect(save).toContainText(`Address ${origin} · reviewer Jo`);
  await button(save, 'Save encrypted pass').click();
  const code = await save.getByRole('textbox', { name: 'Recovery code' }).inputValue();
  expect(code).toMatch(/^[\w-]{43}$/);
  await button(save, 'Done').click();
  await expect(page.locator('#round-lifetime')).toHaveText(new RegExp(`^Saved in this browser · from ${origin.replace(/[.]/g, '\\.')} · saved `));

  // Only ciphertext reaches storage, in its own database.
  const stored = await page.evaluate(() => new Promise((resolve, reject) => {
    const request = indexedDB.open('doct-passes');
    request.onerror = reject;
    request.onsuccess = () => {
      const read = request.result.transaction('passes').objectStore('passes').getAll();
      read.onsuccess = () => resolve(read.result.map(r => new TextDecoder('latin1').decode(r.ciphertext)));
    };
  }));
  expect(stored).toHaveLength(1);
  expect(stored[0]).not.toContain('Alpha');
  expect((await page.evaluate(() => indexedDB.databases())).map(db => db.name)).not.toContain('doct-recovery');

  writeFileSync(file, 'Alpha two gamma.\n\n[Read]() next.\n\nTail.\n\nExtra.\n');
  await expect(page.locator('#document')).toContainText('two');
  await reloadAndOpenPass(page);
  await page.locator('#author').fill('Jo');
  await expect(baseline(page)).toHaveText(/^Baseline: missing/);

  // A wrong code and another reviewer, even by case, reveal nothing.
  for (const [name, secret] of [['Jo', 'A'.repeat(43)], ['jo', code]]) {
    await page.locator('#author').fill(name);
    await button(panel(page), 'Restore pass…').click();
    const restore = page.getByRole('dialog', { name: 'Restore pass' });
    await restore.getByLabel('Recovery code').fill(secret);
    await button(restore, 'Unlock').click();
    await expect(restore.getByRole('alert')).toHaveText('Could not restore a pass with this code for this reviewer and review at this address.');
    await button(restore, 'Cancel').click();
    await expect(baseline(page)).toHaveText(/^Baseline: unavailable · The saved pass could not be restored\./);
    await expect(page.locator('#round-state')).toHaveText('Restore failed');
  }
  await page.locator('#author').fill('Jo');
  await expect(baseline(page)).toHaveText(/^Baseline: missing/);
  await button(panel(page), 'Restore pass…').click();
  const restore = page.getByRole('dialog', { name: 'Restore pass' });
  await restore.getByLabel('Recovery code').fill(code);
  await button(restore, 'Unlock').click();
  await expect(restore.locator('#pass-restore-found')).toContainText(`Saved pass from ${origin}`);
  await button(restore, 'Use this pass').click();
  await expect(baseline(page)).toHaveText(/^Baseline: available/);
  await expect(page.locator('#round-lifetime')).toContainText('Saved in this browser');
  await button(panel(page), 'Compare').click();
  const items = changes(page).locator('.change-item');
  await expect(items).toHaveText([/^Change 1: Source only/, /^Change 2: Source only/, /^Change 3: Added/]);
  await expect(page.locator('#document [data-ghost]')).toHaveText('Added');
  await expect(page.locator('#document')).not.toContainText('old');
  await button(changes(page), 'Source of change 1').click();
  await expect(page.locator('#source-before del')).toHaveText('one');
  await expect(page.locator('#source-after ins')).toHaveText('two');
  await button(page, 'Back to change').click();
  await button(changes(page), 'Source of change 2').click();
  await expect(page.locator('#source-before del')).toHaveText('old');
  await expect(page.locator('#source-after-meta')).toContainText('insertion point');
  await button(page, 'Back to change').click();

  // Changing the reviewer ends the pass in this page, not the saved copy.
  await page.locator('#author').fill('Lee');
  await expect(baseline(page)).toHaveText(/^Baseline: missing/);
  await expect(page.locator('#document [data-ghost]')).toHaveCount(0);
  await page.locator('#author').fill('Jo');
  await button(panel(page), 'Restore pass…').click();
  await restore.getByLabel('Recovery code').fill(code);
  await button(restore, 'Unlock').click();
  await button(restore, 'Use this pass').click();
  await button(panel(page), 'Forget pass').click();
  await expect(page.locator('#compare-status')).toHaveText('Forgot the pass in this page and removed its saved copy.');
});

test('save only heading offsets, reject invalid replacements and still read older encrypted passes', async ({ page, session }) => {
  const { file, cli } = session;
  writeFileSync(file, '## Café\r\n\r\n[id]: /a\r\n---\r\n\r\nold');
  cli('comment', file, '--quote', 'old', '--body', 'Discussion stays out of the pass');
  await openLive(page, await session.start());
  await page.locator('#author').fill('Jo');
  await mark(page);
  await button(panel(page), 'Save pass…').click();
  const save = page.getByRole('dialog', { name: 'Save pass' });
  await button(save, 'Save encrypted pass').click();
  await expect(button(save, 'Done')).toBeVisible();

  const result = await page.evaluate(async () => {
    const { protectPass, unlockPass } = await import('/recovery.js');
    const { sourceLocations } = await import('/inline.js');
    const { document_id } = await (await fetch('/api/document')).json();
    const subject = { review_id: '', document_id, author: 'Jo' };
    const { signal } = new AbortController();
    const code = document.querySelector('#pass-code').value;
    const { snapshot, vault } = await unlockPass(subject, code, signal);
    const [h] = snapshot.headings;
    const invalid = [
      null, 'Café', [h, h], [{ ...h, level: 7 }], [{ ...h, start: 9 }], [{ ...h, label: [[3, 7]] }],
      [{ ...h, label: [[3, 11]] }], [{ ...h, label: [[3, 8], [3, 8]] }], [{ ...h, label: [[8, 3]] }],
      [{ ...h, title: '<span>private</span>' }], [{ ...h, label: Array(4097).fill([3, 8]) }],
    ];
    const errors = [];
    for (const headings of invalid) {
      errors.push(await vault.save({ ...snapshot, headings }).then(() => '', error => error.message));
    }
    vault.close();
    const { headings, ...legacy } = snapshot;
    const previous = await protectPass(subject, legacy, signal);
    const old = await unlockPass(subject, previous.code, signal);
    const location = sourceLocations(new TextEncoder().encode(old.snapshot.markdown), old.snapshot.headings);
    old.vault.close();
    await previous.vault.discard();
    return { headings, rejected: errors.every(error => error.startsWith('Could not save the pass')),
      disclosed: JSON.stringify(snapshot).includes('Discussion stays out'), legacy: location({ start: 0, end: 2 }) };
  });
  expect(result).toEqual({ headings: [{ start: 0, level: 2, label: [[3, 8]] }], rejected: true, disclosed: false,
    legacy: 'line 1 (sections not listed: no saved outline)' });

  const code = await save.getByLabel('Recovery code').inputValue();
  await button(save, 'Done').click();
  writeFileSync(file, '# Revised\n\nnew');
  const requests = [];
  page.on('request', request => requests.push([request.url(), request.headers(), request.postData()]));
  await reloadAndOpenPass(page);
  await expect(page.locator('#document h1')).toHaveText('Revised');
  await page.locator('#author').fill('Jo');
  await button(panel(page), 'Restore pass…').click();
  const restore = page.getByRole('dialog', { name: 'Restore pass' });
  await restore.getByLabel('Recovery code').fill(code);
  await button(restore, 'Unlock').click();
  await button(restore, 'Use this pass').click();
  await button(panel(page), 'Compare').click();
  await expect(changes(page).locator('.change-item')).toContainText('before line 1 (§ Café) · current line 1 (§ Revised)');
  expect(JSON.stringify(requests)).not.toMatch(/Café|Caf%C3%A9|\[id\]:|headings/);
});

test('cancel an in-flight pass replacement without losing the previous code', async ({ page, session }) => {
  const { file, cli, start } = session;
  writeFileSync(file, 'Private plan.\n');
  cli('highlight', file, '--quote', 'plan');
  await openLive(page, await start());
  await page.locator('#author').fill('Jo');
  await mark(page);
  const save = page.locator('#pass-save');
  await button(panel(page), 'Save pass…').click();
  await button(save, 'Save encrypted pass').click();
  await expect(button(save, 'Done')).toBeVisible();
  const code = await save.getByLabel('Recovery code').inputValue();
  await button(save, 'Done').click();

  await button(panel(page), 'Save pass…').click();
  // Cancel after the real add request succeeded, before the transaction commits.
  await page.evaluate(() => {
    const add = IDBObjectStore.prototype.add;
    IDBObjectStore.prototype.add = function(...args) {
      const result = add.apply(this, args);
      if (this.name === 'passes') {
        IDBObjectStore.prototype.add = add;
        result.addEventListener('success', () => document.querySelector('#pass-save-cancel').click());
      }
      return result;
    };
  });
  await button(save, 'Save encrypted pass').click();
  await expect(save).toBeHidden();
  await page.locator('#author').fill('Lee');
  await page.locator('#author').fill('Jo');
  await button(panel(page), 'Restore pass…').click();
  const restore = page.locator('#pass-restore');
  await restore.getByLabel('Recovery code').fill(code);
  await button(restore, 'Unlock').click();
  await button(restore, 'Use this pass').click();
  await expect(baseline(page)).toHaveText(/^Baseline: available/);
  await button(panel(page), 'Forget pass').click();
  await expect(page.locator('#compare-status')).toContainText('removed its saved copy');
  const remaining = await page.evaluate(() => new Promise((resolve, reject) => {
    const request = indexedDB.open('doct-passes');
    request.onerror = reject;
    request.onsuccess = () => {
      const count = request.result.transaction('passes').objectStore('passes').count();
      count.onsuccess = () => resolve(count.result);
      request.result.close();
    };
  }));
  expect(remaining).toBe(0);
});

test('reattaching to the same words at another occurrence changes just the thread', async ({ page, session }) => {
  const { file, cli, start } = session;
  writeFileSync(file, 'one and one\n');
  const { thread } = cli('comment', file, '--quote', 'one', '--start', '0', '--body', 'This one?');
  await openLive(page, await start());
  await mark(page);
  cli('reattach', file, thread.id, '--quote', 'one', '--start', '8');
  const records = page.locator('#round-records');
  await expect(records).toContainText('0 new, 1 changed discussion records');
  await expect(card(page, thread.id).locator('.since')).toHaveText('Changed since your pass');
  await expect(records.getByRole('button')).toHaveText(`Changed thread · thread #1 · open · Line 1, column 9 · ${thread.author} · one`);
  await records.locator('summary').press('Enter');
  await expect(records.locator('details p')).toContainText(thread.id);
  await records.getByRole('button').click();
  await expect(card(page, thread.id)).toBeFocused();
});

test('mark every new discussion record beyond the first fifty shortcuts', async ({ page, session }) => {
  const { file, cli } = session;
  writeFileSync(file, 'Review the plan.\n');
  cli('init', file);
  await openLive(page, await session.start());
  await mark(page);
  let last;
  for (let i = 1; i <= 26; i++) {
    last = cli('comment', file, '--quote', 'plan', '--body', `Question ${i}`).thread;
  }
  await expect(page.locator('#round-records')).toContainText('52 new, 0 changed discussion records');
  await expect(page.locator('#cards .since')).toHaveCount(52);
  const note = card(page, last.id);
  await expect(note.locator('header .since')).toHaveText('New since your pass');
  await expect(message(note, last.messages[0].id).locator('.since')).toHaveText('New since your pass');
});

test('remaining work survives reconnecting to a listener without work', async ({ page, session }) => {
  const { file, cli, start, stop } = session;
  const source = 'Use a queue.\nKeep history.\nCheck locks.\n';
  writeFileSync(file, source);
  const { thread, revision } = cli('comment', file, '--quote', 'queue', '--body', 'Which queue?');
  const reply = cli('reply', file, thread.id, '--body', 'Share it?').thread.messages.at(-1);
  const gone = cli('reply', file, thread.id, '--body', 'Withdrawn').thread.messages.at(-1);
  change(session, 'delete', thread.id, gone.id);
  const ask = to => cli('request', file, thread.id, '--to', to, '--body', 'Check?').thread.messages.at(-1);
  const answered = ask('Ada');
  cli('approve', file, answered.id, '--author', 'Ada', '--revision', revision, '--body', 'Checked.');
  const outstanding = ask('Kai');
  const rejected = cli('suggest', file, thread.id, '--with', 'stack').suggestion;
  cli('reject', file, rejected.id);
  const bare = cli('highlight', file, '--quote', 'history').thread;
  const resolved = cli('comment', file, '--quote', 'locks', '--body', 'Already resolved').thread;
  const pending = cli('suggest', file, resolved.id, '--with', 'leases').suggestion;
  cli('resolve', file, resolved.id);

  const url = await start();
  await openLive(page, url);
  const work = await openActivity(page);
  const group = id => work.locator(`[data-group="${id}"]`);
  await expect(work).toContainText('3 threads with remaining work');
  const current = await work.textContent();
  await button(work, 'Close').click();
  await stop();
  await expect(page.locator('#connection')).not.toHaveText('Live');

  // Keep the running page. Return real rendered snapshots with only the
  // fields introduced after v0.19 omitted, including on later refreshes.
  let explicitEmpty = false;
  await page.route('**/api/document', async route => {
    const response = await route.fetch();
    const snapshot = await response.json();
    delete snapshot.headings;
    if (explicitEmpty) snapshot.work = [];
    else delete snapshot.work;
    await route.fulfill({ response, json: snapshot });
  });
  expect(await start(new URL(url).host)).toBe(url);
  await expect(page.locator('#connection')).toHaveText('Live', { timeout: 15000 });
  await openActivity(page);
  await expect(work).toHaveText(current);
  await expect(group(thread.id)).toContainText(`Message ${reply.id}`);
  await expect(group(thread.id)).not.toContainText(gone.id);
  await expect(group(thread.id)).not.toContainText(answered.id);
  await expect(group(thread.id)).toContainText('Decided · rejected');
  await expect(group(bare.id)).toContainText('Thread without a message');
  await expect(group(resolved.id)).not.toContainText('Needs response');
  await group(thread.id).getByRole('button', { name: /request to Kai/ }).press('Enter');
  await expect(message(card(page, thread.id), outstanding.id)).toBeFocused();

  await openActivity(page);
  writeFileSync(file, source + 'Another line.\n');
  await expect(group(thread.id)).toContainText('Placement check · stale');
  await expect(group(resolved.id)).toContainText('Pending decision · Stale');
  writeFileSync(file, 'Plan:\n' + source.replace('locks', 'snapshots'));
  await expect(group(thread.id)).toContainText('Placement check · moved');
  await expect(group(thread.id)).toContainText('placement attached');
  await expect(group(resolved.id)).toContainText('Placement check · detached');
  await expect(group(resolved.id)).toContainText('Placement check · unplaced');
  await group(resolved.id).locator('[data-reason="pending_decision"]').press('Enter');
  const proposal = card(page, resolved.id).locator(`[data-suggestion-id="${pending.id}"]`);
  await expect(proposal).toBeFocused();
  await expect(button(proposal, 'Accept')).toHaveCount(0);

  // An explicit empty list is authoritative even with visible threads.
  explicitEmpty = true;
  cli('reply', file, thread.id, '--body', 'Still open');
  await expect(card(page, thread.id)).toContainText('Still open');
  await openActivity(page);
  await expect(work).toContainText('No remaining work.');
  await expect(work.locator('[data-group]')).toHaveCount(0);
});

test('follow evidence both ways and read remaining work', async ({ page, session }) => {
  const { file, cli, start } = session;
  writeFileSync(file, '# Plan\n\nUse a queue here.\n');
  const { thread } = cli('comment', file, '--quote', 'queue', '--body', 'Which queue?', '--author', 'Lee');
  const feedback = thread.messages[0].id;
  const suggestion = cli('suggest', file, thread.id, '--with', 'durable queue', '--author', 'Bot').suggestion.id;
  const current = cli('thread', file, thread.id);
  const reported = cli('address', file, thread.id, '--message', feedback, '--revision', current.revision,
    '--guard', current.thread.controls[0].guard, '--body', 'Proposed a durable queue.', '--suggestion', suggestion, '--author', 'Bot').thread;
  const evidence = reported.messages.at(-1).id;
  await openLive(page, await start());

  const note = card(page, thread.id);
  const report = message(note, evidence);
  await expect(report).toContainText('Reported addressed · current');
  await expect(report).toContainText('not verified as applied');
  await expect(note.locator(`.suggestion[data-suggestion-id="${suggestion}"] .outcome`)).toHaveText('Pending decision');
  await expect(message(note, feedback)).toContainText('Reported addressed by 1 evidence reply');

  await button(report, 'Go to feedback').click();
  await expect(message(note, feedback)).toBeFocused();
  await button(page, 'Return to feedback').click();
  await expect(report).toBeFocused();
  await button(report, 'Go to linked proposal').click();
  const row = note.locator(`.suggestion[data-suggestion-id="${suggestion}"]`);
  await expect(row).toBeFocused();
  await button(row, 'Go to evidence').click();
  await expect(report).toBeFocused();
  // An open loopback session hands acceptance to a local editor.
  await expect(button(row, 'Accept')).toHaveCount(0);

  const work = await openActivity(page);
  await expect(work).toContainText('Awaiting verification · reported addressed');
  await expect(work).toContainText(`Feedback ${feedback} · evidence ${evidence} · proposal ${suggestion}`);
  await expect(work).toContainText('Pending decision');
  await button(work, 'Close').click();

  cli('accept', file, suggestion);
  await expect(page.locator('#document')).toContainText('durable queue');
  const accepted = cli('thread', file, thread.id).thread.suggestions[0];
  await expect(row.locator('.outcome')).toHaveText(`Applied at revision ${accepted.applied_revision}`);
  await button(card(page, thread.id).locator(`.suggestion[data-suggestion-id="${suggestion}"]`), 'Show applied change').click();
  expect(await painted(page, 'match')).toEqual(['durable queue']);
  await expect(note).toHaveCount(1);
  await expect(note.locator('.status')).toHaveText('open');
});

test('label image evidence unavailable, even when only the image file changed', async ({ page, session, workDir }) => {
  const { file, start } = session;
  const svg = label => '<svg xmlns="http://www.w3.org/2000/svg" width="40" height="20" viewBox="0 0 40 20">' +
    `<rect width="40" height="20" fill="#cdeaff"/><text x="4" y="14">${label}</text></svg>`;
  const unavailable = 'Image evidence unavailable: images are not verified against this pass. ' +
    'Only Markdown changes to image references appear as source changes.';
  writeFileSync(join(workDir, 'wire.svg'), svg('Wire'));
  writeFileSync(file, '# Plan\n\n![Wire](wire.svg)\n\nText.\n');
  await openLive(page, await start('127.0.0.1:0', file, ['wire.svg']));
  await expect(page.locator('#document img')).toHaveCount(1);
  await mark(page);

  // The listener granted the image at launch and cannot see this change.
  // The comparison must not claim the image is unchanged.
  writeFileSync(join(workDir, 'wire.svg'), svg('Changed'));
  writeFileSync(file, '# Plan\n\n![Wire](wire.svg)\n\nText!\n');
  await expect(page.locator('#document')).toContainText('Text!');
  await button(panel(page), 'Compare').click();
  const images = page.getByRole('group', { name: 'Image evidence' });
  await expect(images).toHaveText(unavailable);
  await expect(changes(page).locator('.change-item')).toHaveCount(1);
  await expect(changes(page).locator('.change-item')).toHaveText(/^Change 1: Changed/);
});

test('a refused snapshot read ends the pass', async ({ page, session }) => {
  const { file } = session;
  await session.open('Alpha old gamma.\n');
  await mark(page);
  writeFileSync(file, 'Alpha one gamma.\n');
  await expect(page.locator('#document')).toContainText('one');
  await button(panel(page), 'Compare').click();
  await button(page, 'Source of change 1').click();
  await expect(page.locator('#source-before')).toContainText('old');
  await page.route('**/api/document', route => route.fulfill({
    status: 403, contentType: 'application/json', body: JSON.stringify({ error: 'not permitted to access this review' })
  }));
  writeFileSync(file, 'Alpha two gamma.\n');
  await expect(baseline(page)).toHaveText(/^Baseline: missing/);
  await expect(page.locator('#compare-status')).toHaveText('Your pass ended because this review is no longer available to you.');
  await expect(page.locator('#change-source')).toBeHidden();
  await expect(page.locator('#source-before')).toBeEmpty();
  await expect(page.locator('#source-after')).toBeEmpty();
  await expect(page.locator('#changes')).toBeEmpty();
  await page.unroute('**/api/document');
  await expect(page.locator('#document')).toContainText('two');
  await expect(baseline(page)).toHaveText(/^Baseline: missing/);
  await expect(button(panel(page), 'Compare')).toBeDisabled();
});

test('a reloaded page starts without a baseline and never compares', async ({ page, session }) => {
  await session.open('One.\n');
  await mark(page);
  await reloadAndOpenPass(page);
  await expect(baseline(page)).toHaveText(/^Baseline: missing/);
  await expect(button(panel(page), 'Compare')).toBeDisabled();
});
