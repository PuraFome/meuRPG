// @ts-check
// Caps the functions that were already over the `complexity` limit when the rule came.
//
// ESLint suppresses those per file (eslint-suppressions.json, ci-scripts-suppressions.json), so a suppressed function
// could grow, or a new one could take its place, without the count changing. This check reads the score of every
// function from ESLint itself (a wrapper around the built-in `complexity` rule with threshold 0, for the same files
// and configs as the two passes of `npm run lint`) and compares the functions over the limit with
// complexity-baseline.json: { "<file>": { "<function key>": <score> } }.
//
//   node lint/complexity-cap.js           fails on a function over the limit that is not listed, or listed and worse,
//                                         on an out-of-date baseline (an entry gone, lower or now within the limit),
//                                         and on a baseline that grew against its copy at the merge base with origin/main
//   node lint/complexity-cap.js --lower   rewrites the baseline down (never raises a score, never adds an entry)
//
// A function key is its name, or `<enclosing function> > <callee> callback` for an anonymous callback. Lines are not
// part of the key, so moving code does not change it; renaming a listed function does.
// Run from anywhere; `npm run lint` runs it from e2e/ after the two ESLint passes.
const fs = require('node:fs');
const path = require('node:path');
const { execFileSync } = require('node:child_process');
const { ESLint } = require('eslint');
const { builtinRules } = require('eslint/use-at-your-own-risk');

// Equals the `complexity` limit of eslint.config.js (both passes).
const LIMIT = 15;
const repoRoot = path.resolve(__dirname, '..', '..');
const baselinePath = path.join(repoRoot, 'e2e', 'complexity-baseline.json');
const passes = [
  { cwd: path.join(repoRoot, 'e2e'), config: path.join(__dirname, 'eslint.config.js'), target: '.', files: ['**/*.ts'] },
  { cwd: repoRoot, config: path.join(__dirname, 'eslint.config.js'), target: '.github/scripts', files: ['.github/scripts/**/*.mjs'] },
];

/** @type {{ file: string, key: string, line: number, score: number }[]} */
const found = [];

/** The name of a function node, or '' when it has none of its own. */
function ownName(node) {
  if (node.id) return node.id.name;
  const parent = node.parent;
  const keyName = (key) => (key.type === 'Identifier' ? key.name : key.type === 'Literal' ? String(key.value) : '');
  if (parent.type === 'VariableDeclarator' && parent.init === node && parent.id.type === 'Identifier') return parent.id.name;
  if ((parent.type === 'MethodDefinition' || parent.type === 'Property' || parent.type === 'PropertyDefinition') && parent.value === node && !parent.computed) {
    return keyName(parent.key);
  }
  if (parent.type === 'AssignmentExpression' && parent.right === node) {
    const left = parent.left;
    return left.type === 'Identifier' ? left.name : left.type === 'MemberExpression' && !left.computed ? keyName(left.property) : '';
  }
  return '';
}

function calleeName(call) {
  const callee = call.callee;
  if (callee.type === 'Identifier') return callee.name;
  if (callee.type === 'MemberExpression' && !callee.computed && callee.property.type === 'Identifier') return callee.property.name;
  return '';
}

const isFunction = (n) => n.type === 'FunctionDeclaration' || n.type === 'FunctionExpression' || n.type === 'ArrowFunctionExpression';

/** The key of a function node. */
function keyOf(node) {
  const own = ownName(node);
  if (own) return own;
  const parent = node.parent;
  if (parent.type === 'CallExpression' && parent.arguments.includes(node) && calleeName(parent)) {
    let up = parent.parent;
    while (up && !isFunction(up)) up = up.parent;
    const callback = `${calleeName(parent)} callback`;
    return up ? `${keyOf(up)} > ${callback}` : callback;
  }
  return '<anonymous>';
}

// The built-in rule with threshold 0 reports every function with its score; the report is recorded, not printed.
const recorder = {
  meta: builtinRules.get('complexity').meta,
  create(context) {
    const recording = Object.create(context, {
      report: {
        value(descriptor) {
          const node = descriptor.node;
          found.push({
            file: path.relative(repoRoot, context.filename).split(path.sep).join('/'),
            key: keyOf(node),
            line: node.loc.start.line,
            score: Number(descriptor.data.complexity),
          });
        },
      },
    });
    return builtinRules.get('complexity').create(recording);
  },
};

async function collect() {
  for (const pass of passes) {
    const eslint = new ESLint({
      cwd: pass.cwd,
      overrideConfigFile: pass.config,
      overrideConfig: [{ files: pass.files, plugins: { cap: { rules: { complexity: recorder } } }, rules: { 'cap/complexity': ['error', 0] } }],
      // Only the recorder: the other rules (type-aware ones are slow) are the business of the two passes.
      ruleFilter: ({ ruleId }) => ruleId === 'cap/complexity',
      // No comment hides a function from the cap: an eslint-disable comment does not stop the recorder.
      allowInlineConfig: false,
    });
    await eslint.lintFiles([pass.target]);
  }
}

// The baseline as it is at the merge base with origin/main, or a reason why there is none to compare with.
function mainBaseline() {
  const git = (...args) => execFileSync('git', ['-C', repoRoot, ...args], { encoding: 'utf8', stdio: ['ignore', 'pipe', 'ignore'] });
  let base;
  try {
    base = git('merge-base', 'HEAD', 'origin/main').trim();
  } catch {
    return { skip: 'no merge base with origin/main here' };
  }
  let text;
  try {
    text = git('show', `${base}:e2e/complexity-baseline.json`);
  } catch {
    return { skip: 'origin/main has no e2e/complexity-baseline.json' };
  }
  return { copy: JSON.parse(text) };
}

