'use strict';
/* Right-click a message row, or press and hold on a phone, for reply, forward, move, read or unread, flag and delete. The menu is the one
   every EmberNet app shares (ember-ui/ui-wc.js); this file says what goes in it for mail. A row that is part of a ticked selection acts on the
   whole selection, the same as the toolbar does. In an open conversation each message has its own menu: reply, reply all, forward. */
(function () {
  const H = window.H = window.H || {};
  const ids = row => {
    const th = S.threads[+row.dataset.i];
    if (!th) return [];
    return S.sel.has(th.id) && S.sel.size > 1 ? [...S.sel] : [th.id];
  };
  const folders = th => {
    const fs = S.data.folders.filter(f => f.accountId === th.accountId && !['starred', 'sent', 'drafts', 'all'].includes(f.role));
    return { fs, label: fs.some(f => f.isLabel) };
  };
  // a conversation must be open to reply to it, so a reply from the list opens it first and answers its newest message
  const answer = async (th, mode) => { await openThread(th.id); if (S.open) replyTo(S.open.msgs.length - 1, mode); };

  H.listMenu = row => {
    const th = S.threads[+row.dataset.i];
    if (!th) return [];
    const many = ids(row).length > 1;
    const { fs, label } = folders(th);
    const out = [];
    if (!many) out.push({ id: 'reply', label: t('Reply') }, { id: 'replyAll', label: t('Reply all') }, { id: 'forward', label: t('Forward') });
    if (fs.length) out.push({ id: 'move', label: t('Move or label'), sep: !many, children: fs.map(f => ({ id: f.remoteId, label: f.name })) });
    out.push({ id: th.unread ? 'read' : 'unread', label: th.unread ? t('Mark as read') : t('Mark as unread'), sep: !fs.length });
    out.push({ id: 'star', label: t('Star'), checked: !!th.starred });
    out.push({ id: 'archive', label: t('Archive'), sep: true });
    out.push({ id: 'trash', label: t('Delete'), danger: true });
    return out;
  };
  H.listPick = (id, row, path) => {
    const th = S.threads[+row.dataset.i];
    if (!th) return;
    const target = ids(row);
    if (path[0] === 'move') { const { label } = folders(th); return doAct(label ? 'label' : 'move', target, { folderId: id, accountId: th.accountId }); }
    if (id === 'reply' || id === 'replyAll' || id === 'forward') return answer(th, id);
    if (id === 'star') return doAct(th.starred ? 'unstar' : 'star', target, { quiet: true });
    return doAct(id, target);
  };
  H.msgMenu = box => {
    if (!S.open || !S.open.msgs[+box.dataset.m]) return [];
    const m = S.open.msgs[+box.dataset.m];
    return [
      { id: 'reply', label: t('Reply') }, { id: 'replyAll', label: t('Reply all') }, { id: 'forward', label: t('Forward') },
      { id: m.read ? 'unread' : 'read', label: m.read ? t('Mark as unread') : t('Mark as read'), sep: true },
      { id: 'trash', label: t('Delete'), danger: true },
    ];
  };
  H.msgPick = (id, box) => {
    if (!S.open) return;
    if (id === 'reply' || id === 'replyAll' || id === 'forward') return replyTo(+box.dataset.m, id);
    return doAct(id, [S.open.id]);
  };

  import('./ember-ui/ui-wc.js').then(m => {
    const skip = 'input, textarea, select, button, a, iframe';
    m.EnContext.attach(document.body, {
      selector: '#list .row[data-i]', skip, label: 'Message actions',
      items: H.listMenu, onpick: H.listPick,
      title: row => { const th = S.threads[+row.dataset.i]; return th ? (th.subject || '(no subject)') : ''; },
    });
    m.EnContext.attach(document.body, {
      selector: '.convo .msg[data-m]', skip, label: 'Message actions',
      items: H.msgMenu, onpick: H.msgPick,
      title: box => { const x = S.open && S.open.msgs[+box.dataset.m]; return x ? (x.subject || '(no subject)') : ''; },
    });
  });
})();
