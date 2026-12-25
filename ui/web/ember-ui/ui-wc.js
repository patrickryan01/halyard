// @embernet-ai/ui web components. Progressive enhancement over the same markup and en- classes
// the Svelte components emit, for apps with no Svelte (Thoth templ, Halyard, EmberRTOS setup,
// Skald, Frappe). Import once: <script type="module" src=".../ui-wc.js"></script>.

function uid(p) { return p + Math.random().toString(36).slice(2, 8); }

// <en-tabs> wraps .en-tabs > .en-tab[data-panel] and sibling panels with matching ids.
class EnTabs extends HTMLElement {
  connectedCallback() {
    const bar = this.querySelector('.en-tabs');
    if (!bar) return;
    bar.setAttribute('role', 'tablist');
    const tabs = [...bar.querySelectorAll('.en-tab')];
    const select = (t, focus) => {
      tabs.forEach((x) => {
        const on = x === t;
        x.setAttribute('aria-selected', String(on));
        x.tabIndex = on ? 0 : -1;
        const p = this.querySelector('#' + CSS.escape(x.dataset.panel || ''));
        if (p) p.hidden = !on;
      });
      if (focus) t.focus();
      this.dispatchEvent(new CustomEvent('en-tab', { detail: t.dataset.panel, bubbles: true }));
    };
    tabs.forEach((t) => { t.setAttribute('role', 'tab'); t.addEventListener('click', () => select(t)); });
    bar.addEventListener('keydown', (e) => {
      const i = tabs.indexOf(document.activeElement);
      const k = { ArrowRight: i + 1, ArrowLeft: i - 1, Home: 0, End: tabs.length - 1 }[e.key];
      if (k === undefined) return;
      e.preventDefault();
      select(tabs[(k + tabs.length) % tabs.length], true);
    });
    select(tabs.find((t) => t.getAttribute('aria-selected') === 'true') || tabs[0], false);
  }
}

// <en-menubar> wraps .en-menubar__item > button.en-menubar__btn + .en-menu.
class EnMenubar extends HTMLElement {
  connectedCallback() {
    const items = [...this.querySelectorAll('.en-menubar__item')];
    const close = () => items.forEach((i) => { i.querySelector('.en-menubar__btn').setAttribute('aria-expanded', 'false'); i.querySelector('.en-menu').hidden = true; });
    const open = (i) => { close(); i.querySelector('.en-menubar__btn').setAttribute('aria-expanded', 'true'); i.querySelector('.en-menu').hidden = false; };
    items.forEach((i) => {
      const b = i.querySelector('.en-menubar__btn');
      b.setAttribute('aria-haspopup', 'menu');
      i.querySelector('.en-menu').hidden = true;
      b.addEventListener('click', (e) => { e.stopPropagation(); b.getAttribute('aria-expanded') === 'true' ? close() : open(i); });
      b.addEventListener('mouseenter', () => { if (items.some((x) => x.querySelector('.en-menubar__btn').getAttribute('aria-expanded') === 'true')) open(i); });
      i.querySelectorAll('.en-menuitem').forEach((m) => m.addEventListener('click', () => { close(); this.dispatchEvent(new CustomEvent('en-select', { detail: m.dataset.action || m.textContent.trim(), bubbles: true })); }));
    });
    document.addEventListener('click', close);
    this.addEventListener('keydown', (e) => { if (e.key === 'Escape') close(); });
  }
}

// <en-sidepanel> wraps an .en-side; the .en-side__head button toggles data-collapsed.
class EnSidepanel extends HTMLElement {
  connectedCallback() {
    const side = this.querySelector('.en-side');
    const btn = this.querySelector('.en-side__head button');
    if (!side || !btn) return;
    const sync = () => btn.setAttribute('aria-expanded', String(side.dataset.collapsed !== 'true'));
    btn.addEventListener('click', () => { side.dataset.collapsed = String(side.dataset.collapsed !== 'true'); sync(); });
    sync();
  }
}

