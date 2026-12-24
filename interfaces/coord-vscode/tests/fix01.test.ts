import * as assert from 'node:assert';
import * as http from 'node:http';
import Module = require('node:module');

interface FauxVscode {
  handlers: Array<(e: unknown) => void>;
  configValues: Record<string, unknown>;
  warnings: string[];
  answer: string | undefined;
  vscode: unknown;
}

function fabriquerFauxVscode(configInitiales: Record<string, unknown>, answer: string | undefined): FauxVscode {
  const f: FauxVscode = {
    handlers: [],
    configValues: { ...configInitiales },
    warnings: [],
    answer,
    vscode: undefined
  };
  f.vscode = {
    workspace: {
      onDidChangeConfiguration: (h: (e: unknown) => void) => {
        f.handlers.push(h);
        return { dispose(): void { /* noop */ } };
      },
      getConfiguration: (section: string) => ({
        inspect: (key: string) => {
          const v = f.configValues[`${section}.${key}`];
          return v === undefined ? undefined : { globalValue: v };
        }
      })
    },
    window: {
      showWarningMessage: async (m: string) => {
        f.warnings.push(m);
        return f.answer;
      },
      showErrorMessage: async () => undefined,
      showInformationMessage: async () => undefined
    }
  };
  return f;
}

async function avecVscodeSimule<T>(vscodeSimule: unknown, fn: () => Promise<T>): Promise<T> {
  const m = Module as unknown as { _load: (request: string, ...rest: unknown[]) => unknown };
  const original = m._load;
  m._load = function (this: unknown, request: string, ...rest: unknown[]): unknown {
    if (request === 'vscode') {
      return vscodeSimule;
    }
    return original.call(this, request, ...rest);
  };
  try {
    for (const mod of ['../src/host/session', '../src/host/config', '../src/host/secrets']) {
      delete require.cache[require.resolve(mod)];
    }
    return await fn();
  } finally {
    m._load = original;
    for (const mod of ['../src/host/session', '../src/host/config', '../src/host/secrets']) {
      delete require.cache[require.resolve(mod)];
    }
  }
}

function memGlobalState(initiales?: Record<string, unknown>): { get: (k: string) => unknown; update: (k: string, v: unknown) => Promise<void> } {
  const m = new Map<string, unknown>(Object.entries(initiales ?? {}));
  return {
    get: (k: string) => m.get(k),
    update: (k: string, v: unknown) => {
      m.set(k, v);
      return Promise.resolve();
    }
  };
}

function memSecrets(initiales?: Record<string, string>): { get: (k: string) => Promise<string | undefined>; store: (k: string, v: string) => Promise<void>; delete: (k: string) => Promise<void>; _m: Map<string, string> } {
  const m = new Map<string, string>(Object.entries(initiales ?? {}));
  return {
    _m: m,
    get: (k: string) => Promise.resolve(m.get(k)),
    store: (k: string, v: string) => {
      m.set(k, v);
      return Promise.resolve();
    },
    delete: (k: string) => {
      m.delete(k);
      return Promise.resolve();
    }
  };
}

const CFG_A = { address: 'a.example', port: 7700, gatewayPort: 8090, tlsName: '', trustFingerprint: '' };
const CFG_B = { address: 'b.example', port: 7700, gatewayPort: 8090, tlsName: '', trustFingerprint: '' };
const CFG_C = { address: 'c.example', port: 7701, gatewayPort: 8090, tlsName: '', trustFingerprint: '' };

function configValuesDe(cfg: { address: string; port: number; gatewayPort: number }): Record<string, unknown> {
  return {
    'coord.server.address': cfg.address,
    'coord.server.port': cfg.port,
    'coord.server.gatewayPort': cfg.gatewayPort,
    'coord.server.tlsName': '',
    'coord.server.trustFingerprint': ''
  };
}

async function attendreJusqua(cond: () => boolean, delaiMs = 3000): Promise<void> {
  const debut = Date.now();
  while (!cond()) {
    if (Date.now() - debut > delaiMs) {
      throw new Error('condition non atteinte dans le délai');
    }
    await new Promise((r) => setImmediate(r));
  }
}

