// Hearth Files in the window, against a real Hearth: connect with a token, browse a department and its folder, see the author on each
// file, open a PDF into the PDF tool, save it back to Hearth (the bytes in Hearth change), upload a PDF, move it to another folder, rename it,
// and archive it. Usage: HEARTH_URL=... HEARTH_TOKEN=... CHROME=... node hearth_files.mjs DEMO_DAEMON (SHOTS=dir keeps screens)
const { chromium } = await import(process.env.PLAYWRIGHT || '/home/ryan/.local/share/mise/installs/playwright/latest/node_modules/playwright/index.mjs');
import { spawn } from 'node:child_process';
import { mkdtempSync } from 'node:fs';
import { tmpdir } from 'node:os';
import path from 'node:path';

const H = process.env.HEARTH_URL, T = process.env.HEARTH_TOKEN;
const hj = async (m, p, body) => { const r = await fetch(H + '/api/v1' + p, { method: m, headers: { Authorization: 'Bearer ' + T, ...(body ? { 'Content-Type': 'application/json' } : {}) }, body: body ? JSON.stringify(body) : undefined }); return { status: r.status, json: await r.json().catch(() => ({})) }; };
// the author a file shows is the name of whoever the token belongs to, whatever the lab called its person
const AUTHOR = ((await hj('GET', '/whoami')).json || {}).name || 'Lab Admin';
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

// seed Hearth through its own API: two departments, one with a folder, a PDF in the folder
const stamp = Date.now().toString(36);
const dept = (await hj('POST', '/spaces', { name: 'Operations ' + stamp })).json;
const dept2 = (await hj('POST', '/spaces', { name: 'Quality ' + stamp })).json;
const folder = (await hj('POST', '/spaces', { name: 'Shift reports', parent_id: dept.id })).json;
ok(dept.id && folder.id, 'seeded departments and a folder in Hearth');
const form = new FormData();
form.append('file', new Blob([pdf('Original from Hearth')], { type: 'application/pdf' }), 'shift.pdf'); form.append('title', 'Shift report ' + stamp); form.append('space_id', folder.id);
const seeded = await (await fetch(H + '/api/v1/files', { method: 'POST', headers: { Authorization: 'Bearer ' + T }, body: form })).json();
ok(seeded.id, 'seeded a PDF in the folder');
const bytesOf = async id => Buffer.from(await (await fetch(H + '/api/v1/documents/' + id + '/file', { headers: { Authorization: 'Bearer ' + T } })).arrayBuffer());

