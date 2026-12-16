const { expect } = require('@playwright/test');
const { writeFileSync } = require('node:fs');
const { join } = require('node:path');
const { crc32 } = require('node:zlib');
const { test, openLive, painted } = require('./open');
const { card } = require('./discussion');

function app1(payload) {
  const header = Buffer.from([0xff, 0xe1, 0, 0]);
  header.writeUInt16BE(payload.length + 2, 2);
  return Buffer.concat([header, payload]);
}

async function rotatedImage(page, format) {
  const data = await page.evaluate(type => {
    const canvas = document.createElement('canvas');
    canvas.width = 16;
    canvas.height = 512;
    const ctx = canvas.getContext('2d');
    for (const [i, color] of ['red', 'lime', 'blue', 'yellow'].entries()) {
      ctx.fillStyle = color;
      ctx.fillRect(i % 2 * 8, i < 2 ? 0 : 256, 8, 256);
    }
    return canvas.toDataURL(type, 1).split(',')[1];
  }, `image/${format}`);
  const image = Buffer.from(data, 'base64');
  // A little-endian TIFF directory with just Orientation = 6 (90° clockwise).
  const exif = Buffer.from('49492a0008000000010012010300010000000600000000000000', 'hex');
  if (format === 'jpeg') {
    // Some decoders only look at the first APP1 marker for orientation.
    const xmp = app1(Buffer.from('http://ns.adobe.com/xap/1.0/\0<x:xmpmeta xmlns:x="adobe:ns:meta/"/>'));
    const tag = app1(Buffer.concat([Buffer.from('Exif\0\0'), exif]));
    return Buffer.concat([image.subarray(0, 2), xmp, tag, image.subarray(2)]);
  }
  const chunk = Buffer.alloc(12 + exif.length);
  chunk.writeUInt32BE(exif.length);
  chunk.write('eXIf', 4);
  exif.copy(chunk, 8);
  chunk.writeUInt32BE(crc32(chunk.subarray(4, -4)), chunk.length - 4);
  // Insert directly after the PNG signature and IHDR.
  return Buffer.concat([image.subarray(0, 33), chunk, image.subarray(33)]);
}

for (const format of ['png', 'jpeg']) {
  test(`keep a linked passage visible below a rotated ${format.toUpperCase()}`, { tag: '@journey' },
    async ({ page, session, workDir }) => checkRotation(page, session, workDir, format));
}

async function checkRotation(page, session, workDir, format) {
  const { file, cli, start } = session;
  const quote = 'Follow the route.';
  const name = `route.${format}`;
  writeFileSync(join(workDir, name), await rotatedImage(page, format));
  writeFileSync(file, `![Route](${name})\n\n${quote}`);
  const { thread } = cli('comment', file, '--quote', quote, '--body', 'Check direction');
  const url = await start(undefined, file, [name]);
  await openLive(page, `${url}/#thread-${thread.id}`);
  await expect(card(page, thread.id)).toHaveAttribute('aria-current', 'true');

  const image = page.locator('#document img');
  expect(await image.evaluate(async el => {
    await el.decode();
    const box = el.getBoundingClientRect();
    return {
      reserved: [el.getAttribute('width'), el.getAttribute('height')],
      decoded: [el.naturalWidth, el.naturalHeight],
      displayed: [Math.round(box.width), Math.round(box.height)],
    };
  })).toEqual({ reserved: ['512', '16'], decoded: [512, 16], displayed: [512, 16] });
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
  const expected = [
    0, 0, 255, 255, 255, 0, 0, 255, // blue, red
    255, 255, 0, 255, 0, 255, 0, 255, // yellow, lime
  ];
  // Allow small color differences from JPEG quantization and YCbCr conversion.
  const tolerance = format === 'jpeg' ? 8 : 0;
  for (const [i, value] of expected.entries()) {
    expect(Math.abs(pixels[i] - value), `channel ${i} of ${pixels}`).toBeLessThanOrEqual(tolerance);
  }
}