async function sessionAvecChangement(f: FauxVscode, secretsInitiales: Record<string, string>, heldKey: string | null) {
  return avecVscodeSimule(f.vscode, async () => {
    const { ServerSession } = require('../src/host/session') as typeof import('../src/host/session');
    const { SecretStore } = require('../src/host/secrets') as typeof import('../src/host/secrets');
    const { secretKeyForIdentity } = require('../src/host/identity') as typeof import('../src/host/identity');
    const storage = memSecrets(secretsInitiales);
    const globalState = memGlobalState(heldKey ? { 'coord.heldSecretKey': heldKey } : {});
    const session = new ServerSession(
      { globalState, secrets: storage } as never,
      new SecretStore(storage as never),
      CFG_A as never
    );
    f.configValues = configValuesDe(CFG_B);
    for (const h of f.handlers) {
      h({ affectsConfiguration: (s: string) => s === 'coord.server' });
    }
    const cleA = secretKeyForIdentity(CFG_A as never);
    const cleB = secretKeyForIdentity(CFG_B as never);
    await attendreJusqua(() => session.getSecretKey() === cleB);
    return { session, storage, cleA, cleB };
  });
}

export async function testSessionDestinationDejaSecretConserveLesDeux(): Promise<void> {
  const { secretKeyForIdentity } = await import('../src/host/identity');
  const cleA = secretKeyForIdentity(CFG_A as never);
  const cleB = secretKeyForIdentity(CFG_B as never);
  const f = fabriquerFauxVscode(configValuesDe(CFG_A), 'Transférer');
  const { storage } = await sessionAvecChangement(f, { [cleA]: 'secretA', [cleB]: 'secretB' }, cleA);
  assert.deepStrictEqual(f.warnings, [], 'aucune proposition de transfert si la destination a déjà un secret');
  assert.strictEqual(storage._m.get(cleA), 'secretA', 'secret de l’ancienne identité préservé');
  assert.strictEqual(storage._m.get(cleB), 'secretB', 'secret de la destination conservé');
}

export async function testSessionTransfertVersDestinationVide(): Promise<void> {
  const { secretKeyForIdentity } = await import('../src/host/identity');
  const cleA = secretKeyForIdentity(CFG_A as never);
  const cleB = secretKeyForIdentity(CFG_B as never);
  const f = fabriquerFauxVscode(configValuesDe(CFG_A), 'Transférer');
  const { storage } = await sessionAvecChangement(f, { [cleA]: 'secretA' }, cleA);
  assert.strictEqual(f.warnings.length, 1);
  assert.strictEqual(storage._m.get(cleB), 'secretA', 'secret transféré vers la destination vide');
  assert.strictEqual(storage._m.get(cleA), undefined, 'ancienne clé supprimée après transfert');
}

export async function testSessionAnnulationConserveLesDeux(): Promise<void> {
  const { secretKeyForIdentity } = await import('../src/host/identity');
  const cleA = secretKeyForIdentity(CFG_A as never);
  const cleB = secretKeyForIdentity(CFG_B as never);
  const f = fabriquerFauxVscode(configValuesDe(CFG_A), 'Ne pas transférer');
  const { storage } = await sessionAvecChangement(f, { [cleA]: 'secretA' }, cleA);
  assert.strictEqual(storage._m.get(cleA), 'secretA');
  assert.strictEqual(storage._m.get(cleB), undefined);
}

export async function testSessionChangementPendantConfirmationObsolete(): Promise<void> {
  const { secretKeyForIdentity } = await import('../src/host/identity');
  const cleA = secretKeyForIdentity(CFG_A as never);
  const cleB = secretKeyForIdentity(CFG_B as never);
  const cleC = secretKeyForIdentity(CFG_C as never);
  const f = fabriquerFauxVscode(configValuesDe(CFG_A), 'Transférer');
  const promise = sessionAvecChangement(f, { [cleA]: 'secretA' }, cleA);
  // Pendant la confirmation modale, la configuration change encore (B -> C).
  const originalPush = f.warnings.push.bind(f.warnings);
  f.warnings.push = (m: string) => {
    f.configValues = configValuesDe(CFG_C);
    return originalPush(m);
  };
  const { storage } = await promise;
  assert.ok(f.warnings.some((m) => m.includes('obsolète')), 'avertissement d’obsolescence attendu');
  assert.strictEqual(storage._m.get(cleB), undefined, 'aucun transfert vers B');
  assert.strictEqual(storage._m.get(cleC), undefined);
  assert.strictEqual(storage._m.get(cleA), 'secretA', 'secret source préservé');
}

