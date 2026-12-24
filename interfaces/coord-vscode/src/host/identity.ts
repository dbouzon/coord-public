import { createHash } from 'node:crypto';

export interface ServerIdentity {
  address: string;
  port: number;
  gatewayPort: number;
  tlsName: string;
  trustFingerprint: string;
}

export interface InspectResult<T> {
  globalValue?: T;
  workspaceValue?: T;
  workspaceFolderValue?: T;
}

export function pickUserSetting<T>(key: string, inspected: InspectResult<T> | undefined, fallback: T): T {
  if (inspected && (inspected.workspaceValue !== undefined || inspected.workspaceFolderValue !== undefined)) {
    throw new Error(`${key} is set at workspace level; only a user-level setting is accepted`);
  }
  return inspected?.globalValue ?? fallback;
}

export function serverIdentityKey(identity: ServerIdentity): string {
  const canonical = [
    identity.address.trim().toLowerCase(),
    String(identity.port),
    String(identity.gatewayPort),
    identity.tlsName.trim().toLowerCase(),
    identity.trustFingerprint.replace(/:/g, '').trim().toLowerCase()
  ].join('|');
  return createHash('sha256').update(canonical, 'utf8').digest('hex');
}

export function identityChanged(previous: ServerIdentity, next: ServerIdentity): boolean {
  return serverIdentityKey(previous) !== serverIdentityKey(next);
}

export function secretKeyForIdentity(identity: ServerIdentity): string {
  return 'coord.client.secret.' + serverIdentityKey(identity);
}

export function formatFingerprint(fingerprint: string): string {
  const hex = fingerprint.replace(/:/g, '').trim().toLowerCase();
  return hex.replace(/(.{2})(?=.)/g, '$1:');
}

export function isConfirmationCurrent(confirmedKey: string, currentKey: string): boolean {
  return confirmedKey === currentKey;
}
