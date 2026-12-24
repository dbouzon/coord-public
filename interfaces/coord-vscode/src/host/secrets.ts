import * as vscode from 'vscode';

export class SecretStore {
  constructor(private readonly storage: vscode.SecretStorage) {}

  async get(serverKey: string): Promise<string | undefined> {
    return this.storage.get(serverKey);
  }

  async set(serverKey: string, secret: string): Promise<void> {
    await this.storage.store(serverKey, secret);
  }

  async delete(serverKey: string): Promise<void> {
    await this.storage.delete(serverKey);
  }
}
