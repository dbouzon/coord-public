import * as vscode from 'vscode';
import { MissionController } from '../mission/controller';

export async function resumeMissionCommand(controller: MissionController, missionId?: string): Promise<void> {
  const id = missionId ?? (await vscode.window.showInputBox({ prompt: 'Identifiant de la mission à reprendre' }));
  if (!id) {
    return;
  }
  try {
    await controller.resumeMission(id);
  } catch (err) {
    vscode.window.showErrorMessage(`Échec de la reprise : ${(err as Error).message}`);
  }
}
