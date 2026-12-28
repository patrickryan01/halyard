// About Halyard: the last tab of Settings. Checks that it shows the version the program was stamped with, the license line, the full license
// and every bundled third party component, in English and in each of the other 13 languages, and that the pages go back the way every Settings page does.
// Usage: PLAYWRIGHT=... CHROME=... [SHOTS=dir] node about.mjs DAEMON   (a demo build: go build -tags demo ./cmd/halyardd)
const { chromium } = await import(process.env.PLAYWRIGHT || '/home/ryan/.local/share/mise/installs/playwright/latest/node_modules/playwright/index.mjs');
import { spawn } from 'node:child_process';
import { idle } from './wait.mjs';
import { mkdtempSync, mkdirSync, readFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import path from 'node:path';

const dir = mkdtempSync(path.join(tmpdir(), 'ui-about-'));
const p = spawn(process.argv[2], ['--data', dir, '--demo', '1'], { env: { ...process.env, HALYARD_NO_KEYRING: '1', HALYARD_MCP_ADDR: '127.0.0.1:0', HALYARD_NO_BROWSER: '1' } });
let buf = '';
const url = await new Promise(r => p.stdout.on('data', d => { buf += d; const m = buf.match(/open (http:\/\/\S+)/); if (m) r(m[1]); }));
const b = await chromium.launch({ executablePath: process.env.CHROME });
const errors = [];
const must = (c, m) => { console.log((c ? 'PASS ' : 'FAIL ') + m); if (!c) errors.push(m); };
const shots = process.env.SHOTS; if (shots) mkdirSync(shots, { recursive: true });
const shot = async (pg, name) => { if (shots) await pg.screenshot({ path: path.join(shots, name + '.png') }); };
const here = path.dirname(new URL(import.meta.url).pathname);
const LANGS = ['es', 'fr', 'it', 'de', 'nb', 'bg', 'el', 'ko', 'ja', 'vi', 'hi', 'zh-Hans', 'ar'];

const pg = await b.newPage({ viewport: { width: 1300, height: 900 } });
pg.on('pageerror', e => errors.push('pageerror ' + e.message));
await pg.goto(url); await pg.waitForSelector('#settings'); await idle(pg);
const state = await pg.evaluate(() => api('state'));
const about = await pg.evaluate(() => api('about?platform=desktop'));
must(about.version === state.version, 'the About version is the one the program reports (' + about.version + ')');
must(!!about.build && about.build.includes('/'), 'the build is stamped: ' + about.build);

const open = async () => { await pg.click('#settings'); await pg.waitForSelector('.dialog.settingsdlg'); await pg.click('[data-settab="about"]'); await pg.waitForSelector('#aboutline'); };
await open();
const txt = s => pg.locator(s).innerText();
must((await txt('#aboutline')).trim() === 'Halyard is source available under the EmberNet Source License Agreement 1.0', 'the license line reads as asked');
must((await txt('#aboutver')).includes(about.version) && (await txt('#aboutbuild')).includes(about.build), 'version and build are on the screen');
must((await txt('#aboutcopy')).includes('Fireball Industries LLC'), 'the copyright names Fireball Industries LLC');
must((await pg.locator('#aboutweb').getAttribute('href')) === 'https://github.com/patrickryan01/halyard', 'the official website link');
must((await pg.locator('.about-mark').evaluate(i => i.complete && i.naturalWidth > 0)), 'the Halyard mark loads');
await shot(pg, 'about-desktop');

// the license, read in the app
await pg.click('#aboutlic'); await pg.waitForSelector('#licensetext');
const lic = await txt('#licensetext');
must(lic.includes('EmberNet Source License Agreement 1.0') && lic.includes('Halyard') && lic.length > 5000, 'the full license text is in the app (' + lic.length + ' characters)');
must(lic.replace(/\s+/g, ' ').trim() === readFileSync(path.join(here, '../../LICENSE'), 'utf8').replace(/\s+/g, ' ').trim(), 'it is the repository LICENSE, word for word');
await shot(pg, 'license-desktop');
const crumbs = (await pg.locator('.settrail .en-crumbs li').allInnerTexts()).map(x => x.trim());
must(crumbs.join(' > ') === 'Settings > About Halyard > License', 'the way back reads ' + crumbs.join(' > '));
await pg.click('.settrail .icon'); await pg.waitForSelector('.dialog.settingsdlg');
must((await pg.locator('.settingsdlg .en-tab[aria-selected="true"]').getAttribute('data-settab')) === 'about', 'the arrow goes back to About');

// the notices
await pg.click('#aboutnot'); await pg.waitForSelector('.about-item');
const n = await pg.locator('.about-item').count();
must(n === about.notices.length && n > 100, 'the notices list every component (' + n + ')');
const groups = await pg.locator('.about-group h3').allInnerTexts();
must(['Go libraries', 'Document editors', 'Fonts', 'PDF viewer'].every(g => groups.includes(g)), 'groups: ' + groups.join(', '));
await shot(pg, 'notices-desktop');
await pg.fill('#noticefind', 'modernc.org/sqlite');
must((await pg.locator('.about-item:not([hidden])').count()) === 1, 'search narrows to one component');
await pg.click('.about-item:not([hidden])');
await pg.waitForSelector('#noticetext:visible');
const nt = await txt('#noticetext');
must(nt.length > 500 && /BSD|Redistribution/i.test(nt), 'a component opens its own license text');
await shot(pg, 'notice-desktop');
await pg.click('#noticeback'); must(await pg.locator('#noticelist').isVisible(), 'back returns to the list');
await pg.keyboard.press('Escape'); await pg.waitForSelector('.dialog.settingsdlg');
must((await pg.locator('.settingsdlg .en-tab[aria-selected="true"]').getAttribute('data-settab')) === 'about', 'Escape goes back to About');
await pg.keyboard.press('Escape');

// every language
const cat = l => JSON.parse(readFileSync(path.join(here, '../web/i18n', l + '.json'), 'utf8'));
for (const l of LANGS) {
  await pg.evaluate(l => api('settings', { language: l }), l);
  await pg.reload(); await pg.waitForSelector('#settings'); await idle(pg);
  await open(); await idle(pg);
  const c = cat(l);
  const line = (await txt('#aboutline')).trim();
  must(line === c['Halyard is source available under the EmberNet Source License Agreement 1.0'] && line.includes('EmberNet Source License Agreement 1.0'), l + ': the license line is translated and keeps the license name');
  must((await txt('#aboutlic')).trim() === c['Read the full license'] && (await txt('#aboutnot')).trim() === c['Open source notices'], l + ': the two buttons are translated');
  must((await txt('#aboutver')).trim() === c['Version {x}'].replace('{x}', about.version), l + ': the version line is translated');
  if (l === 'de' || l === 'ja' || l === 'ar') await shot(pg, 'about-' + l);
  await pg.keyboard.press('Escape');
}
await pg.evaluate(() => api('settings', { language: 'auto' }));
await b.close(); p.kill();
console.log(errors.length ? errors.length + ' FAILED' : 'ALL PASS');
process.exit(errors.length ? 1 : 0);
