#!/usr/bin/env node
// capture.mjs: drive a product through its user stories and keep the evidence.
//
//   node capture.mjs <stories.yml> [--out <dir>] [--base-url <url>]
//                    [--story <id>]... [--surface <name>]... [--keep-going]
//
// Reads a stories file (references/stories-format.md), starts the product
// unless --base-url is given, and runs each story's drive function once per
// surface it names. Every shot() is a screenshot (web) or a text capture
// (cli, tui). Writes to the out dir:
//
// The drive module exports `stories` (id -> async function) and may export
// `reset`, called before every story x surface run so each starts clean.
//
//   manifest.json   every story x surface run: shots, checks, errors, timing
//   contact.html    the shots side by side, story by story, for a person
//   report.md       the criteria per story with an empty verdict, for the judge
//
// Exit 0 when every run finished, 1 when a drive function threw or the
// product did not start, 2 on bad arguments or a bad stories file. Checks
// and criteria never fail the run: judging is a separate step.

import { spawn, spawnSync, execFileSync } from 'node:child_process';
import { createRequire } from 'node:module';
import fs from 'node:fs';
import path from 'node:path';
import os from 'node:os';
import { pathToFileURL } from 'node:url';

// Playwright comes from the product, not the plugin: try the product's git
// top level, then the current directory, then this script's own lookup
// (which reaches a global NODE_PATH, as in cloud sessions).
function loadPlaywright(roots) {
  const tried = [];
  for (const base of [...roots, null]) {
    const req = createRequire(base ? path.join(base, 'noop.js') : import.meta.url);
    try { return req('playwright'); } catch (e) { tried.push(base || 'NODE_PATH'); if (e.code !== 'MODULE_NOT_FOUND') throw e; }
  }
  throw new Error(`playwright not found from ${tried.join(', ')}: npm install playwright in the product (or set NODE_PATH)`);
}

function gitTop(dir) {
  try { return execFileSync('git', ['rev-parse', '--show-toplevel'], { cwd: dir, encoding: 'utf8', stdio: ['ignore', 'pipe', 'ignore'] }).trim(); } catch { return null; }
}

// Surfaces a story can name. Touch surfaces get the 44 px target check.
// Chromium emulates the device's viewport, scale, touch and user agent; it is
// not Safari, so engine-specific behaviour still needs a real device.
const SURFACES = {
  phone: { device: 'iPhone 15', touch: true },
  'phone-landscape': { device: 'iPhone 15 landscape', touch: true },
  'ipad-portrait': { device: 'iPad Pro 11', touch: true },
  'ipad-landscape': { device: 'iPad Pro 11 landscape', touch: true },
  desktop: { viewport: { width: 1440, height: 900 }, deviceScaleFactor: 2, touch: false },
  'desktop-small': { viewport: { width: 1024, height: 700 }, deviceScaleFactor: 2, touch: false },
};

// The surfaces a kind of product can be captured on; null for kinds capture
// doesn't drive (gui, game), whose evidence is taken by other means.
function surfacesFor(kind) {
  if (!kind || kind === 'web' || kind === 'pwa') return Object.keys(SURFACES);
  if (kind === 'cli' || kind === 'tui') return ['terminal'];
  return null;
}

function usage(msg) {
  if (msg) console.error(`capture: ${msg}`);
  console.error('usage: capture.mjs <stories.yml> [--out <dir>] [--base-url <url>] [--story <id>]... [--surface <name>]... [--keep-going]');
  process.exit(2);
}

function parseArgs(argv) {
  const a = { stories: [], surfaces: [], keepGoing: false };
  for (let i = 0; i < argv.length; i++) {
    const v = argv[i];
    const next = () => (i + 1 < argv.length ? argv[++i] : usage(`${v} needs a value`));
    if (v === '--out') a.out = next();
    else if (v === '--base-url') a.baseUrl = next();
    else if (v === '--story') a.stories.push(next());
    else if (v === '--surface') a.surfaces.push(next());
    else if (v === '--keep-going') a.keepGoing = true;
    else if (v === '-h' || v === '--help') usage();
    else if (v.startsWith('-')) usage(`unknown flag ${v}`);
    else if (!a.file) a.file = v;
    else usage(`unexpected ${v}`);
  }
  if (!a.file) usage('no stories file');
  return a;
}

