const { chromium } = require('@playwright/test');
const assert = require('node:assert/strict');
const { execFileSync } = require('node:child_process');
const { copyFileSync, existsSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } = require('node:fs');
const { tmpdir } = require('node:os');
const { join, resolve } = require('node:path');
const { parseArgs } = require('node:util');
const { compare, sha256 } = require('./pixels');
const { modes, names, scenes } = require('./scenes');
const { appearance, openTerminal } = require('./terminal');

const string = { type: 'string' };
const { values: options } = parseArgs({ options: {
  before: string, after: string, sha: string, output: string, approve: string, 'capture-only': { type: 'boolean' },
} });
const grids = [[80, 24], [128, 44]];
const baseline = 'dcdb9c38cb3c915a98ed502b9ef46dabfc0f9a8a';
const workingTree = '0'.repeat(40);
const examples = resolve(__dirname, '../../docs/examples');
const docs = {
  'queue.md': '4cee05c17cbd1bf39f41b672791138e43781a0b74768c783c1dee9458c7f3436',
  'img/queue.svg': '8c91f0d4cb48fefd3f13cf677c45b03242a5175667faf8b859e1fd4b79ceeb6d',
};
const discussion = join(__dirname, 'discussion.json');
const digest = file => sha256(readFileSync(file));
const sidecar = digest(discussion);
const fonts = {
  'DejaVuSansMono.ttf': 'c805f9436dbc268644c1d9584f01a601a653e028e08fd74b9b949f6cf8304d88',
  'DejaVuSansMono-Bold.ttf': '3a3c502eeff669a231549e80df9f7c49de109bafe303170409e905d0b31a38fe',
  'DejaVuSansMono-Oblique.ttf': '3d7955616e69721f7edb8e1b7a580f8fbd7d737111c6b54266ddc1d9ef13202f',
  'DejaVuSansMono-BoldOblique.ttf': 'a5251173370e30760e6919711dcd33e149d216ca4814eb74332bda03fcc7e834',
};
const browserArgs = ['--font-render-hinting=none', '--disable-lcd-text', '--force-color-profile=srgb'];
const screen = { viewport: { width: 1600, height: 1000 }, deviceScaleFactor: 1, offline: true };

// Don't label screenshots with a revision supplied only by the caller. A Go
// install from the tagged module can have a version instead of VCS fields.
function identify(binary, revision, before) {
  const metadata = execFileSync('go', ['version', '-m', binary], { encoding: 'utf8' });
  assert(/\tpath\tgithub\.com\/astrojerms\/doct\/cmd\/doct\n/.test(metadata), 'Expected a doct binary');
  if (!before && revision === workingTree) return 'uncommitted working tree';
  const vcs = metadata.match(/\tbuild\tvcs\.revision=([a-f0-9]+)\n/);
  if (before && !vcs) {
    assert(/\tmod\tgithub\.com\/astrojerms\/doct\tv0\.16\.0\t/.test(metadata), 'Expected installed v0.16.0');
  } else {
    assert.equal(vcs?.[1], revision, 'Binary does not match requested revision');
    assert(metadata.includes('\tbuild\tvcs.modified=false'), 'Expected a clean checkout');
  }
  return revision;
}

