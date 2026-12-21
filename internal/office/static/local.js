// Halyard's own part of the editor page: what turns Hearth's editor into one for a file on this computer. The editor saves its edits to
// the server in this window on its own; this gives it the computer's save and export, so a document is a file that lands where the person
// chooses, and gives the window's keys (Ctrl+S saves, Ctrl+Shift+S saves as).
(function () {
  var id = document.body.getAttribute('data-doc');
  function say(t) { var el = document.querySelector('.rd-saved'); if (el) el.textContent = t; }
  function post(path, body) {
    return fetch(path, { method: 'POST', credentials: 'same-origin', headers: { 'Content-Type': 'application/json' }, body: body || '{}' }).then(function (r) { return r.json(); });
  }
  function note(info) { try { window.parent.postMessage({ halyard: 'doc', info: info }, '*'); } catch (e) { } }
  function save(as) {
    say('Saving');
    return post('/local/' + id + (as ? '/saveas' : '/save')).then(function (j) {
      if (j.cancelled) { say(''); return; }
      if (j.error) { say(j.error); return; }
      say('Saved to ' + j.path); note(j);
    }).catch(function () { say('Not saved'); });
  }
  // the editor's own Download as ... makes a file in the page; here it goes to a place the person picks, with the computer's save window
  var realFetch = window.fetch.bind(window);
  window.fetch = function (input, init) {
    var url = typeof input === 'string' ? input : (input && input.url) || '';
    var m = /^\/documents\/[^/]+\/export\/([a-z]+)/.exec(url);
    if (m && init && init.method === 'POST') {
      return realFetch('/local/' + id + '/export/' + m[1], init).then(function (r) { return r.json(); }).then(function (j) {
        if (j.cancelled) { say(''); return new Response('', { status: 200, headers: { 'X-Halyard-Skip': '1' } }); }
        if (j.error) { say(j.error); return new Response('', { status: 500 }); }
        say('Saved ' + j.path);
        return new Response('', { status: 200, headers: { 'X-Halyard-Skip': '1', 'Content-Disposition': 'attachment; filename="' + String(j.path).split(/[\\/]/).pop() + '"' } });
      });
    }
    var p = realFetch(input, init);
    if (init && init.method === 'POST' && /^\/collab\/[^/]+\/ops/.test(url)) {
      p.then(function (r) { if (r.ok) { r.clone().json().then(function (j) { try { window.parent.postMessage({ halyard: 'doc', dirty: !!j.dirty }, '*'); } catch (e) { } }).catch(function () { }); } }).catch(function () { });
    }
    return p;
  };
  // the editor then tries to hand the page a file to download: the file is already where the person put it
  document.addEventListener('click', function (e) {
    var a = e.target && e.target.closest && e.target.closest('a[download]');
    if (a && /^blob:/.test(a.href)) { e.preventDefault(); e.stopPropagation(); }
  }, true);
  document.addEventListener('keydown', function (e) {
    if ((e.ctrlKey || e.metaKey) && !e.altKey && (e.key === 's' || e.key === 'S')) { e.preventDefault(); e.stopPropagation(); save(e.shiftKey); return; }
    if ((e.ctrlKey || e.metaKey) && !e.altKey && !e.shiftKey && /^[1-6]$/.test(e.key)) { e.preventDefault(); try { window.parent.postMessage({ halyard: 'tool', key: e.key }, '*'); } catch (x) { } }
  }, true);
  // The File menu is Hearth's. What needs Hearth (versions, sharing, email, the web, signatures, comments, meetings, the assistant tools) is taken out here,
  // because on a file on this computer it would only answer that it is not available; what a file needs (Save, Save as, Open) is put in.
  var HIDE = /^(Move to archive|Move to trash|Publish to the web|Questions|Version history|Save the document as a named version|Version history|Make a copy|Keep available offline|Email this document|Publish to the web and sharing limits|Template gallery|Show or hide the comments|Show or hide the suggestions|Comment|Generate an image|Link a Sheets range or a Slides slide|Record a video into the document|Insert audio narration|Insert a signature field|Insert an initials field|Insert a name field|Insert a text field for a signer|Insert a date signed field|Translate document|Help me write|Audio|Listen to this tab|Listen to document summary|Notes beside the document|Meeting notes from a calendar event|Meet beside the document|Request signatures \(eSignature\))/;
  function labelOf(mi) { var l = mi.querySelector('.hc-mi-label'); return l ? l.textContent.replace(/\s+/g, ' ').trim() : ''; }
  function openAnother() {
    post('/local/open', JSON.stringify({ kind: document.body.getAttribute('data-kind') || 'doc' })).then(function (j) {
      if (j.error) { say(j.error); return; }
      if (j.info) { try { window.parent.postMessage({ halyard: 'openfile', file: Object.assign({ id: j.info.id, title: j.info.title, path: j.info.path, dirty: false, url: j.url }) }, '*'); } catch (e) { } }
    });
  }
  function prune(root) {
    var items = (root || document).querySelectorAll('.hc-mi');
    items.forEach(function (mi) {
      if (mi.dataset.hl) return;
      var l = labelOf(mi); if (!l) return;
      if (HIDE.test(l)) { mi.hidden = true; mi.style.display = 'none'; mi.dataset.hl = '1'; return; }
      var span = mi.querySelector('.hc-mi-label');
      if (l === 'Download') { span.textContent = 'Export as'; mi.dataset.hl = '1'; return; }
      if (/^Download as /.test(l)) { span.textContent = l.replace(/^Download as /, 'Export as '); mi.dataset.hl = '1'; return; }
      if (l === 'Import a file as a new document' || l === 'All sheets and import' || l === 'All presentations') {
        mi.dataset.hl = '1';
        var panel = mi.parentNode;
        var open = mi.cloneNode(true); open.dataset.hl = '1'; open.querySelector('.hc-mi-label').textContent = 'Open a file\u2026';
        open.querySelector('button').addEventListener('click', function () { document.body.click(); openAnother(); });
        var sv = mi.cloneNode(true); sv.dataset.hl = '1'; sv.querySelector('.hc-mi-label').textContent = 'Save';
        sv.querySelector('button').addEventListener('click', function () { document.body.click(); save(false); });
        var sa = mi.cloneNode(true); sa.dataset.hl = '1'; sa.querySelector('.hc-mi-label').textContent = 'Save as\u2026';
        sa.querySelector('button').addEventListener('click', function () { document.body.click(); save(true); });
        panel.insertBefore(sv, mi); panel.insertBefore(sa, mi); panel.insertBefore(open, mi); mi.hidden = true; mi.style.display = 'none';
      }
    });
  }
  // a separator with nothing between it and the next one, or at an end of the menu, is taken out too
  function tidy() {
    document.querySelectorAll('.hc-menupanel').forEach(function (panel) {
      var lastSep = true, lastSepEl = null;
      Array.prototype.forEach.call(panel.children, function (c) {
        if (c.classList.contains('hc-msep')) { c.style.display = lastSep ? 'none' : ''; if (!lastSep) { lastSep = true; lastSepEl = c; } }
        else if (c.style.display !== 'none' && !c.hidden) { lastSep = false; lastSepEl = null; }
      });
      if (lastSepEl) lastSepEl.style.display = 'none';
    });
  }
  var pending = false;
  new MutationObserver(function () { if (pending) return; pending = true; requestAnimationFrame(function () { pending = false; prune(); tidy(); }); }).observe(document.body, { childList: true, subtree: true });
  window.halyardSave = save;
})();
