#!/usr/bin/env node
/**
 * Dependency license policy gate.
 *
 * - Frontend: inspect every resolved package in apps/web/package-lock.json.
 *   Strong copyleft, network copyleft and unknown licenses fail the check.
 *   Weak-copyleft (MPL-2.0) and attribution-only (CC-BY-4.0) licenses are
 *   accepted only for the specific build-time packages reviewed for Day 1.
 * - Signaling: the Go module must stay standard-library-only (no `require`).
 */
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const lockPath = path.join(root, 'apps', 'web', 'package-lock.json');
const goModPath = path.join(root, 'services', 'signaling', 'go.mod');
const licensePath = path.join(root, 'LICENSE');

const ALLOWED_UNCONDITIONAL = new Set([
  '0BSD',
  'Apache-2.0',
  'BSD-2-Clause',
  'BSD-3-Clause',
  'BlueOak-1.0.0',
  'CC0-1.0',
  'ISC',
  'MIT',
  'MIT-0',
  'OFL-1.1',
  'Unlicense',
]);

// package-name prefix -> rationale for licenses that need an explicit review.
const ALLOWED_BY_PACKAGE = [
  {
    prefix: 'node_modules/lightningcss',
    license: 'MPL-2.0',
    rationale:
      'Build-time CSS transformer (used by Tailwind CSS). Not linked into or distributed with the browser bundle; MPL-2.0 obligations attach to the unmodified package source.',
  },
  {
    prefix: 'node_modules/caniuse-lite',
    license: 'CC-BY-4.0',
    rationale: 'Browser compatibility data consumed at build time; attribution-only.',
  },
];

const lock = JSON.parse(fs.readFileSync(lockPath, 'utf8'));
const counts = {};
const problems = [];
const notes = [];
let total = 0;

for (const [pkgPath, meta] of Object.entries(lock.packages ?? {})) {
  if (pkgPath === '') continue;
  total += 1;
  const raw = meta.license ?? meta.licenses;
  const license = Array.isArray(raw)
    ? raw.map((entry) => (typeof entry === 'string' ? entry : entry.type)).join(' OR ')
    : typeof raw === 'string'
      ? raw
      : '';
  const label = license || '(missing)';
  counts[label] = (counts[label] ?? 0) + 1;

  if (ALLOWED_UNCONDITIONAL.has(license)) continue;

  const exception = ALLOWED_BY_PACKAGE.find(
    (entry) => pkgPath.startsWith(entry.prefix) && entry.license === license,
  );
  if (exception) {
    notes.push(`${pkgPath}: ${license} — ${exception.rationale}`);
    continue;
  }

  const name = pkgPath.replace(/^node_modules\//, '').replace(/\/node_modules\//g, ' > ');
  problems.push(`${name}: disallowed or unreviewed license "${label}" (${pkgPath})`);
}

if (!fs.existsSync(licensePath)) {
  problems.push('Root LICENSE file is missing.');
} else {
  const rootLicense = fs.readFileSync(licensePath, 'utf8');
  if (!/MIT License/.test(rootLicense)) {
    problems.push('Root LICENSE no longer looks like the expected MIT license.');
  }
}

const goMod = fs.readFileSync(goModPath, 'utf8');
const goRequires = goMod
  .split(/\r?\n/)
  .map((line) => line.trim())
  .filter((line) => /^require\b/.test(line) || /^\t?[A-Za-z0-9._~-]+\.[A-Za-z]{2,}\/\S+\s+v\S+/.test(line));
if (goRequires.length > 0) {
  problems.push(
    `services/signaling/go.mod declares third-party modules; review their licenses before adding them:\n  ${goRequires.join('\n  ')}`,
  );
}

const uniqueNotes = [...new Set(notes)];
console.log(`Resolved npm packages: ${total}`);
for (const [license, count] of Object.entries(counts).sort((a, b) => a[0].localeCompare(b[0]))) {
  console.log(`  ${license.padEnd(14)} ${count}`);
}
if (uniqueNotes.length > 0) {
  console.log('Reviewed exceptions:');
  for (const note of uniqueNotes) console.log(`  - ${note}`);
}
console.log('Go signaling module: standard library only (0 third-party modules).');

if (problems.length > 0) {
  console.error('\nLicense policy violations:');
  for (const problem of problems) console.error(`  - ${problem}`);
  process.exit(1);
}
console.log('check-licenses: OK');
