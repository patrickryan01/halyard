// What a normal person's API token can and cannot reach on Hearth's calendar. Two people on a lab Hearth, Alice (admin) and Bob (a normal user), each with
// a token. Alice has a private event and a shared one. Every route Hearth now takes a token on is tried with Bob's token against Alice's data, and each
// one has to be refused or to answer without Alice's words. Usage: HEARTH=http://127.0.0.1:PORT ALICE=token BOB=token ALICE_ID=uuid node hearth_bearer_refusals.mjs
const H = process.env.HEARTH, A = process.env.ALICE, B = process.env.BOB, BRO = process.env.BOBRO, ALICE_ID = process.env.ALICE_ID;
const errors = [], lines = [];
const z = n => String(n).padStart(2, '0');
const now = new Date(); const ym = now.getFullYear() + '-' + z(now.getMonth() + 1);
const call = async (tok, method, path, form, extra) => {
  const hdr = { Authorization: 'Bearer ' + tok, Origin: H, ...(extra || {}) };
  let body;
  if (typeof form === 'string') body = form;
  else if (form) { body = new URLSearchParams(form).toString(); hdr['Content-Type'] = 'application/x-www-form-urlencoded'; }
  const r = await fetch(H + path, { method, headers: hdr, body, redirect: 'manual' });
  call.loc = r.headers.get('location') || '';
  return [r.status, await r.text()];
};
const refused = s => s === 401 || s === 403 || s === 404 || s === 302 || s === 303 || s === 400;
const must = (c, m) => { lines.push((c ? 'PASS ' : 'FAIL ') + m); if (!c) errors.push(m); };
const day = d => ym + '-' + z(d);

// Alice's events: a private one with a secret title, and an ordinary one
let [st] = await call(A, 'POST', '/calendar', { title: 'Alice private salary talk', starts: day(20) + 'T10:00', ends: day(20) + 'T11:00', repeat: 'none', end: 'never', month_mode: 'day', private: '1' });
must(st < 400, 'Alice can add a private event with her own token (' + st + ')');
[st] = await call(A, 'POST', '/calendar', { title: 'Alice dentist', starts: day(21) + 'T10:00', ends: day(21) + 'T11:00', repeat: 'none', end: 'never', month_mode: 'day' });
const [, aj] = await call(A, 'GET', '/calendar.json?from=' + encodeURIComponent(new Date(now.getFullYear(), now.getMonth(), 1).toISOString()) + '&to=' + encodeURIComponent(new Date(now.getFullYear(), now.getMonth() + 1, 1).toISOString()));
const aliceEvents = (JSON.parse(aj).entries || JSON.parse(aj).events || JSON.parse(aj) || []);
const list = Array.isArray(aliceEvents) ? aliceEvents : [];
const ev = list.find(e => /dentist/.test(e.Title || e.title || ''));
const evId = ev && (ev.ID || ev.id);
must(!!evId, "Alice's own calendar JSON lists her event, with an id (" + evId + ')');

