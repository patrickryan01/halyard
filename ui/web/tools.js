// The app rail: one thin column of icons on the far left, one click per tool. Mail is the window as it always was; every
// other tool opens full window with its own left panel and its own New button where Compose is in Mail. A tool is added
// by H.tools.add({ id, name, icon, key, mount }), so each one drops into the same rail, the same tab strip and Ctrl+1 to 6.
H.tools = (function () {
  const list = [];
  let cur = 'mail';
  let prev = 'mail'; // the view the person was in before this one, which a Back arrow returns to
  const rail = document.createElement('nav');
  rail.id = 'rail'; rail.className = 'rail'; rail.setAttribute('aria-label', 'Tools');
  const view = document.createElement('section');
  view.id = 'toolview'; view.className = 'toolview'; view.hidden = true;
  document.body.append(rail, view);
  document.body.classList.add('hasrail');

  function draw() {
    rail.innerHTML = list.filter(t => !(t.hidden && t.hidden())).map(t => '<button class="railbtn' + (t.id === cur ? ' on' : '') + '" data-tool="' + t.id + '" title="' + esc(t.name) + '" aria-label="' + esc(t.name) + '"' + (t.id === cur ? ' aria-current="page"' : '') + '>' + t.icon + '<span' + (t.plain ? ' data-no-i18n' : '') + '>' + esc(t.name) + '</span>' + (t.badge && t.badge() > 0 ? '<i class="railbadge" aria-label="' + t.badge() + ' unread">' + (t.badge() > 99 ? '99+' : t.badge()) + '</i>' : '') + '</button>').join('');
  }
  function show(id) {
    const t = list.find(x => x.id === id);
    if (!t || (t.hidden && t.hidden())) return;
    if (id !== cur) prev = cur;
    cur = id;
    view.hidden = id === 'mail';
    document.getElementById('app').inert = id !== 'mail'; // the window behind a tool is out of reach of Tab and screen readers
    if (id !== 'mail') { if (!t.mounted) { t.mounted = true; view.append(t.root = document.createElement('div')); t.root.className = 'toolroot'; t.mount(t.root); } for (const x of list) if (x.root) x.root.hidden = x !== t; }
    draw();
    if (id === 'mail' && typeof render === 'function') render();
    if (t.shown) t.shown();
  }
  // An editor drawn by Hearth inside a tab holds the keyboard, so it hands Ctrl+1 to 6 up to the window with a message.
  window.addEventListener('message', e => {
    if (!e.data || e.data.halyard !== 'tool' || !/^http:\/\/127\.0\.0\.1:\d+$/.test(e.origin)) return;
    const t = list.find(x => String(x.key) === String(e.data.key));
    if (t) show(t.id);
  });
  rail.addEventListener('click', e => { const b = e.target.closest('[data-tool]'); if (b) show(b.dataset.tool); });
  return {
    list, show, draw, current: () => cur,
    // Back from an editor: the mail or file list the person came from, or Mail when they came from nowhere.
    back() { show(prev && prev !== cur && list.some(x => x.id === prev) ? prev : 'mail'); },
    add(t) {
      list.push(t); list.sort((a, b) => (a.order || a.key) - (b.order || b.key)); draw();
      cmd('tool-' + t.id, 'Go to ' + t.name, t.key ? 'Ctrl+' + t.key : '', () => show(t.id));
    },
  };
})();

H.tools.add({ id: 'mail', name: 'Mail', key: 1, icon: IC.mail });

// ---------- PDF: open a PDF from the computer, one tab each, in the whole window ----------
const PDF_ICON = '<svg viewBox="0 0 24 24"><path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8l-6-6zm-1 7V3.500L18.500 9H13zM8 13h8v1.500H8V13zm0 3h8v1.500H8V16z"/></svg>';
H.tools.add({
  id: 'pdf', name: 'PDF', key: 5, icon: PDF_ICON,
  mount(root) {
    root.innerHTML = '<aside class="toolside"><button class="btn primary newbtn" data-openpdf aria-label="Open a PDF" title="Open a PDF"><b class="plus">+</b><span class="lbl">Open a PDF</span></button><input type="file" accept="application/pdf,.pdf" multiple hidden data-pdffile><p class="hint lbl">Open a PDF from your computer. Mark it up, fill it in, sign it, redact it, and save it where you like.</p></aside>' +
      '<div class="toolmain"><div class="tabbar"><button class="tabback" data-back aria-label="Back" title="Back"><svg viewBox="0 0 24 24" width="20" height="20" aria-hidden="true" focusable="false"><path d="M20 11H7.830l5.590-5.590L12 4l-8 8 8 8 1.410-1.410L7.830 13H20v-2z" fill="currentColor"/></svg></button><div class="tabstrip" role="tablist"></div></div><div class="tabhosts"><div class="empty"><div><h2 style="font-weight:500">No PDF open</h2></div></div></div></div>';
    root.querySelector('[data-back]').onclick = () => H.tools.back();
    const tabs = root.querySelector('.tabstrip'), hosts = root.querySelector('.tabhosts');
    const open = [];
    const side = root.querySelector('.toolside');
    const slim = () => side.classList.toggle('slim', open.length > 0);
    const pick = i => { open.forEach((o, j) => { o.host.hidden = j !== i; o.tab.classList.toggle('on', j === i); o.tab.setAttribute('aria-selected', j === i); }); };
    async function add(file, meta) {
      const host = document.createElement('div'); host.className = 'pdfhost tabhost';
      const tab = document.createElement('button'); tab.className = 'tab'; tab.setAttribute('role', 'tab');
      const label = document.createElement('span'); label.textContent = file.name; label.setAttribute('data-no-i18n', '');
      const x = document.createElement('i'); x.className = 'x'; x.setAttribute('role', 'button'); x.setAttribute('aria-label', 'Close'); x.textContent = '\u00d7';
      tab.append(label, x);
      const url = URL.createObjectURL(file);
      const entry = { host, tab, url };
      if (!open.length) hosts.querySelector('.empty') && hosts.querySelector('.empty').remove();
      open.push(entry); tabs.append(tab); hosts.append(host); slim();
      tab.onclick = e => { const i = open.indexOf(entry); if (e.target === x) { open.splice(i, 1); tab.remove(); host.remove(); URL.revokeObjectURL(url); slim(); if (!open.length) hosts.innerHTML = '<div class="empty"><div><h2 style="font-weight:500">No PDF open</h2></div></div>'; else pick(Math.max(0, i - 1)); } else pick(i); };
      pick(open.length - 1);
      try { const viewer = await mountPdf(host, url); if (meta && meta.hearthId) addHearthSave(host, viewer, meta, file.name, file); else if (meta && meta.local) addLocalSave(host, viewer, meta, file); } catch (e) { toast(t('Could not open {x}', { x: file.name }), { err: true }); tab.onclick({ target: x }); }
    }
    const input = root.querySelector('[data-pdffile]');
    root.querySelector('[data-openpdf]').onclick = () => input.click();
    input.onchange = async () => { for (const f of Array.from(input.files)) await add(f); input.value = ''; };
    root.addEventListener('dragover', e => e.preventDefault());
    root.addEventListener('drop', async e => { e.preventDefault(); for (const f of Array.from(e.dataTransfer.files)) if (/pdf$/i.test(f.type) || /\.pdf$/i.test(f.name)) await add(f); });
    H.tools.openPdfFile = add;
    H.tools.openPdfDialog = () => input.click();
  },
});