// --- Contrôleur : séparation appel métier / consultation, détails A0 ---

interface FauxClient {
  refresh: () => Promise<unknown>;
  openMission: (req: unknown) => Promise<unknown>;
}

async function avecController(opts: {
  refreshResult?: unknown;
  openResult?: unknown;
  missions?: unknown[];
  tronquee?: boolean;
  detailsEnEchec?: string[];
  listeEnPanne?: boolean;
}): Promise<{ controller: import('../src/mission/controller').MissionController; state: import('../src/mission/state').MissionState }> {
  const { MissionController } = await import('../src/mission/controller');
  const { MissionState } = await import('../src/mission/state');
  const client: FauxClient = {
    refresh: async () => opts.refreshResult ?? { ok: true },
    openMission: async () => opts.openResult ?? { ok: true, status: 'SUCCEEDED', missionId: 'M-1', requestId: 'rid-1' }
  };
  const a0 = {
    missionsAvecTroncature: async () => {
      if (opts.listeEnPanne) {
        throw new Error('panne liste');
      }
      return { items: opts.missions ?? [], tronquee: opts.tronquee ?? false };
    },
    detailMission: async (id: string) => {
      if ((opts.detailsEnEchec ?? []).includes(id)) {
        throw new Error('détail en panne');
      }
      return { mission_id: id, status: 'OUVERTE', arret: false, type_mission: 'T', role: 'lecteur', empreinte: 'sha256:x', budget: {}, preuves: [{ type: 'DECISION' }], truncated: true };
    }
  };
  const state = new MissionState();
  const controller = new MissionController(client as never, () => a0 as never, state);
  return { controller, state };
}

const REQ_OUVERTURE = { title: 't', objective: 'o', project: 'p', version: '1.0.0', participants: ['a', 'b'] };

export async function testRefreshNeRemplacePasDernierAppelMetier(): Promise<void> {
  const { controller, state } = await avecController({
    refreshResult: { ok: true, requete: 'req-consultation-1', carte: { version: '0.46', machine: 'm', revision: 1, connecteurs: [] } }
  });
  await controller.openMission(REQ_OUVERTURE as never);
  await controller.refresh();
  const appel = state.getDernierAppel();
  assert.ok(appel, 'dernier appel métier conservé après refresh');
  assert.strictEqual(appel!.requestId, 'rid-1');
  assert.strictEqual(appel!.operation, 'mission.open');
  assert.deepStrictEqual(appel!.params, REQ_OUVERTURE);
  const consultation = state.getConsultation();
  assert.ok(consultation, 'consultation suivie séparément');
  assert.strictEqual(consultation!.requete, 'req-consultation-1');
}

export async function testDetailEnPanneIsoleEtListeConservee(): Promise<void> {
  const missions = [
    { mission_id: '#1', status: 'OUVERTE', arret: false, type_mission: 'A' },
    { mission_id: '#2', status: 'OUVERTE', arret: false, type_mission: 'B' }
  ];
  const { controller, state } = await avecController({ missions, detailsEnEchec: ['#2'] });
  await controller.refresh();
  assert.strictEqual(state.getMissions().length, 2, 'liste conservée malgré un détail en panne');
  assert.deepStrictEqual(state.getDetailsEnEchec(), ['#2']);
  assert.ok(state.getDetailMission('#1'), 'détail sain chargé');
  assert.strictEqual(state.getDetailMission('#2'), undefined);
  assert.strictEqual(state.getA0Atteignable(), true);
}

