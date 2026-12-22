// The window starts the same way however fast the page's own scripts arrive. i18n.js, which defines t(), is the last script on the page, and main() in app.js
// used to ask halyardd for its state and draw the first screen without waiting for it; a quick answer (a quiet machine, a window opened with no network) drew the
// screen before t() existed and showed "Could not start, t is not defined" in Mail. Here i18n.js is held back for two seconds.
// Usage: PLAYWRIGHT=... CHROME=... node script_order.mjs HALYARDD
import { spawn } from 'node:child_process';
import { mkdtempSync } from 'node:fs';
import { tmpdir } from 'node:os';
import path from 'node:path';
const { chromium } = await import(process.env.PLAYWRIGHT);
const dir = mkdtempSync(path.join(tmpdir(), 'script-order-'));
const p = spawn(process.argv[2], ['--data', dir], { env: { ...process.env, HALYARD_NO_KEYRING: '1', HALYARD_NO_BROWSER: '1', HALYARD_MCP_ADDR: '127.0.0.1:0' } });
let buf = '';
const url = await new Promise(r => p.stdout.on('data', d => { buf += d; const m = buf.match(/open (http:\/\/\S+)/); if (m) r(m[1]); }));
const b = await chromium.launch({ executablePath: process.env.CHROME });
const pg = await b.newPage({ viewport: { width: 1200, height: 800 } });
const errors = [];
pg.on('pageerror', e => errors.push('pageerror ' + e.message));
await pg.route('**/i18n.js', async route => { await new Promise(r => setTimeout(r, 2000)); await route.continue(); });
await pg.goto(url, { waitUntil: 'load' });
await new Promise(r => setTimeout(r, 1500));
const text = await pg.evaluate(() => document.querySelector('#app') ? document.querySelector('#app').innerText : '');
const ok = !/Could not start/.test(text) && !errors.some(e => /t is not defined/.test(e)) && /Welcome|Mail|Inbox|Add your email/i.test(text);
console.log((ok ? 'PASS' : 'FAIL') + ' the first screen draws after the slow script arrives: ' + JSON.stringify(text.slice(0, 80)) + ' ' + JSON.stringify(errors));
await b.close(); p.kill();
console.log(ok ? 'script order ok' : 'SCRIPT ORDER FAILED');
process.exit(ok ? 0 : 1);
