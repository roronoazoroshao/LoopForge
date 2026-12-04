import test from 'node:test';
import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';

const script = new URL('../scripts/check-i18n-vi.mjs', import.meta.url);

test('strict Vietnamese coverage gate counts exact-only platform copy without relaxing completeness', () => {
  const result = spawnSync(process.execPath, [script.pathname, '--strict'], { encoding: 'utf8' });
  assert.equal(result.status, 0, result.stdout + '\n' + result.stderr);
  const report = JSON.parse(result.stdout);
  assert.equal(report.total, 8665, 'English platform fragment keys remain the source baseline');
  assert.equal(report.translated, report.total);
  assert.equal(report.coverage, '100.00%');
  assert.equal(report.missing, 0);
  assert.equal(report.unknown, 0);
  assert.equal(report.tokenMismatches, 0);
  assert.deepEqual(report.missingKeys, []);
  assert.deepEqual(report.tokenMismatchKeys, []);
});
