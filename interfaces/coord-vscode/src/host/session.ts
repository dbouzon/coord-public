import * as vscode from 'vscode';
import { readServerConfig, ServerConfig, serverSecretKey } from './config';
import { formatFingerprint, identityChanged, isConfirmationCurrent, serverIdentityKey } from './identity';
import { SecretStore } from './secrets';

const LAST_IDENTITY_KEY = 'coord.lastServerIdentityKey';
const HELD_SECRET_KEY = 'coord.heldSecretKey';
const HELD_IDENTITY_KEY = 'coord.heldSecretIdentity';

export class ServerSession {
  private readonly disposables: vscode.Disposable[] = [];
  private currentIdentity: ServerConfig;
  private heldKey: string | null;
  private pendingChange: Promise<void> = Promise.resolve();

  constructor(
    private readonly context: vscode.ExtensionContext,
    private readonly secrets: SecretStore,
    initial: ServerConfig
  ) {
    this.currentIdentity = initial;
    this.heldKey = context.globalState.get<string>(HELD_SECRET_KEY) ?? null;
    void this.context.globalState.update(LAST_IDENTITY_KEY, serverIdentityKey(initial));
    this.disposables.push(
      vscode.workspace.onDidChangeConfiguration((event) => {
        if (event.affectsConfiguration('coord.server')) {
          this.pendingChange = this.pendingChange
            .then(() => this.onServerConfigChanged())
            .catch((err: unknown) => {
              const message = err instanceof Error ? err.message : String(err);
              void vscode.window.showErrorMessage(`COORD : erreur lors du changement d'identité serveur : ${message}`);
            });
        }
      })
    );
  }

  private async onServerConfigChanged(): Promise<void> {
    const next = readServerConfig();
    const nextKey = serverSecretKey(next);
    if (this.heldKey === nextKey) {
      this.currentIdentity = next;
      return;
    }
    if (this.heldKey !== null) {
      const heldSecret = await this.secrets.get(this.heldKey);
      const destinationSecret = await this.secrets.get(nextKey);
      if (heldSecret !== undefined && destinationSecret === undefined) {
        const oldValues = this.describeHeldIdentity();
        const newValues = `${next.address}:${next.port} (A0 :${next.gatewayPort}) / ${next.tlsName || '-'} / ${formatFingerprint(next.trustFingerprint) || '-'}`;
        const choice = await vscode.window.showWarningMessage(
          `Identité du serveur COORD modifiée (ancienne : ${oldValues}, nouvelle : ${newValues}). Transférer le secret vers la nouvelle identité ?`,
          { modal: true },
          'Transférer',
          'Ne pas transférer'
        );
        if (choice === 'Transférer') {
          const confirmedKey = serverSecretKey(readServerConfig());
          if (!isConfirmationCurrent(confirmedKey, nextKey)) {
            await vscode.window.showWarningMessage(
              "COORD : l'identité a encore changé, la confirmation est obsolète : aucun secret n'a été transféré."
            );
          } else if ((await this.secrets.get(confirmedKey)) !== undefined) {
            await vscode.window.showWarningMessage(
              "COORD : la destination possède déjà un secret, il est conservé : aucun transfert effectué."
            );
          } else {
            await this.secrets.set(confirmedKey, heldSecret);
            await this.secrets.delete(this.heldKey);
            this.heldKey = confirmedKey;
            await this.context.globalState.update(HELD_SECRET_KEY, confirmedKey);
            await this.context.globalState.update(HELD_IDENTITY_KEY, next);
          }
        }
      } else if (heldSecret === undefined) {
        this.heldKey = nextKey;
        await this.context.globalState.update(HELD_SECRET_KEY, nextKey);
        await this.context.globalState.update(HELD_IDENTITY_KEY, next);
      }
      // sinon : la destination possède déjà un secret → conservé, aucun transfert,
      // le secret de l'ancienne identité est préservé (heldKey inchangé).
    } else {
      this.heldKey = nextKey;
      await this.context.globalState.update(HELD_SECRET_KEY, nextKey);
      await this.context.globalState.update(HELD_IDENTITY_KEY, next);
    }
    this.currentIdentity = next;
    await this.context.globalState.update(LAST_IDENTITY_KEY, serverIdentityKey(next));
  }

  private describeHeldIdentity(): string {
    const held = this.context.globalState.get<ServerConfig>(HELD_IDENTITY_KEY);
    if (held) {
      return `${held.address}:${held.port} (A0 :${held.gatewayPort}) / ${held.tlsName || '-'} / ${formatFingerprint(held.trustFingerprint) || '-'}`;
    }
    return this.heldKey ?? '-';
  }

  getSecretKey(): string {
    return serverSecretKey(this.currentIdentity);
  }

  async getSecret(): Promise<string | undefined> {
    return this.secrets.get(this.getSecretKey());
  }

  async getSecretFor(config: ServerConfig): Promise<string | undefined> {
    return this.secrets.get(serverSecretKey(config));
  }

  async storeSecret(secret: string): Promise<void> {
    const key = serverSecretKey(this.currentIdentity);
    await this.secrets.set(key, secret);
    this.heldKey = key;
    await this.context.globalState.update(HELD_SECRET_KEY, key);
    await this.context.globalState.update(HELD_IDENTITY_KEY, this.currentIdentity);
  }

  dispose(): void {
    for (const disposable of this.disposables.splice(0)) {
      disposable.dispose();
    }
  }
}
