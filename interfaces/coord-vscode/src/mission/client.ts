import { randomUUID } from 'node:crypto';
import { buildPacket } from '../protocol/langPacket';
import {
  ADRESSE_TOUR,
  ChargeAppel,
  ChargeEtatAppel,
  ChargeErreurAppel,
  ChargeResultatAppel,
  ConsultationResult,
  MissionOperationResult,
  MissionOperationStatus,
  OpenMissionRequest,
  RecuAdmission,
  STATUT_ACCEPTE,
  STATUT_INCONNU,
  STATUT_REJETE,
  STATUT_REUSSI,
  TYPE_ADMISSION_V1,
  TYPE_CALL_ERROR_V1,
  TYPE_CALL_RESULT_V1,
  TYPE_CALL_STATE_V1,
  TYPE_CALL_V1,
  OPERATION_MISSION_OPEN
} from '../protocol/types';
import { NetClient, OP_CONTRIBUTION, OP_DEMANDE, OP_ECHEC, OP_INFO, SessionTcc } from '../transport/netClient';
import type { TrameTcc } from '../protocol/tcc';

const DEPART_CLIENT = 'coord-vscode@vscode';
const LANG_VERSION = '0.6';
const DELAI_APPEL_MS = 30000;

export type FabriqueNet = () => Promise<NetClient>;

export class MissionClient {
  constructor(private readonly fabrique: FabriqueNet) {}

  private async avecSession<T>(fn: (session: SessionTcc, carte: ConsultationResult['carte']) => Promise<T>): Promise<{ carte: ConsultationResult['carte']; resultat: T }> {
    const net = await this.fabrique();
    const carte = await net.demanderCarte();
    const coordinatrice = carte.connecteurs.find((c) => c.type === 'coordinatrice') ?? carte.connecteurs[0];
    if (!coordinatrice) {
      throw new Error('aucun connecteur dans la carte');
    }
    const session = await net.connecter(coordinatrice);
    try {
      return { carte, resultat: await fn(session, carte) };
    } finally {
      session.close();
    }
  }

  private async echangerInfo(session: SessionTcc, requete: string, charge: object): Promise<{ recu: RecuAdmission; trameRetour?: TrameTcc }> {
    const paquet = buildPacket({
      id: randomUUID(),
      lang_version: LANG_VERSION,
      tour: 0,
      depart: DEPART_CLIENT,
      arrivee: ADRESSE_TOUR,
      intention: 'INFO',
      payload: JSON.stringify(charge)
    });
    const trameRecu = await session.echanger(OP_INFO, Buffer.from(JSON.stringify(paquet), 'utf8'));
    const recu = JSON.parse(trameRecu.payload.toString('utf8')) as RecuAdmission;
    if (recu.type !== TYPE_ADMISSION_V1 || recu.packet_id !== paquet.id || recu.packet_fingerprint !== paquet.empreinte) {
      throw new Error('reçu d’admission non corrélé au paquet émis');
    }
    let trameRetour: TrameTcc | undefined;
    if (recu.status === STATUT_ACCEPTE) {
      trameRetour = await session.lireTrame();
    }
    return { recu, trameRetour };
  }

  async refresh(requestId?: string): Promise<ConsultationResult> {
    const requete = requestId ?? randomUUID();
    const { carte, resultat } = await this.avecSession(async (session) => {
      const { recu, trameRetour } = await this.echangerInfo(session, requete, { type: TYPE_CALL_STATE_V1, request_id: requete, status: '' });
      let etat: ChargeEtatAppel | undefined;
      if (trameRetour) {
        etat = JSON.parse(trameRetour.payload.toString('utf8')) as ChargeEtatAppel;
        if (trameRetour.opcode !== OP_INFO || etat.type !== TYPE_CALL_STATE_V1 || etat.request_id !== requete) {
          throw new Error('trame de consultation d’état invalide');
        }
      }
      return { recu, etat };
    });
    return { ok: true, requete, carte, recu: resultat.recu, etat: resultat.etat };
  }

  async consulterEtat(requestId: string): Promise<ChargeEtatAppel | undefined> {
    const { resultat } = await this.avecSession(async (session) => {
      const { trameRetour } = await this.echangerInfo(session, requestId, { type: TYPE_CALL_STATE_V1, request_id: requestId, status: '' });
      if (!trameRetour) {
        return undefined;
      }
      if (trameRetour.opcode !== OP_INFO) {
        throw new Error(`trame d’état : opcode 0x${trameRetour.opcode.toString(16)} inattendu avant décodage`);
      }
      const etat = JSON.parse(trameRetour.payload.toString('utf8')) as ChargeEtatAppel;
      if (etat.type !== TYPE_CALL_STATE_V1 || etat.request_id !== requestId) {
        throw new Error('trame d’état invalide');
      }
      return etat;
    });
    return resultat;
  }

