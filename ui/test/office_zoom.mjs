// Ctrl+wheel and trackpad pinch zoom the document, not the browser page, in Documents, Sheets and Slides on files on this computer, and the PDF tab zooms the same way. Usage: OFFICE_TEST=office.test HALYARDD=halyardd PLAYWRIGHT=... SHOTS=dir node office_zoom.mjs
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
  await watch(pg);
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
// A trackpad pinch in Chromium is a wheel event with ctrlKey and small fractional deltas and no Control keydown; CDP sends exactly that (modifier bit 2).
const cdp = new Map();
const pinch = async (pg, x, y, dy, n) => { let c = cdp.get(pg); if (!c) { c = await pg.context().newCDPSession(pg); cdp.set(pg, c); } await pg.mouse.move(x, y); for (let i = 0; i < n; i++) { await c.send('Input.dispatchMouseEvent', { type: 'mouseWheel', x, y, deltaX: 0, deltaY: dy, modifiers: 2 }); await pg.waitForTimeout(120); } await pg.waitForTimeout(300); };
const watch = pg => pg.addInitScript(() => { window.__wp = []; window.addEventListener('wheel', e => window.__wp.push([e.ctrlKey, e.defaultPrevented]), { passive: true }); });
const seen = pg => pg.evaluate(() => (window.__wp || []).filter(w => w[0]));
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
    await pinch(pg, 650, 400, -6, 8);
    const w2 = await w();
    ok(w2 > w0 * 1.05, `doc: a trackpad pinch of small steps zooms in smoothly (${Math.round(w0)} to ${Math.round(w2)})`);
    await pinch(pg, 650, 400, 6, 12);
    ok(await w() < w2, 'doc: pinching back shrinks it');
    const ev = await seen(pg);
    ok(ev.length > 0 && ev.every(e => e[1]), `doc: every pinch step was cancelled by the page (${ev.length} events)`);
    ok(await vv(pg) === 1, 'doc: the browser page is not zoomed by the pinch');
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
  {
    // the PDF tab of Halyard's own window: a plain wheel scrolls, Ctrl+wheel and a pinch zoom the PDF
    const hdir = mkdtempSync(path.join(tmpdir(), 'hz-'));
    const hp = spawn(process.env.HALYARDD, ['--data', hdir, '--demo', '1'], { env: { ...process.env, HALYARD_NO_KEYRING: '1', HALYARD_MCP_ADDR: '127.0.0.1:0' } });
    let hb = ''; const hurl = await new Promise((r, j) => { hp.stdout.on('data', d => { hb += d; const m = hb.match(/open (http:\/\/\S+)/); if (m) r(m[1]); }); setTimeout(() => j(new Error('no halyardd url')), 30000); });
    const mk = await b.newPage(); await mk.setContent('<h1>Safety manual</h1>' + Array.from({ length: 60 }, (_, i) => '<p>Step ' + (i + 1) + '. The pump skid runs at a steady rate while the operator checks the gauge.</p>').join(''));
    const pdf = await mk.pdf({ format: 'Letter' }); await mk.close();
    const pg = await b.newPage({ viewport: { width: 1300, height: 800 } }); await watch(pg);
    await pg.goto(hurl); await pg.waitForSelector('.row'); await pg.click('[data-tool="pdf"]'); await pg.waitForTimeout(500);
    await pg.setInputFiles('[data-pdffile]', { name: 'zoom.pdf', mimeType: 'application/pdf', buffer: pdf }); await pg.waitForTimeout(6000);
    const pct = () => pg.evaluate(() => { const seen = []; const walk = (n) => { if (n.nodeType === 3) { const t = n.nodeValue.trim(); if (/^\d{2,3}%$/.test(t)) seen.push(parseInt(t)); } else { if (n.shadowRoot) walk(n.shadowRoot); if (n.value !== undefined && /^\d{2,3}%?$/.test(String(n.value).trim()) && n.tagName === 'INPUT') seen.push(parseInt(n.value)); for (const c of n.childNodes) walk(c); } }; walk(document.body); return seen[0] || 0; });
    const z0 = await pct(); ok(z0 > 0, 'pdf: the viewer shows its zoom (' + z0 + '%)');
    await pinch(pg, 700, 400, -100, 2); const z1 = await pct(); // a real Ctrl+wheel is a wheel event with ctrlKey, which is what the CDP wheel sends
    ok(z1 > z0 * 1.2, `pdf: two Ctrl+wheel notches up zoom the PDF (${z0}% to ${z1}%)`);
    await pinch(pg, 700, 400, -6, 8); const z2 = await pct();
    ok(z2 > z1, `pdf: a trackpad pinch of small steps zooms in (${z1}% to ${z2}%)`);
    await pinch(pg, 700, 400, 6, 12); const z3 = await pct();
    ok(z3 < z2, `pdf: pinching back shrinks it (${z2}% to ${z3}%)`);
    const pev = await seen(pg); ok(pev.length > 0 && pev.every(e => e[1]), `pdf: every Ctrl wheel step was cancelled by the page (${pev.length} events)`);
    ok(await vv(pg) === 1, 'pdf: the browser page is not zoomed');
    await shot(pg, 'zoom-pdf-pinch');
    await pg.close(); hp.kill();
  }
} catch (e) { ok(false, 'the run ended: ' + e.message); }
await b.close(); p.kill();
console.log(fails.length ? 'FAILED ' + fails.length : 'ALL OK');
process.exit(fails.length ? 1 : 0);
