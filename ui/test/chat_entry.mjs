// The app rail: Mail and PDF on the far left, Ctrl+1 and Ctrl+2 switch, a PDF opens from the computer into a tab and
// draws, and going back to Mail keeps the window as it was. Usage: CHROME=... node rail.mjs DEMO_DAEMON (SHOTS=dir keeps screens)
const { chromium } = await import(process.env.PLAYWRIGHT || '/home/ryan/.local/share/mise/installs/playwright/latest/node_modules/playwright/index.mjs');
import { spawn } from 'node:child_process';
import { mkdtempSync } from 'node:fs';
import { tmpdir } from 'node:os';
import path from 'node:path';

const dir = mkdtempSync(path.join(tmpdir(), 'ui-chat-'));
const p = spawn(process.argv[2], ['--data', dir, '--demo', '3'], { env: { ...process.env, HALYARD_NO_KEYRING: '1', HALYARD_MCP_ADDR: '127.0.0.1:0' } });
let buf = '';
const url = await new Promise(r => p.stdout.on('data', d => { buf += d; const m = buf.match(/open (http:\/\/\S+)/); if (m) r(m[1]); }));
const b = await chromium.launch({ executablePath: process.env.CHROME });
const pg = await b.newPage({ viewport: { width: 1300, height: 800 } });
const errors = [];
pg.on('pageerror', e => errors.push('pageerror ' + e.message));
const must = (c, m) => { if (!c) errors.push('FAILED: ' + m); };
const shot = async n => { if (process.env.SHOTS) await pg.screenshot({ path: path.join(process.env.SHOTS, n + '.png') }); };
await pg.goto(url); await pg.waitForSelector('.row');
// not connected: Chat is in the left list right under Inbox, and the bell is not there
const names = await pg.locator('nav.side > button.nav, nav.side > .compose-btn').evaluateAll(els => els.map(e => e.textContent.trim().replace(/\d+$/, '')));
const ii = names.findIndex(n => /^Inbox/.test(n));
must(ii >= 0 && /^Chat/.test(names[ii + 1] || ''), 'Chat sits directly below Inbox in the left list, got ' + JSON.stringify(names));
must(await pg.locator('#chatbell').count() === 0, 'no bell before Hearth is connected');
await shot('chat-rail-before-connect');
// a Fireball account gets Fireball's Hearth address filled in
await pg.evaluate(() => { S.data.accounts[0].email = 'someone@fireballz.ai'; });
await pg.click('#chatnav');
await pg.waitForSelector('#chvord');
must(await pg.locator('#toolview').isVisible(), 'Chat opens full window');
must((await pg.locator('#churl').inputValue()) === 'https://hearth.fireballz.ai', 'the Hearth address is filled in for a fireballz.ai account');
must(await pg.locator('#chvord').isVisible(), 'Sign in with Vord is offered');
must(!/API tokens/.test(await pg.locator('.fconn').innerText()), 'the token text names no page that is not there');
await shot('chat-connect-form');
// connected: the bell and the unread count appear
await pg.route('**/api/hearth/chat*', r => r.fulfill({ contentType: 'application/json', body: JSON.stringify({ connected: true, name: 'Pat', unread: 3, frame: 'about:blank' }) }));
await pg.evaluate(() => H.chat.refresh());
await pg.click('#rail [data-tool=mail]');
await pg.waitForSelector('#chatbell');
must(/3/.test(await pg.locator('#chatnav').innerText()), 'the unread count shows on the Chat entry');
await shot('chat-rail-after-connect');
await b.close(); p.kill();
if (errors.length) { console.log(errors.join('\n')); process.exit(1); }
console.log('chat_entry ok');
