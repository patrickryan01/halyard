// Hearth Files in the window: the departments and folders on the left, the files in the one you pick on the right, with the author,
// size and date of each. Nothing is synced to the computer. Halyard reads and writes Hearth through its own token API, one copy of every
// file stays in Hearth, and a PDF opens in the PDF tool where Save to Hearth puts it back.
const FILES_ICON = '<svg viewBox="0 0 24 24"><path d="M10 4H4a2 2 0 0 0-2 2v12a2 2 0 0 0 2 2h16a2 2 0 0 0 2-2V8a2 2 0 0 0-2-2h-8l-2-2z"/></svg>';
H.tools.add({
  id: 'files', name: 'Files', key: 6, icon: FILES_ICON,
  mount(root) {
    root.innerHTML = '<aside class="toolside"><button class="btn primary newbtn" data-fup aria-label="Upload a PDF" title="Upload a PDF"><b class="plus">+</b><span class="lbl">Upload a PDF</span></button><input type="file" accept="application/pdf,.pdf" multiple hidden data-fupfile>' +
      '<nav class="flocal lbl" aria-label="This computer"></nav><h3 class="fhead lbl fhh" hidden>Hearth</h3><nav class="ftree lbl" aria-label="Hearth folders"></nav><p class="hint lbl fwho"></p><button class="btn lbl fdisc" hidden>Disconnect Hearth</button></aside>' +
      '<div class="toolmain"><div class="fbar"><h2 class="fpath"></h2><select class="fkind" aria-label="Show"><option value="">All files</option><option value="doc">Documents</option><option value="sheet">Sheets</option><option value="deck">Slides</option><option value="pdf">PDF</option><option value="attached">Attached files</option></select><input class="fsearch" type="search" placeholder="Search" aria-label="Search files"></div><div class="fbody"></div></div>';
    const tree = $('.ftree', root), body = $('.fbody', root), pathEl = $('.fpath', root), who = $('.fwho', root);
    let spaces = [], cur = '', files = [], connected = false, hearthUrl = '';
    // which files are on show: the ones on this computer, or Hearth's. With Hearth connected both are in the left list, each under its own name.
    let mode = 'local', modeSet = false;
    const setMode = m => { mode = m; try { localStorage.setItem('halyard.files.mode', m); } catch (e) { /* storage may be off */ } };
    const showMode = () => { $('.fbar', root).hidden = mode !== 'hearth'; $('.newbtn', root).hidden = !(connected && mode === 'hearth'); $('.fhh', root).hidden = !connected; };
    const KIND = { doc: 'Documents', sheet: 'Sheets', deck: 'Slides', pdf: 'PDF' };
    const size = n => !n ? '' : n < 1024 ? n + ' B' : n < 1 << 20 ? Math.round(n / 1024) + ' KB' : (n / (1 << 20)).toFixed(1) + ' MB';
    // a stored file that hangs on a task, a work order, a page or a report: shown beside the documents, with its author and what it is attached to
    const attType = a => /^image\//.test(a.content_type) ? 'Picture' : /pdf/.test(a.content_type) ? 'PDF' : /^video\//.test(a.content_type) ? 'Video' : /^audio\//.test(a.content_type) ? 'Audio' : ((a.filename || '').split('.').pop() || 'File').toUpperCase().slice(0, 6);
    const asRow = a => ({ attached: true, id: a.id, doc: a.parent.id, parentKind: a.parent.kind, parentTitle: a.parent.title, title: a.filename, author: a.author, space_id: a.space_id || '', size: a.size, updated_at: a.created_at, ctype: a.content_type, label: attType(a) });
    const when = s => { const d = new Date(s); return isNaN(d) ? '' : d.toLocaleDateString(undefined, { year: 'numeric', month: 'short', day: 'numeric' }); };

    function connectForm(msg) {
      tree.innerHTML = ''; who.textContent = ''; pathEl.textContent = 'Files'; $('.fdisc', root).hidden = true;
      body.innerHTML = '<div class="fconn"><h2 style="font-weight:500">Connect Hearth</h2><p class="hint">Your files stay in Hearth, organized by department and folder. In Hearth, open your account page and choose Connect Halyard (Account, API tokens), then paste the token here with your Hearth address.</p>' +
        (msg ? '<p class="ferr" role="alert">' + esc(msg) + '</p>' : '') +
        '<label class="l" for="hurl">Hearth address</label><input id="hurl" type="url" placeholder="https://hearth.example.com" autocomplete="off"><label class="l" for="htok">Token</label><input id="htok" type="password" autocomplete="off"><div class="btns"><button class="btn primary" id="hgo">Connect</button></div></div>';
      $('#hgo', body).onclick = async () => {
        try { await api('hearth/connect', { url: $('#hurl', body).value, token: $('#htok', body).value }); await load(); }
        catch (e) { connectForm(e.message); }
      };
    }
    function quietConnect() { tree.innerHTML = '<button class="fnode fadd" data-fconnect>' + esc(t('Connect Hearth')) + '</button>'; who.textContent = ''; $('.fdisc', root).hidden = true; $('.fhh', root).hidden = true; }
    function drawTree() {
      const kids = id => spaces.filter(s => (s.parent_id || '') === id);
      const row = (s, d) => '<button class="fnode' + (mode === 'hearth' && cur === s.id ? ' on' : '') + '" data-space="' + esc(s.id) + '" style="padding-left:' + (10 + d * 14) + 'px"><span>' + esc(s.name) + '</span><i>' + (s.documents || '') + '</i></button>' + kids(s.id).map(k => row(k, d + 1)).join('');
      tree.innerHTML = '<button class="fnode' + (mode === 'hearth' && cur === '' ? ' on' : '') + '" data-space="" style="padding-left:10px"><span>All files</span></button>' + kids('').map(s => row(s, 0)).join('');
    }
    function attRow(f, folder) {
      const url = '/api/hearth/attachment?doc=' + encodeURIComponent(f.doc) + '&id=' + encodeURIComponent(f.id) + '&name=' + encodeURIComponent(f.title) + (TOKEN ? '&token=' + encodeURIComponent(TOKEN) : '');
      const kind = /pdf/.test(f.ctype) ? ' data-pdf="' + esc(f.title) + '"' : /^image\//.test(f.ctype) && !/svg/.test(f.ctype) ? ' data-img="' + esc(f.title) + '"' : '';
      const openable = ['doc', 'sheet', 'deck'].includes(f.parentKind);
      return '<tr data-att="' + esc(f.id) + '"><td><a class="att flink" href="' + esc(url) + '" download="' + esc(f.title) + '"' + kind + ' data-no-i18n>' + esc(f.title || 'Untitled') + '</a>' +
        '<span class="muted small attached" data-attached-to style="display:block">' + esc(t('attached to')) + ' ' + (openable ? '<button class="flink" data-open-parent="' + esc(f.doc) + '" data-pk="' + esc(f.parentKind) + '" data-no-i18n>' + esc(f.parentTitle) + '</button>' : '<span data-no-i18n>' + esc(f.parentTitle) + '</span>') + '</span></td>' +
        '<td data-no-i18n>' + esc(f.author) + '</td><td data-no-i18n>' + esc(folder(f.space_id)) + '</td><td>' + esc(t(f.label)) + '</td><td>' + size(f.size) + '</td><td>' + when(f.updated_at) + '</td><td class="facts"></td></tr>';
    }
    function drawList() {
      const q = $('.fsearch', root).value.trim().toLowerCase();
      const sp = spaces.find(s => s.id === cur);
      pathEl.textContent = sp ? sp.path || sp.name : 'All files';
      if (sp) pathEl.setAttribute('data-no-i18n', ''); else pathEl.removeAttribute('data-no-i18n');
      const list = files.filter(f => !q || (f.title + ' ' + f.author).toLowerCase().includes(q));
      if (!list.length) { body.innerHTML = '<div class="empty"><div><h2 style="font-weight:500">' + (files.length ? 'Nothing matches' : 'No files here') + '</h2></div></div>'; return; }
      const folder = id => (spaces.find(s => s.id === id) || {}).name || '';
      body.innerHTML = '<table class="ftable"><thead><tr><th>Name</th><th>Author</th><th>Folder</th><th>Type</th><th>Size</th><th>Updated</th><th><span class="sr">Actions</span></th></tr></thead><tbody>' +
        list.map(f => f.attached ? attRow(f, folder) : '<tr data-id="' + esc(f.id) + '"><td><button class="flink" data-open="' + esc(f.id) + '" data-no-i18n>' + esc(f.title || 'Untitled') + '</button></td><td data-no-i18n>' + esc(f.author) + '</td><td data-no-i18n>' + esc(folder(f.space_id)) + '</td><td>' + esc(KIND[f.kind] || f.kind) + '</td><td>' + size(f.size) + '</td><td>' + when(f.updated_at) + '</td>' +
          '<td class="facts"><button class="btn" data-move="' + esc(f.id) + '">Move</button> <button class="btn" data-rename="' + esc(f.id) + '">Rename</button> <button class="btn" data-archive="' + esc(f.id) + '">Archive</button> <button class="btn" data-lcopy="' + esc(f.id) + '">' + esc(t('Copy to this computer')) + '</button></td></tr>').join('') + '</tbody></table>';
    }
    async function loadFiles() {
      const kind = $('.fkind', root).value;
      try { files = kind === 'attached' ? [] : await api('hearth/files?space=' + encodeURIComponent(cur) + '&kind=' + encodeURIComponent(kind)); }
      catch (e) { toast(e.message, { err: true }); files = []; }
      if (kind === '' || kind === 'attached') {
        try { files = files.concat((await api('hearth/attached')).map(asRow).filter(a => !cur || a.space_id === cur)); } catch (e) { /* the documents still show */ }
        files.sort((a, b) => String(b.updated_at).localeCompare(String(a.updated_at)));
      }
      drawList();
    }
    async function load() {
      const st = await api('hearth/status');
      connected = !!st.connected; hearthUrl = st.url || '';
      // first look: with Hearth connected its files show first, as they always did, unless the person last chose this computer's
      if (!modeSet) { modeSet = true; let saved = ''; try { saved = localStorage.getItem('halyard.files.mode') || ''; } catch (e) { /* off */ } mode = connected && saved !== 'local' ? 'hearth' : 'local'; }
      if (!connected) { showMode(); if (mode === 'hearth') return connectForm(st.error || ''); quietConnect(); return H.localFiles.show(); }
      who.textContent = t('Signed in to Hearth as {x}', { x: st.name }) + (st.offline ? ' ' + t('Hearth is not reachable. Showing what was kept.') : '') + (st.queued ? ' ' + t('{n} waiting to send', { n: st.queued }) : ''); $('.fdisc', root).hidden = false;
      try { spaces = await api('hearth/tree'); } catch (e) { spaces = []; }
      showMode(); drawTree();
      if (mode === 'hearth') await loadFiles(); else await H.localFiles.show();
    }
    async function openFile(f) {
      if (f.kind !== 'pdf') { await H.tools.openEditor(f); return; }
      try {
        const r = await fetch('/api/hearth/file?id=' + encodeURIComponent(f.id), { headers: TOKEN ? { 'X-Token': TOKEN } : {} });
        if (!r.ok) throw new Error((await r.json().catch(() => ({}))).error || 'could not open it');
        const blob = await r.blob();
        const file = new File([blob], (f.title || 'file') + '.pdf', { type: 'application/pdf' });
        H.tools.show('pdf'); await H.tools.openPdfFile(file, { hearthId: f.id, title: f.title });
      } catch (e) { toast(e.message, { err: true }); }
    }
    async function upload(file) {
      try {
        const r = await fetch('/api/hearth/upload?space=' + encodeURIComponent(cur) + '&name=' + encodeURIComponent(file.name), { method: 'POST', body: file, headers: TOKEN ? { 'X-Token': TOKEN } : {} });
        const j = await r.json().catch(() => ({}));
        if (!r.ok) throw new Error(j.error || 'could not upload it');
        toast(j.queued ? t('Hearth is not reachable. It will be sent when it is back.') : t('Uploaded {x}', { x: file.name }), {});
      } catch (e) { toast(e.message, { err: true }); }
    }
    function chooseFolder(title, done) {
      const opts = '<option value="">No folder</option>' + spaces.map(s => '<option value="' + esc(s.id) + '" data-no-i18n>' + esc(s.path || s.name) + '</option>').join('');
      const el = dialog('<h2>' + esc(title) + '</h2><select id="fsel" style="width:100%">' + opts + '</select><div class="btns"><button class="btn" data-close>Cancel</button><button class="btn primary" id="fok">Move</button></div>');
      $('#fok', el).onclick = async () => { const v = $('#fsel', el).value; el.remove(); await done(v); };
    }

    // The right-click menu of a file (a long press on a touch screen): open, rename, move, share, version history, open as PDF. Hearth says what
    // this person may do with the file and checks every action again; what it refuses is shown as it said it.
    let menuEl = null, menuId = '', pressT = null, pressAt = null, held = false, lastDown = 0, openedAt = 0;
    const closeMenu = () => { if (menuEl) { menuEl.remove(); menuEl = null; } menuId = ''; document.removeEventListener('keydown', menuKey, true); };
    function menuKey(e) {
      if (!menuEl) return;
      if (e.key === 'Escape') { e.preventDefault(); e.stopPropagation(); closeMenu(); return; }
      const items = Array.from(menuEl.querySelectorAll('[role=menuitem]:not([disabled])'));
      if (!items.length || (e.key !== 'ArrowDown' && e.key !== 'ArrowUp')) return;
      e.preventDefault();
      const at = items.indexOf(document.activeElement);
      items[(at + (e.key === 'ArrowDown' ? 1 : items.length - 1)) % items.length].focus();
    }
    function placeMenu(x, y) {
      if (window.innerWidth <= 800) { menuEl.classList.add('sheet'); menuEl.style.cssText = ''; return; }
      menuEl.classList.remove('sheet');
      const w = menuEl.offsetWidth, h = menuEl.offsetHeight;
      menuEl.style.left = Math.max(8, Math.min(x, window.innerWidth - w - 8)) + 'px';
      menuEl.style.top = Math.max(8, Math.min(y, window.innerHeight - h - 8)) + 'px';
    }
    function menuItems(list) { return list.map(i => (i.sep ? '<hr>' : '') + '<button type="button" role="menuitem" class="ctxi" data-act="' + i.id + '"' + (i.off ? ' disabled' : '') + '><span>' + esc(t(i.label)) + (i.hint ? '<small>' + esc(t(i.hint)) + '</small>' : '') + '</span>' + (i.more ? '<b aria-hidden="true">\u203a</b>' : '') + '</button>').join(''); }
    async function openMenu(x, y, row) {
      closeMenu();
      const f = files.find(r => r.id === row.id && !!r.attached === row.att);
      if (!f) return;
      menuId = f.id;
      menuEl = document.createElement('div'); menuEl.className = 'ctxm'; menuEl.setAttribute('role', 'menu'); menuEl.setAttribute('aria-label', t('File'));
      // The click that ends a long press lands where the finger is, which by then is on the menu. It belongs to the press that opened the menu.
      openedAt = Date.now();
      menuEl.addEventListener('click', e => { if (e.detail > 0 && lastDown < openedAt) { e.stopPropagation(); e.preventDefault(); } }, true);
      document.body.appendChild(menuEl);
      document.addEventListener('keydown', menuKey, true);
      if (f.attached) {
        const openable = ['doc', 'sheet', 'deck'].includes(f.parentKind);
        menuEl.innerHTML = '<p class="ctxt" data-no-i18n>' + esc(f.title) + '</p>' + menuItems([{ id: 'dl', label: 'Open' }].concat(openable ? [{ id: 'parent', label: 'Open what it is attached to' }] : []));
        placeMenu(x, y);
        menuEl.onclick = e => {
          const b = e.target.closest('[data-act]'); if (!b) return;
          closeMenu();
          const a = $('tr[data-att="' + CSS.escape(f.id) + '"] a.att', root);
          if (b.dataset.act === 'dl' && a) a.click();
          else if (b.dataset.act === 'parent') H.tools.openEditor({ id: f.doc, kind: f.parentKind });
        };
        return;
      }
      const base = [{ id: 'open', label: 'Open' }, { id: 'rename', label: 'Rename', more: true, sep: true, off: true }, { id: 'move', label: 'Move to a folder', more: true, off: true }, { id: 'share', label: 'Share', more: true, off: true }, { id: 'history', label: 'Version history', sep: true, off: true }, { id: 'pdf', label: f.kind === 'pdf' ? 'Open in the PDF viewer' : 'Open as PDF', off: true }];
      menuEl.innerHTML = '<p class="ctxt" data-no-i18n>' + esc(f.title) + '</p>' + menuItems(base);
      placeMenu(x, y);
      const first = menuEl.querySelector('[data-act=open]'); if (first) first.focus();
      let m;
      try { m = await api('hearth/menu?id=' + encodeURIComponent(f.id)); }
      catch (e) { if (menuId === f.id) { closeMenu(); toast(e.message, { err: true }); } return; }
      if (!menuEl || menuId !== f.id) return;
      const live = [{ id: 'open', label: 'Open' }, { id: 'rename', label: 'Rename', more: true, sep: true, off: !m.rename }, { id: 'move', label: 'Move to a folder', more: true, off: !m.move }, { id: 'share', label: 'Share', more: true, off: !m.share, hint: m.share ? '' : 'Only its owner, a folder manager or an admin' }, { id: 'history', label: 'Version history', sep: true }]
        .concat(m.pdf ? [{ id: 'pdf', label: f.kind === 'pdf' ? 'Open in the PDF viewer' : 'Open as PDF' }] : []);
      const title = menuEl.querySelector('.ctxt').outerHTML;
      menuEl.innerHTML = title + menuItems(live);
      placeMenu(x, y);
      menuEl.onclick = e => { const b = e.target.closest('[data-act]'); if (b && !b.disabled) menuAct(b.dataset.act, f, m, x, y); };
    }
    function panel(title, html) {
      const t0 = menuEl.querySelector('.ctxt').outerHTML;
      menuEl.innerHTML = t0 + '<button type="button" role="menuitem" class="ctxi back" data-act="back"><b aria-hidden="true">\u2039</b><span>' + esc(t(title)) + '</span></button><div class="ctxp">' + html + '</div>';
    }
    async function menuAct(act, f, m, x, y) {
      if (act === 'back') { menuEl.onclick = null; const keep = { x, y }; const again = menuId; closeMenu(); return openMenu(keep.x, keep.y, { id: again, att: false }); }
      if (act === 'open') { closeMenu(); return openFile(f); }
      if (act === 'pdf') {
        closeMenu();
        try {
          if (f.kind === 'pdf') return openFile(f);
          const r = await fetch('/api/hearth/pdf?kind=' + encodeURIComponent(f.kind) + '&id=' + encodeURIComponent(f.id) + '&name=' + encodeURIComponent(f.title || 'file'), { headers: TOKEN ? { 'X-Token': TOKEN } : {} });
          if (!r.ok) throw new Error((await r.json().catch(() => ({}))).error || 'could not make the PDF');
          const file = new File([await r.blob()], (f.title || 'file') + '.pdf', { type: 'application/pdf' });
          // Not tied to the file in Hearth: saving this PDF files a new one and never writes over the Document, Sheet or Slides it came from.
          H.tools.show('pdf'); await H.tools.openPdfFile(file, { title: f.title });
        } catch (e) { toast(e.message, { err: true }); }
        return;
      }
      if (act === 'history') {
        closeMenu();
        try {
          const u = (await api('hearth/history?id=' + encodeURIComponent(f.id))).url;
          const el = dialog('<h2 data-no-i18n>' + esc(f.title) + '</h2><iframe class="histframe" title="' + esc(t('Version history')) + '" src="' + esc(u) + '" style="width:min(880px,86vw);height:68vh;border:1px solid var(--line);border-radius:8px"></iframe><div class="btns"><button class="btn" data-close>' + esc(t('Close')) + '</button></div>');
          el.querySelector('.dialog').style.maxWidth = '92vw';
        } catch (e) { toast(e.message, { err: true }); }
        return;
      }
      if (act === 'rename') {
        panel('Rename', '<input class="ctxin" aria-label="' + esc(t('New name')) + '" data-no-i18n maxlength="300"><button type="button" class="btn primary" data-do="rename">' + esc(t('Rename')) + '</button>');
        const inp = menuEl.querySelector('.ctxin'); inp.value = f.title; inp.focus(); inp.select();
        const go = async () => {
          const v = inp.value.trim(); if (!v) return;
          try { await api('hearth/rename', { id: f.id, title: v }); f.title = v; closeMenu(); drawList(); toast(t('Renamed'), {}); }
          catch (e) { toast(e.message, { err: true }); }
        };
        menuEl.onclick = e => { if (e.target.closest('[data-act=back]')) menuAct('back', f, m, x, y); else if (e.target.closest('[data-do]')) go(); };
        inp.onkeydown = e => { if (e.key === 'Enter') { e.preventDefault(); go(); } };
        return;
      }
      if (act === 'move') {
        const rows = m.spaces.map(sp => '<button type="button" role="menuitem" class="ctxi" data-space-to="' + esc(sp.id) + '" data-no-i18n><b class="ck">' + (m.space === sp.id ? '\u2713' : '') + '</b><span>' + esc(sp.name) + '</span></button>').join('');
        panel('Move to a folder', rows + '<button type="button" role="menuitem" class="ctxi" data-space-to=""><b class="ck">' + (m.space === '' ? '\u2713' : '') + '</b><span>' + esc(t('No folder')) + '</span></button>');
        menuEl.onclick = async e => {
          if (e.target.closest('[data-act=back]')) return menuAct('back', f, m, x, y);
          const b = e.target.closest('[data-space-to]'); if (!b) return;
          try { await api('hearth/move', { id: f.id, space: b.dataset.spaceTo }); closeMenu(); toast(t('Moved'), {}); await loadFiles(); }
          catch (er) { toast(er.message, { err: true }); }
        };
        return;
      }
      if (act === 'share') {
        const LV = { view: 'Viewer (read only)', comment: 'Commenter', edit: 'Editor' };
        const draw = () => {
          const who = m.guests.length ? '<p class="hint">' + esc(t('Shared with')) + '</p>' + m.guests.map(g => '<div class="ctxg"><span data-no-i18n>' + esc(g.name) + ' <small>' + esc(t(LV[g.level] || g.level)) + (g.expires ? ' ' + esc(g.expires) : '') + '</small></span><button type="button" class="ctxx" data-un="' + esc(g.id) + '" aria-label="' + esc(t('Stop sharing with {x}', { x: g.name })) + '">\u00d7</button></div>').join('') : '<p class="hint">' + esc(t('Only the people who work on it can open it.')) + '</p>';
          panel('Share', who + '<select class="ctxsel" aria-label="' + esc(t('Person')) + '" data-no-i18n><option value="">' + esc(t('Add someone')) + '\u2026</option>' + m.people.map(p => '<option value="' + esc(p.id) + '">' + esc(p.name) + '</option>').join('') + '</select>' +
            '<select class="ctxlv" aria-label="' + esc(t('As')) + '">' + Object.keys(LV).map(k => '<option value="' + k + '">' + esc(t(LV[k])) + '</option>').join('') + '</select>' +
            '<label class="hint">' + esc(t('Until (optional)')) + '<input type="date" class="ctxuntil" aria-label="' + esc(t('Last day')) + '"></label><button type="button" class="btn primary" data-do="share">' + esc(t('Share')) + '</button>');
        };
        draw();
        menuEl.onclick = async e => {
          if (e.target.closest('[data-act=back]')) return menuAct('back', f, m, x, y);
          const un = e.target.closest('[data-un]');
          try {
            if (un) { await api('hearth/unshare', { id: f.id, person: un.dataset.un }); m.guests = m.guests.filter(g => g.id !== un.dataset.un); draw(); return; }
            if (e.target.closest('[data-do]')) {
              const person = menuEl.querySelector('.ctxsel').value; if (!person) return;
              const level = menuEl.querySelector('.ctxlv').value, until = menuEl.querySelector('.ctxuntil').value;
              await api('hearth/share', { id: f.id, person, level, until });
              m.guests = m.guests.filter(g => g.id !== person).concat([{ id: person, name: (m.people.find(p => p.id === person) || {}).name || '', level, expires: until }]);
              draw(); toast(t('Shared'), {});
            }
          } catch (er) { toast(er.message, { err: true }); }
        };
      }
    }
    const rowOf = el => { const tr = el.closest && el.closest('tr[data-id], tr[data-att]'); return tr ? { id: tr.dataset.id || tr.dataset.att, att: !tr.dataset.id } : null; };
    root.addEventListener('contextmenu', e => {
      const r = rowOf(e.target); if (!r || e.shiftKey || (e.target.closest && e.target.closest('input, select, textarea'))) return;
      e.preventDefault(); held = false; openMenu(e.clientX, e.clientY, r);
    });
    root.addEventListener('pointerdown', e => {
      if (e.pointerType === 'mouse') return;
      const r = rowOf(e.target); if (!r) return;
      clearTimeout(pressT); pressAt = { x: e.clientX, y: e.clientY };
      pressT = setTimeout(() => { held = true; openMenu(pressAt.x, pressAt.y, r); }, 480);
    });
    root.addEventListener('pointermove', e => { if (pressAt && Math.hypot(e.clientX - pressAt.x, e.clientY - pressAt.y) > 10) { clearTimeout(pressT); pressAt = null; } });
    for (const ev of ['pointerup', 'pointercancel']) root.addEventListener(ev, () => { clearTimeout(pressT); pressAt = null; });
    root.addEventListener('click', e => { if (held) { held = false; e.preventDefault(); e.stopPropagation(); } }, true);
    document.addEventListener('pointerdown', e => { lastDown = Date.now(); if (menuEl && !menuEl.contains(e.target)) closeMenu(); }, true);
    window.addEventListener('blur', closeMenu);
    root.addEventListener('click', async e => {
      const n = e.target.closest('[data-space]'); if (n) { setMode('hearth'); cur = n.dataset.space; showMode(); drawTree(); H.localFiles.redraw(); return loadFiles(); }
      if (e.target.closest('[data-fconnect]')) { setMode('hearth'); showMode(); H.localFiles.redraw(); return connectForm(''); }
      const find = i => files.find(f => f.id === i);
      let b;
      if ((b = e.target.closest('[data-open-parent]'))) return H.tools.openEditor({ id: b.dataset.openParent, kind: b.dataset.pk });
      if ((b = e.target.closest('[data-open]'))) return openFile(find(b.dataset.open));
      if ((b = e.target.closest('[data-lcopy]'))) return H.localFiles.copyFromHearth(find(b.dataset.lcopy));
      if ((b = e.target.closest('[data-move]'))) return chooseFolder('Move to', async v => { try { await api('hearth/move', { id: b.dataset.move, space: v }); await load(); } catch (x) { toast(x.message, { err: true }); } });
      if ((b = e.target.closest('[data-rename]'))) { const f = find(b.dataset.rename); const el = dialog('<h2>Rename</h2><input id="fnew" style="width:100%" data-no-i18n><div class="btns"><button class="btn" data-close>Cancel</button><button class="btn primary" id="fok">Rename</button></div>'); $('#fnew', el).value = f.title; $('#fok', el).onclick = async () => { const v = $('#fnew', el).value.trim(); el.remove(); if (!v) return; try { await api('hearth/rename', { id: f.id, title: v }); await loadFiles(); } catch (x) { toast(x.message, { err: true }); } }; return; }
      if ((b = e.target.closest('[data-archive]'))) { try { await api('hearth/archive', { id: b.dataset.archive }); toast(t('Archived. You can restore it in Hearth.'), {}); await load(); } catch (x) { toast(x.message, { err: true }); } return; }
    });
    const input = $('[data-fupfile]', root);
    $('[data-fup]', root).onclick = () => { if (!connected) return toast(t('Connect Hearth first'), { err: true }); input.click(); };
    input.onchange = async () => { for (const f of Array.from(input.files)) await upload(f); input.value = ''; await loadFiles(); };
    $('.fdisc', root).onclick = async () => { await api('hearth/disconnect', {}); connected = false; setMode('local'); await load(); };
    $('.fkind', root).onchange = loadFiles;
    $('.fsearch', root).oninput = drawList;
    H.localFiles.init({ side: $('.flocal', root), body, pathEl, active: () => mode === 'local', pick: () => { setMode('local'); showMode(); if (connected) drawTree(); else quietConnect(); }, reloadHearth: load });
    H.tools.filesReload = load;
    root.__load = load;
  },
  shown() { const t = H.tools.list.find(x => x.id === 'files'); if (t && t.root && t.root.__load) t.root.__load(); },
});

