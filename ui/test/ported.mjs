// What Halyard shares with Hearth's fixes of 2026-12-21: times show in the person's own zone on the 24-hour clock (never Zulu, never AM or PM), and a
// calendar invitation shows its join link with the Outlook safelinks wrapper taken off. Usage: PLAYWRIGHT=... CHROME=... node ported.mjs DEMO_DAEMON
const { chromium } = await import(process.env.PLAYWRIGHT || 'playwright');
import { spawn } from 'node:child_process';
import { mkdtempSync } from 'node:fs';
import { tmpdir } from 'node:os';
import path from 'node:path';
const fails = [];
const ok = (c, m) => { console.log((c ? 'ok   ' : 'FAIL ') + m); if (!c) fails.push(m); };
const dir = mkdtempSync(path.join(tmpdir(), 'ui-ported-'));
const p = spawn(process.argv[2], ['--data', dir, '--demo', '3'], { env: { ...process.env, HALYARD_NO_KEYRING: '1', HALYARD_MCP_ADDR: '127.0.0.1:0' } });
let buf = '';
const url = await new Promise(r => p.stdout.on('data', d => { buf += d; const m = buf.match(/open (http:\/\/\S+)/); if (m) r(m[1]); }));
const b = await chromium.launch({ executablePath: process.env.CHROME || undefined, args: ['--no-sandbox'] });
for (const tz of ['America/New_York', 'Asia/Tokyo']) {
  const ctx = await b.newContext({ timezoneId: tz, locale: 'en-US' });
  const pg = await ctx.newPage();
  await pg.goto(url); await pg.waitForSelector('#rail, .rail, body');
  const r = await pg.evaluate(() => {
    const d = new Date(Date.UTC(2026, 11, 21, 19, 30));
    return [d.toLocaleTimeString([], { hour: 'numeric', minute: '2-digit' }), d.toLocaleString([], { weekday: 'short', month: 'short', day: 'numeric', hour: 'numeric', minute: '2-digit' }), d.toLocaleString(), d.toLocaleDateString([], { month: 'short', day: 'numeric' }), d.toLocaleTimeString()];
  });
  const want = tz === 'America/New_York' ? '14:30' : '04:30';
  ok(r[0] === want, `${tz}: a time shows as ${want} (got ${r[0]})`);
  ok(/\b(14|04):30\b/.test(r[1]) && !/[AP]M|Z\b|UTC|GMT/.test(r[1]), `${tz}: a date and time has no AM, PM or Zulu (${r[1]})`);
  ok(!/[AP]M/.test(r[2]) && !/[AP]M/.test(r[4]), `${tz}: the default long and short forms are 24-hour (${r[2]} | ${r[4]})`);
  ok(!/\d:\d/.test(r[3]), `${tz}: a date alone gains no time (${r[3]})`);
  if (tz === 'Asia/Tokyo') {
    const j = await pg.evaluate(() => {
      const w = 'https://nam12.safelinks.protection.outlook.com/?url=' + encodeURIComponent('https://teams.microsoft.com/l/meetup-join/19%3ameeting_abc%40thread.v2/0?context=x') + '&data=05%7C02&reserved=0';
      const L = H.mailLinks;
      return [L.unwrapLink(w), L.joinLink({ location: 'Microsoft Teams Meeting', description: 'Join: <' + w + '> or call' }), L.joinLink({ location: 'Room 4', description: 'no link' }), L.joinLink({ location: 'https://zoom.us/j/123456789?pwd=x' })];
    });
    ok(j[0].startsWith('https://teams.microsoft.com/l/meetup-join/'), 'the safelinks wrapper is taken off: ' + j[0]);
    ok(j[1].startsWith('https://teams.microsoft.com/l/meetup-join/'), 'a Teams join link is found in the description of an invitation');
    ok(j[2] === '', 'no meeting link, no join button');
    ok(j[3].startsWith('https://zoom.us/j/'), 'a Zoom link in the location is found');
  }
  await ctx.close();
}
await b.close(); p.kill();
console.log(fails.length ? 'FAILED ' + fails.length : 'ALL OK');
process.exit(fails.length ? 1 : 0);
