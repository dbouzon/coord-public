import * as vscode from 'vscode';
import { MissionController } from '../mission/controller';

export async function consultStateCommand(controller: MissionController, arg?: unknown): Promise<void> {
  try {
    const requestId = typeof arg === 'string' && arg.length > 0 ? arg : undefined;
    await controller.consulterEtat(requestId);
    const consultation = controller.getConsultation();
    void vscode.window.showInformationMessage(
      `COORD : état de l'appel ${consultation?.requete ?? '—'} consulté (${consultation?.etat?.status ?? consultation?.recu?.status ?? '—'}).`
    );
  } catch (err) {
    vscode.window.showErrorMessage(`Échec de la consultation : ${(err as Error).message}`);
  }
}
