const { expect } = require('@playwright/test');
const { execFileSync } = require('node:child_process');
const { writeFileSync } = require('node:fs');
const { pathToFileURL } = require('node:url');
const { test, openLive } = require('./open');
const { button } = require('./discussion');

async function openDrawing(page, session, binary, offline, diagram, comments) {
  const { file, cli } = session;
  const source = Buffer.from(`\`\`\`mermaid\n${diagram}\n\`\`\`\n`);
  writeFileSync(file, source);
  const snapshot = cli('artifacts', file);
  const { elements } = snapshot.artifacts[0];
  for (const [statement, body] of Object.entries(comments)) {
    const { target } = elements.find(item => item.kind === 'edge' &&
      source.subarray(item.start, item.end).toString() === statement);
    const result = cli('comment', file, '--author', 'Jo', '--body', body, '--target', JSON.stringify(target),
      '--revision', snapshot.revision, '--expected-document-id', snapshot.document_id);
    snapshot.document_id = result.document_id;
  }
  if (offline) {
    const copy = test.info().outputPath('drawing.html');
    execFileSync(binary, ['export', file, '--html', '-o', copy, '--with-discussions'], { timeout: 10000 });
    await page.goto(pathToFileURL(copy).href);
  } else {
    await openLive(page, await session.start());
  }
}

for (const offline of [false, true]) {
  const reader = offline ? 'standalone' : 'live';
  test(`${reader}: a painted track beats the other crossing's enlarged hit area`, { tag: '@journey' },
    async ({ page, session, binary }) => {
      const comments = { 'A ||--|| B : owns': 'First relationship', 'A ||--|| C : sends': 'Second relationship' };
      await openDrawing(page, session, binary, offline, ['erDiagram', ...Object.keys(comments)].join('\n'), comments);
      const drawing = page.locator('svg.diagram');
      const current = page.locator('#threads .card[aria-current]');
      async function clickNearCrossing(dx, dy) {
        await drawing.scrollIntoViewIfNeeded();
        const { x, y } = await drawing.evaluate(svg => {
          const [first, second] = svg.querySelectorAll('[data-edge] > polyline:not(.artifact-hit)');
          const point = new DOMPoint(first.points[1].x, second.points[0].y).matrixTransform(first.getScreenCTM());
          return { x: point.x, y: point.y };
        });
        await page.mouse.click(x + dx, y + dy);
      }
      await clickNearCrossing(0, 5);
      await expect(current).toContainText('First relationship');
      await button(page, 'Zoom in').click();
      await clickNearCrossing(5, 0);
      await expect(current).toContainText('Second relationship');
      // Outside either painted stroke but close enough to pick the first one.
      await clickNearCrossing(5, 18);
      await expect(current).toContainText('First relationship');
    });

  for (const route of ['H --> A', 'H --- A']) {
    test(`${reader}: following ${route} reveals the return stroke on a narrow screen`, { tag: '@journey' },
      async ({ page, session, binary }) => {
        await page.setViewportSize({ width: 360, height: 720 });
        const diagram = ['flowchart TD', 'A --> B --> C --> D --> E --> F --> G --> H',
          ...[...'IJKLMNO'].map(node => `A --> ${node}`), route].join('\n');
        await openDrawing(page, session, binary, offline, diagram, { [route]: 'Return to the start' });
        const card = page.locator('#threads .card').filter({ hasText: 'Return to the start' });
        const jump = offline ? button(card, 'Show target') : card.getByRole('link').first();
        await jump.press('Enter');
        const edge = page.locator('g[data-edge].artifact-active');
        await expect(edge).toBeFocused();
        // A large bounding box can intersect the viewport with no stroke in it.
        // Check the actual painted destination, including clipping and sticky UI.
        expect(await edge.evaluate(group => {
          const path = group.querySelector('polyline:not(.artifact-hit)');
          const tip = path.getPointAtLength(path.getTotalLength() - 5).matrixTransform(path.getScreenCTM());
          return group.contains(document.elementFromPoint(tip.x, tip.y));
        })).toBe(true);
      });
  }
}
