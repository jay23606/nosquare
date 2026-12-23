// Load and frame times of a built app in headless Chromium with software GL. Usage: node scripts/measure.mjs [building]
import { chromium } from '@playwright/test';
import { preview } from 'vite';

const building = process.argv[2] ?? 'office';
const server = await preview({ preview: { port: 4197, strictPort: true, host: '127.0.0.1' }, logLevel: 'error' });
try {
  const browser = await chromium.launch({ args: ['--use-angle=swiftshader', '--enable-unsafe-swiftshader', '--ignore-gpu-blocklist'] });
  const page = await browser.newPage({ viewport: { width: 1280, height: 800 } });
  await page.goto('about:blank');
  const t0 = Date.now();
  await page.goto(`http://127.0.0.1:4197/?building=${building}`);
  await page.waitForFunction(() => document.querySelector('nosquare-viewer')?.stats?.frames > 0);
  const load = Date.now() - t0;
  const result = await page.evaluate(async () => {
    const el = document.querySelector('nosquare-viewer');
    const e = el.engine;
    const frame = () => new Promise((r) => requestAnimationFrame(r));
    const gl = e.canvas.getContext('webgl2');
    const pixel = new Uint8Array(4);
    const median = (list) => list.sort((a, b) => a - b)[list.length >> 1];
    const run = async (view, n = 15) => {
      el.view = view;
      for (let i = 0; i < 3; i++) await frame();
      const cpu = [];
      const total = [];
      for (let i = 0; i < n; i++) {
        e.zoomBy(i % 2 ? 1.01 : 0.99);
        const t = performance.now();
        e.render(t);
        cpu.push(performance.now() - t);
        gl.readPixels(0, 0, 1, 1, gl.RGBA, gl.UNSIGNED_BYTE, pixel); // waits for the picture
        total.push(performance.now() - t);
      }
      return { cpuMs: +median(cpu).toFixed(2), withSoftwareGlMs: +median(total).toFixed(1), ...(({ calls, triangles }) => ({ calls, triangles }))(el.stats) };
    };
    const time = (f, n = 9) => median(Array.from({ length: n }, () => { const t = performance.now(); f(); return performance.now() - t; })).toFixed(2);
    const out = { whole: await run(''), storey: await run('storey=' + e.model.storeyIds[0]), systems: await run('mode=xray&layers=' + [...new Set(e.model.geo.systems.map((s) => s.type))].join(',')) };
    out.pickMs = time(() => e.pick(640, 400));
    out.restyleMs = time(() => e.applyStyles());
    return out;
  });
  console.log(JSON.stringify({ building, loadMs: load, ...result }, null, 1));
  await browser.close();
} finally {
  await server.close();
}
