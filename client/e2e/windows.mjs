// Runs the Windows program against a stand-in for the API and logs in through the computer's own browser.
// Then lets it update itself from a pretended GitHub.
// The folder has the versions 1.0.0 to 1.0.3, built with -tags e2e and named like 1.0.0.exe.
// Usage: node windows.mjs path\to\folder screenshot.png
import { execFileSync, spawn } from 'node:child_process';
import { createHash } from 'node:crypto';
import { copyFileSync, mkdtempSync, readdirSync, readFileSync } from 'node:fs';
import { createServer } from 'node:http';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { setTimeout as sleep } from 'node:timers/promises';
import { chromium } from 'playwright';

const [versions, screenshot] = process.argv.slice(2);
const built = (version) => join(versions, `${version}.exe`);
const installed = mkdtempSync(join(tmpdir(), 'batdelar-'));
const exe = join(installed, 'Batdelsbasen.exe');
copyFileSync(built('1.0.0'), exe);
let released = '1.0.0';
let picture;
const article = { id: 1, article_number: 'IMP-501', name: 'Impeller 6-blad', description: '', brand: 'Tohatsu', fits: '', price_ore: 34950, purchase_price_ore: null, visible_on_web: true, total_quantity: 5, stock: [] };
const api = createServer(async (req, res) => {
  const url = new URL(req.url, 'http://localhost');
  const bytes = Buffer.concat(await Array.fromAsync(req));
  const body = bytes.toString();
  console.log(req.method, url.pathname, bytes.length < 1000 ? body : `${bytes.length} bytes`);
  const json = (value) => res.setHeader('Content-Type', 'application/json').end(JSON.stringify(value));
  if (url.pathname === '/repos/clbi/B-tdelsbasen/releases/latest') {
    const assets = ['Batdelsbasen.exe', 'SHA256SUMS'].map((name) => ({ name, url: `http://127.0.0.1:8071/${name}` }));
    return json({ tag_name: `v${released}`, assets });
  }
  if (url.pathname === '/Batdelsbasen.exe') return res.end(readFileSync(built(released)));
  if (url.pathname === '/SHA256SUMS') {
    return res.end(`${createHash('sha256').update(readFileSync(built(released))).digest('hex')}  Batdelsbasen.exe\n`);
  }
  if (url.pathname === '/healthz') return res.writeHead(204).end();
  if (url.pathname === '/login') {
    const back = new URLSearchParams({ code: 'code', state: url.searchParams.get('state') });
    return res.writeHead(302, { Location: `http://127.0.0.1:${url.searchParams.get('port')}/callback?${back}` }).end();
  }
  if (url.pathname === '/api/sessions') return json({ token: 'secret' });
  if (req.headers.authorization !== 'Bearer secret') return res.writeHead(401).end('{"code":"not_logged_in"}');
  if (url.pathname === '/api/me') return json({ id: 1, username: 'anna', name: 'Anna Ek', passkeys: 1 });
  if (url.pathname === '/api/articles' && req.method === 'POST') return json({ ...article, ...JSON.parse(body), id: 2 });
  if (url.pathname === '/api/articles') return json([article]);
  if (url.pathname === '/api/export') return res.end('workbook');
  if (url.pathname.endsWith('/image')) {
    if (req.method === 'GET') return res.setHeader('Content-Type', 'image/jpeg').end(picture);
    picture = bytes;
    return json({ ...article, image_updated_at: '2026-12-26T12:00:00Z' });
  }
  if (url.pathname.endsWith('/movements')) return json([]);
  return json(article);
}).listen(8071, '127.0.0.1');

const start = () => spawn(exe, { stdio: 'inherit' });

async function connect() {
  for (let attempt = 0; ; attempt++) {
    try {
      const browser = await chromium.connectOverCDP('http://127.0.0.1:9222');
      const page = browser.contexts()[0].pages()[0];
      if (page) {
        page.setDefaultTimeout(30_000);
        return page;
      }
    } catch (err) {
      if (attempt > 40) throw err;
    }
    if (attempt > 40) throw new Error('the window never opened');
    await sleep(500);
  }
}

