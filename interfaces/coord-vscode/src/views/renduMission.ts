import type { MissionDetails } from '../protocol/types';

export function escapeHtml(valeur: string): string {
  return valeur
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;')
    .replace(/'/g, '&#39;');
}

export const CSP_WEBVIEW = "default-src 'none'; style-src 'unsafe-inline'";

// Projection read-only de l'état connu : aucun script, aucun réseau, aucun
// lien cliquable, aucune initiative Mission depuis la webview.
export function renduHtmlMission(details: MissionDetails | null, statutServeur: string): string {
  const lignes: string[] = [];
  lignes.push(`<p><strong>Serveur :</strong> ${escapeHtml(statutServeur)}</p>`);
  if (!details) {
    lignes.push('<p>Aucune mission sélectionnée.</p>');
  } else {
    lignes.push('<table>');
    lignes.push(`<tr><th>Identifiant</th><td>${escapeHtml(details.id)}</td></tr>`);
    lignes.push(`<tr><th>Statut</th><td>${escapeHtml(details.status)}</td></tr>`);
    lignes.push(`<tr><th>Type</th><td>${escapeHtml(details.type)}</td></tr>`);
    lignes.push(`<tr><th>Rôle</th><td>${escapeHtml(details.role)}</td></tr>`);
    lignes.push(`<tr><th>Empreinte</th><td>${escapeHtml(details.empreinte)}</td></tr>`);
    lignes.push(`<tr><th>Arrêt</th><td>${details.arret ? 'actif' : 'non'}</td></tr>`);
    lignes.push(`<tr><th>Preuves</th><td>${escapeHtml(details.preuves.length > 0 ? details.preuves.join(', ') : 'aucune')}${details.truncated ? ' (tronquées)' : ''}</td></tr>`);
    lignes.push('</table>');
  }
  return `<!DOCTYPE html>
<html lang="fr">
<head>
<meta charset="UTF-8">
<meta http-equiv="Content-Security-Policy" content="${CSP_WEBVIEW}">
<title>COORD — détail mission</title>
<style>body{font-family:sans-serif;margin:1em}table{border-collapse:collapse}th,td{border:1px solid #ccc;padding:.3em .6em;text-align:left}</style>
</head>
<body>
<h1>Détail de la mission (lecture seule)</h1>
${lignes.join('\n')}
</body>
</html>`;
}

