// Runs the Windows program against a stand-in for the API and logs in through the computer's own browser.
// The program must be built with -tags e2e.
// Usage: node windows.mjs path\to\Batdelsbasen.exe screenshot.png
import { spawn } from 'node:child_process';
import { readFileSync } from 'node:fs';
import { createServer } from 'node:http';
import { setTimeout as sleep } from 'node:timers/promises';
import { chromium } from 'playwright';

const [exe, screenshot] = process.argv.slice(2);
const article = { id: 1, article_number: 'IMP-501', name: 'Impeller 6-blad', description: '', brand: 'Tohatsu', fits: '', price_ore: 34950, purchase_price_ore: null, visible_on_web: true, total_quantity: 5, stock: [] };
const api = createServer(async (req, res) => {
  const url = new URL(req.url, 'http://localhost');
  let body = '';
  for await (const chunk of req) body += chunk;
  console.log(req.method, url.pathname, body);
  const json = (value) => res.setHeader('Content-Type', 'application/json').end(JSON.stringify(value));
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
  await page.screenshot({ path: screenshot });
  const [exported] = await Promise.all([
    page.waitForEvent('download'),
    page.getByRole('button', { name: 'Exportera till Excel' }).click(),
  ]);
  if (readFileSync(await exported.path(), 'utf8') !== 'workbook') throw new Error('the exported file differs from what the API sent');
  await page.getByText('Hela registret är sparat').waitFor();
  // Asks Windows for USB drives. The test computer has none.
  await page.getByRole('button', { name: 'Backup', exact: true }).click();
  await page.getByText('Inget USB-minne hittat än.').waitFor();

  program.kill();
  await sleep(3000);
  program = start();
  page = await connect();
  await page.getByText('Anna Ek').waitFor();
  console.log('OK, and still logged in after a restart');
} catch (err) {
  await page?.screenshot({ path: screenshot }).catch(() => {});
  throw err;
} finally {
  program.kill();
  api.close();
  api.closeAllConnections();
}
process.exit();
