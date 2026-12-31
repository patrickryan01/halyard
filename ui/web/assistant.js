// The assistant: a settings page that says where its model comes from, and a panel beside the mail that does work for the person by
// calling Halyard's own tools. Every action it takes is listed as it happens, and a message it queues can be undone until it leaves.
// The assistant's answer is drawn as plain text only, so nothing a message says can turn into a link, picture or script on this screen.
// All wording is in words.js.
H.assistant = (function () {
  const W = () => H.words.assistant;
  let cfg = null, open = false, history = [], busy = null;

  // ---- settings page ----
  function settingsHtml() { return '<h3>' + esc(t(W().title)) + '</h3><div id="asstset">Loading...</div>'; }

  async function bindSettings(el) {
    const host = $('#asstset', el); if (!host) return;
    const w = W();
    let d = await api('assistant'); cfg = d;
    const prov = id => d.providers.find(p => p.id === id);
    const draw = () => {
      const c = d.config, p = prov(c.provider) || { note: '' };
      host.innerHTML = '<p class="connnote" style="font-size:13px">' + esc(t(w.tagline)) + '</p><div class="row2">' +
        '<label class="l" for="as_prov">' + esc(t(w.where)) + '</label><select id="as_prov"><option value="">-</option>' + d.providers.map(x => '<option value="' + esc(x.id) + '"' + (x.id === c.provider ? ' selected' : '') + '>' + esc(t(x.name)) + '</option>').join('') + '</select>' +
        '<div class="connnote" id="as_note">' + esc(t(p.note)) + '</div>' +
        '<div id="as_addr" ' + (c.provider === 'local' || c.provider === 'server' ? '' : 'hidden') + '><label class="l" for="as_url">' + esc(t(w.address)) + '</label><input id="as_url" autocomplete="off" placeholder="http://127.0.0.1:11434/v1" value="' + esc(c.baseURL || (p.id === 'local' ? p.baseURL : '')) + '"></div>' +
        '<div id="as_keybox" ' + (c.provider && c.provider !== 'local' ? '' : 'hidden') + '><label class="l" for="as_key">' + esc(t(w.key)) + (p.keyHelp ? ' (' + esc(t(p.keyHelp)) + ')' : '') + '</label><input id="as_key" type="password" autocomplete="off" placeholder="' + (d.hasKey ? '••••••••••••' : '') + '">' +
        (p.keyURL ? '<a href="' + esc(p.keyURL) + '" target="_blank" rel="noopener">' + esc(p.keyURL) + '</a>' : '') + (d.hasKey ? '<div class="connnote">' + esc(t(w.keyKept)) + ' <button class="btn" id="as_clear" type="button">' + esc(t(w.keyRemove)) + '</button></div>' : '') + '</div>' +
        '<label class="l" for="as_model">' + esc(t(w.model)) + '</label><div style="display:flex;gap:8px"><input id="as_model" list="as_models" autocomplete="off" value="' + esc(c.model || '') + '" style="flex:1"><datalist id="as_models"></datalist><button class="btn" id="as_load" type="button">' + esc(t(w.loadModels)) + '</button></div>' +
        '<label class="l" for="as_tools">' + esc(t(w.tools)) + '</label><select id="as_tools"><option value="">' + esc(t(w.toolsDemand)) + '</option><option value="all"' + (c.tools === 'all' ? ' selected' : '') + '>' + esc(t(w.toolsAll)) + '</option></select>' +
        '<div class="connnote">' + esc(t(w.privacy)) + '</div><div class="connnote" id="as_status" role="status"></div></div>';
      $('#as_prov', host).onchange = e => { d.config = { provider: e.target.value, model: '', baseURL: '' }; draw(); save(); };
      const body = () => ({ provider: $('#as_prov', host).value, model: $('#as_model', host).value.trim(), baseURL: ($('#as_url', host) || {}).value || '', tools: $('#as_tools', host).value, key: ($('#as_key', host) || {}).value || '' });
      $('#as_load', host).onclick = async () => {
        try { const r = await api('assistant/models', body()); $('#as_models', host).innerHTML = r.models.map(m => '<option value="' + esc(m) + '">').join(''); { const st = $('#as_status', host); if (st) st.textContent = r.models.length === 1 ? t('1 model') : t('{n} models', { n: r.models.length }); }; } catch (e) { toast(e.message, { err: true }); }
      };
      // every change is saved as it is made, so there is no second Save beside the Settings one
      const save = async () => {
        try { await api('assistant/config', body()); d = await api('assistant'); cfg = d; const s = $('#as_status', host); if (s) s.textContent = t(w.saved); } catch (e) { toast(e.message, { err: true }); }
      };
      $$('#as_url, #as_key, #as_model, #as_tools', host).forEach(i => { i.onchange = async () => { await save(); if (i.id === 'as_key') { d.hasKey = true; i.value = ''; draw(); } }; });
      const clr = $('#as_clear', host); if (clr) clr.onclick = async () => { await api('assistant/config', Object.assign(body(), { clearKey: true, key: '' })); d = await api('assistant'); cfg = d; draw(); };
    };
    draw();
  }

  // ---- the panel ----
  function ensurePanel() {
    let p = $('#asst'); if (p) return p;
    p = document.createElement('aside'); p.id = 'asst'; p.setAttribute('aria-label', t(W().title)); p.hidden = true;
    p.innerHTML = '<div class="asst-head"><b>' + esc(t(W().title)) + '</b><span class="spacer"></span><button class="icon" id="asst-x" aria-label="' + esc(t(W().close)) + '">&times;</button></div>' +
      '<div class="asst-log" id="asst-log" role="log" aria-live="polite"></div>' +
      '<form class="asst-form" id="asst-form"><textarea id="asst-in" rows="2" placeholder="' + esc(t(W().placeholder)) + '"></textarea><button class="btn primary" id="asst-go" type="submit">' + esc(t(W().send)) + '</button></form>';
    document.body.appendChild(p);
    $('#asst-x', p).onclick = () => toggle(false);
    $('#asst-form', p).onsubmit = e => { e.preventDefault(); if (busy) { busy.abort(); return; } const v = $('#asst-in', p).value.trim(); if (v) run(v); };
    $('#asst-in', p).onkeydown = e => { if (e.key === 'Enter' && !e.shiftKey) { e.preventDefault(); $('#asst-form', p).requestSubmit(); } };
    return p;
  }
  const add = (cls, html) => { const log = $('#asst-log'); const d = document.createElement('div'); d.className = 'asst-' + cls; d.innerHTML = html; log.appendChild(d); log.scrollTop = log.scrollHeight; return d; };
  // an action line: the phrase translated with its values, then why it failed in the provider's own words when it did
  const line = ev => ev.key ? t(ev.key, ev.vars || {}) + (ev.err ? ': ' + ev.err : '') : ev.text;
  const plain = s => '<span class="asst-t">' + esc(s) + '</span>';

  async function intro() {
    const log = $('#asst-log'); if (log.childElementCount) return;
    try { cfg = await api('assistant'); } catch (e) { cfg = { ready: false }; }
    if (!cfg.ready) {
      const d = add('note', '<div>' + esc(t(W().notReady)) + '</div><button class="btn primary" id="asst-setup">' + esc(t(W().setUp)) + '</button>');
      $('#asst-setup', d).onclick = () => { toggle(false); settingsDialog('assistant'); };
      return;
    }
    add('note', '<div>' + esc(t(W().tagline)) + '</div>');
    const ex = add('examples', W().examples.map(x => '<button class="asst-chip btn" type="button">' + esc(t(x)) + '</button>').join(''));
    $$('.asst-chip', ex).forEach(b => b.onclick = () => { $('#asst-in').value = b.textContent; $('#asst-form').requestSubmit(); });
  }

  function toggle(on) {
    open = on === undefined ? !open : on;
    const p = ensurePanel(); p.hidden = !open; document.body.classList.toggle('asst-open', open);
    if (open) { intro(); setTimeout(() => $('#asst-in', p).focus(), 0); }
  }

  async function run(prompt) {
    const p = ensurePanel(); const input = $('#asst-in', p); input.value = '';
    const ex = $('.asst-examples', p); if (ex) ex.remove();
    add('me', plain(prompt));
    const think = add('think', esc(t(W().thinking)) + '...');
    busy = new AbortController(); $('#asst-go', p).textContent = t(W().stop);
    let answer = '';
    try {
      const r = await fetch('/api/assistant/chat', { method: 'POST', signal: busy.signal, headers: Object.assign({ 'Content-Type': 'application/json' }, TOKEN ? { 'X-Token': TOKEN } : {}), body: JSON.stringify({ history, prompt }) });
      if (!r.ok) { const j = await r.json().catch(() => ({})); throw new Error(j.error || 'request failed'); }
      const rd = r.body.getReader(), dec = new TextDecoder(); let buf = '';
      for (;;) {
        const { value, done } = await rd.read(); if (done) break;
        buf += dec.decode(value, { stream: true });
        let i;
        while ((i = buf.indexOf('\n')) >= 0) { const line = buf.slice(0, i); buf = buf.slice(i + 1); if (line.trim()) event(JSON.parse(line)); }
      }
    } catch (e) { if (e.name !== 'AbortError') add('err', plain(e.message)); }
    function event(ev) {
      think.remove();
      if (ev.type === 'text') { answer += (answer ? '\n' : '') + ev.text; add('bot', plain(ev.text)); }
      else if (ev.type === 'action') {
        const row = add('act ' + (ev.ok ? 'ok' : 'bad'), '<span class="asst-mark">' + (ev.ok ? '&#10003;' : '!') + '</span>' + plain(line(ev)));
        if (ev.outboxId && ev.ok) {
          const hint = document.createElement('span'); hint.className = 'asst-hint'; hint.textContent = ev.sendsInSeconds ? t(W().undoHint, { n: ev.sendsInSeconds }) : '';
          const u = document.createElement('button'); u.className = 'btn'; u.textContent = t(W().undo);
          u.onclick = async () => { const x = await api('assistant/undo', { outboxId: ev.outboxId }); u.remove(); hint.textContent = x.undone ? t(W().undone) : ''; };
          row.appendChild(u); row.appendChild(hint);
          if (ev.sendsInSeconds) setTimeout(() => { if (u.isConnected) { u.remove(); hint.textContent = ''; } }, ev.sendsInSeconds * 1000);
        }
        if (ev.undoKind && ev.ok && ev.threadIds && ev.threadIds.length) {
          const u = document.createElement('button'); u.className = 'btn'; u.textContent = t(W().undo);
          u.onclick = async () => { u.disabled = true; await doAct(ev.undoKind, ev.threadIds, { quiet: true }); u.remove(); const h = document.createElement('span'); h.className = 'asst-hint'; h.textContent = t(W().undone); row.appendChild(h); };
          row.appendChild(u);
        }
      } else if (ev.type === 'confirm') {
        // deleting forever cannot be undone, so the assistant stops and asks; the answer goes back and it carries on
        const card = add('ask', '<div>' + esc(t(W().askForever)) + '</div><div class="btns"><button class="btn danger" data-yes>' + esc(t(W().deleteForever)) + '</button><button class="btn" data-no>' + esc(t(W().keepThem)) + '</button></div>');
        const reply = ok => async () => { $$('button', card).forEach(b => { b.disabled = true; }); try { await api('assistant/answer', { id: ev.id, ok }); } catch (e) { /* the question had already timed out */ } const bar = card.querySelector('.btns'); if (bar) bar.hidden = true; };
        $('[data-yes]', card).onclick = reply(true); $('[data-no]', card).onclick = reply(false);
      } else if (ev.type === 'error') add('err', plain(ev.text));
    }
    think.remove(); busy = null; $('#asst-go', p).textContent = t(W().send);
    history.push({ role: 'user', text: prompt }); if (answer) history.push({ role: 'assistant', text: answer });
    if (history.length > 20) history = history.slice(-20);
    // what the assistant did to the mail shows in the list now
    if (typeof refreshState === 'function') { try { await refreshState(); if (typeof loadThreads === 'function') await loadThreads(true); if (typeof render === 'function') render(); } catch (e) { /* the next sync catches up */ } }
  }

  // the button sits in the top bar; the page redraws that bar, so it is put back after each draw
  const prev = H.afterRender;
  H.afterRender = function () {
    if (prev) prev.apply(this, arguments);
    const s = $('#settings'); if (s && !$('#asstbtn')) {
      const b = document.createElement('button'); b.className = 'icon'; b.id = 'asstbtn'; b.title = t(W().button); b.setAttribute('aria-label', t(W().button));
      b.innerHTML = '<svg viewBox="0 0 24 24" fill="currentColor"><path d="M12 2l1.8 5.4L19 9l-5.2 1.6L12 16l-1.8-5.4L5 9l5.2-1.6L12 2zm7 11l.9 2.6L22.5 16l-2.6.9L19 19.5l-.9-2.6L15.5 16l2.6-.9L19 13zM6 14l.7 2 2 .7-2 .7L6 19.4l-.7-2-2-.7 2-.7L6 14z"/></svg>';
      b.onclick = () => toggle(); s.before(b);
    }
  };

  return { settingsHtml, bindSettings, toggle };
})();