// YAML through python3 and PyYAML, which ordvik's own tooling already needs,
// so this script has no npm dependency beyond Playwright.
function readStories(file) {
  const r = spawnSync('python3', ['-c', 'import sys, json, yaml; json.dump(yaml.safe_load(open(sys.argv[1])), sys.stdout, default=str)', file], { encoding: 'utf8' });
  if (r.status !== 0) throw new Error(`reading ${file}: ${r.stderr.trim() || 'python3 with PyYAML is needed'}`);
  const doc = JSON.parse(r.stdout);
  if (!doc || !Array.isArray(doc.stories)) throw new Error(`${file}: no stories list`);
  const seen = new Set();
  for (const s of doc.stories) {
    if (!s.id) throw new Error(`${file}: a story has no id`);
    if (seen.has(s.id)) throw new Error(`${file}: story ${s.id} twice`);
    seen.add(s.id);
    const allowed = surfacesFor(doc.kind);
    if (allowed) for (const sf of s.surfaces || doc.surfaces || []) if (!allowed.includes(sf)) throw new Error(`${file}: story ${s.id}: surface ${sf} is not one for kind ${doc.kind || 'web'} (use ${allowed.join(', ')})`);
  }
  return doc;
}

const slug = (s) => String(s).toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/^-|-$/g, '');
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

// Start the product from the stories file's start block, in the directory the
// stories file names as root (default: the git top level above it). {tmp} in
// the command is a fresh temporary directory.
async function startProduct(doc, file, log) {
  const st = doc.start;
  if (!st || !st.command) throw new Error('no --base-url and no start.command in the stories file');
  const base = path.dirname(path.resolve(file));
  if (!st.url) throw new Error('start.url is needed with start.command');
  const root = st.cwd ? path.resolve(base, st.cwd) : gitTop(base) || base;
  const tmp = fs.mkdtempSync(path.join(os.tmpdir(), 'ux-'));
  const cmd = st.command.replaceAll('{tmp}', tmp);
  log.write(`$ ${cmd}\n`);
  const child = spawn('sh', ['-c', cmd], { cwd: root, stdio: ['ignore', 'pipe', 'pipe'], detached: true, env: { ...process.env, ...(st.env || {}) } });
  child.stdout.pipe(log, { end: false });
  child.stderr.pipe(log, { end: false });
  let exited = null;
  child.on('exit', (code) => { exited = code; });
  const url = st.url;
  const ready = new URL(st.ready || '/', url).toString();
  const deadline = Date.now() + (st.timeout_s || 180) * 1000;
  while (Date.now() < deadline) {
    if (exited !== null) throw new Error(`start command exited ${exited} before ${ready} answered; see server.log`);
    try { const r = await fetch(ready); if (r.ok) return { url, stop: () => { try { process.kill(-child.pid, 'SIGTERM'); } catch {} } }; } catch {}
    await sleep(500);
  }
  try { process.kill(-child.pid, 'SIGTERM'); } catch {}
  throw new Error(`${ready} did not answer within ${st.timeout_s || 180} s; see server.log`);
}