  private async resoudreInconnu(requestId: string): Promise<MissionOperationResult> {
    try {
      const etat = await this.consulterEtat(requestId);
      const statut = (etat?.status ?? STATUT_INCONNU) as MissionOperationStatus;
      return {
        ok: statut === STATUT_REUSSI,
        status: statut,
        requestId,
        indetermine: true,
        code: statut === STATUT_INCONNU ? 'RESULTAT_INCONNU' : undefined,
        error: statut === STATUT_INCONNU ? 'résultat inconnu après coupure : aucun rejeu, état UNKNOWN' : undefined
      };
    } catch {
      // La consultation de reprise elle-même échoue : requestId conservé,
      // aucun rejeu automatique de la DEMANDE.
      return {
        ok: false,
        status: STATUT_INCONNU,
        requestId,
        indetermine: true,
        code: 'CONSULTATION_INDISPONIBLE',
        error: 'résultat inconnu : la consultation de reprise a échoué, aucun rejeu effectué'
      };
    }
  }

  async openMission(request: OpenMissionRequest): Promise<MissionOperationResult> {
    const requestId = randomUUID();
    const charge: ChargeAppel = {
      type: TYPE_CALL_V1,
      request_id: requestId,
      operation: OPERATION_MISSION_OPEN,
      params: request,
      deadline_at: new Date(Date.now() + DELAI_APPEL_MS).toISOString()
    };
    const paquet = buildPacket({
      id: randomUUID(),
      lang_version: LANG_VERSION,
      tour: 0,
      depart: DEPART_CLIENT,
      arrivee: ADRESSE_TOUR,
      intention: 'DEMANDE',
      payload: JSON.stringify(charge)
    });
    const net = await this.fabrique();
    const carte = await net.demanderCarte();
    const coordinatrice = carte.connecteurs.find((c) => c.type === 'coordinatrice') ?? carte.connecteurs[0];
    if (!coordinatrice) {
      return { ok: false, status: 'FAILED', requestId, error: 'aucun connecteur dans la carte' };
    }
    const session = await net.connecter(coordinatrice);
    try {
      let trameRecu: TrameTcc;
      try {
        trameRecu = await session.echanger(OP_DEMANDE, Buffer.from(JSON.stringify(paquet), 'utf8'));
      } catch {
        // Coupure avant réception du reçu d'admission : le dépôt serveur est
        // indéterminé. requestId conservé, résolution par consultation d'état.
        return await this.resoudreInconnu(requestId);
      }
      const recu = JSON.parse(trameRecu.payload.toString('utf8')) as RecuAdmission;
      if (recu.type !== TYPE_ADMISSION_V1 || recu.packet_id !== paquet.id || recu.packet_fingerprint !== paquet.empreinte) {
        return { ok: false, status: 'FAILED', requestId, error: 'reçu d’admission non corrélé au paquet émis' };
      }
      if (recu.status === STATUT_REJETE) {
        return { ok: false, status: 'REJECTED', requestId, code: recu.code, error: `appel rejeté par le serveur : ${recu.code}` };
      }
      if (recu.status !== STATUT_ACCEPTE) {
        return { ok: false, status: 'FAILED', requestId, code: recu.code, error: `admission inattendue : ${recu.status}` };
      }
      let trameRetour: TrameTcc;
      try {
        trameRetour = await session.lireTrame();
      } catch {
        // Coupure après dépôt et reçu ACCEPTED : issue indéterminée côté client.
        // Aucun renvoi automatique de la DEMANDE ici : résolution par consultation
        // d'état (call.state.v1) sur une nouvelle session, seul rejeu sûr étant
        // identique (même request_id, mêmes params) selon le registre serveur.
        return await this.resoudreInconnu(requestId);
      }
      if (trameRetour.opcode === OP_ECHEC) {
        const erreur = JSON.parse(trameRetour.payload.toString('utf8')) as ChargeErreurAppel;
        if (erreur.type !== TYPE_CALL_ERROR_V1 || erreur.request_id !== requestId) {
          return { ok: false, status: 'FAILED', requestId, error: 'trame d’erreur invalide' };
        }
        return { ok: false, status: 'FAILED', requestId, code: erreur.code, error: `échec serveur : ${erreur.code}` };
      }
      if (trameRetour.opcode !== OP_CONTRIBUTION) {
        return { ok: false, status: 'FAILED', requestId, error: `trame retour : opcode 0x${trameRetour.opcode.toString(16)} inattendu avant interprétation` };
      }
      const resultatAppel = JSON.parse(trameRetour.payload.toString('utf8')) as ChargeResultatAppel;
      if (resultatAppel.type !== TYPE_CALL_RESULT_V1 || resultatAppel.request_id !== requestId) {
        return { ok: false, status: 'FAILED', requestId, error: 'trame de résultat invalide' };
      }
      if (resultatAppel.status !== STATUT_REUSSI) {
        return { ok: false, status: 'FAILED', requestId, code: resultatAppel.status, error: `appel non abouti : ${resultatAppel.status}` };
      }
      const brut = resultatAppel.result as { mission_id?: unknown } | undefined;
      const missionId = brut && typeof brut.mission_id === 'string' ? brut.mission_id : undefined;
      return { ok: true, status: STATUT_REUSSI, requestId, missionId };
    } finally {
      session.close();
    }
  }

  async resumeMission(_missionId: string): Promise<MissionOperationResult> {
    throw new Error('la reprise se fait en lecture seule via la passerelle A0 (contrôleur)');
  }
}
