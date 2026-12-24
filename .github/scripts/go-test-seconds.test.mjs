// Tests of go-test-seconds.mjs and of the parts go-db-shard.sh makes of its file: node --test .github/scripts/
import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';
import { fileURLToPath } from 'node:url';

import { Times } from './go-test-seconds.mjs';

const module = 'github.com/PuraFome/meuRPG/backend/';
const at = (s) => new Date(Date.UTC(2026, 0, 1, 0, 0, s)).toISOString();

/** The rows of a run given as [action, test, second, elapsed] lines. */
function rowsOf(pkg, events) {
  const times = new Times();
  for (const [Action, Test, s, Elapsed] of events) times.add({ Action, Test, Elapsed, Time: at(s), Package: module + pkg });
  return times.rows();
}

test('a test that runs alone takes the clock, its parallel subtests included', () => {
  assert.deepEqual(
    rowsOf('internal/leaktest', [
      ['run', 'TestA', 0],
      ['run', 'TestA/x', 1],
      ['pause', 'TestA/x', 1],
      ['pass', 'TestA/x', 30, 25],
      ['pass', 'TestA', 30, 1],
    ]),
    ['leak TestA 30'],
  );
});

test('a test that shares the machine takes its own time and that of its parallel subtests', () => {
  assert.deepEqual(
    rowsOf('internal/play', [
      ['run', 'TestB', 0],
      ['pause', 'TestB', 0],
      ['run', 'TestB/x', 50],
      ['pause', 'TestB/x', 50],
      ['pass', 'TestB/y', 60, 7],
      ['pass', 'TestB/x', 90, 9],
      ['pass', 'TestB', 90, 8],
    ]),
    ['play TestB 17'],
  );
});

test('the runs are averaged, the slowest comes first, and quick tests and other packages are left out', () => {
  const one = (name, start, end) => [
    ['run', name, start],
    ['pass', name, end, end - start],
  ];
  assert.deepEqual(rowsOf('internal/leaktest', [...one('TestC', 0, 10), ...one('TestC', 20, 40), ...one('TestD', 0, 40), ...one('TestE', 0, 9)]), [
    'leak TestD 40',
    'leak TestC 15',
  ]);
  assert.deepEqual(rowsOf('internal/maps', one('TestF', 0, 100)), []);
});

/** The part of each leak test, as go-db-shard.sh gives it for a package with these tests and this file. */
function partsOf(tests, rows) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'go-test-seconds-'));
  const scripts = path.join(dir, '.github', 'scripts');
  const leak = path.join(dir, 'backend', 'internal', 'leaktest');
  for (const d of [scripts, leak, path.join(dir, '.github', 'workflows')]) fs.mkdirSync(d, { recursive: true });
  const script = path.join(scripts, 'go-db-shard.sh');
  fs.copyFileSync(path.join(path.dirname(fileURLToPath(import.meta.url)), 'go-db-shard.sh'), script);
  fs.writeFileSync(path.join(dir, '.github', 'go-test-seconds'), rows.map((r) => `${r}\n`).join(''));
  fs.writeFileSync(path.join(leak, 'a_test.go'), tests.map((t) => `func ${t}(t *testing.T) {}\n`).join(''));
  const parts = new Map();
  for (let n = 1; n <= 10; n++) {
    const { stdout } = spawnSync('bash', [script, '--run', `leak-${n}`], { cwd: path.join(dir, 'backend'), encoding: 'utf8' });
    for (const name of stdout.match(/Test\w+/g) ?? []) parts.set(name, [...(parts.get(name) ?? []), n]);
  }
  return parts;
}

test('every test is in one part, and the slow ones even the parts out', () => {
  const quick = Array.from({ length: 60 }, (_, i) => `TestQuick${i}`);
  const slow = Array.from({ length: 40 }, (_, i) => `TestSlow${i}`);
  const parts = partsOf([...quick, ...slow], [...slow.map((t, i) => `leak ${t} ${60 - i}`), 'leak TestGone 500', 'play TestQuick0 900']);
  assert.equal(parts.size, 100);
  assert.ok([...parts.values()].every((p) => p.length === 1));
  const load = Array.from({ length: 10 }, (_, n) => {
    const here = [...parts].filter(([, [p]]) => p === n + 1).map(([t]) => t);
    return here.reduce((sum, t) => sum + (slow.includes(t) ? 60 - slow.indexOf(t) : 5), 0);
  });
  // The rows add up to 1620 and the others to 300: 192 a part.
  assert.ok(Math.max(...load) - Math.min(...load) <= 30, `the parts hold ${load.join(', ')}`);
});
