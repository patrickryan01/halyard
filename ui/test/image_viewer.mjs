// A picture attachment opens inside the window, full size, with Save as file and Close, and nothing is fetched from outside.
// Usage: CHROME=... node image_viewer.mjs DEMO_DAEMON   (SHOTS=dir keeps a screenshot)
const { chromium } = await import(process.env.PLAYWRIGHT || '/home/ryan/.local/share/mise/installs/playwright/latest/node_modules/playwright/index.mjs');
import { spawn } from 'node:child_process';
import { mkdtempSync } from 'node:fs';
import { tmpdir } from 'node:os';
import path from 'node:path';

const dir = mkdtempSync(path.join(tmpdir(), 'ui-img-'));
const p = spawn(process.argv[2], ['--data', dir, '--demo', '3'], { env: { ...process.env, HALYARD_NO_KEYRING: '1', HALYARD_MCP_ADDR: '127.0.0.1:0' } });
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
await pg.click('.row >> text=Dock schedule for next week'); await pg.waitForSelector('a.att[data-img]');
await pg.click('a.att[data-img]');
await pg.waitForSelector('.pdfdialog img');
await pg.waitForFunction(() => { const i = document.querySelector('.pdfdialog img'); return i && i.complete && i.naturalWidth === 640; }, null, { timeout: 15000 }).catch(() => errors.push('FAILED: the picture did not load at full size'));
must(await pg.locator('.pdfdialog >> text=Save as file').count() === 1, 'the viewer offers Save as file');
if (process.env.SHOTS) await pg.screenshot({ path: path.join(process.env.SHOTS, 'image-viewer.png') });
await pg.click('.pdfdialog [data-close]');
must(await pg.locator('.pdfdialog').count() === 0, 'Close shuts the viewer');
await b.close(); p.kill();
if (errors.length) { console.error(errors.join('\n')); process.exit(1); }
console.log('image viewer ok');
