// The PDF viewer: a PDF attachment opens inside the window, so it can be read, marked up, filled in and signed
// without leaving the message. The engine is PDFium, built for the browser and kept in vendor/embedpdf (MIT and
// Apache-2.0, see vendor/embedpdf/LICENSE). Nothing is fetched from the internet: the engine, its fonts and its
// stamps all come from the window itself.
let pdfMod = null;
async function openPdf(url, name) {
  const el = dialog('<div class="pdfhead"><b>' + esc(name) + '</b><button class="btn" data-close>Close</button></div><div id="pdfhost" class="pdfhost"></div>', null, true);
  el.querySelector('.dialog').classList.add('pdfdialog');
  try {
    pdfMod = pdfMod || await import('./vendor/embedpdf/embedpdf.js');
    pdfMod.default.init({
      type: 'container', target: el.querySelector('#pdfhost'), src: new URL(url, location.href).href,
      worker: true, wasmUrl: new URL('vendor/embedpdf/pdfium.wasm', location.href).href,
      fontFallback: null, fonts: { ui: null, signature: null }, tabBar: 'never',
      stamp: { manifests: [] },
      theme: { preference: (document.documentElement.dataset.theme === 'dark') ? 'dark' : 'light' },
    });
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
