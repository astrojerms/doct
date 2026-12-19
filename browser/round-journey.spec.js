const { expect } = require('@playwright/test');
const { execFileSync, spawn } = require('node:child_process');
const { once } = require('node:events');
const { readFileSync, writeFileSync } = require('node:fs');
const { join } = require('node:path');
const { createInterface } = require('node:readline');
const { test, openLive } = require('./open');
const { button, card, message } = require('./discussion');

// Scripted fixtures. The journey checks what the real binary, browser and
// terminal did with them and attaches those executed results separately.
const storage = 'Use one database per worker.';
const alerts = 'Page the on-call engineer when the queue stalls.';
const owners = 'The platform team owns the queue.';
const recovery = 'Replay the journal after a crash.';
const kept = 'Keep completed jobs for fourteen days.';
const limit = n => `Cap each batch at ${n} items.`;
const design = sections => `# Queue design\n\n${sections.map(([h, p]) => `## ${h}\n\n${p}\n`).join('\n')}`;
// Storage, Alerts and Owners keep their surrounding bytes in every revision,
// so their discussions stay attached; Recovery and Retention do not.
const head = [['Storage', storage], ['Workers', 'Workers run in separate processes.'], ['Alerts', alerts],
  ['Owners', owners], ['Scaling', 'Add workers as load grows.']];
const revisionA = design([...head, ['Recovery', recovery], ['Limits', limit(500)],
  ['Retention', 'Keep completed jobs for seven days.']]);
const revisionB = revisionA.replace(limit(500), limit(200));
// C deletes Recovery and separately rewrites Retention.
const revisionC = design([...head, ['Limits', limit(200)], ['Retention', kept]]);
const scheduler = 'Use one database per worker; the scheduler coordinates writes.';

const panel = page => page.getByRole('region', { name: 'Review pass' });
const baseline = page => page.locator('#round-baseline');
const changes = page => page.getByRole('list', { name: 'Changes since your pass' });
const proposal = (note, id) => note.locator(`.suggestion[data-suggestion-id="${id}"]`);

// The same private profile as the session fixture, for the PTY and MCP.
function profile(workDir) {
  const home = join(workDir, 'profile');
  return { ...process.env, HOME: home, XDG_CONFIG_HOME: home, DOCT_AUTHOR: undefined,
    DOCT_TOKEN: undefined, DOCT_ORIGIN: undefined };
}

// One bound stdio MCP session as the agent, with commenter access only.
function agent(binary, env, file, ...calls) {
  const requests = [
    { id: 1, method: 'initialize', params: { protocolVersion: '2025-06-18', capabilities: {},
      clientInfo: { name: 'round-agent', version: '1' } } },
    { method: 'notifications/initialized' },
    ...calls.map(([name, args], i) => ({ id: i + 2, method: 'tools/call', params: { name, arguments: args } })),
  ];
  const input = requests.map(r => JSON.stringify({ jsonrpc: '2.0', ...r }) + '\n').join('');
  const raw = execFileSync(binary, ['mcp', file, '--as', 'Agent', '--role', 'commenter'], { env, input, timeout: 10000 });
  const responses = raw.toString().trim().split('\n').map(line => JSON.parse(line));
  expect(responses.map(r => r.id)).toEqual(requests.filter(r => r.id).map(r => r.id));
  return responses.slice(1);
}

function tools(binary, env, file, ...calls) {
  return agent(binary, env, file, ...calls).map(({ result, error }) => {
    expect(error).toBeUndefined();
    expect(result.isError).not.toBe(true);
    return result.content[0].text;
  });
}

