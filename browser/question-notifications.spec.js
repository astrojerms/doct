const { expect } = require('@playwright/test');
const { button, card, change, message, useTool } = require('./discussion');
const { test, inspect, items, join, preview } = require('./present');

const source = `One writer per worker.

~~~doct-question
version: 1
id: ready
kind: approve
prompt: Adopt this policy?
~~~`;

async function openQuestions(page, { present, cli }) {
  const review = await present(source);
  const file = review.path;
  const { id } = cli('comment', file, '--author', 'Jo', '--quote', 'writer', '--body', 'Who owns it?').thread;
  const reply = body => cli('reply', file, id, '--author', 'Ada', '--body', body).thread.messages.at(-1);
  reply('Earlier reply');
  await join(page, review);
  const opener = await useTool(page, 'Questions');
  const dialog = page.getByRole('dialog', { name: 'Questions' });
  const alert = dialog.getByRole('status').filter({ hasText: /new repl/ });
  await expect(alert).toHaveCount(0);
  return { review, file, id, reply, dialog, alert, opener };
}

test('announce replies while answering at phone width, visit by keyboard and resume private work',
  async ({ page, presentation }) => {
    await page.setViewportSize({ width: 320, height: 540 });
    const { review, file, id, reply, dialog, alert, opener } = await openQuestions(page, presentation);
    const { cli } = presentation;
    const title = await page.title();
    await page.keyboard.press('Enter');
    await expect(dialog.locator('#answer-prompt')).toBeFocused();
    const no = dialog.getByRole('radio', { name: 'No' });
    await no.press('Space');
    const explanation = dialog.getByRole('textbox', { name: 'Explanation (optional)' });
    const text = 'Private draft\nStill considering';
    await explanation.fill(text);
    await explanation.press('Shift+ArrowLeft');
    const selection = () => explanation.evaluate(el => [el.selectionStart, el.selectionEnd]);
    const before = await selection();
    const top = await dialog.evaluate(el => el.scrollTop);
    const first = reply('Tentative plan');
    await expect(page).toHaveTitle(/^\(1\) /);
    await expect(alert).toHaveText(/1 new reply.*Close questions.*Go to reply/);
    const second = reply('Second plan');
    await expect(alert).toHaveText(/2 new replies/);
    change({ cli, file }, 'edit', id, second.id, 'Revised plan');
    const destination = message(card(page, id), second.id);
    await expect(destination).toContainText('Revised plan');
    await expect(alert).toHaveText(/2 new replies/);
    change({ cli, file }, 'delete', id, first.id);
    await expect(alert).toHaveText(/1 new reply/);
    await expect(explanation).toBeFocused();
    await expect(explanation).toHaveValue(text);
    expect(await selection()).toEqual(before);
    expect(await dialog.evaluate(el => el.scrollTop)).toBe(top);
    expect(await dialog.evaluate(el => el.scrollWidth - el.clientWidth)).toBeLessThanOrEqual(1);

    await page.keyboard.press('Escape');
    await expect(opener).toBeFocused();
    await button(page, 'Go to reply').press('Enter');
    await expect(destination).toBeFocused();
    await expect(destination).toHaveAttribute('aria-current', 'true');
    await expect(page).toHaveTitle(title);
    await inspect(page);
    await expect(button(preview(page), 'Send review')).toBeDisabled();
    await button(preview(page), 'Resume answer').press('Enter');
    await expect(alert).toHaveCount(0);
    await expect(no).toBeChecked();
    await expect(explanation).toHaveValue(text);
    expect(await selection()).toEqual(before);
    await button(dialog, 'Queue answer').press('Enter');
    await page.keyboard.press('Escape');
    await inspect(page);
    await expect(items(page).locator('.review-body')).toHaveText(text);
    expect(cli('feedback', review.review_id).events).toEqual([]);
  });

test('withdraw a pending reply during the jump without visiting its replacement', async ({ page, presentation }) => {
  const { file, id, reply, alert } = await openQuestions(page, presentation);
  const { cli } = presentation;
  const first = reply('Withdraw this');
  await expect(alert).toHaveText(/1 new reply/);
  await page.keyboard.press('Escape');
  await page.route('**/api/document', route => {
    change({ cli, file }, 'delete', id, first.id);
    reply('Another reply');
    return route.continue();
  }, { times: 1 });
  await button(page, 'Go to reply').press('Enter');
  await expect(card(page, id)).toContainText('Another reply');
  await expect(page.locator('#reply-alert')).toHaveText('1 new reply');
  await expect(card(page, id).locator('.message[aria-current]')).toHaveCount(0);
  await button(page, 'Questions').press('Enter');
  await expect(alert).toHaveText(/1 new reply/);
  change({ cli, file }, 'delete-thread', id);
  await expect(page.locator('#reply-alert')).toBeEmpty();
  await expect(alert).toHaveCount(0);
});
