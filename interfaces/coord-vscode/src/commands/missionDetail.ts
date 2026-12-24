import * as vscode from 'vscode';
import { missionIdDepuisArgument } from '../mission/argument';
import { MissionController } from '../mission/controller';
import { MissionDetailPanel } from '../views/missionDetailPanel';

export async function missionDetailCommand(controller: MissionController, panel: MissionDetailPanel, arg?: unknown): Promise<void> {
  const id = missionIdDepuisArgument(arg) ?? controller.getActiveMission() ?? (await vscode.window.showInputBox({ prompt: 'Identifiant de la mission' }));
  if (!id) {
    return;
  }
  let details = null;
  try {
    details = await controller.assurerDetail(id);
  } catch {
    details = controller.getDetailMission(id) ?? null;
  }
  const statut = controller.getServerStatus();
  panel.montrer(details, statut.reachable ? (statut.version ?? 'connecté') : 'hors ligne');
}
