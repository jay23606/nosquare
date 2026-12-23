// Fails when the scripts and styles of a build exceed the budget (gzip). Usage: node scripts/size.mjs
import { readdirSync, readFileSync, statSync } from 'node:fs';
import { join } from 'node:path';
import { gzipSync } from 'node:zlib';

const LIMIT = 300 * 1024;
const files = (dir) => readdirSync(dir).flatMap((f) => (statSync(join(dir, f)).isDirectory() ? files(join(dir, f)) : [join(dir, f)]));
let failed = false;
for (const dir of ['dist/app/assets', 'dist/lib']) {
  const size = files(dir).filter((f) => /\.(js|css)$/.test(f)).reduce((n, f) => n + gzipSync(readFileSync(f)).length, 0);
  console.log(`${dir}: ${(size / 1024).toFixed(1)} KiB gzip (limit ${LIMIT / 1024})`);
  failed ||= size > LIMIT;
}
process.exit(failed ? 1 : 0);
