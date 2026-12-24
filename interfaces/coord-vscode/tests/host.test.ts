import * as assert from 'node:assert';
import { formatFingerprint, identityChanged, isConfirmationCurrent, pickUserSetting, secretKeyForIdentity, serverIdentityKey } from '../src/host/identity';

export function testPickUserSettingAcceptsGlobalOnly(): void {
  assert.strictEqual(pickUserSetting('k', { globalValue: 'a' }, 'd'), 'a');
  assert.strictEqual(pickUserSetting('k', undefined, 'd'), 'd');
}

export function testPickUserSettingIgnoresWorkspace(): void {
  assert.strictEqual(pickUserSetting('k', { globalValue: 'a', workspaceValue: 'b' }, 'd'), 'a');
  assert.strictEqual(pickUserSetting('k', { globalValue: 'a', workspaceValue: 'b', workspaceFolderValue: 'c' }, 'd'), 'a');
  assert.strictEqual(pickUserSetting('k', { workspaceValue: 'b' }, 'd'), 'd');
  assert.strictEqual(pickUserSetting('k', { workspaceFolderValue: 'b' }, 'd'), 'd');
}

export function testServerIdentityKeyStableAndDistinct(): void {
  const base = { address: 'coord.example.com', port: 7700, gatewayPort: 8090, tlsName: 'tls', trustFingerprint: 'aa' };
  const a = serverIdentityKey({ address: 'Coord.Example.COM', port: 7700, gatewayPort: 8090, tlsName: 'TLS', trustFingerprint: 'AA:BB' });
  const b = serverIdentityKey({ address: 'coord.example.com', port: 7700, gatewayPort: 8090, tlsName: 'tls', trustFingerprint: 'aabb' });
  const c = serverIdentityKey({ ...base, address: 'other.example.com' });
  assert.strictEqual(a, b);
  assert.notStrictEqual(a, c);
  assert.match(a, /^[0-9a-f]{64}$/);
}

export function testServerIdentityKeyIncludesPorts(): void {
  const base = { address: 'coord.example.com', port: 7700, gatewayPort: 8090, tlsName: 'tls', trustFingerprint: 'aa' };
  assert.notStrictEqual(serverIdentityKey(base), serverIdentityKey({ ...base, port: 7701 }));
  assert.notStrictEqual(serverIdentityKey(base), serverIdentityKey({ ...base, gatewayPort: 8091 }));
  assert.ok(identityChanged(base, { ...base, port: 7701 }));
  assert.ok(identityChanged(base, { ...base, gatewayPort: 8091 }));
  assert.ok(!identityChanged(base, { ...base }));
}

export function testIdentityChanged(): void {
  const base = { address: 'coord.example.com', port: 7700, gatewayPort: 8090, tlsName: 'tls', trustFingerprint: 'aa' };
  assert.ok(!identityChanged(base, { address: 'COORD.EXAMPLE.COM', port: 7700, gatewayPort: 8090, tlsName: 'TLS', trustFingerprint: 'AA' }));
  assert.ok(identityChanged(base, { ...base, address: 'other.example.com' }));
  assert.ok(identityChanged(base, { ...base, trustFingerprint: 'bb' }));
}

export function testFormatFingerprint(): void {
  assert.strictEqual(formatFingerprint('aabbccdd'), 'aa:bb:cc:dd');
  assert.strictEqual(formatFingerprint('AA:BB:CC:DD'), 'aa:bb:cc:dd');
  assert.strictEqual(formatFingerprint(''), '');
}

export function testIsConfirmationCurrent(): void {
  assert.ok(isConfirmationCurrent('abc', 'abc'));
  assert.ok(!isConfirmationCurrent('abc', 'abd'));
}

export function testSecretKeyBoundToConnectionConfig(): void {
  const ancienne = { address: 'old.example.com', port: 7700, gatewayPort: 8090, tlsName: 'tls', trustFingerprint: 'aa' };
  const nouvelle = { address: 'new.example.com', port: 7700, gatewayPort: 8090, tlsName: 'tls', trustFingerprint: 'aa' };
  const cleConnexion = secretKeyForIdentity(nouvelle);
  assert.strictEqual(cleConnexion, 'coord.client.secret.' + serverIdentityKey(nouvelle));
  assert.notStrictEqual(cleConnexion, secretKeyForIdentity(ancienne));
}
