import * as vscode from 'vscode';
import type { MissionNode } from '../protocol/types';
import { MissionController } from '../mission/controller';

export class MissionTreeProvider implements vscode.TreeDataProvider<vscode.TreeItem> {
  private readonly onDidChangeTreeDataEmitter = new vscode.EventEmitter<void>();
  readonly onDidChangeTreeData = this.onDidChangeTreeDataEmitter.event;

  constructor(private readonly controller: MissionController) {
    controller.on('changed', () => this.onDidChangeTreeDataEmitter.fire());
  }

  refresh(): void {
    this.onDidChangeTreeDataEmitter.fire();
  }

  getTreeItem(element: vscode.TreeItem): vscode.TreeItem {
    return element;
  }

  getChildren(element?: vscode.TreeItem): vscode.TreeItem[] {
    const node: MissionNode | undefined = element?.contextValue
      ? (element as unknown as { node: MissionNode }).node
      : this.controller.tree();
    if (!node) {
      return [];
    }
    const children = node.children ?? [];
    return children.map((child) => this.toTreeItem(child));
  }

  private toTreeItem(node: MissionNode): vscode.TreeItem {
    const item = new vscode.TreeItem(node.label, this.collapsibleState(node));
    item.description = node.description;
    item.contextValue = node.kind;
    (item as unknown as { node: MissionNode }).node = node;
    if (node.kind === 'mission') {
      (item as unknown as { missionId: string }).missionId = node.id ?? '';
      item.command = {
        command: 'coord.resumeMission',
        title: 'Reprendre la mission',
        arguments: [node.id]
      };
    }
    return item;
  }

  private collapsibleState(node: MissionNode): vscode.TreeItemCollapsibleState {
    return node.children && node.children.length > 0
      ? vscode.TreeItemCollapsibleState.Collapsed
      : vscode.TreeItemCollapsibleState.None;
  }
}
