// Writes .github/go-test-seconds, the time of each slow test of the packages that go-db-shard.sh splits by time, from the
// JSON of one or more nightly hunts: node go-test-seconds.mjs <dir>... (docs/ci.md, "The time of each test").
import { createReadStream, readdirSync, writeFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { createInterface } from 'node:readline';
import { fileURLToPath } from 'node:url';

// Below this a test is not listed: there are thousands, and a hash of their names shares them evenly enough.
const SLOW_SECONDS = 10;
const PREFIXES = { 'internal/play': 'play', 'internal/leaktest': 'leak' };

/** The go-db-shard.sh prefix of a package, or undefined for one that is not split by time. */
const prefixOf = (pkg) => PREFIXES[pkg.split('/backend/')[1]];

/**
 * Adds up what each top-level test takes, event by event. A test that waits for others (t.Parallel) shares the machine:
 * its time is its own and its parallel subtests'. Any other runs alone, and its time is the clock from its start to its end.
 */
export class Times {
  #running = new Map();
  #done = new Map();

  add(event) {
    const prefix = event.Test && prefixOf(event.Package);
    if (!prefix) return;
    const [top] = event.Test.split('/');
    const key = `${prefix} ${top}`;
    if (top === event.Test && event.Action === 'run') {
      this.#running.set(key, { start: Date.parse(event.Time), parallel: new Set(), sum: 0 });
    }
    const run = this.#running.get(key);
    if (!run) return;
    if (event.Action === 'pause') run.parallel.add(event.Test);
    if (event.Action === 'pass') this.#passed(key, run, event, top === event.Test);
  }

  #passed(key, run, event, isTop) {
    if (run.parallel.has(event.Test)) run.sum += event.Elapsed;
    if (!isTop) return;
    const shared = run.parallel.has(event.Test);
    const seconds = shared ? run.sum : (Date.parse(event.Time) - run.start) / 1000;
    const { total = 0, runs = 0 } = this.#done.get(key) ?? {};
    this.#done.set(key, { total: total + seconds, runs: runs + 1 });
    this.#running.delete(key);
  }

  /** The rows of the file: "<prefix> <test> <seconds>", the slowest first. */
  rows() {
    return [...this.#done]
      .map(([key, { total, runs }]) => ({ key, seconds: Math.round(total / runs) }))
      .filter(({ seconds }) => seconds >= SLOW_SECONDS)
      .sort((a, b) => b.seconds - a.seconds || (a.key < b.key ? -1 : 1))
      .map(({ key, seconds }) => `${key} ${seconds}`);
  }
}

async function readRun(file, times) {
  for await (const line of createInterface({ input: createReadStream(file) })) {
    if (line.startsWith('{')) times.add(JSON.parse(line));
  }
}

const here = fileURLToPath(import.meta.url);
if (process.argv[1] === here) {
  const times = new Times();
  for (const dir of process.argv.slice(2)) {
    for (const name of readdirSync(dir, { recursive: true }).filter((n) => n.endsWith('.json')).sort()) {
      await readRun(join(dir, name), times);
    }
  }
  const rows = times.rows();
  if (rows.length === 0) throw new Error('no slow test in the folders given: node go-test-seconds.mjs <dir>...');
  writeFileSync(join(dirname(here), '..', 'go-test-seconds'), `${rows.join('\n')}\n`);
  console.log(`.github/go-test-seconds: ${rows.length} tests of ${SLOW_SECONDS} s or more`);
}
