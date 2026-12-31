// The Connections page in Settings: connect an app in one click when its settings can be written for you, or copy the setup when they
// cannot, a key for each app, when it was last used, what it sent, and removing it. All wording is in words.js.
H.connections = (function () {
  // one conversation reads as one, not as 1 conversations
  const ONE = { 'Moved {n} conversations to Trash': 'Moved 1 conversation to Trash', 'Archived {n} conversations': 'Archived 1 conversation', 'Deleted {n} conversations forever': 'Deleted 1 conversation forever', 'Changed {n} conversations': 'Changed 1 conversation' };
  const W = () => H.words.connections;
  const fmt = ms => ms ? new Date(ms).toLocaleString([], { month: 'short', day: 'numeric', hour: 'numeric', minute: '2-digit' }) : '';
  const copyBtn = (text, label) => { const b = document.createElement('button'); b.className = 'btn'; b.textContent = t(label || W().copy); b.onclick = () => navigator.clipboard.writeText(text).then(() => { b.textContent = t(W().copied); setTimeout(() => { b.textContent = t(label || W().copy); }, 1500); }); return b; };

  function codeBox(label, text) {
    const box = document.createElement('div'); box.className = 'connsetup';
    box.innerHTML = '<div class="connnote" style="margin-top:8px"></div><pre class="connpre"></pre>';
    $('.connnote', box).textContent = t(label);
    $('pre', box).textContent = text;
    box.appendChild(copyBtn(text));
    return box;
  }

  function showResult(res, program) {
    const w = W();
    if (res.result) {
      const el = dialog('<h2>' + esc(t(w.done)) + ': ' + esc(program.name) + '</h2><div id="connres" class="row2"></div><div class="btns"><button class="btn primary" data-close>' + esc(t(w.close)) + '</button></div>');
      $('#connres', el).innerHTML = '<div class="pill">' + esc(t(w.wrote, { x: res.result.path })) + '</div>' + (res.result.backup ? '<div class="pill">' + esc(t(w.backup, { x: res.result.backup })) + '</div>' : '') + '<div class="pill">' + esc(t(res.result.note)) + '</div>';
      return;
    }
    // nothing is connected yet: the key is made, and what is left is for the person to do
    const s = res.setup || { steps: [], code: [] };
    const el = dialog('<h2>' + esc(t(w.keyMade, { x: program.name })) + '</h2><div class="connnote">' + esc(t(w.stepsLeft, { n: s.steps.length })) + '</div><ol id="connsteps" class="connsteps"></ol><div id="connres" class="row2"></div><div class="btns"><button class="btn primary" data-close>' + esc(t(w.close)) + '</button></div>');
    const ol = $('#connsteps', el);
    for (const st of s.steps) {
      const li = document.createElement('li'); li.textContent = t(st.text);
      if (st.link) { const a = document.createElement('a'); a.href = st.link; a.target = '_blank'; a.rel = 'noopener'; a.textContent = ' ' + st.link; li.appendChild(a); }
      ol.appendChild(li);
    }
    const host = $('#connres', el);
    host.appendChild(codeBox(w.yourKey, s.key));
    for (const c of s.code || []) host.appendChild(codeBox(c.label, c.text));
    const n = document.createElement('div'); n.className = 'connnote'; n.textContent = t(w.shownOnce); host.appendChild(n);
  }

  async function draw(el) {
    const host = $('#connbox', el); if (!host) return;
    let d;
    try { d = await api('connections'); } catch (e) { host.textContent = t(W().off); return; }
    if (!d.enabled) { host.textContent = t(W().off); return; }
    const w = W();
    const cards = d.programs.map(p => {
      const have = d.items.find(c => !c.original && c.program === p.id);
      const found = d.found[p.id] ? '<span class="connfound">' + esc(t(w.found)) + '</span>' : '';
      return '<div class="conncard" data-prog="' + esc(p.id) + '"><div class="connhead"><b>' + esc(p.name) + '</b>' + found + '</div><div class="connnote">' + esc(t(p.note)) + '</div>' +
        '<div class="btns"><button class="btn ' + (have ? '' : 'primary') + '" data-connect="' + esc(p.id) + '">' + esc(t(have ? w.reconnect : (p.mode === 'oneclick' ? w.connect : w.setup))) + '</button></div></div>';
    }).join('');
    const items = d.items.filter(c => !c.original).map(c => '<div class="connrow" data-id="' + esc(c.id) + '"><div><b data-no-i18n>' + esc(c.name) + '</b><div class="connnote">' +
      esc(c.lastUsed ? t(w.lastUsed, { x: fmt(c.lastUsed) }) + ', ' + t(w.requests, { n: c.calls }) : t(w.neverUsed)) + '</div></div><div class="btns"><button class="btn" data-rename="' + esc(c.id) + '">' + esc(t(w.rename)) + '</button><button class="btn danger" data-del="' + esc(c.id) + '">' + esc(t(w.remove)) + '</button></div></div>').join('');
    const orig = d.items.find(c => c.original);
    const act = d.activity.map(a => '<div class="connrow"><div><b data-no-i18n>' + esc(a.name) + '</b> ' + (a.text ? '<span class="connnote">' + esc(a.n === 1 && ONE[a.text] ? t(ONE[a.text]) : t(a.text, { n: a.n || 0 })) + '</span>' : '<span class="connnote" data-no-i18n>' + esc(a.to) + (a.subject ? ': ' + esc(a.subject) : '') + '</span>') + '<div class="connnote">' + esc(fmt(a.at)) + ', ' + esc(t(w.states[a.state] || a.state)) + '</div></div>' +
      (a.state === 'waiting' ? '<div class="btns"><button class="btn" data-undo="' + esc(a.outboxId) + '">' + esc(t(w.undo)) + '</button></div>' : '') + '</div>').join('');
    host.innerHTML = '<p class="connnote" style="font-size:13px">' + esc(t(w.intro)) + '</p><h4>' + esc(t(w.programs)) + '</h4><div class="conngrid">' + cards + '</div>' +
      '<h4>' + esc(t(w.connected)) + '</h4><div id="connlist">' + (items || '<div class="connnote">' + esc(t(w.none)) + '</div>') + '</div>' +
      '<h4>' + esc(t(w.sent)) + '</h4><div class="connnote">' + esc(t(w.sentNote)) + '</div><div id="connact">' + (act || '<div class="connnote">' + esc(t(w.nosent)) + '</div>') + '</div>' +
      '<div class="connorig"><h4>' + esc(t(w.original)) + '</h4><div class="connnote" style="margin:6px 0">' + esc(t(w.originalNote)) + '</div><div id="mcpbox" class="pill">Loading...</div>' +
      '<div class="connnote" style="margin:6px 0">' + esc(orig && orig.lastUsed ? t(w.lastUsed, { x: fmt(orig.lastUsed) }) + ', ' + t(w.requests, { n: orig.calls }) : t(w.neverUsed)) + '</div><button class="btn danger" id="connreset">' + esc(t(w.reset)) + '</button></div>';
    fillOriginal(el);
    $$('[data-connect]', host).forEach(b => b.onclick = async () => {
      const p = d.programs.find(x => x.id === b.dataset.connect); b.disabled = true;
      try { const r = await api('connections/connect', { program: p.id }); showResult(r, p); await draw(el); }
      catch (e) { toast(e.message, { err: true }); b.disabled = false; }
    });
    $$('[data-del]', host).forEach(b => b.onclick = async () => { const c = d.items.find(x => x.id === b.dataset.del); if (!confirm(t(w.removeAsk, { x: c.name }))) return; await api('connections/revoke', { id: c.id }); await draw(el); });
    $$('[data-rename]', host).forEach(b => b.onclick = async () => { const c = d.items.find(x => x.id === b.dataset.rename); const n = prompt(t(w.rename), c.name); if (!n) return; try { await api('connections/rename', { id: c.id, name: n }); await draw(el); } catch (e) { toast(e.message, { err: true }); } });
    $$('[data-undo]', host).forEach(b => b.onclick = async () => { await api('assistant/undo', { outboxId: b.dataset.undo }); await draw(el); });
    $('#connreset', host).onclick = async () => { if (!confirm(t(w.resetAsk))) return; await api('connections/reset-original', {}); await draw(el); };
  }

  // the original key's setup, unchanged from before connections had keys of their own
  function fillOriginal(el) {
    api('mcp').then(m => {
      const b = $('#mcpbox', el); if (!b) return;
      if (!m.enabled) { b.textContent = 'The MCP server is not running in this session.'; return; }
      const cfg = JSON.stringify({ mcpServers: { [BRAND.toLowerCase()]: { type: 'http', url: m.url, headers: { Authorization: 'Bearer ' + m.token } } } }, null, 2);
      b.innerHTML = '<div>Endpoint <span class="kbd">' + esc(m.url) + '</span></div><textarea rows="7" readonly style="width:100%;font-family:var(--font-mono);font-size:12px;margin-top:6px">' + esc(cfg) + '</textarea><button class="btn" id="copycfg" style="margin-top:6px">Copy client config</button>';
      $('#copycfg', el).onclick = () => { navigator.clipboard.writeText(cfg).then(() => toast('Copied')); };
    }).catch(() => { const b = $('#mcpbox', el); if (b) b.textContent = 'Not available here.'; });
  }

  return { html: () => '<h3>' + esc(t(W().title)) + '</h3><div id="connbox">Loading...</div>', bind: draw };
})();
