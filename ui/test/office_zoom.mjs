// Ctrl+wheel and pinch zoom the document, not the browser page, in Documents, Sheets and Slides on files on this computer. Usage: OFFICE_TEST=office.test PLAYWRIGHT=... SHOTS=dir node office_zoom.mjs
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

const wheel = async (pg, dy, n) => { await pg.keyboard.down('Control'); for (let i = 0; i < n; i++) { await pg.mouse.wheel(0, dy); await pg.waitForTimeout(120); } await pg.keyboard.up('Control'); await pg.waitForTimeout(400); };
const vv = pg => pg.evaluate(() => window.visualViewport.scale);
try {
  {
    const { pg, errs } = await open('doc');
    await pg.waitForSelector('.ProseMirror'); await pg.waitForTimeout(800);
    await pg.mouse.move(650, 400);
    const w = () => pg.evaluate(() => document.querySelector('.ProseMirror').getBoundingClientRect().width);
    const w0 = await w();
    await pg.mouse.wheel(0, -300); await pg.waitForTimeout(300);
    ok(Math.abs(await w() - w0) < 2, 'doc: a plain wheel scrolls and does not zoom');
    await wheel(pg, -100, 2);
    const w1 = await w();
    ok(w1 > w0 * 1.4, `doc: two Ctrl+wheel notches up widen the page (${Math.round(w0)} to ${Math.round(w1)})`);
    ok(await vv(pg) === 1, 'doc: the browser page is not zoomed');
    await shot(pg, 'zoom-doc-150');
    await wheel(pg, 100, 2);
    ok(Math.abs(await w() - w0) < 3, 'doc: two notches down come back to 100%');
    ok(errs.length === 0, 'doc: no page errors ' + errs.join(' | ').slice(0, 200));
    await pg.close();
  }
  {
    const { pg, errs } = await open('sheet');
    await pg.waitForSelector('[data-sheet], .sh-grid, table, canvas', { timeout: 10000 }); await pg.waitForTimeout(1000);
    await pg.mouse.move(600, 400);
    const sz = () => pg.evaluate(() => { const r = [...document.querySelectorAll('td, .sh-cell, [data-r]')].find(e => e.getBoundingClientRect().height > 8); return r ? r.getBoundingClientRect().height : 0; });
    const h0 = await sz();
    await wheel(pg, -100, 2);
    const h1 = await sz();
    ok(h0 > 0 && h1 > h0 * 1.3, `sheet: two Ctrl+wheel notches up make the rows taller (${Math.round(h0)} to ${Math.round(h1)})`);
    ok(await vv(pg) === 1, 'sheet: the browser page is not zoomed');
    await shot(pg, 'zoom-sheet-150');
    ok(errs.length === 0, 'sheet: no page errors ' + errs.join(' | ').slice(0, 200));
    await pg.close();
  }
  {
    const { pg, errs } = await open('deck');
    await pg.waitForTimeout(1500); await pg.mouse.move(650, 400);
    const sw = () => pg.evaluate(() => { const e = document.querySelector('.dk-stage-box .dk-slide') || document.querySelector('.dk-stage-box'); return e ? e.getBoundingClientRect().width : 0; });
    const s0 = await sw();
    await wheel(pg, -100, 2);
    const s1 = await sw();
    ok(s0 > 0 && s1 > s0 * 1.3, `deck: two Ctrl+wheel notches up make the slide wider (${Math.round(s0)} to ${Math.round(s1)})`);
    ok(await vv(pg) === 1, 'deck: the browser page is not zoomed');
    await shot(pg, 'zoom-deck-150');
    ok(errs.length === 0, 'deck: no page errors ' + errs.join(' | ').slice(0, 200));
    await pg.close();
  }
} catch (e) { ok(false, 'the run ended: ' + e.message); }
await b.close(); p.kill();
console.log(fails.length ? 'FAILED ' + fails.length : 'ALL OK');
process.exit(fails.length ? 1 : 0);
