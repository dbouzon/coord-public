import * as assert from 'node:assert';
import * as http from 'node:http';
import { A0Client } from '../src/gateway/a0';

interface ServeurA0 {
  port: number;
  fermer: () => void;
  vu: string[];
}

function demarrerA0(opts?: { redirect?: boolean }): Promise<ServeurA0> {
  const vu: string[] = [];
  const srv = http.createServer((req, rep) => {
    vu.push(req.url ?? '');
    rep.setHeader('content-type', 'application/json');
    if (opts?.redirect && req.url === '/.well-known/coord.json') {
      rep.writeHead(302, { location: '/api/client/v1/missions' });
      rep.end();
      return;
    }
    if (req.url === '/.well-known/coord.json') {
      rep.end(JSON.stringify({ contract_version: '1', api_base: '/api/client/v1', capabilities: ['missions', 'budget', 'budget_flux'] }));
      return;
    }
    if (req.url === '/api/client/v1/missions') {
      rep.end(JSON.stringify({ items: [{ mission_id: '#246', status: 'OUVERTE', arret: false, type_mission: 'M-COORD-VSCODE-01' }], next_cursor: 'c2' }));
      return;
    }
    if (req.url === '/api/client/v1/missions?curseur=c2') {
      rep.end(JSON.stringify({ items: [{ mission_id: '#247', status: 'TERMINEE', arret: false, type_mission: 'M-DEMO' }], next_cursor: null }));
      return;
    }
    if (req.url === '/api/client/v1/missions/%23246') {
      rep.end(JSON.stringify({
        mission_id: '#246', status: 'OUVERTE', arret: false, type_mission: 'M-COORD-VSCODE-01',
        role: 'lecteur-client', empreinte: 'sha256:abc', budget: { scope: 'mission' },
        preuves: [{ type: 'DECISION' }], truncated: false
      }));
      return;
    }
    rep.statusCode = 404;
    rep.end(JSON.stringify({ code: 'NON_TROUVE' }));
  });
  return new Promise((resolve) => {
    srv.listen(0, '127.0.0.1', () => {
      resolve({ port: (srv.address() as import('node:net').AddressInfo).port, fermer: () => srv.close(), vu });
    });
  });
}

export async function testA0DecouverteEtMissionsPaginees(): Promise<void> {
  const srv = await demarrerA0();
  try {
    const client = new A0Client({ host: '127.0.0.1', port: srv.port, useTls: false });
    const missions = await client.missions();
    assert.strictEqual(missions.length, 2);
    assert.strictEqual(missions[0].mission_id, '#246');
    assert.strictEqual(missions[1].mission_id, '#247');
    assert.ok(srv.vu.includes('/api/client/v1/missions?curseur=c2'));
  } finally {
    srv.fermer();
  }
}

export async function testA0DetailMission(): Promise<void> {
  const srv = await demarrerA0();
  try {
    const client = new A0Client({ host: '127.0.0.1', port: srv.port, useTls: false });
    const d = await client.detailMission('#246');
    assert.strictEqual(d.role, 'lecteur-client');
    assert.strictEqual(d.empreinte, 'sha256:abc');
    assert.deepStrictEqual(d.preuves, [{ type: 'DECISION' }]);
  } finally {
    srv.fermer();
  }
}

export async function testA0RefuseIdInvalideEtErreur404(): Promise<void> {
  const srv = await demarrerA0();
  try {
    const client = new A0Client({ host: '127.0.0.1', port: srv.port, useTls: false });
    await assert.rejects(() => client.detailMission('../etc/passwd'), /identifiant/);
    await assert.rejects(() => client.detailMission('#999'), /HTTP 404/);
  } finally {
    srv.fermer();
  }
}

export async function testA0RefuseRedirection(): Promise<void> {
  const srv = await demarrerA0({ redirect: true });
  try {
    const client = new A0Client({ host: '127.0.0.1', port: srv.port, useTls: false });
    await assert.rejects(() => client.decouvrir(), /redirection/);
  } finally {
    srv.fermer();
  }
}

function demarrerA0Boucle(opts?: { curseurFixe?: boolean }): Promise<ServeurA0> {
  const vu: string[] = [];
  const srv = http.createServer((req, rep) => {
    vu.push(req.url ?? '');
    rep.setHeader('content-type', 'application/json');
    if (req.url === '/.well-known/coord.json') {
      rep.end(JSON.stringify({ contract_version: '1', api_base: '/api/client/v1', capabilities: ['missions'] }));
      return;
    }
    if (req.url?.startsWith('/api/client/v1/missions')) {
      const curseur = opts?.curseurFixe ? 'c1' : 'c' + (vu.length + 1);
      rep.end(JSON.stringify({ items: [{ mission_id: '#' + vu.length, status: 'OUVERTE', arret: false, type_mission: 'T' }], next_cursor: curseur }));
      return;
    }
    rep.statusCode = 404;
    rep.end('{}');
  });
  return new Promise((resolve) => {
    srv.listen(0, '127.0.0.1', () => {
      resolve({ port: (srv.address() as import('node:net').AddressInfo).port, fermer: () => srv.close(), vu });
    });
  });
}

export async function testA0PaginationTronqueeSignalee(): Promise<void> {
  const srv = await demarrerA0Boucle();
  try {
    const client = new A0Client({ host: '127.0.0.1', port: srv.port, useTls: false, pagesMax: 3 });
    const r = await client.missionsAvecTroncature();
    assert.strictEqual(r.items.length, 3);
    assert.strictEqual(r.tronquee, true);
  } finally {
    srv.fermer();
  }
}

export async function testA0CurseurRepeteRefuse(): Promise<void> {
  const srv = await demarrerA0Boucle({ curseurFixe: true });
  try {
    const client = new A0Client({ host: '127.0.0.1', port: srv.port, useTls: false, pagesMax: 10 });
    await assert.rejects(() => client.missionsAvecTroncature(), /curseur répété/);
  } finally {
    srv.fermer();
  }
}
