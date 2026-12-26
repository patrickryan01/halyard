// Documents, Sheets and Slides in the window, against a real Hearth: connect with a token, Ctrl+2/3/4 open the tools, New makes a file in Hearth
// and opens its editor inside the window with Hearth's menu bar and no Hearth rail, a typed edit reaches the file in Hearth, a Files-tool click
// opens a document in the Documents tool, and each editor can export a PDF through the door. Usage: HEARTH_URL=... HEARTH_TOKEN=... CHROME=... node editors.mjs DEMO_DAEMON (SHOTS=dir keeps screens)
const { chromium } = await import(process.env.PLAYWRIGHT || '/home/ryan/.local/share/mise/installs/playwright/latest/node_modules/playwright/index.mjs');
import { spawn } from 'node:child_process';
import { mkdtempSync } from 'node:fs';
import { tmpdir } from 'node:os';
import path from 'node:path';

const H = process.env.HEARTH_URL, T = process.env.HEARTH_TOKEN;
const hj = async (m, p, body) => { const r = await fetch(H + '/api/v1' + p, { method: m, headers: { Authorization: 'Bearer ' + T, ...(body ? { 'Content-Type': 'application/json' } : {}) }, body: body ? JSON.stringify(body) : undefined }); return { status: r.status, json: await r.json().catch(() => ({})) }; };
const fails = [];
const ok = (c, m) => { console.log((c ? 'ok   ' : 'FAIL ') + m); if (!c) fails.push(m); };
const dir = mkdtempSync(path.join(tmpdir(), 'ui-editors-'));
const p = spawn(process.argv[2], ['--data', dir, '--demo', '3'], { env: { ...process.env, HALYARD_NO_KEYRING: '1', HALYARD_MCP_ADDR: '127.0.0.1:0' } });
let buf = '';
const url = await new Promise(r => p.stdout.on('data', d => { buf += d; const m = buf.match(/open (http:\/\/\S+)/); if (m) r(m[1]); }));
const b = await chromium.launch({ executablePath: process.env.CHROME || undefined, args: ['--no-sandbox'] });
const pg = await b.newPage({ viewport: { width: 1300, height: 800 }, acceptDownloads: true });
const errors = [];
pg.on('pageerror', e => errors.push('pageerror ' + e.message));
const shot = async n => { if (process.env.SHOTS) await pg.screenshot({ path: path.join(process.env.SHOTS, n + '.png') }); };
const made = [];
await pg.goto(url); await pg.waitForSelector('#rail');
ok((await pg.$$eval('#rail .railbtn', bs => bs.map(x => x.dataset.tool).join(','))) === 'mail,doc,sheet,deck,pdf,files', 'the rail runs Mail, Documents, Sheets, Slides, PDF, Files');
ok((await pg.$$eval('#rail .railbtn span', ss => ss.map(x => x.textContent).slice(1, 4).join(','))) === 'Documents,Sheets,Slides', 'the tools are named Documents, Sheets and Slides');
const connected = await pg.evaluate(([u, t]) => api('hearth/connect', { url: u, token: t }), [H, T]);
ok(connected.connected, 'connected to Hearth');
for (const [key, kind, tool, sel] of [['2', 'doc', 'doc', '.ProseMirror, [contenteditable=true]'], ['3', 'sheet', 'sheet', '.sheet-scroll'], ['4', 'deck', 'deck', '.slides-ui, [data-slides], canvas, svg']]) {
  await pg.click('#rail [data-tool=' + tool + ']');
  await pg.waitForSelector(`#toolview .toolroot:not([hidden]) [data-new]`);
  ok((await pg.locator('#rail .railbtn.on').getAttribute('data-tool')) === tool, `the rail opens ${tool}`);
  await pg.click(`#toolview .toolroot:not([hidden]) [data-new]`);
  await pg.waitForSelector('.toolroot:not([hidden]) iframe.edframe', { timeout: 20000 });
  const fr = pg.frameLocator('.toolroot:not([hidden]) iframe.edframe');
  await fr.locator(sel).first().waitFor({ timeout: 60000 });
  ok(true, `${kind}: Hearth's editor draws inside the window`);
  ok((await fr.locator('.rail, nav.rail, .topbar').count()) === 0, `${kind}: no Hearth rail or top bar inside it`);
  ok((await fr.locator('text=File').count()) > 0 && (await fr.locator('text=Format').count() + await fr.locator('text=Insert').count()) > 0, `${kind}: Hearth's menu bar is there`);
  const src = await pg.getAttribute('.toolroot:not([hidden]) iframe.edframe', 'src');
  const list = (await hj('GET', '/documents?kind=' + kind)).json.documents;
  const mine = list.find(d => /^Untitled/i.test(d.title)); made.push(mine && mine.id);
  ok(!!mine, `${kind}: New made the file in Hearth`);
  if (kind === 'doc') {
    const ed = fr.locator('.ProseMirror, [contenteditable=true]').first(); await ed.click(); await pg.waitForTimeout(800); await ed.pressSequentially('typed in the Halyard window', { delay: 30 });
    let body = ''; for (let i = 0; i < 20 && !/typed in the Halyard window/i.test(body); i++) { await pg.waitForTimeout(500); body = (await hj('GET', '/documents/' + mine.id)).json.body || (await (await fetch(H + '/collab/' + mine.id + '/open', { headers: { Authorization: 'Bearer ' + T, Accept: 'application/json' } })).json()).body || ''; }
    ok(/typed in the Halyard window/i.test(body), 'doc: a typed edit reached the file in Hearth' + (/typed/i.test(body) ? '' : ' (page shows: ' + JSON.stringify((await ed.innerText()).slice(0, 80)) + ', body ' + JSON.stringify(body.slice(0, 80)) + ')'));
  }
  // PDF export through the door, as the editor's own File menu asks for it
  const door = new URL(src, url); const exp = kind === 'doc' ? null : `/${kind === 'sheet' ? 'sheets' : 'slides'}/${mine.id}/export/pdf`;
  if (exp) { const dp = await b.newPage(); await dp.goto(door.href); const r = await dp.evaluate(async u => { const x = await fetch(u, { credentials: 'include' }); return { s: x.status, t: x.headers.get('content-type'), n: (await x.arrayBuffer()).byteLength }; }, exp).catch(e => ({ s: 0, t: String(e) })); await dp.close();
    ok(r.s === 200 && /pdf/.test(r.t) && r.n > 200, `${kind}: PDF export works through the door (${JSON.stringify(r)})`); }
  await shot('editor-' + kind);
}
// Ctrl+3 typed inside an editor still switches tools: Hearth hands the key up to the window
await pg.click('#rail [data-tool=doc]'); await pg.frameLocator('.toolroot:not([hidden]) iframe.edframe').locator('.ProseMirror, [contenteditable=true]').first().click();
await pg.keyboard.press('Control+3');
await pg.waitForSelector('#rail .railbtn.on[data-tool=sheet]', { timeout: 5000 }).then(() => ok(true, 'Ctrl+3 inside the Documents editor switches to Sheets'), () => ok(false, 'Ctrl+3 inside the Documents editor switches to Sheets'));
// the document from the Files tool opens in the Documents tool
await pg.keyboard.press('Control+6'); await pg.waitForSelector('.ftable tbody tr, .fbody');
const doc = made[0];
await pg.selectOption('.fkind', 'doc').catch(() => {});
await pg.waitForSelector(`[data-open="${doc}"]`, { timeout: 15000 });
await pg.click(`[data-open="${doc}"]`);
await pg.waitForSelector('#rail .railbtn.on[data-tool=doc]');
ok(true, 'a document opened from Files lands in the Documents tool');
// the Documents editor exports a PDF from its own File menu route
const door = new URL(await pg.getAttribute('.toolroot:not([hidden]) iframe.edframe', 'src'), url);
const pp = await b.newPage({ acceptDownloads: true });
await pp.goto(door.href.replace(/\/write\/[^?]+/, '/write/' + doc).replace('embed=1', 'embed=1&export=pdf'));
const dl = await pp.waitForEvent('download', { timeout: 60000 }).catch(() => null);
ok(!!dl && /\.pdf$/i.test(dl.suggestedFilename()), 'doc: Export to PDF downloads a PDF: ' + (dl && dl.suggestedFilename()));
await pp.close();
// an assistant's open request, as Hearth sends it down the live stream: the file opens in the tool its kind belongs to
{
  const mk = await hj('POST', '/documents', { kind: 'sheet', title: 'Opened by an assistant', body: '{"rows":100,"cols":26,"cells":{}}' });
  const id = mk && (mk.id || (mk.document && mk.document.id));
  if (id) {
    made.push(id);
    await pg.evaluate(i => handleEvent({ type: 'open', id: i, subject: 'sheet', from: 'Opened by an assistant' }), id);
    await pg.waitForSelector('#rail .railbtn.on[data-tool=sheet]', { timeout: 10000 }).then(() => ok(true, 'an assistant open request switches to Sheets'), () => ok(false, 'an assistant open request switches to Sheets'));
    await pg.waitForSelector('.toolroot:not([hidden]) iframe.edframe', { timeout: 20000 }).then(() => ok(true, 'and the sheet opens in its editor'), () => ok(false, 'and the sheet opens in its editor'));
  } else ok(false, 'a sheet was made for the open request');
}
ok(errors.length === 0, 'no page errors' + (errors.length ? ': ' + errors.join('; ') : ''));
for (const id of made) if (id) await hj('DELETE', '/documents/' + id);
await b.close(); p.kill();
console.log(fails.length ? 'EDITORS FAILED' : 'editors ok');
process.exit(fails.length ? 1 : 0);
