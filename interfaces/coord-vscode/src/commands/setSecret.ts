import * as vscode from 'vscode';
import { ServerSession } from '../host/session';
import { jetonDepuisSecret } from '../transport/netClient';

export async function setSecretCommand(session: ServerSession): Promise<void> {
  const secret = await vscode.window.showInputBox({
    prompt: 'Secret (jeton) du serveur COORD pour l’identité courante — 32 octets (base64 ou UTF-8)',
    password: true,
    ignoreFocusOut: true,
    validateInput: (value: string): string | undefined => {
      try {
        jetonDepuisSecret(value);
        return undefined;
      } catch {
        return 'Secret invalide : 32 octets attendus';
      }
    }
  });
  if (!secret) {
    return;
  }
  await session.storeSecret(secret);
  void vscode.window.showInformationMessage('COORD : secret enregistré pour l’identité serveur courante.');
}
