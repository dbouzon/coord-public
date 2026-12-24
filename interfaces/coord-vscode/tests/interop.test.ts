import * as assert from 'node:assert';
import * as net from 'node:net';
import { randomBytes, randomUUID } from 'node:crypto';
import { CborValue, decodeCborStrict, encodeCbor } from '../src/protocol/cbor';
import { buildPacket } from '../src/protocol/langPacket';
import { CHARGE_MAX_TCC, decodeTrameTcc, encodeTrameTcc, TAILLE_ENTETE_TCC, TrameTcc } from '../src/protocol/tcc';
import { Carte, OP_DEMANDE, OP_ECHEC, OP_INFO, FORMAT_JSON, SOURCE_INITIATEUR, SOURCE_CONNECTETTEUR, DESTINATION_PAIR, CAP_DECOUVERTE, CAP_ADMISSION, CIBLE_COORDINATRICE, WIRE_TCC, CNET_V2, NetClient, secretDerive, ACCORD } from '../src/transport/netClient';
import { TransportConnection } from '../src/transport/connection';
import { MissionClient } from '../src/mission/client';
import { ADRESSE_TOUR, CODE_CONFLIT_APPEL, OPERATION_MISSION_OPEN, TYPE_ADMISSION_V1, TYPE_CALL_ERROR_V1, TYPE_CALL_RESULT_V1, TYPE_CALL_STATE_V1, TYPE_CALL_V1, OpenMissionRequest } from '../src/protocol/types';

const JETON = randomBytes(32);
const ADRESSE_CO = 'coordinatrice@systeme';
const CARTE: Carte = {
  version: '0.46',
  machine: 'machine-test',
  revision: 7,
  connecteurs: [
    { nom: 'coordinatrice', adresse: ADRESSE_CO, type: 'coordinatrice', octet: 1, port: 0 }
  ]
};

type ModeEcriture = 'coalesce' | 'fragmente';

function accordBytes(corps: Buffer): Buffer {
  const head = Buffer.alloc(3);
  head[0] = ACCORD;
  head.writeUInt16BE(corps.length, 1);
  return Buffer.concat([head, corps]);
}

function ecrireMode(socket: net.Socket, data: Buffer, mode: ModeEcriture, fin?: () => void): void {
  if (mode === 'coalesce') {
    socket.write(data, () => fin?.());
    return;
  }
  let i = 0;
  const pas = (): void => {
    if (i >= data.length) {
      fin?.();
      return;
    }
    const finTranche = Math.min(data.length, i + 7);
    socket.write(data.subarray(i, finTranche));
    i = finTranche;
    setImmediate(pas);
  };
  pas();
}

interface TamponLecture {
  buf: Buffer;
  waiters: { n: number; resolve: (b: Buffer) => void; reject: (e: Error) => void }[];
  erreur: Error | null;
  flush(): void;
}

function nouveauTampon(socket: net.Socket): TamponLecture {
  const t: TamponLecture = {
    buf: Buffer.alloc(0),
    waiters: [],
    erreur: null,
    flush: (): void => {
      while (t.waiters.length > 0 && (t.buf.length >= t.waiters[0].n || t.erreur)) {
        const w = t.waiters.shift() as { n: number; resolve: (b: Buffer) => void; reject: (e: Error) => void };
        if (t.buf.length >= w.n) {
          const out = Buffer.from(t.buf.subarray(0, w.n));
          t.buf = t.buf.subarray(w.n);
          w.resolve(out);
        } else {
          w.reject(t.erreur as Error);
        }
      }
    }
  };
  socket.on('data', (c: Buffer) => {
    t.buf = Buffer.concat([t.buf, c]);
    t.flush();
  });
  socket.once('error', (e: Error) => {
    t.erreur = e;
    t.flush();
  });
  socket.once('close', () => {
    t.erreur = t.erreur ?? new Error('connexion fermée');
    t.flush();
  });
  return t;
}

function lireExact(t: TamponLecture, n: number): Promise<Buffer> {
  return new Promise<Buffer>((resolve, reject) => {
    t.waiters.push({ n, resolve, reject });
    t.flush();
  });
}

