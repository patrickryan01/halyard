// The app rail: Mail and PDF on the far left, Ctrl+1 and Ctrl+2 switch, a PDF opens from the computer into a tab and
// draws, and going back to Mail keeps the window as it was. Usage: CHROME=... node rail.mjs DEMO_DAEMON (SHOTS=dir keeps screens)
const { chromium } = await import(process.env.PLAYWRIGHT || '/home/ryan/.local/share/mise/installs/playwright/latest/node_modules/playwright/index.mjs');
import { spawn } from 'node:child_process';
import { mkdtempSync } from 'node:fs';
import { tmpdir } from 'node:os';
import path from 'node:path';

const pdf = () => {
  const content = 'BT /F1 18 Tf 72 720 Td (Rail test page) Tj ET\n';
  const objs = ['<< /Type /Catalog /Pages 2 0 R >>', '<< /Type /Pages /Kids [3 0 R] /Count 1 >>',
    '<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Contents 4 0 R /Resources << /Font << /F1 5 0 R >> >> >>',
    `<< /Length ${content.length} >>\nstream\n${content}endstream`, '<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>'];
  let b = '%PDF-1.4\n'; const off = [];
  objs.forEach((o, i) => { off.push(b.length); b += `${i + 1} 0 obj\n${o}\nendobj\n`; });
  const x = b.length;
  b += `xref\n0 ${objs.length + 1}\n0000000000 65535 f \n` + off.map(o => String(o).padStart(10, '0') + ' 00000 n \n').join('');
  return Buffer.from(b + `trailer\n<< /Size ${objs.length + 1} /Root 1 0 R >>\nstartxref\n${x}\n%%EOF\n`);
};

const dir = mkdtempSync(path.join(tmpdir(), 'ui-rail-'));
const p = spawn(process.argv[2], ['--data', dir, '--demo', '3'], { env: { ...process.env, HALYARD_NO_KEYRING: '1', HALYARD_MCP_ADDR: '127.0.0.1:0' } });
let buf = '';
const url = await new Promise(r => p.stdout.on('data', d => { buf += d; const m = buf.match(/open (http:\/\/\S+)/); if (m) r(m[1]); }));
const b = await chromium.launch({ executablePath: process.env.CHROME });
const pg = await b.newPage({ viewport: { width: 1300, height: 800 } });
const errors = [];
const origin = new URL(url).origin;
pg.on('pageerror', e => errors.push('pageerror ' + e.message));
pg.on('request', r => { const u = r.url(); if (!u.startsWith(origin) && !u.startsWith('blob:') && !u.startsWith('data:')) errors.push('outside request ' + u); });
const must = (c, m) => { if (!c) errors.push('FAILED: ' + m); };
const shot = async n => { if (process.env.SHOTS) await pg.screenshot({ path: path.join(process.env.SHOTS, n + '.png') }); };
await pg.goto(url); await pg.waitForSelector('.row');
const rail = await pg.$$eval('#rail .railbtn', els => els.map(e => e.getAttribute('aria-label')));
must(rail.join(',') === 'Mail,Calendar,Chat,Documents,Sheets,Slides,PDF,Files', 'the rail reads Mail, Calendar, Chat, Documents, Sheets, Slides, PDF, Files, got ' + rail.join(','));
must((await pg.locator('#rail .railbtn.on').getAttribute('data-tool')) === 'mail', 'Mail is the tool on first sight');
await shot('rail-mail');
await pg.click('#rail [data-tool=pdf]');
await pg.waitForSelector('.toolside');
must(await pg.locator('#toolview').isVisible(), 'the PDF tool fills the window');
must(await pg.locator('.toolside [data-openpdf]').isVisible(), 'the tool has its own Open button');
await shot('rail-pdf-empty');
// keys typed in a tool are not mail shortcuts: e archives and # deletes in Mail, and nothing may happen here
await pg.keyboard.press('e'); await pg.keyboard.press('#'); await pg.keyboard.press('g'); await pg.keyboard.press('i');
must((await pg.locator('.toast, #toasts > *').count()) === 0, 'no mail shortcut ran in the PDF tool');
// Tab never reaches the mail window hidden behind the tool
for (let i = 0; i < 6; i++) await pg.keyboard.press('Tab');
must(await pg.evaluate(() => !document.getElementById('app').contains(document.activeElement)), 'Tab stays out of the mail window behind a tool');
// Ctrl+O asks for a PDF with the system file chooser
const [chooser] = await Promise.all([pg.waitForEvent('filechooser', { timeout: 5000 }).catch(() => null), pg.keyboard.press('Control+o')]);
must(!!chooser, 'Ctrl+O opens the file chooser');
await pg.setInputFiles('[data-pdffile]', { name: 'rail-test.pdf', mimeType: 'application/pdf', buffer: pdf() });
await pg.waitForSelector('.tabstrip .tab');
must((await pg.locator('.tabstrip .tab').count()) === 1, 'the PDF is a tab');
await pg.locator('.toolroot >> text=Annotate').first().waitFor({ timeout: 60000 });
const drawn = () => pg.evaluate(() => { const find = r => { for (const e of r.querySelectorAll('*')) { if (e.tagName === 'IFRAME' && e.contentDocument && find(e.contentDocument)) return true; if (e.shadowRoot && find(e.shadowRoot)) return true; if ((e.tagName === 'IMG' || e.tagName === 'CANVAS') && (e.naturalWidth || e.width) > 200) return true; } return false; }; return find(document.querySelector('.toolroot')); });
for (let i = 0; i < 120 && !(await drawn()); i++) await pg.waitForTimeout(500);
must(await drawn(), 'the PDF page is drawn');
await pg.waitForTimeout(1000);
await shot('rail-pdf-open');
await pg.keyboard.press('Control+1');
await pg.waitForSelector('.row');
must(!(await pg.locator('#toolview').isVisible()), 'Ctrl+1 returns to Mail');
must((await pg.locator('.row').count()) === 13, 'the inbox still lists thirteen conversations');
must((await pg.locator('#rail .railbtn.on').getAttribute('data-tool')) === 'mail', 'Mail is marked');
await pg.keyboard.press('Control+2');
must(await pg.locator('#toolview').isVisible(), 'Ctrl+2 goes to PDF');
must((await pg.locator('.tabstrip .tab').count()) === 1, 'the open PDF is still there');
// Back: the arrow at the start of each tool's tab bar returns to where the person came from, and is a labelled button reached by Tab
await pg.keyboard.press('Control+1'); await pg.waitForSelector('.row');
await pg.click('#rail [data-tool=doc]');
const back = () => pg.locator('.toolroot:not([hidden]) [data-back]');
await back().waitFor();
must((await back().getAttribute('aria-label')) === 'Back', 'the back arrow in Documents is labelled Back');
await back().focus(); await pg.keyboard.press('Enter');
must(!(await pg.locator('#toolview').isVisible()), 'Back from Documents returns to Mail, where the person came from');
await pg.click('#rail [data-tool=doc]'); await pg.click('#rail [data-tool=sheet]'); await back().waitFor();
await back().click();
must((await pg.locator('#rail .railbtn.on').getAttribute('data-tool')) === 'doc', 'Back from Sheets returns to Documents, which it was opened from');
await pg.click('#rail [data-tool=pdf]'); await back().click();
must((await pg.locator('#rail .railbtn.on').getAttribute('data-tool')) === 'doc', 'Back from PDF returns to the tool before it');
await shot('rail-back');
await b.close(); p.kill();
if (errors.length) { console.error(errors.join('\n')); process.exit(1); }
console.log('rail ok');