// A PDF attachment in a message has Save to Hearth: pick the department or folder and it is filed there, with the sender's file name.
document.addEventListener('click', async e => {
  const b = e.target.closest && e.target.closest('[data-hsave]');
  if (!b) return;
  e.preventDefault();
  let spaces;
  try {
    const st = await api('hearth/status');
    if (!st.connected) { H.tools.show('files'); toast(t('Connect Hearth first'), { err: true }); return; }
    spaces = await api('hearth/tree');
  } catch (x) { toast(x.message, { err: true }); return; }
  const opts = '<option value="">No folder</option>' + spaces.map(s => '<option value="' + esc(s.id) + '" data-no-i18n>' + esc(s.path || s.name) + '</option>').join('');
  const el = dialog('<h2>Save to Hearth</h2><select id="hsel" style="width:100%">' + opts + '</select><div class="btns"><button class="btn" data-close>Cancel</button><button class="btn primary" id="hok">Save to Hearth</button></div>');
  $('#hok', el).onclick = async () => {
    const space = $('#hsel', el).value; el.remove();
    try { const r = await api('hearth/save-attachment', { account: b.dataset.account, msg: b.dataset.msg, att: b.dataset.attid, name: b.dataset.name, space }); toast(r.queued ? t('Hearth is not reachable. It will be sent when it is back.') : t('Saved to Hearth'), {}); }
    catch (x) { toast(x.message, { err: true }); }
  };
});

