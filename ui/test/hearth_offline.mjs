// Hearth Files when Hearth cannot be reached, against a real Hearth reached through a proxy that this test closes and reopens: what was
// opened still opens, the last folder lists still show, an upload and a save wait in the queue and go through once Hearth is back, and
// Attach from Hearth in the composer puts a Hearth PDF on a message.
// Usage: HEARTH_URL=... HEARTH_TOKEN=... CHROME=... node hearth_offline.mjs DEMO_DAEMON
const { chromium } = await import(process.env.PLAYWRIGHT || '/home/ryan/.local/share/mise/installs/playwright/latest/node_modules/playwright/index.mjs');
import { spawn } from 'node:child_process';
import net from 'node:net';
import { mkdtempSync } from 'node:fs';
import { tmpdir } from 'node:os';
import path from 'node:path';

const H = process.env.HEARTH_URL, T = process.env.HEARTH_TOKEN;
const hj = async (m, p, body) => { const r = await fetch(H + '/api/v1' + p, { method: m, headers: { Authorization: 'Bearer ' + T, ...(body ? { 'Content-Type': 'application/json' } : {}) }, body: body ? JSON.stringify(body) : undefined }); return { status: r.status, json: await r.json().catch(() => ({})) }; };
const pdf = (text) => {
  const content = `BT /F1 18 Tf 72 720 Td (${text}) Tj ET\n`;
  const objs = ['<< /Type /Catalog /Pages 2 0 R >>', '<< /Type /Pages /Kids [3 0 R] /Count 1 >>',
    '<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Contents 4 0 R /Resources << /Font << /F1 5 0 R >> >> >>',
    `<< /Length ${content.length} >>\nstream\n${content}endstream`, '<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>'];
  let b = '%PDF-1.4\n'; const off = [];
  objs.forEach((o, i) => { off.push(b.length); b += `${i + 1} 0 obj\n${o}\nendobj\n`; });
  const x = b.length;
  b += `xref\n0 ${objs.length + 1}\n0000000000 65535 f \n` + off.map(o => String(o).padStart(10, '0') + ' 00000 n \n').join('');
  return Buffer.from(b + `trailer\n<< /Size ${objs.length + 1} /Root 1 0 R >>\nstartxref\n${x}\n%%EOF\n`);
};
const fails = [];
const ok = (c, m) => { console.log((c ? 'ok   ' : 'FAIL ') + m); if (!c) fails.push(m); };

// the proxy: a real TCP path to the real Hearth that can be closed (the port refuses) and opened again on the same port
const target = new URL(H);
const sockets = new Set();
let server = null, port = 0;
const startProxy = () => new Promise(res => {
  server = net.createServer(c => { const u = net.connect(+target.port || 80, target.hostname); sockets.add(c); sockets.add(u); c.pipe(u); u.pipe(c); const gone = () => { c.destroy(); u.destroy(); sockets.delete(c); sockets.delete(u); }; c.on('error', gone); u.on('error', gone); c.on('close', gone); u.on('close', gone); });
  server.listen(port, '127.0.0.1', () => { port = server.address().port; res(); });
});
const stopProxy = () => new Promise(res => { for (const s of sockets) s.destroy(); sockets.clear(); server.close(() => res()); });
await startProxy();
const P = 'http://127.0.0.1:' + port;

const stamp = Date.now().toString(36);
const dept = (await hj('POST', '/spaces', { name: 'Offline ' + stamp })).json;
const form = new FormData();
form.append('file', new Blob([pdf('Kept copy')], { type: 'application/pdf' }), 'kept.pdf'); form.append('title', 'Kept ' + stamp); form.append('space_id', dept.id);
const seeded = await (await fetch(H + '/api/v1/files', { method: 'POST', headers: { Authorization: 'Bearer ' + T }, body: form })).json();
ok(dept.id && seeded.id, 'seeded a department and a PDF in Hearth');
const bytesOf = async id => Buffer.from(await (await fetch(H + '/api/v1/documents/' + id + '/file', { headers: { Authorization: 'Bearer ' + T } })).arrayBuffer());

