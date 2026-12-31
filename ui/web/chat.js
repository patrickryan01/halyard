// Chat in the window: Hearth's one chat, the same channels and direct messages (#Announcements too) that Hearth, EmberOps and Thoth show.
// It is Hearth's own chat page drawn without Hearth's menu and top bar, through the same loopback door the editors use
// (internal/hearthproxy), so every chat feature Hearth has is here too: the bell with timed mutes, the right-click menu, the full emoji
// picker, unread and mark all read, search and notifications. There is no second chat system and no copy of one. The number on the rail
// button is Hearth's own unread count, and a message that should ring reaches the desktop notification the way new mail does.
H.chat = (function () {
  const ICON = '<svg viewBox="0 0 24 24"><path d="M20 2H4a2 2 0 0 0-2 2v18l4-4h14a2 2 0 0 0 2-2V4a2 2 0 0 0-2-2zM6 9h12v2H6V9zm8 5H6v-2h8v2zm4-6H6V6h12v2z"/></svg>';
  let unread = 0, root = null, timer = null, st = { connected: false };
  const state = {
    icon: ICON,
    unread: () => (state.hidden() ? 0 : unread),
    // Hiding Chat is one setting, kept with the person's other settings so an upgrade keeps it: the button, the badge and the notifications all go.
    hidden: () => !!(typeof S !== 'undefined' && S.data && S.data.settings && S.data.settings.chatHidden === 'true'),
    connected: () => !!st.connected && !state.hidden(),
    name: () => (st.connected && !state.hidden() && st.name) || '',
    // Asks Hearth for the number again, now. A message that rang, or the window coming forward, calls this.
    async refresh() {
      try { st = await api('hearth/chat'); } catch (e) { st = { connected: false }; }
      const n = st.connected && !st.offline ? st.unread || 0 : unread;
      if (n !== unread) { unread = n; H.tools.draw(); }
      if (typeof render === 'function' && H.tools.current() === 'mail' && S.data) render();
    },
  };
  function connectForm(host, msg) {
    host.innerHTML = '<div class="fconn"><h2 style="font-weight:500">Connect Hearth</h2><p class="hint">Your channels and direct messages are Hearth\'s own chat, the same ones you see in Hearth, EmberOps and Thoth. Type your Hearth address and sign in with your Fireball account.</p>' +
      (msg ? '<p class="ferr" role="alert">' + esc(msg) + '</p>' : '') +
      '<label class="l" for="churl">Hearth address</label><input id="churl" type="url" placeholder="https://hearth.example.com" autocomplete="off"><div class="btns"><button class="btn primary" id="chvord">Sign in with Vord</button></div>' +
      '<details><summary>Use a Hearth token instead</summary><p class="hint">Your channels and direct messages are Hearth\'s own chat, the same ones you see in Hearth, EmberOps and Thoth. In Hearth, open your account page and choose Connect Halyard (Account, API tokens), then paste the token here with your Hearth address.</p><label class="l" for="chtok">Token</label><input id="chtok" type="password" autocomplete="off"><div class="btns"><button class="btn" id="chgo">Connect Hearth</button></div></details></div>';
    // a Fireball account gets Fireball's Hearth filled in, so signing in is one click
    if (!$('#churl', host).value && ((typeof S !== 'undefined' && S.data && S.data.accounts) || []).some(a => /@fireballz[.]ai$/i.test(a.email || ''))) $('#churl', host).value = 'https://hearth.fireballz.ai';
    const hb = document.createElement('p'); hb.className = 'hint';
    hb.innerHTML = 'Not using Hearth? <button class="btn" id="chhide">Hide Chat</button> You can bring it back in Settings.';
    host.append(hb);
    $('#chhide', host).onclick = async () => { await api('settings', { chatHidden: 'true' }); await refreshState(); H.tools.draw(); H.tools.show('mail'); };
    $('#chvord', host).onclick = async () => {
      const b = $('#chvord', host); b.disabled = true;
      try {
        const r = await api('hearth/vord/start', { url: $('#churl', host).value });
        toast(t('Finish signing in in your browser, then come back here.'), {});
        await api('hearth/vord/wait?id=' + encodeURIComponent(r.id));
        await draw();
      } catch (e) { connectForm(host, e.message); }
    };
    $('#chgo', host).onclick = async () => {
      try { await api('hearth/connect', { url: $('#churl', host).value, token: $('#chtok', host).value }); await draw(); }
      catch (e) { connectForm(host, e.message); }
    };
  }
  async function draw() {
    if (!root) return;
    const host = $('.chathost', root);
    let r; try { r = await api('hearth/chat?frame=1'); } catch (e) { r = { connected: false, error: e.message }; }
    if (!r.connected) { st = r; unread = 0; H.tools.draw(); return connectForm(host, r.error); }
    if (r.offline) { host.innerHTML = '<div class="empty"><div><h2 style="font-weight:500">Hearth is not reachable. Chat is back the moment Hearth is.</h2></div></div>'; return; }
    st = r; unread = r.unread || 0; H.tools.draw();
    host.innerHTML = '';
    const frame = document.createElement('iframe');
    frame.className = 'edframe'; frame.title = 'Chat'; frame.src = r.frame;
    frame.setAttribute('allow', 'clipboard-read; clipboard-write; fullscreen; microphone; camera');
    // the keyboard goes straight into the chat, so a person can type the moment the tab opens
    frame.addEventListener('load', () => { if (H.tools.current() === 'chat') frame.focus(); });
    host.append(frame);
  }
  H.tools.add({
    id: 'chat', name: 'Chat', key: 7, order: 1.5, icon: ICON,
    hidden: () => state.hidden(),
    badge: () => state.unread(),
    mount(el) {
      root = el;
      el.innerHTML = '<div class="toolmain"><div class="chathost tabhost"></div></div>';
      draw();
    },
    shown() {
      if (!root) return;
      // a frame already drawn stays as it is, with the conversation the person had open; one that was never drawn, or was refused, is drawn now
      if (!$('.chathost iframe', root)) draw();
      state.refresh();
      const f = $('.chathost iframe', root); if (f) f.focus();
    },
  });
  // Hearth's own count, kept current while Halyard is open. The live stream behind the notifications tells the window the moment
  // something arrives (the chat event), so this is the quiet minute tick that catches anything else.
  timer = setInterval(() => { if (!document.hidden) state.refresh(); }, 60000);
  document.addEventListener('visibilitychange', () => { if (!document.hidden) state.refresh(); });
  setTimeout(() => state.refresh(), 1500);
  return state;
})();
