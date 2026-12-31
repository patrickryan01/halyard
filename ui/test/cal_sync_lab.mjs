// Halyard's calendar against a real Hearth (a lab built from the Hearth branch that takes the person's API token on /dav/cal and /calendar).
// Usage: HEARTH=http://127.0.0.1:18641 HEARTH_TOKEN=... node cal_sync_lab.mjs DEMO_DAEMON (SHOTS=dir keeps screens)
const { chromium } = await import(process.env.PLAYWRIGHT);
import { spawn } from 'node:child_process';
import { mkdtempSync } from 'node:fs';
import { tmpdir } from 'node:os';
import path from 'node:path';
import { idle } from './wait.mjs';

const H = process.env.HEARTH, TOK = process.env.HEARTH_TOKEN;
const dir = mkdtempSync(path.join(tmpdir(), 'ui-sync-'));
const p = spawn(process.argv[2], ['--data', dir, '--demo', '1'], { env: { ...process.env, HALYARD_NO_KEYRING: '1', HALYARD_MCP_ADDR: '127.0.0.1:0', LANG: 'en_US.UTF-8' } });
let buf = '';
const url = await new Promise(r => p.stdout.on('data', d => { buf += d; const m = buf.match(/open (http:\/\/\S+)/); if (m) r(m[1]); }));
const token = new URL(url).searchParams.get('token');
const origin = new URL(url).origin;
const errors = [];
const must = (c, m) => { if (!c) errors.push('FAILED: ' + m); };
const hal = async (m, pth, body) => { const r = await fetch(origin + pth, { method: m, headers: { 'X-Token': token, 'Content-Type': 'application/json' }, body: body ? JSON.stringify(body) : undefined }); const t = await r.text(); if (!r.ok) throw new Error(pth + ' ' + r.status + ' ' + t); return t ? JSON.parse(t) : {}; };
const hearthPage = async q => { const r = await fetch(H + '/calendar' + q, { headers: { Authorization: 'Bearer ' + TOK } }); return [r.status, await r.text()]; };
const dav = async (method, pth, body, hdr) => { const r = await fetch(H + pth, { method, headers: { Authorization: 'Bearer ' + TOK, ...(hdr || {}) }, body }); return [r.status, await r.text()]; };
// everything Hearth holds on the person's own calendar, read the way any CalDAV client reads it
const hearthIcs = async () => {
  const [st, xml] = await dav('PROPFIND', '/dav/cal/me/calendars/mine/', '<?xml version="1.0"?><d:propfind xmlns:d="DAV:"><d:prop><d:getetag/></d:prop></d:propfind>', { Depth: '1', 'Content-Type': 'application/xml' });
  const hrefs = [...xml.matchAll(/<(?:\w+:)?href>([^<]+\.ics)<\/(?:\w+:)?href>/g)].map(m => m[1]);
  let all = ''; for (const h of hrefs) all += (await dav('GET', h))[1];
  return all;
};
const z = n => String(n).padStart(2, '0');
const now = new Date(); const ym = now.getFullYear() + '-' + z(now.getMonth() + 1);
const day = d => ym + '-' + z(d);
const sleep = ms => new Promise(r => setTimeout(r, ms));

// the bearer allow list: a token reads Hearth's calendar page, and no token does not
let [st, html] = await hearthPage('?v=month');
must(st === 200, 'the calendar page takes the API token, got ' + st);
const noTok = await fetch(H + '/calendar?v=month', { redirect: 'manual' });
must(noTok.status !== 200, 'without a token the calendar page is not served');
const bad = await fetch(H + '/dav/cal/me/calendars/', { method: 'PROPFIND', headers: { Authorization: 'Bearer hth_revoked_or_made_up', Depth: '0' } });
must(bad.status === 401, 'a token Hearth does not know is refused on /dav/cal, got ' + bad.status);

await hal('POST', '/api/hearth/connect', { url: H, token: TOK });
let r = await hal('POST', '/api/cal/sync', {});
let state = await hal('GET', '/api/cal/state');
const hc = state.calendars.find(c => c.source === 'hearth');
must(!!hc, 'a Hearth calendar appears in the list after the first sync: ' + JSON.stringify(state.calendars.map(c => c.source + ':' + c.name)) + ' ' + JSON.stringify(r));
if (!hc) { console.log(errors.join('\n')); process.exit(1); }

// made in Halyard, on Hearth's calendar: it reaches Hearth
const t0 = day(14) + 'T10:00', t1 = day(14) + 'T11:00';
await hal('POST', '/api/cal/event/save', { title: 'Made in Halyard', start: t0, end: t1, tz: 'UTC', calendar: hc.id });
r = await hal('POST', '/api/cal/sync', {});
must(r.pushed >= 1, 'the event was pushed: ' + JSON.stringify(r));
let ics = await hearthIcs();
must(ics.includes('SUMMARY:Made in Halyard'), 'Hearth holds the event made in Halyard: ' + ics.slice(0, 200));

