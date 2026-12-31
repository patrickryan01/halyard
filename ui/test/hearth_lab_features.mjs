// Hearth's own calendar after the change that adds reminders and drag: a reminder is kept per person and event, reaches the bell once, is a VALARM for calendar apps
// (read and written), and an event can be dragged, stretched and moved with the keyboard. Usage: HEARTH=http://127.0.0.1:PORT EMAIL=... PASSWORD=... TOKEN=... node hearth_lab_features.mjs (SHOTS=dir keeps screens)
const { chromium } = await import(process.env.PLAYWRIGHT);
import path from 'node:path';
const H = process.env.HEARTH, EMAIL = process.env.EMAIL, PW = process.env.PASSWORD, TOK = process.env.TOKEN;
const errors = [], lines = [];
const must = (c, m) => { lines.push((c ? 'PASS ' : 'FAIL ') + m); console.log((c ? 'PASS ' : 'FAIL ') + m); if (!c) errors.push(m); };
process.on('uncaughtException', e => { console.log('CRASH ' + String(e).slice(0, 300)); process.exit(1); });
const sleep = ms => new Promise(r => setTimeout(r, ms));
const z = n => String(n).padStart(2, '0');
const now = new Date(); const ym = now.getFullYear() + '-' + z(now.getMonth() + 1);
const day = d => ym + '-' + z(d);
process.setMaxListeners(0);
const RUN = Date.now().toString(36).slice(-4); const DRAG = 'Drag me ' + RUN, WEEKLY = 'Weekly drag ' + RUN, HOUR = 'Reminder an hour before ' + RUN;
const b = await chromium.launch({ executablePath: process.env.CHROME });
const ctx = await b.newContext({ viewport: { width: 1440, height: 900 }, extraHTTPHeaders: { Authorization: 'Bearer ' + TOK } });
const pg = await ctx.newPage();
const errs = []; pg.on('pageerror', e => errs.push(String(e)));
const O = { Origin: H, 'Content-Type': 'application/x-www-form-urlencoded' };
const add = f => { const u = new URLSearchParams(); for (const [k, v] of Object.entries(f)) (Array.isArray(v) ? v : [v]).forEach(x => u.append(k, x)); return ctx.request.post(H + '/calendar', { data: u.toString(), headers: O, maxRedirects: 0 }); };
const dav = async (method, p, body, hdr) => { const r = await fetch(H + p, { method, headers: { Authorization: 'Bearer ' + TOK, ...(hdr || {}) }, body }); return [r.status, await r.text()]; };
const ics = async () => { const [, xml] = await dav('PROPFIND', '/dav/cal/me/calendars/mine/', '<?xml version="1.0"?><d:propfind xmlns:d="DAV:"><d:prop><d:getetag/></d:prop></d:propfind>', { Depth: '1', 'Content-Type': 'application/xml' }); let all = ''; for (const m of xml.matchAll(/<(?:\w+:)?href>([^<]+\.ics)<\/(?:\w+:)?href>/g)) all += (await dav('GET', m[1]))[1]; return all; };
const events = async () => { const r = await ctx.request.get(H + '/calendar.json?from=' + encodeURIComponent(new Date(now.getFullYear(), now.getMonth(), 1).toISOString()) + '&to=' + encodeURIComponent(new Date(now.getFullYear(), now.getMonth() + 1, 1).toISOString())); const j = await r.json(); return (j.events || []).map(e => ({ ...e, Title: e.title, StartsAt: e.starts, EndsAt: e.ends })); };
const find = async t => (await events()).filter(e => (e.Title || e.title) === t);

