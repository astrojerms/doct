const { expect } = require('@playwright/test');
const { execFileSync } = require('node:child_process');
const { readFileSync, unlinkSync, writeFileSync } = require('node:fs');
const { dirname, join } = require('node:path');
const { pathToFileURL } = require('node:url');
const { test, openLive, painted } = require('./open');
const { button, card, change } = require('./discussion');

// Non-JSON commands must use the same private profile as session.cli.
function profile(file) {
  const home = join(dirname(file), 'profile');
  return { ...process.env, HOME: home, XDG_CONFIG_HOME: home, DOCT_AUTHOR: undefined,
    DOCT_TOKEN: undefined, DOCT_ORIGIN: undefined };
}

function compare(binary, { file }, name, before, after, ...args) {
  const output = join(dirname(file), name + '.html');
  execFileSync(binary, ['compare', file, before, after, ...args, '--html', '-o', output],
    { env: profile(file), timeout: 10000 });
  return pathToFileURL(output);
}

async function offline(page, ...reports) {
  const context = page.context();
  await context.setOffline(true);
  const requests = [];
  context.on('request', request => {
    const url = request.url();
    if (!url.startsWith('data:') && !reports.some(report => report.href === url)) requests.push(url);
  });
  return requests;
}

function discuss({ cli, file }, snapshot, target, ...args) {
  return cli('comment', file, '--author', 'Jo', '--body', 'Private design question',
    '--target', JSON.stringify(target), '--revision', snapshot.revision,
    '--expected-document-id', snapshot.document_id, ...args).thread.id;
}

const placement = (page, id) => page.locator('#threads section').filter({ hasText: id });
const side = (page, name) => page.getByRole('article', { name, exact: true });

// Check the painted destination, not just the source or the identical Run labels.
// The two fixed arrows identify the steps even if layout reorders them.
async function destination(drawing) {
  await expect(drawing.locator('[data-node]').filter({ hasText: 'Run' })).toHaveCount(2);
  return drawing.evaluate(svg => {
    const centers = [...svg.querySelectorAll('[data-node]')].filter(node => node.textContent.includes('Run'))
      .map(node => node.getBoundingClientRect()).map(r => [r.x + r.width / 2, r.y + r.height / 2]);
    function nearest(label) {
      const edge = [...svg.querySelectorAll('[data-edge]')].find(group => group.textContent.includes(label));
      const tip = edge.querySelector('polygon').getBoundingClientRect();
      const distances = centers.map(([x, y]) => Math.hypot(x - tip.x - tip.width / 2, y - tip.y - tip.height / 2));
      return distances.indexOf(Math.min(...distances));
    }
    return ['first', 'second'].filter(label => nearest(label) === nearest('retry'));
  });
}

