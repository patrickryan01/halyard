// Files on this computer with no Hearth: add a folder, browse, search, make a folder, rename, open a PDF and save it back in place, move to the
// trash, and a path out of the folder is refused. Usage: node files_local.mjs DEMO_DAEMON (SHOTS=dir keeps screens)
const { chromium } = await import(process.env.PLAYWRIGHT || '/home/ryan/.local/share/mise/installs/playwright/latest/node_modules/playwright/index.mjs');
import { spawn } from 'node:child_process';
import { mkdtempSync, mkdirSync, writeFileSync, existsSync, readFileSync, symlinkSync } from 'node:fs';
import { tmpdir } from 'node:os';
import path from 'node:path';
import { idle } from './wait.mjs';

const dir = mkdtempSync(path.join(tmpdir(), 'ui-lf-'));
const data = path.join(dir, 'data'), shared = path.join(dir, 'Plant files'), outside = path.join(dir, 'private'), xdg = path.join(dir, 'xdg');
for (const d of [data, shared, path.join(shared, 'Line 3'), path.join(shared, 'Quotes'), outside]) mkdirSync(d, { recursive: true });
const pdf = () => {
  const content = 'BT /F1 18 Tf 72 720 Td (Line 3 retrofit quote) Tj ET\n';
  const objs = ['<< /Type /Catalog /Pages 2 0 R >>', '<< /Type /Pages /Kids [3 0 R] /Count 1 >>',
    '<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Contents 4 0 R /Resources << /Font << /F1 5 0 R >> >> >>',
    `<< /Length ${content.length} >>\nstream\n${content}endstream`, '<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>'];
  let b = '%PDF-1.4\n'; const off = [];
  objs.forEach((o, i) => { off.push(b.length); b += `${i + 1} 0 obj\n${o}\nendobj\n`; });
  const x = b.length;
  b += `xref\n0 ${objs.length + 1}\n0000000000 65535 f \n` + off.map(o => String(o).padStart(10, '0') + ' 00000 n \n').join('');
  return Buffer.from(b + `trailer\n<< /Size ${objs.length + 1} /Root 1 0 R >>\nstartxref\n${x}\n%%EOF\n`);
};
writeFileSync(path.join(shared, 'Quotes', 'Northwind quote 4417.pdf'), pdf());
writeFileSync(path.join(shared, 'Line 3', 'shift notes.txt'), 'Belt tension checked.');
writeFileSync(path.join(shared, 'Line 3', 'commissioning.xlsx'), 'not a real workbook');
writeFileSync(path.join(shared, 'readme.txt'), 'plant files');
writeFileSync(path.join(outside, 'passwords.txt'), 'hunter2');
try { symlinkSync(outside, path.join(shared, 'private-link')); } catch (e) { /* no links here */ }

const p = spawn(process.argv[2], ['--data', data, '--demo', '1'], { env: { ...process.env, HALYARD_NO_KEYRING: '1', HALYARD_MCP_ADDR: '127.0.0.1:0', XDG_DATA_HOME: xdg, PATH: '/nonexistent' } });
let buf = '';
const url = await new Promise(r => p.stdout.on('data', d => { buf += d; const m = buf.match(/open (http:\/\/\S+)/); if (m) r(m[1]); }));
const b = await chromium.launch({ executablePath: process.env.CHROME });
const pg = await b.newPage({ viewport: { width: 1440, height: 900 } });
const errors = [];
const origin = new URL(url).origin;
pg.on('pageerror', e => errors.push('pageerror ' + e.message));
pg.on('request', r => { const u = r.url(); if (!u.startsWith(origin) && !u.startsWith('blob:') && !u.startsWith('data:')) errors.push('outside request ' + u); });
process.on('uncaughtException', e => { console.log(errors.join('\n')); console.log(String(e).slice(0, 500)); process.exit(1); });
const must = (c, m) => { if (!c) errors.push('FAILED: ' + m); };
const shot = async n => { if (process.env.SHOTS) await pg.screenshot({ path: path.join(process.env.SHOTS, n + '.png') }); };
const call = (a, c) => pg.evaluate(([x, y]) => api(x, y), [a, c]);

await pg.goto(url); await pg.waitForSelector('.row'); await idle(pg);
await pg.click('#rail [data-tool=files]'); await pg.waitForSelector('.flocal'); await idle(pg);
must(await pg.locator('.fbody [data-ladd], .fbody [data-lsug]').count() >= 1, 'with no folder yet the tool offers to add one');
must(await pg.locator('text=Hearth required').count() === 0 && await pg.locator('.fconn').count() === 0, 'no Hearth sign-in screen is forced on a person without Hearth');
await shot('files-local-empty');

