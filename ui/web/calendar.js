// The calendar: month, week and day, a mini month and a list of calendars on the left, the day's list on the right. It is Hearth's calendar
// drawn the same way (the same views, the same add and change box, the same repeat controls and scopes for a repeating event), and it
// works with nothing else: the events are kept on this computer, and a calendar a server holds (Hearth, CalDAV) is one more entry in the list.
// Times are shown in the person's own time zone.
(function () {
  const ICON = '<svg viewBox="0 0 24 24"><path d="M19 4h-1V2h-2v2H8V2H6v2H5a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h14a2 2 0 0 0 2-2V6a2 2 0 0 0-2-2zm0 16H5V10h14v10zm0-12H5V6h14v2z"/></svg>';
  const HOUR_PX = 48, DAY = 1440, MORE = 3;
  // month and weekday names come from the browser in the app's own language, so no catalog has to carry them
  const loc = () => (window.H && H.i18n && H.i18n.locale) || undefined;
  const MONTHS = new Proxy([], { get: (_, i) => (/^\d+$/.test(i) ? new Date(2021, +i, 1).toLocaleDateString(loc(), { month: 'long' }) : i === 'length' ? 12 : i === 'map' ? fn => Array.from({ length: 12 }, (_, k) => fn(new Date(2021, k, 1).toLocaleDateString(loc(), { month: 'long' }), k)) : undefined) });
  const DOW = new Proxy([], { get: (_, i) => (/^\d+$/.test(i) ? new Date(2021, 0, 3 + +i).toLocaleDateString(loc(), { weekday: 'short' }) : i === 'map' ? fn => Array.from({ length: 7 }, (_, k) => fn(new Date(2021, 0, 3 + k).toLocaleDateString(loc(), { weekday: 'short' }), k)) : undefined) });
  const OSTZ = (() => { try { return Intl.DateTimeFormat().resolvedOptions().timeZone || ''; } catch (e) { return ''; } })();
  // the zone every time is read and shown in: the person's own zone from Hearth when Hearth is connected and has one, this computer's zone otherwise
  let TZ = OSTZ;
  // a name the browser does not know (the core sends "" when it has none) is this computer's own zone, and never throws
  const goodZone = n => { if (!n || typeof n !== 'string') return false; try { new Intl.DateTimeFormat('en-US', { timeZone: n }); return true; } catch (e) { return false; } };
  // A Date whose local fields read as the time in TZ, so the grids keep using getHours and the rest; instantOf turns one back into the moment it names.
  const partsOf = (ms, zone) => { const p = {}; for (const x of new Intl.DateTimeFormat('en-US', { timeZone: zone, hourCycle: 'h23', year: 'numeric', month: 'numeric', day: 'numeric', hour: 'numeric', minute: 'numeric', second: 'numeric' }).formatToParts(new Date(ms))) p[x.type] = +x.value; return p; };
  const wallOf = ms => { if (!TZ || TZ === OSTZ) return new Date(ms); const p = partsOf(ms, TZ); return new Date(p.year, p.month - 1, p.day, p.hour, p.minute, p.second); };
  const instantOf = w => {
    if (!TZ || TZ === OSTZ) return new Date(w.getTime());
    const want = Date.UTC(w.getFullYear(), w.getMonth(), w.getDate(), w.getHours(), w.getMinutes(), w.getSeconds());
    let guess = want;
    for (let i = 0; i < 3; i++) { const p = partsOf(guess, TZ); const got = Date.UTC(p.year, p.month - 1, p.day, p.hour, p.minute, p.second); if (got === want) break; guess -= got - want; }
    return new Date(guess);
  };
  const now = () => wallOf(Date.now());
  const z = n => String(n).padStart(2, '0');
  const ymd = d => d.getFullYear() + '-' + z(d.getMonth() + 1) + '-' + z(d.getDate());
  const ymdhm = d => ymd(d) + 'T' + z(d.getHours()) + ':' + z(d.getMinutes());
  const day0 = d => new Date(d.getFullYear(), d.getMonth(), d.getDate());
  const addDays = (d, n) => { const x = new Date(d.getFullYear(), d.getMonth(), d.getDate() + n, d.getHours(), d.getMinutes()); return x; };
  const parseYmd = s => { const [y, m, d] = s.split('-').map(Number); return new Date(y, m - 1, d); };
  // an all-day event is a date, not an instant: its text is read as the date it names, never through the zone
  const allDayDate = s => { const m = /^(\d{4})-(\d{2})-(\d{2})/.exec(s); return new Date(+m[1], +m[2] - 1, +m[3]); };
  const short = d => { const h = d.getHours(), m = d.getMinutes(); return (h % 12 || 12) + (m ? ':' + z(m) : '') + (h < 12 ? 'a' : 'p'); };
  const clock = d => d.toLocaleTimeString(loc(), { hour: 'numeric', minute: '2-digit' });
  const fullDate = d => d.toLocaleDateString(loc(), { weekday: 'long', year: 'numeric', month: 'long', day: 'numeric' });

  const st = { view: 'month', date: day0(now()), cals: [], occ: [], side: true, agenda: true, hearth: false, err: '', where: 'halyard' };
  try { const v = localStorage.getItem('halyard.cal.view'); if (/^(month|week|day)$/.test(v)) st.view = v; st.side = localStorage.getItem('halyard.cal.side') !== '0'; const ag = localStorage.getItem('halyard.cal.agenda'); st.agenda = ag === null ? window.innerWidth >= 1700 : ag === '1'; } catch (e) { /* storage may be off */ }
  if (window.innerWidth < 900) { st.side = false; st.agenda = false; }
  const overlay = () => window.innerWidth > 1100 && window.innerWidth < 1700;
  let root = null;

  // ---- the occurrences, read from what the core sent
  const norm = o => {
    const allDay = !!o.allDay;
    let s, e;
    if (allDay) { s = allDayDate(o.start); e = allDayDate(o.end); } else { s = wallOf(new Date(o.start).getTime()); e = wallOf(new Date(o.end).getTime()); }
    return Object.assign({}, o, { s, e, allDay, multi: allDay ? (e - s) > 24 * 3600e3 : ymd(s) !== ymd(new Date(e - 1)) && e > s });
  };
  const colorOf = o => { const c = st.cals.find(x => x.id === o.calendar); return (c && c.color) || 'var(--accent)'; };
  // the minutes of a day an occurrence covers, for the hour grid
  const span = (o, d) => {
    const ds = d.getTime(), de = addDays(d, 1).getTime();
    const s = Math.max(o.s.getTime(), ds), e = Math.min(o.e.getTime(), de);
    let a = Math.round((s - ds) / 60000), b = Math.round((e - ds) / 60000);
    if (b <= a) b = Math.min(DAY, a + 30);
    return { start: a, end: b };
  };
  const onDay = (o, d) => { const ds = d.getTime(), de = addDays(d, 1).getTime(); return o.s.getTime() < de && (o.e.getTime() > ds || (o.e.getTime() === o.s.getTime() && o.s.getTime() >= ds)); };
  const stripEv = o => o.allDay || o.multi;
  // overlapping events share the width of the day, each cluster equally
  function place(list, d) {
    const items = list.filter(o => !stripEv(o)).map(o => Object.assign({ o }, span(o, d), { col: 0, cols: 1 })).sort((a, b) => a.start - b.start || b.end - a.end);
    let cluster = [], end = -1;
    const close = () => { const n = cluster.reduce((m, i) => Math.max(m, i.col + 1), 1); cluster.forEach(i => { i.cols = n; }); cluster = []; };
    for (const it of items) {
      if (cluster.length && it.start >= end) { close(); end = -1; }
      const taken = new Set(cluster.filter(c => c.end > it.start).map(c => c.col));
      let col = 0; while (taken.has(col)) col++;
      it.col = col; cluster.push(it); end = Math.max(end, it.end);
    }
    close();
    return items;
  }

  // ---- what the grid shows
  function range() {
    const d = st.date;
    if (st.view === 'month') { const first = new Date(d.getFullYear(), d.getMonth(), 1); const from = addDays(first, -first.getDay()); return [from, addDays(from, 42)]; }
    if (st.view === 'week') { const from = addDays(day0(d), -d.getDay()); return [from, addDays(from, 7)]; }
    return [day0(d), addDays(day0(d), 1)];
  }
  const heading = () => {
    const d = st.date;
    if (st.view === 'month') return MONTHS[d.getMonth()] + ' ' + d.getFullYear();
    if (st.view === 'day') return fullDate(d);
    const [a, b] = range(), l = addDays(b, -1);
    const fmtD = d => d.toLocaleDateString(loc(), { month: 'short', day: 'numeric' });
    return t('{x} to {y}', { x: fmtD(a), y: fmtD(l) }) + ', ' + l.getFullYear();
  };
  async function load() {
    try {
      const s = await api('cal/state'); st.cals = s.calendars || []; st.hearth = !!s.hearth;
      // tell the core which zone this computer is in (it passes it to Hearth once, when the person has none there), and follow the zone it answers with
      if (OSTZ && !st.zoneSent) { st.zoneSent = true; try { const zs = await api('cal/zone', { device: OSTZ }); if (zs && zs.zone) s.zone = zs; } catch (e) { /* an older core has no zone */ } }
      const zone = s.zone && goodZone(s.zone.zone) ? s.zone.zone : OSTZ;
      if (zone && zone !== TZ) { TZ = zone; st.date = day0(now()); }
      const [a, b] = range();
      // the mini month and the day list need the whole month around the picked day
      const lo = new Date(Math.min(a, new Date(st.date.getFullYear(), st.date.getMonth(), 1) - 7 * 864e5)), hi = new Date(Math.max(b, new Date(st.date.getFullYear(), st.date.getMonth() + 1, 1).getTime() + 7 * 864e5));
      st.occ = (await api('cal/events?from=' + encodeURIComponent(instantOf(lo).toISOString()) + '&to=' + encodeURIComponent(instantOf(hi).toISOString()))).map(norm);
      st.err = '';
    } catch (e) { st.err = e.message; }
    draw();
  }

  // ---- drawing
  // an event can be moved or stretched where the person may change it: not a holiday, and not on a calendar a colleague shared read only
  const editable = o => { if (o.holiday) return false; const c = st.cals.find(x => x.id === o.calendar); return !(c && /\/shared-/.test(c.remote || '')); };
  function chip(o, ctx) {
    const t = !o.allDay && !o.multi ? short(o.s) + ' ' : '';
    return '<button type="button" class="cev' + (o.allDay || o.multi ? ' all' : '') + (o.holiday ? ' hol' : '') + '" data-ev="' + esc(o.key) + '" data-at="' + o.s.getTime() + '" style="--c:' + esc(colorOf(o)) + '" title="' + esc(o.title) + '" aria-label="' + esc(o.title + ', ' + when(o)) + '"' + (editable(o) ? ' data-edit="1" aria-keyshortcuts="Shift+ArrowUp Shift+ArrowDown Shift+ArrowLeft Shift+ArrowRight Alt+Shift+ArrowUp Alt+Shift+ArrowDown"' : '') + '>' + (t ? '<b>' + esc(t) + '</b>' : '') + esc(o.title) + '</button>';
  }
  const when = o => o.allDay ? 'all day' : clock(o.s) + ' to ' + clock(o.e);
  function monthGrid() {
    const [from] = range();
    const today = ymd(now());
    let h = '<table class="cgrid" data-grid="month"><thead><tr>' + DOW.map(d => '<th>' + d + '</th>').join('') + '</tr></thead><tbody>';
    for (let w = 0; w < 6; w++) {
      h += '<tr>';
      for (let i = 0; i < 7; i++) {
        const d = addDays(from, w * 7 + i), k = ymd(d);
        const list = st.occ.filter(o => onDay(o, d)).sort((a, b) => (stripEv(b) - stripEv(a)) || a.s - b.s);
        h += '<td class="ccell' + (d.getMonth() !== st.date.getMonth() ? ' other' : '') + (k === today ? ' today' : '') + (k === ymd(st.date) ? ' picked' : '') + '" data-day="' + k + '">' +
          '<a href="#" class="cnum" data-goday="' + k + '" aria-label="' + esc(fullDate(d)) + '">' + d.getDate() + '</a>' +
          list.slice(0, MORE).map(o => chip(o)).join('') + (list.length > MORE ? '<a href="#" class="cmore" data-goday="' + k + '">+' + (list.length - MORE) + ' more</a>' : '') + '</td>';
      }
      h += '</tr>';
    }
    return h + '</tbody></table>';
  }
  function hourGrid() {
    const [from] = range(), n = st.view === 'week' ? 7 : 1, today = ymd(now());
    const days = Array.from({ length: n }, (_, i) => addDays(from, i));
    let h = '<div class="tscroll" tabindex="0" aria-label="Hours"><div class="tgrid" data-grid="' + st.view + '" style="--n:' + n + '"><div class="tcorner"></div>';
    for (const d of days) h += '<a href="#" class="thead' + (ymd(d) === today ? ' on' : '') + '" data-goday="' + ymd(d) + '"><span class="muted">' + DOW[d.getDay()] + '</span> <b>' + d.getDate() + '</b></a>';
    h += '<div class="tlabel">all day</div>';
    for (const d of days) h += '<div class="tallday">' + st.occ.filter(o => onDay(o, d) && stripEv(o)).map(o => chip(o)).join('') + '</div>';
    h += '<div class="thours">' + Array.from({ length: 24 }, (_, i) => '<span style="height:' + HOUR_PX + 'px">' + (i === 0 ? '' : i < 12 ? i + ' AM' : i === 12 ? '12 PM' : (i - 12) + ' PM') + '</span>').join('') + '</div>';
    for (const d of days) {
      h += '<div class="tcol' + (ymd(d) === today ? ' on' : '') + '" data-day="' + ymd(d) + '" style="height:' + (24 * HOUR_PX) + 'px">';
      for (const p of place(st.occ.filter(o => onDay(o, d)), d)) {
        const top = p.start / 60 * HOUR_PX, hgt = Math.max((p.end - p.start) / 60 * HOUR_PX, HOUR_PX / 2);
        h += '<div class="tev' + (hgt < 40 ? ' short' : '') + '" style="top:' + top + 'px;height:' + hgt + 'px;left:' + (p.col * 100 / p.cols) + '%;width:calc(' + (100 / p.cols) + '% - 2px)">' + chip(p.o) + (editable(p.o) ? '<span class="tresize" data-resize="' + esc(p.o.key) + '" aria-hidden="true" title="Drag to change the end"></span>' : '') + '</div>';
      }
      h += '</div>';
    }
    return h + '</div></div>';
  }
  function mini() {
    const d = st.date, first = new Date(d.getFullYear(), d.getMonth(), 1), from = addDays(first, -first.getDay()), today = ymd(now());
    const [ra, rb] = range();
    let h = '<div class="mini"><div class="minihead"><b>' + MONTHS[d.getMonth()] + ' ' + d.getFullYear() + '</b><span><button class="iconbtn" data-mini="-1" aria-label="Previous month">&lsaquo;</button><button class="iconbtn" data-mini="1" aria-label="Next month">&rsaquo;</button></span></div><div class="minigrid">';
    h += ['S', 'M', 'T', 'W', 'T', 'F', 'S'].map(x => '<span class="mname">' + x + '</span>').join('');
    for (let i = 0; i < 42; i++) {
      const x = addDays(from, i), k = ymd(x);
      h += '<button class="mday' + (x.getMonth() !== d.getMonth() ? ' other' : '') + (k === today ? ' today' : '') + (k === ymd(d) ? ' picked' : '') + (x >= ra && x < rb && st.view !== 'month' ? ' infocus' : '') + '" data-goday="' + k + '" aria-label="' + esc(fullDate(x)) + '"' + (k === ymd(d) ? ' aria-current="date"' : '') + '>' + x.getDate() + '</button>';
    }
    return h + '</div></div>';
  }
  function side() {
    const row = c => '<li><input type="color" class="swatch" value="' + esc(/^#/.test(c.color) ? c.color : '#4f8df7') + '" data-color="' + esc(c.id) + '" aria-label="' + esc('Colour of ' + c.name) + '" title="Change colour">' +
      '<label class="key" title="' + esc(c.name) + '"><input type="checkbox" data-show="' + esc(c.id) + '"' + (c.hidden ? '' : ' checked') + ' style="accent-color:' + esc(c.color) + '"> <span class="nm">' + esc(c.name) + '</span>' +
      (c.source === 'hearth' || c.source === 'dav' ? ' <span class="tag">' + esc(c.source === 'hearth' ? 'Hearth' : 'Server') + '</span>' : '') + '</label></li>';
    const isOther = c => c.source === 'holiday' || /\/shared-/.test(c.remote || ''), mine = st.cals.filter(c => !isOther(c)), other = st.cals.filter(isOther);
    return mini() + '<h2 class="listhead">My calendars</h2><ul class="callist" data-cals>' + mine.map(row).join('') + '</ul>' +
      (other.length ? '<h2 class="listhead">Other calendars</h2><ul class="callist" data-other>' + other.map(row).join('') + '</ul>' : '') +
      '<div class="calact"><button class="btn small" data-newcal>New calendar</button> <button class="btn small" data-import>Import .ics</button> <button class="btn small" data-export>Export .ics</button> <button class="btn small" data-removed>Removed events</button></div><input type="file" accept=".ics,text/calendar" hidden data-icsfile>';
  }
  function agenda() {
    const d = st.date, list = st.occ.filter(o => onDay(o, d)).sort((a, b) => (stripEv(b) - stripEv(a)) || a.s - b.s);
    return '<h2>' + esc(fullDate(d)) + (overlay() ? '<button class="iconbtn closeday" data-agendatoggle aria-label="Close the day list">&times;</button>' : '') + '</h2><ul class="agenda">' + (list.length ? list.map(o => '<li style="--c:' + esc(colorOf(o)) + '"><span class="when muted">' + esc(when(o)) + '</span>' + chip(o) + '</li>').join('') : '<li class="muted">Nothing on this day.</li>') + '</ul>';
  }
  // With Hearth connected, its own calendar page is one click away: guests, find a time, sharing and the executive views are Hearth's service
  async function drawHearth() {
    root.innerHTML = '<div class="calwrap"><header class="calbar"><h1>Calendar</h1>' + whereSwitch() + '</header><div class="hearthcal"><p class="muted">Opening Hearth\'s calendar...</p></div></div>';
    const host = $('.hearthcal', root);
    try {
      const r = await api('hearth/calendar');
      if (!r.connected) { st.where = 'halyard'; return draw(); }
      host.innerHTML = '';
      const f = document.createElement('iframe'); f.className = 'edframe'; f.title = "Hearth's calendar"; f.src = r.frame;
      f.setAttribute('allow', 'clipboard-read; clipboard-write; fullscreen'); host.append(f);
    } catch (e) { host.innerHTML = '<p class="ferr" role="alert">' + esc(e.message) + '</p>'; }
  }
  const whereSwitch = () => st.hearth ? '<span class="views" role="group" aria-label="Which calendar"><button class="tab' + (st.where === 'halyard' ? ' on' : '') + '" data-where="halyard" aria-pressed="' + (st.where === 'halyard') + '">This app</button><button class="tab' + (st.where === 'hearth' ? ' on' : '') + '" data-where="hearth" aria-pressed="' + (st.where === 'hearth') + '">Hearth</button></span>' : '';
  function draw() {
    if (!root) return;
    if (st.where === 'hearth' && st.hearth) return drawHearth();
    const keepScroll = $('.tscroll', root) ? $('.tscroll', root).scrollTop : null;
    root.innerHTML = '<div class="sr" role="status" aria-live="polite" id="calannounce"></div><div class="calwrap' + (st.side ? '' : ' noside') + (st.agenda ? '' : ' noagenda') + (overlay() ? ' over' : '') + '" data-cal data-view="' + st.view + '">' +
      '<header class="calbar"><button class="iconbtn" data-side aria-label="Show or hide the calendar list" aria-expanded="' + st.side + '">&#9776;</button><h1>Calendar</h1>' + whereSwitch() +
      '<button class="flink todaylink" data-today>Today</button><span class="stepper"><button class="iconbtn" data-step="-1" aria-label="Previous ' + st.view + '">&lsaquo;</button><button class="iconbtn" data-step="1" aria-label="Next ' + st.view + '">&rsaquo;</button></span>' +
      '<span class="pickmy"><select data-pickm aria-label="Month">' + MONTHS.map((m, i) => '<option value="' + i + '"' + (i === st.date.getMonth() ? ' selected' : '') + '>' + m + '</option>').join('') + '</select><select data-picky aria-label="Year">' + Array.from({ length: 21 }, (_, i) => st.date.getFullYear() - 10 + i).map(y => '<option' + (y === st.date.getFullYear() ? ' selected' : '') + '>' + y + '</option>').join('') + '</select></span>' +
      '<span class="when" data-heading aria-live="polite">' + esc(heading()) + '</span>' +
      '<span class="views" role="group" aria-label="View">' + ['month', 'week', 'day'].map(v => '<button class="tab' + (st.view === v ? ' on' : '') + '" data-view="' + v + '" aria-pressed="' + (st.view === v) + '">' + v[0].toUpperCase() + v.slice(1) + '</button>').join('') + '</span>' +
      '<button class="iconbtn" data-agendatoggle aria-label="Show or hide the day list" aria-expanded="' + st.agenda + '">&#9636;</button><button class="plusbtn" data-add title="Add an event (c)" aria-label="Add event">+</button></header>' +
      (st.err ? '<div class="banner err">' + esc(st.err) + '</div>' : '') +
      '<div class="calgrid"><aside class="calside" aria-label="Calendars"' + (st.side ? '' : ' hidden') + '>' + side() + '</aside><div class="calmain">' + (st.view === 'month' ? monthGrid() : hourGrid()) + '</div><aside class="calagenda" aria-label="The day"' + (st.agenda ? '' : ' hidden') + '>' + agenda() + '</aside></div></div>';
    const sc = $('.tscroll', root);
    if (sc) { sc.scrollTop = keepScroll != null ? keepScroll : 7 * HOUR_PX; const on = $('.thead.on', sc); if (on && window.innerWidth <= 700) sc.scrollLeft = Math.max(0, on.offsetLeft - 3.2 * 16); }
  }

  // ---- changes
  const setDate = d => { st.date = d; load(); };
  const step = n => { const d = st.date; setDate(st.view === 'month' ? new Date(d.getFullYear(), d.getMonth() + n, 1) : addDays(d, n * (st.view === 'week' ? 7 : 1))); };
  const find = key => st.occ.find(o => o.key === key);
  const saveBool = (k, v) => { try { localStorage.setItem(k, v ? '1' : '0'); } catch (e) { /* storage may be off */ } };

  function eventDialog(o, startAt) {
    const edit = !!o, rep = edit && !!o.repeats;
    const cal = edit ? o.calendar : ((st.cals.find(c => !c.hidden && (!c.source || c.source === 'local')) || st.cals[0] || {}).id);
    const s0 = edit ? o.s : (startAt || new Date(day0(st.date).getTime() + 9 * 3600e3)), e0 = edit ? o.e : new Date(s0.getTime() + 3600e3);
    const allDay = edit && o.allDay;
    const dateVal = d => ymd(d), dtVal = d => ymdhm(d);
    const lastDay = allDay ? addDays(o.e, -1) : e0;
    const el = dialog('<h2>' + (edit ? 'Change event' : 'Add event') + '</h2><form class="stack addform" data-form>' +
      '<input name="title" required placeholder="Add title" aria-label="Title" class="bigtitle" value="' + esc(edit ? o.title : '') + '">' +
      '<div class="crow wrap"><input name="start" type="' + (allDay ? 'date' : 'datetime-local') + '" required aria-label="From" value="' + esc(allDay ? dateVal(s0) : dtVal(s0)) + '"> <span class="muted">to</span> <input name="end" type="' + (allDay ? 'date' : 'datetime-local') + '" aria-label="To" value="' + esc(allDay ? dateVal(lastDay) : dtVal(e0)) + '"> <label class="key"><input type="checkbox" name="allDay"' + (allDay ? ' checked' : '') + '> All day</label></div>' +
      '<p class="muted small">' + esc(TZ ? t('Times are in your time zone ({x}).', { x: TZ }) : t('Times are in your time zone.')) + '</p>' +
      '<div class="crow wrap"><label for="rp">Repeat</label><select id="rp" name="freq" aria-label="Repeat">' + [['none', 'Does not repeat'], ['daily', 'Daily'], ['weekdays', 'Every weekday'], ['weekly', 'Weekly'], ['monthly', 'Monthly'], ['yearly', 'Yearly']].map(x => '<option value="' + x[0] + '">' + x[1] + '</option>').join('') + '</select> <label for="ri">every</label><input id="ri" name="interval" type="number" min="1" max="999" value="1" style="width:4.5rem" aria-label="Every how many"></div>' +
      '<details class="small"><summary class="muted">Custom repeat</summary><div class="crow wrap"><span class="muted small">Weekly on</span>' + ['SU', 'MO', 'TU', 'WE', 'TH', 'FR', 'SA'].map(x => '<label class="key"><input type="checkbox" name="days" value="' + x + '"> ' + x + '</label>').join('') +
      '<select name="monthMode" aria-label="Monthly on"><option value="day">Monthly on the same date</option><option value="weekday">Monthly on the same weekday</option></select></div>' +
      '<div class="crow wrap"><label for="re">Ends</label><select id="re" name="rend" aria-label="Ends"><option value="never">Never</option><option value="on">On a day</option><option value="after">After a number of times</option></select><input name="until" type="date" aria-label="Last day"><input name="count" type="number" min="1" max="1000" placeholder="Times" style="width:6rem" aria-label="How many times"></div></details>' +
      '<input name="place" placeholder="Add location" aria-label="Where" value="' + esc(edit ? o.place || '' : '') + '"><textarea name="notes" placeholder="' + esc(t('Add description')) + '" aria-label="Notes" rows="3">' + esc(edit ? o.notes || '' : '') + '</textarea>' +
      '<input name="guests" placeholder="Add guests (email addresses, separated by commas)" aria-label="Guests" value="' + esc(edit && o.attendees ? o.attendees.map(g => g.email).join(', ') : '') + '">' +
      ((S.data && S.data.accounts && S.data.accounts.length > 1) ? '<div class="crow wrap"><label for="gf">Send invitations from</label><select id="gf" name="from">' + S.data.accounts.map(a => '<option value="' + esc(a.id) + '">' + esc(a.email) + '</option>').join('') + '</select></div>' : '') +
      '<div class="crow wrap"><label for="rm">Reminder</label><select id="rm" name="reminder" aria-label="Reminder">' + [[-1, 'None'], [0, 'When it starts'], [5, '5 minutes before'], [10, '10 minutes before'], [15, '15 minutes before'], [30, '30 minutes before'], [60, '1 hour before'], [1440, '1 day before']].map(x => '<option value="' + x[0] + '"' + (x[0] === (edit ? (o.reminders && o.reminders.length ? o.reminders[0] : -1) : (allDay ? -1 : 10)) ? ' selected' : '') + '>' + x[1] + '</option>').join('') + '</select></div>' +
      '<div class="crow wrap"><label for="cl">Calendar</label><select id="cl" name="calendar">' + st.cals.filter(c => c.source !== 'holiday').map(c => '<option value="' + esc(c.id) + '"' + (c.id === cal ? ' selected' : '') + '>' + esc(c.name) + '</option>').join('') + '</select></div>' +
      (rep ? '<fieldset class="scope"><legend class="muted small">Change</legend><label><input type="radio" name="scope" value="this" checked> This event</label> <label><input type="radio" name="scope" value="following"> This and following events</label> <label><input type="radio" name="scope" value="all"> All events</label></fieldset>' : '') +
      '<div class="btns"><button type="button" class="btn" data-close>Cancel</button><button class="btn primary" type="submit">Save</button></div></form>', d => {
      const f = $('[data-form]', d);
      // the repeat is read back from the event's own words, so changing a repeating event shows how it repeats now
      if (rep && o.rule) readRule(f, o.rule);
      const typeOf = () => { const ad = f.allDay.checked; for (const n of ['start', 'end']) { const was = f[n].value; f[n].type = ad ? 'date' : 'datetime-local'; f[n].value = was ? (ad ? was.slice(0, 10) : (was.length === 10 ? was + 'T' + (n === 'start' ? '09:00' : '10:00') : was)) : ''; } };
      f.allDay.onchange = typeOf;
      f.onsubmit = async ev => {
        ev.preventDefault();
        const body = { key: edit ? o.key : '', scope: rep ? (f.elements.scope.value || 'this') : '', calendar: f.elements.calendar.value, title: f.elements.title.value, notes: f.elements.notes.value, place: f.elements.place.value,
          start: f.start.value, end: f.end.value, allDay: f.allDay.checked, tz: TZ,
          reminders: +f.elements.reminder.value < 0 ? [] : [+f.elements.reminder.value], guests: guestList(f.elements.guests.value, edit ? o.attendees : []), from: f.elements.from ? f.elements.from.value : '', repeat: { freq: f.freq.value, interval: +f.interval.value || 1, days: $$('[name=days]:checked', f).map(x => x.value), monthMode: f.monthMode.value, end: f.rend.value, until: f.until.value, count: +f.count.value || 0 } };
        try { await api('cal/event/save', body); d.remove(); toast(edit ? 'Saved' : 'Event added'); await load(); } catch (e) { toast(e.message, { err: true }); }
      };
      setTimeout(() => f.elements.title.focus(), 0);
    });
    return el;
  }
  // the repeat controls from a rule such as FREQ=WEEKLY;BYDAY=MO,WE;COUNT=4
  function readRule(f, rule) {
    const p = {}; rule.split(';').forEach(x => { const i = x.indexOf('='); if (i > 0) p[x.slice(0, i)] = x.slice(i + 1); });
    const by = p.BYDAY || '';
    f.interval.value = p.INTERVAL || 1;
    if (p.FREQ === 'WEEKLY' && by === 'MO,TU,WE,TH,FR') f.freq.value = 'weekdays';
    else f.freq.value = { DAILY: 'daily', WEEKLY: 'weekly', MONTHLY: 'monthly', YEARLY: 'yearly' }[p.FREQ] || 'none';
    if (p.FREQ === 'WEEKLY') by.split(',').forEach(x => { const c = $('[name=days][value=' + x + ']', f); if (c) c.checked = true; });
    if (p.FREQ === 'MONTHLY' && /\d[A-Z]{2}$/.test(by)) f.monthMode.value = 'weekday';
    if (p.COUNT) { f.rend.value = 'after'; f.count.value = p.COUNT; } else if (p.UNTIL) { f.rend.value = 'on'; const u = p.UNTIL; f.until.value = u.slice(0, 4) + '-' + u.slice(4, 6) + '-' + u.slice(6, 8); }
  }

  // the guests box: addresses, and the answers and names guests already gave stay with them
  function guestList(text, had) {
    const old = {}; (had || []).forEach(g => { old[g.email.toLowerCase()] = g; });
    return String(text || '').split(/[,;\s]+/).filter(x => /^[^@\s]+@[^@\s]+\.[^@\s]+$/.test(x)).map(x => old[x.toLowerCase()] || { email: x });
  }
  function scopeDialog(title, verb, fn) {
    dialog('<h2>' + esc(title) + '</h2><fieldset class="scope"><label><input type="radio" name="sc" value="this" checked> This event</label><br><label><input type="radio" name="sc" value="following"> This and following events</label><br><label><input type="radio" name="sc" value="all"> All events</label></fieldset><div class="btns"><button class="btn" data-close>Cancel</button><button class="btn primary" data-go>' + esc(verb) + '</button></div>', d => {
      $('[data-go]', d).onclick = async () => { const v = $('[name=sc]:checked', d).value; d.remove(); await fn(v); };
    });
  }
  async function remove(o, scope) {
    try {
      await api('cal/event/remove', { key: o.key, scope });
      await load();
      // anything taken off the calendar is kept; for a whole event, Undo puts it back at once
      toast('Removed "' + o.title + '"', { action: scope === 'all' || !o.repeats ? { label: 'Undo', fn: async () => { try { await api('cal/event/restore', { id: o.id }); await load(); } catch (e) { toast(e.message, { err: true }); } } } : { label: 'Removed events', fn: removedDialog } });
    } catch (e) { toast(e.message, { err: true }); }
  }
  function openEvent(o) {
    const m = describe(o.notes);
    const el = dialog('<div class="evpop" style="--c:' + esc(colorOf(o)) + '"><h2>' + esc(o.title) + '</h2><p class="muted">' + esc(o.allDay ? fullDate(o.s) + ', all day' : fullDate(o.s) + ', ' + clock(o.s) + ' to ' + clock(o.e)) + '</p>' +
      (o.place || m.place ? '<p>' + esc(o.place || m.place) + '</p>' : '') + (m.join ? '<p><a class="btn primary" href="' + esc(m.join) + '" target="_blank" rel="noopener noreferrer">Join the meeting</a></p>' : '') +
      (m.summary ? '<p class="notes">' + esc(m.summary) + '</p>' : '') + (m.original ? '<details class="small"><summary>The original invitation</summary><pre class="notes">' + esc(m.original) + '</pre></details>' : '') +
      (o.attendees && o.attendees.length ? '<ul class="attendees small">' + o.attendees.map(a => '<li class="ans ' + esc(a.response || 'needs') + '"><span class="dotans" aria-hidden="true"></span>' + esc(a.name || a.email) + ' <span class="muted">' + ({ yes: 'is going', no: 'is not going', maybe: 'might go' }[a.response] || 'has not answered') + '</span></li>').join('') + '</ul>' : '') +
      (o.repeats ? '<p class="muted small">' + esc(o.repeats) + (o.changed ? ' &middot; this one was changed' : '') + '</p>' : '') +
      (o.holiday ? '<div class="btns"><button class="btn" data-close>Close</button></div>' : '<div class="btns"><button class="btn" data-del>Delete</button><button class="btn" data-edit>Change</button><button class="btn" data-close>Close</button></div>') + '</div>', d => {
      if (o.holiday) return;
      $('[data-edit]', d).onclick = () => { d.remove(); const full = Object.assign({}, o); fetchRule(o).then(r => { full.rule = r; eventDialog(full); }); };
      $('[data-del]', d).onclick = () => { d.remove(); if (o.repeats) scopeDialog('Delete "' + o.title + '"', 'Delete', s => remove(o, s)); else remove(o, 'this'); };
    });
    return el;
  }
  // the occurrence does not carry the rule itself; the core hands it back with the event
  async function fetchRule(o) { try { const r = await api('cal/event?id=' + encodeURIComponent(o.id)); return r.rule || ''; } catch (e) { return ''; } }

  async function removedDialog() {
    let list = []; try { list = await api('cal/removed'); } catch (e) { toast(e.message, { err: true }); return; }
    dialog('<h2>Removed events</h2><p class="hint">Nothing you remove is lost. Put an event back and it returns to its calendar.</p><ul class="files">' + (list.length ? list.map(e => '<li class="crow spread"><span>' + esc(e.title) + ' <span class="muted small">' + esc(new Date(e.start).toLocaleDateString()) + '</span></span><button class="btn small" data-back="' + esc(e.id) + '">Put back</button></li>').join('') : '<li class="muted">Nothing has been removed.</li>') + '</ul><div class="btns"><button class="btn" data-close>Close</button></div>', d => {
      $$('[data-back]', d).forEach(b => b.onclick = async () => { try { await api('cal/event/restore', { id: b.dataset.back }); b.closest('li').remove(); await load(); } catch (e) { toast(e.message, { err: true }); } });
    });
  }
  function describe(notes) {
    const full = String(notes || '').replace(/\r\n?/g, '\n').trim();
    if (!full) return { summary: '', join: '', original: '', place: '' };
    const meeting = /^https?:\/\/(?:[\w-]+\.)*(?:teams\.microsoft\.com\/l\/meetup-join|teams\.live\.com\/meet|zoom\.us\/(?:j|my)|meet\.google\.com|[\w-]+\.webex\.com|gotomeet\.me|gotomeeting\.com|whereby\.com)\//i;
    let join = ''; for (const m of full.matchAll(/https?:\/\/[^\s<>"')]+/g)) { if (meeting.test(m[0])) { join = m[0]; break; } }
    const summary = full.replace(/<?https?:\/\/\S+>?/g, '').replace(/[ \t]+\n/g, '\n').replace(/\n{3,}/g, '\n\n').trim();
    const clipped = summary.length > 700 ? summary.slice(0, 700).replace(/\s+\S*$/, '') + '...' : summary;
    return { summary: clipped, join, original: clipped === full ? '' : full, place: '' };
  }

  function onClick(e) {
    let b;
    if ((b = e.target.closest('[data-ev]'))) { if (st.dragged) { st.dragged = false; return; } const o = find(b.dataset.ev); if (o) openEvent(o); return; }
    if ((b = e.target.closest('[data-goday]'))) { e.preventDefault(); st.date = parseYmd(b.dataset.goday); if (b.matches('.cnum, .cmore, .thead')) { st.view = 'day'; try { localStorage.setItem('halyard.cal.view', 'day'); } catch (x) { /* storage may be off */ } } return load(); }
    if ((b = e.target.closest('[data-mini]'))) { const d = st.date; return setDate(new Date(d.getFullYear(), d.getMonth() + +b.dataset.mini, 1)); }
    if ((b = e.target.closest('[data-where]'))) { st.where = b.dataset.where; return draw(); }
    if (e.target.closest('[data-today]')) return setDate(day0(now()));
    if ((b = e.target.closest('[data-step]'))) return step(+b.dataset.step);
    if ((b = e.target.closest('button[data-view]'))) { st.view = b.dataset.view; try { localStorage.setItem('halyard.cal.view', st.view); } catch (x) { /* off */ } return load(); }
    if (e.target.closest('[data-side]')) { st.side = !st.side; saveBool('halyard.cal.side', st.side); return draw(); }
    if (e.target.closest('[data-agendatoggle]')) { st.agenda = !st.agenda; saveBool('halyard.cal.agenda', st.agenda); return draw(); }
    if (e.target.closest('[data-add]')) return eventDialog(null);
    if ((b = e.target.closest('td[data-day]')) && !e.target.closest('a,button')) return eventDialog(null, new Date(parseYmd(b.dataset.day).getTime() + 9 * 3600e3));
    if (e.target.closest('[data-newcal]')) return calDialog();
    if (e.target.closest('[data-removed]')) return removedDialog();
    if (e.target.closest('[data-import]')) return $('[data-icsfile]', root).click();
    if (e.target.closest('[data-export]')) return exportIcs();
  }
  function calDialog() {
    dialog('<h2>New calendar</h2><form class="stack"><input name="name" required placeholder="Name" aria-label="Name"><div class="btns"><button type="button" class="btn" data-close>Cancel</button><button class="btn primary">Create</button></div></form>', d => {
      $('form', d).onsubmit = async ev => { ev.preventDefault(); try { await api('cal/calendar/save', { name: $('[name=name]', d).value }); d.remove(); await load(); } catch (e) { toast(e.message, { err: true }); } };
      setTimeout(() => $('[name=name]', d).focus(), 0);
    });
  }
  async function exportIcs() {
    try {
      const r = await fetch('/api/cal/export', { headers: TOKEN ? { 'X-Token': TOKEN } : {} });
      if (!r.ok) throw new Error('could not export the calendar');
      const a = document.createElement('a'); a.href = URL.createObjectURL(await r.blob()); a.download = 'halyard-calendar.ics'; document.body.append(a); a.click(); a.remove();
    } catch (e) { toast(e.message, { err: true }); }
  }
  async function importIcs(file) {
    try {
      const first = st.cals.find(c => !c.source || c.source === 'local');
      const r = await fetch('/api/cal/import?calendar=' + encodeURIComponent(first ? first.id : '') + '&tz=' + encodeURIComponent(TZ), { method: 'POST', body: await file.text(), headers: TOKEN ? { 'X-Token': TOKEN } : {} });
      const j = await r.json().catch(() => ({}));
      if (!r.ok) throw new Error(j.error || 'could not read that file');
      toast(j.imported + (j.imported === 1 ? ' event' : ' events') + ' added'); await load();
    } catch (e) { toast(e.message, { err: true }); }
  }
  function onChange(e) {
    let b;
    if (e.target.matches('[data-pickm], [data-picky]')) { const m = +$('[data-pickm]', root).value, y = +$('[data-picky]', root).value; return setDate(new Date(y, m, Math.min(st.date.getDate(), 28))); }
    if ((b = e.target.closest('[data-show]'))) { const c = st.cals.find(x => x.id === b.dataset.show); if (c) api('cal/calendar/save', Object.assign({}, c, { hidden: !b.checked })).then(load).catch(x => toast(x.message, { err: true })); }
    else if ((b = e.target.closest('[data-color]'))) { const c = st.cals.find(x => x.id === b.dataset.color); if (c) api('cal/calendar/save', Object.assign({}, c, { color: b.value })).then(load).catch(x => toast(x.message, { err: true })); }
    else if (e.target.matches('[data-icsfile]') && e.target.files[0]) { importIcs(e.target.files[0]); e.target.value = ''; }
  }
  // keys, as in Hearth: m w d switch the view, t is today, j and k (or n and p) step, c adds an event
  document.addEventListener('keydown', e => {
    if (!root || root.hidden || H.tools.current() !== 'calendar' || e.ctrlKey || e.metaKey || e.altKey || e.defaultPrevented) return;
    if (/^(INPUT|TEXTAREA|SELECT)$/.test((e.target.tagName || '')) || e.target.isContentEditable || document.querySelector('.scrim')) return;
    const k = e.key.toLowerCase();
    if (k === 'm' || k === 'w' || k === 'd') { st.view = { m: 'month', w: 'week', d: 'day' }[k]; load(); }
    else if (k === 't') setDate(day0(now()));
    else if (k === 'j' || k === 'n') step(1);
    else if (k === 'k' || k === 'p') step(-1);
    else if (k === 'c') eventDialog(null);
    else return;
    e.preventDefault();
  });


  // ---- drag to move and resize, and the same by keyboard
  const SNAP = 15; // minutes
  const fmtIso = d => instantOf(d).toISOString();
  const announce = t => { const a = $('#calannounce', root); if (a) { a.textContent = ''; setTimeout(() => { a.textContent = t; }, 30); } };
  const compact = d => d.getUTCFullYear() + z(d.getUTCMonth() + 1) + z(d.getUTCDate()) + 'T' + z(d.getUTCHours()) + z(d.getUTCMinutes()) + z(d.getUTCSeconds()) + 'Z';
  const sameKey = (id, o) => o.id === id;
  async function doMove(o, scope, s, e, undo) {
    const body = { key: o.key, scope, allDay: o.allDay, start: o.allDay ? ymd(s) : fmtIso(s), end: o.allDay ? ymd(e) : fmtIso(e) };
    try {
      const r = await api('cal/event/move', body);
      const back = o.allDay ? { start: ymd(o.s), end: ymd(o.e) } : { start: fmtIso(o.s), end: fmtIso(o.e) };
      const undoKey = !o.repeats ? o.key : scope === 'this' ? o.key : r.id + '#' + compact(s);
      await load();
      announce(t('Moved {x} to {y}', { x: o.title, y: o.allDay ? fullDate(s) : fullDate(s) + ', ' + clock(s) }));
      if (!undo) toast(t('Moved "{x}"', { x: o.title }), { action: { label: t('Undo'), fn: async () => { try { await api('cal/event/move', Object.assign({ key: undoKey, scope: scope === 'following' ? 'all' : scope, allDay: o.allDay }, back)); await load(); } catch (x) { toast(x.message, { err: true }); } } } });
      const again = $('[data-ev][data-at="' + s.getTime() + '"]', root); if (again && kbd) again.focus();
    } catch (x) { toast(x.message, { err: true }); await load(); }
  }
  let kbd = false;
  function commitMove(o, s, e) {
    if (+s === +o.s && +e === +o.e) return;
    if (o.repeats) scopeDialog(t('Move "{x}"', { x: o.title }), t('Move'), sc => doMove(o, sc, s, e)); else doMove(o, 'this', s, e);
  }
  // the drag itself
  let drag = null;
  function startDrag(ev, o, mode, el) {
    const cols = $$('.tcol', root).map(c => ({ el: c, r: c.getBoundingClientRect(), day: parseYmd(c.dataset.day) }));
    drag = { o, mode, el, x0: ev.clientX, y0: ev.clientY, cols, cells: $$('td[data-day]', root).map(c => ({ el: c, r: c.getBoundingClientRect(), day: parseYmd(c.dataset.day) })), moved: false, pid: ev.pointerId, dm: 0, dd: 0 };
    try { el.setPointerCapture(ev.pointerId); } catch (x) { /* a pointer that cannot be captured still drags */ }
  }
  root_on('pointerdown', e => {
    if (e.button !== 0 || !root || H.tools.current() !== 'calendar') return;
    const rz = e.target.closest('[data-resize]'), chipEl = e.target.closest('[data-ev][data-edit]');
    const key = rz ? rz.dataset.resize : chipEl && chipEl.dataset.ev; const o = key && find(key); if (!o) return;
    const go = () => startDrag(e, o, rz ? 'resize' : 'move', rz || chipEl);
    if (e.pointerType === 'touch') { drag = null; const tm = setTimeout(go, 400); const cancel = () => { clearTimeout(tm); document.removeEventListener('pointerup', cancel); document.removeEventListener('pointermove', cancelMove); }; const cancelMove = ev2 => { if (Math.hypot(ev2.clientX - e.clientX, ev2.clientY - e.clientY) > 8) cancel(); }; document.addEventListener('pointerup', cancel); document.addEventListener('pointermove', cancelMove); return; }
    go();
  });
  function root_on(type, fn) { document.addEventListener(type, e => { if (root && root.contains(e.target)) fn(e); else if (drag && (type === 'pointermove' || type === 'pointerup' || type === 'pointercancel')) fn(e); }, true); }
  root_on('pointermove', e => {
    if (!drag || e.pointerId !== drag.pid) return;
    const dx = e.clientX - drag.x0, dy = e.clientY - drag.y0;
    if (!drag.moved && Math.hypot(dx, dy) < 4) return;
    if (!drag.moved) { drag.moved = true; drag.el.closest('.tev, td, .tallday') && drag.el.closest('.tev, td, .tallday').classList.add('dragging'); document.body.classList.add('caldragging'); }
    const hourly = !!$('.tgrid', root) && !drag.o.allDay && !drag.o.multi;
    if (hourly) {
      drag.dm = Math.round(dy / HOUR_PX * 60 / SNAP) * SNAP;
      const col = drag.cols.find(c => e.clientX >= c.r.left && e.clientX < c.r.right), from = drag.cols.find(c => drag.o.s >= c.day && drag.o.s < addDays(c.day, 1));
      drag.dd = drag.mode === 'move' && col && from ? Math.round((col.day - from.day) / 864e5) : 0;
      const box = drag.el.closest('.tev');
      if (box) box.style.transform = drag.mode === 'move' ? 'translate(' + (col && from ? col.r.left - from.r.left : 0) + 'px,' + drag.dm / 60 * HOUR_PX + 'px)' : '';
      if (box && drag.mode === 'resize') { box.style.height = Math.max(HOUR_PX / 4, (drag.o.e - drag.o.s) / 60000 / 60 * HOUR_PX + drag.dm / 60 * HOUR_PX) + 'px'; }
    } else {
      const cell = drag.cells.find(c => e.clientX >= c.r.left && e.clientX < c.r.right && e.clientY >= c.r.top && e.clientY < c.r.bottom);
      const colAll = drag.cols.find(c => e.clientX >= c.r.left && e.clientX < c.r.right);
      const target = cell ? cell.day : colAll ? colAll.day : null;
      drag.dd = target ? Math.round((target - day0(drag.o.s)) / 864e5) : 0; drag.dm = 0;
      $$('.droptarget', root).forEach(x => x.classList.remove('droptarget')); if (cell) cell.el.classList.add('droptarget');
    }
  });
  const endDrag = commit => {
    if (!drag) return;
    const d = drag; drag = null;
    document.body.classList.remove('caldragging');
    $$('.droptarget, .dragging', root).forEach(x => x.classList.remove('droptarget', 'dragging'));
    if (!d.moved) return;
    st.dragged = true; setTimeout(() => { st.dragged = false; }, 50);
    const box = d.el.closest('.tev'); if (box) { box.style.transform = ''; }
    if (!commit) return load();
    let s = new Date(d.o.s), e = new Date(d.o.e);
    if (d.mode === 'resize') { e = new Date(e.getTime() + d.dm * 60000); if (e <= s) e = new Date(s.getTime() + SNAP * 60000); }
    else if (d.o.allDay) { s = addDays(s, d.dd); e = addDays(e, d.dd); }
    else { s = new Date(addDays(s, d.dd).getTime() + d.dm * 60000); e = new Date(addDays(e, d.dd).getTime() + d.dm * 60000); }
    if (+s === +d.o.s && +e === +d.o.e) return load();
    commitMove(d.o, s, e);
  };
  root_on('pointerup', e => { if (drag && e.pointerId === drag.pid) endDrag(true); });
  root_on('pointercancel', e => { if (drag && e.pointerId === drag.pid) endDrag(false); });
  document.addEventListener('keydown', e => {
    if (!root || H.tools.current() !== 'calendar' || !e.shiftKey || e.ctrlKey || e.metaKey) return;
    const b = e.target.closest && e.target.closest('[data-ev][data-edit]'); if (!b || !root.contains(b)) return;
    const o = find(b.dataset.ev); if (!o) return;
    let s = new Date(o.s), en = new Date(o.e);
    const k = e.key;
    if (e.altKey && (k === 'ArrowUp' || k === 'ArrowDown') && !o.allDay) { en = new Date(en.getTime() + (k === 'ArrowDown' ? 1 : -1) * SNAP * 60000); if (en <= s) return; }
    else if (!e.altKey && (k === 'ArrowUp' || k === 'ArrowDown') && !o.allDay) { const d = (k === 'ArrowDown' ? 1 : -1) * SNAP * 60000; s = new Date(+s + d); en = new Date(+en + d); }
    else if (!e.altKey && (k === 'ArrowLeft' || k === 'ArrowRight')) { const n = k === 'ArrowRight' ? 1 : -1; s = addDays(s, n); en = addDays(en, n); }
    else return;
    e.preventDefault(); kbd = true; commitMove(o, s, en);
  });

  H.calendar = { state: st, reload: load };
  H.tools.add({
    id: 'calendar', name: 'Calendar', key: 8, order: 1.2, icon: ICON,
    mount(el) { root = el; el.classList.add('calroot'); el.addEventListener('click', onClick); el.addEventListener('change', onChange); load(); },
    shown() { if (root) load(); },
  });
})();
