import * as assert from 'node:assert';
import { missionIdDepuisArgument } from '../src/mission/argument';

export function testMissionIdDepuisArgumentPalette(): void {
  assert.strictEqual(missionIdDepuisArgument('#246'), '#246');
  assert.strictEqual(missionIdDepuisArgument('  #247  '), '#247');
  assert.strictEqual(missionIdDepuisArgument(''), undefined);
  assert.strictEqual(missionIdDepuisArgument(undefined), undefined);
  assert.strictEqual(missionIdDepuisArgument(null), undefined);
}

export function testMissionIdDepuisArgumentMenuContextuel(): void {
  // VS Code transmet l'objet TreeItem au menu contextuel
  assert.strictEqual(missionIdDepuisArgument({ missionId: '#248' }), '#248');
  assert.strictEqual(missionIdDepuisArgument({ node: { kind: 'mission', label: 't', id: '#249' } }), '#249');
  assert.strictEqual(missionIdDepuisArgument({ node: { kind: 'section', label: 's' } }), undefined);
  assert.strictEqual(missionIdDepuisArgument({ missionId: '' }), undefined);
  assert.strictEqual(missionIdDepuisArgument({}), undefined);
  assert.strictEqual(missionIdDepuisArgument(42), undefined);
}
