#!/usr/bin/env node
// Generates PWA icons from src/assets/masco_logo.png into public/icons/
import sharp from 'sharp';
import { mkdirSync, existsSync } from 'node:fs';
import { resolve, dirname } from 'node:path';
import { fileURLToPath } from 'node:url';

const __dirname = dirname(fileURLToPath(import.meta.url));
const root = resolve(__dirname, '..');
const src = resolve(root, 'src/assets/masco_logo.png');
const outDir = resolve(root, 'public/icons');
if (!existsSync(outDir)) mkdirSync(outDir, { recursive: true });

// Logo background (white) so PWA tiles look clean; navy is the theme accent.
const BG = { r: 255, g: 255, b: 255, alpha: 1 };

async function makePadded(size, file, padRatio = 0.12) {
  const inner = Math.round(size * (1 - padRatio * 2));
  const logo = await sharp(src)
    .resize(inner, inner, { fit: 'contain', background: BG })
    .toBuffer();
  await sharp({
    create: { width: size, height: size, channels: 4, background: BG },
  })
    .composite([{ input: logo, gravity: 'center' }])
    .png()
    .toFile(resolve(outDir, file));
  console.log('wrote', file);
}

// Maskable: more padding (safe zone is inner 80%)
async function makeMaskable(size, file) {
  return makePadded(size, file, 0.18);
}

await Promise.all([
  makePadded(192, 'icon-192.png', 0.08),
  makePadded(512, 'icon-512.png', 0.08),
  makeMaskable(512, 'icon-512-maskable.png'),
  makePadded(180, 'apple-touch-icon.png', 0.06),
  makePadded(32, 'favicon-32.png', 0.05),
]);
console.log('PWA icons generated in', outDir);
