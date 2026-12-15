const { test: base, expect } = require('@playwright/test');
const { execFileSync, spawn } = require('node:child_process');
const { once } = require('node:events');
const { mkdtempSync, rmSync, writeFileSync } = require('node:fs');
const { tmpdir } = require('node:os');
const { join } = require('node:path');
const { createInterface } = require('node:readline');

const test = base.extend({
  binary: [async ({}, use) => {
    const dir = mkdtempSync(join(tmpdir(), 'doct-browser-'));
    const binary = join(dir, 'doct');
    try {
      execFileSync('go', ['build', '-o', binary, './cmd/doct'], { cwd: join(__dirname, '..') });
      await use(binary);
    } finally {
      rmSync(dir, { recursive: true, force: true });
    }
  }, { scope: 'worker' }],

  session: async ({ binary, page }, use, info) => {
    const file = info.outputPath('plan.md');
    const home = info.outputPath('profile');
    const env = { ...process.env, HOME: home, XDG_CONFIG_HOME: home, DOCT_AUTHOR: undefined,
      DOCT_TOKEN: undefined, DOCT_ORIGIN: undefined };
    const cli = (...args) => JSON.parse(execFileSync(binary, [...args, '--json'], { env, timeout: 10000 }));
    let server;
    async function start(addr = '127.0.0.1:0', path = file) {
      server = spawn(binary, ['serve', path, '--addr', addr], { env, stdio: ['ignore', 'pipe', 'inherit'] });
      const timer = setTimeout(() => server.kill('SIGKILL'), 10000);
      try {
        for await (const url of createInterface({ input: server.stdout })) return url;
        throw new Error('doct serve exited without printing a URL');
      } finally {
        clearTimeout(timer);
      }
    }
    async function stop() {
      if (!server || server.exitCode !== null || server.signalCode !== null) return;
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
    async function open(source) {
      writeFileSync(file, source);
      const url = await start();
      await page.goto(url);
      await expect(page.locator('#document p').first()).toBeVisible();
      return url;
    }
    try {
      await use({ file, cli, open, start, stop });
    } finally {
      await stop();
    }
  },
});

const painted = (page, name = 'threads') => page.evaluate(key =>
  [...(CSS.highlights.get(key) || [])].map(range => range.toString()), name);

module.exports = { test, painted };
