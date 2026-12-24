import * as vscode from 'vscode';
import { MissionController } from '../mission/controller';

export class CoordStatusBar {
  private readonly item: vscode.StatusBarItem;

  constructor(controller: MissionController) {
    this.item = vscode.window.createStatusBarItem(vscode.StatusBarAlignment.Left, 100);
    this.item.command = 'coord.refresh';
    controller.on('changed', () => this.render(controller));
    this.render(controller);
  }

  private render(controller: MissionController): void {
    const reachable = controller.getServerStatus().reachable;
    this.item.text = reachable ? '$(radio-tower) COORD' : '$(debug-disconnect) COORD';
    this.item.show();
  }

  dispose(): void {
    this.item.dispose();
  }
}
