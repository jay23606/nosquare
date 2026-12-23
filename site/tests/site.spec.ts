import { expect, type Page, test } from '@playwright/test';
import { demos } from '../src/demos';

const shot = (name: string) => `test-results/shots/${name}.png`;

/** Collects console errors, page errors, failed files and requests to another host. */
function watch(page: Page) {
  const problems: string[] = [];
  page.on('console', (m) => m.type() === 'error' && problems.push(m.text()));
  page.on('pageerror', (e) => problems.push(e.message));
  page.on('response', (r) => r.status() >= 400 && problems.push(`${r.status()} ${r.url()}`));
  page.on('request', (r) => !/^(http:\/\/127\.0\.0\.1:4347\/nosquare\/|data:|blob:)/.test(r.url()) && problems.push(`outside the site: ${r.url()}`));
  return problems;
}
const drawn = (page: Page) => page.waitForFunction(() => (document.querySelector('nosquare-viewer')?.stats?.frames ?? 0) > 0);
const view = (page: Page) => page.evaluate(() => document.querySelector('nosquare-viewer')!.view);
const theme = (page: Page, value: 'light' | 'dark') => page.addInitScript((t) => localStorage.setItem('starlight-theme', t), value);
declare global {
  interface HTMLElementTagNameMap {
    'nosquare-viewer': HTMLElement & { view: string; stats?: { frames: number } };
  }
}

test('start page: a picture first, the 3D view after a click', async ({ page }) => {
  const problems = watch(page);
  const requested: string[] = [];
  page.on('request', (r) => requested.push(r.url()));
  await theme(page, 'light');
  await page.goto('');
  await expect(page.getByRole('img', { name: 'Detached house, 3D view' })).toBeVisible();
  await page.screenshot({ path: shot('landing') });
  expect(requested.filter((u) => u.includes('/viewer/'))).toEqual([]);
  await page.getByRole('button', { name: 'Open the 3D view' }).click();
  await drawn(page);
  await expect(page.getByRole('button', { name: 'Open the 3D view' })).toHaveCount(0);
  await page.waitForTimeout(400);
  await page.screenshot({ path: shot('landing-open') });
  await page.screenshot({ path: shot('landing-full'), fullPage: true });
  expect(problems).toEqual([]);
});

for (const d of demos) {
  test(`demo ${d.building}: every "try this" link changes the view and names things that exist`, async ({ page }) => {
    const problems = watch(page);
    await theme(page, 'light');
    await page.goto(`demo/${d.building}/`);
    await drawn(page); // opens on its own with a mouse
    for (const v of d.views) {
      await page.getByRole('link', { name: v.title, exact: true }).click();
      await expect(page.locator('.demo .text')).toHaveText(v.text);
      // Unknown ids and parameters are dropped by the viewer, so what comes back must hold all that was asked for.
      await expect.poll(async () => [...new URLSearchParams(await view(page)).keys()].sort()).toEqual([...new URLSearchParams(v.view).keys()].sort());
      const now = new URLSearchParams(await view(page));
      for (const key of ['storey', 'room', 'sel', 'layers']) expect(now.get(key)).toBe(new URLSearchParams(v.view).get(key));
      expect(new URL((await page.getByRole('link', { name: 'Open full screen' }).getAttribute('href'))!, page.url()).searchParams.get('building')).toBe(d.building);
      await page.waitForTimeout(500);
      if (v.id === 'valve') await expect(page.locator('nosquare-viewer').getByText(/^Shut off with/).first()).toBeInViewport();
      await page.locator('.demo').screenshot({ path: shot(`${d.building}-${v.id}`) });
    }
    await page.evaluate(() => scrollTo(0, 0));
    await page.screenshot({ path: shot(`demo-${d.building}`) });
    expect(problems).toEqual([]);
  });
}

test('full screen link opens the same view in the full viewer', async ({ page, context }) => {
  await page.goto('demo/detached-house/');
  await drawn(page);
  await page.getByRole('link', { name: 'Section through the stairs' }).click();
  await expect.poll(() => view(page)).toContain('cutv');
  const opened = context.waitForEvent('page');
  await page.getByRole('link', { name: 'Open full screen' }).click();
  const full = await opened;
  const problems = watch(full);
  await drawn(full);
  expect(await view(full)).toContain('cutv=x,4955');
  expect(problems).toEqual([]);
});

test('phone: nothing sticks out, the view waits for a tap', async ({ browser }) => {
  const context = await browser.newContext({ viewport: { width: 375, height: 760 }, hasTouch: true, isMobile: true, deviceScaleFactor: 2, reducedMotion: 'reduce', baseURL: 'http://127.0.0.1:4347/nosquare/' });
  const page = await context.newPage();
  const problems = watch(page);
  await theme(page, 'light');
  for (const path of ['', 'demo/terraced-house/', 'guide/measuring/', 'guide/accuracy/', 'reference/viewer/', 'reference/data-model/', 'reference/cli/']) {
    await page.goto(path);
    expect(await page.evaluate(() => document.documentElement.scrollWidth), path).toBeLessThanOrEqual(375);
    await page.screenshot({ path: shot(`phone-${path.replaceAll('/', '-') || 'landing'}`) });
  }
  await page.goto('demo/terraced-house/');
  await page.waitForTimeout(500);
  await expect(page.locator('nosquare-viewer')).toHaveCount(0);
  await page.getByRole('link', { name: 'All water pipes' }).tap();
  await drawn(page);
  await page.waitForTimeout(500);
  await page.screenshot({ path: shot('phone-demo-open') });
  expect(problems).toEqual([]);
  await context.close();
});

test('dark mode reaches the 3D view, search works without a network', async ({ page }) => {
  const problems = watch(page);
  await theme(page, 'dark');
  await page.goto('demo/terraced-house/');
  await drawn(page);
  await page.getByRole('link', { name: 'Section through the stairs' }).click();
  await page.waitForTimeout(600);
  await page.screenshot({ path: shot('dark-demo') });
  expect(await page.locator('nosquare-viewer').getAttribute('theme')).toBe('dark');
  for (const path of ['', 'guide/measuring/', 'guide/how-it-works/', 'reference/data-model/']) {
    await page.goto(path);
    await page.waitForLoadState('networkidle');
    await page.screenshot({ path: shot(`dark-${path.replaceAll('/', '-') || 'landing'}`) });
  }
  await page.keyboard.press('Control+k');
  await page.getByRole('searchbox').or(page.getByPlaceholder('Search')).first().fill('shut off valve');
  await expect(page.locator('.pagefind-ui__result').first()).toBeVisible();
  expect(problems).toEqual([]);
});

test('guide and reference pages', async ({ page }) => {
  const problems = watch(page);
  await theme(page, 'light');
  for (const path of ['guide/how-it-works/', 'guide/first-building/', 'guide/measuring/', 'guide/viewer/', 'guide/accuracy/', 'guide/drawings/', 'guide/objects-and-properties/', 'reference/cli/', 'reference/viewer/', 'reference/data-model/', 'reference/accuracy-study/']) {
    await page.goto(path);
    await expect(page.locator('h1')).toBeVisible();
    await page.screenshot({ path: shot(`page-${path.replaceAll('/', '-')}`), fullPage: path.startsWith('guide/') });
  }
  expect(problems).toEqual([]);
});
