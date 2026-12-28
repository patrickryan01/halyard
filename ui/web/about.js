'use strict';
/* About Halyard: the last tab of Settings. It shows the version and build this program was stamped with, the license, and every
   third party component that ships with it, all read from the program itself (/api/about), so the screen never says anything the
   build does not carry. The license and the notices open as pages from Settings, with the same way back as the other pages. */

function aboutFill(el) {
  const box = $('#aboutbox', el); if (!box) return;
  api('about?platform=desktop').then(a => {
    box.innerHTML = '<div class="about">' +
      '<img class="about-mark" src="favicon.svg" alt="Halyard" width="72" height="72">' +
      '<div class="about-name">' + esc(a.name) + '</div>' +
      '<div class="about-ver" id="aboutver">' + esc(t('Version {x}', { x: a.version })) + '</div>' +
      '<div class="about-build" id="aboutbuild">' + esc(t('Build {x}', { x: a.build })) + '</div>' +
      '<p class="about-lic" id="aboutline">' + esc(t(a.licenseLine)) + '</p>' +
      '<p class="about-copy" id="aboutcopy">' + esc(t('Copyright {x}', { x: a.copyright })) + '</p>' +
      '<p><a href="' + esc(a.website) + '" id="aboutweb" rel="noopener">' + esc(a.website) + '</a></p>' +
      '<div class="btns about-btns"><button class="btn" id="aboutlic">Read the full license</button><button class="btn" id="aboutnot">Open source notices</button></div>' +
      '</div>';
    const at = () => (el.querySelector('.en-tab[aria-selected="true"]') || {}).dataset.settab;
    $('#aboutweb', box).onclick = ev => { ev.preventDefault(); api('open', { url: a.website }).catch(e => toast(e.message, { err: true })); };
    $('#aboutlic', box).onclick = () => { const tab = at(); el.remove(); openFromSettings('License', tab, () => aboutLicense(a)); };
    $('#aboutnot', box).onclick = () => { const tab = at(); el.remove(); openFromSettings('Open source notices', tab, () => aboutNotices(a)); };
  }).catch(e => { box.textContent = e.message; });
}

async function aboutLicense(a) {
  let l;
  try { l = await api('about/license'); } catch (e) { toast(e.message, { err: true }); return; }
  dialog('<h2>' + esc(t('License')) + '</h2><p class="about-lic">' + esc(t(a.licenseLine)) + '</p>' +
    '<pre class="about-text" id="licensetext" tabindex="0">' + esc(l.text) + '</pre><div class="btns"><button class="btn primary" data-close>Done</button></div>');
}

async function aboutNotices(a) {
  const groups = [];
  for (const c of a.notices) { let g = groups.find(x => x.name === c.group); if (!g) groups.push(g = { name: c.group, items: [] }); g.items.push(c); }
  const el = dialog('<h2>' + esc(t('Open source notices')) + '</h2><p class="about-note">' + esc(t('Halyard is built with these components, and each one keeps its own license.')) + '</p>' +
    '<div id="noticelist"><input type="search" id="noticefind" placeholder="Search" aria-label="Search" autocomplete="off"><div class="about-count" id="noticecount"></div><div class="about-groups">' +
    groups.map(g => '<section class="about-group"><h3>' + esc(t(g.name)) + '</h3><div class="setlist">' + g.items.map(c =>
      '<button type="button" class="setlink about-item" data-notice="' + esc(c.id) + '" data-find="' + esc((c.name + ' ' + c.version + ' ' + c.license).toLowerCase()) + '"><span class="sl-title">' + esc(c.name) + (c.version ? ' <span class="about-v">' + esc(c.version) + '</span>' : '') + '</span><span class="sl-note">' + esc(c.license) + '</span></button>').join('') + '</div></section>').join('') +
    '</div></div><div id="noticeview" hidden><button type="button" class="btn" id="noticeback">Back</button><h3 id="noticetitle"></h3><div class="about-note" id="noticelic"></div><pre class="about-text" id="noticetext" tabindex="0"></pre></div>' +
    '<div class="btns"><button class="btn primary" data-close>Done</button></div>');
  const count = () => { const n = $$('.about-item:not([hidden])', el).length; $('#noticecount', el).textContent = t('{x} components', { x: n }); $$('.about-group', el).forEach(s => { s.hidden = !s.querySelector('.about-item:not([hidden])'); }); };
  count();
  $('#noticefind', el).oninput = ev => { const q = ev.target.value.trim().toLowerCase(); $$('.about-item', el).forEach(b => { b.hidden = !!q && !b.dataset.find.includes(q); }); count(); };
  $$('[data-notice]', el).forEach(b => b.onclick = async () => {
    try {
      const r = await api('about/notice?platform=desktop&id=' + encodeURIComponent(b.dataset.notice));
      $('#noticetitle', el).textContent = r.component.name + (r.component.version ? ' ' + r.component.version : '');
      $('#noticelic', el).textContent = r.component.license;
      $('#noticetext', el).textContent = r.text;
      $('#noticelist', el).hidden = true; $('#noticeview', el).hidden = false; $('#noticetext', el).scrollTop = 0;
    } catch (e) { toast(t('This notice is not available.'), { err: true }); }
  });
  $('#noticeback', el).onclick = () => { $('#noticeview', el).hidden = true; $('#noticelist', el).hidden = false; };
}
