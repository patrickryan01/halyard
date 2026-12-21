// Documents, Sheets and Slides on files on this computer with no network: the office dev server (internal/office TestServeKindsForProof) serves one file of
// each kind and this drives the three editors in a browser. Usage: OFFICE_TEST=office.test PLAYWRIGHT=... SHOTS=dir node office_local.mjs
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
  // ---- Sheets
  const s = await open('sheet');
  await s.pg.waitForSelector('.sheet-scroll', { timeout: 30000 });
  await s.pg.waitForFunction(() => /\b60\b/.test(document.body.innerText), null, { timeout: 20000 });
  const txt = await s.pg.innerText('body');
  ok(/Bolts/.test(txt) && /\b60\b/.test(txt) && /\b65\b/.test(txt), 'sheet: the file opens and the Go engine in the page works out SUM (60) and SUMPRODUCT (65) with no server help');
  ok(await s.pg.evaluate(() => typeof window.hearthSheetsOpen === 'function'), 'sheet: the engine is the WebAssembly one');
  await s.pg.click('text=File'); await s.pg.waitForTimeout(500); await shot(s.pg, 'sheet-file-menu');
  const sm = await s.pg.innerText('.hc-menupanel:visible');
  ok(/Save as/.test(sm) && /Open a file/.test(sm) && /Export as/.test(sm) && !/archive|All sheets/i.test(sm), 'sheet: the File menu is for a file on this computer: ' + JSON.stringify(sm.replace(/\n/g, '|')));
  await s.pg.keyboard.press('Escape');
  await s.pg.click('.sheet-scroll td, .sheet-scroll [data-a=D1], .sheet-scroll tbody tr:nth-child(1) td:nth-child(5)', { timeout: 5000 }).catch(() => {});
  await s.pg.keyboard.type('Edited'); await s.pg.keyboard.press('Enter'); await s.pg.waitForTimeout(1500);
  ok((await info('sheet')).dirty === true, 'sheet: a typed edit reaches the file in this window and marks it unsaved');
  await shot(s.pg, 'sheet-edited');
  await s.pg.keyboard.press('Control+s'); await s.pg.waitForTimeout(2000);
  ok((await info('sheet')).dirty === false, 'sheet: Ctrl+S saves to its own file');
  const re = await post('sheet', '/local/open', { kind: 'sheet' });
  const body = await (await fetch(base(urls.sheet.url) + '/collab/' + re.info.id + '/open', { headers: { 'Sec-Fetch-Site': 'same-origin' } })).json();
  ok(/Edited/.test(body.body) && /Bolts/.test(body.body), 'sheet: the saved .xlsx read back from disk holds the edit and the old cells');
  await menu(s.pg, 'File', 'Export as', 'PDF');
  ok(existsSync(fileOf('out-plan.pdf')) && readFileSync(fileOf('out-plan.pdf')).subarray(0, 4).toString() === '%PDF', 'sheet: Export as PDF writes a real PDF where the save window said');
  await s.pg.evaluate(id => fetch('/sheets/' + id + '/export/csv', { credentials: 'same-origin' }), urls.sheet.id); await s.pg.waitForTimeout(800);
  ok(existsSync(fileOf('out-plan.csv')) && /Edited/.test(readFileSync(fileOf('out-plan.csv'), 'utf8')), 'sheet: Export as CSV has the edit');
  console.log('sheet errors', JSON.stringify(s.errs));
  ok(s.errs.length === 0, 'sheet: no page errors, no failed requests');

  // ---- Slides
  const d = await open('deck');
  await d.pg.waitForSelector('[data-deck] canvas, [data-deck] svg, [data-deck] .deck-stage, [data-deck]', { timeout: 30000 });
  await d.pg.waitForTimeout(2500);
  await shot(d.pg, 'deck-open');
  await d.pg.click('text=File'); await d.pg.waitForTimeout(500); await shot(d.pg, 'deck-file-menu');
  const dm = await d.pg.innerText('.hc-menupanel:visible');
  ok(/Save as/.test(dm) && /Open a file/.test(dm) && /Export as/.test(dm) && !/trash|All presentations|Publish/i.test(dm), 'deck: the File menu is for a file on this computer: ' + JSON.stringify(dm.replace(/\n/g, '|')));
  await d.pg.keyboard.press('Escape');
  const before = await info('deck');
  await d.pg.mouse.click(740, 385); await d.pg.waitForTimeout(400); await d.pg.mouse.dblclick(740, 385); await d.pg.waitForTimeout(500); console.log('active', await d.pg.evaluate(() => { const a = document.activeElement; return a.tagName + ' ' + a.className + ' ce=' + a.isContentEditable; }));
  await d.pg.keyboard.press('Control+a'); await d.pg.keyboard.type('Quarterly review'); await d.pg.mouse.click(100, 500); await d.pg.waitForTimeout(1500);
  await shot(d.pg, 'deck-edited');
  ok((await info('deck')).dirty === true, 'deck: an edit reaches the file in this window and marks it unsaved');
  await d.pg.keyboard.press('Control+s'); await d.pg.waitForTimeout(2000);
  ok((await info('deck')).dirty === false, 'deck: Ctrl+S saves to its own file');
  const rd = await post('deck', '/local/open', { kind: 'deck' });
  const db = await (await fetch(base(urls.deck.url) + '/collab/' + rd.info.id + '/open', { headers: { 'Sec-Fetch-Site': 'same-origin' } })).json();
  ok(/Quarterly review/.test(db.body), 'deck: the saved .pptx read back from disk holds the edit');
  await menu(d.pg, 'File', 'Export as', 'PDF file');
  ok(existsSync(fileOf('out-deck.pdf')) && readFileSync(fileOf('out-deck.pdf')).subarray(0, 4).toString() === '%PDF', 'deck: Export as PDF writes a real PDF');
  await d.pg.evaluate(id => fetch('/slides/' + id + '/export/odp', { credentials: 'same-origin' }), urls.deck.id); await d.pg.waitForTimeout(800);
  ok(existsSync(fileOf('out-deck.odp')) && readFileSync(fileOf('out-deck.odp')).subarray(0, 2).toString() === 'PK', 'deck: Export as .odp writes an OpenDocument file');
  console.log('deck errors', JSON.stringify(d.errs));
  ok(d.errs.length === 0, 'deck: no page errors, no failed requests');

  // ---- Documents still fine
  const w = await open('doc');
  await w.pg.waitForSelector('.ProseMirror, [contenteditable=true]', { timeout: 30000 });
  await w.pg.waitForTimeout(1500);
  await shot(w.pg, 'doc-open');
  ok(/Quarterly notes/.test(await w.pg.innerText('body')), 'doc: Documents still opens its file');
  console.log('doc errors', JSON.stringify(w.errs)); ok(w.errs.length === 0, 'doc: no page errors');
} catch (e) { console.log('ERR', e.message); fails.push(e.message); }
await b.close(); p.kill('SIGINT');
console.log(fails.length ? 'FAILED ' + fails.length : 'ALL OK');
process.exit(fails.length ? 1 : 0);
