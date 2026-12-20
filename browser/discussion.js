const { expect } = require('@playwright/test');

const button = (root, name) => root.getByRole('button', { name, exact: true });
const card = (page, id) => page.locator(`#threads [data-thread-id="${id}"]`);
const message = (root, id) => root.locator(`[data-message-id="${id}"]`);

async function useTool(page, name, input = 'keyboard') {
  const action = button(page, name);
  const tools = page.locator('#review-tools > summary');
  const activate = control => input === 'keyboard' ? control.press('Enter') :
    input === 'touch' ? control.tap() : control.click();
  if (await action.isVisible()) {
    await activate(action);
    return action;
  }
  await activate(tools);
  await activate(action);
  return tools;
}

async function openActivity(page, destination = 'Remaining work') {
  await useTool(page, 'Review activity');
  const dialog = page.getByRole('dialog', { name: 'Review activity' });
  await expect(dialog).toBeVisible();
  if (destination !== 'Remaining work') await button(dialog, destination).press('Enter');
  await expect(button(dialog, destination)).toHaveAttribute('aria-pressed', 'true');
  return dialog;
}

async function expand(root, label) {
  const summary = root.locator('summary').filter({ hasText: label });
  if (!await summary.evaluate(el => el.parentElement.open)) await summary.press('Enter');
}

async function maintain(target, action) {
  await expand(target, ['Remove highlight', 'Delete thread'].includes(action) ? 'Thread actions' : 'Message actions');
  await button(target, action).click();
}

async function edit(page, entry, body) {
  await maintain(entry, 'Edit');
  await page.locator('#message').fill(body);
  await button(page, 'Save changes').click();
  await expect(entry).toContainText(body);
}

async function confirm(page, target, action) {
  await maintain(target, action);
  await button(page.getByRole('dialog'), action).click();
}

// Read the selectable fallback, without granting the page clipboard access.
async function copyLink(page, entry, action = 'Copy link') {
  await button(entry, action).click();
  const field = page.locator('#message-link');
  await expect(field).toBeVisible();
  const value = await field.inputValue();
  await field.press('Control+a');
  expect(await field.evaluate(el => [el.selectionStart, el.selectionEnd])).toEqual([0, value.length]);
  await button(page.getByRole('dialog'), 'Close').click();
  return value;
}

// An independent local writer uses the public CLI, including its guards.
function change({ cli, file }, op, threadID, id = threadID, body) {
  const { thread } = cli('thread', file, threadID);
  const { guard, undo } = thread.controls.find(control => control.id === id);
  const args = [op, file, id, '--guard', guard];
  if (op === 'edit') args.push('--body', body);
  if (op === 'undo') args.push('--undo', undo);
  return cli(...args);
}

function purge({ cli, file }, id) {
  const { guard } = cli('purge', file, id);
  cli('purge', file, id, '--confirm', guard);
}

async function fillStorage(page) {
  // Exercise a real localStorage quota failure without changing the app API.
  await page.evaluate(() => {
    for (let size = 1024 * 1024, i = 0; size >= 512 && i < 40; ) {
      try {
        localStorage.setItem(`other-${i++}`, 'x'.repeat(size));
      } catch (error) {
        if (error.name !== 'QuotaExceededError') throw error;
        size /= 2;
      }
    }
  });
}

module.exports = { button, card, message, useTool, openActivity, expand, maintain, edit, confirm, copyLink, change, purge, fillStorage };
