// Tests of play-cap.sh: node --test .github/scripts/
import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';
import { fileURLToPath } from 'node:url';

const script = path.join(path.dirname(fileURLToPath(import.meta.url)), 'play-cap.sh');

// A repository of its own: the script finds the repository from its own path, so it is copied in.
// files maps a name in backend/internal/play, or a path from the root under backend/ or web/, to its content (dirs are made
// as needed); it is laid over `outside`, one file each for the rules and the web. A content of null leaves the file out, and
// `unreadable` puts a link to nothing in its place.
// end is what follows the last character of the cap file's text.
function run(cap, files, args = [], end = '\n') {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'play-cap-'));
  fs.mkdirSync(path.join(dir, '.github', 'scripts'), { recursive: true });
  fs.copyFileSync(script, path.join(dir, '.github', 'scripts', 'play-cap.sh'));
  if (cap !== null) fs.writeFileSync(path.join(dir, '.github', 'play-cap'), `${cap}${end}`);
  for (const [name, content] of Object.entries({ ...outside, ...files })) {
    if (content === null) continue;
    const file = path.join(dir, /^(backend|web)\//.test(name) ? name : `backend/internal/play/${name}`);
    fs.mkdirSync(path.dirname(file), { recursive: true });
    if (content === unreadable) fs.symlinkSync('nowhere', file);
    else fs.writeFileSync(file, content);
  }
  const result = spawnSync('bash', [path.join(dir, '.github', 'scripts', 'play-cap.sh'), ...args], { cwd: dir, encoding: 'utf8' });
  const capAfter = cap === null ? null : fs.readFileSync(path.join(dir, '.github', 'play-cap'), 'utf8').trim();
  return { status: result.status, out: result.stdout + result.stderr, capAfter };
}

const unreadable = Symbol('unreadable');
const four = 'package play\n\nfunc A() {}\nfunc B() {}\n'; // 4 lines, 2 functions
const files = { 'a.go': four, 'b.go': four }; // play 8 lines
const tree = { ...files, 'advantage/a.go': four }; // play 8 lines, total 12
const page = 'a\nb\nc\n'; // 3 lines
const rulesFile = 'backend/internal/rules/a.go';
const webFile = 'web/src/app/a.ts';
const outside = { [rulesFile]: four, [webFile]: page }; // rules 4 lines, web 3

// The text of .github/play-cap.
const caps = (play, total, rules = 4, web = 3) => `play ${play}\ntotal ${total}\nrules ${rules}\nweb ${web}`;

const playOver = /over the play cap of/;
const totalOver = /over the total cap of/;
const rulesOver = /over the rules cap of/;
const webOver = /over the web cap of/;

test('counts equal to their caps pass and print the numbers of the four', () => {
  const r = run(caps(8, 12), tree);
  assert.equal(r.status, 0);
  assert.match(r.out, /play: 8 lines in 2 files, 4 functions \(play cap 8 lines\)/);
  assert.match(r.out, /below: 12 lines in 3 files, 6 functions \(total cap 12 lines\)/);
  assert.match(r.out, /rules and below: 4 lines in 1 files, 2 functions \(rules cap 4 lines\)/);
  assert.match(r.out, /web\/src: 3 lines in 1 files \(web cap 3 lines\)/);
  assert.doesNotMatch(r.out, /::notice|::error/);
});

test('play over its cap fails, says so and lists the files of play alone', () => {
  const r = run(caps(7, 12), tree);
  assert.equal(r.status, 1);
  assert.match(r.out, /file=\.github\/play-cap/);
  assert.match(r.out, playOver);
  assert.doesNotMatch(r.out, totalOver);
  assert.match(r.out, /4 internal\/play\/a\.go/);
  assert.doesNotMatch(r.out, /advantage\/a\.go/);
});

