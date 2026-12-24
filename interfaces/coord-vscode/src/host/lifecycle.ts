import * as vscode from 'vscode';
import { TransportConnection } from '../transport/connection';

export class HostLifecycle {
  private readonly disposables: vscode.Disposable[] = [];
  private transport: TransportConnection | null = null;

  register(disposable: vscode.Disposable): void {
    this.disposables.push(disposable);
  }

  attachTransport(transport: TransportConnection): void {
    this.transport = transport;
  }

  dispose(): void {
    this.transport?.close();
    this.transport = null;
    for (const disposable of this.disposables.splice(0)) {
      disposable.dispose();
    }
  }
}
