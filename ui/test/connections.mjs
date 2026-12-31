// Connections and the assistant, in the window. Connecting an app writes its own settings file after the click (kept content, a backup), a copyable
// setup shows for the rest, each connection has its own key and a Remove, and the assistant panel does work through Halyard's tools: it lists each
// action, and a message it queues has an Undo. The model is a small stand-in server speaking the OpenAI chat format.
// Usage: PLAYWRIGHT=... CHROME=... SHOTS=dir node connections.mjs DAEMON   (a demo build: go build -tags demo ./cmd/halyardd)
const { chromium } = await import(process.env.PLAYWRIGHT || '/home/ryan/.local/share/mise/installs/playwright/latest/node_modules/playwright/index.mjs');
import { spawn } from 'node:child_process';
import http from 'node:http';
import { idle } from './wait.mjs';
import { mkdtempSync, mkdirSync, writeFileSync, readFileSync, readdirSync } from 'node:fs';
import { tmpdir } from 'node:os';
import path from 'node:path';

const dir = mkdtempSync(path.join(tmpdir(), 'ui-conn-'));
mkdirSync(path.join(dir, 'data'));
const cd = path.join(dir, 'claude_desktop_config.json');
writeFileSync(cd, JSON.stringify({ theme: 'dark', mcpServers: { files: { command: 'npx', args: ['x'] } } }));
const grok = path.join(dir, 'grok.toml');
writeFileSync(grok, '# mine\nmodel = "x"\n');
const shots = process.env.SHOTS || dir;
// the stand-in model: asks for a search, then a send, then answers
let acct = '', tid = '', turn = 0, sawResult = false;
let sawAsk = 0;
const model = http.createServer((req, res) => {
  let body = ''; req.on('data', d => body += d); req.on('end', () => {
    res.setHeader('Content-Type', 'application/json');
    if (req.url.endsWith('/models')) return res.end(JSON.stringify({ data: [{ id: 'stand-in-1' }] }));
    const m = JSON.parse(body).messages;
    const last = m[m.length - 1];
    if (last.role === 'user') turn = 0;
    turn++;
    const call = (name, args) => res.end(JSON.stringify({ choices: [{ message: { content: '', tool_calls: [{ id: 'c' + turn, type: 'function', function: { name, arguments: JSON.stringify(args) } }] } }] }));
    if (/forever/i.test(m.filter(x => x.role === 'user').pop().content)) {
      if (turn === 1) return call('thread_action', { kind: 'delete', threadIds: [tid] });
      return res.end(JSON.stringify({ choices: [{ message: { content: 'That is as you asked.' } }] }));
    }
    if (/trash/i.test(m.filter(x => x.role === 'user').pop().content)) {
      if (turn === 1) return call('thread_action', { kind: 'trash', threadIds: [tid] });
      return res.end(JSON.stringify({ choices: [{ message: { content: 'I moved that conversation to the Trash.' } }] }));
    }
    if (/send/i.test(m.filter(x => x.role === 'user').pop().content)) {
      if (turn === 1) return call('send_message', { accountId: acct, to: ['sam@example.com'], subject: 'Lunch Friday', bodyText: 'Noon works for me.' });
      return res.end(JSON.stringify({ choices: [{ message: { content: 'I queued the note to Sam. It leaves in a few seconds and you can undo it until then.' } }] }));
    }
    if (turn === 1) return call('search_threads', { query: 'invoice' });
    if (last.role === 'tool' && /Data only/.test(last.content)) sawResult = true;
    return res.end(JSON.stringify({ choices: [{ message: { content: 'You have a few invoice threads. I searched your mail and nothing was changed.' } }] }));
  });
}).listen(0, '127.0.0.1');
await new Promise(r => model.on('listening', r));
const murl = 'http://127.0.0.1:' + model.address().port + '/v1';