export async function testPanneListeDistincteDeListeVide(): Promise<void> {
  const { controller, state } = await avecController({ listeEnPanne: true });
  await controller.refresh();
  assert.deepStrictEqual(state.getMissions(), []);
  assert.strictEqual(state.getA0Atteignable(), false, 'panne de liste signalée');
  assert.strictEqual(state.getHistoryIncomplete(), true);

  const { controller: c2, state: s2 } = await avecController({ missions: [] });
  await c2.refresh();
  assert.deepStrictEqual(s2.getMissions(), [], 'liste réellement vide');
  assert.strictEqual(s2.getA0Atteignable(), true, 'pas de panne : A0 atteignable');
  assert.strictEqual(s2.getHistoryIncomplete(), false, 'liste vide ≠ historique incomplet');
}

export async function testDetailAuDelaDes20ChargementALaDemande(): Promise<void> {
  const missions = Array.from({ length: 25 }, (_, i) => ({ mission_id: `#${i + 1}`, status: 'OUVERTE', arret: false, type_mission: 'T' }));
  const { controller, state } = await avecController({ missions });
  await controller.refresh();
  assert.strictEqual(state.getDetailMission('#25'), undefined, 'hors des 20 préchargés : non chargé au refresh');
  const d = await controller.assurerDetail('#25');
  assert.strictEqual(d.id, '#25', 'chargé à la demande via A0');
  assert.strictEqual(state.getDetailMission('#25')?.id, '#25', 'mis en cache');
}

export async function testTroncatureIndiqueeMemeAvecPreuves(): Promise<void> {
  const { controller } = await avecController({
    missions: [{ mission_id: '#1', status: 'OUVERTE', arret: false, type_mission: 'T' }]
  });
  await controller.refresh();
  const arbre = controller.tree();
  const sectionMissions = arbre.children!.find((c) => c.label.startsWith('Missions'))!;
  const mission = sectionMissions.children![0];
  const preuves = mission.children!.find((c) => c.label === 'preuves')!;
  assert.ok((preuves.description ?? '').includes('tronquées'), 'indication de troncature conservée avec preuves présentes');
}

// --- A0 : plafond de taille ---

export async function testA0ReponseTropVolumineuseRefusee(): Promise<void> {
  const { A0Client } = await import('../src/gateway/a0');
  const srv = http.createServer((req, rep) => {
    rep.writeHead(200, { 'content-type': 'application/json' });
    rep.end(Buffer.alloc(2 * 1024 * 1024, 0x61));
  });
  await new Promise<void>((resolve) => srv.listen(0, '127.0.0.1', resolve));
  try {
    const port = (srv.address() as import('node:net').AddressInfo).port;
    const client = new A0Client({ host: '127.0.0.1', port, useTls: false });
    await assert.rejects(() => client.decouvrir(), /trop volumineuse|aborted|ECONNRESET/i);
  } finally {
    srv.close();
  }
}

// --- Corrections A_CORRIGER PR #254 ---

export async function testA0PinningRequisSiTls(): Promise<void> {
  const { A0Client } = await import('../src/gateway/a0');
  assert.throws(
    () => new A0Client({ host: 'coord.example.com', port: 8090, useTls: true, serverName: 'coord.example.com', trustFingerprint: '' }),
    /fingerprint/i
  );
  const ok = new A0Client({ host: 'coord.example.com', port: 8090, useTls: true, serverName: 'coord.example.com', trustFingerprint: 'aa:bb' });
  assert.ok(ok, 'pinning renseigné : construction acceptée');
}

export async function testDetailPerimeInvalidAuRefresh(): Promise<void> {
  const { MissionController } = await import('../src/mission/controller');
  const { MissionState } = await import('../src/mission/state');
  const missions = Array.from({ length: 25 }, (_, i) => ({ mission_id: `#${i + 1}`, status: 'OUVERTE', arret: false, type_mission: 'T' }));
  let version = 1;
  const a0 = {
    missionsAvecTroncature: async () => ({ items: missions, tronquee: false }),
    detailMission: async (id: string) => ({ mission_id: id, status: `V${version}`, arret: false, type_mission: 'T', role: 'lecteur', empreinte: 'sha256:x', budget: {}, preuves: [], truncated: false })
  };
  const client = { refresh: async () => ({ ok: true }), openMission: async () => ({ ok: true, status: 'SUCCEEDED', missionId: 'M-1', requestId: 'rid-1' }) };
  const state = new MissionState();
  const controller = new MissionController(client as never, () => a0 as never, state);
  await controller.refresh();
  const d1 = await controller.assurerDetail('#25');
  assert.strictEqual(d1.status, 'V1', 'détail chargé à la demande (hors des 20)');
  version = 2;
  await controller.refresh();
  const d2 = await controller.assurerDetail('#25');
  assert.strictEqual(d2.status, 'V2', 'cache invalidé au refresh : état périmé impossible');
}

