const { expect } = require('@playwright/test');
const { writeFileSync } = require('node:fs');
const { crc32 } = require('node:zlib');
const { test, openLive, painted } = require('./open');
const { card } = require('./discussion');

async function rotatedPNG(page) {
  const data = await page.evaluate(() => {
    const canvas = document.createElement('canvas');
    canvas.width = 16;
    canvas.height = 512;
    const ctx = canvas.getContext('2d');
    for (const [i, color] of ['red', 'lime', 'blue', 'yellow'].entries()) {
      ctx.fillStyle = color;
      ctx.fillRect(i % 2 * 8, i < 2 ? 0 : 256, 8, 256);
    }
    return canvas.toDataURL().split(',')[1];
  });
  const png = Buffer.from(data, 'base64');
  // A little-endian TIFF directory with just Orientation = 6 (90° clockwise).
  const exif = Buffer.from('49492a0008000000010012010300010000000600000000000000', 'hex');
  const chunk = Buffer.alloc(12 + exif.length);
  chunk.writeUInt32BE(exif.length);
  chunk.write('eXIf', 4);
  exif.copy(chunk, 8);
  chunk.writeUInt32BE(crc32(chunk.subarray(4, -4)), chunk.length - 4);
  // Insert directly after the PNG signature and IHDR.
  return Buffer.concat([png.subarray(0, 33), chunk, png.subarray(33)]);
}

test('keep a linked passage visible below a rotated PNG', { tag: '@journey' }, async ({ page, session }, info) => {
  const { file, cli, start } = session;
  const quote = 'Follow the route.';
  writeFileSync(info.outputPath('route.png'), await rotatedPNG(page));
  writeFileSync(file, `![Route](route.png)\n\n${quote}`);
  const { thread } = cli('comment', file, '--quote', quote, '--body', 'Check direction');
  const url = await start(undefined, file, ['route.png']);
  await openLive(page, `${url}/#thread-${thread.id}`);
  await expect(card(page, thread.id)).toHaveAttribute('aria-current', 'true');

  const image = page.locator('#document img');
  expect(await image.evaluate(async el => {
    await el.decode();
    return [el.naturalWidth, el.naturalHeight];
  })).toEqual([512, 16]);
  const box = await image.boundingBox();
  expect(box.width).toBeCloseTo(512, 1);
  expect(box.height).toBeCloseTo(16, 1);
  expect(await painted(page, 'active')).toEqual([quote]);
  await expect(page.locator('#document').getByText(quote)).toBeInViewport({ ratio: 1 });

  // Check the painted quadrants, not just the box: stretching or mirroring
  // the original pixels to fit the reserved space would also give 512×16.
  const screenshot = await image.screenshot();
  const pixels = await page.evaluate(async data => {
    const img = new Image();
    img.src = `data:image/png;base64,${data}`;
    await img.decode();
    const canvas = document.createElement('canvas');
    canvas.width = canvas.height = 2;
    const ctx = canvas.getContext('2d');
    ctx.imageSmoothingEnabled = false;
    ctx.drawImage(img, 0, 0, 2, 2);
    return Array.from(ctx.getImageData(0, 0, 2, 2).data);
  }, screenshot.toString('base64'));
  expect(pixels).toEqual([
    0, 0, 255, 255, 255, 0, 0, 255, // blue, red
    255, 255, 0, 255, 0, 255, 0, 255, // yellow, lime
  ]);
});
