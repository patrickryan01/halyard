// The PDF viewer: a PDF attachment opens inside the window, so it can be read, marked up, filled in and signed
// without leaving the message. The engine is PDFium, built for the browser and kept in vendor/embedpdf (MIT and
// Apache-2.0, see vendor/embedpdf/LICENSE). Nothing is fetched from the internet: the engine, its fonts and its
// stamps all come from the window itself.
let pdfMod = null;
// mountPdf draws the viewer for one PDF inside host. src is a URL the window can read (an attachment, or a file the person picked).
async function mountPdf(host, src) {
  pdfMod = pdfMod || await import('./vendor/embedpdf/embedpdf.js');
  const viewer = pdfMod.default.init({
    type: 'container', target: host, src: new URL(src, location.href).href,
    worker: true, wasmUrl: new URL('vendor/embedpdf/pdfium.wasm', location.href).href,
    fontFallback: null, fonts: { ui: null, signature: null }, tabBar: 'never',
    stamp: { manifests: [] },
    theme: { preference: (document.documentElement.dataset.theme === 'dark') ? 'dark' : 'light' },
  });
  addTypedSignature(host, viewer);
  pinchZoom(host);
  return viewer;
}

// Safari reports a trackpad pinch as gesture events and sends no wheel events, so the viewer's own Ctrl+wheel zoom never hears it. Each step of the pinch
// goes to the viewer as the Ctrl+wheel event a Chrome pinch would send, so the PDF zooms in place and the window around it stays where it is.
function pinchZoom(host) {
  let last = 1;
  const opts = { passive: false, capture: true };
  host.addEventListener('gesturestart', e => { e.preventDefault(); last = 1; }, opts);
  host.addEventListener('gesturechange', e => {
    e.preventDefault();
    const r = e.scale / last; last = e.scale;
    if (!isFinite(r) || r <= 0 || r === 1) return;
    const t = (e.composedPath && e.composedPath()[0]) || host;
    t.dispatchEvent(new WheelEvent('wheel', { bubbles: true, cancelable: true, composed: true, ctrlKey: true, clientX: e.clientX, clientY: e.clientY, deltaY: -Math.log(r) * 100, deltaMode: 0 }));
  }, opts);
  host.addEventListener('gestureend', e => e.preventDefault(), opts);
}

// A typed signature: the person types a name, picks a hand, and it becomes a signature they can place like a drawn one.
const SIGN_HANDS = [
  "'Segoe Script','Snell Roundhand','Apple Chancery','URW Chancery L','Z003',cursive",
  "'Brush Script MT','Lucida Handwriting','Comic Sans MS','Comic Neue',cursive",
  "Georgia,'Times New Roman',serif",
];
function signaturePng(text, hand) {
  const c = document.createElement('canvas'), x = c.getContext('2d');
  const style = (hand === SIGN_HANDS[2] ? 'italic ' : '') + '96px ' + hand;
  x.font = style;
  const w = Math.ceil(x.measureText(text).width) + 40, h = 150;
  c.width = w; c.height = h;
  x.font = style; x.fillStyle = '#10203a'; x.textBaseline = 'alphabetic'; x.fillText(text, 20, 106);
  return new Promise(r => c.toBlob(async b => r({ w, h, url: c.toDataURL('image/png'), data: await b.arrayBuffer() }), 'image/png'));
}
function addTypedSignature(host, viewer) {
  const b = document.createElement('button');
  b.className = 'btn typesig'; b.textContent = 'Type a signature';
  host.style.position = 'relative'; host.append(b);
  b.onclick = () => {
    const el = dialog('<h2>Type a signature</h2><input id="sgname" placeholder="Your name" style="width:100%">' +
      '<div class="sghands">' + SIGN_HANDS.map((h, i) => '<label class="sghand"><input type="radio" name="sghand" value="' + i + '"' + (i === 0 ? ' checked' : '') + '><span style="font:' + (i === 2 ? 'italic ' : '') + '30px ' + h.replace(/"/g, "'") + '" data-sgs></span></label>').join('') + '</div>' +
      '<div class="btns"><button class="btn" data-close>Cancel</button><button class="btn primary" id="sgsave">Save</button></div>');
    const name = $('#sgname', el), preview = () => $$('[data-sgs]', el).forEach(s => { s.textContent = name.value || '\u00a0'; });
    name.oninput = preview; name.focus();
    $('#sgsave', el).onclick = async () => {
      const text = name.value.trim(); if (!text) return;
      const hand = SIGN_HANDS[+($('input[name=sghand]:checked', el) || { value: 0 }).value];
      const png = await signaturePng(text, hand);
      const reg = await viewer.registry;
      const sig = reg.getPlugin('signature');
      sig.provides().addEntry({ signature: { creationType: 'type', previewDataUrl: png.url, label: text, imageMimeType: 'image/png', imageSize: { width: png.w, height: png.h }, imageData: png.data } });
      el.remove();
    };
  };
}
async function openPdf(url, name) {
  const el = dialog('<div class="pdfhead"><b>' + esc(name) + '</b><button class="btn" data-close>Close</button></div><div id="pdfhost" class="pdfhost"></div>', null, true);
  el.querySelector('.dialog').classList.add('pdfdialog');
  try {
    await mountPdf(el.querySelector('#pdfhost'), url);
  } catch (e) { // the viewer could not start: fall back to saving the file, as before
    el.remove();
    const d = document.createElement('a'); d.href = url; d.download = name; document.body.appendChild(d); d.click(); d.remove();
  }
  return el;
}
document.addEventListener('click', e => {
  const a = e.target.closest && e.target.closest('a.att[data-pdf]');
  if (!a) return;
  e.preventDefault();
  openPdf(a.href, a.dataset.pdf);
});

// A picture attachment opens in the window too, full size, with a way to save it.
function openImage(url, name) {
  const el = dialog('<div class="pdfhead"><b>' + esc(name) + '</b><span><a class="btn" href="' + esc(url) + '" download="' + esc(name) + '">Save as file</a> <button class="btn" data-close>Close</button></span></div><div class="imghost"><img alt="' + esc(name) + '" src="' + esc(url) + '"></div>');
  el.querySelector('.dialog').classList.add('pdfdialog');
  return el;
}
document.addEventListener('click', e => {
  const a = e.target.closest && e.target.closest('a.att[data-img]');
  if (!a) return;
  e.preventDefault();
  openImage(a.href, a.dataset.img);
});
