import * as vscode from 'vscode';
import type { MissionDetails } from '../protocol/types';
import { renduHtmlMission } from './renduMission';

export class MissionDetailPanel {
  private panel: vscode.WebviewPanel | null = null;

  dispose(): void {
    this.panel?.dispose();
    this.panel = null;
  }

  montrer(details: MissionDetails | null, statutServeur: string): void {
    const html = renduHtmlMission(details, statutServeur);
    if (!this.panel) {
      this.panel = vscode.window.createWebviewPanel(
        'coord.missionDetail',
        'COORD — détail mission',
        vscode.ViewColumn.Active,
        { enableScripts: false, localResourceRoots: [], enableCommandUris: false }
      );
      this.panel.onDidDispose(() => {
        this.panel = null;
      });
    }
    this.panel.webview.html = html;
    this.panel.reveal(vscode.ViewColumn.Active, false);
  }
}
