const { expect } = require('@playwright/test');
const { execFileSync, spawn } = require('node:child_process');
const { once } = require('node:events');
const { mkdirSync, readFileSync } = require('node:fs');
const { dirname, join } = require('node:path');
const { createInterface } = require('node:readline');
const { openLive } = require('./open');
const { test } = require('./present');
const { card, message } = require('./discussion');

const task = 'storage-design';
const host = join(__dirname, '..', 'examples', 'host.py');
const reviewer = 'Jo';
const note = 'Please compare a shared database.';
const questions = ['Who coordinates writes?', 'What happens after a crash?', 'What if we share one database?'];
const answers = ['Each worker is the sole writer to its own database.',
  'After a crash, replay the journal from the last checkpoint.',
  'A shared database would need coordination between writers.'];
const ownership = 'one database per worker', recovery = 'crash recovery';
const alternative = 'Consider a shared database.';
const design = Buffer.from(`# Café service\r\n\r\n` +
  `## Storage\r\n\r\nUse **${ownership}**. Test *${recovery}* nightly.\r\n\r\n` +
  `## Storage\r\n\r\nKeep **${ownership}**. Verify *${recovery}* on restart.\r\n\r\n${alternative}`);

// Keep the example host (and its foreground doct process) alive until promotion.
async function serve(env, state, review) {
  const child = spawn('python3', ['-B', host, 'serve', task, state], { env, stdio: ['pipe', 'pipe', 'inherit'] });
  const exited = once(child, 'exit');
  const timer = setTimeout(() => child.kill('SIGINT'), 10000);
  try {
    child.stdin.end(design);
    for await (const line of createInterface({ input: child.stdout })) {
      clearTimeout(timer);
      return await review(JSON.parse(line));
    }
    throw new Error('Host stopped before announcing the review');
  } finally {
    clearTimeout(timer);
    const force = setTimeout(() => child.kill('SIGKILL'), 5000);
    try {
      child.kill('SIGINT');
      const [code, signal] = await exited;
      expect(code, `Host stopped by ${signal}`).toBe(0);
    } finally {
      clearTimeout(force);
    }
  }
}

// Independent read-only observer. Check both tools: a leaked ordinary comment
// would not necessarily appear in the feedback stream.
function observe(binary, env, { path, review_id }) {
  const requests = [
    { id: 1, method: 'initialize', params: { protocolVersion: '2025-06-18', capabilities: {},
      clientInfo: { name: 'observer', version: '1' } } },
    { method: 'notifications/initialized' },
    { id: 2, method: 'tools/call', params: { name: 'feedback', arguments: {} } },
    { id: 3, method: 'tools/call', params: { name: 'threads', arguments: {} } },
  ];
  const input = requests.map(r => JSON.stringify({ jsonrpc: '2.0', ...r }) + '\n').join('');
  const raw = execFileSync(binary, ['mcp', path, '--as', 'observer', '--review', review_id], { env, input, timeout: 10000 });
  const responses = raw.toString().trim().split('\n').map(line => JSON.parse(line));
  expect(responses).toMatchObject([{ id: 1, result: { protocolVersion: '2025-06-18' } }, { id: 2 }, { id: 3 }]);
  const [feedback, discussion] = responses.slice(1).map(({ result, error }) => {
    expect(error).toBeUndefined();
    expect(result.isError).not.toBe(true);
    expect(result.content).toMatchObject([{ type: 'text' }]);
    return JSON.parse(result.content[0].text);
  });
  return { feedback, threads: discussion.threads };
}

async function queuePassage(page, run, body) {
  // Select the rendered text inside emphasis, not its Markdown delimiters.
  await run.evaluate(span => {
    const range = new Range();
    range.selectNodeContents(span.firstChild);
    const selection = getSelection();
    selection.removeAllRanges();
    selection.addRange(range);
  });
  await page.locator('#comment').click();
  await page.locator('#message').fill(body);
  await page.locator('#post').click();
}

