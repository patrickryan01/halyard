// Documents, Sheets and Slides in the window. Each is Hearth's own editor, drawn on its own without Hearth's menu and top bar, with
// Hearth's File, Edit, View, Insert, Format and Tools menu bar, live editing, and Download as PDF, docx, xlsx, pptx and the rest in its
// File menu. The window opens it through a loopback door to the signed-in Hearth (internal/hearthproxy), so the editor is exactly as
// capable as Hearth's own. One tab per open file; Hearth's Files tool opens its documents, sheets and slides here too. Documents also opens
// files from this computer (a .docx, .odt, .rtf, .md or .txt), with no network: the same editor, served from the program itself
// (internal/office), saving to the file with the computer's own save window.
(function () {
  const ICON = {
    doc: '<svg viewBox="0 0 24 24"><path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8l-6-6zm-1 7V3.500L18.500 9H13zM8 12h8v1.500H8V12zm0 3h8v1.500H8V15z"/></svg>',
    sheet: '<svg viewBox="0 0 24 24"><path d="M4 3h16a1 1 0 0 1 1 1v16a1 1 0 0 1-1 1H4a1 1 0 0 1-1-1V4a1 1 0 0 1 1-1zm1 2v4h6V5H5zm8 0v4h6V5h-6zM5 11v3h6v-3H5zm8 0v3h6v-3h-6zM5 16v3h6v-3H5zm8 0v3h6v-3h-6z"/></svg>',
    deck: '<svg viewBox="0 0 24 24"><path d="M3 4h18a1 1 0 0 1 1 1v11a1 1 0 0 1-1 1h-8v2h3v2H8v-2h3v-2H3a1 1 0 0 1-1-1V5a1 1 0 0 1 1-1zm1 2v9h16V6H4z"/></svg>',
  };
  // The files that closing would lose something from, as the server sees them. It writes every changed file that has a place first, so only new files and failed writes come back.
  const unsaved = async () => { const r = await api('office/unsaved', {}); return Array.isArray(r) ? r : []; };
  // Asks what to do about unsaved files: 'save', 'discard' or 'cancel'.
  function askSave(names) {
    return new Promise(res => {
      const msg = names.length === 1 ? t('Save changes to {name}?', { name: names[0] }) : t('Save changes to {n} files?', { n: names.length });
      const d = dialog('<h2></h2><div class="btns"><button class="btn" data-a="cancel">Cancel</button><button class="btn" data-a="discard">Don\'t save</button><button class="btn primary" data-a="save">Save</button></div>', el => {
        el.querySelector('h2').textContent = msg;
        el.querySelectorAll('[data-a]').forEach(b => b.onclick = () => { el.remove(); res(b.dataset.a); });
      }, true);
      d.querySelector('[data-a=save]').focus();
    });
  }
  const NAME = { doc: 'Documents', sheet: 'Sheets', deck: 'Slides' };
  const ONE = { doc: 'Document', sheet: 'Sheet', deck: 'Slides' };
  const KEY = { doc: 2, sheet: 3, deck: 4 };
  const tools = {};
  // every kind opens files from this computer, with no network
  const LOCAL = { doc: true, sheet: true, deck: true };

  function make(kind) {
    H.tools.add({
      id: kind, plain: true, name: NAME[kind], key: KEY[kind], icon: ICON[kind],
      mount(root) {
        root.innerHTML = '<aside class="toolside"><button class="btn primary newbtn" data-new aria-label="New" title="New"><b class="plus">+</b><span class="lbl">New</span></button>' +
          (LOCAL[kind] ? '<button class="btn openbtn" data-openfile aria-label="Open a file" title="Open a file"><span class="lbl">Open a file</span></button>' : '') +
          '<nav class="edlist lbl" aria-label="' + NAME[kind] + '"></nav><p class="hint lbl edhint"></p></aside>' +
          '<div class="toolmain"><div class="tabbar"><button class="tabback" data-back aria-label="Back" title="Back"><svg viewBox="0 0 24 24" width="20" height="20" aria-hidden="true" focusable="false"><path d="M20 11H7.830l5.590-5.590L12 4l-8 8 8 8 1.410-1.410L7.830 13H20v-2z" fill="currentColor"/></svg></button><div class="tabstrip" role="tablist"></div></div><div class="tabhosts"><div class="empty"><div><h2 style="font-weight:500">No ' + NAME[kind].toLowerCase() + ' open</h2></div></div></div></div>';
        const side = $('.toolside', root), list = $('.edlist', root), hint = $('.edhint', root), tabs = $('.tabstrip', root), hosts = $('.tabhosts', root);
        const open = [];
        const entries = open;
        const slim = () => side.classList.toggle('slim', open.length > 0);
        const pick = i => open.forEach((o, j) => { o.host.hidden = j !== i; o.tab.classList.toggle('on', j === i); o.tab.setAttribute('aria-selected', j === i); });
        async function openFile(f) {
          const have = open.findIndex(o => o.id === f.id);
          if (have >= 0) return pick(have);
          let url;
          if (f.local) url = f.url;
          else try { url = (await api('hearth/editor?kind=' + kind + '&id=' + encodeURIComponent(f.id))).url; } catch (e) { return toast(e.message, { err: true }); }
          const host = document.createElement('div'); host.className = 'edhost tabhost';
          const frame = document.createElement('iframe'); frame.className = 'edframe'; frame.title = f.title || ONE[kind]; frame.src = url;
          frame.setAttribute('allow', 'clipboard-read; clipboard-write; fullscreen');
          host.append(frame);
          const tab = document.createElement('button'); tab.className = 'tab'; tab.setAttribute('role', 'tab');
          const label = document.createElement('span'); label.textContent = f.title || 'Untitled'; label.setAttribute('data-no-i18n', '');
          const x = document.createElement('i'); x.className = 'x'; x.setAttribute('role', 'button'); x.setAttribute('aria-label', 'Close'); x.textContent = '\u00d7';
          tab.append(label, x);
          const entry = { id: f.id, host, tab, label, frame, local: !!f.local, dirty: false, title: f.title || 'Untitled' };
          const empty = hosts.querySelector('.empty'); if (empty) empty.remove();
          open.push(entry); tabs.append(tab); hosts.append(host); slim();
          // Asks whether this file is a new one left empty and removes it if so (a local one is only dropped, since it was never on disk; one in
          // Hearth is archived there, restorable). The program that holds the file decides, so a file with anything in it answers no.
          async function discardEmpty() {
            try {
              if (entry.local) { const r = await api('office/discard-blank', { id: entry.id }); return !!(r && r.dropped); }
              const r = await api('hearth/discard-empty', { id: entry.id }); return !!(r && r.discarded);
            } catch (e) { return false; }
          }
          function removeTab() {
            const j = open.indexOf(entry); if (j < 0) return;
            open.splice(j, 1); tab.remove(); host.remove(); slim();
            if (!open.length) hosts.innerHTML = '<div class="empty"><div><h2 style="font-weight:500">No ' + NAME[kind].toLowerCase() + ' open</h2></div></div>'; else pick(Math.max(0, j - 1));
            if (!entry.local) load();
          }
          async function closeEntry() {
            // the server knows whether this file has edits that are not on disk (the tab's flag can be a step behind), and writes the ones that have a place
            const left = entry.local ? await unsaved().catch(() => entry.dirty ? [{ id: entry.id }] : []) : [];
            const mine = left.find(x => x.id === entry.id);
            if (mine) {
              entry.dirty = true;
              const a = await askSave([mine.title || entry.title]);
              if (a === 'cancel') return false;
              if (a === 'save' && !(await saveEntry(entry))) return false;
            }
            if (!entry.dirty && (await discardEmpty())) return removeTab(), true;
            if (entry.local) api('office/close', { id: entry.id }).catch(() => {});
            removeTab();
            return true;
          }
          entry.discardEmpty = async () => { if (entry.dirty || !(await discardEmpty())) return false; removeTab(); return true; };
          entry.close = closeEntry;
          tab.onclick = async e => {
            const i = open.indexOf(entry);
            if (e.target !== x) return pick(i);
            await closeEntry();
          };
          pick(open.length - 1);
        }
        async function load() {
          let st; try { st = await api('hearth/status'); } catch (e) { st = { connected: false }; }
          if (!st.connected) { list.innerHTML = ''; hint.textContent = LOCAL[kind] ? t('On this computer') : t('Connect Hearth first'); return; }
          hint.textContent = '';
          let fs = []; try { fs = await api('hearth/files?space=&kind=' + kind); } catch (e) { toast(e.message, { err: true }); }
          list.innerHTML = fs.slice(0, 60).map(f => '<button class="edrow" data-id="' + esc(f.id) + '" data-no-i18n title="' + esc(f.author || '') + '">' + esc(f.title || 'Untitled') + '</button>').join('');
          list._files = fs;
        }
        list.addEventListener('click', e => { const b = e.target.closest('[data-id]'); if (b) openFile((list._files || []).find(f => f.id === b.dataset.id)); });
        // Back: leave the editor for the view the person came from. A new file left empty goes with it, removed by whatever holds it; one with something in it stays open as a tab.
        $('[data-back]', root).onclick = async () => {
          const en = open[open.findIndex(o => !o.host.hidden)];
          if (en) await en.discardEmpty();
          H.tools.back();
        };
        $('[data-new]', root).onclick = async () => {
          try {
            let st; try { st = await api('hearth/status'); } catch (e) { st = { connected: false }; }
            if (LOCAL[kind] && !st.connected) { const f = await api('office/new', { kind, title: '' }); return openFile({ ...f, local: true }); }
            const f = await api('hearth/create', { kind, title: 'Untitled ' + ONE[kind].toLowerCase(), space: '' }); await load(); await openFile(f);
          }
          catch (e) { toast(e.message, { err: true }); }
        };
        async function openLocal(f) { await openFile({ ...f, local: true }); }
        const ob = $('[data-openfile]', root);
        if (ob) ob.onclick = async () => {
          try { const f = await api('office/open', { kind }); if (f && !f.cancelled) await openLocal(f); }
          catch (e) { toast(e.message, { err: true }); }
        };
        // the editor tells its tab when the file changed or was saved, or got a new name
        window.addEventListener('message', ev => {
          const m = ev.data;
          if (!m || m.halyard !== 'doc') return;
          const en = entries.find(o => o.frame && o.frame.contentWindow === ev.source);
          if (!en) return;
          if (m.info) { en.title = m.info.title || en.title; en.label.textContent = en.title; en.dirty = !!m.info.dirty; }
          if (typeof m.dirty === 'boolean') en.dirty = m.dirty;
          en.tab.classList.toggle('dirty', en.dirty);
        });
        async function saveEntry(en) {
          try { const r = await api('office/save', { id: en.id }); if (r.cancelled) return false; en.dirty = false; en.tab.classList.remove('dirty'); if (r.info) { en.title = r.info.title; en.label.textContent = en.title; } return true; }
          catch (e) { toast(e.message, { err: true }); return false; }
        }
        // the server saves an open file by itself a minute after an edit: the tab's dot follows the server, so it clears when that happens
        setInterval(async () => {
          if (!entries.some(o => o.local)) return;
          let ls; try { ls = await api('office/list?kind=' + kind); } catch (e) { return; }
          if (!Array.isArray(ls)) return;
          for (const en of entries) {
            if (!en.local) continue;
            const i = ls.find(x => x.id === en.id);
            if (i && en.dirty !== !!i.dirty) { en.dirty = !!i.dirty; en.tab.classList.toggle('dirty', en.dirty); }
          }
        }, 5000);
        tools[kind] = { openFile, openLocal, load, entries, saveEntry };
        load();
      },
      shown() { if (tools[kind]) tools[kind].load(); },
    });
  }
  for (const k of ['doc', 'sheet', 'deck']) make(k);
  // a file opens in the tool its kind belongs to, whether or not that tool has been drawn yet (showing it draws it)
  async function openIn(f) { const k = ['doc', 'sheet', 'deck'].includes(f.kind) ? f.kind : 'doc'; H.tools.show(k); for (let i = 0; i < 40 && !tools[k]; i++) await new Promise(r => setTimeout(r, 50)); if (tools[k]) await tools[k].openLocal(f); }
  // a Hearth file an assistant asked to open (Hearth sends it down the live stream): it opens in the tool its kind belongs to, as Files opens it
  async function openHearth(f) { const k = ['doc', 'sheet', 'deck'].includes(f.kind) ? f.kind : 'doc'; H.tools.show(k); for (let i = 0; i < 40 && !tools[k]; i++) await new Promise(r => setTimeout(r, 50)); if (tools[k]) await tools[k].openFile({ id: f.id, title: f.title }); }
  H.openHearth = openHearth;
  H.openLocal = openIn;
  // an editor's own Open a file asks the window to open what was chosen
  window.addEventListener('message', ev => { const m = ev.data; if (m && m.halyard === 'openfile' && m.file && ev.source) openIn(m.file); });
  // a file handed to the program (double click, "open with", the command line) opens in Documents; closing the window with unsaved changes asks first
  if (window.runtime && window.runtime.EventsOn) {
    window.runtime.EventsOn('openfile', async f => { if (!f || !f.id) return; await openIn(f); });
    window.runtime.EventsOn('beforeclose', async () => {
      // a file made in Hearth from here and left empty is archived there before the window goes (a local one was never on disk)
      const sweep = () => Promise.all(['doc', 'sheet', 'deck'].flatMap(k => ((tools[k] && tools[k].entries) || []).filter(o => !o.local && o.discardEmpty).map(o => o.discardEmpty())));
      // the server lists what is still unsaved after writing every changed file that has a place; a tab's own flag is never trusted
      let left; try { left = await unsaved(); } catch (e) { left = null; }
      const dirty = ['doc', 'sheet', 'deck'].flatMap(k => ((tools[k] && tools[k].entries) || []).map(o => ({ o, k }))).filter(x => x.o.local && (left ? left.some(l => l.id === x.o.id) : x.o.dirty)).map(x => ({ ...x.o, kind: x.k }));
      if (!dirty.length) { await sweep().catch(() => {}); return api('office/quit', {}).catch(() => {}); }
      const a = await askSave(dirty.map(o => o.title));
      if (a === 'cancel') return;
      if (a === 'save') for (const o of dirty) if (!(await tools[o.kind].saveEntry(o))) return;
      await sweep().catch(() => {});
      api('office/quit', {}).catch(() => {});
    });
  }
  // Hearth's Files tool, and anything else, opens a file in its own editor with this.
  H.tools.openEditor = async f => { H.tools.show(f.kind); if (tools[f.kind]) await tools[f.kind].openFile(f); };
})();
