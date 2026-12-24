import { createHmac } from 'node:crypto';
import { CborValue, cborMap, decodeCborStrict, encodeCbor } from '../protocol/cbor';
import { Carte, CarteConnecteur } from '../protocol/types';
import { CHARGE_MAX_TCC, decodeTrameTcc, encodeTrameTcc, PROFIL_LANG, TAILLE_ENTETE_TCC, TAILLE_SESSION, TrameTcc } from '../protocol/tcc';
import { TransportConnection } from './connection';
import { isLoopback } from './loopback';

export const CNET_V2 = 2;
export const CAP_DECOUVERTE = 'coord.net.discovery.v1';
export const CAP_ADMISSION = 'coord.lang.admission.v1';
export const CIBLE_COORDINATRICE = 'coordinatrice';
export const WIRE_TCC = 'tcc/0.2';
export const ACCORD = 0x06;
export const MAX_PREAMBLE = 1024;
export const MAX_CARTE = 64 * 1024;
export const MAX_CAPS = 8;
export const MAX_CAP_OCTETS = 64;
export const TAILLE_JETON = 32;

export const OP_CONTRIBUTION = 0x01;
export const OP_DEMANDE = 0x03;
export const OP_INFO = 0x04;
export const OP_ECHEC = 0x05;
export const FORMAT_JSON = 0x02;
export const SOURCE_INITIATEUR = 1;
export const SOURCE_CONNECTETTEUR = 2;
export const DESTINATION_PAIR = 0;

const MAGIE_CNET = Buffer.from('CNET', 'ascii');

export type { Carte, CarteConnecteur };

export interface NetClientOptions {
  host: string;
  portCoordinatrice: number;
  machine: string;
  jetonMachine: Buffer;
  useTls: boolean;
  serverName?: string;
  trustFingerprint?: string;
}

export function secretDerive(jetonMachine: Buffer, adresseConnecteur: string): Buffer {
  return createHmac('sha256', jetonMachine).update(adresseConnecteur, 'utf8').digest();
}

export function jetonDepuisSecret(secret: string): Buffer {
  const b64 = Buffer.from(secret, 'base64');
  if (b64.length === TAILLE_JETON && /^[A-Za-z0-9+/]{43}=$/.test(secret)) {
    return b64;
  }
  const utf8 = Buffer.from(secret, 'utf8');
  if (utf8.length === TAILLE_JETON) {
    return utf8;
  }
  throw new Error('jeton de machine invalide : 32 octets exigés');
}

function capsValides(caps: string[]): boolean {
  if (caps.length < 1 || caps.length > MAX_CAPS) {
    return false;
  }
  const vus = new Set<string>();
  for (const c of caps) {
    if (Buffer.byteLength(c, 'utf8') > MAX_CAP_OCTETS || vus.has(c)) {
      return false;
    }
    vus.add(c);
  }
  return true;
}

export function helloCbor(champs: { v: number; machine: string; jeton: Buffer; cible: string; caps: string[] }): Buffer {
  if (champs.jeton.length !== TAILLE_JETON) {
    throw new Error('HELLO v2 : jeton de 32 octets exigé');
  }
  if (!capsValides(champs.caps)) {
    throw new Error('HELLO v2 : caps invalides');
  }
  return encodeCbor(new Map<string, CborValue>([
    ['v', champs.v],
    ['machine', champs.machine],
    ['jeton', champs.jeton],
    ['cible', champs.cible],
    ['caps', champs.caps]
  ]));
}

function preambule(corps: Buffer): Buffer {
  if (corps.length < 1 || corps.length > MAX_PREAMBLE) {
    throw new Error('HELLO v2 : CBOR hors 1..1024 octets');
  }
  const head = Buffer.alloc(6);
  MAGIE_CNET.copy(head, 0);
  head.writeUInt16BE(corps.length, 4);
  return Buffer.concat([head, corps]);
}

function champTexte(m: Map<string, CborValue>, cle: string): string {
  const v = m.get(cle);
  if (typeof v !== 'string') {
    throw new Error(`accord v2 : champ ${cle} absent ou non textuel`);
  }
  return v;
}

function champEntier(m: Map<string, CborValue>, cle: string): number {
  const v = m.get(cle);
  if (typeof v !== 'number') {
    throw new Error(`accord v2 : champ ${cle} absent ou non entier`);
  }
  return v;
}

export interface SessionTcc {
  readonly connecteur: CarteConnecteur;
  readonly sessionId: Buffer;
  echanger(opcode: number, payload: Buffer): Promise<TrameTcc>;
  lireTrame(): Promise<TrameTcc>;
  close(): void;
}

export class NetClient {
  private options: NetClientOptions;

  constructor(options: NetClientOptions) {
    if (!isLoopback(options.host) && !options.useTls) {
      throw new Error('TLS is required outside loopback');
    }
    this.options = options;
  }

  setJetonMachine(jeton: Buffer): void {
    if (jeton.length !== TAILLE_JETON) {
      throw new Error('jeton de machine de 32 octets exigé');
    }
    this.options = { ...this.options, jetonMachine: jeton };
  }

  private verifierJeton(): void {
    if (this.options.jetonMachine.length !== TAILLE_JETON) {
      throw new Error('jeton de machine de 32 octets exigé');
    }
  }

