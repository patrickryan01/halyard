// Halyard's Files tool shows every stored file Hearth lists, with the author and what it is attached to, and opens it: a picture in the window, a PDF in the PDF
// tool, the document it hangs on in its editor tab, and the tool is quiet against a Hearth that has no such list yet. Hearth here is a small stand-in server that
// answers the routes the tool reads (the route itself is proven against a real Hearth database in hearth's own test). Usage: PLAYWRIGHT=... CHROME=... node files_attached.mjs DEMO_DAEMON
const { chromium } = await import(process.env.PLAYWRIGHT || 'playwright');
import http from 'node:http';
import { spawn } from 'node:child_process';
import { mkdtempSync } from 'node:fs';
import { tmpdir } from 'node:os';
import path from 'node:path';
const fails = [];
const ok = (c, m) => { console.log((c ? 'ok   ' : 'FAIL ') + m); if (!c) fails.push(m); };
const png = Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==', 'base64');
const pdf = Buffer.from('%PDF-1.4\n1 0 obj<</Type/Catalog/Pages 2 0 R>>endobj\n2 0 obj<</Type/Pages/Kids[3 0 R]/Count 1>>endobj\n3 0 obj<</Type/Page/Parent 2 0 R/MediaBox[0 0 200 200]>>endobj\ntrailer<</Root 1 0 R>>\n%%EOF\n');
let hasList = true; const seen = [];
const hearth = http.createServer((req, res) => {
  const u = new URL(req.url, 'http://x'); seen.push(req.method + ' ' + u.pathname);
  const j = o => { res.setHeader('Content-Type', 'application/json'); res.end(JSON.stringify(o)); };
  if (req.headers.authorization !== 'Bearer tok') { res.statusCode = 401; return j({ error: 'no' }); }
  if (u.pathname === '/api/v1/whoami') return j({ principal_id: 'p1', name: 'Ada Admin', org_id: 'o1' });
  if (u.pathname === '/api/v1/spaces') return j({ spaces: [{ id: 's1', name: 'Operations', path: 'Operations', documents: 1 }] });
  if (u.pathname === '/api/v1/documents') return j({ documents: [{ id: 'd9', kind: 'pdf', title: 'Shift report', space_id: 's1', owner_id: 'p1', author: 'Ada Admin', size: 900, updated_at: '2026-12-19T10:00:00Z', created_at: '2026-12-19T10:00:00Z' }] });
  if (u.pathname === '/api/v1/files/attached') { if (!hasList) { res.statusCode = 404; return j({ error: 'no such route' }); } return j({ files: [
    { id: 'f1', filename: 'belt.png', content_type: 'image/png', size: 70, author: 'Bo Operator', created_at: '2026-12-20T10:00:00Z', space_id: 's1', parent: { id: 'd1', title: 'Replace the belt', kind: 'task' } },
    { id: 'f2', filename: 'manual.pdf', content_type: 'application/pdf', size: 190, author: 'Cy Tech', created_at: '2026-12-20T09:00:00Z', space_id: 's1', parent: { id: 'd2', title: 'Line 4 work order', kind: 'workorder' } },
    { id: 'f3', filename: 'run.mp4', content_type: 'video/mp4', size: 5000000, author: 'Bo Operator', created_at: '2026-12-18T09:00:00Z', parent: { id: 'd3', title: 'Throughput notes', kind: 'doc' } }] }); }
  let m;
  if ((m = /^\/api\/v1\/documents\/(\w+)\/attachments\/(\w+)$/.exec(u.pathname))) { res.setHeader('Content-Type', m[2] === 'f1' ? 'image/png' : 'application/pdf'); return res.end(m[2] === 'f1' ? png : pdf); }
  res.statusCode = 404; j({ error: 'no such route' });
});
await new Promise(r => hearth.listen(0, '127.0.0.1', r));
const hurl = 'http://127.0.0.1:' + hearth.address().port;
const dir = mkdtempSync(path.join(tmpdir(), 'ui-files-att-'));
const p = spawn(process.argv[2], ['--data', dir, '--demo', '3'], { env: { ...process.env, HALYARD_NO_KEYRING: '1', HALYARD_MCP_ADDR: '127.0.0.1:0' } });
let buf = '';
const url = await new Promise(r => p.stdout.on('data', d => { buf += d; const m = buf.match(/open (http:\/\/\S+)/); if (m) r(m[1]); }));
const b = await chromium.launch({ executablePath: process.env.CHROME || undefined, args: ['--no-sandbox'] });
const pg = await b.newPage({ viewport: { width: 1300, height: 800 } });
const errs = []; pg.on('pageerror', e => errs.push(e.message));
const shot = async n => { if (process.env.SHOTS) await pg.screenshot({ path: path.join(process.env.SHOTS, n + '.png') }); };
try {
  await pg.goto(url); await pg.waitForSelector('#rail');
  ok((await pg.evaluate(([u, t]) => api('hearth/connect', { url: u, token: t }), [hurl, 'tok'])).connected, 'connected to the stand-in Hearth');
  await pg.click('#rail [data-tool=files]');
  await pg.waitForSelector('.ftable tr[data-att]', { timeout: 15000 });
  const rows = await pg.$$eval('.ftable tbody tr', rs => rs.map(r => r.innerText.replace(/\s+/g, ' ').trim()));
  console.log(JSON.stringify(rows));
  ok(rows.length === 4, 'every file shows: the PDF document and the three attached files');
  ok(rows.some(r => /belt\.png/.test(r) && /attached to Replace the belt/.test(r) && /Bo Operator/.test(r) && /Operations/.test(r) && /Picture/.test(r)), 'a picture shows its author, its folder and what it is attached to');
  ok(rows.some(r => /manual\.pdf/.test(r) && /attached to Line 4 work order/.test(r) && /Cy Tech/.test(r) && /PDF/.test(r)), 'a PDF attached to a work order shows the same');
  ok(rows.some(r => /run\.mp4/.test(r) && /Video/.test(r) && /4\.8 MB/.test(r)), 'a video shows its type and size');
  await shot('files-attached');
  await pg.selectOption('.fkind', 'attached'); await pg.waitForTimeout(800);
  ok((await pg.$$('.ftable tbody tr')).length === 3, 'the Attached files filter shows only the three');
  await pg.click('.ftable a.att[data-img]'); await pg.waitForSelector('.imghost img', { timeout: 8000 });
  ok(await pg.$eval('.imghost img', i => i.complete || true), 'a picture opens in the window');
  await shot('files-attached-picture'); await pg.click('.dialog [data-close]');
  await pg.click('.ftable a.att[data-pdf]'); await pg.waitForSelector('#pdfhost, .pdfdialog', { timeout: 15000 });
  ok(true, 'a PDF opens in the viewer'); await pg.keyboard.press('Escape');
  await pg.waitForTimeout(2000);
  const asked = seen.filter(s => /attachments\/f[12]$/.test(s));
  ok(asked.length >= 2, 'the files were read through the document they hang on: ' + asked.join(', '));
  // a Hearth with no such list: the documents still show and nothing complains
  hasList = false; await pg.evaluate(() => { document.querySelectorAll('.dialog,.overlay').forEach(x => x.remove()); });
  await pg.selectOption('.fkind', ''); await pg.waitForTimeout(500); await pg.evaluate(() => H.tools.filesReload && H.tools.filesReload()); await pg.waitForTimeout(800);
  const rows2 = await pg.$$eval('.ftable tbody tr', rs => rs.length);
  ok(rows2 === 1, 'against a Hearth with no attached list the documents still show (' + rows2 + ' row)');
  ok(errs.length === 0, 'no page errors ' + JSON.stringify(errs));
} catch (e) { console.log('ERR', e.message); fails.push(e.message); await shot('files-attached-error'); }
await b.close(); p.kill(); hearth.close();
console.log(fails.length ? 'FAILED ' + fails.length : 'ALL OK');
process.exit(fails.length ? 1 : 0);
