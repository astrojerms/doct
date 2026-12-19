const { expect } = require('@playwright/test');
const { execFileSync, spawn } = require('node:child_process');
const { once } = require('node:events');
const { mkdirSync, readFileSync, writeFileSync } = require('node:fs');
const http = require('node:http');
const { dirname, join } = require('node:path');
const { createInterface } = require('node:readline');
const { openLive } = require('./open');
const { test } = require('./present');
const { card, message } = require('./discussion');

const task = 'storage-design';
const host = join(__dirname, '..', 'examples', 'host.py');
const agent = join(__dirname, '..', 'examples', 'agent.py');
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
async function serve(env, state, review, { program = host, mode = 'serve', input = design, crash = false } = {}) {
  const child = spawn('python3', ['-B', program, mode, task, state],
    { env, detached: crash, stdio: ['pipe', 'pipe', 'inherit'] });
  const exited = once(child, 'close');
  const timer = setTimeout(() => child.kill('SIGINT'), 10000);
  try {
    child.stdin.end(input);
    for await (const line of createInterface({ input: child.stdout })) {
      clearTimeout(timer);
      return await review(JSON.parse(line));
    }
    throw new Error('Host stopped before announcing the review');
  } finally {
    clearTimeout(timer);
    const force = setTimeout(() => child.kill('SIGKILL'), 5000);
    try {
      if (crash) {
        // Stop both the supervisor and its listener, not the worker or PTY.
        if (child.exitCode === null && child.signalCode === null) process.kill(-child.pid, 'SIGKILL');
        expect(await exited).toEqual([null, 'SIGKILL']);
      } else {
        child.kill('SIGINT');
        const [code, signal] = await exited;
        expect(code, `Host stopped by ${signal}`).toBe(0);
      }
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

async function composePassage(page, run, body) {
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
}

async function queuePassage(page, run, body) {
  await composePassage(page, run, body);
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
  async ({ page, binary, presentation, workDir }) => {
    test.skip(process.platform !== 'linux', 'The interactive part requires a Linux PTY');
    const { cli, resume } = presentation;
    const env = { ...presentation.env, PATH: `${dirname(binary)}:${process.env.PATH}` };
    const dir = join(workDir, 'task');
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
      await expect(page.locator('#host-status')).toContainText(/Manual.*Check my doct review/);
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

    const destination = join(workDir, 'kept design');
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

// The PTY talks to the real listener through this loopback relay. Drop only
// its first committed receipt. Keep both attempts to check the rebind.
async function relay(target) {
  const attempts = [];
  const upstream = new URL(target);
  const server = http.createServer((req, res) => {
    const post = req.url === '/api/review' && req.method === 'POST';
    const body = [];
    const forward = http.request(upstream, {
      method: req.method, path: req.url, headers: { ...req.headers, host: upstream.host, 'accept-encoding': 'identity' },
    }, response => {
      if (!post) {
        res.writeHead(response.statusCode, response.headers);
        response.pipe(res);
        return;
      }
      const reply = [];
      response.on('data', chunk => reply.push(chunk));
      response.on('end', () => {
        const receipt = Buffer.concat(reply);
        attempts.push({ body: JSON.parse(Buffer.concat(body)), status: response.statusCode,
          receipt: response.statusCode === 200 ? JSON.parse(receipt) : receipt.toString() });
        if (attempts.length === 1) return res.destroy();
        res.writeHead(response.statusCode, response.headers);
        res.end(receipt);
      });
    });
    forward.on('error', () => res.destroy());
    res.on('close', () => forward.destroy());
    if (post) req.on('data', chunk => body.push(chunk));
    req.pipe(forward);
  });
  server.listen(0, '127.0.0.1');
  await once(server, 'listening');
  return { url: `http://127.0.0.1:${server.address().port}`, attempts, close() {
    server.close();
    server.closeAllConnections();
  } };
}

// Pause before both real MCP replies so the clients can observe the worker.
// Withhold the second result until the test kills the entire worker group.
const holdReplies = `#!/usr/bin/env python3
import json, os, subprocess, sys, time
from pathlib import Path
doct = os.environ['TEST_DOCT']
if sys.argv[1] != 'mcp':
    os.execv(doct, [doct, *sys.argv[1:]])
gate = Path(__file__).parent
with subprocess.Popen([doct, *sys.argv[1:]], stdin=subprocess.PIPE, stdout=subprocess.PIPE) as mcp:
    for line in sys.stdin.buffer:
        request = json.loads(line)
        name = request.get('params', {}).get('name')
        if name == 'outline':
            while not (gate / 'inspected').exists():
                time.sleep(0.01)
        writing = name == 'reply'
        if writing:
            second = (gate / 'first-done').exists()
            release = gate / ('release-second' if second else 'release-first')
            while not release.exists():
                time.sleep(0.01)
        mcp.stdin.write(line)
        mcp.stdin.flush()
        if 'id' not in request:
            continue
        result = mcp.stdout.readline()
        if writing:
            if second:
                # No more requests can arrive while the worker awaits this result.
                sys.stdin.buffer.read()
                break
            (gate / 'first-done').touch()
        sys.stdout.buffer.write(result)
        sys.stdout.buffer.flush()
`;

// The worker's stdio MCP and feedback wait belong to it, not to the listener.
function launch(env, args, children) {
  const child = spawn('python3', ['-B', ...args], { env, detached: true, stdio: ['pipe', 'pipe', 'inherit'] });
  const exited = once(child, 'close');
  const lines = createInterface({ input: child.stdout })[Symbol.asyncIterator]();
  function kill() {
    if (child.exitCode === null && child.signalCode === null) process.kill(-child.pid, 'SIGKILL');
  }
  const timeout = setTimeout(kill, 45000);
  child.once('close', () => clearTimeout(timeout));
  children.push({ kill, exited });
  return {
    kill, exited,
    send(value) { child.stdin.write(JSON.stringify(value) + '\n'); },
    async next() {
      const line = await lines.next();
      if (line.done) throw new Error(`${args[0]} stopped before completing the handoff`);
      return line.value;
    },
  };
}

async function visitAnswer(page, answer, evidence) {
  await expect(page.locator('#reply-alert')).toContainText('1 new reply');
  await expect(page).toHaveTitle(/^\(1\) /);
  await page.locator('#jump-reply').press('Enter');
  const entry = page.locator(`#message-${answer.id}`);
  await expect(entry).toBeFocused();
  await expect(entry).toContainText(evidence);
  await expect(page).not.toHaveTitle(/^\(1\) /);
}

test('continue one saved task through a lost send, worker result and listener', { tag: '@journey' },
  async ({ page, binary, presentation, workDir }) => {
    test.skip(process.platform !== 'linux', 'The interactive part requires a Linux PTY');
    test.setTimeout(60000);
    const owner = 'Aster coordinates writes for every shard.';
    const crash = 'After a crash, replay the Juniper journal.';
    const retention = 'Retain backups for seventeen days.';
    const source = `# Café service\n\n**Writer ownership**\n\n${owner}\n\n## Recovery\n\n${crash}\n\n*Spare capacity*\n\n## Backups\n\n${retention}`;
    const round = { question: 'Who coordinates writes?', followup: 'How do we recover after a crash?',
      other: 'How long do we retain backups?', note: 'Check the design evidence.' };
    const { cli } = presentation;
    const env = { ...presentation.env, PATH: `${dirname(binary)}:${process.env.PATH}`,
      XDG_STATE_HOME: presentation.env.HOME };
    const dir = join(workDir, 'continuation');
    mkdirSync(dir, { mode: 0o700 });
    const state = join(dir, 'state.json');
    const checkpoint = () => JSON.parse(readFileSync(state));
    const children = [];
    const follow = [agent, 'follow', task, state];
    const hostStatus = page.locator('#host-status');
    const reminder = 'Check my doct review';
    const open = async ready => {
      await openLive(page, ready.url);
      await page.locator('#author').fill(reviewer);
      await expect(hostStatus).toContainText('Host disconnected');
      await expect(hostStatus).toContainText(reminder);
    };
    let proxy, terminal;
    const stage = async (name, value = {}) => {
      terminal.send(value);
      expect(await terminal.next()).toBe(name);
    };
    try {
      const saved = await serve(env, state, async ready => {
        const { path, url, revision, review_id, document_id, instance } = ready;
        const identity = { review_id, document_id, revision };
        expect(instance).toBeTruthy();
        expect(checkpoint()).toMatchObject({ ...identity, task, path, author: 'ada', cursor: 0, finished: false });
        await open(ready);
        writeFileSync(join(dir, 'doct'), holdReplies, { mode: 0o700 });
        const worker = launch({ ...env, PATH: `${dir}:${env.PATH}`, TEST_DOCT: binary }, follow, children);
        await expect(hostStatus).toContainText('Host waiting');
        await expect(hostStatus).not.toContainText(reminder);
        const heartbeat = () => JSON.parse(readFileSync(join(`${state}.activity`, `${review_id}.json`)));
        const waiting = heartbeat();
        expect(waiting).toEqual({ review_id, document_id, instance, phase: 'waiting', cursor: 0, beat: expect.any(Number) });
        await expect.poll(() => heartbeat().beat).toBeGreaterThan(waiting.beat);
        proxy = await relay(url);
        terminal = launch(env, [join(__dirname, 'handoff.py'), binary, proxy.url, reviewer], children);
        await stage('waiting', round);

        await queuePassage(page, page.locator('#document strong span[data-start]'), round.question);
        await page.locator('#preview-review').click();
        const response = page.waitForResponse(`${url}/api/review`);
        await page.locator('#send-review').click();
        const receipt = await (await response).json();
        expect(receipt).toMatchObject({ ...identity, instance, cursor: 1, finish: false });
        const [id] = receipt.thread_ids;
        await expect(hostStatus).toContainText('Host reviewing');
        await stage('reviewing');
        writeFileSync(join(dir, 'inspected'), '');
        await expect(hostStatus).toContainText('Host responding');
        await expect(hostStatus).not.toContainText(reminder);
        await stage('responding');
        // Read before the worker can replace the sidecar. Compare with
        // the independent observer after the reply commits.
        const first = cli('feedback', review_id);
        expect(first).toMatchObject({ review_id, document_id, cursor: 1, finished: false, events: [
          { ...identity, cursor: 1, submission_id: receipt.submission_id, event: 'review.submitted', author: reviewer,
            comments: [{ thread_id: id, quote: 'Writer ownership', body: round.question, stale: false }] },
        ] });
        writeFileSync(join(dir, 'release-first'), '');
        expect(JSON.parse(await worker.next())).toEqual({ ...first.events[0], task });
        const initial = cli('thread', path, id).thread;
        expect(initial.messages).toMatchObject([
          { id: first.events[0].comments[0].message_id, author: reviewer, body: round.question },
          { author: 'ada', body: expect.stringContaining(owner) },
        ]);
        await visitAnswer(page, initial.messages[1], owner);
        await stage('private', initial.messages[1].id);
        const before = observe(binary, env, ready);
        expect(before.feedback).toEqual(first);
        expect(before.threads).toMatchObject([{ id, messages: initial.messages }]);
        await expect(page.locator('body')).not.toContainText(round.followup);
        await expect(hostStatus).toContainText('Host waiting');

        await stage('interrupted');
        expect(proxy.attempts).toHaveLength(1);
        const [post] = proxy.attempts;
        expect(post).toMatchObject({ status: 200, receipt: { ...identity, cursor: 2, instance, finish: false } });
        const second = cli('feedback', review_id).events[1];
        const [reply] = second.replies;
        const [other] = second.comments;
        expect(second).toMatchObject({ ...identity, cursor: 2, event: 'review.submitted', author: reviewer,
          submission_id: post.receipt.submission_id, note: round.note,
          replies: [{ index: 0, thread_id: id, body: round.followup, stale: false }],
          comments: [{ body: round.other, quote: retention, stale: false }] });
        expect(post.receipt.reply_ids).toEqual([reply.message_id]);
        expect(post.receipt.thread_ids).toEqual([other.thread_id]);
        await expect(hostStatus).toContainText('Host responding');
        await expect.poll(() => checkpoint().pending?.actions[0]?.guard).toBeTruthy();
        const pending = checkpoint();
        expect(pending).toMatchObject({ ...identity, task, cursor: 1, finished: false,
          pending: { submission_id: second.submission_id, cursor: 2 } });
        const [action] = pending.pending.actions;
        expect(action).toMatchObject({ message_id: reply.message_id, thread_id: id, revision,
          text: expect.stringContaining(crash), guard: expect.any(String),
          before: [...initial.messages.map(m => m.id), reply.message_id] });
        expect(action.result_id).toBeUndefined();

        // Observe a real answer while composing on an unrelated passage.
        const privateText = 'Not part of either round';
        await composePassage(page, page.locator('#document em span[data-start]'), privateText);
        const editor = page.locator('#message');
        await editor.press('ArrowLeft');
        writeFileSync(join(dir, 'release-second'), '');
        await expect(page.locator('#reply-alert')).toContainText('1 new reply');
        worker.kill();
        expect(await worker.exited).toEqual([null, 'SIGKILL']);
        await expect(editor).toBeFocused();
        await expect(editor).toHaveValue(privateText);
        expect(await editor.evaluate(el => el.selectionStart)).toBe(privateText.length - 1);
        const partial = cli('threads', path).threads;
        expect(partial).toMatchObject([{ id, messages: [...initial.messages,
          { id: reply.message_id, author: reviewer, body: round.followup }, { author: 'ada', body: action.text }] },
        { id: other.thread_id, messages: [{ id: other.message_id, author: reviewer, body: round.other }] }]);
        expect(checkpoint()).toEqual(pending);
        await page.locator('#cancel').click();
        await visitAnswer(page, partial[0].messages[3], crash);
        await expect(hostStatus).toContainText('Host disconnected', { timeout: 12000 });
        await expect(hostStatus).toContainText(reminder);
        expect(readFileSync(path, 'utf8')).toBe(source);
        return { ready, first: first.events[0], second, partial, pending };
      }, { program: agent, input: source, crash: true });

      await serve(env, state, async ready => {
        const { review_id, document_id, revision, instance, path } = ready;
        expect(ready).toMatchObject({ ...saved.ready, instance: expect.any(String) });
        expect(instance).not.toBe(saved.ready.instance);
        expect(checkpoint()).toEqual(saved.pending);
        await open(ready);
        await stage('reconciled', saved.second);
        expect(proxy.attempts).toHaveLength(2);
        const [lost, retry] = proxy.attempts;
        expect(retry).toEqual({ status: 200, body: { ...lost.body, instance }, receipt: { ...lost.receipt, instance } });
        expect(cli('threads', path).threads).toEqual(saved.partial);
        const worker = launch(env, follow, children);
        terminal.send({});
        expect(JSON.parse(await worker.next())).toEqual({ ...saved.second, task });
        expect(await terminal.next()).toBe('answered');
        await expect(hostStatus).toContainText('Host waiting');
        const complete = cli('threads', path).threads;
        expect(complete[0]).toEqual(saved.partial[0]);
        const [question, answer] = complete[1].messages;
        expect(question).toEqual(saved.partial[1].messages[0]);
        expect(answer).toMatchObject({ author: 'ada', body: expect.stringContaining(retention) });
        await visitAnswer(page, answer, retention);
        for (const [m, evidence] of [[complete[0].messages[1], owner], [complete[0].messages[3], crash], [answer, retention]]) {
          const start = Buffer.from(source).indexOf(evidence);
          expect(m.body).toContain(`Source bytes [${start}, ${start + Buffer.byteLength(evidence)}):`);
        }
        expect(checkpoint()).toMatchObject({ task, cursor: 2, finished: false, pending: null });
        terminal.send({});
        expect(await terminal.exited).toEqual([0, null]);
        await expect(page.locator('#review-state')).toContainText('Review finished');
        expect(proxy.attempts).toHaveLength(3);
        expect(proxy.attempts[2].receipt).toMatchObject({ instance, cursor: 3, finish: true });
        const history = cli('feedback', review_id);
        expect(history).toEqual({ review_id, document_id, cursor: 3, finished: true, events: [
          saved.first, saved.second, expect.objectContaining({ event: 'review.finished', cursor: 3,
            review_id, document_id, revision, author: reviewer, comments: [],
            submission_id: proxy.attempts[2].receipt.submission_id }),
        ] });
        expect(new Set(history.events.map(e => e.submission_id)).size).toBe(3);
        expect(JSON.parse(await worker.next())).toEqual({ ...history.events[2], task });
        expect(await worker.exited).toEqual([0, null]);
        expect(checkpoint()).toMatchObject({ task, cursor: 3, finished: true, pending: null });
        const final = observe(binary, env, ready);
        expect(final.feedback).toEqual(history);
        expect(final.threads.map(t => t.messages)).toEqual([saved.partial[0].messages, [question, answer]]);
        expect(cli('threads', path).threads).toEqual(complete);
        expect(readFileSync(path, 'utf8')).toBe(source);
      }, { program: agent, mode: 'resume', input: '' });
    } finally {
      for (const child of children) child.kill();
      proxy?.close();
      await Promise.all(children.map(child => child.exited));
    }
  });
