// The calendar reads and shows every time in the person's own zone (the one Hearth keeps), not this computer's. The core and Hearth are
// stubbed here with made-up answers: zone Asia/Tokyo, one event at 00:00 UTC. In Tokyo that is 09:00 on the 10th; a new event typed as
// 14:00 must go to the core as 14:00 with tz Asia/Tokyo. Also: the window tells the core which zone this computer is in, once.
// Usage: PLAYWRIGHT=... CHROME=... node calendar_zone.mjs HALYARDD_DEMO     (run it with TZ=America/Los_Angeles, a different zone on purpose)
import { spawn } from 'node:child_process';
import { mkdtempSync } from 'node:fs';
import { tmpdir } from 'node:os';
import path from 'node:path';
import { idle } from './wait.mjs';
const { chromium } = await import(process.env.PLAYWRIGHT);
const dir = mkdtempSync(path.join(tmpdir(), 'cal-zone-'));
const p = spawn(process.argv[2], ['--data', dir, '--demo', '2'], { env: { ...process.env, HALYARD_NO_KEYRING: '1', HALYARD_MCP_ADDR: '127.0.0.1:0' } });
let buf = '';
const url = await new Promise(r => p.stdout.on('data', d => { buf += d; const m = buf.match(/open (http:\/\/\S+)/); if (m) r(m[1]); }));
const b = await chromium.launch({ executablePath: process.env.CHROME });
const ctx = await b.newContext({ viewport: { width: 1440, height: 900 }, timezoneId: 'America/Los_Angeles' });
const pg = await ctx.newPage();
const errors = [];
pg.on('pageerror', e => errors.push('pageerror ' + e.message));
const must = (c, m) => { console.log((c ? 'PASS ' : 'FAIL ') + m); if (!c) errors.push(m); };

const reported = [];
let saved = null;
await pg.route('**/api/cal/state', r => r.fulfill({ json: { calendars: [{ id: 'mine', name: 'My calendar', color: '#2a7a6f', source: 'local' }], hearth: true, sync: {}, zone: { zone: 'Asia/Tokyo', source: 'chosen', fromHearth: true } } }));
await pg.route('**/api/cal/zone', async r => { reported.push(JSON.parse(r.request().postData() || '{}')); await r.fulfill({ json: { zone: 'Asia/Tokyo', source: 'chosen', fromHearth: true } }); });
await pg.route('**/api/cal/events**', r => r.fulfill({ json: [{ key: 'e1', id: 'e1', calendar: 'mine', title: 'Line 2 startup', start: '2027-03-10T00:00:00Z', end: '2027-03-10T01:00:00Z' }, { key: 'e2', id: 'e2', calendar: 'mine', title: 'Parts delivery', start: '2027-03-12T00:00:00+09:00', end: '2027-03-13T00:00:00+09:00', allDay: true }] }));
await pg.route('**/api/cal/event/save', async r => { saved = JSON.parse(r.request().postData() || '{}'); await r.fulfill({ json: { id: 'e3' } }); });

await pg.goto(url); await pg.waitForSelector('.row'); await idle(pg);
await pg.click('#rail [data-tool=calendar]');
await pg.waitForSelector('[data-grid=month]'); await idle(pg);
await pg.evaluate(() => { H.calendar.state.view = 'week'; H.calendar.state.date = new Date(2027, 2, 10); H.calendar.reload(); });
await pg.waitForSelector('[data-ev]');
const label = await pg.$eval('[data-ev][aria-label^="Line 2 startup"]', e => e.getAttribute('aria-label'));
const col = await pg.$eval('[data-ev][aria-label^="Line 2 startup"]', e => (e.closest('[data-day]') || {}).dataset && e.closest('[data-day]').dataset.day);
must(/(9:00 AM|09:00) to (10:00 AM|10:00)/.test(label) && col === '2027-03-10', 'an event at 00:00 UTC shows at 9:00 AM on March 10 in Tokyo, not at 4:00 PM on the 9th in Los Angeles: ' + label + ' in column ' + col);
must(reported.length === 1 && reported[0].device === 'America/Los_Angeles', 'the window told the core this computer is in America/Los_Angeles, once: ' + JSON.stringify(reported));
const adCol = await pg.$$eval('.tallday', els => els.findIndex(e => /Parts delivery/.test(e.textContent)));
must(adCol === 5, 'an all day event keeps the date it names, Friday March 12 is column 5: ' + adCol);

// a new event typed as 14:00 goes out as 14:00 in Tokyo
await pg.evaluate(() => { H.calendar.state.view = 'day'; H.calendar.state.date = new Date(2027, 2, 10); H.calendar.reload(); });
await pg.waitForSelector('[data-ev]');
await pg.click('[data-add]'); await pg.waitForSelector('[data-form]');
await pg.fill('[data-form] [name=title]', 'Gearbox inspection');
await pg.fill('[data-form] [name=start]', '2027-03-10T14:00');
await pg.fill('[data-form] [name=end]', '2027-03-10T15:00');
await pg.click('[data-form] button[type=submit]');
for (let i = 0; i < 50 && !saved; i++) await new Promise(r => setTimeout(r, 100));
must(saved && saved.start === '2027-03-10T14:00' && saved.tz === 'Asia/Tokyo', 'a new event typed as 14:00 goes to the core as 14:00 with tz Asia/Tokyo: ' + JSON.stringify(saved));

for (const e of errors) console.log('FAILED: ' + e);
await b.close(); p.kill();
console.log(errors.length ? 'CALENDAR ZONE FAILED' : 'calendar zone ok');
process.exit(errors.length ? 1 : 0);
