import * as http from 'node:http';
import * as https from 'node:https';
import { createHash } from 'node:crypto';
import { isLoopback } from '../transport/loopback';

export interface A0Options {
  host: string;
  port: number;
  useTls: boolean;
  serverName?: string;
  trustFingerprint?: string;
  pagesMax?: number;
}

export interface WellKnownA0 {
  contract_version: string;
  api_base: string;
  capabilities: string[];
}

export interface MissionA0 {
  mission_id: string;
  status: string;
  arret: boolean;
  type_mission: string;
}

export interface MissionsPageA0 {
  items: MissionA0[];
  next_cursor: string | null;
}

export interface PreuveA0 {
  type: string;
}

export interface DetailMissionA0 extends MissionA0 {
  role: string;
  empreinte: string;
  budget: unknown;
  preuves: PreuveA0[];
  truncated: boolean;
}

const DELAI_MS = 10000;
const PAGINES_MAX = 100;
const TAILLE_MAX_REPONSE = 1024 * 1024;
const ID_MISSION_RE = /^[#A-Za-z0-9._-]{1,128}$/;

function normaliserEmpreinte(valeur: string): string {
  return valeur.replace(/:/g, '').trim().toLowerCase();
}

export class A0Client {
  constructor(private readonly options: A0Options) {
    if (!isLoopback(options.host) && !options.useTls) {
      throw new Error('TLS is required outside loopback');
    }
    if (options.useTls && !options.serverName) {
      throw new Error('TLS server name is required');
    }
    if (options.useTls && !options.trustFingerprint) {
      throw new Error('TLS trust fingerprint (pinning) is required');
    }
  }

  private requete(chemin: string): Promise<{ status: number; body: string }> {
    return new Promise((resolve, reject) => {
      const agentOptions: https.RequestOptions = {
        host: this.options.host,
        port: this.options.port,
        servername: this.options.serverName,
        rejectUnauthorized: true
      };
      const requete = this.options.useTls
        ? https.request({ ...agentOptions, path: chemin, method: 'GET', headers: { 'cache-control': 'no-store', accept: 'application/json' } })
        : http.request({ host: this.options.host, port: this.options.port, path: chemin, method: 'GET', headers: { 'cache-control': 'no-store', accept: 'application/json' } });
      requete.setTimeout(DELAI_MS, () => requete.destroy(new Error('délai dépassé')));
      requete.on('response', (rep) => {
        if (this.options.useTls && this.options.trustFingerprint) {
          const socket = rep.socket as import('node:tls').TLSSocket;
          const cert = socket.getPeerCertificate();
          if (!cert || !cert.raw) {
            requete.destroy(new Error('no peer certificate'));
            return;
          }
          const empreinte = createHash('sha256').update(cert.raw).digest('hex');
          if (empreinte !== normaliserEmpreinte(this.options.trustFingerprint)) {
            requete.destroy(new Error('server certificate fingerprint mismatch'));
            return;
          }
        }
        const status = rep.statusCode ?? 0;
        if (status >= 300 && status < 400) {
          rep.resume();
          reject(new Error(`redirection refusée (${status})`));
          return;
        }
        const morceaux: Buffer[] = [];
        let taille = 0;
        rep.on('data', (c: Buffer) => {
          taille += c.length;
          if (taille > TAILLE_MAX_REPONSE) {
            requete.destroy(new Error('réponse A0 trop volumineuse (> 1 MiB)'));
            return;
          }
          morceaux.push(c);
        });
        rep.on('error', (err: Error) => reject(err));
        rep.on('end', () => resolve({ status, body: Buffer.concat(morceaux).toString('utf8') }));
      });
      requete.on('error', reject);
      requete.end();
    });
  }

  private async getJSON(chemin: string): Promise<unknown> {
    const { status, body } = await this.requete(chemin);
    if (status !== 200) {
      throw new Error(`A0 ${chemin} → HTTP ${status}`);
    }
    return JSON.parse(body);
  }

  async decouvrir(): Promise<WellKnownA0> {
    const d = await this.getJSON('/.well-known/coord.json') as Partial<WellKnownA0>;
    if (d.contract_version !== '1' || d.api_base !== '/api/client/v1' ||
      !Array.isArray(d.capabilities) || !d.capabilities.includes('missions')) {
      throw new Error('contrat A0 invalide');
    }
    return d as WellKnownA0;
  }

  async missionsAvecTroncature(): Promise<{ items: MissionA0[]; tronquee: boolean }> {
    const base = (await this.decouvrir()).api_base;
    const pagesMax = this.options.pagesMax ?? PAGINES_MAX;
    const items: MissionA0[] = [];
    const vus = new Set<string>();
    let curseur: string | null = null;
    for (let page = 0; page < pagesMax; page++) {
      const q = curseur ? `?curseur=${encodeURIComponent(curseur)}` : '';
      const p = await this.getJSON(`${base}/missions${q}`) as Partial<MissionsPageA0>;
      if (!Array.isArray(p.items)) {
        throw new Error('liste de missions invalide');
      }
      items.push(...(p.items as MissionA0[]));
      curseur = p.next_cursor ?? null;
      if (!curseur) {
        return { items, tronquee: false };
      }
      if (vus.has(curseur)) {
        throw new Error('pagination invalide : curseur répété');
      }
      vus.add(curseur);
    }
    // Plafond atteint avec un curseur restant : historique incomplet, jamais
    // fabriqué ni en erreur dure — signalé par l'appelant.
    return { items, tronquee: true };
  }

  async missions(): Promise<MissionA0[]> {
    return (await this.missionsAvecTroncature()).items;
  }

  async detailMission(id: string): Promise<DetailMissionA0> {
    if (!ID_MISSION_RE.test(id)) {
      throw new Error('identifiant de mission invalide');
    }
    const base = (await this.decouvrir()).api_base;
    return await this.getJSON(`${base}/missions/${encodeURIComponent(id)}`) as DetailMissionA0;
  }
}
