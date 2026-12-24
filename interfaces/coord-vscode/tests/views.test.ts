import * as assert from 'node:assert';
import { CSP_WEBVIEW, escapeHtml, renduHtmlMission } from '../src/views/renduMission';
import type { MissionDetails } from '../src/protocol/types';

export function testEscapeHtml(): void {
  assert.strictEqual(escapeHtml('<script>alert("x")</script>'), '&lt;script&gt;alert(&quot;x&quot;)&lt;/script&gt;');
  assert.strictEqual(escapeHtml("a'b&c"), 'a&#39;b&amp;c');
}

export function testRenduWebviewSansScriptEtCspStricte(): void {
  const details: MissionDetails = {
    id: '#246<img src=x onerror=alert(1)>',
    status: 'OUVERTE',
    type: 'M-COORD-VSCODE-01',
    role: 'lecteur-client',
    empreinte: 'sha256:abc',
    arret: false,
    preuves: ['DECISION'],
    truncated: false
  };
  const html = renduHtmlMission(details, 'connecté');
  assert.ok(html.includes(`default-src 'none'`), 'CSP default-src none présent');
  assert.ok(!html.includes('<script'), 'aucun script dans la webview');
  assert.ok(!html.includes('<img'), 'aucun élément injecté : le HTML du serveur est échappé en texte');
  assert.ok(html.includes('#246&lt;img'), 'id échappé dans le rendu');
  assert.ok(html.includes('DECISION'));
  assert.strictEqual(CSP_WEBVIEW, "default-src 'none'; style-src 'unsafe-inline'");
  const vide = renduHtmlMission(null, 'hors ligne');
  assert.ok(vide.includes('Aucune mission sélectionnée'));
}