async function inspectAnswers(page, threads) {
  for (const thread of threads) {
    const [question, answer] = thread.messages;
    const discussion = card(page, thread.id);
    await expect(message(discussion, question.id)).toContainText(question.body);
    await expect(message(discussion, answer.id)).toContainText(answer.body);
  }
  const [proposal] = threads[0].suggestions;
  const diff = card(page, threads[0].id).locator(`[data-suggestion-id="${proposal.id}"]`);
  await expect(diff.locator('.removed-text')).toHaveText(ownership);
  await expect(diff.locator('.added-text')).toHaveText(proposal.replacement);
}

test('hand off one design across the browser, host, MCP and terminal, then keep it', { tag: '@journey' },
  async ({ page, binary, presentation }, info) => {
    test.skip(process.platform !== 'linux', 'The interactive part requires a Linux PTY');
    const { cli, resume } = presentation;
    const env = { ...presentation.env, PATH: `${dirname(binary)}:${process.env.PATH}` };
    const dir = info.outputPath('task');
    mkdirSync(dir, { mode: 0o700 });
    const state = join(dir, 'state.json');
    const checkpoint = () => JSON.parse(readFileSync(state));
    const poll = (...flags) => {
      const output = execFileSync('python3', ['-B', host, 'poll', task, state, '--mcp', ...flags],
        { env, encoding: 'utf8', timeout: 10000 });
      return output.trim().split('\n').filter(Boolean).map(line => JSON.parse(line));
    };
    const saved = await serve(env, state, async ready => {
      const { review_id, document_id, revision, path, url } = ready;
      const identity = { review_id, document_id };
      const event = { ...identity, revision, author: reviewer };
      const feedback = after => cli('feedback', review_id, '--after', String(after));
      const threads = () => cli('threads', path).threads;
      const terminal = data => execFileSync('python3', ['-B', join(__dirname, 'handoff.py'), binary, url, reviewer],
        { env, input: JSON.stringify(data), timeout: 20000 });
      expect(ready).toMatchObject({ event: 'review.ready', temporary: true, tui: `doct tui ${url}` });
      expect(readFileSync(path)).toEqual(design);
      const before = readFileSync(`${path}.doct.json`);
      await openLive(page, url);
      await expect(page.locator('#review-title')).toContainText(ready.title);
      await page.locator('#author').fill(reviewer);
      // Reverse document order deliberately. Both passages and their headings repeat.
      await queuePassage(page, page.locator('#document strong span[data-start]').last(), questions[0]);
      await queuePassage(page, page.locator('#document em span[data-start]').first(), questions[1]);
      await expect(page.locator('#unsent-count')).toContainText('2 unsent');
      await page.locator('#preview-review').click();
      await page.locator('#cover-note').fill(note);
      await expect(page.locator('#review-items blockquote')).toHaveText([ownership, recovery]);
      await expect(page.locator('#review-items .review-body')).toHaveText(questions.slice(0, 2));
      await expect(page.locator('#cover-note')).toHaveValue(note);

      terminal({ private: [...questions.slice(0, 2), note] });
      expect(threads()).toEqual([]);
      const empty = feedback(0);
      expect(empty).toEqual({ ...identity, cursor: 0, finished: false, events: [] });
      expect(observe(binary, env, ready)).toEqual({ feedback: empty, threads: [] });
      expect(readFileSync(`${path}.doct.json`)).toEqual(before);

      const response = page.waitForResponse(`${url}/api/review`);
      await page.locator('#send-review').click();
      const receipt = await (await response).json();
      expect(receipt).toMatchObject({ ...identity, revision, cursor: 1, finish: false,
        submission_id: expect.stringMatching(/\S/) });
      await expect(page.locator('#review-status')).toContainText('Review sent');
      const sections = cli('outline', path).sections.filter(s => s.heading === 'Storage');
      expect(sections.map(s => s.start)).toEqual([design.indexOf('## Storage'), design.lastIndexOf('## Storage')]);
      expect(sections[0].id).not.toBe(sections[1].id);
      function target(index, quote, start, section) {
        return { body: questions[index], quote, start, end: start + Buffer.byteLength(quote), stale: false,
          heading: section.heading, section_id: section.id, section_start: section.start };
      }
      const published = feedback(0);
      expect(published).toMatchObject({ ...identity, cursor: 1, finished: false, events: [
        { ...event, cursor: 1, event: 'review.submitted', submission_id: receipt.submission_id, note, comments: [
          target(0, ownership, design.lastIndexOf(ownership), sections[1]),
          target(1, recovery, design.indexOf(recovery), sections[0]),
        ] },
      ] });
      const [first] = published.events;
      expect(receipt.thread_ids).toEqual(first.comments.map(c => c.thread_id));
      expect(receipt.thread_ids[0]).not.toBe(receipt.thread_ids[1]);
      expect(observe(binary, env, ready).feedback).toEqual(published);

      // The first invocation exits with a real reply on disk but no processed
      // submission. A new host must reconcile that reply, not post it again.
      expect(poll('--step')).toEqual([]);
      expect(checkpoint().cursor).toBe(0);
      const partial = threads();
      const opening = c => ({ id: c.message_id, author: reviewer, body: c.body });
      const answer = i => ({ author: 'ada', body: answers[i] });
      expect(partial).toMatchObject(first.comments.map((c, i) => ({ id: c.thread_id,
        messages: i ? [opening(c)] : [opening(c), answer(i)] })));
      expect(poll()).toMatchObject([{ task, ...first }]);
      expect(checkpoint().cursor).toBe(1);
      const replied = threads();
      expect(replied[0].messages).toEqual(partial[0].messages);
      expect(replied[1].messages).toMatchObject([opening(first.comments[1]), answer(1)]);
      expect(replied[0].suggestions).toMatchObject([{ author: 'ada', status: 'pending',
        replacement: 'a separate database owned by each worker',
        anchor: { revision, quote: ownership, start: design.lastIndexOf(ownership) } }]);
      expect(replied[1].suggestions || []).toEqual([]);
      expect(feedback(1)).toEqual({ ...identity, cursor: 1, finished: false, events: [] });
      await inspectAnswers(page, replied);
      expect(readFileSync(path)).toEqual(design);

      terminal({ threads: replied, followup: questions[2] });
      await expect(page.locator('#review-state')).toContainText('Review finished');
      const later = feedback(1);
      expect(later).toMatchObject({ ...identity, cursor: 3, finished: true, events: [
        { ...event, cursor: 2, event: 'review.submitted', comments: [
          target(2, alternative, design.indexOf(alternative), sections[1]),
        ] },
        { ...event, cursor: 3, event: 'review.finished', comments: [] },
      ] });
      expect(poll()).toMatchObject(later.events.map(e => ({ task, ...e })));
      expect(checkpoint()).toMatchObject({ cursor: 3, finished: true });
      const history = { ...later, events: [first, ...later.events] };
      expect(new Set(history.events.map(e => e.submission_id)).size).toBe(3);
      expect(feedback(0)).toEqual(history);
      const complete = threads();
      const [followup] = later.events[0].comments;
      expect(complete).toMatchObject([...replied, { id: followup.thread_id, status: 'open',
        messages: [opening(followup), answer(2)] }]);
      await inspectAnswers(page, complete);
      return { identity, revision, history, complete, sidecar: readFileSync(`${path}.doct.json`) };
    });

    const destination = info.outputPath('kept design');
    const promoted = cli('promote', saved.identity.review_id, destination);
    expect(promoted).toMatchObject({ ...saved.identity, temporary: false, path: join(destination, 'review.md') });
    const reopened = await resume(promoted.review_id);
    expect(reopened).toMatchObject({ ...promoted, revision: saved.revision });
    expect(readFileSync(reopened.path)).toEqual(design);
    expect(readFileSync(`${reopened.path}.doct.json`)).toEqual(saved.sidecar);
    expect(cli('threads', reopened.path).threads).toEqual(saved.complete);
    expect(observe(binary, env, reopened).feedback).toEqual(saved.history);
    await openLive(page, reopened.url);
    await expect(page.locator('#review-state')).toContainText('Review finished');
    await inspectAnswers(page, saved.complete);
  });
