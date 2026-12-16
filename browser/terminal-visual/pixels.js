const assert = require('node:assert/strict');
const { createHash } = require('node:crypto');
const { readFileSync, writeFileSync } = require('node:fs');
const { join } = require('node:path');
const { brotliCompressSync, brotliDecompressSync } = require('node:zlib');

const golden = join(__dirname, 'goldens.json');
const sha256 = bytes => createHash('sha256').update(bytes).digest('hex');

// Decode the captured PNG, not the terminal buffer. A single page-wide
// similarity score can miss the disappearance of a caret. Compare six areas
// *per cell* instead, smoothing out small differences at antialiased edges.
async function samples(page, png, cols, rows) {
  const pixels = await page.evaluate(async ({ data, width, height }) => {
    const image = await createImageBitmap(new Blob([Uint8Array.fromBase64(data)]), {
      resizeWidth: width, resizeHeight: height, resizeQuality: 'high',
    });
    const ctx = new OffscreenCanvas(width, height).getContext('2d');
    ctx.drawImage(image, 0, 0);
    image.close();
    return new Uint8Array(ctx.getImageData(0, 0, width, height).data.buffer).toBase64();
  }, { data: png.toString('base64'), width: cols * 2, height: rows * 3 });
  return Buffer.from(pixels, 'base64');
}

// Approval only imports a complete, already captured set. Never rerun the TUI
// to update expectations: those pixels wouldn't be the ones just inspected.
async function compare(page, output, settings, names, approve) {
  const expected = approve ? {} : JSON.parse(readFileSync(golden, 'utf8'));
  const differences = [];
  for (const [cols, rows] of settings.grids) {
    for (const name of names) {
      const file = `${cols}x${rows}-${name}.png`;
      const png = readFileSync(join(output, 'after', file));
      assert.equal(sha256(png), settings.after.images[file], `Changed since capture: ${file}`);
      const width = png.readUInt32BE(16), height = png.readUInt32BE(20);
      const actual = await samples(page, png, cols, rows);
      if (approve) {
        expected[file] = { width, height, pixels: brotliCompressSync(actual).toString('base64') };
        continue;
      }
      const frame = expected[file];
      assert(frame, `No reviewed image for ${file}`);
      assert.equal(width, frame.width, `Width of ${file}`);
      assert.equal(height, frame.height, `Height of ${file}`);
      const reference = brotliDecompressSync(Buffer.from(frame.pixels, 'base64'));
      assert.equal(actual.length, reference.length);
      const changed = actual.findIndex((value, i) => Math.abs(value - reference[i]) > 12);
      if (changed !== -1) {
        const col = Math.floor(changed / 8) % cols;
        const row = Math.floor(changed / (24 * cols));
        differences.push(`${file}: first change at column ${col + 1}, row ${row + 1}`);
      }
    }
  }
  if (approve) writeFileSync(golden, JSON.stringify(expected, null, 2) + '\n');
  assert(!differences.length, `Inspect the terminal screenshots:\n${differences.join('\n')}`);
}

module.exports = { compare, sha256 };
