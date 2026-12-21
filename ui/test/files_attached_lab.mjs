// Halyard's Files against a real Hearth that has the attached-files route: the lab has a task with a PDF attached to it (seeded by the proof script).
// Usage: HEARTH_URL=... HEARTH_TOKEN=... TASK_TITLE=... FILE_NAME=... CHROME=... node files_attached_lab.mjs DEMO_DAEMON (SHOTS=dir keeps screens)
const { chromium } = await import(process.env.PLAYWRIGHT || 'playwright');
import { spawn } from 'node:child_process';
import { mkdtempSync } from 'node:fs';
import { tmpdir } from 'node:os';
import path from 'node:path';
const H = process.env.HEARTH_URL, T = process.env.HEARTH_TOKEN, TITLE = process.env.TASK_TITLE, NAME = process.env.FILE_NAME;
const fails = [];
const ok = (c, m) => { console.log((c ? 'ok   ' : 'FAIL ') + m); if (!c) fails.push(m); };
const dir = mkdtempSync(path.join(tmpdir(), 'ui-files-lab-'));
const p = spawn(process.argv[2], ['--data', dir, '--demo', '3'], { env: { ...process.env, HALYARD_NO_KEYRING: '1', HALYARD_MCP_ADDR: '127.0.0.1:0' } });
let buf = '';
const url = await new Promise(r => p.stdout.on('data', d => { buf += d; const m = buf.match(/open (http:\/\/\S+)/); if (m) r(m[1]); }));
const b = await chromium.launch({ executablePath: process.env.CHROME || undefined, args: ['--no-sandbox'] });
const pg = await b.newPage({ viewport: { width: 1300, height: 800 } });
const errs = []; pg.on('pageerror', e => errs.push(e.message));
const shot = async n => { if (process.env.SHOTS) await pg.screenshot({ path: path.join(process.env.SHOTS, n + '.png') }); };
try {
  const raw = await (await fetch(H + '/api/v1/files/attached', { headers: { Authorization: 'Bearer ' + T } })).json();
  ok(raw.files.some(f => f.filename === NAME && f.parent.title === TITLE && f.author), 'the real Hearth lists the file with its author and its parent: ' + JSON.stringify(raw.files.filter(f => f.filename === NAME)).slice(0, 300));
  await pg.goto(url); await pg.waitForSelector('#rail');
  ok((await pg.evaluate(([u, t]) => api('hearth/connect', { url: u, token: t }), [H, T])).connected, 'connected to the lab Hearth');
  await pg.click('#rail [data-tool=files]');
  await pg.waitForSelector('.ftable tr[data-att]', { timeout: 20000 });
  const rows = await pg.$$eval('.ftable tbody tr', rs => rs.map(r => r.innerText.replace(/\s+/g, ' ').trim()));
  console.log(JSON.stringify(rows));
  ok(rows.some(r => r.includes(NAME) && r.includes('attached to ' + TITLE) && /Halyard Proof/.test(r)), 'Files shows the file with its author and what it is attached to');
  await shot('files-lab');
  await pg.click('.ftable a.att[data-pdf]'); await pg.waitForSelector('#pdfhost, .pdfdialog', { timeout: 20000 });
  await pg.waitForTimeout(2500); await shot('files-lab-pdf');
  ok(await pg.locator('.pdfdialog, .dialog').first().isVisible() && /lab-manual/.test(await pg.locator('body').innerText()), 'the attached PDF opens in the viewer with its tools, read through its task');
  ok(errs.length === 0, 'no page errors ' + JSON.stringify(errs));
} catch (e) { console.log('ERR', e.message); fails.push(e.message); await shot('files-lab-error'); }
await b.close(); p.kill();
console.log(fails.length ? 'FAILED ' + fails.length : 'ALL OK');
process.exit(fails.length ? 1 : 0);