async function lireTrameServeur(t: TamponLecture): Promise<TrameTcc> {
  const head = await lireExact(t, TAILLE_ENTETE_TCC);
  const n = head.readUInt32BE(41);
  assert.ok(n <= CHARGE_MAX_TCC);
  const rest = await lireExact(t, n + 4);
  return decodeTrameTcc(Buffer.concat([head, rest]));
}

async function lireHelloServeur(t: TamponLecture): Promise<Map<string, CborValue>> {
  const head = await lireExact(t, 6);
  assert.strictEqual(head.toString('ascii', 0, 4), 'CNET');
  const n = head.readUInt16BE(4);
  const corps = await lireExact(t, n);
  const v = decodeCborStrict(corps);
  assert.ok(v instanceof Map);
  return v;
}

function demarrerCoordinatrice(mode: ModeEcriture, portConnecteur: number): Promise<{ port: number; fermer: () => void }> {
  return new Promise((resolve) => {
    const srv = net.createServer((socket) => {
      const t = nouveauTampon(socket);
      void (async () => {
        const hello = await lireHelloServeur(t);
        if (hello.get('v') !== CNET_V2 || hello.get('cible') !== CIBLE_COORDINATRICE) {
          socket.destroy();
          return;
        }
        const caps = hello.get('caps');
        if (!Array.isArray(caps) || !caps.includes(CAP_DECOUVERTE)) {
          socket.destroy();
          return;
        }
        const jeton = hello.get('jeton');
        if (!Buffer.isBuffer(jeton) || !jeton.equals(JETON)) {
          socket.destroy();
          return;
        }
        const accord = accordBytes(encodeCbor(new Map<string, CborValue>([['v', CNET_V2], ['cap', CAP_DECOUVERTE]])));
        const carte: Carte = JSON.parse(JSON.stringify(CARTE)) as Carte;
        carte.connecteurs[0].port = portConnecteur;
        const corpsCarte = Buffer.from(JSON.stringify(carte), 'utf8');
        const headCarte = Buffer.alloc(4);
        headCarte.writeUInt32BE(corpsCarte.length, 0);
        ecrireMode(socket, Buffer.concat([accord, headCarte, corpsCarte]), mode, () => socket.end());
      })().catch(() => socket.destroy());
    });
    srv.listen(0, '127.0.0.1', () => {
      const addr = srv.address() as net.AddressInfo;
      resolve({ port: addr.port, fermer: () => srv.close() });
    });
  });
}

interface RegistreMock {
  [requestId: string]: { params: string; statut: string; resultat?: unknown; code?: string };
}

