// Tests of go-test-deadline.sh, with `echo` as the test binary: node --test .github/scripts/
import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import path from 'node:path';
import test from 'node:test';
import { fileURLToPath } from 'node:url';

const script = path.join(path.dirname(fileURLToPath(import.meta.url)), 'go-test-deadline.sh');

/** The arguments the binary gets when the job leaves `left` seconds and go test passes `timeout`. */
function timeoutOf(left, timeout) {
  const env = { ...process.env, GO_TEST_DEADLINE: String(Math.floor(Date.now() / 1000) + left) };
  const result = spawnSync('bash', [script, 'echo', `-test.timeout=${timeout}`], { env, encoding: 'utf8' });
  assert.equal(result.status, 0, result.stderr);
  return Number(/^-test\.timeout=(\d+)s$/m.exec(result.stdout)?.[1] ?? NaN);
}

test('the limit is what the job leaves when that is less than -timeout', () => {
  const got = timeoutOf(600, '25m0s');
  assert.ok(got > 590 && got <= 600, `got ${got}`);
  assert.equal(timeoutOf(-30, '25m0s'), 1);
});

test('the limit is never longer than -timeout', () => {
  const env = { ...process.env, GO_TEST_DEADLINE: String(Math.floor(Date.now() / 1000) + 7200) };
  const result = spawnSync('bash', [script, 'echo', '-test.timeout=1h40m0s'], { env, encoding: 'utf8' });
  assert.equal(result.stdout, '-test.timeout=1h40m0s\n');
});