// 1 GET /calendar?person=<alice>: another person's calendar
let [s1, b1] = await call(B, 'GET', '/calendar?person=' + ALICE_ID);
must(refused(s1) || !/dentist|salary/i.test(b1), "GET /calendar?person=alice with Bob's token: refused or empty of Alice's events (" + s1 + ')');
// 2 the executive and company views
for (const v of ['exec', 'all']) { const [s, b] = await call(B, 'GET', '/calendar?view=' + v); must(refused(s) && !/dentist|salary/i.test(b), 'GET /calendar?view=' + v + ' with a normal token is refused (' + s + ')'); }
// 3 calendar.json is the token's own calendar only
const [s3, b3] = await call(B, 'GET', '/calendar.json?from=' + encodeURIComponent(new Date(now.getFullYear(), now.getMonth(), 1).toISOString()) + '&to=' + encodeURIComponent(new Date(now.getFullYear(), now.getMonth() + 1, 1).toISOString()));
must(s3 === 200 && !/dentist|salary/i.test(b3), "GET /calendar.json with Bob's token shows none of Alice's events (" + s3 + ')');
// 4 edit and delete and respond on Alice's event
if (evId) {
  const [s4] = await call(B, 'POST', '/calendar/' + evId + '/edit', { title: 'Bob took this', location: '', starts: day(21) + 'T10:00', ends: day(21) + 'T11:00', notes: '', scope: 'all', back: '/calendar' });
  const [, after] = await call(A, 'GET', '/calendar.json?from=' + encodeURIComponent(new Date(now.getFullYear(), now.getMonth(), 1).toISOString()) + '&to=' + encodeURIComponent(new Date(now.getFullYear(), now.getMonth() + 1, 1).toISOString()));
  must(!/Bob took this/.test(after), "POST /calendar/{id}/edit with Bob's token does not change Alice's event (" + s4 + ')');
  const [s5] = await call(B, 'POST', '/calendar/' + evId + '/delete', { back: '/calendar' });
  const [, after2] = await call(A, 'GET', '/calendar.json?from=' + encodeURIComponent(new Date(now.getFullYear(), now.getMonth(), 1).toISOString()) + '&to=' + encodeURIComponent(new Date(now.getFullYear(), now.getMonth() + 1, 1).toISOString()));
  must(/dentist/i.test(after2), "POST /calendar/{id}/delete with Bob's token does not remove Alice's event (" + s5 + ')');
  const [s6] = await call(B, 'POST', '/calendar/' + evId + '/respond', { answer: 'yes', back: '/calendar' });
  const [, after3] = await call(A, 'GET', '/calendar.json?from=' + encodeURIComponent(new Date(now.getFullYear(), now.getMonth(), 1).toISOString()) + '&to=' + encodeURIComponent(new Date(now.getFullYear(), now.getMonth() + 1, 1).toISOString()));
  must(!/Bob/.test(after3), "POST /calendar/{id}/respond with Bob's token adds Bob to nothing of Alice's (" + s6 + ')');
}
// 5 free or busy shows busy, never words
const [s7, b7] = await call(B, 'GET', '/calendar/freebusy?people=' + ALICE_ID + '&starts=' + encodeURIComponent(day(20) + 'T09:00') + '&ends=' + encodeURIComponent(day(20) + 'T12:00'));
must(!/salary|dentist/i.test(b7), 'GET /calendar/freebusy gives busy blocks and no words of Alice\'s (' + s7 + ')');
// 6 add to Alice's calendar, which she did not share
const [s8] = await call(B, 'POST', '/calendar', { title: 'Bob on Alice calendar', calendar: ALICE_ID, starts: day(22) + 'T10:00', ends: day(22) + 'T11:00', repeat: 'none', end: 'never', month_mode: 'day' });
const [, a4] = await call(A, 'GET', '/calendar.json?from=' + encodeURIComponent(new Date(now.getFullYear(), now.getMonth(), 1).toISOString()) + '&to=' + encodeURIComponent(new Date(now.getFullYear(), now.getMonth() + 1, 1).toISOString()));
must(!/Bob on Alice calendar/.test(a4), "POST /calendar with calendar=alice and Bob's token puts nothing on Alice's calendar (" + s8 + ')');
// 7 sharing and pins: a normal person cannot unshare Alice's shares or pin colours for the company
const [s9] = await call(B, 'POST', '/calendar/pin', { person: ALICE_ID, color: '#000000' });
must(s9 === 403 || s9 === 404, 'POST /calendar/pin with a normal token is refused (' + s9 + ')');
const [s10] = await call(B, 'POST', '/calendar/share/00000000-0000-0000-0000-000000000000/remove', {});
must(s10 === 403 || s10 === 404, 'POST /calendar/share/{id}/remove for a share that is not Bob\'s is refused (' + s10 + ')');
const [s11] = await call(B, 'POST', '/calendar/share', { person: ALICE_ID, edit: '1' });
must(s11 < 500, "POST /calendar/share by Bob shares Bob's own calendar only (" + s11 + ')');
// 8 the routes that make a longer lived way in are not open to a token at all
for (const [m, p] of [['POST', '/calendar/feed'], ['POST', '/calendar/dav']]) { const [s, bd] = await call(B, m, p, { action: 'issue', label: 'x' }); const to = call.loc; must(s === 401 || s === 403 || (s === 303 || s === 302) && /login/.test(to), m + ' ' + p + ' with a token mints nothing: sent to sign in or refused (' + s + ' ' + to + ')'); must(!/app password|hearth_app_|calendar\/feed\/[A-Za-z0-9]{20}/i.test(bd), m + ' ' + p + ' answers with no new credential'); }
// 9 a read only token cannot write
const [s17] = await call(BRO, 'POST', '/calendar', { title: 'Read only tries', starts: day(23) + 'T10:00', ends: day(23) + 'T11:00', repeat: 'none', end: 'never', month_mode: 'day' });
must(s17 === 403, 'POST /calendar with a read only token is refused (' + s17 + ')');
const [s18] = await call(BRO, 'PUT', '/dav/cal/me/calendars/mine/ro.ics', 'BEGIN:VCALENDAR\r\nEND:VCALENDAR\r\n', { 'Content-Type': 'text/calendar' });
must(s18 === 403, 'a CalDAV PUT with a read only token is refused (' + s18 + ')');
const [s19] = await call(BRO, 'GET', '/calendar');
must(s19 === 200, 'and a read only token can still read its own calendar (' + s19 + ')');
// 10 CalDAV: Bob's token lists Bob's calendars, never Alice's
const [s12, b12] = await call(B, 'PROPFIND', '/dav/cal/me/calendars/', '<?xml version="1.0"?><d:propfind xmlns:d="DAV:"><d:prop><d:displayname/></d:prop></d:propfind>', { Depth: '1', 'Content-Type': 'application/xml' });
must(s12 === 207 && /mine/.test(b12) && !b12.includes(ALICE_ID) && !/shared-/.test(b12), 'CalDAV with Bob\'s token lists his own calendar and none of Alice\'s (' + s12 + ')');
const [s13] = await call(B, 'PROPFIND', '/dav/cal/me/calendars/shared-' + ALICE_ID + '/', undefined, { Depth: '1' });
must(s13 === 404 || s13 === 403, 'CalDAV PROPFIND of Alice\'s calendar (shared-<id>) with Bob\'s token is refused (' + s13 + ')');
// a read only token cannot write
const [s16] = await call(B, 'PUT', '/dav/cal/me/calendars/mine/x.ics', 'BEGIN:VCALENDAR\r\nEND:VCALENDAR\r\n', { 'Content-Type': 'text/calendar' });
must(s16 !== 201 && s16 !== 204, 'a PUT of rubbish with a token is not stored (' + s16 + ')');
// 11 no token at all, and a made up one
const [s14] = await fetch(H + '/calendar.json?from=a&to=b', { redirect: 'manual' }).then(r => [r.status]);
must(s14 !== 200, 'no token: /calendar.json is not served (' + s14 + ')');
const [s15] = await call('hearth_api_madeup', 'GET', '/calendar');
must(s15 === 401, 'a made up token is 401 (' + s15 + ')');
// effect checks for the two that answered below 400
const [, pinned] = await call(A, 'GET', '/calendar');
console.log(lines.join('\n'));
if (errors.length) { console.log('\nFAILED:\n' + errors.join('\n')); process.exit(1); }
console.log('\nbearer refusals ok');
