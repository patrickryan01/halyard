// patch-embedpdf.mjs: after the EmbedPDF bundles in ui/web/vendor/embedpdf are refreshed, run this to put Halyard's one change back. PDFium saves a
// document it opened as a whole new file, which voids every signature in it. With this change a signed document is saved as an incremental update, the
// original bytes untouched and only the changed objects added after them, which is how Acrobat saves a signed file and why its signature stays valid.
// It changes the engine inside direct-engine and the copy of it that the worker runs, and stops if either one reads differently from what it expects.
// Usage: node tools/patch-embedpdf.mjs [--check]
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const dir = path.join(path.dirname(fileURLToPath(import.meta.url)), '..', 'ui', 'web', 'vendor', 'embedpdf');
const check = process.argv.includes('--check');

const jobs = [
  {
    file: 'direct-engine-DVLMOJWp.js',
    edits: [
      {
        from: 'saveDocument(e){const t=this.pdfiumModule.PDFiumExt_OpenFileWriter();this.pdfiumModule.PDFiumExt_SaveAsCopy(e,t);',
        to: 'saveDocument(e,hlyInc){const t=this.pdfiumModule.PDFiumExt_OpenFileWriter();if(hlyInc){if(!this.pdfiumModule.FPDF_SaveAsCopy(e,t,1)){this.pdfiumModule.PDFiumExt_CloseFileWriter(t);throw new Error("Could not save the signed PDF as an update after its signature")}}else this.pdfiumModule.PDFiumExt_SaveAsCopy(e,t);',
      },
      {
        from: 'const o=this.saveDocument(r.docPtr);return this.logger.perf(de,ce,"SaveAsCopy","End",e.id),t.resolve(o)',
        to: 'const o=this.saveDocument(r.docPtr,this.pdfiumModule.FPDF_GetSignatureCount(r.docPtr)>0);return this.logger.perf(de,ce,"SaveAsCopy","End",e.id),t.resolve(o)',
      },
    ],
  },
  {
    // the worker runs a copy of the engine held as a string, with each line break written as \n
    file: 'worker-engine-BCCrxWYm.js',
    edits: [
      {
        from: 'saveDocument(docPtr) {\\n    const writerPtr = this.pdfiumModule.PDFiumExt_OpenFileWriter();\\n    this.pdfiumModule.PDFiumExt_SaveAsCopy(docPtr, writerPtr);',
        to: 'saveDocument(docPtr, hlyInc) {\\n    const writerPtr = this.pdfiumModule.PDFiumExt_OpenFileWriter();\\n    if (hlyInc) { if (!this.pdfiumModule.FPDF_SaveAsCopy(docPtr, writerPtr, 1)) { this.pdfiumModule.PDFiumExt_CloseFileWriter(writerPtr); throw new Error("Could not save the signed PDF as an update after its signature"); } } else this.pdfiumModule.PDFiumExt_SaveAsCopy(docPtr, writerPtr);',
      },
      {
        from: 'const buffer = this.saveDocument(ctx.docPtr);\\n    this.logger.perf(LOG_SOURCE$1, LOG_CATEGORY$1, `SaveAsCopy`',
        to: 'const buffer = this.saveDocument(ctx.docPtr, this.pdfiumModule.FPDF_GetSignatureCount(ctx.docPtr) > 0);\\n    this.logger.perf(LOG_SOURCE$1, LOG_CATEGORY$1, `SaveAsCopy`',
      },
    ],
  },
];

let bad = false;
for (const j of jobs) {
  const p = path.join(dir, j.file);
  let s = fs.readFileSync(p, 'utf8');
  let changed = false;
  for (const e of j.edits) {
    if (s.includes(e.to)) continue; // already done
    const n = s.split(e.from).length - 1;
    if (n !== 1) { console.error(`${j.file}: expected one place to change, found ${n}: ${e.from.slice(0, 70)}`); bad = true; continue; }
    s = s.replace(e.from, () => e.to);
    changed = true;
  }
  if (changed && !check) fs.writeFileSync(p, s);
  if (changed && check) { console.error(`${j.file}: not patched`); bad = true; }
}
process.exit(bad ? 1 : 0);
