const { expect } = require('@playwright/test');
const { execFileSync, spawn } = require('node:child_process');
const { createHash, randomBytes, X509Certificate } = require('node:crypto');
const { once } = require('node:events');
const { mkdtempSync, readFileSync, realpathSync, rmSync, writeFileSync } = require('node:fs');
const { request } = require('node:https');
const { tmpdir } = require('node:os');
const { join } = require('node:path');
const { createInterface } = require('node:readline');
const { test: base } = require('./open');
const { button } = require('./discussion');

const test = base.extend({
  privateRoot: [tmpdir(), { scope: 'worker' }],
  tools: [async ({ binary, privateRoot }, use) => {
    const dir = realpathSync(mkdtempSync(join(privateRoot, 'doct-sharing-')));
    const cert = join(dir, 'cert.pem');
    const key = join(dir, 'key.pem');
    try {
      execFileSync('openssl', ['req', '-x509', '-newkey', 'ec', '-pkeyopt', 'ec_paramgen_curve:prime256v1',
        '-nodes', '-days', '1', '-subj', '/CN=127.0.0.1', '-addext', 'subjectAltName=IP:127.0.0.1,DNS:localhost',
        '-keyout', key, '-out', cert]);
      await use({ dir, binary, cert, key });
    } finally {
      rmSync(dir, { recursive: true, force: true });
    }
  }, { scope: 'worker' }],

  // Chromium can pin the worker's ephemeral public key. Firefox and WebKit
  // allow the self-signed loopback server only in this test context.
  ignoreHTTPSErrors: async ({ browserName }, use) => use(browserName !== 'chromium'),
  launchOptions: [async ({ tools, browserName }, use) => {
    if (browserName !== 'chromium') return use({});
    const { publicKey } = new X509Certificate(readFileSync(tools.cert));
    const pin = createHash('sha256').update(publicKey.export({ type: 'spki', format: 'der' })).digest('base64');
    await use({ args: [`--ignore-certificate-errors-spki-list=${pin}`] });
  }, { scope: 'worker' }],

  fileName: ['plan.html', { option: true }],
  assets: [[], { option: true }],
  session: async ({ tools, fileName, assets, workDir }, use) => {
    const file = join(workDir, fileName);
    const access = join(tools.dir, 'access.json');
    const home = join(workDir, 'profile');
    const env = { ...process.env, HOME: home, XDG_CONFIG_HOME: home, DOCT_AUTHOR: undefined,
      DOCT_TOKEN: undefined, DOCT_ORIGIN: undefined };
    const run = (...args) => execFileSync(tools.binary, args, { env, timeout: 10000 });
    const cli = (...args) => {
      // read requires its options before the path.
      args.splice(args[0] === 'read' ? 1 : args.length, 0, '--json');
      return JSON.parse(run(...args));
    };
    let server;
    async function start(users, agents, root) {
      const args = root ? ['workspace', root, 'serve'] : ['serve', file];
      for (const asset of assets) args.push('--asset', asset);
      args.push('--addr', '127.0.0.1:0');
      if (users) {
        writeFileSync(access, JSON.stringify({ users, agents }), { mode: 0o600 });
        args.push('--access', access, '--cert', tools.cert, '--key', tools.key);
      }
      server = spawn(tools.binary, args, { env, stdio: ['ignore', 'pipe', 'inherit'] });
      const timer = setTimeout(() => server.kill('SIGKILL'), 10000);
      try {
        for await (const url of createInterface({ input: server.stdout })) {
          expect(url).toMatch(users ? /^https:\/\/127\.0\.0\.1:\d+$/ : /^http:\/\/127\.0\.0\.1:\d+$/);
          return url;
        }
        throw new Error('doct serve exited without printing a URL');
      } finally {
        clearTimeout(timer);
      }
    }
    try {
      await use({ file, access, cli, run, start });
    } finally {
      if (server && server.exitCode === null && server.signalCode === null) {
        const exited = once(server, 'exit');
        const timer = setTimeout(() => server.kill('SIGKILL'), 5000);
        try {
          server.kill('SIGINT');
          const [code, signal] = await exited;
          expect(code, `doct serve stopped by ${signal}`).toBe(0);
        } finally {
          clearTimeout(timer);
        }
      }
    }
  },
});

const user = (name, role) => ({ name, role, token: randomBytes(32).toString('hex') });
const tokenField = page => page.getByLabel('Access token');

async function signIn(page, actor) {
  await tokenField(page).fill(actor.token);
  await button(page, 'Sign in').click();
  await expect(page.locator('#account')).toContainText(actor.name);
  await expect(page.locator('#account')).toContainText(actor.role);
  await expect(page.locator('#author')).toBeHidden();
  await expect(page.locator('#connection')).toHaveText('Live');
}

async function expectReviewCleared(page) {
  await expect(tokenField(page)).toBeVisible({ timeout: 10000 });
  await expect(tokenField(page)).toHaveValue('');
  await expect(page).toHaveTitle('doct');
  for (const selector of ['#name', '#role', '#permissions', '#filename', '#document', '#cards', '#composer blockquote']) {
    await expect(page.locator(selector)).toHaveText('');
  }
  await expect(page.locator('#message')).toHaveValue('');
}

async function expectSignedOut(page) {
  await expectReviewCleared(page);
  await expect(button(page, 'Sign out')).toBeHidden();
}

// An independent bearer client, not a browser cookie or a hand-written review.
// Trust just this test server; https.request does not follow redirects.
function agentClient(url, cert, token, documentID) {
  const ca = readFileSync(cert);
  const base = documentID ? `${url}/d/${documentID}` : url;
  async function exchange(action) {
    const req = request(base + (action ? '/api/threads' : '/api/document'), {
      ca, method: action ? 'POST' : 'GET',
      headers: { authorization: `Bearer ${token}`, 'content-type': 'application/json' },
    });
    const received = once(req, 'response');
    req.end(JSON.stringify(action));
    const [response] = await received;
    let body = '';
    for await (const chunk of response.setEncoding('utf8')) body += chunk;
    expect(response.statusCode).toBe(200);
    expect(body.includes(token)).toBe(false);
    const result = JSON.parse(body);
    if (documentID) expect(result.document_id).toBe(documentID);
    return result;
  }
  return async action => {
    const snapshot = await exchange();
    const { instance, revision, document_id, threads: [thread] } = snapshot;
    return exchange({ instance, revision, document_id: documentID, expected_document_id: document_id,
      guard: action.op === 'reply' ? undefined : thread.controls[0].guard, ...action });
  };
}

module.exports = { test, user, tokenField, signIn, expectReviewCleared, expectSignedOut, agentClient };
