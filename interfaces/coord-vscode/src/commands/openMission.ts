import * as vscode from 'vscode';
import { MissionController } from '../mission/controller';
import { validateOpenMissionRequest } from '../protocol/validation';

export async function openMissionCommand(controller: MissionController): Promise<void> {
  const title = await vscode.window.showInputBox({ prompt: 'Titre de la mission' });
  if (!title) {
    return;
  }
  const objective = await vscode.window.showInputBox({ prompt: 'Objectif' });
  if (!objective) {
    return;
  }
  const project = await vscode.window.showInputBox({ prompt: 'Projet' });
  if (!project) {
    return;
  }
  const version = await vscode.window.showInputBox({ prompt: 'Version autorisée' });
  if (!version) {
    return;
  }
  const participantsRaw = await vscode.window.showInputBox({
    prompt: 'Participants proposés (séparés par des virgules)'
  });
  const participants = (participantsRaw ?? '').split(',').map((p) => p.trim()).filter((p) => p.length > 0);

  const request = validateOpenMissionRequest({ title, objective, project, version, participants });

  const confirm = await vscode.window.showInformationMessage(
    `Ouvrir la mission « ${request.title} » sur le serveur COORD ?`,
    'Confirmer',
    'Annuler'
  );
  if (confirm !== 'Confirmer') {
    return;
  }

  try {
    await controller.openMission(request);
  } catch (err) {
    vscode.window.showErrorMessage(`Échec de l'ouverture : ${(err as Error).message}`);
  }
}
