// Pictures of what Halyard shares with Hearth's fixes of 2026-12-21, for a before and after: the inbox times on the 24-hour clock in the person's zone, and an
// invitation from Outlook (with the safelinks wrapper on its address) with its join button. Usage: PLAYWRIGHT=... SHOTS=dir node ported_shots.mjs DEMO_DAEMON
const { chromium } = await import(process.env.PLAYWRIGHT || 'playwright');
import { spawn } from 'node:child_process';
import { mkdtempSync } from 'node:fs';
import { tmpdir } from 'node:os';
import path from 'node:path';
const dir = mkdtempSync(path.join(tmpdir(), 'ui-shots-'));
const p = spawn(process.argv[2], ['--data', dir, '--demo', '3'], { env: { ...process.env, HALYARD_NO_KEYRING: '1', HALYARD_MCP_ADDR: '127.0.0.1:0' } });
let buf = '';
const url = await new Promise(r => p.stdout.on('data', d => { buf += d; const m = buf.match(/open (http:\/\/\S+)/); if (m) r(m[1]); }));
const b = await chromium.launch({ executablePath: process.env.CHROME || undefined, args: ['--no-sandbox'] });
const ctx = await b.newContext({ timezoneId: 'America/New_York', locale: 'en-US', viewport: { width: 1300, height: 800 } });
const pg = await ctx.newPage();
await pg.goto(url); await pg.waitForSelector('#rail, .rail, body'); await pg.waitForTimeout(2500);
const out = n => path.join(process.env.SHOTS, n + '.png');
await pg.screenshot({ path: out('inbox-times') });
console.log('first row:', JSON.stringify(await pg.$eval('.row .date', e => e.textContent).catch(() => 'none')));
const wrapped = 'https://nam12.safelinks.protection.outlook.com/?url=' + encodeURIComponent('https://teams.microsoft.com/l/meetup-join/19%3ameeting_abc%40thread.v2/0?context=x') + '&data=05%7C02';
await pg.evaluate(w => {
  const m = { id: 'shot-1', hasInvite: true };
  H.cache['inv:shot-1'] = Promise.resolve({ method: 'REQUEST', me: { partStat: 'NEEDS-ACTION' }, events: [{ summary: 'Line 4 review', start: '2026-12-22T19:30:00Z', end: '2026-12-22T20:15:00Z', location: 'Microsoft Teams Meeting', description: 'Join: <' + w + '>', organizer: { name: 'Ada Admin', email: 'ada@example.com' }, attendees: [{ name: 'Bo Operator', email: 'bo@example.com', partStat: 'ACCEPTED' }, { name: 'Cy Tech', email: 'cy@example.com', partStat: 'NEEDS-ACTION' }] }] });
  const slot = document.createElement('div'); slot.id = 'shotslot'; slot.style.cssText = 'position:fixed;left:40px;top:40px;width:640px;background:var(--bg,#fff);padding:12px;z-index:99;border:1px solid #888';
  document.body.appendChild(slot); H.invite(slot, m);
}, wrapped);
await pg.waitForSelector('#shotslot .invtitle', { timeout: 8000 }).catch(() => console.log('no invite bar'));
await pg.waitForTimeout(500);
console.log('invite text:', JSON.stringify((await pg.$eval('#shotslot', e => e.innerText).catch(() => '')).replace(/\s+/g, ' ')));
await pg.screenshot({ path: out('invite') });
await b.close(); p.kill();
