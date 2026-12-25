// The right-click menu on a mail row: opens, reply opens the composer, mark read changes the row, Escape closes it, and press and hold
// opens it on a phone. Usage: node ctxmenu.mjs DAEMON   (a demo build: go build -tags demo ./cmd/halyardd)
const { chromium } = await import(process.env.PLAYWRIGHT || '/home/ryan/.local/share/mise/installs/playwright/latest/node_modules/playwright/index.mjs');
import { spawn } from 'node:child_process';
import { mkdtempSync } from 'node:fs';
import { tmpdir } from 'node:os';
import path from 'node:path';

const dir = mkdtempSync(path.join(tmpdir(), 'ui-ctx-'));
const p = spawn(process.argv[2], ['--data', dir, '--demo', '3'], { env: { ...process.env, HALYARD_NO_KEYRING: '1', HALYARD_NO_BROWSER: '1', HALYARD_MCP_ADDR: '127.0.0.1:0' } });
let buf = '';
const url = await new Promise(r => p.stdout.on('data', d => { buf += d; const m = buf.match(/open (http:\/\/\S+)/); if (m) r(m[1]); }));
const b = await chromium.launch({ executablePath: process.env.CHROME });
const errors = [];
const must = (c, m) => { if (!c) errors.push('FAILED: ' + m); };

const pg = await b.newPage({ viewport: { width: 1300, height: 800 } });
pg.on('pageerror', e => errors.push('pageerror ' + e.message));
await pg.goto(url); await pg.waitForSelector('#list .row[data-i]');
const row = () => pg.locator('#list .row[data-i]').nth(1);
await row().click({ button: 'right', position: { x: 300, y: 12 } });
await pg.waitForSelector('[data-en-ctx]');
for (const l of ['Reply', 'Reply all', 'Forward', 'Move or label', 'Star', 'Archive', 'Delete']) must(await pg.locator('[data-en-ctx] [role^=menuitem]', { hasText: l }).count() > 0, 'menu has ' + l);
await pg.keyboard.press('Escape');
must(await pg.locator('[data-en-ctx]').count() === 0, 'Escape closes the menu');
const before = await row().getAttribute('class');
await row().click({ button: 'right', position: { x: 300, y: 12 } });
await pg.locator('[data-en-ctx] [role=menuitem]', { hasText: /Mark as (read|unread)/ }).click();
await pg.waitForTimeout(900);
must((await row().getAttribute('class')) !== before, 'mark read or unread changes the row');
await row().click({ button: 'right', position: { x: 300, y: 12 } });
await pg.locator('[data-en-ctx] [role=menuitem]', { hasText: /^Reply$/ }).click();
await pg.waitForSelector('.composer, [data-composer], .compose, [contenteditable]', { timeout: 5000 }).catch(() => errors.push('FAILED: Reply from the list opens the composer'));
await pg.close();

const ph = await b.newPage({ viewport: { width: 390, height: 844 }, hasTouch: true });
ph.on('pageerror', e => errors.push('pageerror ' + e.message));
await ph.goto(url); await ph.waitForSelector('#list .row[data-i]');
await ph.locator('#list .row[data-i]').nth(1).evaluate(el => { const r = el.getBoundingClientRect(); el.dispatchEvent(new PointerEvent('pointerdown', { pointerType: 'touch', bubbles: true, clientX: r.x + 60, clientY: r.y + 10 })); });
await ph.waitForSelector('[data-en-ctx].en-ctx--sheet', { timeout: 3000 }).catch(() => errors.push('FAILED: press and hold opens the sheet'));
await b.close(); p.kill();
for (const e of errors) console.log(e);
console.log(errors.length ? 'CTXMENU FAILED' : 'ctxmenu ok');
process.exit(errors.length ? 1 : 0);