// <en-dialog> wraps a <dialog class="en-dialog">. el.show() and el.close(); closes on backdrop click.
class EnDialog extends HTMLElement {
  connectedCallback() {
    this.dlg = this.querySelector('dialog');
    this.dlg.addEventListener('click', (e) => { if (e.target === this.dlg) this.dlg.close(); });
    this.querySelectorAll('[data-close]').forEach((b) => b.addEventListener('click', () => this.dlg.close()));
  }
  show() { this.dlg.showModal(); }
  close() { this.dlg.close(); }
}

// <en-toaster> hosts toasts. EnToaster.show('Saved', 'ok') from anywhere.
class EnToaster extends HTMLElement {
  connectedCallback() {
    this.classList.add('en-toasts');
    this.setAttribute('aria-live', 'polite');
    EnToaster.host = this;
  }
  static show(text, tone = 'info', ms = 5000) {
    const host = EnToaster.host || document.body.appendChild(document.createElement('en-toaster'));
    const el = document.createElement('div');
    el.className = 'en-toast' + (tone === 'info' ? '' : ' en-toast--' + tone);
    el.setAttribute('role', tone === 'crit' ? 'alert' : 'status');
    const span = document.createElement('span');
    span.className = 'en-toast__text';
    span.textContent = text;
    const x = document.createElement('button');
    x.className = 'en-btn en-btn--ghost en-btn--icon en-btn--sm';
    x.setAttribute('aria-label', 'Dismiss');
    x.textContent = '\u00d7';
    x.onclick = () => el.remove();
    el.append(span, x);
    host.append(el);
    if (ms > 0) setTimeout(() => el.remove(), ms);
    return el;
  }
}