test('inspect a rerouted branch and today’s placements in either direction offline', async ({ binary, page, session }) => {
  const { file, cli } = session;
  const flow = ['```mermaid', 'flowchart LR', '%% id: route', 'B[Run]', 'C[Run]',
    'A -->|first| B', 'A -->|second| C', 'X -->|retry| B', '```', ''].join('\n');
  const revised = flow.replace('B[Run]\nC[Run]', 'C[Run]\nB[Run]').replace('retry| B', 'retry| C');
  const paragraph = 'Keep the worker on standby.\n\n';
  const long = 'strategy'.repeat(36);
  const source = `Use a queue.\n\n${paragraph}${flow}\n${long}Alpha`;
  writeFileSync(file, source);
  cli('init', file);
  const first = cli('checkpoint', file).entry.id;
  const snapshot = cli('artifacts', file);
  const member = (kind, statement) => snapshot.artifacts[0].elements.find(element =>
    element.kind === kind && source.slice(element.start, element.end) === statement).target;
  const node = discuss(session, snapshot, member('node', 'B[Run]'));
  const edge = discuss(session, snapshot, member('edge', 'X -->|retry| B'));
  const removed = cli('comment', file, '--quote', 'queue', '--body', 'Deleted question').thread.id;
  const resolved = cli('comment', file, '--quote', 'standby', '--body', 'Retired question').thread.id;
  writeFileSync(file, `Prefer a log.\n\n${revised}\n${paragraph}${long}Omega\n`);
  const second = cli('checkpoint', file).entry.id;
  // These decisions postdate both selections. They must not come from a historical sidecar.
  change(session, 'delete-thread', removed);
  change(session, 'unhighlight', resolved);
  cli('resolve', file, resolved);
  const text = cli('comment', file, '--quote', 'worker', '--body', 'Private reply').thread.id;
  writeFileSync(file, 'Unselected checkpoint\n');
  const other = cli('checkpoint', file).entry.id;
  writeFileSync(file, 'Private working draft\n');
  const forward = compare(binary, session, 'forward', first, second);
  const reverse = compare(binary, session, 'reverse', second, first);
  const html = readFileSync(forward, 'utf8');
  for (const secret of [dirname(file), other, removed, 'Unselected checkpoint', 'Private working draft',
    'Deleted question', 'Private reply', 'Private design question', 'Retired question']) {
    expect(html).not.toContain(secret);
  }
  writeFileSync(file, `${flow}\n${flow}`);
  const duplicate = compare(binary, session, 'duplicate', first, 'current');
  const requests = await offline(page, forward, reverse, duplicate);
  await page.setViewportSize({ width: 360, height: 720 });
  await page.goto(forward.href);
  const jump = page.getByRole('link', { name: 'Source', exact: true });
  for (let i = 0; i < 10 && !await jump.evaluate(el => el === document.activeElement); i++) {
    await page.keyboard.press('Tab');
  }
  await expect(jump).toBeFocused();
  await page.keyboard.press('Enter');
  const diff = page.locator('#source');
  await expect(diff).toBeFocused();
  await expect(diff).toBeInViewport();
  for (const [kind, prose, arrow, tail] of [['removed', 'Use a queue.', 'retry| B', 'Alpha'],
    ['added', 'Prefer a log.', 'retry| C', 'Omega']]) {
    const blocks = diff.locator(`.${kind}:visible`);
    await expect(blocks.first()).toContainText(kind === 'removed' ? 'Removed' : 'Added');
    for (const part of [prose, `X -->|${arrow}`, long + tail]) {
      await expect(blocks.filter({ hasText: part }).first()).toBeVisible();
    }
    expect(await blocks.evaluateAll(rows => rows.every(row => row.scrollWidth <= row.clientWidth &&
      [...row.querySelectorAll('pre')].every(pre => pre.scrollWidth <= pre.clientWidth)))).toBe(true);
  }
  for (const [name, id, route, letter] of [['Before', first, 'first', 'B'], ['After', second, 'second', 'C']]) {
    const article = side(page, name);
    await expect(article).toContainText(id);
    const figure = article.locator('.document-diagram');
    const drawing = figure.locator('svg.diagram');
    await expect(drawing).toBeVisible();
    expect(await destination(drawing)).toEqual([route]);
    await figure.locator('summary').press('Enter');
    const code = figure.locator('details code');
    await expect(code).toBeVisible();
    await expect(code).toContainText(`X -->|retry| ${letter}`);
  }
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
  for (const moved of [node, text]) await expect(placement(page, moved)).toContainText(/\bmoved\b/i);
  await expect(placement(page, edge)).toContainText(/\blost\b/i);
  await expect(placement(page, edge)).toContainText(/detached/i);
  await expect(placement(page, resolved)).toContainText(/resolved.*highlight removed/i);
  await page.setViewportSize({ width: 1280, height: 800 });
  await page.goto(reverse.href);
  await expect(diff.locator('.added').filter({ hasText: 'X -->|retry| B' })).toBeVisible();
  await expect(diff.locator('.removed').filter({ hasText: 'X -->|retry| C' })).toBeVisible();
  await expect(placement(page, edge)).toContainText(/regained/i);
  await page.goto(duplicate.href);
  await expect(placement(page, node)).toContainText(/ambiguous/i);
  await expect(placement(page, node)).not.toContainText(/\bmoved\b/i);
  expect(requests).toEqual([]);
});

