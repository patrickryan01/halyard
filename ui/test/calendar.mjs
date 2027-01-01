// The calendar: Mail, Calendar, Chat in the rail, month, week and day with made-up events, add, change and delete with the scope of a repeating
// event, the archive that keeps what was removed, import and export, and hiding Chat. Usage: node calendar.mjs DEMO_DAEMON (SHOTS=dir keeps screens)
const { chromium } = await import(process.env.PLAYWRIGHT || '/home/ryan/.local/share/mise/installs/playwright/latest/node_modules/playwright/index.mjs');
import { spawn } from 'node:child_process';
import { mkdtempSync } from 'node:fs';
import { tmpdir } from 'node:os';
import path from 'node:path';
import { idle } from './wait.mjs';

const dir = mkdtempSync(path.join(tmpdir(), 'ui-cal-'));
const demo = process.env.CAL_DEMO_ACCOUNTS || '3';
const p = spawn(process.argv[2], ['--data', dir, '--demo', demo], { env: { ...process.env, HALYARD_NO_KEYRING: '1', HALYARD_MCP_ADDR: '127.0.0.1:0', LANG: 'en_US.UTF-8' } });
let buf = '';
const url = await new Promise(r => p.stdout.on('data', d => { buf += d; const m = buf.match(/open (http:\/\/\S+)/); if (m) r(m[1]); }));
const b = await chromium.launch({ executablePath: process.env.CHROME });
const pg = await b.newPage({ viewport: { width: 1440, height: 900 } });
const errors = [];
const origin = new URL(url).origin;
pg.on('pageerror', e => errors.push('pageerror ' + e.message));
pg.on('request', r => { const u = r.url(); if (!u.startsWith(origin) && !u.startsWith('blob:') && !u.startsWith('data:')) errors.push('outside request ' + u); });
const must = (c, m) => { if (!c) errors.push('FAILED: ' + m); };
const shot = async n => { if (process.env.SHOTS) await pg.screenshot({ path: path.join(process.env.SHOTS, n + '.png') }); };
const z = n => String(n).padStart(2, '0');
const now = new Date();
const ym = now.getFullYear() + '-' + z(now.getMonth() + 1);
const day = d => ym + '-' + z(d);
const at = (d, hm) => ym + '-' + z(d) + 'T' + hm;
const tz = Intl.DateTimeFormat().resolvedOptions().timeZone;
// The drag steps need a Monday and the Tuesday after it, in the month the window shows. They used to take the 7th and the 8th, which are
// a Monday and a Tuesday in only some months, so the test failed in the others. The first Monday from the 3rd to the 9th exists in every month.
const monthOf = (y, m) => { for (let d = 3; d <= 9; d++) if (new Date(y, m, d).getDay() === 1) return d; };
// and every time is compared as the wall clock in this computer's zone, not as the UTC text the core answers with, so it holds in any zone
const local = iso => { const d = new Date(iso); return d.getFullYear() + '-' + z(d.getMonth() + 1) + '-' + z(d.getDate()) + 'T' + z(d.getHours()) + ':' + z(d.getMinutes()); };
const MONDAY = monthOf(now.getFullYear(), now.getMonth()), TUESDAY = MONDAY + 1;
// a quiet Tuesday two weeks on for the event added by hand, and the Wednesday after it to drag it to: the standup repeats on Mondays, Wednesdays and Fridays
// and the Tuesday of the three overlapping visits would push a chip into "more", where the test cannot find it
const QUIET = TUESDAY + 14, AFTER = QUIET + 1;
for (let y = 2024; y <= 2032; y++) for (let m = 0; m < 12; m++) { const d = monthOf(y, m); if (!(d >= 3 && d <= 9 && new Date(y, m, d).getDay() === 1 && new Date(y, m, d + 1).getDay() === 2)) errors.push('no Monday in ' + y + '-' + (m + 1)); }
const call = (path, body) => pg.evaluate(([a, c]) => api(a, c), [path, body]);

