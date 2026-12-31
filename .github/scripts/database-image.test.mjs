// Where CI gets the test database's image from (database-image.sh and the two scripts that start a database), with a
// stand-in for docker: node --test .github/scripts/
import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';
import { fileURLToPath } from 'node:url';

const scripts = path.dirname(fileURLToPath(import.meta.url));
const workflow = fs.readFileSync(path.join(scripts, '..', 'workflows', 'backend.yml'), 'utf8');
const hub = { postgres: 'library/postgres', cockroach: 'cockroachdb/cockroach' };

// The places in their order: the pin, Google's mirror of Docker Hub, Docker Hub.
const places = (engine) => {
  const pin = new RegExp(`^ {2}${engine.toUpperCase()}_IMAGE: (\\S+)$`, 'm').exec(workflow)[1];
  const digest = pin.slice(pin.indexOf('@'));
  return [pin, `mirror.gcr.io/${hub[engine]}${digest}`, `docker.io/${hub[engine]}${digest}`];
};

// A docker that records its calls, refuses the pulls that match REFUSE and never answers those that match HANG.
const docker = `#!/usr/bin/env bash
echo "$*" >>"$CALLS"
if [ "$1" = pull ]; then
  [[ -n "$HANG" && "$*" =~ $HANG ]] && exec sleep 60
  [[ -n "$REFUSE" && "$*" =~ $REFUSE ]] && { echo "toomanyrequests: Data limit exceeded" >&2; exit 1; }
  echo "\${@: -1}"
fi
exit 0
`;

function run(t, script, args, { refuse = '', hang = '', ...env } = {}) {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'database-image-'));
  t.after(() => fs.rmSync(root, { recursive: true }));
  fs.writeFileSync(path.join(root, 'docker'), docker, { mode: 0o755 });
  const calls = path.join(root, 'calls');
  const { status, stdout, stderr } = spawnSync('bash', [path.join(scripts, script), ...args(root)], {
    env: { ...process.env, PATH: `${root}:${process.env.PATH}`, CALLS: calls, REFUSE: refuse, HANG: hang, PULL_LIMIT: '1', ...env },
    encoding: 'utf8',
  });
  const lines = fs.existsSync(calls) ? fs.readFileSync(calls, 'utf8').trim().split('\n') : [];
  return { status, stdout, stderr, lines, pulled: lines.filter((l) => l.startsWith('pull ')).map((l) => l.split(' ').at(-1)) };
}

for (const engine of ['postgres', 'cockroach']) {
  const [pin, mirror, dockerHub] = places(engine);
  const first = `^pull .*${pin.split('/')[0]}`;
  const fetch = (t, options) => run(t, 'database-image.sh', () => ['fetch', engine], options);

  test(`${engine}: a registry that serves is the only one asked`, (t) => {
    const { status, stdout, pulled } = fetch(t);
    assert.deepEqual([status, stdout.trim(), pulled], [0, pin, [pin]]);
  });

  test(`${engine}: a refusal goes on to the next registry, with the same digest`, (t) => {
    const { status, stdout, stderr, pulled } = fetch(t, { refuse: first });
    assert.deepEqual([status, stdout.trim(), pulled], [0, mirror, [pin, mirror]]);
    assert.match(stderr, /Data limit exceeded/);
  });

  test(`${engine}: a pull that stands still ends at the limit and goes on`, (t) => {
    const { status, stdout, pulled } = fetch(t, { hang: first });
    assert.deepEqual([status, stdout.trim(), pulled], [0, mirror, [pin, mirror]]);
  });

  test(`${engine}: with every registry refusing it fails, each asked once`, (t) => {
    const { status, stdout, stderr, pulled } = fetch(t, { refuse: '^pull' });
    assert.deepEqual([status, stdout, pulled], [1, '', [pin, mirror, dockerHub]]);
    assert.match(stderr, /::error::/);
  });

  test(`${engine}: the image kept for the run's jobs is the one that was served`, (t) => {
    const { status, lines } = run(t, 'database-image.sh', (root) => ['pull', engine, path.join(root, 'image.tar.gz')], { refuse: first });
    assert.equal(status, 0);
    assert.deepEqual(lines.slice(-2), [`tag ${mirror} meurpg-test-db:${engine}`, `save meurpg-test-db:${engine}`]);
  });

  test(`${engine}: the start script runs what was served, or the image it is given with no pull`, (t) => {
    const started = ({ lines }) => lines.find((l) => l.startsWith('run '));
    const alone = run(t, `start-${engine}.sh`, () => [], { refuse: first, [`TEST_${engine.toUpperCase()}_IMAGE`]: '' });
    assert.deepEqual([alone.status, alone.pulled], [0, [pin, mirror]]);
    assert.ok(started(alone).startsWith('run --pull=never ') && started(alone).includes(` ${mirror} `), started(alone));
    const given = run(t, `start-${engine}.sh`, () => [], { [`TEST_${engine.toUpperCase()}_IMAGE`]: `meurpg-test-db:${engine}` });
    assert.deepEqual([given.status, given.pulled], [0, []]);
    assert.ok(started(given).includes(` meurpg-test-db:${engine} `), started(given));
  });
}
