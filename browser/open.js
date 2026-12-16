const { test: base, expect } = require('@playwright/test');
const { execFileSync, spawn } = require('node:child_process');
const { once } = require('node:events');
const { mkdtempSync, realpathSync, rmSync, writeFileSync } = require('node:fs');
const { tmpdir } = require('node:os');
const { join } = require('node:path');
const { createInterface } = require('node:readline');

async function gotoReview(page, url) {
  // Until WebKit fixes https://bugs.webkit.org/show_bug.cgi?id=325840, a
  // fast COOP response can swap processes before the navigation starts.
  // Let WebKit report the document request first, then send it unchanged.
  if (page.context().browser().browserType().name() === 'webkit') {
    const document = new URL(url);
    document.hash = '';
    await page.route(document.href, route => route.continue(), { times: 1 });
  }
  const response = await page.goto(url);
  expect(response.headers()['cross-origin-opener-policy']).toBe('same-origin');
}

async function openLive(page, url) {
  // doct connects on pageshow. Let the scripts load before waiting for the snapshot.
  await gotoReview(page, url);
  await expect(page.locator('#connection')).toHaveText('Live');
}

const test = base.extend({
  // TMPDIR and Playwright's output parent can be aliases (e.g. /var on macOS).
  // Resolve only the directories created for the test, never individual inputs.
  workDir: async ({}, use, info) => use(realpathSync(info.outputPath())),

  binary: [async ({}, use) => {
    const dir = realpathSync(mkdtempSync(join(tmpdir(), 'doct-browser-')));
    const binary = join(dir, 'doct');
    try {
      execFileSync('go', ['build', '-o', binary, './cmd/doct'], { cwd: join(__dirname, '..') });
      await use(binary);
    } finally {
      rmSync(dir, { recursive: true, force: true });
    }
  }, { scope: 'worker' }],

  session: async ({ binary, page, workDir }, use) => {
    const file = join(workDir, 'plan.md');
    const home = join(workDir, 'profile');
    const env = { ...process.env, HOME: home, XDG_CONFIG_HOME: home, DOCT_AUTHOR: undefined,
      DOCT_TOKEN: undefined, DOCT_ORIGIN: undefined };
    const cli = (...args) => JSON.parse(execFileSync(binary, [...args, '--json'], { env, timeout: 10000 }));
    let server;
    async function start(addr = '127.0.0.1:0', path = file, assets = []) {
      const args = ['serve', path, '--addr', addr];
      for (const asset of assets) args.push('--asset', asset);
      server = spawn(binary, args, { env, stdio: ['ignore', 'pipe', 'inherit'] });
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
      await openLive(page, url);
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

// Compute WCAG text contrast from the actual foreground and painted surface,
// rather than testing color tokens independently of the elements using them.
async function checkContrast(page, selectors = [
  '#document p', '#connection', '#commands', '.card .status', '.card time', '.message-body p', '.card .reply'
]) {
  for (const selector of selectors) {
    const sample = page.locator(selector).first();
    await expect(sample).toBeVisible();
    const ratio = await sample.evaluate(el => {
      const luminance = color => {
        const [r, g, b] = color.match(/[\d.]+/g).map(c => {
          const s = Number(c) / 255;
          return s <= 0.04045 ? s / 12.92 : ((s + 0.055) / 1.055) ** 2.4;
        });
        return 0.2126 * r + 0.7152 * g + 0.0722 * b;
      };
      const text = luminance(getComputedStyle(el).color);
      while (getComputedStyle(el).backgroundColor === 'rgba(0, 0, 0, 0)') el = el.parentElement;
      const surface = luminance(getComputedStyle(el).backgroundColor);
      return (Math.max(text, surface) + 0.05) / (Math.min(text, surface) + 0.05);
    });
    expect(ratio, selector).toBeGreaterThanOrEqual(4.5);
  }
}

module.exports = { test, gotoReview, openLive, painted, checkContrast };