process.on('uncaughtException', e => { console.log(errors.join('\n')); console.log(String(e).slice(0, 400)); process.exit(1); });
await pg.goto(url); await pg.waitForSelector('.row'); await idle(pg);
const names = await pg.$$eval('#rail .railbtn', els => els.map(e => e.getAttribute('aria-label')));
must(names[0] === 'Mail' && names[1] === 'Calendar' && names[2] === 'Chat', 'the rail reads Mail, Calendar, Chat first, got ' + names.join(','));

// made-up events: a weekly meeting, an all-day shutdown, a day with three that overlap, one that runs three days
const mk = (o) => call('cal/event/save', Object.assign({ tz }, o));
await mk({ title: 'Line 3 standup', start: at(2, '09:00'), end: at(2, '09:30'), repeat: { freq: 'weekly', interval: 1, days: ['MO', 'WE', 'FR'] } });
await mk({ title: 'Plant shutdown', allDay: true, start: at(12, '00:00').slice(0, 10), end: at(12, '00:00').slice(0, 10) });
await mk({ title: 'Vendor visit: Northwind', start: at(TUESDAY, '10:00'), end: at(TUESDAY, '12:00'), place: 'Dock 2' });
await mk({ title: 'Safety walk', start: at(TUESDAY, '10:30'), end: at(TUESDAY, '11:30') });
await mk({ title: 'Quote review', start: at(TUESDAY, '11:00'), end: at(TUESDAY, '12:30') });
await mk({ title: 'Audit week', allDay: true, start: at(20, '00:00').slice(0, 10), end: at(22, '00:00').slice(0, 10) });
await mk({ title: 'Quarterly close', start: at(15, '14:00'), end: at(15, '15:00'), repeat: { freq: 'monthly', interval: 1 } });

await pg.click('#rail [data-tool=calendar]');
await pg.waitForSelector('[data-grid=month] .cev'); await idle(pg);
must((await pg.locator('#rail .railbtn.on').getAttribute('data-tool')) === 'calendar', 'Calendar is the open tool');
must(await pg.locator('[data-grid=month] .ccell').count() === 42, 'the month has six weeks');
must(await pg.locator('[data-grid=month] .cev', { hasText: 'Line 3 standup' }).count() >= 12, 'the weekly meeting repeats on its days');
must(await pg.locator('[data-cals] li').count() === 1, 'one calendar of the person\'s own exists with no server');
await shot('cal-month-light');
await pg.evaluate(() => document.documentElement.dataset.theme = 'dark'); await shot('cal-month-dark');
await pg.evaluate(() => document.documentElement.dataset.theme = 'light');

// week and day
await pg.click('button[data-view=week]'); await pg.waitForSelector('[data-grid=week]'); await idle(pg);
must(await pg.locator('[data-grid=week] .tcol').count() === 7, 'the week has seven days');
await shot('cal-week-light');
await pg.evaluate(() => document.documentElement.dataset.theme = 'dark'); await shot('cal-week-dark'); await pg.evaluate(() => document.documentElement.dataset.theme = 'light');
await pg.evaluate(([y, t]) => { H.calendar.state.date = new Date(+y.slice(0, 4), +y.slice(5, 7) - 1, t); H.calendar.reload(); }, [ym, TUESDAY]); await idle(pg);
await shot('cal-week-d8-light');