// Checks run on every web shot. They flag what a screenshot hides or a
// reviewer misses; they never decide a criterion.
async function webChecks(page, touch) {
  return page.evaluate((touch) => {
    const out = [];
    const de = document.documentElement;
    if (de.scrollWidth > window.innerWidth + 1) out.push({ check: 'horizontal-overflow', detail: `page is ${de.scrollWidth} px wide in a ${window.innerWidth} px viewport` });
    const visible = (el) => {
      const r = el.getBoundingClientRect();
      if (r.width === 0 || r.height === 0) return null;
      if (r.bottom < 0 || r.right < 0 || r.top > window.innerHeight || r.left > window.innerWidth) return null;
      const cs = getComputedStyle(el);
      if (cs.visibility === 'hidden' || cs.display === 'none' || Number(cs.opacity) === 0) return null;
      return r;
    };
    const name = (el) => (el.getAttribute('aria-label') || el.title || el.textContent || el.id || el.tagName).trim().replace(/\s+/g, ' ').slice(0, 40);
    if (touch) {
      const small = [];
      for (const el of document.querySelectorAll('button, a[href], input:not([type=hidden]), select, [role=button], [onclick]')) {
        const r = visible(el);
        if (r && (r.width < 44 || r.height < 44)) small.push(`${name(el)} (${Math.round(r.width)}x${Math.round(r.height)})`);
      }
      if (small.length) out.push({ check: 'small-touch-targets', detail: `${small.length} under 44x44 px: ${small.slice(0, 12).join(', ')}${small.length > 12 ? ', ...' : ''}` });
    }
    const clipped = [];
    for (const el of document.querySelectorAll('button, label, h1, h2, h3, th, td, li, a')) {
      const r = visible(el);
      if (!r) continue;
      const cs = getComputedStyle(el);
      if ((cs.overflow === 'hidden' || cs.textOverflow === 'ellipsis') && el.scrollWidth > el.clientWidth + 1 && el.children.length === 0) clipped.push(name(el));
    }
    if (clipped.length) out.push({ check: 'clipped-text', detail: `${clipped.length} elements cut off: ${clipped.slice(0, 8).join(', ')}` });
    const unlabeled = [];
    for (const el of document.querySelectorAll('button, input:not([type=hidden]), select')) {
      if (!visible(el)) continue;
      const labelled = el.getAttribute('aria-label') || el.title || el.textContent.trim() || el.placeholder || (el.id && document.querySelector(`label[for="${el.id}"]`)) || el.closest('label');
      if (!labelled) unlabeled.push(el.id || el.tagName.toLowerCase());
    }
    if (unlabeled.length) out.push({ check: 'unlabeled-controls', detail: unlabeled.slice(0, 8).join(', ') });
    return out;
  }, touch);
}

// A terminal helper for cli and tui stories: run() keeps a command's
// transcript; tmux() drives a full-screen program and captures its pane.
function terminal(cwd, env, record) {
  const t = {
    async run(cmd, opts = {}) {
      const r = spawnSync('sh', ['-c', cmd], { cwd, env: { ...process.env, COLUMNS: String(opts.cols || 100), ...env, ...(opts.env || {}) }, encoding: 'utf8', input: opts.input, timeout: (opts.timeout_s || 60) * 1000 });
      const text = `$ ${cmd}\n${r.stdout || ''}${r.stderr ? `${r.stderr}` : ''}[exit ${r.status}]\n`;
      t.last = text;
      return { code: r.status, stdout: r.stdout, stderr: r.stderr, text };
    },
    tmux: {
      session: `ux-${process.pid}`,
      start(cmd, { cols = 120, rows = 36 } = {}) {
        execFileSync('tmux', ['new-session', '-d', '-s', t.tmux.session, '-x', String(cols), '-y', String(rows), '-c', cwd, cmd]);
      },
      keys(...keys) { execFileSync('tmux', ['send-keys', '-t', t.tmux.session, ...keys]); },
      capture() { const s = execFileSync('tmux', ['capture-pane', '-p', '-t', t.tmux.session], { encoding: 'utf8' }); t.last = s; return s; },
      stop() { try { execFileSync('tmux', ['kill-session', '-t', t.tmux.session], { stdio: 'ignore' }); } catch {} },
    },
    last: '',
  };
  return t;
}

