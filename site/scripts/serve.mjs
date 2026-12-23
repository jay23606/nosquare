// Serves dist/ under /nosquare/ like GitHub Pages does. Usage: node scripts/serve.mjs [port]
import { createReadStream, existsSync, statSync } from 'node:fs';
import { createServer } from 'node:http';
import { extname, join, normalize } from 'node:path';

const port = Number(process.argv[2] ?? 4347);
const TYPES = { '.html': 'text/html; charset=utf-8', '.js': 'text/javascript', '.css': 'text/css', '.json': 'application/json', '.svg': 'image/svg+xml', '.webp': 'image/webp', '.png': 'image/png', '.pdf': 'application/pdf', '.wasm': 'application/wasm', '.xml': 'application/xml' };
createServer((req, res) => {
  const path = decodeURIComponent(new URL(req.url, 'http://x').pathname);
  let file = path.startsWith('/nosquare/') ? join('dist', normalize(path.slice('/nosquare'.length))) : '';
  if (file && existsSync(file) && statSync(file).isDirectory()) file = join(file, 'index.html');
  const found = file && existsSync(file);
  res.writeHead(found ? 200 : 404, { 'content-type': found ? (TYPES[extname(file)] ?? 'application/octet-stream') : 'text/plain' });
  if (found) createReadStream(file).pipe(res);
  else res.end('not found');
}).listen(port, '127.0.0.1', () => console.log(`http://127.0.0.1:${port}/nosquare/`));