// made in Hearth: it reaches Halyard
const form = new URLSearchParams({ title: 'Made in Hearth', starts: day(16) + 'T09:00', ends: day(16) + 'T10:00', repeat: 'none', end: 'never', month_mode: 'day' });
const mk = await fetch(H + '/calendar', { method: 'POST', redirect: 'manual', headers: { Authorization: 'Bearer ' + TOK, Origin: H, 'Content-Type': 'application/x-www-form-urlencoded' }, body: form });
must(mk.status < 400, 'Hearth takes a new event with the token, got ' + mk.status);
await hal('POST', '/api/cal/sync', {});
const from = new Date(now.getFullYear(), now.getMonth(), 1).toISOString(), to = new Date(now.getFullYear(), now.getMonth() + 1, 1).toISOString();
let occ = await hal('GET', '/api/cal/events?from=' + encodeURIComponent(from) + '&to=' + encodeURIComponent(to));
must(occ.some(o => o.title === 'Made in Hearth'), 'Halyard shows the event made in Hearth');
must(occ.filter(o => o.title === 'Made in Halyard').length === 1, 'the event made in Halyard is there once, not twice');

// changed in Halyard: Hearth follows
const mine = occ.find(o => o.title === 'Made in Halyard');
await hal('POST', '/api/cal/event/save', { key: mine.key, scope: 'all', title: 'Made in Halyard, moved', start: day(14) + 'T13:00', end: day(14) + 'T14:00', tz: 'UTC', calendar: hc.id });
await hal('POST', '/api/cal/sync', {});
ics = await hearthIcs();
must(ics.includes('SUMMARY:Made in Halyard\\, moved') && !ics.includes('SUMMARY:Made in Halyard\r\n'), 'Hearth follows a change made in Halyard');

// removed in Halyard: Hearth archives it, Halyard keeps it in Removed events
await hal('POST', '/api/cal/event/remove', { key: mine.key, scope: 'all' });
await hal('POST', '/api/cal/sync', {});
ics = await hearthIcs();
must(!ics.includes('Made in Halyard'), 'Hearth no longer shows what was removed in Halyard');
const removed = await hal('GET', '/api/cal/removed');
must(removed.some(e => e.title === 'Made in Halyard, moved'), 'Halyard keeps it under Removed events');

// the Hearth calendar page in Halyard's window
const hp = await hal('GET', '/api/hearth/calendar');
must(hp.connected && /^http:\/\/127\.0\.0\.1:\d+\/calendar/.test(hp.frame), 'Halyard has a door to Hearth\'s own calendar: ' + JSON.stringify(hp));

if (process.env.SHOTS) {
  const b = await chromium.launch({ executablePath: process.env.CHROME });
  const pg = await b.newPage({ viewport: { width: 1440, height: 900 } });
  pg.on('pageerror', e => errors.push('pageerror ' + e.message));
  await pg.goto(url); await pg.waitForSelector('.row'); await idle(pg);
  await pg.click('#rail [data-tool=calendar]'); await pg.waitForSelector('[data-grid=month]'); await idle(pg);
  must(await pg.locator('[data-cals] li').count() >= 2, 'both my calendars (local and Hearth) are in the list');
  await pg.screenshot({ path: path.join(process.env.SHOTS, 'sync-halyard-with-hearth.png') });
  await pg.click('[data-where=hearth]'); await pg.waitForSelector('.hearthcal iframe');
  // the browser build is not the app's own window, so Hearth's frame-ancestors answer (the app window only) refuses the frame here; the page itself, through the same door, is what is shown
  const door = await hal('GET', '/api/hearth/calendar');
  const pg2 = await b.newPage({ viewport: { width: 1440, height: 900 } });
  await pg2.goto(door.frame); await sleep(3500);
  await pg2.screenshot({ path: path.join(process.env.SHOTS, 'sync-hearth-calendar-through-the-door.png') });
  must(await pg2.locator('text=Made in Hearth').count() > 0, "Hearth's own calendar page through the door shows the events");
  await pg2.setViewportSize({ width: 390, height: 800 }); await sleep(1500);
  await pg2.screenshot({ path: path.join(process.env.SHOTS, 'sync-hearth-calendar-through-the-door-narrow.png') });
  // Hearth's own narrow week, with the half hour and all day fixes from the same Hearth change
  const d2 = await hal('GET', '/api/hearth/calendar');
  await pg2.goto(d2.frame.replace('v=month', 'v=week&date=' + day(16))); await sleep(3500);
  await pg2.screenshot({ path: path.join(process.env.SHOTS, 'hearth-week-narrow-fixed.png') });
  await b.close();
}
p.kill();
if (errors.length) { console.log(errors.join('\n')); process.exit(1); }
console.log('calendar sync ok');