test('compare captured pixels, changed regions and unavailable evidence without a working image', async ({ binary, page, session, workDir }) => {
  const { file, cli } = session;
  const panel = join(workDir, 'panel.png');
  const grant = ['--asset', 'panel.png'];
  const [red, blue] = await page.evaluate(() => ['#ff0000', '#0000ff'].map(color => {
    const canvas = document.createElement('canvas');
    const ctx = canvas.getContext('2d');
    ctx.fillStyle = color;
    ctx.fillRect(0, 0, canvas.width, canvas.height);
    return canvas.toDataURL().split(',')[1];
  }));
  writeFileSync(file, '![Panel](panel.png)\n');
  cli('init', file);
  writeFileSync(panel, red, 'base64');
  const before = cli('checkpoint', file, ...grant).entry.id;
  const snapshot = cli('artifacts', file, ...grant);
  const [image] = snapshot.artifacts;
  const reference = discuss(session, snapshot, image.target, ...grant);
  const region = discuss(session, snapshot, { kind: 'region', artifact: image.target.artifact, image: image.image,
    rect: { x: 5000, y: 0, width: 5000, height: 5000 } }, ...grant);
  writeFileSync(panel, blue, 'base64');
  const after = cli('checkpoint', file, ...grant).entry.id;
  const missing = cli('checkpoint', file).entry.id;
  unlinkSync(panel);
  const changed = compare(binary, session, 'changed', before, after);
  const incomplete = compare(binary, session, 'incomplete', before, missing);
  const requests = await offline(page, changed, incomplete);
  await page.goto(changed.href);
  for (const [name, color] of [['Before', [255, 0, 0, 255]], ['After', [0, 0, 255, 255]]]) {
    const picture = side(page, name).locator('img[alt="Panel"]');
    await expect(picture).toBeVisible();
    expect(await picture.evaluate(async img => {
      await img.decode();
      const ctx = document.createElement('canvas').getContext('2d');
      ctx.drawImage(img, 0, 0);
      return [...ctx.getImageData(1, 1, 1, 1).data];
    })).toEqual(color);
  }
  await expect(page.locator('#images')).toContainText('panel.png');
  await expect(page.locator('#images')).toContainText(/\bchanged\b/i);
  await expect(placement(page, reference)).toContainText(/unchanged/i);
  await expect(placement(page, region)).toContainText(/\blost\b/i);
  await expect(placement(page, region)).toContainText(/changed/i);
  await page.goto(incomplete.href);
  await expect(side(page, 'Before').locator('img[alt="Panel"]')).toBeVisible();
  await expect(side(page, 'After').locator('img')).toHaveCount(0);
  await expect(side(page, 'After').locator('.document-image.unavailable')).toContainText('Panel');
  await expect(placement(page, region)).toContainText(/unverified/i);
  expect(requests).toEqual([]);
});

test('keep hostile Markdown and unsupported diagram instructions passive and readable', async ({ binary, page, session }) => {
  const { file, cli } = session;
  const remote = 'https://outside.invalid/probe';
  const directive = `click A "${remote}"`;
  writeFileSync(file, '```mermaid\nflowchart LR\nA --> B\n```\n');
  cli('init', file);
  const id = cli('checkpoint', file).entry.id;
  const hostile = '</pre><script>window.didRun=true</script>';
  writeFileSync(file, ['```mermaid', 'flowchart LR', 'A --> B', directive, '```', '', hostile, '',
    `<img src="${remote}" onerror="window.didRun=true">`, '', `![Remote](${remote})`, '',
    '![Local](file:///private.png)', '', '[Open](javascript:window.didRun=true)', '', 'End of review.'].join('\n'));
  const report = compare(binary, session, 'broken', id, 'current');
  const requests = await offline(page, report);
  await page.goto(report.href);
  await expect(side(page, 'Before').locator('svg.diagram')).toBeVisible();
  const after = side(page, 'After');
  await expect(after.locator('svg.diagram')).toHaveCount(0);
  await expect(after.locator('.document-diagram.unavailable pre:visible')).toContainText(directive);
  await expect(after.getByRole('region', { name: 'After preview' })).toContainText('End of review.');
  await page.locator('summary').filter({ hasText: 'After Markdown' }).press('Enter');
  await expect(page.locator('details[open] pre:visible').filter({ hasText: hostile })).toBeVisible();
  await expect(page.locator('img, iframe, object, form, input, [onerror], a[href^="javascript:" i]')).toHaveCount(0);
  expect(await page.evaluate(() => window.didRun)).toBeUndefined();
  expect(requests).toEqual([]);
});

