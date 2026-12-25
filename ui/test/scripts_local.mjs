// Scripts on files on this computer: the office dev server serves a sheet and a document and this drives the script editor in each, in a browser. Usage: OFFICE_TEST=office.test PLAYWRIGHT=... SHOTS=dir node office_local.mjs
const { chromium } = await import(process.env.PLAYWRIGHT || 'playwright');
import { spawn } from 'node:child_process';
import { mkdtempSync, readFileSync, existsSync } from 'node:fs';
import { tmpdir } from 'node:os';
import path from 'node:path';

const fails = [];
const ok = (c, m) => { console.log((c ? 'ok   ' : 'FAIL ') + m); if (!c) fails.push(m); };
const dir = mkdtempSync(path.join(tmpdir(), 'office-local-'));
const p = spawn(process.env.OFFICE_TEST, ['-test.run', 'TestServeKindsForProof', '-test.v'], { env: { ...process.env, HALYARD_OFFICE_SERVE: dir, HALYARD_OFFICE_KINDS: '1' }, cwd: process.env.OFFICE_CWD || dir });
let buf = '';
const urls = {};
await new Promise((r, j) => { p.stdout.on('data', d => { buf += d; for (const m of buf.matchAll(/^URL (\w+) (\S+) (\S+)$/mg)) urls[m[1]] = { id: m[2], url: m[3] }; if (urls.doc && urls.sheet && urls.deck) r(); }); p.on('exit', () => j(new Error('server ended: ' + buf))); setTimeout(() => j(new Error('no urls: ' + buf)), 30000); });
const base = u => new URL(u).origin;
const b = await chromium.launch({ executablePath: process.env.CHROME || undefined, args: ['--no-sandbox'] });
const shot = async (pg, n) => { if (process.env.SHOTS) await pg.screenshot({ path: path.join(process.env.SHOTS, n + '.png') }); };
const info = async (k) => (await (await fetch(base(urls[k].url) + '/local/' + urls[k].id + '/info', { headers: { 'Sec-Fetch-Site': 'same-origin' } })).json());
async function open(kind) {
  const pg = await b.newPage({ viewport: { width: 1300, height: 800 } });
  const errs = []; pg.on('pageerror', e => errs.push('pageerror ' + e.message)); pg.on('console', m => { if (m.type() === 'error') errs.push('console ' + m.text()); });
  // a download link answered with no content is a navigation that goes nowhere on purpose, which a browser reports as an aborted request
  pg.on('requestfailed', r => { if (!/\/export\//.test(r.url())) errs.push('requestfailed ' + r.url()); });
  pg.on('response', r => { if (r.status() >= 400) errs.push(r.status() + ' ' + r.url()); });
  await pg.goto(urls[kind].url);
  return { pg, errs };
}
const fileOf = n => path.join(dir, n);
const post = async (k, p, body) => (await (await fetch(base(urls[k].url) + p, { method: 'POST', headers: { 'Sec-Fetch-Site': 'same-origin', 'Content-Type': 'application/json' }, body: JSON.stringify(body || {}) })).json());
const menu = async (pg, top, item, sub) => {
  await pg.keyboard.press('Escape'); await pg.getByText(top, { exact: true }).first().click({ timeout: 10000 }); await pg.waitForTimeout(300);
  await pg.locator('.hc-mi-label:visible', { hasText: new RegExp('^' + item) }).first().hover({ timeout: 8000 }).catch(async e => { console.log('menu stuck', JSON.stringify(await pg.locator('.hc-mi-label:visible').allInnerTexts())); await shot(pg, 'menu-stuck'); throw e; }); if (!sub) await pg.locator('.hc-mi-label:visible', { hasText: new RegExp('^' + item) }).first().click(); await pg.waitForTimeout(500);
  if (sub) { console.log('visible', JSON.stringify(await pg.locator('.hc-mi-label:visible').allInnerTexts())); await shot(pg, 'menu-' + item); }
  if (sub) await pg.locator('.hc-mi-label:visible', { hasText: new RegExp('^' + sub) }).first().click({ noWaitAfter: true, timeout: 10000 });
  await pg.waitForTimeout(1500);
};
try {
  // ---- Sheets: the Extensions menu, the editor, one permission prompt, a run that changes the sheet, a custom function, the menu a script adds on open
  const s = await open('sheet');
  await s.pg.waitForSelector('.sheet-scroll', { timeout: 30000 });
  await s.pg.waitForFunction(() => /\b60\b/.test(document.body.innerText), null, { timeout: 20000 });
  await s.pg.click('text=Extensions'); await s.pg.waitForTimeout(500); await shot(s.pg, 'a01-extensions-menu');
  const em = await s.pg.innerText('.hc-menupanel:visible');
  ok(/Script editor/.test(em) && /Executions/.test(em) && /Script permissions/.test(em) && /Add-ons/.test(em), 'sheet: the Extensions menu holds the script editor, executions, permissions and add-ons: ' + JSON.stringify(em.replace(/\n/g, '|')));
  await s.pg.locator('.hc-mi-label:visible', { hasText: /^Script editor/ }).first().click(); await s.pg.waitForSelector('.hs-ta', { timeout: 10000 });
  const code = `function onOpen() { UI.menu("Inventory").item("Say hello", "hello").add(); }
function hello() { Sheets.active().getActiveSheet().getRange("F1").setValue("Hello from Halyard"); }
function total() {
  var rows = Sheets.active().getActiveSheet().getRange("B2:B4").getValues(), n = 0;
  rows.forEach(function (r) { n += r[0]; });
  Sheets.active().getActiveSheet().getRange("E1").setValue(n);
  Sheets.active().getActiveSheet().getRange("A1:C1").setFontWeight("bold");
  return n;
}
/**
 * @customfunction
 */
function TRIPLE(x) { return x * 3; }`;
  await s.pg.fill('.hs-ta', code); await s.pg.waitForTimeout(300); await shot(s.pg, 'a02-editor');
  await s.pg.locator('.hs-bar button', { hasText: /^Save$/ }).click(); await s.pg.waitForTimeout(800);
  await s.pg.selectOption('select[aria-label="Function to run"]', 'total');
  await s.pg.locator('.hs-bar button', { hasText: /^Run$/ }).click();
  await s.pg.waitForSelector('.hs-modal', { timeout: 10000 }); await shot(s.pg, 'a03-permission-prompt');
  const pm = await s.pg.innerText('.hs-modal');
  ok(/Script permissions/.test(pm) && /Read the sheet or document/.test(pm) && !/Hearth tasks/.test(pm), 'sheet: one permission prompt, in plain words, with no Hearth records on it: ' + JSON.stringify(pm.replace(/\n/g, '|')));
  await s.pg.locator('.hs-modal button', { hasText: /^Allow$/ }).click();
  await s.pg.waitForFunction(() => /Done in/.test(document.body.innerText), null, { timeout: 20000 }); await shot(s.pg, 'a04-after-run');
  const open1 = async () => (await (await fetch(base(urls.sheet.url) + '/collab/' + urls.sheet.id + '/open', { headers: { 'Sec-Fetch-Site': 'same-origin' } })).json());
  const b1 = await open1();
  ok(/"E1"/.test(b1.body) && /60/.test(b1.body), 'sheet: the run wrote the total into the open sheet');
  ok((await info('sheet')).dirty === true, 'sheet: a script edit leaves the file unsaved, like any edit');
  await s.pg.waitForTimeout(1500);
  ok(/\b60\b/.test(await s.pg.innerText('.sheet-scroll')), 'sheet: the page shows the script edit live');
  await s.pg.locator('.hs-drawer button', { hasText: /^Executions$/ }).click(); await s.pg.waitForTimeout(600); await shot(s.pg, 'a05-executions');
  ok(/total/.test(await s.pg.innerText('.hs-drawer')), 'sheet: the run is in the executions');
  await s.pg.locator('.hs-drawer button', { hasText: /^Close$/ }).first().click();
  // a custom function in a cell
  await s.pg.click('.sheet-scroll tbody tr:nth-child(1) td:nth-child(8)', { timeout: 5000 }).catch(() => {});
  await s.pg.keyboard.type('=TRIPLE(B2)'); await s.pg.keyboard.press('Enter'); await s.pg.waitForTimeout(3000); await shot(s.pg, 'a06-custom-function');
  ok(/\b30\b/.test(await s.pg.innerText('.sheet-scroll')), 'sheet: =TRIPLE(B2) is answered by the sheet\'s own script (30)');
  // reload: onOpen adds a menu, whose item changes the sheet
  await s.pg.evaluate(id => { location.href = '/sheets/' + id; }, urls.sheet.id); await s.pg.waitForSelector('.sheet-scroll', { timeout: 30000 }); await s.pg.waitForTimeout(2500);
  await s.pg.click('text=Extensions'); await s.pg.waitForTimeout(400);
  await s.pg.locator('.hc-mi-label:visible', { hasText: /^Inventory/ }).first().hover({ timeout: 8000 }); await s.pg.waitForTimeout(400); await shot(s.pg, 'a07-script-menu');
  await s.pg.locator('.hc-mi-label:visible', { hasText: /^Say hello/ }).first().click(); await s.pg.waitForTimeout(2500);
  ok(/Hello from Halyard/.test((await open1()).body), 'sheet: the menu the script added on open runs its function');
  // the sidecar is in the app data folder and the xlsx holds nothing
  const side = existsSync(path.join(dir, 'scripts'));
  ok(side, 'sheet: the scripts are kept in a sidecar in the app data folder');
  await s.pg.keyboard.press('Control+s'); await s.pg.waitForTimeout(2500);
  ok((await info('sheet')).dirty === false, 'sheet: Ctrl+S saves the sheet with the script\'s edits');
  console.log('sheet errors', JSON.stringify(s.errs)); ok(s.errs.length === 0, 'sheet: no page errors, no failed requests');

  // ---- Documents
  const w = await open('doc');
  await w.pg.waitForSelector('.ProseMirror, [contenteditable=true]', { timeout: 30000 }); await w.pg.waitForTimeout(1500);
  await w.pg.click('text=Extensions'); await w.pg.waitForTimeout(500); await shot(w.pg, 'c01-doc-extensions');
  await w.pg.locator('.hc-mi-label:visible', { hasText: /^Script editor/ }).first().click(); await w.pg.waitForSelector('.hs-ta', { timeout: 10000 });
  await w.pg.fill('.hs-ta', 'function stamp() { Docs.active().append("Written by a script."); }'); await w.pg.locator('.hs-bar button', { hasText: /^Save$/ }).click(); await w.pg.waitForTimeout(600);
  await w.pg.locator('.hs-bar button', { hasText: /^Run$/ }).click(); await w.pg.waitForSelector('.hs-modal', { timeout: 10000 });
  await w.pg.locator('.hs-modal button', { hasText: /^Allow$/ }).click();
  await w.pg.waitForFunction(() => /Done in/.test(document.body.innerText), null, { timeout: 20000 }); await w.pg.waitForTimeout(2500); await shot(w.pg, 'c02-doc-ran');
  const db = await (await fetch(base(urls.doc.url) + '/collab/' + urls.doc.id + '/open', { headers: { 'Sec-Fetch-Site': 'same-origin' } })).json();
  ok(/Written by a script\./.test(db.body), 'doc: the script appended to the open document');
  ok(/Written by a script\./.test(await w.pg.innerText('.ProseMirror')), 'doc: the editor shows the appended paragraph');
  console.log('doc errors', JSON.stringify(w.errs)); ok(w.errs.length === 0, 'doc: no page errors');
} catch (e) { console.log('ERR', e.message); fails.push(e.message); }
await b.close(); p.kill('SIGINT');
console.log(fails.length ? 'FAILED ' + fails.length : 'ALL OK');
process.exit(fails.length ? 1 : 0);