const dir = mkdtempSync(path.join(tmpdir(), 'ui-hearth-'));
const p = spawn(process.argv[2], ['--data', dir, '--demo', '3'], { env: { ...process.env, HALYARD_NO_KEYRING: '1', HALYARD_MCP_ADDR: '127.0.0.1:0' } });
let buf = '';
const url = await new Promise(r => p.stdout.on('data', d => { buf += d; const m = buf.match(/open (http:\/\/\S+)/); if (m) r(m[1]); }));
const b = await chromium.launch({ executablePath: process.env.CHROME || undefined, args: ['--no-sandbox'] });
const pg = await b.newPage({ viewport: { width: 1300, height: 800 }, acceptDownloads: true });
const errors = [];
pg.on('pageerror', e => errors.push('pageerror ' + e.message));
const shot = async n => { if (process.env.SHOTS) await pg.screenshot({ path: path.join(process.env.SHOTS, n + '.png') }); };
await pg.goto(url); await pg.waitForSelector('#rail');
await pg.keyboard.press('Control+6');
await pg.waitForSelector('[data-fconnect]'); await pg.click('[data-fconnect]');
await pg.waitForSelector('.fconn');
ok(true, 'Ctrl+6 opens Files, and Connect Hearth asks for the address and token');
// a wrong token is refused with a plain message
await pg.fill('#hurl', H); await pg.fill('#htok', 'not-a-token'); await pg.click('#hgo');
await pg.waitForSelector('.ferr'); ok(/token/i.test(await pg.textContent('.ferr')), 'a wrong token is refused: ' + (await pg.textContent('.ferr')));
await pg.fill('#hurl', H); await pg.fill('#htok', T); await pg.click('#hgo');
await pg.waitForSelector('.ftree .fnode:nth-child(2)');
const nodes = await pg.$$eval('.ftree .fnode', ns => ns.map(n => n.textContent.trim()));
ok(nodes.some(n => n.startsWith('Operations ' + stamp)) && nodes.some(n => n.startsWith('Shift reports')) && nodes.some(n => n.startsWith('Quality ' + stamp)), 'the tree shows both departments and the folder: ' + nodes.join(' | '));
await pg.click(`.fnode[data-space="${folder.id}"]`);
await pg.waitForFunction(() => /Shift reports/.test(document.querySelector('.fpath').textContent) && document.querySelector('.ftable tbody tr'));
const row = await pg.$eval('.ftable tbody tr', r => r.innerText.replace(/\s+/g, ' '));
ok(row.includes('Shift report ' + stamp) && row.includes(AUTHOR) && row.includes('PDF'), 'the folder lists the file with its author: ' + row);
await shot('files-list');
// open into the PDF tool, save it back
await pg.click(`[data-open="${seeded.id}"]`);
await pg.waitForSelector('.pdfhost canvas, .pdfhost embedpdf-container, .pdfhost iframe, .pdfhost > *', { timeout: 30000 });
await pg.waitForSelector('.hearthsave');
ok(true, 'the PDF opened in the PDF tool with Save to Hearth');
await pg.waitForTimeout(3000);
await shot('files-open-pdf');
const before = await bytesOf(seeded.id);
await pg.click('.hearthsave');
await pg.waitForFunction(id => true, seeded.id);
let after = before;
for (let i = 0; i < 20 && after.equals(before); i++) { await pg.waitForTimeout(500); after = await bytesOf(seeded.id); }
ok(!after.equals(before) && after.subarray(0, 5).toString() === '%PDF-', 'Save to Hearth replaced the file in Hearth (' + before.length + ' to ' + after.length + ' bytes)');
// upload, move, rename, archive
await pg.keyboard.press('Control+6'); await pg.waitForSelector('.ftable');
await pg.click(`.fnode[data-space="${dept.id}"]`);
await pg.setInputFiles('[data-fupfile]', { name: 'upload-' + stamp + '.pdf', mimeType: 'application/pdf', buffer: pdf('Uploaded from Halyard') });
await pg.waitForSelector('.ftable tbody tr');
let up = null;
for (let i = 0; i < 30 && !(up && up.size > 100); i++) { await pg.waitForTimeout(500); up = (await hj('GET', '/documents?kind=pdf&space_id=' + dept.id)).json.documents.find(d => d.title === 'upload-' + stamp); }
await pg.waitForSelector(`[data-open="${up.id}"]`);
ok(up && up.author === AUTHOR && up.size > 100, 'an upload from the window is in the department with its author: ' + JSON.stringify(up && { a: up.author, s: up.size }));
await pg.click(`[data-move="${up.id}"]`); await pg.selectOption('#fsel', dept2.id); await pg.click('#fok');
await pg.waitForFunction(id => !document.querySelector('[data-id="' + id + '"]'), up.id, { timeout: 10000 });
ok((await hj('GET', '/documents?kind=pdf&space_id=' + dept2.id)).json.documents.some(d => d.id === up.id), 'Move filed it in the other department in Hearth');
await pg.click(`.fnode[data-space="${dept2.id}"]`); await pg.waitForSelector(`[data-rename="${up.id}"]`);
await pg.click(`[data-rename="${up.id}"]`); await pg.fill('#fnew', 'renamed-' + stamp); await pg.click('#fok');
await pg.waitForSelector(`[data-open="${up.id}"]:text("renamed-${stamp}")`);
ok((await hj('GET', '/documents/' + up.id)).json.title === 'renamed-' + stamp, 'Rename changed the title in Hearth');
await pg.click(`[data-archive="${up.id}"]`);
await pg.waitForFunction(id => !document.querySelector('[data-id="' + id + '"]'), up.id, { timeout: 10000 });
ok((await hj('GET', '/documents/' + up.id)).status === 404, 'Archive took it out of Hearth\'s list');
// Save a PDF attachment from a message to a department in Hearth
await pg.keyboard.press('Control+1'); await pg.waitForSelector('.row');
await pg.click('.row >> text=Weekly safety walk notes'); await pg.waitForSelector('[data-hsave]');
await pg.click('[data-hsave] >> nth=0'); await pg.waitForSelector('#hsel');
await pg.selectOption('#hsel', dept.id); await pg.click('#hok');
let saved = null;
for (let i = 0; i < 20 && !saved; i++) { await pg.waitForTimeout(500); saved = (await hj('GET', '/documents?kind=pdf&space_id=' + dept.id)).json.documents.find(d => /\.pdf$|safety|walk/i.test(d.title) || d.title); }
ok(saved && saved.author === AUTHOR, 'Save to Hearth on a PDF attachment filed it in the department: ' + (saved && saved.title));
if (saved) await hj('DELETE', '/documents/' + saved.id);
ok(errors.length === 0, 'no page errors' + (errors.length ? ': ' + errors.join('; ') : ''));
// clean up what the test made in Hearth
for (const id of [seeded.id]) await hj('DELETE', '/documents/' + id);
await b.close(); p.kill();
console.log(fails.length ? 'HEARTH FILES FAILED' : 'hearth files ok');
process.exit(fails.length ? 1 : 0);
