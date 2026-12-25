// Halyard's Files tool has the right-click menu: open, rename, move, share, version history and open as PDF, and a long press on a touch screen opens the
// same menu as a sheet. Hearth here is a small stand-in server that answers the routes the menu reads and writes (the routes themselves are proven against a
// real Hearth database in hearth's own tests), so this proves what the window offers, sends and shows. Usage: PLAYWRIGHT=... CHROME=... node files_menu.mjs DEMO_DAEMON
const pw = await import(process.env.PLAYWRIGHT || 'playwright');
const chromium = pw.chromium || pw.default.chromium;
import http from 'node:http';
import { spawn } from 'node:child_process';
import { mkdtempSync } from 'node:fs';
import { tmpdir } from 'node:os';
import path from 'node:path';
const fails = [];
const ok = (c, m) => { console.log((c ? 'ok   ' : 'FAIL ') + m); if (!c) fails.push(m); };
const pdf = Buffer.from('%PDF-1.4\n1 0 obj<</Type/Catalog/Pages 2 0 R>>endobj\n2 0 obj<</Type/Pages/Kids[3 0 R]/Count 1>>endobj\n3 0 obj<</Type/Page/Parent 2 0 R/MediaBox[0 0 200 200]>>endobj\ntrailer<</Root 1 0 R>>\n%%EOF\n');
const seen = []; let canShare = true;
const guests = [{ id: 'p2', name: 'Bo Operator', level: 'view' }];
const hearth = http.createServer((req, res) => {
  const u = new URL(req.url, 'http://x'); let body = '';
  req.on('data', d => body += d);
  req.on('end', () => {
    seen.push(req.method + ' ' + u.pathname + (body ? ' ' + body : ''));
    const j = (o, c) => { res.statusCode = c || 200; res.setHeader('Content-Type', 'application/json'); res.end(JSON.stringify(o)); };
    if (req.headers.authorization !== 'Bearer tok') return j({ error: 'no' }, 401);
    if (u.pathname === '/api/v1/whoami') return j({ principal_id: 'p1', name: 'Ada Admin', org_id: 'o1' });
    if (u.pathname === '/api/v1/spaces') return j({ spaces: [{ id: 's1', name: 'Operations', path: 'Operations', documents: 2 }, { id: 's2', name: 'Sales', path: 'Sales', documents: 0 }] });
    if (u.pathname === '/api/v1/documents' && req.method === 'GET') return j({ documents: [
      { id: 'd1', kind: 'doc', title: 'Line 4 plan', space_id: 's1', owner_id: 'p1', author: 'Ada Admin', size: 900, updated_at: '2026-12-19T10:00:00Z', created_at: '2026-12-19T10:00:00Z' },
      { id: 'd2', kind: 'doc', title: 'Locked budget', space_id: 's1', owner_id: 'p3', author: 'Cy Tech', size: 400, updated_at: '2026-12-18T10:00:00Z', created_at: '2026-12-18T10:00:00Z' }] });
    if (u.pathname === '/api/v1/files/attached') return j({ files: [] });
    if (u.pathname === '/files/menu/d1') return j({ id: 'd1', title: 'Line 4 plan', kind: 'doc', pdf: '/documents/d1/export/pdf', rename: true, move: true, share: canShare, space: 's1', guests, people: [{ id: 'p2', name: 'Bo Operator' }, { id: 'p3', name: 'Cy Tech' }], spaces: [{ id: 's1', name: 'Operations' }, { id: 's2', name: 'Sales' }], history: '/documents/d1/history' });
    if (u.pathname === '/files/menu/d2') return j({ id: 'd2', title: 'Locked budget', kind: 'doc', pdf: '/documents/d2/export/pdf', rename: false, move: false, share: false, space: 's1', guests: [], people: [], spaces: [] });
    if (u.pathname === '/files/menu/d1/share') { const b = JSON.parse(body); guests.push({ id: b.person, name: 'Cy Tech', level: b.level }); return j({}); }
    if (u.pathname === '/files/menu/d1/unshare') return j({});
    if (u.pathname === '/api/v1/documents/d1' && req.method === 'PATCH') return j({});
    if (u.pathname === '/api/v1/documents/d1/move') return j({});
    if (u.pathname === '/documents/d1/export/pdf') { res.setHeader('Content-Type', 'application/pdf'); return res.end(pdf); }
    res.statusCode = 404; j({ error: 'no such route' }, 404);
  });
});
await new Promise(r => hearth.listen(0, '127.0.0.1', r));
const hurl = 'http://127.0.0.1:' + hearth.address().port;
const dir = mkdtempSync(path.join(tmpdir(), 'ui-files-menu-'));
const p = spawn(process.argv[2], ['--data', dir, '--demo', '3'], { env: { ...process.env, HALYARD_NO_KEYRING: '1', HALYARD_MCP_ADDR: '127.0.0.1:0' } });
let buf = '';
const url = await new Promise(r => p.stdout.on('data', d => { buf += d; const m = buf.match(/open (http:\/\/\S+)/); if (m) r(m[1]); }));
const b = await chromium.launch({ executablePath: process.env.CHROME || undefined, args: ['--no-sandbox'] });
const ctx = await b.newContext({ viewport: { width: 1300, height: 800 }, hasTouch: true });
const pg = await ctx.newPage();
const errs = []; pg.on('pageerror', e => errs.push(e.message));
const shot = async n => { if (process.env.SHOTS) await pg.screenshot({ path: path.join(process.env.SHOTS, n + '.png') }); };
const items = () => pg.$$eval('.ctxm [role=menuitem]', is => is.map(i => ({ act: i.dataset.act, off: i.disabled, text: i.innerText.replace(/\s+/g, ' ').trim() })));
try {
  await pg.goto(url); await pg.waitForSelector('#rail');
  ok((await pg.evaluate(([u, t]) => api('hearth/connect', { url: u, token: t }), [hurl, 'tok'])).connected, 'connected to the stand-in Hearth');
  await pg.click('#rail [data-tool=files]');
  await pg.waitForSelector('.ftable tr[data-id="d1"]', { timeout: 15000 });
  // right-click: the menu of what Hearth said this person may do
  await pg.click('.ftable tr[data-id="d1"] td:nth-child(2)', { button: 'right' });
  await pg.waitForSelector('.ctxm [data-act=share]:not([disabled])');
  let list = await items();
  ok(['open', 'rename', 'move', 'share', 'history', 'pdf'].every(a => list.some(i => i.act === a && !i.off)), 'a right-click offers open, rename, move, share, version history and open as PDF: ' + list.map(i => i.act + (i.off ? '(off)' : '')).join(' '));
  await shot('files-menu');
  await pg.keyboard.press('Escape');
  ok((await pg.$('.ctxm')) === null, 'Escape closes the menu');
  // a file this person may not change: the same menu, with what Hearth refused greyed out
  await pg.click('.ftable tr[data-id="d2"] td:nth-child(2)', { button: 'right' });
  await pg.waitForSelector('.ctxm [data-act=history]:not([disabled])');
  list = await items();
  ok(['rename', 'move', 'share'].every(a => list.find(i => i.act === a).off) && !list.find(i => i.act === 'open').off, 'rename, move and share are off for a file Hearth says is not theirs to change');
  await pg.keyboard.press('Escape');
  // rename
  await pg.click('.ftable tr[data-id="d1"] td:nth-child(2)', { button: 'right' });
  await pg.waitForSelector('.ctxm [data-act=rename]:not([disabled])'); await pg.click('.ctxm [data-act=rename]');
  await pg.fill('.ctxm .ctxin', 'Line 4 plan v2'); await pg.keyboard.press('Enter');
  await pg.waitForFunction(() => document.querySelector('.ftable tr[data-id="d1"]')?.innerText.includes('Line 4 plan v2'));
  ok(seen.some(s => s.startsWith('PATCH /api/v1/documents/d1') && s.includes('Line 4 plan v2')), 'rename went to Hearth and the row shows the new name');
  // move
  await pg.click('.ftable tr[data-id="d1"] td:nth-child(2)', { button: 'right' });
  await pg.waitForSelector('.ctxm [data-act=move]:not([disabled])'); await pg.click('.ctxm [data-act=move]');
  await pg.click('.ctxm [data-space-to="s2"]');
  await pg.waitForTimeout(500);
  ok(seen.some(s => s.startsWith('POST /api/v1/documents/d1/move') && s.includes('"s2"')), 'move sent the folder to Hearth');
  // share
  await pg.click('.ftable tr[data-id="d1"] td:nth-child(2)', { button: 'right' });
  await pg.waitForSelector('.ctxm [data-act=share]:not([disabled])'); await pg.click('.ctxm [data-act=share]');
  ok(/Bo Operator/.test(await pg.innerText('.ctxm')), 'share lists who it is shared with');
  await pg.selectOption('.ctxm .ctxsel', 'p3'); await pg.selectOption('.ctxm .ctxlv', 'edit');
  await shot('files-menu-share');
  await pg.click('.ctxm [data-do=share]'); await pg.waitForTimeout(500);
  ok(seen.some(s => s.startsWith('POST /files/menu/d1/share') && s.includes('"person":"p3"') && s.includes('"level":"edit"')), 'share sent the person and the level');
  ok(/Cy Tech/.test(await pg.innerText('.ctxm')), 'the new guest shows in the list');
  await pg.click('.ctxm [data-un="p2"]'); await pg.waitForTimeout(400);
  ok(seen.some(s => s.startsWith('POST /files/menu/d1/unshare') && s.includes('"p2"')), 'a guest can be taken off');
  await pg.keyboard.press('Escape');
  // open as PDF: Hearth draws it, the PDF tool opens it
  await pg.click('.ftable tr[data-id="d1"] td:nth-child(2)', { button: 'right' });
  await pg.waitForSelector('.ctxm [data-act=pdf]:not([disabled])'); await pg.click('.ctxm [data-act=pdf]');
  await pg.waitForSelector('#pdfhost, .pdfdialog, .pdfhost', { timeout: 15000 }).catch(() => {});
  ok(seen.some(s => s === 'GET /documents/d1/export/pdf'), 'open as PDF asked Hearth to draw the PDF');
  await pg.click('#rail [data-tool=files]');
  await pg.waitForSelector('.ftable tr[data-id="d1"]');
  // a long press with a finger opens the same menu, as a sheet
  await pg.setViewportSize({ width: 390, height: 844 });
  // the list redraws once when the tool opens, so the row is found and pressed in one step: a handle taken a moment earlier can point at the row it replaced
  await pg.evaluate(() => {
    const row = document.querySelector('.ftable tr[data-id="d1"]'), r = row.getBoundingClientRect();
    const x = r.x + 20, y = r.y + r.height / 2, el = document.elementFromPoint(x, y);
    el.dispatchEvent(new PointerEvent('pointerdown', { bubbles: true, cancelable: true, pointerType: 'touch', clientX: x, clientY: y, isPrimary: true, pointerId: 7 }));
  });
  await pg.waitForSelector('.ctxm.sheet', { timeout: 3000 });
  ok(true, 'a long press opens the menu as a sheet on a phone');
  // the click that ends the press lands on the menu where the finger is: it is not a choice
  await pg.evaluate(() => document.querySelector('.ctxm [data-act=open]').dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true, detail: 1 })));
  await pg.waitForTimeout(300);
  ok((await pg.$('.ctxm.sheet')) !== null, 'the click that ends a long press does not pick an item under the finger');
  await shot('files-menu-phone');
  ok(errs.length === 0, 'no page errors ' + JSON.stringify(errs));
} catch (e) { console.log('ERR', e.message); fails.push(e.message); await shot('files-menu-error'); }
await b.close(); p.kill(); hearth.close();
console.log(fails.length ? 'FAILED ' + fails.length : 'ALL OK');
process.exit(fails.length ? 1 : 0);
