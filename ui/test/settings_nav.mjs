// Settings: one dialog with a row of tabs, a plain list of Mail tools rows, and a way back from every page it opens.
// Opens each tool page, the shortcuts page and Add an account, and gets back to the main Settings by the arrow, the breadcrumb, Escape and Done.
// Also keeps an inventory: every control that sat in Settings before is still in it.
// Usage: PLAYWRIGHT=... CHROME=... node settings_nav.mjs DAEMON   (a demo build: go build -tags demo ./cmd/halyardd)
const { chromium } = await import(process.env.PLAYWRIGHT || '/home/ryan/.local/share/mise/installs/playwright/latest/node_modules/playwright/index.mjs');
import { spawn } from 'node:child_process';
import { idle } from './wait.mjs';
import { mkdtempSync } from 'node:fs';
import { tmpdir } from 'node:os';
import path from 'node:path';

const dir = mkdtempSync(path.join(tmpdir(), 'ui-settings-'));
const p = spawn(process.argv[2], ['--data', dir, '--demo', '1'], { env: { ...process.env, HALYARD_NO_KEYRING: '1', HALYARD_MCP_ADDR: '127.0.0.1:0', HALYARD_NO_BROWSER: '1' } });
let buf = '';
const url = await new Promise(r => p.stdout.on('data', d => { buf += d; const m = buf.match(/open (http:\/\/\S+)/); if (m) r(m[1]); }));
const b = await chromium.launch({ executablePath: process.env.CHROME });
const errors = [];
const must = (c, m) => { console.log((c ? 'PASS ' : 'FAIL ') + m); if (!c) errors.push(m); };
const TABS = ['accounts', 'appearance', 'behavior', 'defaultapp', 'mcp', 'assistant', 'tools', 'signin', 'about'];
const TOOLS = [['identities', 'Identities and signatures'], ['rules', 'Filters'], ['templates', 'Templates'], ['vacation', 'Vacation reply'], ['sieve', 'Server filters'], ['security', 'Encryption keys'], ['dav', 'Calendar and contacts server'], ['importExport', 'Import mail'], ['contacts', 'Contacts'], ['calendar', 'Calendar'], ['general', 'More settings']];
// every control Settings held before the tabs, by where the person reaches it
const INVENTORY = { accounts: ['#addacct', '[data-name]', '[data-sig]', '[data-reauth]', '[data-rm]'], appearance: ['#theme', '#density'], behavior: ['#undo', '#imgs', '#notif'], defaultapp: ['#defapp'], mcp: ['#mcpbox'], signin: ['#sg_id', '#sg_sec', '#sm_id', '#sm_ten'] };