// the server's own zone: a probe event typed as 12:00 comes back with the zone Hearth read it in
await add({ title: 'zone probe', starts: day(2) + 'T12:00', ends: day(2) + 'T13:00', repeat: 'none', end: 'never', month_mode: 'day' });
const probe = (await find('zone probe'))[0];
const zs = String(probe && (probe.StartsAt || probe.starts_at));
const mo = /([+-])(\d{2}):(\d{2})$/.exec(zs); const offMin = mo ? (mo[1] === '-' ? -1 : 1) * (+mo[2] * 60 + +mo[3]) : (zs.endsWith('Z') ? 0 : 0);
console.log('server zone offset minutes', offMin, zs);
// reminders: the default is ten minutes for a timed event, and it is a VALARM
const soon = new Date(Date.now() + 11 * 60000 + offMin * 60000); const wallOf = d => d.getUTCFullYear() + '-' + z(d.getUTCMonth() + 1) + '-' + z(d.getUTCDate()) + 'T' + z(d.getUTCHours()) + ':' + z(d.getUTCMinutes());
const soonS = wallOf(soon);
const soonE = new Date(soon.getTime() + 3600000); const soonES = wallOf(soonE);
await add({ title: 'Reminder test: boiler walk ' + RUN, starts: soonS, ends: soonES, repeat: 'none', end: 'never', month_mode: 'day' });
await add({ title: 'No reminder please', starts: day(24) + 'T09:00', ends: day(24) + 'T10:00', repeat: 'none', end: 'never', month_mode: 'day', reminder: '-1' });
await add({ title: HOUR, starts: day(25) + 'T09:00', ends: day(25) + 'T10:00', repeat: 'none', end: 'never', month_mode: 'day', reminder: '60' });
let text = await ics();
const block = t => { const i = text.indexOf('SUMMARY:' + t); const s = text.lastIndexOf('BEGIN:VEVENT', i), e = text.indexOf('END:VEVENT', i); return text.slice(s, e); };
must(/BEGIN:VALARM[\s\S]*TRIGGER:-PT10M/.test(block('Reminder test: boiler walk ' + RUN)), 'a timed event has the ten minute default as a VALARM for calendar apps');
must(!/VALARM/.test(block('No reminder please')), 'an event whose reminder was turned off has no VALARM');
must(/TRIGGER:-PT60M/.test(block(HOUR)), 'the chosen reminder (an hour) is the VALARM');
// a calendar app sets a reminder: a PUT with a VALARM of 30 minutes
const put = 'BEGIN:VCALENDAR\r\nVERSION:2.0\r\nBEGIN:VEVENT\r\nUID:app-made@x.test\r\nDTSTAMP:20260101T000000Z\r\nDTSTART:' + ym.replace('-', '') + '26T140000Z\r\nDTEND:' + ym.replace('-', '') + '26T150000Z\r\nSUMMARY:Made in an app\r\nBEGIN:VALARM\r\nACTION:DISPLAY\r\nDESCRIPTION:x\r\nTRIGGER:-PT30M\r\nEND:VALARM\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n';
const [ps] = await dav('PUT', '/dav/cal/me/calendars/mine/app-made.ics', put, { 'Content-Type': 'text/calendar' });
must(ps === 201 || ps === 204, 'a calendar app can save an event with a VALARM (' + ps + ')');
text = await ics();
must(/TRIGGER:-PT30M/.test(block('Made in an app')), 'and Hearth keeps its reminder and gives it back as 30 minutes');

