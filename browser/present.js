const { expect } = require('@playwright/test');
const { execFileSync, spawn } = require('node:child_process');
const { once } = require('node:events');
const { writeFileSync } = require('node:fs');
const { join: joinPath } = require('node:path');
const { createInterface } = require('node:readline');
const { test: base, openLive } = require('./open');
const { button, card, expand, useTool } = require('./discussion');

const test = base.extend({
  presentation: async ({ binary, workDir }, use) => {
    const home = joinPath(workDir, 'profile');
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
    function resume(id, addr = '127.0.0.1:0', assets = []) {
      const args = ['resume', id, '--addr', addr];
      for (const asset of assets) args.push('--asset', asset);
      return start(args);
    }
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

const preview = page => page.locator('#review-preview');
const items = page => page.locator('#review-items > li');
const note = page => page.locator('#cover-note');
const message = page => page.locator('#message');

async function join(page, ready, reviewer = 'Jo') {
  await openLive(page, ready.url);
  await expect(page.locator('#review-title')).toContainText(ready.title);
  await expect(page.locator('#presenter')).toContainText(ready.author);
  const field = page.getByRole('textbox', { name: 'Reviewer', exact: true });
  if (await field.isVisible()) await field.fill(reviewer);
  else {
    const more = page.locator('#review-tools > summary');
    await more.press('Enter');
    await field.fill(reviewer);
    await more.press('Enter');
  }
}

async function inspect(page) {
  if (await page.locator('body').evaluate(el => el.classList.contains('html-presentation'))) {
    await useTool(page, 'Review & send');
  } else await button(page, 'Preview review').press('Enter');
  await expect(preview(page)).toBeVisible();
}

async function coverNote(page, text) {
  await expand(preview(page), 'Cover note');
  await note(page).fill(text);
}

async function queue(page, passage, body) {
  await passage.dblclick();
  await button(page, 'Comment').click();
  await message(page).fill(body);
  await button(page, 'Queue comment').click();
  await expect(message(page)).toBeHidden();
}

async function queueReply(page, id, body) {
  await button(card(page, id), 'Reply').press('Enter');
  await expect(message(page)).toBeFocused();
  await message(page).fill(body);
  await button(page, 'Queue reply').press('Enter');
  await expect(message(page)).toBeHidden();
}

function sealedBytes(request, ...privateText) {
  expect(request.method()).toBe('POST');
  const bytes = request.postDataBuffer();
  const metadata = request.url() + JSON.stringify(request.headers());
  for (const value of privateText) {
    expect(bytes.includes(value)).toBe(false);
    expect(metadata.includes(value)).toBe(false);
  }
  expect(request.headers()['content-type']).toBe('application/octet-stream');
  expect(bytes[0]).toBe(4); // Uncompressed P-256 point.
  expect(bytes.length).toBeGreaterThan(65 + 12 + 16); // Public key, nonce and GCM tag.
  return bytes;
}

async function submissionID(page) {
  const label = await page.locator('#submission-id').textContent();
  expect(label).toMatch(/^Submission [a-zA-Z0-9_-]{16,64}$/);
  return label.slice('Submission '.length);
}

async function submit(page, finish = false) {
  const action = button(preview(page), finish ? 'Confirm finish' : 'Send review');
  await expect(action).toBeEnabled();
  const displayed = await page.evaluate(() => ({
    review_id: document.querySelector('#review-id').textContent,
    document_id: document.querySelector('#review-document').textContent,
    revision: document.querySelector('#review-revision').textContent,
    instance: document.querySelector('#review-instance').textContent,
  }));
  const response = page.waitForResponse('**/api/review');
  await action.press('Enter');
  const result = await response;
  expect(result.ok()).toBe(true);
  await expect(preview(page)).toBeHidden();
  const receipt = await result.json();
  expect(receipt.submission_id).toMatch(/^[a-zA-Z0-9_-]{16,64}$/);
  expect(receipt).toMatchObject({ ...displayed, finish });
  sealedBytes(result.request(), receipt.submission_id, displayed.review_id, displayed.instance);
  return receipt;
}

module.exports = { test, queue, queueReply, join, inspect, preview, items, note, coverNote, message, sealedBytes, submissionID, submit };