// drag, resize and the keyboard (the week of the first Tuesday: the Monday standup, the Tuesday visits)
const evs = async () => call('cal/events?from=' + encodeURIComponent(new Date(now.getFullYear(), now.getMonth(), 1).toISOString()) + '&to=' + encodeURIComponent(new Date(now.getFullYear(), now.getMonth() + 1, 1).toISOString()));
const one = async t => (await evs()).filter(o => o.title === t);
const mon = pg.locator('.tcol[data-day="' + day(MONDAY) + '"] .cev', { hasText: 'Line 3 standup' });
const mb = await mon.boundingBox(); const tue = await pg.locator('.tcol[data-day="' + day(TUESDAY) + '"]').boundingBox();
await pg.mouse.move(mb.x + 10, mb.y + 6); await pg.mouse.down(); await pg.mouse.move(tue.x + 30, mb.y + 6 + 48, { steps: 10 });
await shot('cal-drag-week'); await pg.mouse.up();
await pg.waitForSelector('.scope'); await shot('cal-drag-scope'); await pg.click('[data-go]'); await idle(pg);
let st1 = (await one('Line 3 standup')).filter(o => local(o.start).startsWith(day(MONDAY)) || local(o.start).startsWith(day(TUESDAY)));
must(st1.some(o => local(o.start).startsWith(day(TUESDAY)) && local(o.start).includes('T10:00')) && !st1.some(o => local(o.start).startsWith(day(MONDAY))), 'dragging one repeat to Tuesday an hour later moves only that one: ' + JSON.stringify(st1.map(o => o.start)));
await pg.click('#toasts button:has-text("Undo")'); await idle(pg);
st1 = (await one('Line 3 standup')).filter(o => local(o.start).startsWith(day(MONDAY)) || local(o.start).startsWith(day(TUESDAY)));
must(st1.some(o => local(o.start).startsWith(day(MONDAY)) && local(o.start).includes('T09:00')) && !st1.some(o => local(o.start).startsWith(day(TUESDAY))), 'Undo puts the repeat back: ' + JSON.stringify(st1.map(o => o.start)));
// resize: the safety walk's end goes an hour later
const walk = (await one('Safety walk'))[0]; const wend = walk.end;
const rz = await pg.locator('[data-resize="' + walk.key + '"]').boundingBox();
await pg.mouse.move(rz.x + rz.width / 2, rz.y + 3); await pg.mouse.down(); await pg.mouse.move(rz.x + rz.width / 2, rz.y + 3 + 48, { steps: 8 }); await pg.mouse.up(); await idle(pg);
const walk2 = (await one('Safety walk'))[0];
must(new Date(walk2.end) - new Date(wend) === 3600e3 && walk2.start === walk.start, 'stretching the bottom edge moves the end an hour and leaves the start: ' + walk.end + ' to ' + walk2.end);
// the keyboard does the same: shift and the arrow keys
const qr = (await one('Quote review'))[0];
await pg.locator('.tev [data-ev="' + qr.key + '"]').focus(); await pg.keyboard.press('Shift+ArrowDown'); await idle(pg);
const qr2 = (await one('Quote review'))[0];
must(new Date(qr2.start) - new Date(qr.start) === 15 * 60e3, 'Shift and the down arrow moves a quarter hour later: ' + qr.start + ' to ' + qr2.start);
await pg.waitForFunction(() => (document.getElementById('calannounce') || {}).textContent.includes('Moved Quote review'), null, { timeout: 3000 }).catch(() => {});
must((await pg.locator('#calannounce').textContent()).includes('Moved Quote review'), 'a screen reader is told what moved');
await pg.locator('.tev [data-ev]').filter({ hasText: 'Quote review' }).focus(); await pg.keyboard.press('Alt+Shift+ArrowDown'); await idle(pg);
const qr3 = (await one('Quote review'))[0];
must(new Date(qr3.end) - new Date(qr2.end) === 15 * 60e3 && qr3.start === qr2.start, 'Alt, Shift and the down arrow stretches the end a quarter hour');
// a holiday has no handle and cannot be dragged
must(await pg.locator('.cev.hol[data-edit]').count() === 0, 'holidays are not draggable');
await pg.click('button[data-view=day]'); await pg.waitForSelector('[data-grid=day]'); await idle(pg);
await shot('cal-day-light');
await pg.click('button[data-view=month]'); await idle(pg);