function esc(s) { return String(s ?? '').replace(/[&<>"]/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' }[c])); }

function writeContact(out, doc, runs) {
  const by = new Map();
  for (const r of runs) { if (!by.has(r.story)) by.set(r.story, []); by.get(r.story).push(r); }
  let h = `<!DOCTYPE html><meta charset="utf-8"><title>${esc(doc.product)} · UX evidence</title>
<style>body{font:14px system-ui;margin:24px;background:#f6f6f4;color:#1d1d1b}h2{margin-top:40px}figure{display:inline-block;vertical-align:top;margin:0 16px 20px 0;max-width:420px}
img{max-width:420px;max-height:520px;border:1px solid #ccc;background:#fff}pre{max-width:820px;max-height:520px;overflow:auto;background:#111;color:#ddd;padding:8px;font-size:12px}figcaption{font-size:12px;color:#555}
.warn{color:#9a3b00}.err{color:#b00020}ul.c{margin:4px 0 12px 18px;padding:0}</style>
<h1>${esc(doc.product)}: UX evidence</h1><p>${esc(new Date().toISOString())}</p>`;
  for (const s of doc.stories) {
    const rs = by.get(s.id);
    if (!rs) continue;
    h += `<h2 id="${esc(s.id)}">${esc(s.id)}: ${esc(s.title || '')}</h2><p>As ${esc(s.as)}, I want ${esc(s.want)}${s.so ? `, so ${esc(s.so)}` : ''}.</p><ul class="c">${(s.criteria || []).map((c) => `<li>${esc(c)}</li>`).join('')}</ul>`;
    for (const r of rs) {
      h += `<h3>${esc(r.surface)}${r.error ? ` <span class="err">failed: ${esc(r.error)}</span>` : ''}</h3>`;
      for (const sh of r.shots) {
        const media = sh.file.endsWith('.png') ? `<img src="${esc(sh.file)}" loading="lazy">` : `<pre>${esc(fs.readFileSync(path.join(out, sh.file), 'utf8'))}</pre>`;
        h += `<figure>${media}<figcaption><b>${esc(sh.name)}</b>${sh.note ? `: ${esc(sh.note)}` : ''}${sh.checks.map((c) => `<br><span class="warn">${esc(c.check)}: ${esc(c.detail)}</span>`).join('')}</figcaption></figure>`;
      }
      if (r.console.length) h += `<p class="err">Console: ${r.console.map(esc).join('<br>')}</p>`;
    }
  }
  fs.writeFileSync(path.join(out, 'contact.html'), h);
}

function writeReport(out, doc, runs) {
  let md = `# ${doc.product}: UX validation\n\n`;
  md += `Captured ${new Date().toISOString().slice(0, 16).replace('T', ' ')} UTC${doc.kind ? `, ${doc.kind}` : ''}. Shots and checks: \`contact.html\` and \`manifest.json\` beside this file.\n\n`;
  md += `Verdicts: **met**, **partly**, **not met**, **not shown** (the shots can't tell; fix the drive script). Cite the shot that decides it.\n\n`;
  for (const s of doc.stories) {
    const rs = runs.filter((r) => r.story === s.id);
    if (!rs.length) continue;
    md += `## ${s.id}${s.title ? `: ${s.title}` : ''}\n\nAs ${s.as}, I want ${s.want}${s.so ? `, so ${s.so}` : ''}.\n\n`;
    md += `| Criterion | ${rs.map((r) => r.surface).join(' | ')} | Evidence |\n|---|${rs.map(() => '---').join('|')}|---|\n`;
    for (const c of s.criteria || []) md += `| ${String(c).replace(/\|/g, '\\|')} | ${rs.map(() => ' ').join(' | ')} | |\n`;
    // One line per surface and check, naming the shots it was raised on, so
    // a bar that is wrong on every screen reads once, not once per shot.
    const flags = rs.flatMap((r) => {
      const byCheck = new Map();
      for (const sh of r.shots) for (const c of sh.checks) {
        if (!byCheck.has(c.check)) byCheck.set(c.check, { detail: c.detail, shots: [] });
        byCheck.get(c.check).shots.push(sh.name);
      }
      return [
        ...(r.error ? [`${r.surface}: drive failed: ${r.error}`] : []),
        ...[...new Set(r.console)].map((c) => `${r.surface}: console: ${c}`),
        ...[...byCheck].map(([check, v]) => `${r.surface}: ${check} (${v.shots.length === r.shots.length ? 'every shot' : v.shots.map((n) => `\`${n}\``).join(', ')}): ${v.detail}`),
      ];
    });
    md += `\n${flags.length ? `Automatic checks:\n\n${[...new Set(flags)].map((f) => `- ${f}`).join('\n')}\n` : 'Automatic checks: none raised.\n'}\nQuality notes:\n\n`;
  }
  md += `## Verdict\n\n`;
  fs.writeFileSync(path.join(out, 'report.md'), md);
}

async function main() {
  const args = parseArgs(process.argv.slice(2));
  let doc;
  try { doc = readStories(args.file); } catch (e) { usage(e.message); }
  doc.product ||= path.basename(path.dirname(path.resolve(args.file)));
  const allowed = surfacesFor(doc.kind);
  if (allowed) for (const sf of args.surfaces) if (!allowed.includes(sf)) usage(`--surface ${sf} is not one for kind ${doc.kind || 'web'} (use ${allowed.join(', ')})`);
  const kind = doc.kind || 'web';
  const out = path.resolve(args.out || path.join('ux-evidence', slug(doc.product)));
  fs.mkdirSync(out, { recursive: true });
  const driveFile = path.resolve(path.dirname(path.resolve(args.file)), doc.drive || 'drive.mjs');
  const drive = await import(pathToFileURL(driveFile).href);
  const fns = drive.stories || drive.default || {};

  let stories = doc.stories;
  if (args.stories.length) {
    for (const id of args.stories) if (!stories.some((s) => s.id === id)) usage(`no story ${id}`);
    stories = stories.filter((s) => args.stories.includes(s.id));
  }

  const log = fs.createWriteStream(path.join(out, 'server.log'));
  let server = null;
  let baseUrl = args.baseUrl;
  const runs = [];
  let failed = false;
  let browser = null;
  try {
    if (kind === 'web' || kind === 'pwa') {
      if (!baseUrl) { server = await startProduct(doc, args.file, log); baseUrl = server.url; }
      const storiesDir = path.dirname(path.resolve(args.file));
      const { chromium, devices, request: pwRequest } = loadPlaywright([...new Set([gitTop(storiesDir), storiesDir, process.cwd()].filter(Boolean))]);
      browser = await chromium.launch();
      for (const s of stories) {
        if (!fns[s.id]) {
          console.error(`capture: drive file has no function for ${s.id}`);
          runs.push({ story: s.id, surface: '-', shots: [], console: [], error: 'no drive function' });
          failed = true;
          if (args.keepGoing) continue; else break;
        }
        const surfaces = (s.surfaces || doc.surfaces || ['desktop']).filter((x) => !args.surfaces.length || args.surfaces.includes(x));
        for (const sf of surfaces) {
          const spec = SURFACES[sf];
          const ctxOpts = spec.device ? { ...devices[spec.device] } : { viewport: spec.viewport, deviceScaleFactor: spec.deviceScaleFactor, hasTouch: spec.touch };
          if (doc.color_scheme) ctxOpts.colorScheme = doc.color_scheme;
          const ctx = await browser.newContext({ ...ctxOpts, baseURL: baseUrl });
          const page = await ctx.newPage();
          const run = { story: s.id, surface: sf, shots: [], console: [], started: new Date().toISOString() };
          page.on('console', (m) => { if (m.type() === 'error') run.console.push(m.text().slice(0, 300)); });
          page.on('pageerror', (e) => run.console.push(`uncaught: ${String(e.message).slice(0, 300)}`));
          page.on('requestfailed', (r) => { if (!/favicon/.test(r.url())) run.console.push(`request failed: ${r.url()} ${r.failure()?.errorText || ''}`); });
          let n = 0;
          const shot = async (name, note, opts = {}) => {
            const file = `${slug(s.id)}/${sf}/${String(++n).padStart(2, '0')}-${slug(name)}.png`;
            fs.mkdirSync(path.join(out, path.dirname(file)), { recursive: true });
            await page.waitForTimeout(opts.settle_ms ?? 250);
            await page.screenshot({ path: path.join(out, file), fullPage: !!opts.fullPage });
            const checks = await webChecks(page, spec.touch).catch((e) => [{ check: 'checks-failed', detail: e.message }]);
            run.shots.push({ name, note: note || '', file, checks });
          };
          // A one-finger swipe from the middle of the viewport: Playwright
          // has tap() but no swipe, so it goes through CDP touch events.
          const swipe = async (dx, dy) => {
            const vp = page.viewportSize();
            const x = vp.width / 2, y = vp.height / 2;
            const cdp = await ctx.newCDPSession(page);
            const pt = (px, py) => [{ x: px, y: py, id: 1 }];
            await cdp.send('Input.dispatchTouchEvent', { type: 'touchStart', touchPoints: pt(x, y) });
            for (let i = 1; i <= 6; i++) {
              await cdp.send('Input.dispatchTouchEvent', { type: 'touchMove', touchPoints: pt(x + (dx * i) / 6, y + (dy * i) / 6) });
              await page.waitForTimeout(16);
            }
            await cdp.send('Input.dispatchTouchEvent', { type: 'touchEnd', touchPoints: [] });
            await cdp.detach();
          };
          const t0 = Date.now();
          try {
            if (drive.reset) {
              const request = await pwRequest.newContext({ baseURL: baseUrl });
              try { await drive.reset({ request, baseUrl, story: s, surface: sf }); } catch (e) { throw new Error(`reset: ${e.message || e}`); } finally { await request.dispose(); }
            }
            await fns[s.id]({ page, context: ctx, shot, swipe, surface: sf, touch: spec.touch, baseUrl, story: s, expect: (c, msg) => { if (!c) throw new Error(msg || 'expectation failed'); } });
          } catch (e) {
            run.error = String(e.message || e).split('\n')[0].slice(0, 300);
            failed = true;
            try { await shot('at-failure', run.error); } catch {}
          }
          run.ms = Date.now() - t0;
          runs.push(run);
          console.error(`${s.id} @ ${sf}: ${run.shots.length} shots${run.error ? `, FAILED: ${run.error}` : ''}${run.console.length ? `, ${run.console.length} console errors` : ''}`);
          await ctx.close();
          if (failed && !args.keepGoing && run.error) break;
        }
        if (failed && !args.keepGoing) break;
      }
    } else if (kind === 'cli' || kind === 'tui') {
      const root = path.dirname(path.resolve(args.file));
      for (const s of stories) {
        if (!fns[s.id]) {
          console.error(`capture: drive file has no function for ${s.id}`);
          runs.push({ story: s.id, surface: 'terminal', shots: [], console: [], error: 'no drive function' });
          failed = true;
          if (args.keepGoing) continue; else break;
        }
        const cwd = doc.start?.cwd ? path.resolve(root, doc.start.cwd) : gitTop(root) || root;
        const term = terminal(cwd, doc.start?.env || {});
        const run = { story: s.id, surface: 'terminal', shots: [], console: [] };
        let n = 0;
        const shot = async (name, note) => {
          const file = `${slug(s.id)}/terminal/${String(++n).padStart(2, '0')}-${slug(name)}.txt`;
          fs.mkdirSync(path.join(out, path.dirname(file)), { recursive: true });
          fs.writeFileSync(path.join(out, file), term.last);
          const wide = term.last.split('\n').filter((l) => l.length > 100).length;
          run.shots.push({ name, note: note || '', file, checks: wide ? [{ check: 'wide-lines', detail: `${wide} lines over 100 columns` }] : [] });
        };
        try {
          if (drive.reset) await drive.reset({ term, story: s, surface: 'terminal' });
          await fns[s.id]({ term, shot, surface: 'terminal', story: s, expect: (c, msg) => { if (!c) throw new Error(msg || 'expectation failed'); } });
        } catch (e) { run.error = String(e.message || e).split('\n')[0]; failed = true; }
        finally { term.tmux.stop(); }
        runs.push(run);
        console.error(`${s.id} @ terminal: ${run.shots.length} captures${run.error ? `, FAILED: ${run.error}` : ''}`);
        if (failed && !args.keepGoing) break;
      }
    } else {
      throw new Error(`kind ${kind}: capture drives web, pwa, cli and tui; capture ${kind} by hand (see the skill)`);
    }
  } catch (e) {
    console.error(`capture: ${e.message}`);
    failed = true;
  } finally {
    if (browser) await browser.close();
    if (server) server.stop();
  }
  fs.writeFileSync(path.join(out, 'manifest.json'), JSON.stringify({ product: doc.product, kind, captured: new Date().toISOString(), base_url: baseUrl || null, runs }, null, 2));
  writeContact(out, doc, runs);
  writeReport(out, doc, runs);
  console.error(`evidence in ${out} (contact.html, report.md)`);
  log.end();
  process.exit(failed ? 1 : 0);
}

main();