async function capture(browser, output, label, revision, binary) {
  binary = resolve(binary);
  const before = label === 'before';
  revision = identify(binary, revision, before);
  const directory = join(output, label);
  mkdirSync(directory);
  const result = { revision, binarySHA256: digest(binary), sessions: [], images: {} };
  for (const [cols, rows] of grids) {
    for (const mode of modes) {
      const cwd = mkdtempSync(join(tmpdir(), 'doct-terminal-'));
      const page = await browser.newPage(screen);
      let term;
      try {
        mkdirSync(join(cwd, 'img'));
        for (const [file, hash] of Object.entries(docs)) {
          copyFileSync(join(examples, file), join(cwd, file));
          assert.equal(digest(join(cwd, file)), hash, `Unexpected queue fixture: ${file}`);
        }
        const args = ['tui', 'queue.md'];
        if (mode !== 'default') args.push('--asset', 'img/queue.svg');
        const review = join(cwd, 'queue.md.doct.json');
        if (mode === 'discussion') {
          copyFileSync(discussion, review);
          args.push('--author', 'Jules');
        }
        const preferences = ['light', 'dark', 'system'].includes(mode) ? { theme: mode } : null;
        const config = join(cwd, '.config');
        if (preferences) {
          mkdirSync(join(config, 'doct'), { recursive: true });
          writeFileSync(join(config, 'doct/settings.json'), JSON.stringify(preferences));
        }
        const environment = { LANG: 'C.UTF-8', LC_ALL: 'C.UTF-8', TZ: 'UTC', TERM: 'xterm-256color', COLORTERM: 'truecolor' };
        if (mode === 'no-color') environment.NO_COLOR = '1';
        if (mode === 'reduced') {
          environment.TERM = 'xterm';
          delete environment.COLORTERM;
        }
        const session = { cols, rows, mode, args, preferences, environment, steps: [] };
        result.sessions.push(session);
        const env = { ...environment, PATH: '/usr/bin:/bin', HOME: cwd, XDG_CONFIG_HOME: config };
        term = await openTerminal(page, { binary, args, cwd, env, cols, rows });
        await scenes(page, term, session, directory, result.images, before);
        for (const [file, hash] of Object.entries(docs)) assert.equal(digest(join(cwd, file)), hash);
        if (mode === 'discussion') assert.equal(digest(review), sidecar);
        else assert(!existsSync(review), 'Reading created a sidecar');
      } finally {
        await term?.close();
        await page.close();
        rmSync(cwd, { recursive: true });
      }
    }
    console.log(`${label}: captured ${cols}x${rows}`);
  }
  return result;
}

async function main() {
  process.umask(0o077);
  const { approve, before, after, output, sha } = options;
  if (approve) {
    assert(!process.env.CI && Object.keys(options).length === 1, 'Approval is a separate, local step only');
  } else {
    assert(after && output && /^[a-f0-9]{40}$/.test(sha), 'Supply --after BINARY --sha FULL_SHA --output NEW_DIRECTORY [--before BINARY]');
    if (process.env.CI) assert(before && sha !== workingTree && !options['capture-only'], 'CI requires a paired comparison at a commit');
    for (const [font, hash] of Object.entries(fonts)) {
      assert.equal(digest(join('/usr/share/fonts/truetype/dejavu', font)), hash, `Expected DejaVu Sans Mono 2.37: ${font}`);
    }
    mkdirSync(output);
  }
  const browser = await chromium.launch({ args: browserArgs });
  try {
    let settings;
    if (approve) {
      settings = JSON.parse(readFileSync(join(approve, 'settings.json'), 'utf8'));
      assert.deepEqual(settings.grids, grids);
      assert.deepEqual(settings.fonts, fonts);
      assert.deepEqual(settings.appearance, appearance);
      assert.equal(settings.before?.revision, baseline, 'Review the paired before and after images first');
      for (const [cols, rows] of grids) {
        for (const name of names) {
          // v0.16.0 has no preview toggle.
          if (name === 'disabled') continue;
          const file = `${cols}x${rows}-${name}.png`;
          assert.equal(digest(join(approve, 'before', file)), settings.before.images[file]);
        }
      }
    } else {
      settings = {
        grids, docs, sidecar, fonts, appearance, screen, browserArgs,
        chromium: browser.version(), playwright: require('@playwright/test/package.json').version,
        xterm: require('@xterm/xterm/package.json').version, node: process.version,
        python: execFileSync('/usr/bin/python3', ['-I', '--version'], { encoding: 'utf8' }).trim(),
      };
      if (before) settings.before = await capture(browser, output, 'before', baseline, before);
      settings.after = await capture(browser, output, 'after', sha, after);
      writeFileSync(join(output, 'settings.json'), JSON.stringify(settings, null, 2) + '\n');
      if (options['capture-only']) return;
    }
    await compare(await browser.newPage(screen), approve || output, settings, names, approve);
    console.log(approve ? 'Imported reviewed terminal screenshots' : 'Terminal pixels match reviewed screenshots');
  } finally {
    await browser.close();
  }
}

main().catch(error => {
  console.error(error);
  process.exitCode = 1;
});
