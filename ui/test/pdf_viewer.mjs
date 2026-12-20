// A PDF attachment opens inside the window and renders its page, with nothing fetched from the internet.
// Usage: CHROME=... node pdf_viewer.mjs DEMO_DAEMON   (SHOTS=dir keeps a screenshot)
const { chromium } = await import(process.env.PLAYWRIGHT || '/home/ryan/.local/share/mise/installs/playwright/latest/node_modules/playwright/index.mjs');
import { spawn } from 'node:child_process';
import { mkdtempSync } from 'node:fs';
import { tmpdir } from 'node:os';
import path from 'node:path';

const dir = mkdtempSync(path.join(tmpdir(), 'ui-pdf-'));
const p = spawn(process.argv[2], ['--data', dir, '--demo', '1'], { env: { ...process.env, HALYARD_NO_KEYRING: '1', HALYARD_MCP_ADDR: '127.0.0.1:0' } });
let buf = '';
const url = await new Promise(r => p.stdout.on('data', d => { buf += d; const m = buf.match(/open (http:\/\/\S+)/); if (m) r(m[1]); }));
const b = await chromium.launch({ executablePath: process.env.CHROME });
const pg = await b.newPage({ viewport: { width: 1300, height: 800 } });
const errors = [];
const origin = new URL(url).origin;
pg.on('pageerror', e => errors.push('pageerror ' + e.message));
pg.on('request', r => { const u = r.url(); if (!u.startsWith(origin) && !u.startsWith('blob:') && !u.startsWith('data:')) errors.push('outside request ' + u); });
const must = (c, m) => { if (!c) errors.push('FAILED: ' + m); };
await pg.goto(url); await pg.waitForSelector('.row');
await pg.click('.row >> text=Weekly safety walk notes'); await pg.waitForSelector('.convo');
await pg.waitForSelector('a.att[data-pdf]');
// a link that has keyboard focus shows the same accent ring as a button
const ring = await pg.evaluate(() => { const a = document.querySelector('a.att[data-pdf]'); a.focus({ focusVisible: true }); const c = getComputedStyle(a); return c.outlineStyle !== 'none' && c.outlineWidth === '2px'; });
must(ring, 'a focused attachment link shows the accent ring');
await pg.click('a.att[data-pdf] >> nth=0');
await pg.waitForSelector('.pdfdialog');
await pg.locator('.pdfdialog >> text=Annotate').first().waitFor({ timeout: 60000 });
// the page is drawn inside the viewer's own frame, as an image
const drawn = () => pg.evaluate(() => { const find = r => { for (const e of r.querySelectorAll('*')) { if (e.tagName === 'IFRAME' && e.contentDocument && find(e.contentDocument)) return true; if (e.shadowRoot && find(e.shadowRoot)) return true; if ((e.tagName === 'IMG' || e.tagName === 'CANVAS') && (e.naturalWidth || e.width) > 200) return true; } return false; }; return find(document.querySelector('.pdfdialog')); });
for (let i = 0; i < 120 && !(await drawn()); i++) await pg.waitForTimeout(500);
must(await drawn(), 'the PDF page is drawn');
await pg.waitForTimeout(1000);
must(await pg.locator('.pdfdialog').count() === 1, 'the viewer is open');
if (process.env.SHOTS) await pg.screenshot({ path: path.join(process.env.SHOTS, 'pdf-viewer.png') });
await pg.click('.pdfdialog [data-close]');
must(await pg.locator('.pdfdialog').count() === 0, 'Close shuts the viewer');
await b.close(); p.kill();
if (errors.length) { console.error(errors.join('\n')); process.exit(1); }
console.log('pdf viewer ok');