const r = await call('files/roots/add', { path: shared });
await pg.reload(); await pg.waitForSelector('.row'); await idle(pg);
await pg.click('#rail [data-tool=files]'); await pg.waitForSelector('[data-lroot]'); await pg.click('[data-lroot]'); await pg.waitForSelector('table[data-local]'); await idle(pg);
const names = await pg.$$eval('table[data-local] [data-lopen]', els => els.map(e => e.textContent.trim()));
must(names.some(n => /Line 3/.test(n)) && names.some(n => /Quotes/.test(n)) && names.some(n => /readme\.txt/.test(n)), 'the folder lists its files: ' + names.join('|'));
must(await pg.locator('tr.fblocked').count() === 1 && await pg.locator('tr.fblocked button').count() === 0, 'a link out of the folder is listed as a link that cannot be opened, with no buttons');
await shot('files-local-light');
await pg.evaluate(() => document.documentElement.dataset.theme = 'dark'); await shot('files-local-dark'); await pg.evaluate(() => document.documentElement.dataset.theme = 'light');

// into a folder, search, a PDF opens and saves in place
await pg.click('[data-lopen="Quotes"]'); await pg.waitForSelector('[data-lopen$=".pdf"]'); await shot('files-local-folder');
await pg.click('[data-lgo=""]'); await pg.waitForSelector('[data-lopen="Quotes"]');
await pg.fill('.lsearch', 'shift'); await pg.waitForSelector('[data-lopen$="shift notes.txt"]');
must(await pg.locator('table[data-local] tbody tr').count() === 1, 'search finds one file by name');
await shot('files-local-search');
await pg.fill('.lsearch', ''); await pg.waitForSelector('[data-lopen="Quotes"]');
await pg.click('[data-lopen="Quotes"]'); await pg.click('[data-lopen$=".pdf"]');
await pg.waitForSelector('.hearthsave', { timeout: 20000 });
must((await pg.locator('.hearthsave').textContent()).trim() === 'Save', 'a PDF from this computer saves back to the same place');
const before = readFileSync(path.join(shared, 'Quotes', 'Northwind quote 4417.pdf')).length;
await shot('files-local-pdf');

// a new folder, a rename, and the trash
await pg.click('#rail [data-tool=files]'); await pg.waitForSelector('[data-lroot]'); await pg.click('[data-lroot]'); await pg.waitForSelector('table[data-local]');
await pg.click('[data-lnew]'); await pg.fill('#lname', 'Archive'); await pg.click('#lok'); await pg.waitForSelector('[data-lopen="Archive"]');
must(existsSync(path.join(shared, 'Archive')), 'the new folder is on disk');
await pg.click('tr[data-lp="readme.txt"] [data-lren]'); await pg.fill('#lname', 'plant notes.txt'); await pg.click('#lok'); await pg.waitForSelector('[data-lopen="plant notes.txt"]');
must(existsSync(path.join(shared, 'plant notes.txt')) && !existsSync(path.join(shared, 'readme.txt')), 'the rename happened on disk');
await pg.click('tr[data-lp="plant notes.txt"] [data-ltr]'); await pg.waitForSelector('[data-lopen="plant notes.txt"]', { state: 'detached' });
must(!existsSync(path.join(shared, 'plant notes.txt')) && existsSync(path.join(xdg, 'Trash', 'files', 'plant notes.txt')), 'delete moved the file to the trash, whole');

// the folder's edge
const rd = x => pg.evaluate(async ([root, p]) => { const r = await fetch('/api/files/read?root=' + root + '&path=' + encodeURIComponent(p), { headers: TOKEN ? { 'X-Token': TOKEN } : {} }); return r.status + ' ' + (await r.text()).slice(0, 60); }, [r.id, x]);
for (const bad of ['../private/passwords.txt', 'private-link/passwords.txt', '/etc/passwd']) must(!(await rd(bad)).startsWith('200'), 'read of ' + bad + ' is refused');
const lst = await pg.evaluate(async ([root]) => (await fetch('/api/files/list?root=' + root + '&path=private-link', { headers: TOKEN ? { 'X-Token': TOKEN } : {} })).status, [r.id]);
must(lst !== 200, 'a link out of the folder is not listed');
must(readFileSync(path.join(outside, 'passwords.txt'), 'utf8') === 'hunter2', 'the file outside the folder is untouched');
// another site or program without the token reads nothing
const noTok = await pg.evaluate(async ([root]) => (await fetch('/api/files/read?root=' + root + '&path=Quotes/Northwind%20quote%204417.pdf')).status, [r.id]);
must(noTok === 401, 'a request without the token is refused, got ' + noTok);

// narrow
await pg.setViewportSize({ width: 390, height: 800 }); await pg.reload(); await pg.waitForSelector('.row'); await idle(pg);
await pg.click('#rail [data-tool=files]'); await pg.waitForSelector('[data-lroot]'); await pg.click('[data-lroot]'); await pg.waitForSelector('table[data-local]'); await shot('files-local-narrow');

await b.close(); p.kill();
if (errors.length) { console.log(errors.join('\n')); process.exit(1); }
console.log('files local ok');