for (const [label, vp] of [['desktop', { width: 1300, height: 850 }], ['narrow', { width: 390, height: 800 }]]) {
  const pg = await b.newPage({ viewport: vp });
  pg.on('pageerror', e => errors.push('pageerror ' + e.message));
  await pg.goto(url); await pg.waitForSelector('#settings'); await idle(pg);
  const open = async () => { await pg.click('#settings'); await pg.waitForSelector('.dialog.settingsdlg'); };
  const tab = () => pg.locator('.settingsdlg .en-tab[aria-selected="true"]').getAttribute('data-settab');
  await open();
  must((await pg.locator('.settingsdlg [role=tab]').count()) === TABS.length, label + ': the tab row has every section');
  must((await pg.locator('.toolgrid, .settingsdlg .btn[data-tool]').count()) === 0, label + ': no button bubbles for the sub menus');
  for (const t of TABS) {
    await pg.click(`.settingsdlg [data-settab="${t}"]`);
    must((await tab()) === t && await pg.locator('#setpanel-' + t).isVisible() && (await pg.locator('.setpanel:visible').count()) === 1, label + ': tab ' + t + ' shows only its panel');
    for (const sel of INVENTORY[t] || []) must((await pg.locator('#setpanel-' + t + ' ' + sel).count()) > 0, label + ': ' + t + ' still has ' + sel);
  }
  must((await pg.locator('#keys, #save').count()) === 2, label + ': Keyboard shortcuts and Save are still there');
  await pg.keyboard.press('Escape'); must((await pg.locator('.scrim').count()) === 0, label + ': Escape closes the main Settings');
  // Mail tools is a list of rows, each a title and a note
  await open(); await pg.click('[data-settab="tools"]');
  must((await pg.locator('.setlink').count()) === TOOLS.length, label + ': one row per mail tool');
  for (const [id, title] of TOOLS) {
    const row = pg.locator(`.setlink[data-tool="${id}"]`);
    must((await row.locator('.sl-title').innerText()).trim() === title && (await row.locator('.sl-note').innerText()).trim().length > 10, label + ': row ' + title + ' has its title and note');
  }
  const sizes = await pg.locator('.setlink').evaluateAll(e => new Set(e.map(x => x.className + getComputedStyle(x).fontSize + getComputedStyle(x.querySelector('.sl-title')).fontSize)).size);
  must(sizes === 1, label + ': every row is one size');
  // a tool that cannot open leaves the person in Settings: Server filters needs an IMAP account and the demo has none
  await pg.evaluate(() => document.querySelectorAll('.scrim').forEach(e => e.remove())); await open(); await pg.click('[data-settab="tools"]'); await pg.click('.setlink[data-tool="sieve"]');
  await pg.waitForSelector('.dialog.settingsdlg', { timeout: 8000 }); must((await tab()) === 'tools', label + ': a tool that cannot open leaves you in Settings');
  // each page opens, names where it is, and goes back four ways
  const pages = TOOLS.filter(x => x[0] !== 'sieve').map(([id, t]) => ({ sel: `[data-tool="${id}"]`, tab: 'tools', title: t })).concat([{ sel: '#keys', tab: 'tools', title: 'Keyboard shortcuts' }, { sel: '#addacct', tab: 'accounts', title: 'Add an account' }]);
  for (const pgx of pages) for (const how of ['arrow', 'crumb', 'escape', 'done']) {
    await pg.evaluate(() => document.querySelectorAll('.scrim').forEach(e => e.remove()));
    await open(); await pg.click(`[data-settab="${pgx.tab}"]`); await pg.locator('.settingsdlg ' + pgx.sel).first().click();
    await pg.waitForSelector('.dialog.subpage .settrail'); await idle(pg);
    const crumbs = (await pg.locator('.settrail .en-crumbs li').allInnerTexts()).map(x => x.trim());
    if (how === 'arrow') must(crumbs.length === 3 && crumbs[0] === 'Settings' && crumbs[2] === pgx.title, label + ': ' + pgx.title + ' shows the trail ' + crumbs.join(' > '));
    if (how === 'arrow') await pg.click('.settrail .icon'); else if (how === 'crumb') await pg.click('.settrail .crumblink >> nth=0');
    else if (how === 'escape') await pg.keyboard.press('Escape');
    else { const d = pg.locator('.dialog.subpage [data-close]'); if (!await d.count()) { await pg.keyboard.press('Escape'); } else await d.first().click(); }
    await pg.waitForSelector('.dialog.settingsdlg');
    must((await pg.locator('.dialog.subpage').count()) === 0 && (await tab()) === pgx.tab, label + ': ' + pgx.title + ' back by ' + how + ' lands on Settings, tab ' + pgx.tab);
  }
  // Escape from the main Settings after a trip closes it, and a page outside Settings (the palette's Identities) has no trail
  await pg.keyboard.press('Escape'); must((await pg.locator('.scrim').count()) === 0, label + ': Escape on the main Settings closes it');
  await pg.keyboard.press('Control+k'); await pg.waitForSelector('.palette #pq'); await pg.fill('#pq', 'Identities'); await pg.keyboard.press('Enter'); await pg.waitForSelector('.dialog');
  must((await pg.locator('.settrail').count()) === 0, label + ': a tool opened outside Settings has no trail');
  await pg.close();
}
await b.close(); p.kill();
if (errors.length) { console.log('\n' + errors.length + ' failed'); process.exit(1); }
console.log('\nall passed');