function demarrerConnecteur(mode: ModeEcriture, opts?: { crcCasse?: boolean; registre?: RegistreMock; couperApresRecu?: boolean; couperSansRecu?: boolean; couperTout?: boolean; retourOpcodeInattendu?: boolean; etatOpcodeInattendu?: boolean; sourceInvalide?: boolean }): Promise<{ port: number; fermer: () => void }> {
  return new Promise((resolve) => {
    const srv = net.createServer((socket) => {
      const t = nouveauTampon(socket);
      void (async () => {
        const hello = await lireHelloServeur(t);
        if (hello.get('v') !== CNET_V2 || hello.get('cible') !== ADRESSE_CO) {
          socket.destroy();
          return;
        }
        const caps = hello.get('caps');
        if (!Array.isArray(caps) || !caps.includes(CAP_ADMISSION)) {
          socket.destroy();
          return;
        }
        const jeton = hello.get('jeton');
        const attendu = secretDerive(JETON, ADRESSE_CO);
        if (!Buffer.isBuffer(jeton) || !jeton.equals(attendu)) {
          socket.destroy();
          return;
        }
        const session = randomBytes(16);
        const accord = accordBytes(encodeCbor(new Map<string, CborValue>([
          ['v', CNET_V2],
          ['wire', WIRE_TCC],
          ['profile', 1],
          ['cap', CAP_ADMISSION],
          ['session_id', session]
        ])));
        socket.write(accord);
        let seqEnvoi = 1;
        let seqAttendue = 1;
        for (;;) {
          const trame = await lireTrameServeur(t);
          if (!trame.sessionId.equals(session) || trame.sourceId !== SOURCE_INITIATEUR ||
            trame.destId !== DESTINATION_PAIR || trame.sequence !== seqAttendue) {
            socket.destroy();
            return;
          }
          seqAttendue++;
          const paquet = JSON.parse(trame.payload.toString('utf8')) as {
            id: string; empreinte: string; intention: string; payload: string;
          };
          if (trame.opcode === OP_INFO && paquet.intention !== 'INFO') {
            socket.destroy();
            return;
          }
          if (trame.opcode === OP_DEMANDE && paquet.intention !== 'DEMANDE') {
            socket.destroy();
            return;
          }
          if (trame.opcode !== OP_INFO && trame.opcode !== OP_DEMANDE) {
            socket.destroy();
            return;
          }
          if (opts?.couperTout) {
            socket.destroy();
            return;
          }
          if (opts?.couperSansRecu && trame.opcode === OP_DEMANDE) {
            socket.destroy();
            return;
          }
          const registre = opts?.registre ?? {};
          const charge = JSON.parse(paquet.payload) as { type: string; request_id: string; operation?: string; params?: unknown };
          let statutRecu = 'ACCEPTED';
          let codeRecu = 'OK';
          let rawRetour: Buffer | null = null;
          if (trame.opcode === OP_INFO && charge.type === TYPE_CALL_STATE_V1) {
            const connu = registre[charge.request_id];
            const etat = Buffer.from(JSON.stringify({
              type: TYPE_CALL_STATE_V1,
              request_id: charge.request_id,
              status: connu ? connu.statut : 'UNKNOWN'
            }), 'utf8');
            rawRetour = encodeTrameTcc({
              sequence: seqEnvoi + 1, messageId: trame.messageId, sessionId: session,
              sourceId: SOURCE_CONNECTETTEUR, destId: DESTINATION_PAIR,
              opcode: opts?.etatOpcodeInattendu ? 0x01 : OP_INFO, format: FORMAT_JSON, payload: etat
            });
          } else if (trame.opcode === OP_DEMANDE && charge.type === TYPE_CALL_V1) {
            const params = JSON.stringify(charge.params ?? null);
            const connu = registre[charge.request_id];
            if (connu && connu.params !== params) {
              const err = Buffer.from(JSON.stringify({
                type: TYPE_CALL_ERROR_V1, request_id: charge.request_id, code: CODE_CONFLIT_APPEL
              }), 'utf8');
              rawRetour = encodeTrameTcc({
                sequence: seqEnvoi + 1, messageId: trame.messageId, sessionId: session,
                sourceId: SOURCE_CONNECTETTEUR, destId: DESTINATION_PAIR,
                opcode: OP_ECHEC, format: FORMAT_JSON, payload: err
              });
            } else if (connu) {
              const res = Buffer.from(JSON.stringify({
                type: TYPE_CALL_RESULT_V1, request_id: charge.request_id, status: connu.statut, result: connu.resultat
              }), 'utf8');
              rawRetour = encodeTrameTcc({
                sequence: seqEnvoi + 1, messageId: trame.messageId, sessionId: session,
                sourceId: SOURCE_CONNECTETTEUR, destId: DESTINATION_PAIR,
                opcode: 0x01, format: FORMAT_JSON, payload: res
              });
            } else if (charge.operation === 'mission.refusee') {
              statutRecu = 'REJECTED';
              codeRecu = 'DROITS_INSUFFISANTS';
            } else if (charge.operation === OPERATION_MISSION_OPEN) {
              const resultat = { mission_id: 'M-TEST-' + charge.request_id.slice(0, 8) };
              registre[charge.request_id] = { params, statut: 'SUCCEEDED', resultat };
              const res = Buffer.from(JSON.stringify({
                type: TYPE_CALL_RESULT_V1, request_id: charge.request_id, status: 'SUCCEEDED', result: resultat
              }), 'utf8');
              rawRetour = encodeTrameTcc({
                sequence: seqEnvoi + 1, messageId: trame.messageId, sessionId: session,
                sourceId: SOURCE_CONNECTETTEUR, destId: DESTINATION_PAIR,
                opcode: opts?.retourOpcodeInattendu ? OP_INFO : 0x01, format: FORMAT_JSON, payload: res
              });
            } else {
              statutRecu = 'REJECTED';
              codeRecu = 'OPERATION_INCONNUE';
            }
          }
          const recu = Buffer.from(JSON.stringify({
            type: TYPE_ADMISSION_V1,
            packet_id: paquet.id,
            packet_fingerprint: paquet.empreinte,
            status: statutRecu,
            code: codeRecu
          }), 'utf8');
          const trameRecu: TrameTcc = {
            sequence: seqEnvoi, messageId: trame.messageId, sessionId: session,
            sourceId: opts?.sourceInvalide ? SOURCE_INITIATEUR : SOURCE_CONNECTETTEUR, destId: DESTINATION_PAIR,
            opcode: OP_INFO, format: FORMAT_JSON, payload: recu
          };
          let rawRecu = encodeTrameTcc(trameRecu);
          seqEnvoi += rawRetour ? 2 : 1;
          if (opts?.crcCasse) {
            rawRecu = Buffer.from(rawRecu);
            rawRecu[rawRecu.length - 1] ^= 0xff;
          }
          if (opts?.couperApresRecu && rawRetour && trame.opcode === OP_DEMANDE) {
            ecrireMode(socket, rawRecu, mode, () => socket.destroy());
            return;
          }
          ecrireMode(socket, rawRetour ? Buffer.concat([rawRecu, rawRetour]) : rawRecu, mode);
        }
      })().catch(() => socket.destroy());
    });
    srv.listen(0, '127.0.0.1', () => {
      const addr = srv.address() as net.AddressInfo;
      resolve({ port: addr.port, fermer: () => srv.close() });
    });
  });
}

