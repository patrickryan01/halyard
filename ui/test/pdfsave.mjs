// pdfsave.mjs IN OUT X Y W H: the PDF editor's own engine (the vendored PDFium) opens IN, puts a text note on page 1 at that place (points from the top left
// of the page) and saves it the way the editor's Save does, to OUT. Pdftools' test reads OUT to see that a signed PDF kept its signature.
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const [, , inp, out, x, y, w, h] = process.argv;
const V = path.join(path.dirname(fileURLToPath(import.meta.url)), '..', 'web', 'vendor', 'embedpdf');
globalThis.fetch = async u => { const b = fs.readFileSync(String(u).replace('file://', '')); return { arrayBuffer: async () => b.buffer.slice(b.byteOffset, b.byteOffset + b.byteLength) }; };
const { createPdfiumEngine } = await import(path.join(V, 'direct-engine-DVLMOJWp.js'));
const eng = await createPdfiumEngine('file://' + path.join(V, 'pdfium.wasm'));
const src = fs.readFileSync(inp);
const doc = await eng.openDocumentBuffer({ id: 'd', content: src.buffer.slice(src.byteOffset, src.byteOffset + src.byteLength) }).toPromise();
if (x !== undefined) {
  const note = { type: 3, id: 'n1', pageIndex: 0, contents: 'a note', rect: { origin: { x: +x, y: +y }, size: { width: +w, height: +h } }, color: '#000000', fontFamily: 4, fontSize: 14, fontColor: '#112233', textAlign: 0, verticalAlign: 0, opacity: 1, flags: [] };
  await eng.createPageAnnotation(doc, doc.pages[0], note).toPromise();
}
const saved = await eng.saveAsCopy(doc).toPromise();
fs.writeFileSync(out, Buffer.from(saved));
