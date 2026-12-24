import * as vscode from 'vscode';
import { missionDetailCommand } from './commands/missionDetail';
import { consultStateCommand } from './commands/consultState';
import { openMissionCommand } from './commands/openMission';
import { refreshCommand } from './commands/refresh';
import { resumeMissionCommand } from './commands/resumeMission';
import { setSecretCommand } from './commands/setSecret';
import { A0Client } from './gateway/a0';
import { isLoopback, readServerConfig } from './host/config';
import { HostLifecycle } from './host/lifecycle';
import { SecretStore } from './host/secrets';
import { ServerSession } from './host/session';
import { MissionClient } from './mission/client';
import { MissionController } from './mission/controller';
import { MissionState } from './mission/state';
import { jetonDepuisSecret, NetClient } from './transport/netClient';
import { TransportConnection } from './transport/connection';
import { CoordStatusBar } from './views/statusBar';
import { MissionDetailPanel } from './views/missionDetailPanel';
import { MissionTreeProvider } from './views/treeProvider';

export function activate(context: vscode.ExtensionContext): void {
  const lifecycle = new HostLifecycle();
  const transport = new TransportConnection();
  lifecycle.attachTransport(transport);

  const config = readServerConfig();
  const secrets = new SecretStore(context.secrets);
  const session = new ServerSession(context, secrets, config);

  const fabriqueNet = async (): Promise<NetClient> => {
    const cfg = readServerConfig();
    const secret = await session.getSecretFor(cfg);
    if (!secret) {
      throw new Error('aucun secret pour l’identité de la configuration utilisée');
    }
    return new NetClient({
      host: cfg.address,
      portCoordinatrice: cfg.port,
      machine: 'coord-vscode',
      jetonMachine: jetonDepuisSecret(secret),
      useTls: !isLoopback(cfg.address),
      serverName: cfg.tlsName,
      trustFingerprint: cfg.trustFingerprint
    });
  };
  const fabriqueA0 = (): A0Client => {
    const cfg = readServerConfig();
    return new A0Client({
      host: cfg.address,
      port: cfg.gatewayPort,
      useTls: !isLoopback(cfg.address),
      serverName: cfg.tlsName,
      trustFingerprint: cfg.trustFingerprint
    });
  };

  const state = new MissionState();
  const client = new MissionClient(fabriqueNet);
  const controller = new MissionController(client, fabriqueA0, state);

  const treeProvider = new MissionTreeProvider(controller);
  const treeView = vscode.window.createTreeView('coord.missions', { treeDataProvider: treeProvider });
  const statusBar = new CoordStatusBar(controller);
  const detailPanel = new MissionDetailPanel();

  lifecycle.register(treeView);
  lifecycle.register(statusBar);
  lifecycle.register(detailPanel);
  lifecycle.register(session);
  lifecycle.register(vscode.commands.registerCommand('coord.openMission', () => openMissionCommand(controller)));
  lifecycle.register(vscode.commands.registerCommand('coord.resumeMission', (id?: string) => resumeMissionCommand(controller, id)));
  lifecycle.register(vscode.commands.registerCommand('coord.missionDetail', (id?: string) => missionDetailCommand(controller, detailPanel, id)));
  lifecycle.register(vscode.commands.registerCommand('coord.refresh', () => refreshCommand(controller)));
  lifecycle.register(vscode.commands.registerCommand('coord.consultState', (id?: string) => consultStateCommand(controller, id)));
  lifecycle.register(vscode.commands.registerCommand('coord.setSecret', () => setSecretCommand(session)));

  context.subscriptions.push({
    dispose: () => lifecycle.dispose()
  });
}

export function deactivate(): void {
  return;
}