export async function testConsultationNativeCoalescee(): Promise<void> {
  const ce = await demarrerConnecteur('coalesce');
  const co = await demarrerCoordinatrice('coalesce', ce.port);
  try {
    const client = new NetClient({
      host: '127.0.0.1', portCoordinatrice: co.port, machine: 'coord-vscode',
      jetonMachine: JETON, useTls: false
    });
    const mission = new MissionClient(async () => client);
    const r = await mission.refresh();
    assert.ok(r.ok, r.error);
    assert.strictEqual(r.carte?.machine, 'machine-test');
    assert.strictEqual(r.carte?.revision, 7);
    assert.strictEqual(r.recu?.type, TYPE_ADMISSION_V1);
    assert.strictEqual(r.recu?.status, 'ACCEPTED');
    assert.strictEqual(r.etat?.type, TYPE_CALL_STATE_V1);
    assert.strictEqual(r.etat?.status, 'UNKNOWN');
    assert.strictEqual(r.etat?.request_id, r.requete);
  } finally {
    co.fermer();
    ce.fermer();
  }
}

export async function testConsultationNativeFragmentee(): Promise<void> {
  const ce = await demarrerConnecteur('fragmente');
  const co = await demarrerCoordinatrice('fragmente', ce.port);
  try {
    const client = new NetClient({
      host: '127.0.0.1', portCoordinatrice: co.port, machine: 'coord-vscode',
      jetonMachine: JETON, useTls: false
    });
    const mission = new MissionClient(async () => client);
    const r = await mission.refresh();
    assert.ok(r.ok, r.error);
    assert.strictEqual(r.recu?.status, 'ACCEPTED');
    assert.strictEqual(r.etat?.status, 'UNKNOWN');
  } finally {
    co.fermer();
    ce.fermer();
  }
}

export async function testMauvaisJetonCoupeLaConnexion(): Promise<void> {
  const ce = await demarrerConnecteur('coalesce');
  const co = await demarrerCoordinatrice('coalesce', ce.port);
  try {
    const client = new NetClient({
      host: '127.0.0.1', portCoordinatrice: co.port, machine: 'coord-vscode',
      jetonMachine: randomBytes(32), useTls: false
    });
    await assert.rejects(() => client.demanderCarte());
  } finally {
    co.fermer();
    ce.fermer();
  }
}

