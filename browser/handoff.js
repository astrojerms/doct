const { expect } = require('@playwright/test');
const { execFileSync, spawn } = require('node:child_process');
const { once } = require('node:events');
const http = require('node:http');
const { join } = require('node:path');
const { createInterface } = require('node:readline');

const task = 'storage-design';
const host = join(__dirname, '..', 'examples', 'host.py');

// Keep the example host (and its foreground doct process) alive during the review.
async function serve(env, state, review, { program = host, mode = 'serve', input, crash = false }) {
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

// A leaked ordinary comment would not necessarily appear in the feedback stream.
function observe(binary, env, { path, review_id }, { questions = false } = {}) {
  const names = ['feedback', 'threads'];
  if (questions) names.push('questions');
  const requests = [
    { id: 1, method: 'initialize', params: { protocolVersion: '2025-06-18', capabilities: {},
      clientInfo: { name: 'observer', version: '1' } } },
    { method: 'notifications/initialized' },
    ...names.map((name, i) => ({ id: i + 2, method: 'tools/call', params: { name, arguments: {} } })),
  ];
  const input = requests.map(r => JSON.stringify({ jsonrpc: '2.0', ...r }) + '\n').join('');
  const raw = execFileSync(binary, ['mcp', path, '--as', 'observer', '--review', review_id], { env, input, timeout: 10000 });
  const responses = raw.toString().trim().split('\n').map(line => JSON.parse(line));
  expect(responses).toMatchObject([{ id: 1, result: { protocolVersion: '2025-06-18' } },
    ...names.map((_, i) => ({ id: i + 2 }))]);
  const [feedback, discussion, inventory] = responses.slice(1).map(({ result, error }) => {
    expect(error).toBeUndefined();
    expect(result.isError).not.toBe(true);
    expect(result.content).toMatchObject([{ type: 'text' }]);
    return JSON.parse(result.content[0].text);
  });
  const snapshot = { feedback, threads: discussion.threads };
  if (questions) snapshot.inventory = inventory;
  return snapshot;
}

// The PTY talks to the real listener through this loopback relay. Drop only
// its first committed receipt. Keep both attempts to check the rebind.
async function relay(target, inspect) {
  const attempts = [];
  const upstream = new URL(target);
  const server = http.createServer((req, res) => {
    inspect?.(req);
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

module.exports = { task, host, serve, observe, relay, launch };