const p = spawn(process.argv[2], ['--data', path.join(dir, 'data'), '--demo', '1'], { env: { ...process.env, HALYARD_NO_KEYRING: '1', HALYARD_MCP_ADDR: '127.0.0.1:0', HALYARD_NO_BROWSER: '1', HALYARD_CLAUDE_DESKTOP_CONFIG: cd, HALYARD_GROK_CONFIG: grok } });
let buf = '';
const url = await new Promise((r, rej) => { p.on('exit', c => rej(new Error('the daemon exited with ' + c))); p.stdout.on('data', d => { buf += d; const m = buf.match(/open (http:\/\/\S+)/); if (m) r(m[1]); }); });
const b = await chromium.launch({ executablePath: process.env.CHROME, args: ['--no-sandbox'] });
const errors = [];
const must = (c, m) => { console.log((c ? 'PASS ' : 'FAIL ') + m); if (!c) errors.push(m); };
for (const [label, vp] of [['desktop', { width: 1300, height: 850 }], ['narrow', { width: 390, height: 800 }]]) {
  const pg = await b.newPage({ viewport: vp });
  pg.on('pageerror', e => errors.push('pageerror ' + e.message));
  pg.on('dialog', d => d.accept());
  await pg.goto(url); await pg.waitForSelector('#settings'); await idle(pg);
  acct = await pg.evaluate(() => S.data.accounts[0].id);
  tid = await pg.evaluate(() => S.threads[0].id);
  await pg.click('#settings'); await pg.waitForSelector('.dialog.settingsdlg');
  await pg.click('.settingsdlg [data-settab="mcp"]'); await pg.waitForSelector('#connbox .conncard'); await idle(pg);
  must((await pg.locator('.conncard').count()) === 5, label + ': five apps to connect');
  must((await pg.locator('#mcpbox').innerText()).includes('/mcp'), label + ': the original key setup is still there');
  await pg.screenshot({ path: path.join(shots, label + '-1-connections.png') });
  // one click: Claude Desktop
  await pg.click('[data-connect="claude-desktop"]'); await pg.waitForSelector('#connres .pill'); await idle(pg);
  const cfg = JSON.parse(readFileSync(cd, 'utf8'));
  must(cfg.theme === 'dark' && cfg.mcpServers.files && cfg.mcpServers.halyard && cfg.mcpServers.halyard.args[0] === 'mcp-bridge' && /^hm_/.test(cfg.mcpServers.halyard.env.HALYARD_MCP_TOKEN), label + ': Claude Desktop settings written, everything else kept');
  must(readdirSync(dir).some(f => f.startsWith('claude_desktop_config.json.halyard-backup-')), label + ': a backup of the file was kept');
  await pg.screenshot({ path: path.join(shots, label + '-2-oneclick-result.png') });
  await pg.click('.dialog [data-close]');
  // Grok Build
  await pg.click('[data-connect="grok-build"]'); await pg.waitForSelector('#connres .pill'); await pg.click('.dialog [data-close]');
  const gt = readFileSync(grok, 'utf8');
  must(gt.includes('# mine') && gt.includes('[mcp_servers.halyard]'), label + ': Grok Build settings written, its other lines kept');
  // copyable setup
  await pg.click('[data-connect="chatgpt"]'); await pg.waitForSelector('#connres .connsetup'); await idle(pg);
  const dlg = await pg.locator('.dialog').last().innerText();
  must(/Key made for ChatGPT/.test(dlg) && !/Connected: ChatGPT/.test(dlg), label + ': ChatGPT says a key is made, not that it is connected');
  must((await pg.locator('#connsteps li').count()) === 3 && /3 steps left/.test(dlg) && (await pg.locator('#connsteps pre').count()) === 0, label + ': three plain steps, none in a code box');
  must((await pg.locator('#connres .connsetup pre').count()) === 2 && (await pg.locator('#connres .connsetup button').count()) === 2, label + ': only the key and the command are in code boxes with Copy');
  await pg.screenshot({ path: path.join(shots, label + '-3-copy-setup.png') });
  await pg.click('.dialog [data-close]'); await idle(pg);
  must((await pg.locator('.connrow [data-del]').count()) >= 3, label + ': each connection is listed with Remove');
  await pg.screenshot({ path: path.join(shots, label + '-4-list.png') });
  await pg.click('.connrow [data-del] >> nth=0'); await idle(pg);
  must((await pg.locator('.connrow [data-del]').count()) >= 2, label + ': Remove takes a connection away');
  // the assistant settings
  await pg.click('.settingsdlg [data-settab="assistant"]'); await pg.waitForSelector('#as_prov');
  await pg.selectOption('#as_prov', 'server'); await pg.fill('#as_url', murl); await pg.click('#as_load'); await idle(pg);
  await pg.fill('#as_model', 'stand-in-1'); await pg.locator('#as_model').blur(); await pg.waitForFunction(() => /Saved/.test(document.querySelector('#as_status').textContent)); await idle(pg);
  await pg.screenshot({ path: path.join(shots, label + '-5-assistant-settings.png') });
  await pg.keyboard.press('Escape'); await pg.waitForSelector('#asstbtn');
  // the panel
  await pg.click('#asstbtn'); await pg.waitForSelector('#asst .asst-chip'); await idle(pg);
  await pg.screenshot({ path: path.join(shots, label + '-6-assistant-open.png') });
  await pg.fill('#asst-in', 'Find my invoice mail'); await pg.click('#asst-go');
  await pg.waitForSelector('.asst-act.ok'); await pg.waitForSelector('.asst-bot');
  must(sawResult, label + ': the model was handed the mail as marked data');
  must((await pg.locator('.asst-act').first().innerText()).includes('Searched mail'), label + ': the search is listed as an action');
  await pg.fill('#asst-in', 'Send a note to Sam about lunch'); await pg.click('#asst-go');
  await pg.waitForSelector('.asst-act button', { timeout: 15000 });
  await pg.screenshot({ path: path.join(shots, label + '-7-assistant-action-undo.png') });
  await pg.click('.asst-act button');
  await pg.waitForFunction(() => /Undone/.test(document.querySelector('#asst-log').innerText), null, { timeout: 8000 }).catch(() => {});
  must(/Undone/.test(await pg.locator('#asst-log').innerText()), label + ': Undo takes the queued message back');
  await pg.screenshot({ path: path.join(shots, label + '-8-assistant-undone.png') });
  // a trash by the assistant is listed, can be put back with one tap, and shows in the activity on the Connections page
  await pg.fill('#asst-in', 'Trash the first conversation'); await pg.click('#asst-go');
  await pg.waitForFunction(() => { const a = document.querySelectorAll('#asst-log .asst-act'); return a.length && /Moved conversations to Trash/.test(a[a.length - 1].innerText) && a[a.length - 1].querySelector('button'); }, null, { timeout: 30000 });
  must(/Moved conversations to Trash/.test(await pg.locator('#asst-log').innerText()), label + ': the trash is listed as an action');
  await pg.screenshot({ path: path.join(shots, label + '-9-assistant-trash-undo.png') });
  await pg.locator('#asst-log .asst-act').last().locator('button').click();
  await pg.waitForFunction(() => /Undone/.test(document.querySelector('#asst-log').innerText), null, { timeout: 8000 });
  must(/Undone/.test(await pg.locator('#asst-log').innerText()), label + ': one tap puts the trashed conversation back');
  await pg.click('#asst-x');
  await pg.click('#settings'); await pg.waitForSelector('.dialog.settingsdlg'); await pg.click('.settingsdlg [data-settab="mcp"]'); await pg.waitForSelector('#connact'); await idle(pg);
  must(/Moved 1 conversations to Trash/.test(await pg.locator('#connact').innerText()), label + ': the activity on the Connections page shows the trash with the assistant name');
  await pg.screenshot({ path: path.join(shots, label + '-10-activity.png') });
  // delete forever asks first; Keep them leaves the conversation where it is
  await pg.keyboard.press('Escape');
  if (!(await pg.locator('#asst').isVisible())) await pg.click('#asstbtn');
  await pg.fill('#asst-in', 'Delete the first conversation forever'); await pg.click('#asst-go');
  await pg.waitForSelector('.asst-ask [data-no]', { timeout: 30000 });
  must(/forever/.test(await pg.locator('.asst-ask').innerText()), label + ': deleting forever asks first');
  await pg.screenshot({ path: path.join(shots, label + '-11-delete-forever-card.png') });
  await pg.click('.asst-ask [data-no]');
  await pg.waitForFunction(() => /chose not to delete/.test(document.querySelector('#asst-log').innerText), null, { timeout: 20000 });
  must(await pg.evaluate(async t0 => (await api('thread?id=' + encodeURIComponent(t0))).length > 0, tid), label + ': Keep them left the conversation in place');
  // the panel's action lines follow the language of the window
  if (label === 'desktop') {
    await pg.evaluate(() => api('settings', { language: 'de' })); await pg.reload(); await pg.waitForSelector('#asstbtn'); await idle(pg);
    tid = await pg.evaluate(() => S.threads[0].id);
    await pg.click('#asstbtn'); await pg.fill('#asst-in', 'Trash the first conversation'); await pg.click('#asst-go');
    await pg.waitForFunction(() => /Papierkorb/.test(document.querySelector('#asst-log').innerText), null, { timeout: 30000 });
    must(/Unterhaltungen in den Papierkorb verschoben/.test(await pg.locator('#asst-log').innerText()), label + ': the action line is in German when the window is');
    await pg.screenshot({ path: path.join(shots, label + '-12-action-in-german.png') });
    await pg.evaluate(() => api('settings', { language: 'en' })); await pg.reload(); await pg.waitForSelector('#asstbtn'); await idle(pg);
  }
  await pg.close();
}
await b.close(); p.kill(); model.close();
console.log(errors.length ? 'CONNECTIONS FAILED' : 'connections ok');
process.exit(errors.length ? 1 : 0);