export async function testTrameReponseCrcCasseRejetee(): Promise<void> {
  const ce = await demarrerConnecteur('coalesce', { crcCasse: true });
  const co = await demarrerCoordinatrice('coalesce', ce.port);
  try {
    const client = new NetClient({
      host: '127.0.0.1', portCoordinatrice: co.port, machine: 'coord-vscode',
      jetonMachine: JETON, useTls: false
    });
    const mission = new MissionClient(async () => client);
    const carte = await client.demanderCarte();
    const connecteur = carte.connecteurs[0];
    const session = await client.connecter(connecteur);
    const paquet = buildPacket({
      id: '0183f2a1-7c21-7abc-8f3d-2e9a1b4c5d6e',
      lang_version: '0.6', tour: 0,
      depart: 'coord-vscode@vscode', arrivee: ADRESSE_TOUR, intention: 'INFO',
      payload: JSON.stringify({ type: TYPE_CALL_STATE_V1, request_id: '11111111-2222-4333-8444-555555555555', status: '' })
    });
    await assert.rejects(() => session.echanger(OP_INFO, Buffer.from(JSON.stringify(paquet), 'utf8')), /CRC-32/);
    session.close();
  } finally {
    co.fermer();
    ce.fermer();
  }
}

export async function testLectureBruteCoalesceeEtFragmentee(): Promise<void> {
  const donnees = randomBytes(100);
  const srv = net.createServer((socket) => {
    socket.write(donnees.subarray(0, 40));
    setTimeout(() => {
      socket.write(donnees.subarray(40));
      socket.end();
    }, 20);
  });
  await new Promise<void>((r) => srv.listen(0, '127.0.0.1', () => r()));
  const port = (srv.address() as net.AddressInfo).port;
  try {
    const conn = new TransportConnection();
    conn.setRawMode(true);
    await conn.connect({ host: '127.0.0.1', port, useTls: false });
    const lu = await conn.readRawExact(100);
    assert.ok(lu.equals(donnees), 'readRawExact doit restituer les 100 octets même fragmentés');
    conn.close();
  } finally {
    srv.close();
  }
  const srv2 = net.createServer((socket) => {
    socket.write(donnees);
    socket.end();
  });
  await new Promise<void>((r) => srv2.listen(0, '127.0.0.1', () => r()));
  const port2 = (srv2.address() as net.AddressInfo).port;
  try {
    const conn = new TransportConnection();
    conn.setRawMode(true);
    await conn.connect({ host: '127.0.0.1', port: port2, useTls: false });
    const lu = await conn.readRawExact(100);
    assert.ok(lu.equals(donnees), 'readRawExact doit restituer les 100 octets même coalescés');
    conn.close();
  } finally {
    srv2.close();
  }
}

const REQUETE_OUVERTURE: OpenMissionRequest = {
  title: 'Mission test',
  objective: 'Prouver P3',
  project: 'coord',
  version: '0.8',
  participants: ['coord-vscode@vscode']
};

async function demandeBrute(
  client: NetClient,
  requestId: string,
  operation: string,
  params: unknown
): Promise<{ recu: { status: string; code: string }; retour?: { opcode: number; payload: { type?: string; status?: string; code?: string; request_id?: string } } }> {
  const carte = await client.demanderCarte();
  const co = carte.connecteurs.find((c) => c.type === 'coordinatrice') ?? carte.connecteurs[0];
  const session = await client.connecter(co);
  try {
    const charge = {
      type: TYPE_CALL_V1,
      request_id: requestId,
      operation,
      params,
      deadline_at: new Date(Date.now() + 30000).toISOString()
    };
    const paquet = buildPacket({
      id: randomUUID(), lang_version: '0.6', tour: 0,
      depart: 'coord-vscode@vscode', arrivee: ADRESSE_TOUR, intention: 'DEMANDE',
      payload: JSON.stringify(charge)
    });
    const trameRecu = await session.echanger(OP_DEMANDE, Buffer.from(JSON.stringify(paquet), 'utf8'));
    const recu = JSON.parse(trameRecu.payload.toString('utf8')) as { status: string; code: string };
    if (recu.status !== 'ACCEPTED') {
      return { recu };
    }
    const trameRetour = await session.lireTrame();
    return { recu, retour: { opcode: trameRetour.opcode, payload: JSON.parse(trameRetour.payload.toString('utf8')) } };
  } finally {
    session.close();
  }
}

