// Hearth Files in the window: the departments and folders on the left, the files in the one you pick on the right, with the author,
// size and date of each. Nothing is synced to the computer. Halyard reads and writes Hearth through its own token API, one copy of every
// file stays in Hearth, and a PDF opens in the PDF tool where Save to Hearth puts it back.
const FILES_ICON = '<svg viewBox="0 0 24 24"><path d="M10 4H4a2 2 0 0 0-2 2v12a2 2 0 0 0 2 2h16a2 2 0 0 0 2-2V8a2 2 0 0 0-2-2h-8l-2-2z"/></svg>';
H.tools.add({
  id: 'files', name: 'Files', key: 6, icon: FILES_ICON,
  mount(root) {
    root.innerHTML = '<aside class="toolside"><button class="btn primary newbtn" data-fup aria-label="Upload a PDF" title="Upload a PDF"><b class="plus">+</b><span class="lbl">Upload a PDF</span></button><input type="file" accept="application/pdf,.pdf" multiple hidden data-fupfile>' +
      '<nav class="ftree lbl" aria-label="Folders"></nav><p class="hint lbl fwho"></p><button class="btn lbl fdisc" hidden>Disconnect Hearth</button></aside>' +
      '<div class="toolmain"><div class="fbar"><h2 class="fpath"></h2><select class="fkind" aria-label="Show"><option value="">All files</option><option value="doc">Documents</option><option value="sheet">Sheets</option><option value="deck">Slides</option><option value="pdf">PDF</option><option value="attached">Attached files</option></select><input class="fsearch" type="search" placeholder="Search" aria-label="Search files"></div><div class="fbody"></div></div>';
    const tree = $('.ftree', root), body = $('.fbody', root), pathEl = $('.fpath', root), who = $('.fwho', root);
    let spaces = [], cur = '', files = [], connected = false, hearthUrl = '';
    const KIND = { doc: 'Documents', sheet: 'Sheets', deck: 'Slides', pdf: 'PDF' };
    const size = n => !n ? '' : n < 1024 ? n + ' B' : n < 1 << 20 ? Math.round(n / 1024) + ' KB' : (n / (1 << 20)).toFixed(1) + ' MB';
    // a stored file that hangs on a task, a work order, a page or a report: shown beside the documents, with its author and what it is attached to
    const attType = a => /^image\//.test(a.content_type) ? 'Picture' : /pdf/.test(a.content_type) ? 'PDF' : /^video\//.test(a.content_type) ? 'Video' : /^audio\//.test(a.content_type) ? 'Audio' : ((a.filename || '').split('.').pop() || 'File').toUpperCase().slice(0, 6);
    const asRow = a => ({ attached: true, id: a.id, doc: a.parent.id, parentKind: a.parent.kind, parentTitle: a.parent.title, title: a.filename, author: a.author, space_id: a.space_id || '', size: a.size, updated_at: a.created_at, ctype: a.content_type, label: attType(a) });
    const when = s => { const d = new Date(s); return isNaN(d) ? '' : d.toLocaleDateString(undefined, { year: 'numeric', month: 'short', day: 'numeric' }); };

    function connectForm(msg) {
      tree.innerHTML = ''; who.textContent = ''; pathEl.textContent = 'Files'; $('.fdisc', root).hidden = true;
      body.innerHTML = '<div class="fconn"><h2 style="font-weight:500">Connect Hearth</h2><p class="hint">Your files stay in Hearth, organized by department and folder. Make a token in Hearth (Settings, API tokens), then paste it here with your Hearth address.</p>' +
        (msg ? '<p class="ferr" role="alert">' + esc(msg) + '</p>' : '') +
        '<label class="l" for="hurl">Hearth address</label><input id="hurl" type="url" placeholder="https://hearth.example.com" autocomplete="off"><label class="l" for="htok">Token</label><input id="htok" type="password" autocomplete="off"><div class="btns"><button class="btn primary" id="hgo">Connect</button></div></div>';
      $('#hgo', body).onclick = async () => {
        try { await api('hearth/connect', { url: $('#hurl', body).value, token: $('#htok', body).value }); await load(); }
        catch (e) { connectForm(e.message); }
      };
    }
    function drawTree() {
      const kids = id => spaces.filter(s => (s.parent_id || '') === id);
      const row = (s, d) => '<button class="fnode' + (cur === s.id ? ' on' : '') + '" data-space="' + esc(s.id) + '" style="padding-left:' + (10 + d * 14) + 'px"><span>' + esc(s.name) + '</span><i>' + (s.documents || '') + '</i></button>' + kids(s.id).map(k => row(k, d + 1)).join('');
      tree.innerHTML = '<button class="fnode' + (cur === '' ? ' on' : '') + '" data-space="" style="padding-left:10px"><span>All files</span></button>' + kids('').map(s => row(s, 0)).join('');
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
          '<td class="facts"><button class="btn" data-move="' + esc(f.id) + '">Move</button> <button class="btn" data-rename="' + esc(f.id) + '">Rename</button> <button class="btn" data-archive="' + esc(f.id) + '">Archive</button></td></tr>').join('') + '</tbody></table>';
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
      if (!connected) return connectForm(st.error || '');
      who.textContent = t('Signed in to Hearth as {x}', { x: st.name }) + (st.offline ? ' ' + t('Hearth is not reachable. Showing what was kept.') : '') + (st.queued ? ' ' + t('{n} waiting to send', { n: st.queued }) : ''); $('.fdisc', root).hidden = false;
      try { spaces = await api('hearth/tree'); } catch (e) { spaces = []; }
      drawTree(); await loadFiles();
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
    root.addEventListener('click', async e => {
      const n = e.target.closest('[data-space]'); if (n) { cur = n.dataset.space; drawTree(); return loadFiles(); }
      const find = i => files.find(f => f.id === i);
      let b;
      if ((b = e.target.closest('[data-open-parent]'))) return H.tools.openEditor({ id: b.dataset.openParent, kind: b.dataset.pk });
      if ((b = e.target.closest('[data-open]'))) return openFile(find(b.dataset.open));
      if ((b = e.target.closest('[data-move]'))) return chooseFolder('Move to', async v => { try { await api('hearth/move', { id: b.dataset.move, space: v }); await load(); } catch (x) { toast(x.message, { err: true }); } });
      if ((b = e.target.closest('[data-rename]'))) { const f = find(b.dataset.rename); const el = dialog('<h2>Rename</h2><input id="fnew" style="width:100%" data-no-i18n><div class="btns"><button class="btn" data-close>Cancel</button><button class="btn primary" id="fok">Rename</button></div>'); $('#fnew', el).value = f.title; $('#fok', el).onclick = async () => { const v = $('#fnew', el).value.trim(); el.remove(); if (!v) return; try { await api('hearth/rename', { id: f.id, title: v }); await loadFiles(); } catch (x) { toast(x.message, { err: true }); } }; return; }
      if ((b = e.target.closest('[data-archive]'))) { try { await api('hearth/archive', { id: b.dataset.archive }); toast(t('Archived. You can restore it in Hearth.'), {}); await load(); } catch (x) { toast(x.message, { err: true }); } return; }
    });
    const input = $('[data-fupfile]', root);
    $('[data-fup]', root).onclick = () => { if (!connected) return toast(t('Connect Hearth first'), { err: true }); input.click(); };
    input.onchange = async () => { for (const f of Array.from(input.files)) await upload(f); input.value = ''; await loadFiles(); };
    $('.fdisc', root).onclick = async () => { await api('hearth/disconnect', {}); connected = false; connectForm(''); };
    $('.fkind', root).onchange = loadFiles;
    $('.fsearch', root).oninput = drawList;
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