// add one by hand
await pg.click('[data-add]'); await pg.waitForSelector('[data-form]');
await pg.fill('[data-form] [name=title]', 'Calibrate the scale');
await pg.fill('[data-form] [name=start]', at(QUIET, '13:00')); await pg.fill('[data-form] [name=end]', at(QUIET, '14:00'));
await shot('cal-add');
await pg.click('[data-form] button[type=submit]'); await idle(pg);
must(await pg.locator('.cev', { hasText: 'Calibrate the scale' }).count() === 1, 'the new event is on the calendar');

// drag in the month: the new event goes to another day and keeps its time
await pg.click('button[data-view=month]'); await idle(pg);
const cb = await pg.locator('[data-grid=month] .cev', { hasText: 'Calibrate the scale' }).boundingBox(); const tb = await pg.locator('td[data-day="' + day(AFTER) + '"]').boundingBox();
await pg.mouse.move(cb.x + 10, cb.y + 6); await pg.mouse.down(); await pg.mouse.move(tb.x + 30, tb.y + 40, { steps: 10 }); await shot('cal-drag-month'); await pg.mouse.up(); await idle(pg);
must(await pg.locator('td[data-day="' + day(AFTER) + '"] .cev', { hasText: 'Calibrate the scale' }).count() === 1, 'dragging a month chip to another day moves the event');
const moved = (await call('cal/events?from=' + encodeURIComponent(new Date(now.getFullYear(), now.getMonth(), 1).toISOString()) + '&to=' + encodeURIComponent(new Date(now.getFullYear(), now.getMonth() + 1, 1).toISOString()))).find(o => o.title === 'Calibrate the scale');
must(local(moved.start).includes('T13:00'), 'it keeps its time of day: ' + moved.start);

// delete one repeat of the meeting: only that day goes
const before = await pg.locator('[data-grid=month] .cev', { hasText: 'Line 3 standup' }).count();
await pg.locator('[data-grid=month] .cev', { hasText: 'Line 3 standup' }).nth(3).click();
await pg.click('[data-del]'); await pg.waitForSelector('.scope');
await shot('cal-scope');
await pg.click('[data-go]'); await idle(pg);
must(await pg.locator('[data-grid=month] .cev', { hasText: 'Line 3 standup' }).count() === before - 1, 'removing "this event" takes one repeat');
// the whole series goes, and comes back from the archive
await pg.locator('[data-grid=month] .cev', { hasText: 'Line 3 standup' }).first().click();
await pg.click('[data-del]'); await pg.check('[name=sc][value=all]'); await pg.click('[data-go]'); await idle(pg);
must(await pg.locator('[data-grid=month] .cev', { hasText: 'Line 3 standup' }).count() === 0, 'removing all takes the series off');
await pg.click('[data-removed]'); await pg.waitForSelector('[data-back]');
must(await pg.locator('.dialog', { hasText: 'Line 3 standup' }).count() === 1, 'the removed series is in the archive');
await shot('cal-removed');
await pg.click('[data-back]'); await pg.click('.dialog [data-close]'); await idle(pg);
must(await pg.locator('[data-grid=month] .cev', { hasText: 'Line 3 standup' }).count() >= 1, 'putting it back returns it');

// export has the events
const ics = await pg.evaluate(async () => { const r = await fetch('/api/cal/export', { headers: TOKEN ? { 'X-Token': TOKEN } : {} }); return r.text(); });
must(/SUMMARY:Calibrate the scale/.test(ics) && /RRULE:FREQ=MONTHLY/.test(ics), 'the export carries the events and their repeat rules');

// hide chat: the button, the side entry and the badge go, and it stays hidden after a reload
await pg.click('#rail [data-tool=mail]'); await idle(pg);
must(await pg.locator('#chatnav').count() === 1, 'Chat is under the inbox before it is hidden');
await call('settings', { chatHidden: 'true' });
await pg.reload(); await pg.waitForSelector('.row'); await idle(pg);
must(await pg.locator('#rail [data-tool=chat]').count() === 0, 'a hidden Chat has no rail button');
must(await pg.locator('#chatnav').count() === 0, 'a hidden Chat has no entry under the inbox');
await shot('cal-chat-hidden');
await call('settings', { chatHidden: 'false' });

