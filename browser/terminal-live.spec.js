const { expect } = require('@playwright/test');
const { createHash } = require('node:crypto');
const { mkdirSync, readFileSync, renameSync, writeFileSync } = require('node:fs');
const { join } = require('node:path');
const { test: base, openLive, painted } = require('./open');
const { button, card } = require('./discussion');
const { openTerminal } = require('./terminal-visual/terminal');

const example = join(__dirname, '..', 'docs', 'examples');
const source = readFileSync(join(example, 'queue.md'), 'utf8');
const live = { timeout: 10000 };

const test = base.extend({
  terminal: async ({ context, binary, workDir }, use) => {
    const home = join(workDir, 'terminal');
    mkdirSync(home, { mode: 0o700 });
    const env = { ...process.env, HOME: home, XDG_CONFIG_HOME: home, XDG_STATE_HOME: home,
      DOCT_TOKEN: undefined, DOCT_ORIGIN: undefined, DOCT_AUTHOR: undefined, NO_COLOR: undefined,
      TERM: 'xterm-256color' };
    await use(async (url, review, { discardKeptDraft = false } = {}) => {
      const emulator = await context.newPage();
      const term = await openTerminal(emulator, { binary, args: ['tui', url, '--author', 'Jo'],
        cwd: home, env, cols: 128, rows: 44 });
      // Check the current emulator screen, not a transcript: a partial repaint
      // must not borrow an old target or a draft that has since disappeared.
      async function see(keys, ...markers) {
        if (keys) await term.keys(keys);
        let screen;
        await expect(async () => {
          screen = (await term.lines()).join('\n');
          for (const marker of markers) expect(screen).toContain(marker);
        }).toPass({ ...live, intervals: [25, 50, 100] });
        return screen;
      }
      try {
        await see('', 'connected', 'Review', 'Recover a stalled job');
        await review(see, term);
        if (discardKeptDraft) {
          const warning = await see('q', 'Unsaved draft text will be lost.', 'to discard');
          const code = /Type ([0-9]{6}) to discard/.exec(warning);
          expect(code).not.toBeNull();
          await term.keys(code[1]);
        } else {
          await term.keys('q');
        }
        expect(await term.exited).toBe(0);
      } finally {
        await term.close();
        await emulator.close();
      }
    });
  },
});

test.skip(process.platform !== 'linux', 'Linux PTY');

test('keep a live reply on the Check arrow, not the node or its source text', async ({ page, session, terminal }) => {
  const { file, cli } = session;
  const url = await session.open(source);
  await page.locator('#author').fill('Sam');
  const { revision, artifacts } = cli('artifacts', url);
  const statement = 'A[Check] --> B[Check]';
  const start = Buffer.from(source).indexOf(statement);
  const end = start + statement.length;
  const second = start + statement.lastIndexOf('Check');
  const artifact = { kind: 'flowchart', key: 'id:verify' };
  const diagram = artifacts.findIndex(item => item.key === artifact.key);
  expect(diagram).toBeGreaterThanOrEqual(0);
  const edgeTarget = { kind: 'edge', artifact, element: 'id:compare' };
  const nodeTarget = { kind: 'node', artifact, element: 'B' };
  const question = 'Skip on expiry?', nodeQuestion = 'Empty token?', spelling = 'Rename this label?';
  const incoming = 'Yes, reject expired claims.', reply = 'Agreed, reject early.';
  const jo = body => ({ author: 'Jo', body });
  const sam = { author: 'Sam', body: incoming };
  const edgeLabel = 'Target: edge id:compare';

  await terminal(url, async (see, term) => {
    async function discuss({ kind, element }, body) {
      const index = artifacts[diagram].elements.findIndex(item => item.kind === kind && item.key === element);
      expect(index).toBeGreaterThanOrEqual(0);
      const label = `Target: ${kind} ${element}`;
      await see('Y' + ']'.repeat(diagram) + 'n'.repeat(index + 1), label, 'Artifact: flowchart id:verify', statement);
      await see('\r', label, 'Comment:');
      await see(body + '\r', 'Saved comment', label, body);
    }
    await discuss(edgeTarget, question);
    await discuss(nodeTarget, nodeQuestion);
    // Starting at the chosen node, expose its statement and select the
    // second Check backwards, excluding the brackets and the node ID.
    await see('t', '%% edge: compare', statement);
    await see('$hvhhhhc', 'Comment:');
    await see(spelling + '\r', 'Saved comment', spelling);
    const { threads } = cli('threads', url);
    const evidence = { anchor: { revision, start, quote: statement }, location: { state: 'attached', start, end } };
    expect(threads).toMatchObject([
      { ...evidence, target: edgeTarget, messages: [jo(question)] },
      { ...evidence, target: nodeTarget, messages: [jo(nodeQuestion)] },
      { anchor: { revision, start: second, quote: 'Check' }, location: { state: 'attached', start: second, end: second + 5 },
        messages: [jo(spelling)] },
    ]);
    const [edge, node, text] = threads;
    expect(text).not.toHaveProperty('target');
    const connection = card(page, edge.id), step = card(page, node.id), literal = card(page, text.id);
    const flow = page.locator('figure.document-diagram').first();
    const arrow = flow.locator('[data-edge]').first();
    await literal.getByRole('link').first().press('Enter');
    await expect(flow.locator('details[open] code')).toContainText(statement);
    expect(await painted(page, 'active')).toEqual(['Check']);
    await step.getByRole('link').first().press('Enter');
    await expect(flow.locator('[data-node]').filter({ hasText: 'Check' }).nth(1)).toHaveClass(/artifact-active/);
    await connection.getByRole('link').first().press('Enter');
    await expect(arrow).toHaveClass(/artifact-active/);
    expect(await painted(page, 'active')).toEqual([]);

    await see('[', 'Target: node B', nodeQuestion);
    await see('t[', 'rendered', edgeLabel, question);
    const draft = 'Agreed▏.';
    await see('rAgreed.\x1b[D', 'Reply:', draft);
    await term.resize(80, 24);
    await see('\t', 'Threads focus', draft, question);
    await see('\x0c', 'Focus', draft, edgeLabel);
    await button(connection, 'Reply').click();
    await page.locator('#message').fill(incoming);
    await button(page, 'Post reply').click();
    const screen = await see('', edgeLabel, question, incoming, 'Reply:', draft);
    expect(screen.lastIndexOf(incoming)).toBe(screen.indexOf(incoming));
    await see('\x0c', 'Reader', draft);
    await term.resize(128, 44);
    await see('\x0c', 'Review', draft, incoming, edgeLabel);
    await see(', reject early', 'Agreed, reject early▏.');
    expect(cli('thread', url, edge.id).thread.messages).toMatchObject([jo(question), sam]);
    await expect(connection.locator('.message-body')).toHaveText([question, incoming]);

    await see('\r', 'Saved reply', reply, edgeLabel);
    await expect(connection.locator('.message-body')).toHaveText([question, incoming, reply], live);
    await expect(arrow).toHaveClass(/artifact-active/);
    await expect(step.locator('.message-body')).toHaveText([nodeQuestion]);
    await expect(literal.locator('.message-body')).toHaveText([spelling]);
    const messages = [jo(question), sam, jo(reply)];
    expect(cli('threads', file).threads).toMatchObject([
      { id: edge.id, ...evidence, target: edgeTarget, messages },
      { id: node.id, target: nodeTarget, messages: node.messages },
      { id: text.id, anchor: text.anchor, messages: text.messages },
    ]);

    // A second named edge changes the revision without moving the original.
    // Neither an old location nor an unsent reply may follow the first copy.
    await see('rNot reviewed', 'Reply:', 'Not reviewed');
    writeFileSync(file + '.new', source.replace('    B --> Q', '    %% edge: compare\n    B --> Q'));
    renameSync(file + '.new', file);
    await see('', edgeLabel, 'ambiguous', 'Draft stale', 'Not reviewed');
    await see('\r!', 'Draft stale', 'Not reviewed!');
    await see('\x1b', 'Draft kept');
    await expect(connection.locator('.placement')).toContainText(/ambiguous/i, live);
    await expect(flow.locator('[data-edge].artifact-active, [data-edge].artifact-mark')).toHaveCount(0);
    const changed = cli('threads', url).threads;
    expect(changed).toMatchObject([
      { id: edge.id, target: edgeTarget, anchor: edge.anchor, messages, location: { state: 'ambiguous' } },
      { id: node.id, target: nodeTarget, messages: node.messages, location: { state: 'attached' } },
      { id: text.id, anchor: text.anchor, messages: text.messages },
    ]);
    expect(changed[0].location).not.toHaveProperty('start');
    expect(changed[0].location).not.toHaveProperty('end');
  }, { discardKeptDraft: true });
});