  private async connectRaw(port: number): Promise<TransportConnection> {
    const conn = new TransportConnection();
    conn.setRawMode(true);
    await conn.connect({
      host: this.options.host,
      port,
      useTls: this.options.useTls,
      serverName: this.options.serverName,
      trustFingerprint: this.options.trustFingerprint
    });
    return conn;
  }

  private async lireAccord(conn: TransportConnection): Promise<Map<string, CborValue>> {
    const head = await conn.readRawExact(3);
    if (head[0] !== ACCORD) {
      throw new Error('accord v2 : premier octet != 0x06');
    }
    const n = head.readUInt16BE(1);
    if (n < 1 || n > MAX_PREAMBLE) {
      throw new Error('accord v2 : longueur hors limites');
    }
    const corps = await conn.readRawExact(n);
    return cborMap(decodeCborStrict(corps));
  }

  async demanderCarte(): Promise<Carte> {
    this.verifierJeton();
    const conn = await this.connectRaw(this.options.portCoordinatrice);
    try {
      const hello = helloCbor({
        v: CNET_V2,
        machine: this.options.machine,
        jeton: this.options.jetonMachine,
        cible: CIBLE_COORDINATRICE,
        caps: [CAP_DECOUVERTE]
      });
      conn.sendRaw(preambule(hello));
      const accord = await this.lireAccord(conn);
      if (accord.size !== 2 || champEntier(accord, 'v') !== CNET_V2 || champTexte(accord, 'cap') !== CAP_DECOUVERTE) {
        throw new Error('accord découverte : champs invalides');
      }
      const lenBuf = await conn.readRawExact(4);
      const n = lenBuf.readUInt32BE(0);
      if (n < 1 || n > MAX_CARTE) {
        throw new Error('carte : longueur hors limites');
      }
      const body = await conn.readRawExact(n);
      return JSON.parse(body.toString('utf8')) as Carte;
    } finally {
      conn.close();
    }
  }

  async connecter(connecteur: CarteConnecteur): Promise<SessionTcc> {
    this.verifierJeton();
    const conn = await this.connectRaw(connecteur.port);
    try {
      const secret = secretDerive(this.options.jetonMachine, connecteur.adresse);
      const hello = helloCbor({
        v: CNET_V2,
        machine: this.options.machine,
        jeton: secret,
        cible: connecteur.adresse,
        caps: [CAP_ADMISSION]
      });
      conn.sendRaw(preambule(hello));
      const accord = await this.lireAccord(conn);
      if (accord.size !== 5 ||
        champEntier(accord, 'v') !== CNET_V2 ||
        champTexte(accord, 'wire') !== WIRE_TCC ||
        champEntier(accord, 'profile') !== PROFIL_LANG ||
        champTexte(accord, 'cap') !== CAP_ADMISSION) {
        throw new Error('accord données : champs invalides');
      }
      const sessionId = accord.get('session_id');
      if (!Buffer.isBuffer(sessionId) || sessionId.length !== TAILLE_SESSION || sessionId.every((b) => b === 0)) {
        throw new Error('accord données : session_id invalide');
      }
      return this.nouvelleSession(conn, Buffer.from(sessionId), connecteur);
    } catch (err) {
      conn.close();
      throw err;
    }
  }

  private nouvelleSession(conn: TransportConnection, sessionId: Buffer, connecteur: CarteConnecteur): SessionTcc {
    let seq = 1;
    let msgId = 1n;
    let seqRecu = 1;
    const lireReponse = async (messageIdAttendu: bigint, opcodes: readonly number[]): Promise<TrameTcc> => {
      const head = await conn.readRawExact(TAILLE_ENTETE_TCC);
      const n = head.readUInt32BE(41);
      if (n > CHARGE_MAX_TCC) {
        throw new Error('trame TCC : PAYLOAD_LENGTH > 65 486 avant allocation');
      }
      const rest = await conn.readRawExact(n + 4);
      const recu = decodeTrameTcc(Buffer.concat([head, rest]));
      if (!opcodes.includes(recu.opcode) || recu.sourceId !== SOURCE_CONNECTETTEUR || recu.destId !== DESTINATION_PAIR ||
        recu.messageId !== messageIdAttendu || !recu.sessionId.equals(sessionId) ||
        recu.sequence !== seqRecu || recu.format !== FORMAT_JSON) {
        throw new Error('trame TCC : enveloppe de réponse invalide');
      }
      seqRecu++;
      return recu;
    };
    return {
      connecteur,
      sessionId,
      echanger: async (opcode: number, payload: Buffer): Promise<TrameTcc> => {
        const trame: TrameTcc = {
          sequence: seq,
          messageId: msgId,
          sessionId,
          sourceId: SOURCE_INITIATEUR,
          destId: DESTINATION_PAIR,
          opcode,
          format: FORMAT_JSON,
          payload
        };
        conn.sendRaw(encodeTrameTcc(trame));
        seq++;
        msgId++;
        return lireReponse(trame.messageId, [OP_INFO]);
      },
      lireTrame: (): Promise<TrameTcc> => lireReponse(msgId - 1n, [OP_INFO, OP_CONTRIBUTION, OP_ECHEC]),
      close: (): void => conn.close()
    };
  }
}