// Waits for a window that belongs to the version, and not to one that is about to close.
async function connectTo(version) {
  for (let attempt = 0; attempt < 40; attempt++) {
    const page = await connect();
    const running = await page.evaluate(async () => (await (await fetch('/client/state')).json()).version).catch(() => '');
    if (running === version) return page;
    await sleep(1000);
  }
  throw new Error(`version ${version} never opened`);
}

// Asks the program to close, like the button in the corner of the window does.
const close = () => execFileSync('taskkill', ['/IM', 'Batdelsbasen.exe']);

let program = start();
let page;
try {
  page = await connect();
  await page.getByLabel('Adress').fill('http://localhost:8071');
  await page.getByRole('button', { name: 'Anslut' }).click();
  await page.getByRole('button', { name: 'Logga in' }).click();
  await page.getByText('Anna Ek').waitFor();
  await page.getByRole('cell', { name: 'Impeller 6-blad' }).waitFor();
  await page.getByRole('button', { name: 'Ny artikel' }).click();
  await page.getByLabel('Artikelnummer', { exact: true }).fill('ÅÄÖ-1');
  await page.getByLabel('Benämning', { exact: true }).fill('Tändstift');
  await page.getByRole('button', { name: 'Lägg upp artikel' }).click();
  await page.getByRole('heading', { name: 'Impeller 6-blad' }).waitFor();
  // The bytes of a picture must survive the way through the program, both to and from the API.
  const png = Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==', 'base64');
  await page.getByLabel('Välj bildfil').setInputFiles({ name: 'foto.png', mimeType: 'image/png', buffer: png });
  await page.getByText('Bilden är sparad.').waitFor();
  await page.getByRole('img', { name: 'Impeller 6-blad' }).evaluate((image) => image.decode());
  await page.screenshot({ path: screenshot });
  const [exported] = await Promise.all([
    page.waitForEvent('download'),
    page.getByRole('button', { name: 'Exportera till Excel' }).click(),
  ]);
  if (readFileSync(await exported.path(), 'utf8') !== 'workbook') throw new Error('the exported file differs from what the API sent');
  await page.getByText('Hela registret är sparat').waitFor();
  // Asks Windows for USB drives. The test computer has none.
  await page.getByRole('button', { name: 'Inställningar', exact: true }).click();
  await page.getByRole('button', { name: 'Backup', exact: true }).click();
  await page.getByText('Inget USB-minne hittat än.').waitFor();

  program.kill();
  await sleep(3000);
  program = start();
  page = await connect();
  await page.getByText('Anna Ek').waitFor();
  console.log('OK, and still logged in after a restart');

  released = '1.0.1';
  program.kill();
  await sleep(3000);
  program = start();
  page = await connectTo('1.0.1');
  await page.getByText('Anna Ek').waitFor();
  console.log('OK, updated when it started');

  released = '1.0.2';
  await page.getByText('En ny version av programmet är hämtad.').waitFor();
  await page.screenshot({ path: screenshot.replace('.png', '-update.png') });
  await page.getByRole('button', { name: 'Starta om nu' }).click();
  page = await connectTo('1.0.2');
  await page.getByText('Anna Ek').waitFor();
  console.log('OK, updated by the button');

  released = '1.0.3';
  await page.getByText('En ny version av programmet är hämtad.').waitFor();
  close();
  await sleep(3000);
  if (!readFileSync(exe).equals(readFileSync(built('1.0.3')))) throw new Error('closing did not install the new version');
  program = start();
  page = await connectTo('1.0.3');
  await page.getByText('Anna Ek').waitFor();
  await sleep(2000);
  const files = readdirSync(installed);
  if (files.length !== 1) throw new Error(`the updates left behind ${files}`);
  console.log('OK, updated by closing');
} catch (err) {
  await page?.screenshot({ path: screenshot }).catch(() => {});
  throw err;
} finally {
  // The program that an update opened is not our child.
  spawn('taskkill', ['/F', '/IM', 'Batdelsbasen.exe'], { stdio: 'inherit' });
  await sleep(1000);
  api.close();
  api.closeAllConnections();
}
process.exit();