test('refresh a live discussion after local saves and a confirmed restore, without disclosing history', async ({ binary, page, session, workDir }) => {
  const { file, cli } = session;
  writeFileSync(file, 'Private early draft.\n');
  cli('init', file);
  const hidden = cli('checkpoint', file).entry.id;
  const original = 'Use a **queue** for delivery.\n';
  writeFileSync(file, original);
  const { thread } = cli('comment', file, '--quote', 'queue', '--body', 'Who retries?');
  const url = await session.start();
  await openLive(page, url);
  const note = card(page, thread.id);
  await expect(note).toContainText('Who retries?');
  const selected = cli('checkpoint', file).entry.id;
  if (process.platform === 'linux') {
    execFileSync('python3', ['-I', '-B', join(__dirname, '..', 'e2e', 'revision_editor.py'), binary, workDir, 'publish', file],
      { env: profile(file), timeout: 20000 });
    await expect(page.locator('#document')).toContainText('Published by editor.');
    await expect.poll(() => painted(page)).toEqual(['queue']);
  }
  writeFileSync(file, 'Use a **log** instead.\n');
  await expect(page.locator('#document strong')).toHaveText('log');
  await expect(note).toContainText(/detached/i);
  const { guard } = cli('restore', file, selected);
  await page.getByLabel('Author', { exact: true }).fill('Sam');
  await button(note, 'Reply').click();
  await page.getByRole('textbox', { name: 'Reply' }).fill('The dispatcher retries.');
  await button(page, 'Post reply').click();
  await expect(note).toContainText('The dispatcher retries.');
  await expect(page.locator('#document strong')).toHaveText('log');
  cli('restore', file, selected, '--confirm', guard);
  await expect(page.locator('#document strong')).toHaveText('queue');
  await expect.poll(async () => [...await painted(page), ...await painted(page, 'active')]).toContain('queue');
  await expect(note).toContainText('The dispatcher retries.');
  const snapshot = await (await page.request.get(`${url}/api/document`)).json();
  expect(snapshot.markdown).toBe(original);
  const body = JSON.stringify(snapshot);
  for (const privateValue of [hidden, selected, guard, 'Private early draft.', workDir]) {
    expect(body).not.toContain(privateValue);
  }
});

function roundReport(binary, { file }, name, ...args) {
  const output = join(dirname(file), name + '.html');
  execFileSync(binary, ['round', file, ...args, '--html', '-o', output], { env: profile(file), timeout: 10000 });
  return pathToFileURL(output);
}

// Watch for policy violations: every script and style must match its hash.
function violations(page) {
  const errors = [];
  page.on('console', message => { if (/Content.Security.Policy/i.test(message.text())) errors.push(message.text()); });
  page.on('pageerror', error => errors.push(error.message));
  return errors;
}