export async function testOuvertureMissionNative(): Promise<void> {
  const registre: RegistreMock = {};
  const ce = await demarrerConnecteur('coalesce', { registre });
  const co = await demarrerCoordinatrice('coalesce', ce.port);
  try {
    const client = new NetClient({
      host: '127.0.0.1', portCoordinatrice: co.port, machine: 'coord-vscode',
      jetonMachine: JETON, useTls: false
    });
    const mission = new MissionClient(async () => client);
    const res = await mission.openMission(REQUETE_OUVERTURE);
    assert.ok(res.ok, res.error);
    assert.strictEqual(res.status, 'SUCCEEDED');
    assert.ok(res.missionId?.startsWith('M-TEST-'));
    const etat = await mission.consulterEtat(res.requestId as string);
    assert.strictEqual(etat?.status, 'SUCCEEDED');
  } finally {
    co.fermer();
    ce.fermer();
  }
}

export async function testOuvertureMissionRejetee(): Promise<void> {
  const ce = await demarrerConnecteur('coalesce');
  const co = await demarrerCoordinatrice('coalesce', ce.port);
  try {
    const client = new NetClient({
      host: '127.0.0.1', portCoordinatrice: co.port, machine: 'coord-vscode',
      jetonMachine: JETON, useTls: false
    });
    const r = await demandeBrute(client, randomUUID(), 'mission.refusee', REQUETE_OUVERTURE);
    assert.strictEqual(r.recu.status, 'REJECTED');
    assert.strictEqual(r.recu.code, 'DROITS_INSUFFISANTS');
    assert.strictEqual(r.retour, undefined);
  } finally {
    co.fermer();
    ce.fermer();
  }
}

export async function testRejeuIdempotentEtConflit(): Promise<void> {
  const registre: RegistreMock = {};
  const ce = await demarrerConnecteur('coalesce', { registre });
  const co = await demarrerCoordinatrice('coalesce', ce.port);
  try {
    const client = new NetClient({
      host: '127.0.0.1', portCoordinatrice: co.port, machine: 'coord-vscode',
      jetonMachine: JETON, useTls: false
    });
    const requestId = randomUUID();
    const premier = await demandeBrute(client, requestId, OPERATION_MISSION_OPEN, REQUETE_OUVERTURE);
    assert.strictEqual(premier.recu.status, 'ACCEPTED');
    assert.strictEqual(premier.retour?.payload.status, 'SUCCEEDED');
    const conflit = await demandeBrute(client, requestId, OPERATION_MISSION_OPEN, { ...REQUETE_OUVERTURE, title: 'Autre' });
    assert.strictEqual(conflit.retour?.opcode, OP_ECHEC);
    assert.strictEqual(conflit.retour?.payload.code, CODE_CONFLIT_APPEL);
    const rejoue = await demandeBrute(client, requestId, OPERATION_MISSION_OPEN, REQUETE_OUVERTURE);
    assert.strictEqual(rejoue.retour?.payload.status, 'SUCCEEDED');
    assert.strictEqual(rejoue.retour?.payload.request_id, requestId);
  } finally {
    co.fermer();
    ce.fermer();
  }
}

export async function testResultatInconnuResolParConsultation(): Promise<void> {
  const registre: RegistreMock = {};
  const ce = await demarrerConnecteur('coalesce', { registre, couperApresRecu: true });
  const co = await demarrerCoordinatrice('coalesce', ce.port);
  try {
    const client = new NetClient({
      host: '127.0.0.1', portCoordinatrice: co.port, machine: 'coord-vscode',
      jetonMachine: JETON, useTls: false
    });
    const mission = new MissionClient(async () => client);
    const res = await mission.openMission(REQUETE_OUVERTURE);
    assert.ok(res.indetermine);
    assert.strictEqual(res.status, 'SUCCEEDED');
    assert.ok(res.ok);
  } finally {
    co.fermer();
    ce.fermer();
  }
}