// The composer's Attach from Hearth: pick a PDF from Hearth Files and it is attached to the message like a file from the computer.
H.attachFromHearth = async function (addFiles) {
  let st, spaces, files = [];
  try { st = await api('hearth/status'); } catch (e) { toast(e.message, { err: true }); return; }
  if (!st.connected) { toast(t('Connect Hearth first'), { err: true }); return; }
  try { spaces = await api('hearth/tree'); } catch (e) { toast(e.message, { err: true }); return; }
  const el = dialog('<h2>Attach from Hearth</h2><select id="asel" style="width:100%"><option value="">All files</option>' + spaces.map(s => '<option value="' + esc(s.id) + '" data-no-i18n>' + esc(s.path || s.name) + '</option>').join('') + '</select><div class="alist" role="listbox" aria-label="PDF files" style="margin:10px 0;max-height:300px;overflow:auto"></div><div class="btns"><button class="btn" data-close>Cancel</button></div>');
  const list = $('.alist', el);
  const draw = () => { list.innerHTML = files.length ? files.map(f => '<button class="fnode" data-aid="' + esc(f.id) + '" role="option" style="width:100%"><span data-no-i18n>' + esc(f.title || 'Untitled') + '</span><i data-no-i18n>' + esc(f.author) + '</i></button>').join('') : '<p class="hint">No files here</p>'; };
  const load = async () => { try { files = await api('hearth/files?kind=pdf&space=' + encodeURIComponent($('#asel', el).value)); } catch (e) { files = []; toast(e.message, { err: true }); } draw(); };
  $('#asel', el).onchange = load;
  list.onclick = async e => {
    const b = e.target.closest('[data-aid]'); if (!b) return;
    const f = files.find(x => x.id === b.dataset.aid);
    try {
      const r = await fetch('/api/hearth/file?id=' + encodeURIComponent(f.id), { headers: TOKEN ? { 'X-Token': TOKEN } : {} });
      if (!r.ok) throw new Error((await r.json().catch(() => ({}))).error || 'could not attach it');
      const blob = await r.blob();
      addFiles([new File([blob], (f.title || 'file').replace(/\.pdf$/i, '') + '.pdf', { type: 'application/pdf' })]);
      el.remove();
    } catch (x) { toast(x.message, { err: true }); }
  };
  load();
};