test('follow source-only changes and outstanding work from an offline report', async ({ binary, page, session }) => {
  const { file, cli } = session;
  writeFileSync(file, 'é [Read](old) next.\n');
  cli('init', file);
  const { guard } = cli('round', file, '--as', 'Jo');
  const { entry } = cli('round', file, '--as', 'Jo', '--mark-reviewed', guard);
  writeFileSync(file, 'é [Read]() next.\n');
  const { thread } = cli('comment', file, '--quote', 'next', '--body', 'Private question');
  const { suggestion } = cli('suggest', file, thread.id, '--with', 'private proposal');
  const report = roundReport(binary, session, 'removed', '--as', 'Jo');
  const reverse = compare(binary, session, 'added', 'current', entry.id);
  const requests = await offline(page, report, reverse);
  const errors = violations(page);
  for (const url of [reverse, report]) {
    await page.goto(url.href);
    const preview = page.getByRole('region', { name: 'Inline changes preview' });
    await expect(preview).toHaveText('é Read next.');
    await expect(preview.locator('del,ins')).toHaveCount(0);
    await expect(page.locator('#v1')).toContainText('Visible only in source');
    for (const [name, prefix] of [['Before', 'b'], ['After', 'a']]) {
      const removed = (url === report) === (name === 'Before');
      const link = page.locator('#c1').getByRole('link', { name: `${name} source, bytes [10, ${removed ? 13 : 10})` });
      await link.click();
      const mark = page.locator(`#${prefix}1`);
      await expect(mark).toBeVisible();
      await expect(mark).toHaveText(removed ? 'old' : '⁁ change 1');
    }
  }
  await page.getByRole('link', { name: 'Work', exact: true }).click();
  const group = page.locator('#work section');
  await expect(group).toHaveCount(1);
  const id = await group.locator('h3 code').innerText();
  expect(cli('thread', file, id).thread.id).toBe(thread.id);
  await expect(group.locator('li code')).toHaveText([thread.messages[0].id, suggestion.id]);
  expect(await page.content()).not.toMatch(/Private question|private proposal/);
  expect(errors).toEqual([]);
  expect(requests).toEqual([]);
});

test('keep equivalent entity spellings in source while marking a real change offline', async ({ binary, page, session }) => {
  const { file, cli } = session;
  writeFileSync(file, '[1&#46;2&#46;3](hidden)\n\n# Heading\n\n1&#46;2&#46;3\n');
  cli('init', file);
  const first = cli('checkpoint', file).entry.id;
  writeFileSync(file, '[1.2.3](hidden)\n\n# Heading\n\n1.9.3\n');
  const report = compare(binary, session, 'entities', first, 'current');
  const requests = await offline(page, report);
  await page.goto(report.href);
  const preview = page.getByRole('region', { name: 'Inline changes preview' });
  await expect(preview.locator('a')).toHaveText('1.2.3');
  await expect(preview.locator('h1')).toHaveText('Heading');
  await expect(page.locator('#v1')).toContainText('Visible only in source');
  for (const [name, id, text] of [['Before', 'b1', '&#46;2&#46;'], ['After', 'a1', '.2.']]) {
    await page.locator('#v1').getByRole('link', { name }).click();
    await expect(page.locator(`#${id}`)).toBeVisible();
    await expect(page.locator(`#${id}`)).toHaveText(text);
  }
  await page.locator('#c2').getByRole('link', { name: 'In the document' }).click();
  await expect(preview.locator('del')).toHaveText('Removed .2.');
  await expect(preview.locator('ins')).toHaveText('.9.');
  expect(requests).toEqual([]);
});

test('keep multiline trailing whitespace in source without striking unchanged code offline', async ({ binary, page, session }) => {
  const { file, cli } = session;
  writeFileSync(file, '```\nfoo\nbar\nbaz\n```\n\nUse old.\n');
  cli('init', file);
  const first = cli('checkpoint', file).entry.id;
  writeFileSync(file, '```\nfoo  \nbar\t\nbaz  \n```\n\nUse new.\n');
  const report = compare(binary, session, 'spacing', first, 'current');
  const requests = await offline(page, report);
  await page.goto(report.href);
  const preview = page.getByRole('region', { name: 'Inline changes preview' });
  await expect(preview.locator('pre')).toHaveText('foo bar baz');
  await expect(preview.locator('del')).toHaveText('Removed old');
  await expect(preview.locator('ins')).toHaveText('new');
  const change = page.locator('#v1');
  await expect(change).toContainText('Visible only in source');
  for (const [name, id, text] of [['Before', 'b1', '\nbar\nbaz'], ['After', 'a1', '  \nbar\t\nbaz  ']]) {
    await change.getByRole('link', { name }).click();
    const mark = page.locator(`#${id}`);
    await expect(mark).toBeInViewport();
    expect(await mark.textContent()).toBe(text);
  }
  expect(requests).toEqual([]);
});

