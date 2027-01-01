// The calendar with no Hearth, no stub and no fake: the real core, the real window. On a machine whose clock zone Go names "Local" (an
// /etc/localtime, or Windows) the core once answered with that name and the window threw on it, so the calendar showed an error and no
// events. This makes an event by hand and sees it, and checks the zone the core names is empty or a real one, never "Local".
// Usage: PLAYWRIGHT=... CHROME=... node calendar_nohearth.mjs HALYARDD_DEMO   (start it with no TZ set and an /etc/localtime, as a desktop has)
import { spawn } from 'node:child_process';
import { mkdtempSync } from 'node:fs';
import { tmpdir } from 'node:os';
import path from 'node:path';
import { idle } from './wait.mjs';
const { chromium } = await import(process.env.PLAYWRIGHT);
const dir = mkdtempSync(path.join(tmpdir(), 'cal-nohearth-'));
const env = { ...process.env, HALYARD_NO_KEYRING: '1', HALYARD_MCP_ADDR: '127.0.0.1:0' };
delete env.TZ; // Go then names this computer's zone "Local", as it does on a desktop
const p = spawn(process.argv[2], ['--data', dir, '--demo', '2'], { env });
let buf = '';
const url = await new Promise(r => p.stdout.on('data', d => { buf += d; const m = buf.match(/open (http:\/\/\S+)/); if (m) r(m[1]); }));
const b = await chromium.launch({ executablePath: process.env.CHROME });
const pg = await b.newPage({ viewport: { width: 1440, height: 900 } });
const errors = [];
pg.on('pageerror', e => errors.push('pageerror ' + e.message));
const must = (c, m) => { console.log((c ? 'PASS ' : 'FAIL ') + m); if (!c) errors.push(m); };
await pg.goto(url); await pg.waitForSelector('.row'); await idle(pg);
await pg.click('#rail [data-tool=calendar]'); await pg.waitForSelector('[data-grid=month]'); await idle(pg);
const state = await pg.evaluate(() => api('cal/state'));
must(state.zone && state.zone.zone !== 'Local' && state.zone.fromHearth === false, 'the core does not name the zone Local with no Hearth: ' + JSON.stringify(state.zone));
must(await pg.evaluate(() => H.calendar.state.err === ''), 'the calendar has no error');
const z = n => String(n).padStart(2, '0'); const d = new Date();
const start = d.getFullYear() + '-' + z(d.getMonth() + 1) + '-' + z(d.getDate()) + 'T';
await pg.click('[data-add]'); await pg.waitForSelector('[data-form]');
await pg.fill('[data-form] [name=title]', 'Gearbox inspection');
await pg.fill('[data-form] [name=start]', start + '10:00'); await pg.fill('[data-form] [name=end]', start + '11:00');
await pg.click('[data-form] button[type=submit]'); await idle(pg);
must(await pg.locator('.cev', { hasText: 'Gearbox inspection' }).count() >= 1, 'an event made by hand shows on the calendar');
must(await pg.evaluate(() => H.calendar.state.err === ''), 'the calendar still has no error after it');
for (const e of errors) console.log('FAILED: ' + e);
await b.close(); p.kill();
console.log(errors.length ? 'CALENDAR NO HEARTH FAILED' : 'calendar no hearth ok');
process.exit(errors.length ? 1 : 0);