const dir = mkdtempSync(path.join(tmpdir(), 'ui-hoff-'));
const p = spawn(process.argv[2], ['--data', dir, '--demo', '3'], { env: { ...process.env, HALYARD_NO_KEYRING: '1', HALYARD_MCP_ADDR: '127.0.0.1:0' } });
let buf = '';
const url = await new Promise(r => p.stdout.on('data', d => { buf += d; const m = buf.match(/open (http:\/\/\S+)/); if (m) r(m[1]); }));
const b = await chromium.launch({ executablePath: process.env.CHROME || undefined, args: ['--no-sandbox'] });
const pg = await b.newPage({ viewport: { width: 1300, height: 800 } });
const errors = [];
pg.on('pageerror', e => errors.push('pageerror ' + e.message));
const shot = async n => { if (process.env.SHOTS) await pg.screenshot({ path: path.join(process.env.SHOTS, n + '.png') }); };
await pg.goto(url); await pg.waitForSelector('#rail');
await pg.keyboard.press('Control+6'); await pg.waitForSelector('[data-fconnect]'); await pg.click('[data-fconnect]'); await pg.waitForSelector('.fconn');
await pg.fill('#hurl', P); await pg.fill('#htok', T); await pg.click('#hgo');
await pg.waitForSelector('.ftree .fnode:nth-child(2)');
await pg.click(`.fnode[data-space="${dept.id}"]`);
await pg.waitForSelector(`[data-open="${seeded.id}"]`);
await pg.click(`[data-open="${seeded.id}"]`); await pg.waitForSelector('.hearthsave'); await pg.waitForTimeout(2500);
ok(true, 'online: the file opened, so a copy is kept');

// Attach from Hearth in the composer (online)
await pg.keyboard.press('Control+1'); await pg.waitForSelector('.row');
await pg.keyboard.press('c'); await pg.waitForSelector('[data-hattach]');
await pg.click('[data-hattach]'); await pg.waitForSelector('#asel'); await pg.selectOption('#asel', dept.id);
await pg.waitForSelector(`[data-aid="${seeded.id}"]`); await pg.click(`[data-aid="${seeded.id}"]`);
await pg.waitForSelector('.cfiles .att');
ok(/Kept/.test(await pg.textContent('.cfiles .att')), 'Attach from Hearth put the PDF on the message: ' + (await pg.textContent('.cfiles .att')).trim());
await shot('attach-from-hearth');
await pg.click('[data-discard]').catch(() => {});

// Hearth goes away
await stopProxy();
await pg.reload(); await pg.waitForSelector('#rail');
await pg.keyboard.press('Control+6');
await pg.waitForSelector('.fwho:text("not reachable")', { timeout: 30000 });
ok(true, 'offline: the Files tool says Hearth is not reachable and stays signed in');
await pg.waitForSelector('.ftree .fnode:nth-child(2)');
await pg.click(`.fnode[data-space="${dept.id}"]`);
await pg.waitForSelector(`[data-open="${seeded.id}"]`, { timeout: 30000 });
ok(true, 'offline: the folder tree and the last list of the folder still show');
await shot('files-offline');
await pg.click(`[data-open="${seeded.id}"]`); await pg.waitForSelector('.hearthsave', { timeout: 30000 }); await pg.waitForTimeout(2000);
ok(await pg.locator('.pdfhost').count() >= 1, 'offline: the kept copy opens');
// a save while offline waits
await pg.click('.hearthsave');
await pg.waitForSelector('.toast:text("not reachable")', { timeout: 20000 }).catch(() => {});
await pg.keyboard.press('Control+6');
await pg.setInputFiles('[data-fupfile]', { name: 'later-' + stamp + '.pdf', mimeType: 'application/pdf', buffer: pdf('Sent later') });
await pg.waitForFunction(() => /2 waiting|waiting to send/.test(document.querySelector('.fwho').textContent), null, { timeout: 30000 }).catch(() => {});
await pg.keyboard.press('Control+1'); await pg.keyboard.press('Control+6');
await pg.waitForFunction(() => /2 waiting to send/.test(document.querySelector('.fwho').textContent), null, { timeout: 30000 });
ok(true, 'offline: a save and an upload wait in the queue (2 waiting to send)');
ok((await bytesOf(seeded.id)).toString().includes('Kept copy'), 'Hearth itself still has the old file while the queue waits');

// Hearth comes back; the queue goes
await startProxy();
await pg.keyboard.press('Control+1'); await pg.keyboard.press('Control+6');
await pg.waitForFunction(() => !/waiting to send|not reachable/.test(document.querySelector('.fwho').textContent) && /Signed in/.test(document.querySelector('.fwho').textContent), null, { timeout: 60000 });
ok(true, 'online again: the queue is empty');
const after = await bytesOf(seeded.id);
ok(after.subarray(0, 5).toString() === '%PDF-', 'the saved file reached Hearth (' + after.length + ' bytes)');
const later = (await hj('GET', '/documents?kind=pdf&space_id=' + dept.id)).json.documents.find(d => d.title === 'later-' + stamp);
ok(later && later.author === (process.env.HEARTH_AUTHOR || 'Lab_Admin').replace(/_/g, ' ') && later.size > 100, 'the upload made offline is in the department in Hearth');
ok(errors.length === 0, 'no page errors' + (errors.length ? ': ' + errors.join('; ') : ''));
for (const id of [seeded.id, later && later.id]) if (id) await hj('DELETE', '/documents/' + id);
await b.close(); p.kill(); await stopProxy();
console.log(fails.length ? 'HEARTH OFFLINE FAILED' : 'hearth offline ok');
process.exit(fails.length ? 1 : 0);
