import * as vscode from 'vscode';
import { isLoopback } from '../transport/loopback';
import { pickUserSetting, secretKeyForIdentity, ServerIdentity } from './identity';

export interface ServerConfig extends ServerIdentity {
  port: number;
  gatewayPort: number;
}

export function readServerConfig(): ServerConfig {
  const config = vscode.workspace.getConfiguration('coord.server');
  return {
    address: pickUserSetting('coord.server.address', config.inspect<string>('address'), '127.0.0.1'),
    port: pickUserSetting('coord.server.port', config.inspect<number>('port'), 7700),
    gatewayPort: pickUserSetting('coord.server.gatewayPort', config.inspect<number>('gatewayPort'), 8090),
    tlsName: pickUserSetting('coord.server.tlsName', config.inspect<string>('tlsName'), ''),
    trustFingerprint: pickUserSetting('coord.server.trustFingerprint', config.inspect<string>('trustFingerprint'), '')
  };
}

export function serverSecretKey(config: ServerConfig): string {
  return secretKeyForIdentity(config);
}

export { isLoopback };