test('place only rendered removals at the old paragraph boundary offline', async ({ binary, page, session }) => {
  const { file, cli } = session;
  const old = '**bold** [guide](destination)';
  const tail = '\n\n# Heading\n';
  writeFileSync(file, `A ${old}${tail}`);
  cli('init', file);
  const { guard } = cli('round', file, '--as', 'Jo');
  cli('round', file, '--as', 'Jo', '--mark-reviewed', guard);
  writeFileSync(file, `A${tail}`);
  const report = roundReport(binary, session, 'paragraph', '--as', 'Jo');
  const requests = await offline(page, report);
  await page.goto(report.href);
  await page.locator('#c1').getByRole('link', { name: 'In the document' }).click();
  const preview = page.getByRole('region', { name: 'Inline changes preview' });
  await expect(preview.locator('p del')).toHaveText('Removed bold guide');
  await expect(preview.locator('h1')).toHaveText('Heading');
  await expect(preview.locator('del [data-start], del a')).toHaveCount(0);
  await page.locator('#c1').getByRole('link', { name: /Before source/ }).click();
  await expect(page.locator('#b1')).toHaveText(old);
  expect(requests).toEqual([]);
});

test('read inline changes in a narrow offline comparison and round report', async ({ binary, page, session }) => {
  const { file, cli } = session;
  writeFileSync(file, '# Plan\n\nShip the old plan.\n\nSome *text* here.\n\nKeep this.\n\nFinal paragraph.\n');
  cli('init', file);
  const first = cli('checkpoint', file).entry.id;
  const missing = roundReport(binary, session, 'first-round', '--as', 'jo');
  const guard = cli('round', file, '--as', 'jo').guard;
  cli('round', file, '--as', 'jo', '--mark-reviewed', guard);
  writeFileSync(file, '# Plan\n\nShip the new plan.\n\nSome **text** here.\n\nKeep this.\n');
  const report = compare(binary, session, 'inline', first, 'current');
  const round = roundReport(binary, session, 'second-round', '--as', 'jo');
  await page.setViewportSize({ width: 360, height: 740 });
  const requests = await offline(page, report, round, missing);
  const errors = violations(page);

  for (const url of [report, round]) {
    await page.goto(url.href);
    const inline = page.getByRole('region', { name: 'Inline changes preview' });
    await expect(inline.locator('ins')).toHaveText('new');
    await expect(inline.locator('.change-tag[id]')).toHaveText(['Change 1 · changed', 'Change 3 · removed']);
    await expect(page.locator('#v2')).toContainText('Visible only in source');
    await expect(page.locator('#c1 pre')).toHaveText(['old', 'new']);
    const removed = inline.locator('del');
    await expect(removed).toHaveText(['Removed old', 'Removed Final paragraph.']);
    // Removed copies stay out of selections; mapped runs hold current bytes only.
    expect(await removed.first().evaluate(node => getComputedStyle(node).userSelect)).toBe('none');
    expect(await inline.locator('del span[data-start]').count()).toBe(0);
    // Step from the change index to the exact source on each side.
    await page.locator('#c1').getByRole('link', { name: /Before source/ }).click();
    await expect(page.locator('#b1')).toBeVisible();
    await expect(page.locator('#b1')).toHaveText('old');
    await page.locator('#c3').getByRole('link', { name: /After source/ }).click();
    await expect(page.locator('#a3')).toBeVisible();
    await page.locator('#c1').getByRole('link', { name: 'In the document' }).click();
    await expect(page.locator('#v1')).toBeInViewport();
    expect(await page.evaluate(() => document.scrollingElement.scrollWidth <= innerWidth)).toBe(true);
  }
  await expect(page.locator('#baseline')).toHaveText('available');
  await expect(page.getByRole('article', { name: 'Current', exact: true })).toContainText('Ship the new plan.');
  const text = await page.content();
  for (const secret of [file, dirname(file), guard]) expect(text).not.toContain(secret);

  await page.goto(missing.href);
  await expect(page.locator('#baseline')).toHaveText('missing');
  await expect(page.locator('#inline')).toHaveCount(0);
  await expect(page.getByText('Nothing to compare against yet')).toBeVisible();
  expect(errors).toEqual([]);
  expect(requests).toEqual([]);
});
