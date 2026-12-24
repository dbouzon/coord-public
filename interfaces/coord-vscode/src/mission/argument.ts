import type { MissionNode } from '../protocol/types';

// Le menu contextuel VS Code transmet l'objet TreeItem, la palette une chaîne :
// normalise les deux parcours en identifiant de mission texte.
export function missionIdDepuisArgument(arg: unknown): string | undefined {
  if (typeof arg === 'string') {
    const v = arg.trim();
    return v.length > 0 ? v : undefined;
  }
  if (arg && typeof arg === 'object') {
    const a = arg as { missionId?: unknown; node?: unknown };
    if (typeof a.missionId === 'string') {
      const v = a.missionId.trim();
      if (v.length > 0) {
        return v;
      }
    }
    if (a.node && typeof a.node === 'object') {
      const n = a.node as MissionNode;
      if (n.kind === 'mission' && typeof n.id === 'string') {
        const v = n.id.trim();
        if (v.length > 0) {
          return v;
        }
      }
    }
  }
  return undefined;
}
