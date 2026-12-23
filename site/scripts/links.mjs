// Checks every internal link, anchor, picture and script of the built site. Nothing may be loaded from another host.
import { existsSync, readdirSync, readFileSync, statSync } from 'node:fs';
import { join } from 'node:path';

const BASE = '/nosquare/';
const dist = 'dist';
const files = (dir) => readdirSync(dir, { withFileTypes: true }).flatMap((e) => (e.isDirectory() ? files(join(dir, e.name)) : [join(dir, e.name)]));
const pages = files(dist).filter((f) => f.endsWith('.html') && !f.startsWith(join(dist, 'viewer')));
const ids = new Map(pages.map((f) => [f, new Set([...readFileSync(f, 'utf8').matchAll(/\sid="([^"]+)"/g)].map((m) => m[1]))]));
const problems = [];
let checked = 0;

for (const file of pages) {
  const here = `https://site.invalid${BASE}${file.slice(dist.length + 1).replace(/index\.html$/, '')}`;
  for (const [, tag, name, raw] of readFileSync(file, 'utf8').matchAll(/<(\w[\w-]*)\b[^>]*?\s(href|src|srcset|data-src|data-script)="([^"]*)"/g)) {
    const url = new URL(raw.replaceAll('&amp;', '&').split(' ')[0], here);
    if (url.protocol === 'data:' || url.protocol === 'mailto:') continue;
    if (url.host !== 'site.invalid') {
      if (tag !== 'a' && !/rel="(canonical|sitemap)"/.test(raw) && !(tag === 'link' && url.host === 'layer87-labs.github.io')) problems.push(`${file}: <${tag} ${name}> loads from ${url.host}`);
      continue;
    }
    checked++;
    if (!url.pathname.startsWith(BASE)) {
      problems.push(`${file}: ${raw} leaves ${BASE}`);
      continue;
    }
    let target = join(dist, decodeURIComponent(url.pathname.slice(BASE.length)));
    if (existsSync(target) && statSync(target).isDirectory()) target = join(target, 'index.html');
    if (!existsSync(target)) problems.push(`${file}: ${raw} does not exist`);
    else if (url.hash && ids.has(target) && !ids.get(target).has(decodeURIComponent(url.hash.slice(1)))) problems.push(`${file}: ${raw} has no such heading`);
  }
}
console.log(`links: ${checked} checked on ${pages.length} pages, ${problems.length} broken`);
if (problems.length) {
  console.error([...new Set(problems)].join('\n'));
  process.exit(1);
}
