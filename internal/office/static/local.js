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
      p.then(function (r) { if (r.ok) { try { window.parent.postMessage({ halyard: 'doc', dirty: true }, '*'); } catch (e) { } } }).catch(function () { });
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
  window.halyardSave = save;
})();
