// Preuve d'interopérabilité coord-vscode : client TypeScript compilé
// (out/src) contre le serveur Go de référence (harnais go/cmd/harnais-vscode-interop).
// Usage : node demo/interop.cjs <fichier-conf-json> ; code de sortie 0 si
// consultation native + ouverture de mission + rejeu idempotent + conflit
// REQUEST_CONFLICT + résolution d'état aboutissent.
const fs = require('node:fs');
const { randomUUID } = require('node:crypto');
const { NetClient, OP_DEMANDE } = require('../out/src/transport/netClient.js');
const { MissionClient } = require('../out/src/mission/client.js');
const { buildPacket } = require('../out/src/protocol/langPacket.js');

const DEPART = 'coord-vscode@vscode';
const ARRIVEE = 'coordinatrice@systeme';

async function main() {
  const conf = JSON.parse(fs.readFileSync(process.argv[2], 'utf8'));
  const jeton = Buffer.from(conf.jeton_base64, 'base64');
  const net = new NetClient({
    host: '127.0.0.1',
    portCoordinatrice: conf.port_coordinatrice,
    machine: conf.machine,
    jetonMachine: jeton,
    useTls: false
  });
  const client = new MissionClient(async () => net);

  // 1. Consultation native (P2) : carte + reçu ACCEPTED + état.
  const r = await client.refresh();
  console.log('CONSULTATION', JSON.stringify({
    ok: r.ok,
    machine: r.carte ? r.carte.machine : null,
    recu: r.recu ? r.recu.status : null,
    etat: r.etat ? r.etat.status : null,
    error: r.error ?? null
  }));
  if (!r.ok) process.exit(1);

  // 2. Ouverture de mission (P3) : DEMANDE + coord.lang.call.v1 operation mission.open.
  const requete = { title: 'Démo VS Code', objective: 'Prouver louverture', project: 'coord', version: '0.8', participants: ['coord-vscode@vscode'] };
  const res = await client.openMission(requete);
  console.log('OPEN_MISSION', JSON.stringify(res));
  if (!res.ok || res.status !== 'SUCCEEDED' || !res.missionId) process.exit(2);

  // 3. Résolution d'état après ouverture : call.state.v1 rend SUCCEEDED.
  const etat = await client.consulterEtat(res.requestId);
  console.log('ETAT_APRES_OPEN', JSON.stringify(etat));
  if (!etat || etat.status !== 'SUCCEEDED') process.exit(3);

  // 4. Rejeu brut au fil (même request_id + mêmes params) : le registre serveur
  //    rend le résultat enregistré, sans nouvelle exécution.
  const demandeBrute = async (requestId, params) => {
    const carte = await net.demanderCarte();
    const co = carte.connecteurs.find((c) => c.type === 'coordinatrice') ?? carte.connecteurs[0];
    const session = await net.connecter(co);
    try {
      const charge = { type: 'coord.lang.call.v1', request_id: requestId, operation: 'mission.open', params, deadline_at: new Date(Date.now() + 30000).toISOString() };
      const paquet = buildPacket({ id: randomUUID(), lang_version: '0.6', tour: 0, depart: DEPART, arrivee: ARRIVEE, intention: 'DEMANDE', payload: JSON.stringify(charge) });
      const trameRecu = await session.echanger(OP_DEMANDE, Buffer.from(JSON.stringify(paquet), 'utf8'));
      const recu = JSON.parse(trameRecu.payload.toString('utf8'));
      if (recu.status !== 'ACCEPTED') return { recu };
      const trameRetour = await session.lireTrame();
      return { recu, opcode: trameRetour.opcode, payload: JSON.parse(trameRetour.payload.toString('utf8')) };
    } finally {
      session.close();
    }
  };
  const memeParams = await demandeBrute(res.requestId, requete);
  console.log('REJEU_MEME_PARAMS', JSON.stringify(memeParams));
  if (!memeParams.payload || memeParams.payload.status !== 'SUCCEEDED') process.exit(4);

  // 5. Conflit : même request_id, params différents -> REQUEST_CONFLICT, jamais réexécuté.
  const conflit = await demandeBrute(res.requestId, { ...requete, title: 'Autre titre' });
  console.log('CONFLIT', JSON.stringify(conflit));
  if (!conflit.payload || conflit.payload.code !== 'REQUEST_CONFLICT') process.exit(5);

  console.log('INTEROP_OK');
  process.exit(0);
}

main().catch((e) => {
  console.error('ECHEC', e.message);
  process.exit(1);
});