// a PDF handed to the program (double click, "open with", the command line) opens in the PDF tool
if (window.runtime && window.runtime.EventsOn) window.runtime.EventsOn('openpdf', async f => {
  if (!f || !f.id) return;
  try {
    const r = await fetch('/api/office/localpdf?id=' + encodeURIComponent(f.id), { headers: TOKEN ? { 'X-Token': TOKEN } : {} });
    if (!r.ok) throw new Error('could not read the PDF');
    H.tools.show('pdf'); await H.tools.openPdfFile(new File([await r.blob()], f.name || 'file.pdf', { type: 'application/pdf' }));
  } catch (e) { toast(e.message, { err: true }); }
});

cmd('tool-pdf-open', 'Open a PDF', 'Ctrl+O', () => { H.tools.show('pdf'); if (H.tools.openPdfDialog) H.tools.openPdfDialog(); });

// A PDF opened from Files on this computer gets Save, which writes the edited file back to the same place on disk, whole or not at all.
function addLocalSave(host, viewer, meta, file) {
  const b = document.createElement('button');
  b.className = 'btn primary hearthsave'; b.textContent = t('Save');
  host.style.position = 'relative'; host.append(b);
  b.onclick = async () => {
    b.disabled = true;
    try {
      const reg = await viewer.registry;
      const data = await reg.getPlugin('export').provides().saveAsCopy().toPromise();
      const orig = new Uint8Array(await file.arrayBuffer());
      const chk = await fetch('/api/office/pdfcheck?n=' + orig.length, { method: 'POST', body: new Blob([orig, data]), headers: TOKEN ? { 'X-Token': TOKEN } : {} });
      if (!chk.ok) { const cj = await chk.json().catch(() => ({})); throw new Error(cj.error || 'could not check the PDF before saving it'); }
      const r = await fetch('/api/files/write?root=' + encodeURIComponent(meta.local.root) + '&path=' + encodeURIComponent(meta.local.path), { method: 'POST', body: new Blob([data], { type: 'application/pdf' }), headers: TOKEN ? { 'X-Token': TOKEN } : {} });
      const j = await r.json().catch(() => ({}));
      if (!r.ok) throw new Error(j.error || 'could not save it');
      toast(t('Saved'), {});
    } catch (e) { toast(e.message, { err: true }); } finally { b.disabled = false; }
  };
}

// A PDF opened from Hearth Files gets a Save to Hearth button that puts the edited file back on the same file in Hearth.
function addHearthSave(host, viewer, meta, name, file) {
  const b = document.createElement('button');
  b.className = 'btn primary hearthsave'; b.textContent = 'Save to Hearth';
  host.style.position = 'relative'; host.append(b);
  b.onclick = async () => {
    b.disabled = true;
    try {
      const reg = await viewer.registry;
      const data = await reg.getPlugin('export').provides().saveAsCopy().toPromise();
      // a signed PDF is saved as the file it was with the change added after it, so its signature stays valid; a change inside a signed field, or a save that
      // would void a signature, is refused here with the words that say so
      const orig = new Uint8Array(await file.arrayBuffer());
      const chk = await fetch('/api/office/pdfcheck?n=' + orig.length, { method: 'POST', body: new Blob([orig, data]), headers: TOKEN ? { 'X-Token': TOKEN } : {} });
      if (!chk.ok) { const cj = await chk.json().catch(() => ({})); throw new Error(cj.error || 'could not check the PDF before saving it'); }
      const r = await fetch('/api/hearth/save?id=' + encodeURIComponent(meta.hearthId) + '&name=' + encodeURIComponent(name), { method: 'POST', body: new Blob([data], { type: 'application/pdf' }), headers: TOKEN ? { 'X-Token': TOKEN } : {} });
      const j = await r.json().catch(() => ({}));
      if (!r.ok) throw new Error(j.error || 'could not save it');
      toast(j.queued ? t('Hearth is not reachable. It will be sent when it is back.') : t('Saved to Hearth'), {});
    } catch (e) { toast(e.message, { err: true }); } finally { b.disabled = false; }
  };
}