export async function testCoupureAvantRecuResultatInconnu(): Promise<void> {
  const registre: RegistreMock = {};
  const ce = await demarrerConnecteur('coalesce', { registre, couperSansRecu: true });
  const co = await demarrerCoordinatrice('coalesce', ce.port);
  try {
    const client = new NetClient({
      host: '127.0.0.1', portCoordinatrice: co.port, machine: 'coord-vscode',
      jetonMachine: JETON, useTls: false
    });
    const mission = new MissionClient(async () => client);
    const res = await mission.openMission(REQUETE_OUVERTURE);
    assert.ok(res.requestId, 'requestId conservé après coupure avant le reçu');
    assert.ok(res.indetermine);
    assert.strictEqual(res.status, 'UNKNOWN');
    assert.strictEqual(res.code, 'RESULTAT_INCONNU');
    assert.ok(!res.ok);
  } finally {
    co.fermer();
    ce.fermer();
  }
}

export async function testConsultationRepriseEchouee(): Promise<void> {
  const registre: RegistreMock = {};
  const ce = await demarrerConnecteur('coalesce', { registre, couperSansRecu: true, couperTout: true });
  const co = await demarrerCoordinatrice('coalesce', ce.port);
  try {
    const client = new NetClient({
      host: '127.0.0.1', portCoordinatrice: co.port, machine: 'coord-vscode',
      jetonMachine: JETON, useTls: false
    });
    const mission = new MissionClient(async () => client);
    const res = await mission.openMission(REQUETE_OUVERTURE);
    assert.ok(res.requestId, 'requestId conservé même si la consultation de reprise échoue');
    assert.ok(res.indetermine);
    assert.strictEqual(res.status, 'UNKNOWN');
    assert.strictEqual(res.code, 'CONSULTATION_INDISPONIBLE');
    assert.ok(!res.ok);
  } finally {
    co.fermer();
    ce.fermer();
  }
}

export async function testOpcodeRetourVerifieAvantInterpretation(): Promise<void> {
  const registre: RegistreMock = {};
  const ce = await demarrerConnecteur('coalesce', { registre, retourOpcodeInattendu: true });
  const co = await demarrerCoordinatrice('coalesce', ce.port);
  try {
    const client = new NetClient({
      host: '127.0.0.1', portCoordinatrice: co.port, machine: 'coord-vscode',
      jetonMachine: JETON, useTls: false
    });
    const mission = new MissionClient(async () => client);
    const res = await mission.openMission(REQUETE_OUVERTURE);
    assert.ok(!res.ok);
    assert.ok(res.requestId);
    assert.strictEqual(res.status, 'FAILED');
    assert.match(res.error ?? '', /opcode/);
  } finally {
    co.fermer();
    ce.fermer();
  }
}

export async function testConsultationEtatVerifieOpcodeInfo(): Promise<void> {
  const ce = await demarrerConnecteur('coalesce', { etatOpcodeInattendu: true });
  const co = await demarrerCoordinatrice('coalesce', ce.port);
  try {
    const client = new NetClient({
      host: '127.0.0.1', portCoordinatrice: co.port, machine: 'coord-vscode',
      jetonMachine: JETON, useTls: false
    });
    const mission = new MissionClient(async () => client);
    await assert.rejects(
      () => mission.consulterEtat(randomUUID()),
      /opcode 0x1 inattendu/
    );
  } finally {
    co.fermer();
    ce.fermer();
  }
}

export async function testTrameSourceInvalideRejetee(): Promise<void> {
  const ce = await demarrerConnecteur('coalesce', { sourceInvalide: true });
  const co = await demarrerCoordinatrice('coalesce', ce.port);
  try {
    const client = new NetClient({
      host: '127.0.0.1', portCoordinatrice: co.port, machine: 'coord-vscode',
      jetonMachine: JETON, useTls: false
    });
    const mission = new MissionClient(async () => client);
    await assert.rejects(() => mission.refresh(), /enveloppe de réponse invalide/);
  } finally {
    co.fermer();
    ce.fermer();
  }
}
