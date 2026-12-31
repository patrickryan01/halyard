// Files on this computer: the folders the person picked, listed, searched, opened, renamed, moved, made and sent to the trash. With Hearth
// connected the same tool shows Hearth's files beside them, labelled, and copies between the two. Every path is a folder id plus a path inside
// it; the core checks it (internal/localfs), so nothing here is trusted with a real path.
H.localFiles = (function () {
  const st = { roots: [], sug: [], canPick: false, hearth: false, canOpen: false, root: '', path: '', entries: [], q: '', hits: null, err: '' };
  let ctx = null; // { side, body, pathEl, hearthTree, onPick, reloadHearth }
  const IC = { folder: '\u{1F4C1}', pdf: '\u{1F4D5}', doc: '\u{1F4C4}', sheet: '\u{1F4CA}', deck: '\u{1F4FD}', image: '\u{1F5BC}', text: '\u{1F4DD}', file: '\u{1F4C3}' };
  const sizeOf = n => !n ? '' : n < 1024 ? n + ' B' : n < 1 << 20 ? Math.round(n / 1024) + ' KB' : (n / (1 << 20)).toFixed(1) + ' MB';
  const whenOf = s => { const d = new Date(s); return isNaN(d) || d.getFullYear() < 1980 ? '' : d.toLocaleDateString(undefined, { year: 'numeric', month: 'short', day: 'numeric' }); };
  const join = (a, b) => a ? a + '/' + b : b;
  const dirOf = p => p.includes('/') ? p.slice(0, p.lastIndexOf('/')) : '';
  const rootOf = id => st.roots.find(r => r.id === id);
  const tok = () => TOKEN ? { 'X-Token': TOKEN } : {};
  const q = (root, path) => 'root=' + encodeURIComponent(root) + '&path=' + encodeURIComponent(path || '');

  async function loadRoots() {
    try { const r = await api('files/roots'); Object.assign(st, { roots: r.roots || [], sug: r.suggestions || [], canPick: !!r.canPick, hearth: !!r.hearth, canOpen: !!r.canOpen }); }
    catch (e) { st.err = e.message; }
    if (st.root && !rootOf(st.root)) { st.root = ''; st.path = ''; }
  }
  function drawSide() {
    if (!ctx) return;
    ctx.side.innerHTML = '<h3 class="fhead">This computer</h3>' + (st.roots.length ? st.roots.map(r => '<span class="fnoderow"><button class="fnode' + (ctx.active() && st.root === r.id && !st.path ? ' on' : '') + '" data-lroot="' + esc(r.id) + '" title="' + esc(r.path) + '"><span data-no-i18n>' + esc(r.name) + '</span></button><button class="fx" data-lunroot="' + esc(r.id) + '" aria-label="' + esc(t('Remove {x} from the list', { x: r.name })) + '" title="' + esc(t('Remove from this list. Nothing in it is deleted.')) + '">&times;</button></span>').join('') : '<p class="hint small">' + esc(t('No folders yet.')) + '</p>') +
      '<button class="fnode fadd" data-ladd><span aria-hidden="true">+</span> ' + esc(t('Add a folder')) + '</button>' +
      (st.sug.length ? '<div class="fsug">' + st.sug.map(s => '<button class="btn small" data-lsug="' + esc(s.id) + '">' + esc(s.name) + '</button>').join(' ') + '</div>' : '');
  }
  function crumbs() {
    const r = rootOf(st.root); if (!r) return '';
    const parts = st.path ? st.path.split('/') : [];
    let acc = '', h = '<nav class="fcrumbs" aria-label="' + esc(t('Folder path')) + '"><button class="flink" data-lgo="">' + esc(r.name) + '</button>';
    for (const p of parts) { acc = join(acc, p); h += ' / <button class="flink" data-lgo="' + esc(acc) + '" data-no-i18n>' + esc(p) + '</button>'; }
    return h + '</nav>';
  }
  async function list() {
    st.hits = null;
    if (!st.root) { draw(); return; }
    try { st.entries = await api('files/list?' + q(st.root, st.path)); st.err = ''; }
    catch (e) { st.entries = []; st.err = e.message; }
    draw();
  }
  function empty() {
    return '<div class="empty"><div><h2 style="font-weight:500">' + esc(t('Show the files on this computer')) + '</h2><p class="hint">' + esc(t('Pick a folder and Halyard lists what is in it. You can open, rename, move and search, and documents open in Documents, Sheets, Slides and the PDF tool. Halyard only ever looks inside the folders you add.')) + '</p><div class="btns">' +
      st.sug.map(s => '<button class="btn" data-lsug="' + esc(s.id) + '">' + esc(s.name) + '</button>').join(' ') + '<button class="btn primary" data-ladd>' + esc(t('Choose a folder')) + '</button></div></div></div>';
  }
  function draw() {
    drawSide();
    if (!ctx || !ctx.active()) return;
    const r = rootOf(st.root);
    if (!r) { ctx.pathEl.textContent = t('This computer'); ctx.body.innerHTML = empty(); return; }
    ctx.pathEl.textContent = ''; ctx.pathEl.removeAttribute('data-no-i18n');
    const rows = st.hits || st.entries.map(e => Object.assign({ path: join(st.path, e.name) }, e));
    const hearth = st.hearth;
    ctx.body.innerHTML = '<div class="lbar">' + crumbs() + '<span class="lbarr"><input class="lsearch" type="search" placeholder="' + esc(t('Search this folder')) + '" aria-label="' + esc(t('Search this folder')) + '" value="' + esc(st.q) + '"> <button class="btn small" data-lnew>' + esc(t('New folder')) + '</button></span></div>' +
      '<p class="muted small fplace">' + esc(t('On this computer')) + (st.hits ? ' · ' + esc(t('{n} found', { n: rows.length })) : '') + '</p>' +
      (st.err ? '<p class="ferr" role="alert">' + esc(st.err) + '</p>' : '') +
      (rows.length ? '<table class="ftable" data-local><thead><tr><th>' + esc(t('Name')) + '</th><th>' + esc(t('Type')) + '</th><th>' + esc(t('Size')) + '</th><th>' + esc(t('Modified')) + '</th><th><span class="sr">' + esc(t('Actions')) + '</span></th></tr></thead><tbody>' +
        rows.map(e => e.blocked ? '<tr data-lp="' + esc(e.path) + '" class="fblocked"><td><span class="muted" data-no-i18n><span aria-hidden="true">\u{1F517}</span> ' + esc(e.name) + '</span><span class="muted small" style="display:block">' + esc(t('A link that points outside this folder. Halyard does not open it.')) + '</span></td><td>' + esc(t('Link')) + '</td><td></td><td></td><td class="facts"></td></tr>' :
        '<tr data-lp="' + esc(e.path) + '" data-lk="' + esc(e.kind) + '"><td><button class="flink" data-lopen="' + esc(e.path) + '" data-no-i18n><span aria-hidden="true">' + (IC[e.kind] || IC.file) + '</span> ' + esc(e.name) + (e.link ? ' \u2192' : '') + '</button>' + (st.hits ? '<span class="muted small" style="display:block" data-no-i18n>' + esc(dirOf(e.path) || r.name) + '</span>' : '') + '</td><td>' + esc(e.kind === 'folder' ? t('Folder') : e.kind.toUpperCase()) + '</td><td>' + sizeOf(e.size) + '</td><td>' + whenOf(e.mod) + '</td>' +
          '<td class="facts"><button class="btn" data-lren="' + esc(e.path) + '">' + esc(t('Rename')) + '</button> <button class="btn" data-lmov="' + esc(e.path) + '">' + esc(t('Move')) + '</button>' + (hearth && !e.dir ? ' <button class="btn" data-lhe="' + esc(e.path) + '">' + esc(t('Copy to Hearth')) + '</button>' : '') + ' <button class="btn" data-ltr="' + esc(e.path) + '">' + esc(t('Move to trash')) + '</button></td></tr>').join('') + '</tbody></table>' : '<div class="empty"><div><h2 style="font-weight:500">' + esc(st.hits ? t('Nothing matches') : t('This folder is empty')) + '</h2></div></div>');
  }
  const byPath = p => (st.hits || st.entries.map(e => Object.assign({ path: join(st.path, e.name) }, e))).find(e => e.path === p);

  async function openEntry(e) {
    if (e.dir) { st.path = e.path; st.q = ''; return list(); }
    try {
      if (e.kind === 'pdf') {
        const r = await fetch('/api/files/read?' + q(st.root, e.path), { headers: tok() });
        if (!r.ok) throw new Error((await r.json().catch(() => ({}))).error || 'could not open it');
        H.tools.show('pdf'); return H.tools.openPdfFile(new File([await r.blob()], e.name, { type: 'application/pdf' }), { local: { root: st.root, path: e.path } });
      }
      if (['doc', 'sheet', 'deck', 'text'].includes(e.kind)) {
        const f = await api('files/open', { root: st.root, path: e.path });
        if (f && !f.cancelled && H.openLocal) return H.openLocal(f);
        return;
      }
      if (e.kind === 'image') {
        const r = await fetch('/api/files/read?' + q(st.root, e.path), { headers: tok() });
        if (!r.ok) throw new Error('could not open it');
        const u = URL.createObjectURL(await r.blob());
        const d = dialog('<h2 data-no-i18n>' + esc(e.name) + '</h2><img alt="' + esc(e.name) + '" src="' + u + '" style="max-width:100%;max-height:70vh"><div class="btns"><button class="btn" data-close>' + esc(t('Close')) + '</button></div>');
        d.addEventListener('remove', () => URL.revokeObjectURL(u));
        return;
      }
      toast(t('Halyard has no viewer for this kind of file.'), {});
    } catch (x) { toast(x.message, { err: true }); }
  }
  function askName(title, value, ok) {
    const d = dialog('<h2>' + esc(title) + '</h2><input id="lname" style="width:100%" data-no-i18n value="' + esc(value) + '"><div class="btns"><button class="btn" data-close>' + esc(t('Cancel')) + '</button><button class="btn primary" id="lok">' + esc(t('OK')) + '</button></div>');
    const i = $('#lname', d); i.focus(); i.select();
    const go = async () => { try { await ok(i.value.trim()); d.remove(); } catch (x) { toast(x.message, { err: true }); } };
    $('#lok', d).onclick = go; i.onkeydown = e => { if (e.key === 'Enter') go(); };
  }
  // choose a folder inside one of the picked folders, one level at a time
  function pickDir(title, verb, ok, rootId, startPath) {
    let rid = rootId || st.root, cur = startPath || '';
    const d = dialog('<h2>' + esc(title) + '</h2><div class="pdlg"></div><div class="btns"><button class="btn" data-close>' + esc(t('Cancel')) + '</button><button class="btn primary" id="pgo">' + esc(verb) + '</button></div>');
    const host = $('.pdlg', d);
    async function show() {
      let es = []; try { es = (await api('files/list?' + q(rid, cur))).filter(e => e.dir && !e.link); } catch (x) { toast(x.message, { err: true }); }
      host.innerHTML = '<p class="muted small" data-no-i18n>' + esc((rootOf(rid) || {}).name + (cur ? ' / ' + cur.split('/').join(' / ') : '')) + '</p>' +
        (st.roots.length > 1 ? '<select id="proot">' + st.roots.map(r => '<option value="' + esc(r.id) + '"' + (r.id === rid ? ' selected' : '') + '>' + esc(r.name) + '</option>').join('') + '</select>' : '') +
        '<div class="plist">' + (cur ? '<button class="fnode" data-pup>\u2191 ' + esc(t('Up')) + '</button>' : '') + es.map(e => '<button class="fnode" data-pin="' + esc(e.name) + '" data-no-i18n>' + esc(e.name) + '</button>').join('') + '</div>';
      const sel = $('#proot', host); if (sel) sel.onchange = () => { rid = sel.value; cur = ''; show(); };
      const up = $('[data-pup]', host); if (up) up.onclick = () => { cur = dirOf(cur); show(); };
      $$('[data-pin]', host).forEach(b => b.onclick = () => { cur = join(cur, b.dataset.pin); show(); });
    }
    $('#pgo', d).onclick = async () => { try { await ok(rid, cur); d.remove(); } catch (x) { toast(x.message, { err: true }); } };
    show();
  }
  // a Hearth file to this computer: the person picks the folder
  function copyFromHearth(f) {
    if (!st.roots.length) return toast(t('Add a folder on this computer first.'), { err: true });
    pickDir(t('Copy to this computer'), t('Copy here'), async (rid, dir) => {
      const r = await api('files/from-hearth', { id: f.id, kind: f.kind, title: f.title, root: rid, path: dir });
      toast(t('Copied {x} to {y}', { x: r.name, y: (rootOf(rid) || {}).name }), {});
      if (ctx.active() && rid === st.root && dir === st.path) list();
    });
  }

  async function click(e) {
    let b;
    if ((b = e.target.closest('[data-lroot]'))) { st.root = b.dataset.lroot; st.path = ''; st.q = ''; ctx.pick(); return list(); }
    if ((b = e.target.closest('[data-lunroot]'))) { const r = rootOf(b.dataset.lunroot); if (!r) return; await api('files/roots/remove', { id: r.id }); await loadRoots(); if (st.root === r.id) { st.root = ''; st.path = ''; } return list(); }
    if ((b = e.target.closest('[data-lsug]'))) { try { const r = await api('files/roots/add', { suggestion: b.dataset.lsug }); await loadRoots(); st.root = r.id; st.path = ''; ctx.pick(); return list(); } catch (x) { return toast(x.message, { err: true }); } }
    if ((b = e.target.closest('[data-ladd]'))) {
      try {
        const r = await api('files/roots/add', {});
        if (r.cancelled) return;
        await loadRoots(); st.root = r.id; st.path = ''; ctx.pick(); return list();
      } catch (x) {
        if (!st.canPick) return typedPath();
        return toast(x.message, { err: true });
      }
    }
    if (!ctx.active()) return;
    if ((b = e.target.closest('[data-lgo]'))) { st.path = b.dataset.lgo; st.q = ''; return list(); }
    if ((b = e.target.closest('[data-lopen]'))) { const en = byPath(b.dataset.lopen); return en && openEntry(en); }
    if ((b = e.target.closest('[data-lnew]'))) return askName(t('New folder'), '', async n => { await api('files/mkdir', { root: st.root, path: st.path, name: n }); await list(); });
    if ((b = e.target.closest('[data-lren]'))) { const en = byPath(b.dataset.lren); if (!en) return; return askName(t('Rename'), en.name, async n => { await api('files/rename', { root: st.root, path: en.path, name: n }); st.hits = null; await list(); }); }
    if ((b = e.target.closest('[data-lmov]'))) { const en = byPath(b.dataset.lmov); if (!en) return; return pickDir(t('Move {x} to', { x: en.name }), t('Move here'), async (rid, dir) => { if (rid !== st.root) throw new Error(t('Copy it to the other folder from the Hearth or the other computer side instead.')); await api('files/move', { root: st.root, path: en.path, dest: dir }); st.hits = null; await list(); }, st.root, dirOf(en.path)); }
    if ((b = e.target.closest('[data-ltr]'))) {
      const en = byPath(b.dataset.ltr); if (!en) return;
      try { await api('files/trash', { root: st.root, path: en.path }); toast(t('{x} is in the trash.', { x: en.name }), {}); st.hits = null; await list(); } catch (x) { toast(x.message, { err: true }); }
      return;
    }
    if ((b = e.target.closest('[data-lhe]'))) {
      const en = byPath(b.dataset.lhe); if (!en) return;
      let spaces = []; try { spaces = await api('hearth/tree'); } catch (x) { /* filed outside every folder */ }
      const d = dialog('<h2>' + esc(t('Copy to Hearth')) + '</h2><select id="lhs" style="width:100%"><option value="">' + esc(t('No folder')) + '</option>' + spaces.map(s => '<option value="' + esc(s.id) + '" data-no-i18n>' + esc(s.path || s.name) + '</option>').join('') + '</select><div class="btns"><button class="btn" data-close>' + esc(t('Cancel')) + '</button><button class="btn primary" id="lhgo">' + esc(t('Copy')) + '</button></div>');
      $('#lhgo', d).onclick = async () => { try { await api('files/to-hearth', { root: st.root, path: en.path, dest: $('#lhs', d).value }); d.remove(); toast(t('Copied {x} to Hearth', { x: en.name }), {}); if (ctx.reloadHearth) ctx.reloadHearth(); } catch (x) { toast(x.message, { err: true }); } };
    }
  }
  function typedPath() {
    askName(t('Folder to show'), '', async p => { const r = await api('files/roots/add', { path: p }); await loadRoots(); st.root = r.id; st.path = ''; ctx.pick(); await list(); });
  }
  let searchT = null;
  function input(e) {
    if (!e.target.matches('.lsearch') || !ctx.active()) return;
    st.q = e.target.value; clearTimeout(searchT);
    searchT = setTimeout(async () => {
      if (!st.q.trim()) { st.hits = null; return draw(); }
      try { st.hits = await api('files/search?' + q(st.root, st.path) + '&q=' + encodeURIComponent(st.q)); st.err = ''; } catch (x) { st.hits = []; st.err = x.message; }
      const keep = document.activeElement && document.activeElement.matches('.lsearch'); draw();
      if (keep) { const i = $('.lsearch', ctx.body); if (i) { i.focus(); i.setSelectionRange(i.value.length, i.value.length); } }
    }, 300);
  }
  return {
    // side and body are the tool's own panes; active() says whether this computer's files are the ones on show
    async init(c) {
      ctx = c;
      for (const el of [c.side, c.body]) { el.addEventListener('click', click); el.addEventListener('input', input); }
      await loadRoots(); draw();
    },
    async show() { await loadRoots(); await list(); },
    redraw: draw,
    hasRoots: () => st.roots.length > 0,
    copyFromHearth,
  };
})();
