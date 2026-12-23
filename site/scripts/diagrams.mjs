// Draws the Mermaid diagrams of the documents as SVG files, so that no page needs Mermaid in the browser.
// Run it when `npm run content` says that a diagram has changed. Fetches Mermaid from npm into a temporary folder.
import { execFileSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import { mkdirSync, mkdtempSync, readdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { chromium } from '@playwright/test';

const MERMAID = 'mermaid@12.4.1';
const SOURCES = ['docs/data-model.md'];
const site = join(dirname(fileURLToPath(import.meta.url)), '..');
const out = join(site, 'src', 'diagrams');

const tmp = mkdtempSync(join(tmpdir(), 'diagrams-'));
execFileSync('npm', ['pack', MERMAID, '--silent', '--pack-destination', tmp], { stdio: 'inherit' });
execFileSync('tar', ['-xzf', join(tmp, readdirSync(tmp)[0]), '-C', tmp, 'package/dist/mermaid.min.js']);

rmSync(out, { recursive: true, force: true });
mkdirSync(out, { recursive: true });
const browser = await chromium.launch();
const page = await browser.newPage();
await page.setContent('<!doctype html><body></body>');
await page.addScriptTag({ path: join(tmp, 'package/dist/mermaid.min.js') });
// Placeholder colours that become the colours of the page, in light and dark.
const COLORS = { '#010101': 'var(--sl-color-white)', '#020202': 'var(--card)', '#030303': 'var(--border-strong)', '#040404': 'var(--sl-color-bg)' };
for (const source of SOURCES) {
  const text = readFileSync(join(site, '..', source), 'utf8');
  for (const [, code] of text.matchAll(/```mermaid\n([\s\S]*?)```/g)) {
    const id = createHash('sha256').update(code.trim()).digest('hex').slice(0, 10);
    let svg = await page.evaluate(
      async ([name, source]) => {
        globalThis.mermaid.initialize({
          startOnLoad: false, theme: 'base', htmlLabels: false, flowchart: { htmlLabels: false }, fontFamily: 'inherit',
          themeVariables: { primaryTextColor: '#010101', textColor: '#010101', primaryColor: '#020202', primaryBorderColor: '#030303', lineColor: '#030303', edgeLabelBackground: '#040404' },
        });
        return (await globalThis.mermaid.render(name, source)).svg;
      },
      [`d${id}`, code],
    );
    for (const [from, to] of Object.entries(COLORS)) svg = svg.replaceAll(from, to).replaceAll(`rgb(${Number(from[2])}, ${Number(from[2])}, ${Number(from[2])})`, to);
    writeFileSync(join(out, `${id}.svg`), `${svg.replace(/\s*\n\s*/g, ' ')}\n`);
    console.log(`${source}: ${id}.svg`);
  }
}
await browser.close();
rmSync(tmp, { recursive: true });
