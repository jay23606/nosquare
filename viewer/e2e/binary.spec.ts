import { execFileSync, spawn } from 'node:child_process';
import { mkdtempSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { expect, type Page, test } from '@playwright/test';

/** The built command, see .github/workflows/go.yml. */
const nosquare = process.env.NOSQUARE;
const house = fileURLToPath(new URL('../../examples/terraced-house', import.meta.url));
test.skip(!nosquare, 'NOSQUARE does not name the binary');

async function shows(page: Page, url: string, own: string) {
  const problems: string[] = [];
  page.on('console', (m) => m.type() === 'error' && problems.push(m.text()));
  page.on('pageerror', (e) => problems.push(e.message));
  page.on('request', (r) => !r.url().startsWith(own) && !/^(data|blob):/.test(r.url()) && problems.push(`external request ${r.url()}`));
  await page.goto(url);
  await page.waitForFunction(() => (document.querySelector('nosquare-viewer')?.stats?.frames ?? 0) > 0);
  const rooms = await page.evaluate(() => document.querySelector('nosquare-viewer')!.listElements('room').length);
  expect(rooms).toBeGreaterThan(5);
  expect(problems).toEqual([]);
}

test('exported file works without a server', async ({ page }) => {
  const file = join(mkdtempSync(join(tmpdir(), 'nosquare-')), 'house.html');
  execFileSync(nosquare!, ['export', 'html', house, '--output', file]);
  const url = pathToFileURL(file).href;
  await shows(page, url, url);
  await page.screenshot({ path: 'test-results/shots/exported.png' });
});

test('nosquare view serves the building on this computer only', async ({ page, request }) => {
  const server = spawn(nosquare!, ['view', house, '--no-browser'], { stdio: ['ignore', 'ignore', 'pipe'] });
  try {
    const url = await new Promise<string>((resolve, reject) => {
      server.on('exit', (code) => reject(new Error(`ended with ${code}`)));
      server.stderr.on('data', (d) => {
        const found = /http:\S+/.exec(String(d));
        if (found) resolve(found[0]);
      });
    });
    await shows(page, url, url);
    expect((await request.get(url, { headers: { host: 'example.org' } })).status()).toBe(403);
  } finally {
    server.kill('SIGINT');
  }
});
