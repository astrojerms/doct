const { expect } = require('@playwright/test');
const { execFileSync, spawn } = require('node:child_process');
const { once } = require('node:events');
const { writeFileSync } = require('node:fs');
const { join } = require('node:path');
const { createInterface } = require('node:readline');
const { test: base } = require('./open');
const { button } = require('./discussion');

const test = base.extend({
  presentation: async ({ binary, workDir }, use) => {
    const home = join(workDir, 'profile');
    const env = { ...process.env, HOME: home, XDG_CONFIG_HOME: home, DOCT_AUTHOR: undefined,
      DOCT_TOKEN: undefined, DOCT_ORIGIN: undefined };
    const cli = (...args) => JSON.parse(execFileSync(binary, [...args, '--json'], { env, timeout: 10000 }));
    let server;
    async function start(args, input) {
      server = spawn(binary, [...args, '--json'], { env, stdio: ['pipe', 'pipe', 'inherit'] });
      server.stdin.end(input);
      const timer = setTimeout(() => server.kill('SIGKILL'), 10000);
      try {
        for await (const line of createInterface({ input: server.stdout })) {
          const ready = JSON.parse(line);
          expect(ready.event).toBe('review.ready');
          return ready;
        }
        throw new Error(`doct ${args[0]} exited before readiness`);
      } finally {
        clearTimeout(timer);
      }
    }
    function present(source, { file, title = 'Design', author = 'Host', assets = [] } = {}) {
      const args = ['present'];
      if (file) {
        writeFileSync(file, source);
        args.push(file);
      }
      for (const asset of assets) args.push('--asset', asset);
      return start([...args, '--title', title, '--author', author], file ? undefined : source);
    }
    const resume = (id, addr = '127.0.0.1:0') => start(['resume', id, '--addr', addr]);
    async function stop() {
      if (!server || server.exitCode !== null || server.signalCode !== null) return;
      const exited = once(server, 'exit');
      const timer = setTimeout(() => server.kill('SIGKILL'), 5000);
      try {
        server.kill('SIGINT');
        const [code, signal] = await exited;
        expect(code, `presentation stopped by ${signal}`).toBe(0);
      } finally {
        clearTimeout(timer);
      }
    }
    try {
      await use({ env, cli, present, resume, stop });
    } finally {
      await stop();
    }
  },
});

async function queue(page, passage, body) {
  await passage.dblclick();
  await button(page, 'Comment').click();
  await page.locator('#message').fill(body);
  await button(page, 'Queue comment').click();
  await expect(page.locator('#message')).toBeHidden();
}

module.exports = { test, queue };