// <en-theme-toggle> flips data-theme between light and dark and remembers it.
class EnThemeToggle extends HTMLElement {
  connectedCallback() {
    const saved = localStorage.getItem('en-theme');
    if (saved) document.documentElement.dataset.theme = saved;
    const b = document.createElement('button');
    b.className = 'en-ab';
    b.type = 'button';
    b.setAttribute('aria-label', 'Switch between the dark and daylight palettes');
    b.title = 'Switch between the dark and daylight palettes';
    b.innerHTML = '<svg class="en-ab__ico" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M21 12.8A9 9 0 1 1 11.2 3 7 7 0 0 0 21 12.8z"/></svg>';
    b.onclick = () => {
      const dark = (document.documentElement.dataset.theme || (matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light')) === 'dark';
      const next = dark ? 'light' : 'dark';
      document.documentElement.dataset.theme = next;
      localStorage.setItem('en-theme', next);
    };
    this.append(b);
  }
}

// ---------- the one context menu ----------
// A right-click with the mouse or a press and hold with a finger opens the same menu in every app. Hearth, Thoth, EmberOps and Halyard all
// call EnContext.attach(), so a row's menu looks and behaves the same everywhere and a fix lands once.
//   const off = EnContext.attach(listEl, {
//     selector: 'tr[data-id]',                          // what counts as a row (a selector, or a function from the event target to the row)
//     items: (row) => [{ id: 'open', label: 'Open' }, { id: 'status', label: 'Status', children: [{ id: 'open', label: 'Open' }] }],
//     onpick: (id, row, path) => {},                    // path is ['status', 'solved'] for a drilled item, ['open'] for a top one
//     title: (row) => 'Ticket 42',                      // shown above the items on a phone, where the sheet covers the row
//   });
// items may be an array or a function returning an array or a promise of one. An item has id, label, hint, danger, disabled, sep (a rule
// above it) and children (opens a second view with a back button). Shift + right-click keeps the browser's own menu.
export function placeMenu(pt, size, view, margin = 8) {
  const w = size.w, h = size.h;
  let x = pt.x, y = pt.y;
  if (x + w + margin > view.w) x = Math.max(margin, pt.x - w);
  if (x + w + margin > view.w) x = Math.max(margin, view.w - w - margin);
  if (y + h + margin > view.h) y = Math.max(margin, pt.y - h);
  if (y + h + margin > view.h) y = Math.max(margin, view.h - h - margin);
  return { x: Math.max(margin, x), y: Math.max(margin, y) };
}

const CTX_SKIP = 'input, textarea, select, [contenteditable="true"], video, audio';

export const EnContext = {
  current: null,
  close() {
    const c = EnContext.current;
    if (!c) return;
    EnContext.current = null;
    document.removeEventListener('pointerdown', c.outside, true);
    document.removeEventListener('keydown', c.key, true);
    window.removeEventListener('resize', c.resize);
    window.removeEventListener('scroll', c.resize, true);
    c.el.remove();
    c.scrim?.remove();
    if (c.returnTo && document.contains(c.returnTo)) c.returnTo.focus({ preventScroll: true });
  },
  async open(pt, getItems, onpick, opts = {}) {
    EnContext.close();
    const items = typeof getItems === 'function' ? await getItems() : getItems;
    if (!items || !items.length) return null;
    const phone = matchMedia('(max-width: 800px)').matches;
    const el = document.createElement('div');
    el.className = 'en-menu en-ctx' + (phone ? ' en-ctx--sheet' : '');
    el.setAttribute('role', 'menu');
    el.setAttribute('aria-label', opts.label || 'Actions');
    el.dataset.enCtx = '';
    const returnTo = document.activeElement;
    let scrim = null;
    if (phone) { scrim = document.createElement('div'); scrim.className = 'en-ctx__scrim'; document.body.append(scrim); }
    const state = { el, scrim, returnTo, opened: Date.now() };
    const render = (list, path, back) => {
      el.replaceChildren();
      if (opts.title && !back) { const t = document.createElement('p'); t.className = 'en-ctx__title'; t.textContent = opts.title; el.append(t); }
      if (back) {
        const b = document.createElement('button');
        b.type = 'button'; b.className = 'en-menuitem en-ctx__back'; b.setAttribute('role', 'menuitem');
        b.textContent = '\u2039 ' + back.label;
        b.onclick = () => render(back.list, back.path, back.up);
        el.append(b);
      }
      for (const it of list) {
        if (it.sep) { const s = document.createElement('div'); s.className = 'en-menusep'; s.setAttribute('role', 'separator'); el.append(s); }
        const b = document.createElement('button');
        b.type = 'button';
        b.className = 'en-menuitem' + (it.danger ? ' en-menuitem--danger' : '') + (it.checked ? ' is-checked' : '');
        b.setAttribute('role', it.checked !== undefined ? 'menuitemcheckbox' : 'menuitem');
        if (it.checked !== undefined) b.setAttribute('aria-checked', String(!!it.checked));
        b.dataset.ctx = it.id;
        b.disabled = !!it.disabled;
        const l = document.createElement('span');
        l.className = 'en-ctx__label';
        l.textContent = it.label;
        if (it.hint) { const h = document.createElement('small'); h.textContent = it.hint; l.append(h); }
        b.append(l);
        if (it.children) { b.setAttribute('aria-haspopup', 'true'); const m = document.createElement('span'); m.className = 'en-ctx__more'; m.setAttribute('aria-hidden', 'true'); m.textContent = '\u203a'; b.append(m); }
        b.onclick = () => {
          if (it.disabled) return;
          if (it.children) { render(it.children, [...path, it.id], { label: it.label, list, path, up: back }); focusFirst(); return; }
          EnContext.close();
          onpick(it.id, opts.row, [...path, it.id]);
        };
        el.append(b);
      }
      place();
    };
    const focusFirst = () => el.querySelector('[role^="menuitem"]:not(:disabled)')?.focus({ preventScroll: true });
    const place = () => {
      if (phone) return;
      el.style.left = '0px'; el.style.top = '0px';
      const r = el.getBoundingClientRect();
      const p = placeMenu(pt, { w: r.width, h: r.height }, { w: innerWidth, h: innerHeight });
      el.style.left = p.x + 'px'; el.style.top = p.y + 'px';
    };
    state.outside = (e) => { if (Date.now() - state.opened < 400) return; if (!e.target.closest || !e.target.closest('[data-en-ctx]')) EnContext.close(); };
    state.resize = (e) => { if (phone || (e && e.target && e.target.nodeType === 1 && e.target.closest('[data-en-ctx]'))) return; EnContext.close(); };
    state.key = (e) => {
      if (e.key === 'Escape') { e.preventDefault(); EnContext.close(); return; }
      const list = [...el.querySelectorAll('[role^="menuitem"]:not(:disabled)')];
      if (!list.length) return;
      const i = list.indexOf(document.activeElement);
      const to = { ArrowDown: (i + 1) % list.length, ArrowUp: (i - 1 + list.length) % list.length, Home: 0, End: list.length - 1 }[e.key];
      if (to !== undefined) { e.preventDefault(); list[to].focus(); }
      else if (e.key === 'ArrowRight' && document.activeElement?.getAttribute('aria-haspopup')) { e.preventDefault(); document.activeElement.click(); }
      else if (e.key === 'ArrowLeft') { el.querySelector('.en-ctx__back')?.click(); }
    };
    el.addEventListener('contextmenu', (e) => e.preventDefault());
    document.body.append(el);
    EnContext.current = state;
    render(items, [], null);
    focusFirst();
    document.addEventListener('pointerdown', state.outside, true);
    document.addEventListener('keydown', state.key, true);
    window.addEventListener('resize', state.resize);
    window.addEventListener('scroll', state.resize, true);
    return state;
  },
  // Wire a container once. Rows may come and go (htmx swaps, a Frappe list refresh) because the listener sits on the container.
  attach(root, cfg) {
    let timer = null, from = null, held = false;
    const rowOf = (t) => (typeof cfg.selector === 'function' ? cfg.selector(t) : t && t.closest ? t.closest(cfg.selector) : null);
    const stop = () => { if (timer) clearTimeout(timer); timer = null; from = null; };
    const show = (pt, row, ev) => {
      if (cfg.accept && !cfg.accept(row, ev)) return;
      EnContext.open(pt, () => cfg.items(row), cfg.onpick, { row, title: cfg.title ? cfg.title(row) : '', label: cfg.label });
    };
    const onContext = (e) => {
      const row = rowOf(e.target);
      if (!row || e.shiftKey || e.target.closest(cfg.skip || CTX_SKIP)) return;
      e.preventDefault();
      held = false;
      show({ x: e.clientX, y: e.clientY }, row, e);
    };
    const down = (e) => {
      if (e.pointerType === 'mouse') return;
      const row = rowOf(e.target);
      if (!row || e.target.closest(cfg.skip || CTX_SKIP)) return;
      stop();
      const pt = { x: e.clientX, y: e.clientY };
      from = pt;
      timer = setTimeout(() => { timer = null; held = true; show(pt, row, e); }, cfg.hold || 480);
    };
    const move = (e) => { if (from && Math.hypot(e.clientX - from.x, e.clientY - from.y) > 10) stop(); };
    // the click that ends a long press must not also open the row
    const click = (e) => { if (held) { held = false; e.preventDefault(); e.stopPropagation(); } };
    root.addEventListener('contextmenu', onContext);
    root.addEventListener('pointerdown', down);
    root.addEventListener('pointermove', move);
    root.addEventListener('pointerup', stop);
    root.addEventListener('pointercancel', stop);
    root.addEventListener('click', click, true);
    root.style.setProperty('-webkit-touch-callout', 'none');
    return () => {
      stop();
      root.removeEventListener('contextmenu', onContext);
      root.removeEventListener('pointerdown', down);
      root.removeEventListener('pointermove', move);
      root.removeEventListener('pointerup', stop);
      root.removeEventListener('pointercancel', stop);
      root.removeEventListener('click', click, true);
    };
  },
};
if (typeof window !== 'undefined') window.EnContext = EnContext;

for (const [n, c] of [['en-tabs', EnTabs], ['en-menubar', EnMenubar], ['en-sidepanel', EnSidepanel], ['en-dialog', EnDialog], ['en-toaster', EnToaster], ['en-theme-toggle', EnThemeToggle]]) {
  if (!customElements.get(n)) customElements.define(n, c);
}
export { EnToaster };
