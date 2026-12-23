// Weight of the pages before the 3D view is opened (gzip for text). Fails above the budget.
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { gzipSync } from 'node:zlib';

const LIMIT = 200 * 1024;
const BASE = '/nosquare/';
const load = (path) => {
  const file = join('dist', path.replace(BASE, ''));
  const data = readFileSync(file);
  return /\.(webp|png|jpg)$/.test(file) ? data.length : gzipSync(data).length;
};
let failed = false;
for (const page of ['', 'demo/terraced-house/', 'guide/first-building/']) {
  const html = readFileSync(join('dist', page, 'index.html'), 'utf8');
  const code = [...html.matchAll(/<(?:script[^>]*\ssrc|link rel="stylesheet"[^>]*\shref)="([^"]+\.(?:js|css))"/g)].map((m) => m[1]);
  // The pictures of one theme; those of the other are never fetched, those further down load when scrolled to.
  const pictures = [...html.matchAll(/<img[^>]*\ssrc="([^"]+)"[^>]*>/g)].filter((m) => !m[0].includes('dark-only')).map((m) => m[1]);
  const text = gzipSync(html).length + [...new Set(code)].reduce((n, f) => n + load(f), 0);
  const images = [...new Set(pictures)].reduce((n, f) => n + load(f), 0);
  console.log(`size: /${page} ${(text / 1024).toFixed(0)} KiB page, style and script, ${(images / 1024).toFixed(0)} KiB pictures (limit ${LIMIT / 1024})`);
  failed ||= text + images > LIMIT;
}
const viewer = load(`${BASE}viewer/nosquare-viewer.js`);
for (const id of ['detached-house', 'terraced-house', 'office'])
  console.log(`size: 3D view ${id} ${((viewer + load(`${BASE}viewer/buildings/${id}.json`)) / 1024).toFixed(0)} KiB, only when opened`);
process.exit(failed ? 1 : 0);
