import * as vscode from 'vscode';
import { MissionController } from '../mission/controller';

export async function refreshCommand(controller: MissionController): Promise<void> {
  try {
    await controller.refresh();
  } catch (err) {
    vscode.window.showErrorMessage(`Échec de l'actualisation : ${(err as Error).message}`);
  }
}
