// Write messages as plain text: with the setting on, the composer has no formatting buttons and the message goes out as plain text with
// no HTML part; with it off (the default) the buttons are there and the HTML part goes too. Also the "Write messages as" choice in the
// settings dialog saves. Usage: PLAYWRIGHT=... CHROME=... node compose_plain.mjs HALYARDD_DEMO
import { spawn } from 'node:child_process';
import { mkdtempSync } from 'node:fs';
import { tmpdir } from 'node:os';
import path from 'node:path';
import { idle } from './wait.mjs';
const { chromium } = await import(process.env.PLAYWRIGHT);
const dir = mkdtempSync(path.join(tmpdir(), 'compose-plain-'));
const p = spawn(process.argv[2], ['--data', dir, '--demo', '2'], { env: { ...process.env, HALYARD_NO_KEYRING: '1', HALYARD_MCP_ADDR: '127.0.0.1:0' } });
let buf = '';
const url = await new Promise(r => p.stdout.on('data', d => { buf += d; const m = buf.match(/open (http:\/\/\S+)/); if (m) r(m[1]); }));
const b = await chromium.launch({ executablePath: process.env.CHROME });
const pg = await b.newPage({ viewport: { width: 1300, height: 800 } });
const errors = [];
pg.on('pageerror', e => errors.push('pageerror ' + e.message));
const must = (c, m) => { console.log((c ? 'PASS ' : 'FAIL ') + m); if (!c) errors.push(m); };
const call = (a, c) => pg.evaluate(([x, y]) => api(x, y), [a, c]);

// catch what the window sends instead of really sending it
let sent = null;
await pg.route('**/api/send', async route => {
  const body = route.request().postData() || '';
  const m = /name="json"\r\n\r\n([\s\S]*?)\r\n--/.exec(body);
  sent = m ? JSON.parse(m[1]) : null;
  await route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify({ ok: true, queued: false }) });
});

async function writeAndSend(text) {
  sent = null;
  await pg.evaluate(() => openComposer({ mode: 'new' }));
  await pg.waitForSelector('.composer .editor');
  const fmtHidden = await pg.evaluate(() => { const f = document.querySelector('.composer .fmt'); return !!f && (f.hidden || getComputedStyle(f).display === 'none'); });
  await pg.evaluate(() => { const c = document.querySelector('.composer'); c.querySelector('[data-f=to] input').focus(); });
  await pg.keyboard.type('priya@example.test'); await pg.keyboard.press('Enter');
  await pg.fill('.composer [data-subj]', 'Line 2 startup');
  await pg.evaluate(t => { const ed = document.querySelector('.composer .editor'); ed.focus(); ed.innerHTML = '<div>' + t + '</div>'; ed.dispatchEvent(new Event('input', { bubbles: true })); }, text);
  await pg.click('.composer [data-send]');
  for (let i = 0; i < 50 && !sent; i++) await new Promise(r => setTimeout(r, 100));
  return { fmtHidden, sent };
}

await pg.goto(url); await pg.waitForSelector('.row'); await idle(pg);
let r = await writeAndSend('Bring the torque log.');
must(!r.fmtHidden, 'by default the formatting buttons are there');
must(r.sent && r.sent.bodyText.includes('Bring the torque log.') && r.sent.bodyHtml.includes('Bring the torque log.'), 'by default the message carries its text and its HTML part: ' + JSON.stringify(r.sent && { t: r.sent.bodyText, h: r.sent.bodyHtml }));

await call('settings', { composeFormat: 'plain' });
await pg.reload(); await pg.waitForSelector('.row'); await idle(pg);
r = await writeAndSend('Bring the torque log.');
must(r.fmtHidden, 'with plain text on the formatting buttons are gone');
must(r.sent && r.sent.bodyText.includes('Bring the torque log.') && r.sent.bodyHtml === '', 'with plain text on the message goes out as plain text with no HTML part: ' + JSON.stringify(r.sent && { t: r.sent.bodyText, h: r.sent.bodyHtml }));

// the choice in More settings saves, both ways
await pg.evaluate(() => H.generalDialog());
await pg.waitForSelector('#g_fmt');
must(await pg.$eval('#g_fmt', e => e.value) === 'plain', 'the settings dialog shows Plain text as chosen');
await pg.selectOption('#g_fmt', 'html'); await pg.check('#g_snd');
await pg.click('#g_save'); await idle(pg);
const s = await call('state', undefined).catch(() => null);
const st = await pg.evaluate(() => S.data.settings);
must(st.composeFormat === 'html' && st.notifySound === 'true', 'saving the dialog stores Rich text and the notification sound: ' + JSON.stringify({ f: st.composeFormat, s: st.notifySound }));

for (const e of errors) console.log('FAILED: ' + e);
await b.close(); p.kill();
console.log(errors.length ? 'COMPOSE PLAIN FAILED' : 'compose plain ok');
process.exit(errors.length ? 1 : 0);
