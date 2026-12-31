// Runs the browser version against a real API, as a phone with a simulated passkey.
// Then looks at the catalogue as a customer. Needs "npm run build:web" and "npm run build" in catalogue first,
// and DATABASE_URL to point at an empty database.
// SCREENSHOTS is a folder to save pictures in.
import assert from 'node:assert/strict';
import { execFileSync, spawn } from 'node:child_process';
import { createHash } from 'node:crypto';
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
  const look = async (name, shown = page) => {
    const wide = await shown.evaluate(() => [...document.querySelectorAll('body *')]
      .filter((e) => e.checkVisibility() && e.getBoundingClientRect().right > innerWidth + 1)
      .map((e) => `${e.tagName}.${e.className}`));
    assert.deepEqual(wide, [], `${name} is too wide`);
    if (process.env.SCREENSHOTS) await shown.screenshot({ path: join(process.env.SCREENSHOTS, `web-${name}.png`) });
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
  await button('Ta bort B2').click();
  await look('delete-location');
  await button('Avbryt').click();

  await button('Artiklar').click();
  const panel = page.getByRole('complementary');
  for (const [number, name, brand, price] of [
    ['IMP-501', 'Impeller 6-blad', 'Tohatsu', '349,50'],
    ['TST-0042-LÅNG', 'Tändstift med ett ganska långt namn för fyrtaktare', 'Yamaha', '89'],
    ['DOLD-1', 'Impeller som bara personalen ser', 'Tohatsu', '10'],
  ]) {
    await button('Ny artikel').click();
    await field('Artikelnummer', panel).fill(number);
    await field('Benämning', panel).fill(name);
    await field('Märke', panel).fill(brand);
    await field('Pris inkl. moms, kr', panel).fill(price);
    if (number !== 'DOLD-1') await field('Syns på webben', panel).check();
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
  await field('Slängd', panel).check();
  assert.equal(await field('Pris per styck, kr', panel).count(), 0);
  await field('Såld', panel).check();
  assert.equal(await field('Pris per styck, kr', panel).inputValue(), '349,50');
  await field('Pris per styck, kr', panel).fill('300');
  await look('sell');
  await panel.locator('form').getByRole('button', { name: 'Minska antal' }).click();
  await panel.getByText(/Klart\. 1 såld från A1 för 300,00\skr\./).waitFor();
  await panel.getByText(/Sålt för 300,00\skr styck/).waitFor();
  await panel.getByText('I lager: 4').waitFor();
  await look('article');

  // A photo from the phone is made smaller before it is sent.
  const photo = Buffer.from(await page.evaluate(() => {
    const canvas = document.createElement('canvas');
    [canvas.width, canvas.height] = [3000, 2000];
    const context = canvas.getContext('2d');
    context.fillStyle = '#dbe6f7';
    context.fillRect(0, 0, 3000, 2000);
    context.fillStyle = '#1f63d6';
    context.arc(1500, 1000, 700, 0, 7);
    context.fill();
    return canvas.toDataURL('image/png').split(',')[1];
  }), 'base64');
  const choosing = page.waitForEvent('filechooser');
  await button('Ta foto', panel).click();
  const camera = await choosing;
  assert.equal(await camera.element().getAttribute('capture'), 'environment', 'the button does not open the camera');
  await camera.setFiles({ name: 'foto.png', mimeType: 'image/png', buffer: photo });
  await panel.getByText('Bilden är sparad.').waitFor();
  const size = (image) => image.evaluate(async (e) => (await e.decode(), [e.naturalWidth, e.naturalHeight]));
  assert.deepEqual(await size(panel.getByRole('img', { name: 'Impeller 6-blad' })), [1000, 667]);
  await panel.getByText('Bilden är sparad.').scrollIntoViewIfNeeded();
  await look('picture');
  const choosingSaved = page.waitForEvent('filechooser');
  await button('Välj bild', panel).click();
  assert.equal(await (await choosingSaved).element().getAttribute('capture'), null, 'the button does not show saved pictures');

  // The phone's back button closes the article, and the address survives a reload.
  await page.goBack();
  await panel.waitFor({ state: 'detached' });
  await page.getByRole('row', { name: /IMP-501/ }).getByText('4', { exact: true }).waitFor();
  await look('articles');
  const first = (number) => page.locator('tbody tr').first().getByRole('button', { name: number, exact: true }).waitFor();
  await field('Sortera på').selectOption('Pris');
  await first('DOLD-1');
  await button('▲ Stigande').click();
  await first('IMP-501');
  await look('sort');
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

  await button('Inställningar').click();
  await page.getByText('Anna Ek').and(page.locator(':visible')).waitFor();
  await look('settings');
  await button('Mejl').click();
  await page.getByText('Mejlen är inte inställda än.').waitFor();
  assert.equal(await field('API-nyckel från Resend').getAttribute('type'), 'password');
  assert.equal(await button('Skicka provmejl').count(), 0);
  await look('mail');

  await button('Inställningar').click();
  await button('Importera från Excel').click();
  const choosingList = page.waitForEvent('filechooser');
  await button('Välj fil').click();
  await (await choosingList).setFiles(join(import.meta.dirname, 'lista.xlsx'));
  await page.getByText('Raderna 6 och 7, LOCK-300.').waitFor();
  await look('import');
  await button('Avbryt').click();
  await button('Välj fil').waitFor();

  await button('Statistik').click();
  await page.getByRole('region', { name: 'Lagervärde' }).getByText(/1.398,00\skr/).waitFor(); // 4 × 349,50
  await page.getByRole('region', { name: 'Försäljning' }).getByRole('row', { name: /300,00\skr/ }).waitFor();
  await page.getByRole('region', { name: 'Sålt och slängt' }).getByRole('row', { name: /Impeller 6-blad.*Såld.*Anna Ek/ }).waitFor();
  await look('statistics');

  await button('Inställningar').click();
  await button('Personal').click();
  await button('Länk till ny enhet').click();
  assert.match(await field('Engångslänk').inputValue(), /^http:\/\/localhost:8074\/stmarin\/register#/);
  await look('staff');

  await button('Inställningar').click();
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
  for (const [name, width] of [['tablet', 820], ['small-window', 900], ['computer', 1280]]) {
    await page.setViewportSize({ width, height: 800 });
    await page.getByRole('row', { name: /IMP-501/ }).waitFor();
    await look(name);
  }

  // What customers see, without being logged in.
  const visitor = await (await browser.newContext({ viewport: { width: 360, height: 740 }, deviceScaleFactor: 2, isMobile: true, hasTouch: true, locale: 'sv-SE' })).newPage();
  visitor.setDefaultTimeout(5000);
  visitor.on('pageerror', (err) => problems.push(String(err)));
  visitor.on('console', (message) => message.type() === 'error' && !/favicon/.test(message.location().url) && problems.push(message.text()));
  await visitor.goto(`${origin}/delar/`); // the first address
  assert.equal(visitor.url(), `${origin}/`);
  await visitor.getByRole('link', { name: /Tändstift.*89 kr.*Inte i lager just nu/ }).waitFor();
  assert.equal(await visitor.getByRole('listitem').count(), 2, 'a hidden article is in the catalogue');
  await look('catalogue', visitor);
  await visitor.getByLabel('Sök reservdel').fill('tohatsu impeller');
  await visitor.getByRole('link', { name: /Tändstift/ }).waitFor({ state: 'detached' });
  await visitor.getByRole('link', { name: /Impeller 6-blad.*349,50 kr.*Finns i lager/ }).click();
  await visitor.getByRole('heading', { name: 'Impeller 6-blad' }).waitFor();
  assert.deepEqual(await size(visitor.getByRole('img', { name: 'Impeller 6-blad' })), [1000, 667]);
  await look('catalogue-article', visitor);
  await visitor.reload();
  await visitor.getByRole('heading', { name: 'Impeller 6-blad' }).waitFor();
  await visitor.goBack();
  await visitor.getByRole('link', { name: /Impeller 6-blad/ }).waitFor();
  assert.equal(await visitor.getByLabel('Sök reservdel').inputValue(), 'tohatsu impeller');
  await visitor.getByRole('link', { name: /Stallarholmens Marin/ }).click();
  await visitor.getByRole('link', { name: /Tändstift/ }).waitFor();
  await visitor.setViewportSize({ width: 1280, height: 800 });
  await look('catalogue-computer', visitor);
  await visitor.getByRole('link', { name: /Impeller 6-blad/ }).click();
  await visitor.getByRole('heading', { name: 'Impeller 6-blad' }).waitFor();
  await look('catalogue-article-computer', visitor);

  await visitor.setViewportSize({ width: 360, height: 740 });
  await visitor.getByLabel('Namn').fill('Örjan Berg');
  await visitor.getByLabel('Telefon eller mejl').fill('ring mig');
  await visitor.getByLabel('Meddelande').fill('Passar den en Tohatsu 9.8 från 2015?');
  await button('Skicka förfrågan', visitor).click();
  await visitor.getByText('Skriv ett telefonnummer eller en mejladress').waitFor();
  await visitor.getByLabel('Telefon eller mejl').fill('070-123 45 67');
  await look('ask', visitor);
  await button('Skicka förfrågan', visitor).click();
  await visitor.getByText('Tack, vi har fått din förfrågan').waitFor();

  await page.setViewportSize({ width: 360, height: 740 });
  await page.reload();
  await button('Förfrågningar (1)').click();
  await page.getByText('Passar den en Tohatsu 9.8 från 2015?').waitFor();
  assert.equal(await page.getByRole('link', { name: '070-123 45 67' }).getAttribute('href'), 'tel:0701234567');
  const rows = await page.getByRole('navigation').getByRole('button').evaluateAll((all) => all.map((e) => e.offsetTop));
  assert.equal(new Set(rows).size, 1, 'the menu does not fit on one row');
  await look('inquiries');

  // Claude is let in the way it asks to be, and suggests an answer.
  await button('Inställningar').click();
  await button('Claude och ChatGPT').click();
  const address = await field('Adress till registret').inputValue();
  assert.equal(address, `${origin}/stmarin/mcp`);
  await page.getByText('Du har inte kopplat någon assistent än.').waitFor();
  const callback = 'https://claude.ai/api/mcp/auth_callback';
  const verifier = 'en-hemlighet-som-bara-claude-har-och-som-ar-lang';
  await context.route(`${callback}*`, (route) => route.fulfill({ contentType: 'text/html', body: '<title>Claude</title>' }));
  await page.goto(`${origin}/stmarin/oauth/authorize?${new URLSearchParams({
    response_type: 'code', client_id: 'claude', redirect_uri: callback, state: 's', resource: address,
    code_challenge: createHash('sha256').update(verifier).digest('base64url'), code_challenge_method: 'S256',
  })}`);
  await page.getByRole('heading', { name: 'Koppla Claude' }).waitFor();
  await look('authorize');
  await button('Godkänn med passkey').click();
  await page.waitForURL(`${callback}*`);
  const back = new URL(page.url()).searchParams;
  assert.equal(back.get('state'), 's');
  const { access_token } = await (await fetch(`${origin}/stmarin/oauth/token`, {
    method: 'POST',
    body: new URLSearchParams({ grant_type: 'authorization_code', code: back.get('code'), code_verifier: verifier, client_id: 'claude', redirect_uri: callback }),
  })).json();
  const tool = async (name, args) => {
    const res = await fetch(address, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', Accept: 'application/json, text/event-stream', Authorization: `Bearer ${access_token}` },
      body: JSON.stringify({ jsonrpc: '2.0', id: 1, method: 'tools/call', params: { name, arguments: args } }),
    });
    return (await res.json()).result.structuredContent;
  };
  const { inquiries: [waiting] } = await tool('list_new_inquiries', {});
  assert.match(waiting.message, /Tohatsu/);
  const draft = 'Hej {namn}!\n\nJa, vi har impellern hemma. Den kostar 349,50 kr inklusive moms. Vi kontrollerar gärna att den passar din motor. Vilket modellnummer står det på den?\n\nHälsningar, Stallarholmens Marin';
  assert.deepEqual(await tool('save_reply_draft', { inquiry_id: waiting.id, text: draft }), { saved: true });
  await page.goto(`${origin}/stmarin/#assistants`);
  await button('Koppla från').waitFor();
  await look('assistants');
  await button('Koppla från').click();
  await page.getByText('Du har inte kopplat någon assistent än.').waitFor();
  assert.equal((await fetch(address, { method: 'POST', headers: { Authorization: `Bearer ${access_token}` } })).status, 401);
  await button('Förfrågningar (1)').click();
  assert.match(await field('Förslag på svar').inputValue(), /^Hej Örjan Berg!\n\nJa/);
  assert.equal(await page.getByRole('link', { name: 'Öppna i mejlen' }).count(), 0); // the customer left a phone number
  await look('draft');
  await button('Markera besvarad').click();
  await page.getByText('Besvarad', { exact: true }).waitFor();
  await button('Förfrågningar').waitFor(); // without a number
  await button('Impeller 6-blad').click();
  await panel.getByText('I lager: 4').waitFor();

  await button('Ta bort artikeln', panel).click();
  await panel.getByText('Det finns 4 kvar i lager.').waitFor();
  await panel.getByRole('alertdialog').scrollIntoViewIfNeeded();
  await look('delete');
  await button('Ja, ta bort', panel).click();
  await panel.getByText('Artikeln är borttagen').waitFor();
  assert.equal(await button('Minska antal', panel).count(), 0);
  await look('deleted');
  await button('Stäng', panel).click();
  const impeller = page.getByRole('row', { name: /IMP-501/ });
  await impeller.waitFor({ state: 'detached' });
  await visitor.goto(origin);
  await visitor.getByRole('link', { name: /Tändstift/ }).waitFor();
  assert.equal(await visitor.getByRole('link', { name: /Impeller/ }).count(), 0, 'a deleted article is in the catalogue');
  await button('Visa borttagna artiklar').click();
  await impeller.waitFor();
  assert.equal(await page.getByRole('row', { name: /TST-0042/ }).count(), 0);
  await look('deleted-list');
  await button('IMP-501').click();
  await button('Lägg tillbaka', panel).click();
  await panel.getByText('I lager: 4').waitFor();
  await button('Stäng', panel).click();
  await page.getByText('Inga artiklar är borttagna.').waitFor();
  await button('Tillbaka till registret').click();
  await impeller.waitFor();

  // A kit of two articles, one of which lies in two places.
  await page.getByRole('row', { name: /TST-0042/ }).click();
  for (const [place, quantity] of [['A1, Hylla vid dörren', '5'], ['B2, Källaren', '4']]) {
    await button('Lägg till', panel).click();
    await panel.getByLabel('Lagerplats').selectOption({ label: place });
    await field('Antal', panel).fill(quantity);
    await panel.locator('form').getByRole('button', { name: 'Lägg till' }).click();
    await panel.getByText(`Klart. ${quantity} tillagda`).waitFor();
  }
  await button('Stäng', panel).click();
  await button('Ny artikel').click();
  await field('Artikelnummer', panel).fill('SATS-1');
  await field('Benämning', panel).fill('Servicesats 9,8 hk');
  await field('Pris inkl. moms, kr', panel).fill('600');
  await button('Lägg upp artikel').click();
  await button('Gör till en sats', panel).click();
  for (const [query, name] of [['impeller 6', 'IMP-501 Impeller 6-blad'], ['tst', 'TST-0042-LÅNG Tändstift med ett ganska långt namn för fyrtaktare']]) {
    await field('Lägg till en del', panel).fill(query);
    await button(`Lägg till ${name}`, panel).click();
  }
  await field('TST-0042-LÅNG Tändstift med ett ganska långt namn för fyrtaktare', panel).fill('4');
  await button('Spara innehållet', panel).scrollIntoViewIfNeeded();
  await look('kit-edit');
  await button('Spara innehållet', panel).click();
  await panel.getByText('Räcker till: 2 satser').waitFor();
  await panel.getByText(/Delarna kostar 705,50\skr var för sig\./).waitFor();
  await button('Sälj sats', panel).click();
  await field('Antal satser', panel).fill('2');
  await panel.getByText('2 från A1, Hylla vid dörren').waitFor();
  const plugs = panel.getByRole('group', { name: /8 st Tändstift/ });
  assert.equal(await plugs.getByLabel(/från A1/).inputValue(), '5');
  assert.equal(await plugs.getByLabel(/från B2/).inputValue(), '3');
  await plugs.getByLabel(/från B2/).fill('2');
  await button('Sälj', panel).click();
  await panel.getByText(/Det ska gå åt 8 av Tändstift.*skrivit 7/).waitFor();
  await plugs.getByLabel(/från B2/).fill('3');
  await field('Pris per sats, kr', panel).fill('550');
  await plugs.scrollIntoViewIfNeeded();
  await look('kit-sell');
  await button('Sälj', panel).click();
  await panel.getByText(/Klart\. 2 sålda för 1.100,00\skr\./).waitFor();
  await panel.getByText('Räcker till: 0 satser').waitFor();
  await panel.getByText('Sats, räckte sedan till 0').waitFor();
  await look('kit');
  await button('Stäng', panel).click();
  await page.getByRole('row', { name: /SATS-1.*Sats/ }).waitFor();
  await look('kit-list');
  await button('IMP-501').click();
  await panel.getByText('I lager: 2').waitFor();
  await panel.getByText('Sålt i satsen SATS-1').waitFor();
  await button('Ta bort artikeln', panel).click();
  await button('Ja, ta bort', panel).click();
  await panel.getByText('Artikeln ingår i en sats.').waitFor();
  assert.match(problems.pop() ?? '', /409/); // the browser reports the refusal too
  await panel.getByRole('button', { name: /^SATS-1/ }).click();
  await panel.getByRole('heading', { name: 'Servicesats 9,8 hk' }).waitFor();
  await button('Stäng', panel).click();

  await button('Inställningar').click();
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
