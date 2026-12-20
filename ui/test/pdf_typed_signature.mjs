// A typed signature: type a name, save it, place it on the page, save the PDF, and the saved file holds the signature.
// Usage: CHROME=... node pdf_typed_signature.mjs DEMO_DAEMON  (SHOTS=dir keeps a screen)
const { chromium } = await import(process.env.PLAYWRIGHT || '/home/ryan/.local/share/mise/installs/playwright/latest/node_modules/playwright/index.mjs');
import { spawn } from 'node:child_process';
import { mkdtempSync, readFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import path from 'node:path';

const dir = mkdtempSync(path.join(tmpdir(), 'ui-tsig-'));
const p = spawn(process.argv[2], ['--data', dir, '--demo', '1'], { env: { ...process.env, HALYARD_NO_KEYRING: '1', HALYARD_MCP_ADDR: '127.0.0.1:0' } });
let buf = '';
const url = await new Promise(r => p.stdout.on('data', d => { buf += d; const m = buf.match(/open (http:\/\/\S+)/); if (m) r(m[1]); }));
const b = await chromium.launch({ executablePath: process.env.CHROME });
const pg = await b.newPage({ viewport: { width: 1300, height: 800 }, acceptDownloads: true });
const errors = [];
pg.on('pageerror', e => errors.push('pageerror ' + e.message));
const must = (c, m) => { if (!c) errors.push('FAILED: ' + m); };
await pg.goto(url); await pg.waitForSelector('.row');
await pg.click('.row >> text=Weekly safety walk notes'); await pg.waitForSelector('a.att[data-pdf]');
await pg.click('a.att[data-pdf] >> nth=0');
await pg.locator('.pdfdialog >> text=Insert').first().click({ timeout: 60000 });
await pg.waitForTimeout(3000);
await pg.click('.pdfdialog .typesig');
await pg.fill('#sgname', 'Alex Rivera');
await pg.click('#sgsave');
await pg.waitForTimeout(500);
// the signature tool, the new entry, then the page
await pg.mouse.click(583, 159); await pg.waitForTimeout(800);
await pg.mouse.click(138, 348); await pg.waitForTimeout(700);
await pg.mouse.click(690, 368); await pg.waitForTimeout(1500);
if (process.env.SHOTS) await pg.screenshot({ path: path.join(process.env.SHOTS, 'pdf-typed-signature.png') });
const [dl] = await Promise.all([pg.waitForEvent('download', { timeout: 20000 }).catch(() => null), (async () => { await pg.mouse.click(79, 112); await pg.waitForTimeout(600); await pg.mouse.click(125, 308); })()]);
must(!!dl, 'the PDF was saved');
if (dl) { const f = path.join(dir, 'out.pdf'); await dl.saveAs(f); const t = readFileSync(f, 'latin1'); must(/\/Subtype\s*\/(Stamp|Ink)/.test(t), 'the saved PDF holds the signature'); must(/\/Subtype\s*\/Stamp/.test(t), 'a typed signature is a stamp'); }
await b.close(); p.kill();
if (errors.length) { console.error(errors.join('\n')); process.exit(1); }
console.log('typed signature ok');