// narrow
await pg.setViewportSize({ width: 390, height: 800 });
await pg.reload(); await pg.waitForSelector('.row'); await idle(pg);
await pg.click('#rail [data-tool=calendar]'); await pg.waitForSelector('[data-grid=month] .cev'); await idle(pg);
await shot('cal-month-narrow');
must(await pg.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth + 1), 'the narrow month does not scroll sideways');
await pg.click('button[data-view=week]'); await idle(pg); await shot('cal-week-narrow');

if (process.env.SHOTS) {
  // every phrase the calendar and Files show, so the catalogs can be checked against what is really on the screen
  const grab = () => pg.evaluate(() => { const out = new Set(); const add = v => { v = (v || '').replace(/\s+/g, ' ').trim(); if (v.length > 1) out.add(v); };
    const w = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT); let n; while ((n = w.nextNode())) { if (n.parentElement && !n.parentElement.closest('script,style,[data-no-i18n]')) add(n.nodeValue); }
    document.querySelectorAll('[title],[placeholder],[aria-label]').forEach(e => ['title', 'placeholder', 'aria-label'].forEach(a => add(e.getAttribute(a)))); return [...out]; });
  const all = new Set();
  await pg.setViewportSize({ width: 1440, height: 900 }); await pg.reload(); await pg.waitForSelector('.row'); await idle(pg);
  await pg.click('#rail [data-tool=calendar]'); await pg.waitForSelector('[data-cal]'); await idle(pg);
  for (const v of ['month', 'week', 'day']) { await pg.click('button[data-view=' + v + ']'); await idle(pg); (await grab()).forEach(x => all.add(x)); }
  await pg.click('[data-add]'); await pg.waitForSelector('[data-form]'); (await grab()).forEach(x => all.add(x)); await pg.click('.dialog [data-close]');
  await pg.click('[data-removed]'); await pg.waitForSelector('.dialog'); (await grab()).forEach(x => all.add(x)); await pg.click('.dialog [data-close]');
  await pg.click('button[data-view=month]'); await idle(pg); await pg.locator('[data-grid=month] .cev').first().click(); await pg.waitForSelector('.evpop'); (await grab()).forEach(x => all.add(x)); await pg.click('.dialog [data-del]'); await pg.waitForSelector('.scope'); (await grab()).forEach(x => all.add(x)); await pg.click('.dialog [data-close]');
  await pg.click('[data-newcal]'); await pg.waitForSelector('.dialog'); (await grab()).forEach(x => all.add(x)); await pg.click('.dialog [data-close]');
  await pg.click('#rail [data-tool=files]'); await idle(pg); (await grab()).forEach(x => all.add(x));
  const { writeFileSync } = await import('node:fs'); writeFileSync(path.join(process.env.SHOTS, 'phrases.json'), JSON.stringify([...all]));
  // and again in German: what is still English there is a phrase no catalog carries
  await call('settings', { language: 'de' }); await pg.reload(); await pg.waitForSelector('.row'); await idle(pg);
  const de = new Set();
  await pg.click('#rail [data-tool=calendar]'); await pg.waitForSelector('[data-cal]'); await idle(pg); (await grab()).forEach(x => de.add(x));
  await pg.click('[data-add]'); await pg.waitForSelector('[data-form]'); (await grab()).forEach(x => de.add(x)); await pg.click('.dialog [data-close]');
  await pg.click('[data-removed]'); await pg.waitForSelector('.dialog'); (await grab()).forEach(x => de.add(x)); await pg.click('.dialog [data-close]');
  await pg.click('#rail [data-tool=files]'); await idle(pg); (await grab()).forEach(x => de.add(x));
  writeFileSync(path.join(process.env.SHOTS, 'phrases-de.json'), JSON.stringify([...de]));
  await call('settings', { language: 'auto' });
}
await b.close(); p.kill();
if (errors.length) { console.log(errors.join('\n')); process.exit(1); }
console.log('calendar ok');