// drag, stretch and the keyboard
await add({ title: DRAG, starts: day(9) + 'T10:00', ends: day(9) + 'T11:00', repeat: 'none', end: 'never', month_mode: 'day' });
await add({ title: WEEKLY, starts: day(7) + 'T09:00', ends: day(7) + 'T09:30', repeat: 'weekly', interval: '1', days: ['MO'], end: 'never', month_mode: 'day' });
await pg.goto(H + '/calendar?v=week&date=' + day(9), { waitUntil: 'networkidle' }); await sleep(800);
let chip = pg.locator('.tcol[data-day="' + day(9) + '"] [data-drag]', { hasText: DRAG });
must(await chip.count() === 1, 'my own event can be grabbed'); if (await chip.count() !== 1) { console.log('DIAG events', JSON.stringify((await events()).filter(e => /Drag/.test(e.Title || e.title)))); console.log('DIAG html', (await pg.locator('.tcol').first().innerHTML()).slice(0, 400)); }
const bx = await chip.boundingBox(); const next = await pg.locator('.tcol[data-day="' + day(10) + '"]').boundingBox();
await pg.mouse.move(bx.x + 10, bx.y + 6); await pg.mouse.down(); await pg.mouse.move(next.x + 30, bx.y + 6 + 48, { steps: 10 });
if (process.env.SHOTS) await pg.screenshot({ path: path.join(process.env.SHOTS, 'hearth-drag-week.png') });
await pg.mouse.up(); await pg.waitForLoadState('networkidle'); await sleep(1200);
let e1 = (await find(DRAG))[0];
must(e1 && String(e1.StartsAt || e1.starts_at).startsWith(day(10)) && /T11:00/.test(String(e1.StartsAt || e1.starts_at)), 'dragging to the next day an hour later moves it there: ' + (e1 && (e1.StartsAt || e1.starts_at)));
await pg.waitForSelector('text=Undo', { timeout: 5000 }).catch(() => {});
must(await pg.locator('text=Undo').count() > 0, 'a line offers Undo');
await pg.click('text=Undo'); await pg.waitForLoadState('networkidle'); await sleep(1200);
e1 = (await find(DRAG))[0];
must(String(e1.StartsAt || e1.starts_at).startsWith(day(9)) && /T10:00/.test(String(e1.StartsAt || e1.starts_at)), 'Undo puts it back');
// stretch
await pg.goto(H + '/calendar?v=week&date=' + day(9), { waitUntil: 'networkidle' }); await sleep(800);
const rz = await pg.locator('.tcol[data-day="' + day(9) + '"] .tev', { hasText: DRAG }).locator('[data-resize]').boundingBox();
await pg.mouse.move(rz.x + rz.width / 2, rz.y + 3); await pg.mouse.down(); await pg.mouse.move(rz.x + rz.width / 2, rz.y + 3 + 48, { steps: 8 }); await pg.mouse.up(); await pg.waitForLoadState('networkidle'); await sleep(1200);
e1 = (await find(DRAG))[0];
must(/T12:00/.test(String(e1.EndsAt || e1.ends_at)) && /T10:00/.test(String(e1.StartsAt || e1.starts_at)), 'stretching the bottom edge an hour moves the end only: ' + (e1.EndsAt || e1.ends_at));
// the keyboard
await pg.goto(H + '/calendar?v=week&date=' + day(9), { waitUntil: 'networkidle' }); await sleep(800);
await pg.locator('.tcol[data-day="' + day(9) + '"] [data-drag]', { hasText: DRAG }).focus(); await pg.keyboard.press('Shift+ArrowDown'); await pg.waitForLoadState('networkidle'); await sleep(1200);
e1 = (await find(DRAG))[0];
must(/T10:15/.test(String(e1.StartsAt || e1.starts_at)), 'Shift and the down arrow moves a quarter hour later: ' + (e1.StartsAt || e1.starts_at));
// a repeating event asks which ones
await pg.goto(H + '/calendar?v=week&date=' + day(7), { waitUntil: 'networkidle' }); await sleep(800);
const wk = pg.locator('.tcol[data-day="' + day(7) + '"] [data-drag]', { hasText: WEEKLY });
const wb = await wk.boundingBox(); const tue = await pg.locator('.tcol[data-day="' + day(8) + '"]').boundingBox();
await pg.mouse.move(wb.x + 10, wb.y + 5); await pg.mouse.down(); await pg.mouse.move(tue.x + 30, wb.y + 5, { steps: 10 }); await pg.mouse.up();
await pg.waitForSelector('dialog[open] fieldset', { timeout: 5000 }).catch(() => {});
must(await pg.locator('dialog[open] fieldset').count() === 1, 'a repeating event asks: this event, this and following, or all');
if (process.env.SHOTS) await pg.screenshot({ path: path.join(process.env.SHOTS, 'hearth-drag-scope.png') });
await pg.locator('dialog[open] input[value=all]').check(); await pg.locator('dialog[open] [data-ok]').click(); await pg.waitForLoadState('networkidle'); await sleep(1500);
const wd = await find(WEEKLY);
must(wd.length >= 3 && wd.every(e => new Date(String(e.StartsAt || e.starts_at)).getDay() === 2), 'moving the whole series to Tuesday makes every one a Tuesday: ' + wd.map(e => String(e.StartsAt || e.starts_at).slice(0, 10)).join(','));
// month drag
await pg.goto(H + '/calendar?v=month', { waitUntil: 'networkidle' }); await sleep(800);
const mc = pg.locator('td[data-day="' + day(25) + '"] [data-drag]', { hasText: HOUR });
const mb = await mc.boundingBox(); const cell = await pg.locator('td[data-day="' + day(26) + '"]').boundingBox();
await pg.mouse.move(mb.x + 10, mb.y + 5); await pg.mouse.down(); await pg.mouse.move(cell.x + 20, cell.y + 40, { steps: 10 }); await pg.mouse.up(); await pg.waitForLoadState('networkidle'); await sleep(1500);
const mv = (await find(HOUR))[0];
must(String(mv.StartsAt || mv.starts_at).startsWith(day(26)), 'dragging a chip in the month to another day moves it: ' + (mv && (mv.StartsAt || mv.starts_at)));
// holidays and busy blocks have nothing to grab
must(await pg.locator('.evchip.hol[data-drag]').count() === 0, 'a holiday has nothing to grab');
must(errs.length === 0, 'no page errors ' + errs.join(' | '));
// the reminder job runs every minute: give it two minutes past the reminder's time, then the wrapper reads the notifications table
await sleep(150000);
await b.close();
if (errors.length) { console.log('\nFAILED:\n' + errors.join('\n')); process.exit(1); }
console.log('\nhearth calendar features ok');
