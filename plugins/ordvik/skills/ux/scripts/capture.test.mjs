// Smoke tests for capture.mjs that need no browser: a cli product end to end,
// and the stories-file checks that must fail before anything starts.
//
//   node --test plugins/ordvik/skills/ux/scripts/capture.test.mjs

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const capture = path.join(path.dirname(fileURLToPath(import.meta.url)), 'capture.mjs');

function fixture(stories, drive) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'ux-test-'));
  fs.writeFileSync(path.join(dir, 'stories.yml'), stories);
  if (drive) fs.writeFileSync(path.join(dir, 'drive.mjs'), drive);
  return dir;
}

function run(dir, ...args) {
  const out = path.join(dir, 'out');
  const r = spawnSync(process.execPath, [capture, path.join(dir, 'stories.yml'), '--out', out, ...args], { encoding: 'utf8', cwd: dir });
  return { ...r, out };
}

const cliStories = `product: echo tool
kind: cli
start:
  cwd: .
stories:
  - id: greet
    title: Say hello
    as: an operator
    want: a greeting
    surfaces: [terminal]
    criteria:
      - The greeting is on one line
  - id: missing
    as: an operator
    want: a story with no drive function
    criteria: [Never runs]
`;

const cliDrive = `
export let resets = 0;
export async function reset({ term, surface }) { if (!term || surface !== 'terminal') throw new Error('bad reset args'); }
export const stories = {
  async greet({ term, shot, expect }) {
    const r = await term.run('echo hello from the tool');
    expect(r.code === 0, 'echo failed');
    await shot('greeting', 'after echo');
  },
};
`;

test('a cli story runs, and the evidence files are written', () => {
  const dir = fixture(cliStories, cliDrive);
  const r = run(dir, '--story', 'greet');
  assert.equal(r.status, 0, r.stderr);
  const m = JSON.parse(fs.readFileSync(path.join(r.out, 'manifest.json'), 'utf8'));
  assert.equal(m.kind, 'cli');
  assert.equal(m.runs.length, 1);
  const [run0] = m.runs;
  assert.equal(run0.story, 'greet');
  assert.equal(run0.surface, 'terminal');
  assert.equal(run0.error, undefined);
  assert.equal(run0.shots.length, 1);
  const text = fs.readFileSync(path.join(r.out, run0.shots[0].file), 'utf8');
  assert.match(text, /^\$ echo hello from the tool\nhello from the tool\n\[exit 0\]/);
  const report = fs.readFileSync(path.join(r.out, 'report.md'), 'utf8');
  assert.match(report, /## greet: Say hello/);
  assert.match(report, /\| The greeting is on one line \|/);
  assert.ok(fs.existsSync(path.join(r.out, 'contact.html')));
});

test('a missing drive function fails the run and stops there without --keep-going', () => {
  const stories = cliStories.replace(/  - id: greet[\s\S]*?(?=  - id: missing)/, '') + `  - id: greet
    as: an operator
    want: a greeting
    criteria: [Shown]
`;
  const dir = fixture(stories, cliDrive);
  const r = run(dir);
  assert.equal(r.status, 1);
  const m = JSON.parse(fs.readFileSync(path.join(r.out, 'manifest.json'), 'utf8'));
  assert.deepEqual(m.runs.map((x) => [x.story, x.error]), [['missing', 'no drive function']]);
  const k = run(dir, '--keep-going');
  assert.equal(k.status, 1);
  const mk = JSON.parse(fs.readFileSync(path.join(k.out, 'manifest.json'), 'utf8'));
  assert.deepEqual(mk.runs.map((x) => x.story), ['missing', 'greet']);
});

test('a terminal surface on a web story is refused before anything starts', () => {
  const dir = fixture(`product: site
kind: web
start: { command: "exit 1", url: "http://127.0.0.1:1" }
stories:
  - id: a
    as: a visitor
    want: a page
    surfaces: [desktop, terminal]
    criteria: [Shown]
`);
  const r = run(dir);
  assert.equal(r.status, 2);
  assert.match(r.stderr, /story a: surface terminal is not one for kind web/);
});

test('a browser surface on a cli story, and a bad --surface, are refused', () => {
  const dir = fixture(cliStories.replace('surfaces: [terminal]', 'surfaces: [phone]'), cliDrive);
  const r = run(dir);
  assert.equal(r.status, 2);
  assert.match(r.stderr, /story greet: surface phone is not one for kind cli \(use terminal\)/);
  const dir2 = fixture(cliStories, cliDrive);
  const r2 = run(dir2, '--surface', 'desktop');
  assert.equal(r2.status, 2);
  assert.match(r2.stderr, /--surface desktop is not one for kind cli/);
});

test('a web product with a start command and no url is refused before the command runs', () => {
  const marker = path.join(os.tmpdir(), `ux-test-started-${process.pid}`);
  const dir = fixture(`product: site
kind: web
start: { command: "touch ${marker}" }
stories:
  - id: a
    as: a visitor
    want: a page
    criteria: [Shown]
`, 'export const stories = { async a() {} };');
  const r = run(dir);
  assert.equal(r.status, 1);
  assert.match(r.stderr, /start\.url is needed/);
  assert.equal(fs.existsSync(marker), false);
});