test('discuss a verified region over a URL and revisit it without the grant', async ({ page, session, terminal, workDir }) => {
  const { file, cli, start, stop } = session;
  const asset = 'img/queue.svg';
  const image = readFileSync(join(example, asset));
  const sha256 = createHash('sha256').update(image).digest('hex');
  mkdirSync(join(workDir, 'img'));
  writeFileSync(join(workDir, asset), image);
  writeFileSync(file, source);
  const url = await start(undefined, file, [asset]);
  await openLive(page, url);
  const coords = '7000,3000,3000,3000';
  const label = `Target: region ${coords}`;
  const question = 'Is attempt two clear?';
  await terminal(url, async see => {
    await see('', 'Job 42', 'Preview: unavailable over URL');
    await see('Y', 'Artifact: image id:panel', sha256, 'R region');
    await see('R', 'x,y,width,height', asset);
    await see(coords + '\r', 'Comment:', label);
    await see(question + '\r', 'Saved comment', question, label);
  });
  const [region] = cli('threads', url).threads;
  const target = { kind: 'region', artifact: { kind: 'image', key: 'id:panel' }, image: { path: asset, sha256 },
    rect: { x: 7000, y: 3000, width: 3000, height: 3000 } };
  expect(region).toMatchObject({ target, location: { state: 'attached' }, messages: [{ author: 'Jo', body: question }] });
  const note = card(page, region.id);
  await note.getByRole('link').first().press('Enter');
  await expect(page.locator('#document .region-mark')).toHaveClass(/artifact-active/);
  await expect(note).toContainText(question);

  // Leave the real file beside the review. A new listener has neither the
  // right to display its pixels nor the evidence to offer another rectangle.
  await page.goto('about:blank');
  await stop();
  const fresh = await start();
  await openLive(page, `${fresh}/#thread-${region.id}`);
  await expect(note.locator('.placement')).toContainText(/unverified/i);
  await expect(page.locator('#document img, #document .region-mark')).toHaveCount(0);
  const reply = 'Please spell it out.';
  await terminal(fresh, async see => {
    await see('', label, 'unverified', question);
    await see('Y', 'Artifact: image id:panel', 'Region unavailable');
    await see('R\r', 'Region unavailable · Esc back');
    await see('\x1b', question, label);
    await see('r' + reply + '\r', 'Saved reply', reply);
    await expect(note.locator('.message-body')).toHaveText([question, reply], live);
  });
  expect(cli('threads', fresh).threads).toMatchObject([{ id: region.id, target, anchor: region.anchor,
    location: { state: 'detached' }, messages: [{ body: question }, { author: 'Jo', body: reply }] }]);
});
