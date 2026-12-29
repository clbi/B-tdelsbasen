// Runs the client against a real API in a browser with a simulated passkey.
// Needs DATABASE_URL to point at an empty database. SCREENSHOTS is a folder to save pictures in.
import assert from 'node:assert/strict';
import { execFileSync, spawn } from 'node:child_process';
import { on } from 'node:events';
import { mkdirSync, mkdtempSync, readdirSync, readFileSync, renameSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { createInterface } from 'node:readline';
import { setTimeout as sleep } from 'node:timers/promises';
import { chromium } from 'playwright';

const root = join(import.meta.dirname, '../..');
const bin = mkdtempSync(join(tmpdir(), 'batdelar-'));
const usb = join(bin, 'usb');
const env = {
  ...process.env,
  PUBLIC_URL: 'http://localhost:8071',
  LISTEN_ADDR: '127.0.0.1:8071',
  CLIENT_ADDR: '127.0.0.1:8072',
  USB_DIR: usb,
};
execFileSync('go', ['build', '-o', join(bin, 'api'), './cmd/api'], { cwd: root });
execFileSync('go', ['build', '-o', join(bin, 'client'), '.'], { cwd: join(root, 'client') });

const invite = execFileSync(join(bin, 'api'), ['adduser', '-username', 'anna', '-name', 'Anna Ek'], { env, encoding: 'utf8' }).trim();
const api = spawn(join(bin, 'api'), { env, stdio: 'inherit' });
const client = spawn(join(bin, 'client'), { env, stdio: ['ignore', 'pipe', 'inherit'] });
// Keeps lines that are printed before they are asked for.
const clientLines = on(createInterface({ input: client.stdout }), 'line');
const nextLine = async () => (await clientLines.next()).value[0];
const browser = await chromium.launch();

// Restores to a schema of its own, where bo is only found if the backup had that account.
function restoreElsewhere(file) {
  const url = new URL(env.DATABASE_URL);
  execFileSync('psql', [env.DATABASE_URL, '-qc', 'create schema restored']);
  url.searchParams.set('search_path', 'restored');
  const restored = { ...env, DATABASE_URL: url.href };
  execFileSync(join(bin, 'api'), ['restore', '-file', file], { env: restored });
  assert.match(execFileSync(join(bin, 'api'), ['invite', '-username', 'bo'], { env: restored, encoding: 'utf8' }), /register#/);
}

try {
  await nextLine();
  const context = await browser.newContext({ viewport: { width: 1280, height: 800 }, locale: 'sv-SE' });
  context.setDefaultTimeout(5000);
  const web = await context.newPage();
  const cdp = await context.newCDPSession(web);
  await cdp.send('WebAuthn.enable');
  await cdp.send('WebAuthn.addVirtualAuthenticator', {
    options: { protocol: 'ctap2', transport: 'internal', hasResidentKey: true, hasUserVerification: true, isUserVerified: true, automaticPresenceSimulation: true },
  });
  await web.goto(invite);
  await web.getByRole('button', { name: 'Skapa passkey' }).click();
  await web.getByText('Klart.').waitFor();

  const page = await context.newPage();
  const crashes = [];
  page.on('pageerror', (err) => crashes.push(err));
  const button = (name, scope = page) => scope.getByRole('button', { name, exact: true });
  const field = (name, scope = page) => scope.getByLabel(name, { exact: true });
  const shot = async (name) => process.env.SCREENSHOTS && page.screenshot({ path: join(process.env.SCREENSHOTS, `${name}.png`) });

  await page.goto('http://127.0.0.1:8072');
  await field('Adress').fill('http://localhost:8073');
  await button('Anslut').click();
  await page.getByText('Servern går inte att nå.').waitFor();
  await field('Adress').fill('http://localhost:8071');
  await shot('server');
  await button('Anslut').click();

  await button('Logga in').click();
  const line = await nextLine();
  await shot('login');
  await web.goto(line.slice(line.indexOf('http')));
  await web.getByRole('button', { name: 'Logga in med passkey' }).click();
  await web.getByRole('heading', { name: 'Du är inloggad' }).waitFor();
  await page.getByText('Anna Ek').waitFor();

  // The question mark opens with a mouse, a key and a tap, and closes again.
  const help = page.getByRole('button', { name: 'Förklaring: Kod' });
  const tip = page.getByRole('tooltip');
  await button('Lagerplatser').click();
  await help.hover();
  await tip.getByText('till exempel A1').waitFor();
  await field('Kod').hover();
  await tip.waitFor({ state: 'detached' });
  await help.focus();
  await page.keyboard.press('Enter');
  await tip.waitFor();
  await page.keyboard.press('Escape');
  await tip.waitFor({ state: 'detached' });
  await help.dispatchEvent('pointerenter', { pointerType: 'touch' });
  await help.dispatchEvent('click');
  await tip.waitFor();
  await page.getByRole('heading', { name: 'Lagerplatser' }).click();
  await tip.waitFor({ state: 'detached' });
  for (const [code, name] of [['A1', 'Hylla vid dörren'], ['B2', 'Källaren']]) {
    await field('Kod').fill(code);
    await field('Namn, frivilligt').fill(name);
    await button('Lägg till').click();
    await page.getByRole('cell', { name: code, exact: true }).waitFor();
  }
  await shot('locations');

  await button('Artiklar').click();
  await page.getByText('Registret är tomt.').waitFor();
  await button('Ny artikel').click();
  const panel = page.getByRole('complementary');
  await field('Artikelnummer', panel).fill('IMP-501');
  await field('Benämning', panel).fill('Impeller 6-blad');
  await field('Märke', panel).fill('Tohatsu');
  await field('Syns på webben', panel).check();
  await button('Lägg upp artikel').click();
  await panel.getByText('behöver ett pris').waitFor();
  await field('Pris inkl. moms, kr', panel).fill('349,50');
  await button('Lägg upp artikel').click();
  await panel.getByText('I lager: 0').waitFor();

  await button('Lägg till', panel).click();
  await panel.getByLabel('Lagerplats').selectOption({ label: 'A1, Hylla vid dörren' });
  await field('Antal', panel).fill('5');
  await field('Anledning', panel).fill('Inleverans');
  await panel.locator('form').getByRole('button', { name: 'Lägg till' }).click();
  await panel.getByText('I lager: 5').waitFor();
  await panel.getByText('Klart. 5 tillagda på A1.').waitFor();

  await button('Flytta', panel).hover();
  await tip.getByText('Totalen ändras inte.').waitFor();
  await shot('tooltip');
  await button('Flytta', panel).click();
  await tip.waitFor({ state: 'detached' });
  await shot('move');
  await field('Till', panel).selectOption({ label: 'B2, Källaren' });
  await field('Antal', panel).fill('9');
  await panel.locator('form').getByRole('button', { name: 'Flytta' }).click();
  await panel.getByText('Det finns inte så många på platsen.').waitFor();
  await field('Antal', panel).fill('2');
  await panel.locator('form').getByRole('button', { name: 'Flytta' }).click();
  await panel.getByText('B2, nu 2').waitFor();
  const row = page.getByRole('row', { name: /IMP-501/ });
  assert.match((await row.innerText()).replace(/\s/g, ' '), /Impeller 6-blad Tohatsu 5 349,50 kr Synlig/);
  await shot('article');

  await page.getByRole('searchbox').fill('yamaha');
  await page.getByText('Ingen artikel matchar sökningen.').waitFor();
  await page.getByRole('searchbox').fill('tohatsu impeller');
  await row.waitFor();

  const [exported] = await Promise.all([page.waitForEvent('download'), button('Exportera till Excel').click()]);
  assert.match(exported.suggestedFilename(), /^Batdelsbasen \d{4}-\d\d-\d\d\.xlsx$/);
  assert.equal(readFileSync(await exported.path()).subarray(0, 2).toString(), 'PK');
  await page.getByText('Hela registret är sparat').waitFor();
  await shot('export');
  if (process.env.SCREENSHOTS) await exported.saveAs(join(process.env.SCREENSHOTS, 'export.xlsx'));

  // A list from Excel: first a look, then the import.
  await button('Inställningar').click();
  await button('Importera från Excel').click();
  const pick = async (path) => {
    const choosing = page.waitForEvent('filechooser');
    await page.getByRole('button', { name: /^Välj (en annan )?fil$/ }).click();
    await (await choosing).setFiles(path);
  };
  await pick({ name: 'fel.xlsx', mimeType: '', buffer: Buffer.from('inte Excel') });
  await page.getByText('formatet Excel-arbetsbok').waitFor();
  await pick(join(import.meta.dirname, 'lista.xlsx'));
  await page.getByText('Raderna 6 och 7, LOCK-300.').waitFor();
  await page.getByText('Lagerplatser som läggs upp: 1 och Utan låda.').waitFor();
  await page.getByText('Pris: 349,50 kr → 375,00 kr'.replaceAll(' kr', '\u00a0kr')).waitFor();
  await shot('import');
  if (process.env.SCREENSHOTS) await page.locator('main').evaluate((e) => e.scrollTo(0, e.scrollHeight));
  await shot('import-end');
  await page.getByRole('checkbox').check();
  await button('Importera 4 artiklar').click();
  await page.getByText('3 artiklar har lagts upp och 1 artikel har ändrats.').waitFor();
  await button('Visa artiklarna').click();
  await page.getByRole('row', { name: /RING-100/ }).getByText('5', { exact: true }).waitFor();

  // A heading sorts what the search found, and a second press turns it around.
  const numbers = () => page.locator('tbody tr td:first-child').allInnerTexts();
  const sorted = async (heading, order, column) => {
    await button(heading).click();
    await page.locator(`th[aria-sort="${order}"]`).getByText(heading).waitFor();
    const collator = new Intl.Collator('sv');
    for (let tries = 0; ; tries++) {
      const shown = (await page.locator(`tbody tr td:nth-child(${column})`).allInnerTexts()).filter(Boolean);
      const want = shown.toSorted(collator.compare);
      if (order === 'descending') want.reverse();
      if (shown.length > 1 && shown.join() === want.join()) break;
      assert.ok(tries < 50, `${heading} ${order}: ${shown}`);
      await sleep(100);
    }
  };
  const before = (await numbers()).length;
  await sorted('Benämning', 'ascending', 2);
  await sorted('Benämning', 'descending', 2);
  await shot('sort');
  await page.getByRole('searchbox').fill('imp');
  await page.waitForFunction((n) => document.querySelectorAll('tbody tr').length < n, before);
  await page.locator('th[aria-sort="descending"]').getByText('Benämning').waitFor();
  await page.getByRole('searchbox').fill('');

  await button('Inställningar').click();
  await button('Personal').click();
  await field('Namn').fill('Bo Alm');
  await field('Kortnamn').fill('bo');
  await button('Lägg till').click();
  assert.match(await field('Engångslänk').inputValue(), /^http:\/\/localhost:8071\/stmarin\/register#/);
  await shot('staff');

  await button('Inställningar').click();
  await button('Backup').click();
  await page.getByText('Inget USB-minne hittat än.').waitFor();
  assert.equal(await button('Spara backup').isDisabled(), true);
  await shot('backup-empty');
  mkdirSync(usb);
  await page.getByText('Hittade USB-minne').waitFor();
  await button('Spara backup').click();
  await page.getByText('Backupen är klar.', { exact: true }).waitFor();
  await shot('backup');
  const [backup, ...others] = readdirSync(usb);
  assert.deepEqual(others, []);
  restoreElsewhere(join(usb, backup));
  // Only an empty location can be deleted.
  await button('Lagerplatser').click();
  await field('Kod').fill('TOM');
  await button('Lägg till').click();
  await button('Ta bort TOM').click();
  await page.getByText('Ta bort lagerplatsen TOM?').waitFor();
  await shot('delete-location');
  await button('Avbryt').click();
  await button('Ta bort TOM').click();
  await button('Ja, ta bort').click();
  await page.getByRole('cell', { name: 'TOM', exact: true }).waitFor({ state: 'detached' });
  await page.getByRole('cell', { name: 'A1', exact: true }).waitFor();
  assert.equal(await button('Ta bort A1').count(), 0);

  // A mistake after the backup, which restoring takes back.
  await field('Kod').fill('FEL');
  await button('Lägg till').click();
  await page.getByRole('cell', { name: 'FEL', exact: true }).waitFor();
  await button('Inställningar').click();
  await button('Backup').click();
  await button('Välj en backup').click();
  await button('Fortsätt').click();
  await shot('restore');
  await button('Byt ut registret').click();
  await page.getByText('Registret är återläst.').waitFor();
  await shot('restored');
  await button('Lagerplatser').click();
  await page.getByRole('cell', { name: 'A1', exact: true }).waitFor();
  assert.equal(await page.getByRole('cell', { name: 'FEL', exact: true }).count(), 0);
  const undo = readdirSync(usb).find((name) => name !== backup);
  rmSync(join(usb, undo));
  await button('Inställningar').click();
  await button('Backup').click();

  // A new day: the program saves by itself on a drive that has an old backup.
  renameSync(join(usb, backup), join(usb, 'Batdelsbasen 2020-01-02 10.00.00.zip'));
  for (let tries = 0; readdirSync(usb).filter((name) => name.endsWith('.zip')).length < 2; tries++) {
    assert.ok(tries < 50, 'no automatic backup');
    await sleep(200);
  }
  rmSync(usb, { recursive: true });
  await page.getByText('Inget USB-minne hittat än.').waitFor();

  await button('Logga ut').click();
  await button('Logga in').waitFor();
  assert.deepEqual(crashes, []);
  console.log('OK');
} finally {
  await browser.close();
  client.kill();
  api.kill();
}
