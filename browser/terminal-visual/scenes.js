const assert = require('node:assert/strict');
const { join } = require('node:path');
const { setTimeout: delay } = require('node:timers/promises');
const { sha256 } = require('./pixels');

const modes = ['default', 'light', 'dark', 'system', 'no-color', 'reduced', 'granted', 'discussion'];
const sections = [
  ['table', 'Discard its result', 'Who acts?'],
  ['flowchart', 'Discard result', 'Current claim?'],
  ['code', 'return current == offered', 'func canFinish'],
  ['sequence', 'Saved', 'Start timer'],
  ['state', 'finish', 'timeout'],
  ['er', 'attempts', 'contains'],
];
const names = [...modes, 'disabled', ...sections.map(([name]) => name), 'raw', 'mark', 'composer'];

// Text landmarks drive real keys and prevent a capture of the wrong section.
// Only the pixels in the resulting files are used for visual comparisons.
async function scenes(page, term, session, directory, images, before) {
  const { mode, cols, rows, steps } = session;
  let lines;
  const visible = text => lines.some(line => line.includes(text));
  async function act(keys) {
    const previous = keys ? term.writes : 0;
    if (keys) {
      steps.push({ keys });
      await term.keys(keys);
    }
    // Wait for the PTY response, xterm's asynchronous parser and a quiet
    // interval. A read can end midway through an escape or a screen update.
    const until = Date.now() + 5000;
    while (Date.now() < until) {
      const writes = term.writes;
      if (writes === previous) {
        await delay(10);
        continue;
      }
      lines = await term.lines();
      await delay(50);
      if (writes === term.writes && (keys || visible('Recover a stalled job'))) return;
    }
    throw new Error(`${mode}: terminal did not settle at step ${steps.length}`);
  }
  async function snap(name, ...landmarks) {
    for (const text of landmarks) assert(visible(text), `${cols}x${rows}-${name}: missing ${text}`);
    const file = `${cols}x${rows}-${name}.png`;
    const png = await page.locator('.xterm-screen').screenshot({ path: join(directory, file) });
    images[file] = sha256(png);
    steps.push({ file, width: png.readUInt32BE(16), height: png.readUInt32BE(20) });
  }
  // In this unmarked document the TUI paints the reading cursor in reverse
  // video. A visible landmark alone doesn't tell us which block t will open.
  async function assertCursorOn(text) {
    const row = lines.findIndex(line => line.includes(text));
    assert(row >= 0 && await page.evaluate(y => {
      const buffer = window.term.buffer.active;
      const line = buffer.getLine(buffer.viewportY + y);
      for (let x = 0; x < line.length; x++) {
        if (line.getCell(x).isInverse()) return true;
      }
      return false;
    }, row), `${cols}x${rows}: expected reading cursor on ${text}`);
  }
  async function seek(text) {
    for (let n = 0; n < 180; n++) {
      if (visible(text)) return;
      await act('j');
    }
    throw new Error(`Not reached: ${text}`);
  }

  await act();
  if (mode === 'discussion') {
    await act(']');
    // A narrow single-pane review follows the thread into the conversation.
    if (!visible('Recover a stalled job')) await act('\t');
    await snap('mark', 'current claim');
    await act('\t');
    await snap('discussion', 'Sam', 'Mira');
    await act('r');
    await act('What happens if the token expires?');
    await snap('composer', 'What happens');
    await act('\x1b');
  } else if (mode === 'granted') {
    // The table starts immediately after the panel. Bring its header into
    // view to include the bottom of the thumbnail even in 24 rows.
    await seek('Signal');
    await snap('granted', 'Job 42', ...(before ? [] : ['Preview: local snapshot']));
    if (!before) {
      await act(':image previews');
      await act('\r');
      await snap('disabled', 'Preview: hidden');
      await act(':image previews');
      await act('\r');
    }
    for (const [name, tail, detail] of sections) {
      await seek(tail);
      // Include the closing brace or border below the last label.
      const drawing = name === 'flowchart' && !before;
      if (lines.slice(-4).some(line => line.includes(tail))) {
        await act('jj');
        // Keep the border in view, but leave the spacer for the drawing itself.
        if (drawing) await act('kk');
      }
      if (drawing) await assertCursorOn(tail);
      await snap(name, tail, detail);
      if (name === 'flowchart') {
        await act('t');
        if (drawing) await assertCursorOn('```mermaid');
        await seek('D[Discard result]');
        await snap('raw', 'local · raw', 'flowchart LR', '%% id: verify', 'D[Discard result]');
        await act('t');
        if (drawing) await assertCursorOn('Flowchart · t source');
      }
    }
  } else {
    await snap(mode, 'Recover a stalled job', 'Job 42');
  }
  await term.keys('q');
  const status = await Promise.race([term.exited, delay(5000, -1, { ref: false })]);
  assert.equal(status, 0, `${mode}: doct did not quit cleanly`);
}

module.exports = { modes, names, scenes };