function sorted(obj) {
  return Object.fromEntries(Object.keys(obj).sort().map((k) => [k, obj[k]]));
}

async function main() {
  const lower = process.argv.includes('--lower');
  const baseline = JSON.parse(fs.readFileSync(baselinePath, 'utf8'));
  await collect();
  // A pass that matched no file, or a recorder that stopped recording, would make every entry look gone. A listed
  // file that was deleted is not missing: --lower drops its entries.
  const files = new Set(found.map((f) => f.file));
  const missing = Object.keys(baseline).filter((file) => !files.has(file) && fs.existsSync(path.join(repoRoot, file)));
  if (found.length === 0 || missing.length > 0) {
    console.error(`complexity-cap: ESLint scored no function in ${found.length === 0 ? 'any file' : missing.join(', ')}: the check cannot run`);
    process.exit(2);
  }

  /** @type {Map<string, Map<string, { line: number, score: number }>>} offenders: file -> key -> function */
  const offenders = new Map();
  /** @type {Map<string, Set<string>>} every function key of a file */
  const allKeys = new Map();
  const failures = [];
  for (const { file, key, line, score } of found) {
    if (!allKeys.has(file)) allKeys.set(file, new Set());
    allKeys.get(file).add(key);
    if (score <= LIMIT) continue;
    if (!offenders.has(file)) offenders.set(file, new Map());
    const known = offenders.get(file);
    if (known.has(key)) {
      failures.push(`${file}: two functions over ${LIMIT} are both named "${key}" (lines ${known.get(key).line} and ${line}): give one a name, or split them to ${LIMIT}`);
    } else {
      known.set(key, { line, score });
    }
  }

  for (const [file, fns] of offenders) {
    const listed = baseline[file] ?? {};
    const gone = Object.keys(listed).filter((name) => !allKeys.get(file).has(name));
    for (const [key, { line, score }] of fns) {
      const recorded = listed[key];
      if (recorded === undefined) {
        const hint = gone.map((old) => `; "${old}" is listed but gone: if this is it renamed, split it to ${LIMIT}, or keep the old name`).join('');
        failures.push(`${file}:${line} "${key}" has a complexity of ${score}, over ${LIMIT} and not in complexity-baseline.json${hint}`);
      } else if (score > recorded) {
        failures.push(`${file}:${line} "${key}" has a complexity of ${score}, over its recorded ${recorded}`);
      }
    }
  }

  // The baseline lowered: each score is min(recorded, current); an entry whose function is gone or now <= LIMIT goes.
  const lowered = {};
  for (const file of Object.keys(baseline)) {
    for (const [name, recorded] of Object.entries(baseline[file])) {
      const current = offenders.get(file)?.get(name)?.score;
      if (current === undefined) continue;
      lowered[file] ??= {};
      lowered[file][name] = Math.min(recorded, current);
    }
  }
  const next = sorted(Object.fromEntries(Object.entries(lowered).map(([f, e]) => [f, sorted(e)])));
  const text = JSON.stringify(next, null, 2) + '\n';
  const canLower = text !== JSON.stringify(sorted(Object.fromEntries(Object.entries(baseline).map(([f, e]) => [f, sorted(e)]))), null, 2) + '\n';

  if (lower && canLower) {
    fs.writeFileSync(baselinePath, text);
    console.log('complexity-cap: complexity-baseline.json lowered');
  } else if (canLower) {
    // An out-of-date baseline fails, so the change that improves a function also records its lower score.
    for (const file of Object.keys(baseline)) {
      for (const [name, recorded] of Object.entries(baseline[file])) {
        const current = offenders.get(file)?.get(name)?.score;
        const kept = next[file]?.[name];
        if (kept === recorded) continue;
        const now = current !== undefined ? `now ${current}` : allKeys.get(file)?.has(name) ? `now at most ${LIMIT}` : 'gone';
        failures.push(`${file} "${name}": recorded ${recorded}, ${now}: the baseline is out of date, run \`node lint/complexity-cap.js --lower\` (from e2e/) and commit it`);
      }
    }
  }

  // The baseline may not grow: against main's copy, it adds no key and raises no score.
  const main = mainBaseline();
  if (main.skip) {
    console.log(`::notice file=e2e/complexity-baseline.json::${main.skip}: complexity-baseline.json is not compared with main's copy`);
  } else {
    const current = lower && canLower ? next : baseline;
    for (const [file, entries] of Object.entries(current)) {
      for (const [name, score] of Object.entries(entries)) {
        const before = main.copy[file]?.[name];
        if (before === undefined) {
          failures.push(`${file} "${name}": not in main's baseline: a baseline gains no entry, so a new or renamed function must meet ${LIMIT}`);
        } else if (score > before) {
          failures.push(`${file} "${name}": recorded ${score}, above main's ${before}: a baseline gains no point`);
        }
      }
    }
  }

  if (failures.length > 0) {
    for (const f of failures) console.error(`complexity-cap: ${f}`);
    process.exit(1);
  }
  const count = Object.values(next).reduce((n, e) => n + Object.keys(e).length, 0);
  console.log(`complexity-cap: OK (${count} listed functions, none over its score)`);
}

main().catch((err) => {
  console.error(err);
  process.exit(2);
});
