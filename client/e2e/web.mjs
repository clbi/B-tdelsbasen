// Runs the browser version against a real API, as a phone with a simulated passkey.
// Needs "npm run build:web" first and DATABASE_URL to point at an empty database.
// SCREENSHOTS is a folder to save pictures in.
import assert from 'node:assert/strict';
import { execFileSync, spawn } from 'node:child_process';
import { mkdtempSync, readFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { setTimeout as sleep } from 'node:timers/promises';
import { chromium } from 'playwright';

const root = join(import.meta.dirname, '../..');
const bin = join(mkdtempSync(join(tmpdir(), 'batdelar-')), 'api');
const origin = 'http://localhost:8074';
const env = { ...process.env, PUBLIC_URL: origin, LISTEN_ADDR: '127.0.0.1:8074' };
execFileSync('go', ['build', '-o', bin, './cmd/api'], { cwd: root });
const invite = execFileSync(bin, ['adduser', '-username', 'anna', '-name', 'Anna Ek'], { env, encoding: 'utf8' }).trim();
const api = spawn(bin, { env, stdio: 'inherit' });
const browser = await chromium.launch();

try {
  for (let tries = 0; !(await fetch(`${origin}/healthz`).then((res) => res.ok, () => false)); tries++) {
    assert.ok(tries < 50, 'the API did not start');
    await sleep(100);
  }
  const context = await browser.newContext({
    viewport: { width: 360, height: 740 }, deviceScaleFactor: 2, isMobile: true, hasTouch: true, locale: 'sv-SE', acceptDownloads: true,
  });
  context.setDefaultTimeout(5000);
  const page = await context.newPage();
  const problems = [];
  page.on('pageerror', (err) => problems.push(String(err)));
  // Also catches what the Content-Security-Policy blocks.
  page.on('console', (message) => message.type() === 'error' && !/favicon/.test(message.location().url) && problems.push(message.text()));
  const cdp = await context.newCDPSession(page);
  await cdp.send('WebAuthn.enable');
  await cdp.send('WebAuthn.addVirtualAuthenticator', {
    options: { protocol: 'ctap2', transport: 'internal', hasResidentKey: true, hasUserVerification: true, isUserVerified: true, automaticPresenceSimulation: true },
  });

  const button = (name, scope = page) => scope.getByRole('button', { name, exact: true });
  const field = (name, scope = page) => scope.getByLabel(name, { exact: true });
  /** Takes a picture and checks that nothing is wider than the phone. */
  const look = async (name) => {
    const wide = await page.evaluate(() => [...document.querySelectorAll('body *')]
      .filter((e) => e.checkVisibility() && e.getBoundingClientRect().right > innerWidth + 1)
      .map((e) => `${e.tagName}.${e.className}`));
    assert.deepEqual(wide, [], `${name} is too wide`);
    if (process.env.SCREENSHOTS) await page.screenshot({ path: join(process.env.SCREENSHOTS, `web-${name}.png`) });
  };

  assert.match(invite, /\/stmarin\/register#/);
  await page.goto(invite);
  await button('Skapa passkey').click();
  await page.getByRole('link', { name: 'Öppna Båtdelsbasen' }).click();
  await button('Logga in').waitFor();
  await look('login');
  await button('Logga in').click();

  await page.getByText('Registret är tomt.').waitFor();
  await button('Lagerplatser').click();
  for (const [code, name] of [['A1', 'Hylla vid dörren'], ['B2', 'Källaren']]) {
    await field('Kod').fill(code);
    await field('Namn, frivilligt').fill(name);
    await button('Lägg till').click();
    await page.getByRole('cell', { name: code, exact: true }).waitFor();
  }
  await look('locations');

  await button('Artiklar').click();
  const panel = page.getByRole('complementary');
  for (const [number, name, brand, price] of [
    ['IMP-501', 'Impeller 6-blad', 'Tohatsu', '349,50'],
    ['TST-0042-LÅNG', 'Tändstift med ett ganska långt namn för fyrtaktare', 'Yamaha', '89'],
  ]) {
    await button('Ny artikel').click();
    await field('Artikelnummer', panel).fill(number);
    await field('Benämning', panel).fill(name);
    await field('Märke', panel).fill(brand);
    await field('Pris inkl. moms, kr', panel).fill(price);
    await field('Syns på webben', panel).check();
    await button('Lägg upp artikel').click();
    await panel.getByText('I lager: 0').waitFor();
    await button('Stäng', panel).click();
    await panel.waitFor({ state: 'detached' });
  }
  await button('IMP-501').click();
  await button('Lägg till', panel).click();
  await panel.getByLabel('Lagerplats').selectOption({ label: 'A1, Hylla vid dörren' });
  await field('Antal', panel).fill('5');
  await look('take-in');
  await panel.locator('form').getByRole('button', { name: 'Lägg till' }).click();
  await panel.getByText('I lager: 5').waitFor();
  await button('Minska antal', panel).click();
  await field('Antal', panel).fill('1');
  await panel.locator('form').getByRole('button', { name: 'Minska antal' }).click();
  await panel.getByText('Klart. Antalet på A1 minskades med 1.').waitFor();
  await panel.getByText('I lager: 4').waitFor();
  await look('article');

  // The phone's back button closes the article, and the address survives a reload.
  await page.goBack();
  await panel.waitFor({ state: 'detached' });
  await page.getByRole('row', { name: /IMP-501/ }).getByText('4', { exact: true }).waitFor();
  await look('articles');
  const exporting = page.waitForEvent('download');
  await button('Exportera till Excel').click();
  const workbook = await exporting;
  assert.match(workbook.suggestedFilename(), /^Batdelsbasen \d{4}-\d\d-\d\d\.xlsx$/);
  assert.equal(readFileSync(await workbook.path()).subarray(0, 2).toString(), 'PK');
  await page.getByText('Hela registret är sparat').waitFor();
  await page.goForward();
  await page.reload();
  await panel.getByText('I lager: 4').waitFor();
  await button('Stäng', panel).click();

  await button('Personal').click();
  await button('Länk till ny enhet').click();
  assert.match(await field('Engångslänk').inputValue(), /^http:\/\/localhost:8074\/stmarin\/register#/);
  await look('staff');

  await button('Backup').click();
  const downloading = page.waitForEvent('download');
  await button('Hämta backup').click();
  const file = await downloading;
  assert.match(file.suggestedFilename(), /^Batdelsbasen \d{4}-\d\d-\d\d \d\d\.\d\d\.\d\d\.zip$/);
  assert.equal(readFileSync(await file.path()).subarray(0, 2).toString(), 'PK');
  await page.getByText('Kopian är hämtad').waitFor();
  await look('backup');

  assert.equal(await page.evaluate(() => document.cookie), '', 'scripts can read the session');
  // Tablets and computers get the same app.
  await button('Artiklar').click();
  for (const [name, width] of [['tablet', 820], ['computer', 1280]]) {
    await page.setViewportSize({ width, height: 800 });
    await page.getByRole('row', { name: /IMP-501/ }).waitFor();
    await look(name);
  }

  await button('Logga ut').click();
  await button('Logga in').waitFor();
  await page.reload();
  await button('Logga in').waitFor();
  assert.deepEqual(problems, []);
  console.log('OK');
} finally {
  await browser.close();
  api.kill();
}
