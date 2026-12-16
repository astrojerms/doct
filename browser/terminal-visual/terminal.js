const { spawn } = require('node:child_process');
const { once } = require('node:events');
const { join } = require('node:path');

const appearance = { fontFamily: 'DejaVu Sans Mono', fontSize: 15, cursorBlink: false };

// The browser page *is* the emulator. All terminal output, including partial
// UTF-8 sequences, goes through xterm's parser, never through an HTML template.
async function openTerminal(page, { binary, args, cwd, env, cols, rows }) {
  await page.setContent('<!doctype html><body style="margin:0"></body>');
  await page.addStyleTag({ path: require.resolve('@xterm/xterm/css/xterm.css') });
  await page.addScriptTag({ path: require.resolve('@xterm/xterm') });
  let child;
  function send(command) {
    if (child?.stdin.writable) child.stdin.write(JSON.stringify(command) + '\n');
  }
  await page.exposeFunction('ptyInput', send);
  await page.evaluate(async options => {
    await document.fonts.ready;
    const term = window.term = new Terminal(options);
    term.open(document.body);
    term.onData(data => window.ptyInput(data));
    term.onResize(({ cols, rows }) => window.ptyInput([cols, rows]));
    term.focus();
  }, { cols, rows, ...appearance });

  child = spawn('python3', [join(__dirname, 'pty_bridge.py'), cols, rows, binary, ...args], {
    cwd, env, stdio: ['pipe', 'pipe', 'inherit'],
  });
  const exited = once(child, 'close').then(([status]) => status);
  let writes = 0;
  let pending = Promise.resolve();
  child.stdout.on('data', chunk => {
    writes++;
    pending = pending.then(() => page.evaluate(data => new Promise(resolve => {
      term.write(Uint8Array.fromBase64(data), resolve);
    }), chunk.toString('base64')));
  });
  return {
    exited,
    get writes() { return writes; },
    keys: keys => page.evaluate(keys => term.input(keys, true), keys),
    resize: (cols, rows) => page.evaluate(([cols, rows]) => term.resize(cols, rows), [cols, rows]),
    async lines() {
      await pending;
      return page.evaluate(() => {
        const buffer = term.buffer.active;
        return Array.from({ length: term.rows }, (_, i) => buffer.getLine(buffer.viewportY + i).translateToString(true));
      });
    },
    async close() {
      child.stdin.end();
      await exited;
      await pending;
    },
  };
}

module.exports = { appearance, openTerminal };