// Jo's terminal: e2e/round_journey.py in a real PTY, one step at a time.
function terminal(binary, env, dir, doc) {
  const child = spawn('python3', ['-I', '-B', join(__dirname, '..', 'e2e', 'round_journey.py'), binary, dir, 'browser', doc],
    { env, stdio: ['pipe', 'pipe', 'inherit'] });
  const lines = createInterface({ input: child.stdout })[Symbol.asyncIterator]();
  async function step(request, at = {}) {
    child.stdin.write(JSON.stringify(request) + '\n');
    for (;;) {
      const { value, done } = await lines.next();
      if (done) throw new Error(`terminal step ${request.step} failed`);
      const line = JSON.parse(value);
      if (line.done === request.step) return;
      const act = at[line.stage];
      if (!act) throw new Error(`terminal step ${request.step}: unexpected ${value}`);
      child.stdin.write(JSON.stringify((await act()) ?? {}) + '\n');
    }
  }
  async function close() {
    child.stdin.end();
    const [code] = await once(child, 'close');
    expect(code).toBe(0);
  }
  return { step, close, kill: () => child.kill('SIGKILL') };
}

test('return to a revised design with two reviewers across the browser, terminal, CLI and MCP', { tag: '@journey' },
  async ({ binary, page, session, workDir }, info) => {
    const { file, cli, start } = session;
    const env = profile(workDir);
    const executed = [];
    const requests = [];
    page.on('request', r => requests.push({ headers: r.headers(), body: r.postData() ?? '' }));

    writeFileSync(file, revisionA);
    cli('init', file);
    const comment = (quote, author, body) => cli('comment', file, '--quote', quote, '--author', author, '--body', body).thread;
    const storageThread = comment(storage, 'Jo', 'Who coordinates writes?');
    const alertsThread = comment(alerts, 'Jo', 'Which rotation?');
    const recoveryThread = comment(recovery, 'Lee', 'How long does replay take?');
    const ownersThread = comment(owners, 'Lee', 'Which team is on call?');
    const question = storageThread.messages[0].id;

    // Lee starts in the browser without a baseline and keeps a live pass at A.
    const url = await start();
    const origin = new URL(url).origin;
    await openLive(page, url);
    await page.getByLabel('Author', { exact: true }).fill('Lee');
    await page.locator('#round > summary').press('Enter');
    await expect(baseline(page)).toHaveText(/^Baseline: missing/);
    await expect(page.locator('#round-hint')).toContainText('doct round PATH --as HANDLE');
    await expect(button(panel(page), 'Compare')).toBeDisabled();
    await button(page, 'Remaining work').click();
    const work = page.getByRole('dialog', { name: 'Remaining work' });
    for (const thread of [storageThread, alertsThread, recoveryThread, ownersThread]) {
      await expect(work).toContainText(thread.messages[0].id);
    }
    await button(work, 'Close').click();
    await button(panel(page), 'Mark reviewed').click();
    await expect(baseline(page)).toHaveText(/^Baseline: available/);
    await expect(page.locator('#round-lifetime')).toHaveText(`Kept for this page only · from ${origin}`);
    executed.push('Lee: browser baseline missing, then a live pass at revision A');

    // The writer saves B; Jo starts from there in the terminal.
    writeFileSync(file, revisionB);
    await expect(page.locator('#document')).toContainText(limit(200));
    const jo = terminal(binary, env, workDir, 'plan.md');
    let joPass, early, s1, s2, evidence, applied;
    try {
      await jo.step({
        step: 'browser_decisions', feedback: 'Who coordinates writes?', rendered: [recovery, kept], threads: 4,
      }, {
        // Jo has a durable pass at B. The agent answers, proposes two edits on
        // B and reports Jo's question addressed; then the writer saves C.
        marked: async () => {
          const round = cli('round', file, '--as', 'Jo');
          expect(round.baseline.state).toBe('available');
          joPass = round.baseline;
          expect(round.revision).toBe(joPass.revision);
          executed.push(`Jo: terminal mark recorded ${joPass.entry} at revision B ${joPass.revision}`);
          const [answer, first, second, inspected] = tools(binary, env, file,
            ['reply', { id: recoveryThread.id, body: 'Replay takes under a minute.' }],
            ['suggest', { id: storageThread.id, replacement: scheduler }],
            ['suggest', { id: alertsThread.id, replacement: 'Open a ticket when the queue stalls.' }],
            ['thread', { id: storageThread.id }]).map(text => JSON.parse(text));
          expect(answer.thread.status).toBe('open');
          early = first.suggestion.id;
          s2 = second.suggestion.id;
          const [reported] = tools(binary, env, file, ['address', {
            id: storageThread.id, message: question, body: 'Writes now go through the scheduler; see the proposal.',
            revision: inspected.revision, guard: inspected.thread.controls[0].guard, suggestion: early,
          }]).map(text => JSON.parse(text));
          evidence = reported.thread.messages.at(-1);
          expect(evidence).toMatchObject({ author: 'Agent', address: { message_id: question, suggestion_id: early } });
          await expect(message(card(page, storageThread.id), evidence.id)).toBeVisible();
          writeFileSync(file, revisionC);
          await expect(page.locator('#document')).toContainText('fourteen days');

          // Lee compares from A: rendered edits, exact source, then full view.
          await button(panel(page), 'Compare').click();
          await expect(changes(page)).toBeVisible();
          const removed = page.locator('#document [data-ghost="removed"]');
          await expect(removed.filter({ hasText: recovery })).toHaveCount(1);
          await expect(removed.first()).toContainText('Removed');
          await expect(page.locator('#document [data-ghost="changed"]').first()).toContainText('Changed from');
          expect(await removed.first().evaluate(node => node.inert)).toBe(true);
          const items = changes(page).locator('.change-item');
          const count = await items.count();
          expect(count).toBeGreaterThanOrEqual(2);
          let deleted = -1;
          for (let i = 0; i < count && deleted < 0; i++) {
            await button(changes(page), `Source of change ${i + 1}`).click();
            const source = page.getByRole('dialog', { name: `Source of change ${i + 1}` });
            if ((await source.locator('#source-before').textContent()).includes(recovery)) deleted = i;
            await button(source, 'Back to change').click();
            await expect(items.nth(i)).toBeFocused();
          }
          expect(deleted).toBeGreaterThanOrEqual(0);
          await expect(page.locator('#threads').getByText('New since your pass').first()).toBeVisible();
          await button(panel(page), 'Full view').click();
          await expect(page.locator('#document [data-ghost]')).toHaveCount(0);
          expect(await page.locator('#document').innerText()).not.toContain(recovery);
          executed.push(`Lee: browser comparison A→C with ${count} changes; removed Recovery found at change ${deleted + 1}`);

          // Lee follows the evidence both ways.
          const note = card(page, storageThread.id);
          const report = message(note, evidence.id);
          await expect(report).toContainText('Reported addressed · current');
          await button(message(note, question), 'Go to evidence').click();
          await expect(report).toBeFocused();
          await button(report, 'Go to linked proposal').click();
          await expect(proposal(note, early)).toBeFocused();
          await expect(proposal(note, early).locator('.outcome')).toHaveText('Pending decision');
          // The proposal predates the save: it stays stale, never rebased.
          await expect(proposal(note, early)).toContainText(/stale/i);
          await button(proposal(note, early), 'Go to evidence').click();
          await expect(report).toBeFocused();
          await button(report, 'Go to feedback').click();
          await expect(message(note, question)).toBeFocused();
          await button(page, 'Return to feedback').click();
          await expect(report).toBeFocused();
          // An open loopback session leaves acceptance to a local editor.
          await expect(button(proposal(note, early), 'Accept')).toHaveCount(0);
          executed.push('Lee: browser evidence feedback → report → stale proposal → report → feedback');
          return { early, reject: s2 };
        },
        // Jo found the pre-save proposal stale; the agent proposes afresh on C.
        inspected: async () => {
          expect(cli('thread', file, storageThread.id).thread.suggestions.find(s => s.id === early).status).toBe('pending');
          expect(readFileSync(file, 'utf8')).toBe(revisionC);
          const [fresh] = tools(binary, env, file, ['suggest', { id: storageThread.id, replacement: scheduler }])
            .map(text => JSON.parse(text));
          s1 = fresh.suggestion.id;
          await expect(proposal(card(page, storageThread.id), s1)).toBeVisible();
          executed.push(`Jo: terminal refused stale ${early}; agent proposed ${s1} on C`);
          return { accept: s1 };
        },
        // Jo accepted the fresh proposal in the terminal.
        accepted: async () => {
          const accepted = cli('thread', file, storageThread.id);
          applied = accepted.thread.suggestions.find(s => s.id === s1);
          expect(applied).toMatchObject({ status: 'accepted', applied_revision: accepted.revision });
          expect(readFileSync(file, 'utf8')).toBe(revisionC.replace(storage, scheduler));
          await expect(proposal(card(page, storageThread.id), s1).locator('.outcome'))
            .toHaveText(`Applied at revision ${applied.applied_revision}`);
          executed.push(`Jo: terminal accepted ${s1}, applied at ${applied.applied_revision}`);
        },
      });
      await jo.close();
    } catch (error) {
      jo.kill();
      throw error;
    }
    await expect(proposal(card(page, alertsThread.id), s2)).toContainText(/rejected/i);
    expect(readFileSync(file, 'utf8')).toBe(revisionC.replace(storage, scheduler));
    for (const id of [storageThread.id, alertsThread.id]) expect(cli('thread', file, id).thread.status).toBe('open');
    executed.push(`Jo: terminal rejected ${s2}; both threads still open`);

    // The decisions outdate Lee's comparison; continuing recomputes it.
    await button(panel(page), 'Compare').click();
    await expect(page.locator('#document [data-ghost]').first()).toBeVisible();

    // Lee's rejection of a third proposal loses to an external save of its
    // passage, then succeeds after inspecting again. The save survives.
    const [third] = tools(binary, env, file,
      ['suggest', { id: ownersThread.id, replacement: 'The platform team owns and pages for the queue.' }])
      .map(text => JSON.parse(text));
    const s3 = third.suggestion.id;
    const note = card(page, ownersThread.id);
    const row = proposal(note, s3);
    await expect(row).toBeVisible();
    await button(row, 'Reject').click();
    const form = page.locator('#collaborate');
    await expect(form).toBeVisible();
    const external = readFileSync(file, 'utf8').replace(owners, 'The platform team owns and runs the queue.');
    writeFileSync(file, external);
    await expect(page.locator('#document')).toContainText('owns and runs');
    await expect(button(form, 'Confirm reject')).toBeDisabled();
    await button(form, 'Cancel').click();
    expect(cli('thread', file, ownersThread.id).thread.suggestions.find(s => s.id === s3).status).toBe('pending');
    await button(row, 'Reject').click();
    await button(form, 'Confirm reject').click();
    await expect(row).toContainText(/rejected/i);
    expect(readFileSync(file, 'utf8')).toBe(external);
    executed.push(`Lee: browser rejection of ${s3} refused after an external save, then confirmed on fresh inspection`);

    // Lee asks the agent for another round on a current passage.
    const rotation = card(page, alertsThread.id);
    await button(rotation, 'Request review').click();
    await form.getByLabel('Reviewer').fill('Agent');
    await form.getByLabel('Question').fill('Does a ticket page anyone?');
    await button(form, 'Request review').click();
    await expect(rotation).toContainText('Does a ticket page anyone?');
    const asked = cli('thread', file, alertsThread.id);
    const request = asked.thread.messages.at(-1);
    expect(request.request).toMatchObject({ to: 'Agent', revision: asked.revision });
    executed.push(`Lee: browser requested another round ${request.id}`);

    // A resumed agent reads the same work through MCP, the CLI and the page.
    const [summary] = tools(binary, env, file, ['summary', {}]);
    for (const secret of [joPass.entry, limit(500), 'rounds']) expect(summary).not.toContain(secret);
    const { work: agentWork } = JSON.parse(summary);
    expect(cli('summary', file).work).toEqual(agentWork);
    expect((await page.evaluate(() => fetch('/api/document').then(r => r.json()))).work).toEqual(agentWork);
    const storageWork = agentWork.find(g => g.thread_id === storageThread.id);
    expect(storageWork.items).toEqual(expect.arrayContaining([
      expect.objectContaining({ kind: 'awaiting_verification', message_id: question, address_id: evidence.id, suggestion_id: early }),
      expect.objectContaining({ kind: 'pending_decision', suggestion_id: early, stale: true }),
      expect.objectContaining({ kind: 'placement_check' }),
    ]));
    expect(agentWork.find(g => g.thread_id === alertsThread.id).items).toEqual(expect.arrayContaining([
      expect.objectContaining({ kind: 'needs_response', request_id: request.id, to: 'Agent' }),
    ]));
    expect(storageWork.decided).toEqual(expect.arrayContaining([
      expect.objectContaining({ suggestion_id: s1, result: 'applied', applied_revision: applied.applied_revision }),
    ]));
    const ownersWork = agentWork.find(g => g.thread_id === ownersThread.id);
    expect(ownersWork.kinds).toContain('placement_check');
    expect(ownersWork.decided).toEqual([expect.objectContaining({ suggestion_id: s3, result: 'rejected' })]);
    expect(agentWork.find(g => g.thread_id === recoveryThread.id).kinds).toContain('placement_check');
    for (const name of ['accept', 'reject', 'resolve']) {
      const [denied] = agent(binary, env, file, [name, { id: s1 }]);
      expect(denied.error?.code === -32602 || denied.result?.isError).toBe(true);
    }
    tools(binary, env, file, ['reply', { id: recoveryThread.id, body: 'Replay was measured at 40 seconds.' }]);
    executed.push(`Agent: resumed from ${agentWork.length} work groups, identical in MCP, CLI and /api/document; decisions denied`);

    // Lee saves the live pass, reloads, fails a wrong code and restores it.
    await button(panel(page), 'Save pass…').click();
    const save = page.getByRole('dialog', { name: 'Save pass' });
    await button(save, 'Save encrypted pass').click();
    const code = await save.getByRole('textbox', { name: 'Recovery code' }).inputValue();
    await button(save, 'Done').click();
    await expect(page.locator('#round-lifetime')).toHaveText(/^Saved in this browser · from /);
    await page.reload();
    await expect(page.locator('#connection')).toHaveText('Live');
    await page.getByLabel('Author', { exact: true }).fill('Lee');
    await page.locator('#round > summary').press('Enter');
    await expect(baseline(page)).toHaveText(/^Baseline: missing/);
    const restore = page.getByRole('dialog', { name: 'Restore pass' });
    for (const secret of ['A'.repeat(43), code]) {
      await button(panel(page), 'Restore pass…').click();
      await restore.getByLabel('Recovery code').fill(secret);
      await button(restore, 'Unlock').click();
      if (secret !== code) {
        await expect(restore.getByRole('alert')).toBeVisible();
        await button(restore, 'Cancel').click();
        await expect(baseline(page)).toHaveText(/^Baseline: unavailable/);
      }
    }
    await button(restore, 'Use this pass').click();
    await expect(baseline(page)).toHaveText(/^Baseline: available/);
    await button(panel(page), 'Compare').click();
    // Saved passes don't retain the old preview. Inspect the removal in
    // source instead of treating the old Markdown as rendered prose.
    const removal = changes(page).getByRole('listitem').filter({ hasText: recovery });
    await expect(removal.locator('.change-item')).toContainText('Source only');
    await expect(page.locator('#document')).not.toContainText(recovery);
    await removal.getByRole('button', { name: /^Source of change / }).click();
    await expect(page.locator('#source-before del')).toContainText(recovery);
    await expect(page.locator('#source-after-meta')).toContainText('insertion point');
    await button(page, 'Back to change').click();
    executed.push('Lee: saved pass, reload missing, wrong code unavailable, restored available A→current');

    // No live pass or earlier source reached the listener, and no client
    // action moved either reviewer's pass.
    for (const { headers, body } of requests) {
      expect(body).not.toContain(limit(500));
      expect(Object.keys(headers).some(name => /pass|round|baseline/i.test(name))).toBe(false);
    }
    expect(cli('round', file, '--as', 'Jo').baseline).toEqual(joPass);
    expect(cli('round', file, '--as', 'Lee').baseline.state).toBe('missing');
    executed.push('Wire: no request carried revision A; Jo durable pass unchanged; Lee has no durable pass');

    await info.attach('executed results', { body: executed.join('\n'), contentType: 'text/plain' });
  });