test('the total over its cap fails, says so and lists the files below play too', () => {
  const r = run(caps(8, 11), tree);
  assert.equal(r.status, 1);
  assert.match(r.out, totalOver);
  assert.doesNotMatch(r.out, playOver);
  assert.match(r.out, /A move does not raise it: the same PR takes out as many lines as the move's border adds\./);
  assert.match(r.out, /4 internal\/play\/advantage\/a\.go/);
});

test('the rules over their cap fail alone, say so and list the files below them too', () => {
  const r = run(caps(8, 12, 7), { ...tree, 'backend/internal/rules/combat/b.go': four });
  assert.equal(r.status, 1);
  assert.match(r.out, rulesOver);
  assert.doesNotMatch(r.out, playOver);
  assert.doesNotMatch(r.out, totalOver);
  assert.doesNotMatch(r.out, webOver);
  assert.match(r.out, /4 internal\/rules\/combat\/b\.go/);
});

test('the web over its cap fails alone, says so and lists its files by their path from the root', () => {
  const r = run(caps(8, 12, 4, 8), { ...tree, 'web/src/app/a.html': page, 'web/src/styles/a.scss': page });
  assert.equal(r.status, 1);
  assert.match(r.out, webOver);
  assert.doesNotMatch(r.out, rulesOver);
  assert.doesNotMatch(r.out, totalOver);
  assert.match(r.out, /^ *3 web\/src\/app\/a\.html$/m);
  assert.match(r.out, /^ *3 web\/src\/styles\/a\.scss$/m);
});

test('lines moved from play to the rules fail on the rules', () => {
  const r = run(caps(8, 12), { 'a.go': four, 'advantage/a.go': four, 'backend/internal/rules/b.go': four });
  assert.equal(r.status, 1);
  assert.match(r.out, rulesOver);
  assert.doesNotMatch(r.out, playOver);
});

test('both counts over their caps are both said', () => {
  const r = run(caps(7, 11), tree);
  assert.equal(r.status, 1);
  assert.match(r.out, playOver);
  assert.match(r.out, totalOver);
});

test('a list of files longer than a pipe holds ends neither the check nor --lower early', () => {
  const many = {};
  for (let i = 0; i < 700; i++) many[`${'f'.repeat(200)}${i}.go`] = four; // about 150 KiB of names
  const check = run(caps(1, 1), many);
  assert.equal(check.status, 1);
  assert.match(check.out, playOver);
  assert.match(check.out, totalOver);
  const lower = run(caps(1, 3000), many, ['--lower']);
  assert.equal(lower.status, 1);
  assert.equal(lower.capAfter, caps(1, 2800));
});

test('the list of an over count holds the ten largest files, the largest first', () => {
  const sized = {};
  for (let n = 1; n <= 12; n++) sized[`f${String(n).padStart(2, '0')}.go`] = 'func A() {}\n'.repeat(n);
  const r = run(caps(1, 1000), sized);
  assert.equal(r.status, 1);
  const listed = [...r.out.matchAll(/^ *\d+ internal\/play\/(\S+)$/gm)].map((m) => m[1]);
  assert.deepEqual(listed, [12, 11, 10, 9, 8, 7, 6, 5, 4, 3].map((n) => `f${String(n).padStart(2, '0')}.go`));
});

test('play under its cap passes with a notice, and leaves the file alone', () => {
  const r = run(caps(9, 12), tree);
  assert.equal(r.status, 0);
  assert.match(r.out, /::notice.*The play count \(8\).*can go down/);
  assert.doesNotMatch(r.out, /The total count/);
  assert.equal(r.capAfter, caps(9, 12));
});

test('the total under its cap passes with a notice, and leaves the file alone', () => {
  const r = run(caps(8, 13), tree);
  assert.equal(r.status, 0);
  assert.match(r.out, /::notice.*The total count \(12\).*can go down/);
  assert.doesNotMatch(r.out, /The play count/);
  assert.equal(r.capAfter, caps(8, 13));
});

test('a subpackage that grows while play shrinks fails on the total', () => {
  const r = run(caps(8, 12), { 'a.go': four, 'advantage/a.go': four, 'advantage/b.go': four, 'advantage/deep/c.go': four });
  assert.equal(r.status, 1);
  assert.match(r.out, totalOver);
  assert.doesNotMatch(r.out, playOver);
});

test('--lower writes the four caps down to the counts', () => {
  const r = run(caps(20, 30, 40, 50), tree, ['--lower']);
  assert.equal(r.status, 0);
  assert.equal(r.capAfter, caps(8, 12));
});

test('--lower writes down the one cap that is over its count', () => {
  const play = run(caps(20, 12), tree, ['--lower']);
  assert.equal(play.status, 0);
  assert.equal(play.capAfter, caps(8, 12));
  const total = run(caps(8, 30), tree, ['--lower']);
  assert.equal(total.status, 0);
  assert.equal(total.capAfter, caps(8, 12));
});

test('--lower never raises a cap', () => {
  const both = run(caps(5, 5), tree, ['--lower']);
  assert.equal(both.status, 1);
  assert.equal(both.capAfter, caps(5, 5));
  const play = run(caps(5, 30), tree, ['--lower']);
  assert.equal(play.status, 1);
  assert.equal(play.capAfter, caps(5, 12));
  const total = run(caps(20, 5), tree, ['--lower']);
  assert.equal(total.status, 1);
  assert.equal(total.capAfter, caps(8, 5));
});

test('the web counts no spec, no generated code, no helper of the tests and no other kind of file', () => {
  const r = run(caps(8, 12), {
    ...tree,
    'web/src/app/a.spec.ts': page,
    'web/src/gen/x_pb.ts': page,
    'web/src/app/combat-testing.ts': page,
    'web/src/app/combat-testing-turns.ts': page,
    'web/src/app/puzzles-fake.ts': page,
    'web/src/test-setup.ts': page,
    'web/src/app/a.json': page,
    'web/tools/a.ts': page,
  });
  assert.equal(r.status, 0);
  assert.match(r.out, /web\/src: 3 lines in 1 files/);
});

test('a web file outside src/gen counts, whatever its first line says', () => {
  const r = run(caps(8, 12, 4, 6), { ...tree, 'web/src/app/b.ts': '// Code generated by x. DO NOT EDIT.\nb\nc\n' });
  assert.equal(r.status, 0);
  assert.match(r.out, /web\/src: 6 lines in 2 files/);
});

test('a name with a space or a quote is counted, and so are the files after it', () => {
  for (const name of ['b b', "b'b", 'b"b', 'b\\b']) {
    const r = run(caps(16, 20, 12, 9), {
      ...tree,
      [`${name}.go`]: four,
      'z.go': four,
      [`backend/internal/rules/${name}.go`]: four,
      'backend/internal/rules/z.go': four,
      [`web/src/app/${name}.ts`]: page,
      'web/src/app/z.ts': page,
    });
    assert.equal(r.status, 0, name);
    assert.match(r.out, /play: 16 lines in 4 files, 8 functions/, name);
    assert.match(r.out, /play and below: 20 lines in 5 files/, name);
    assert.match(r.out, /rules and below: 12 lines in 3 files/, name);
    assert.match(r.out, /web\/src: 9 lines in 3 files/, name);
  }
});

test('a file that cannot be read fails the check', () => {
  for (const name of ['z.go', 'advantage/z.go', 'backend/internal/rules/z.go', 'web/src/app/z.ts']) {
    const r = run(caps(8, 12), { ...tree, [name]: unreadable });
    assert.notEqual(r.status, 0, name);
  }
});

test('test files, generated files and testdata count for nothing in any Go number', () => {
  const generated = '// Code generated by x. DO NOT EDIT.\npackage play\n';
  const r = run(caps(8, 12), {
    ...tree,
    'a_test.go': four,
    'gen.go': generated,
    'testdata/x.go': four,
    'advantage/a_test.go': four,
    'advantage/gen.go': generated,
    'advantage/testdata/x.go': four,
    'backend/internal/rules/a_test.go': four,
    'backend/internal/rules/gen.go': generated,
    'backend/internal/rules/testdata/x.go': four,
  });
  assert.equal(r.status, 0);
  assert.match(r.out, /play: 8 lines in 2 files/);
  assert.match(r.out, /play and below: 12 lines in 3 files/);
  assert.match(r.out, /rules and below: 4 lines in 1 files/);
});

test('a cap file that does not hold the four numbers is refused, not passed', () => {
  const refused = [
    null,
    '',
    '8',
    'lots',
    'play 8',
    'total 12',
    'play lots\ntotal 12',
    'play 8\ntotal',
    'play 8\ntotal 12',
    'play 8\ntotal 12\nweb 3',
    'play 8\ntotal 12\nrules 4',
    `${caps(8, 12)}\ndocs 1`,
    `${caps(8, 12)} 13`,
    `${caps(8, 12)}\nplay 9`,
    `${caps(8, 12)}\nweb 4`,
  ];
  for (const cap of refused) {
    const r = run(cap, tree, ['--lower']);
    assert.equal(r.status, 2, `${cap}`);
    assert.match(r.out, /must hold four lines, "play <lines>", "total <lines>", "rules <lines>" and "web <lines>"/, `${cap}`);
    if (cap !== null) assert.equal(r.capAfter, cap);
  }
});

test('a cap file with no last newline is read to its end', () => {
  assert.equal(run(caps(8, 12), tree, [], '').status, 0);
});

test('a cap file with CRLF line ends is refused, and the message shows the CR', () => {
  const r = run('play 8\r\ntotal 12\r', tree);
  assert.equal(r.status, 2);
  assert.match(r.out, /found the line: .*play 8\\r/);
});

test('a place with no file to count is an error, not a pass', () => {
  assert.equal(run(caps(8, 12), { 'a_test.go': four, 'advantage/a.go': four }).status, 2);
  assert.equal(run(caps(8, 12), { ...tree, [rulesFile]: null, 'backend/internal/rules/a_test.go': four }).status, 2);
  assert.equal(run(caps(8, 12), { ...tree, [webFile]: null, 'web/src/app/a.spec.ts': page }).status, 2);
});

test('an unknown argument is a usage error', () => assert.equal(run(caps(8, 12), tree, ['--raise']).status, 2));