export async function testConsulterEtatRequeteIdReel(): Promise<void> {
  const { MissionController } = await import('../src/mission/controller');
  const { MissionState } = await import('../src/mission/state');
  const appelsRefresh: Array<string | undefined> = [];
  const client = {
    refresh: async (rid?: string) => {
      appelsRefresh.push(rid);
      return { ok: true, requete: rid, recu: { status: 'SUCCEEDED' }, etat: { status: 'SUCCEEDED' } };
    },
    openMission: async () => ({ ok: true, status: 'SUCCEEDED', missionId: 'M-1', requestId: 'rid-metier-1' })
  };
  const a0 = { missionsAvecTroncature: async () => ({ items: [], tronquee: false }), detailMission: async () => { throw new Error('inutile'); } };
  const state = new MissionState();
  const controller = new MissionController(client as never, () => a0 as never, state);
  await controller.openMission(REQ_OUVERTURE as never);
  await controller.consulterEtat();
  assert.deepStrictEqual(appelsRefresh, ['rid-metier-1'], 'consultation du véritable request_id de l’appel métier');
  assert.strictEqual(state.getConsultation()?.requete, 'rid-metier-1');
  assert.strictEqual(state.getDernierAppel()?.requestId, 'rid-metier-1', 'dernier appel métier intact');
  await controller.consulterEtat('rid-explicite');
  assert.deepStrictEqual(appelsRefresh, ['rid-metier-1', 'rid-explicite'], 'request_id explicite accepté');
  assert.strictEqual(state.getConsultation()?.requete, 'rid-explicite');
  assert.strictEqual(state.getDernierAppel()?.requestId, 'rid-metier-1', 'toujours pas de rejeu automatique');
}

export async function testCacheInvalidAussiSiListeEnPanne(): Promise<void> {
  const { MissionController } = await import('../src/mission/controller');
  const { MissionState } = await import('../src/mission/state');
  const missions = [{ mission_id: '#1', status: 'OUVERTE', arret: false, type_mission: 'T' }];
  let version = 1;
  let panne = false;
  const a0 = {
    missionsAvecTroncature: async () => {
      if (panne) {
        throw new Error('liste indisponible');
      }
      return { items: missions, tronquee: false };
    },
    detailMission: async (id: string) => ({ mission_id: id, status: `V${version}`, arret: false, type_mission: 'T', role: 'lecteur', empreinte: 'sha256:x', budget: {}, preuves: [], truncated: false })
  };
  const client = { refresh: async () => ({ ok: true }), openMission: async () => ({ ok: true, status: 'SUCCEEDED', missionId: 'M-1', requestId: 'rid-1' }) };
  const state = new MissionState();
  const controller = new MissionController(client as never, () => a0 as never, state);
  await controller.refresh();
  const d1 = await controller.assurerDetail('#1');
  assert.strictEqual(d1.status, 'V1');
  // Refresh en panne : la liste échoue, le cache doit être purgé.
  panne = true;
  version = 2;
  await controller.refresh().catch(() => undefined);
  assert.strictEqual(state.getDetailMission('#1'), undefined, 'cache purgé même si la liste est en panne');
  // Reconnexion : le détail rechargé reflète V2, jamais l'ancien V1.
  panne = false;
  await controller.refresh();
  const d2 = await controller.assurerDetail('#1');
  assert.strictEqual(d2.status, 'V2', 'état frais après reconnexion, pas de V1 périmé');
}
