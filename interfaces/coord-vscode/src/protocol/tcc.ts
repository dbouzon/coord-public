const CRC32_TABLE = (() => {
  const table = new Uint32Array(256);
  for (let i = 0; i < 256; i++) {
    let c = i;
    for (let k = 0; k < 8; k++) {
      c = c & 1 ? 0xedb88320 ^ (c >>> 1) : c >>> 1;
    }
    table[i] = c >>> 0;
  }
  return table;
})();

export function crc32Ieee(data: Buffer): number {
  let crc = 0xffffffff;
  for (const byte of data) {
    crc = CRC32_TABLE[(crc ^ byte) & 0xff] ^ (crc >>> 8);
  }
  return (crc ^ 0xffffffff) >>> 0;
}

export const TCC_VERSION = 0x01;
export const PROFIL_LANG = 0x01;
export const TAILLE_ENTETE_TCC = 45;
export const TAILLE_SESSION = 16;
export const CHARGE_MAX_TCC = 65486;

export interface TrameTcc {
  sequence: number;
  messageId: bigint;
  sessionId: Buffer;
  sourceId: number;
  destId: number;
  opcode: number;
  format: number;
  payload: Buffer;
}

export function encodeTrameTcc(t: TrameTcc): Buffer {
  if (t.sessionId.length !== TAILLE_SESSION) {
    throw new Error('session_id de 16 octets exigé');
  }
  if (t.payload.length > CHARGE_MAX_TCC) {
    throw new Error('charge > 65 486 octets');
  }
  const out = Buffer.alloc(TAILLE_ENTETE_TCC + t.payload.length + 4);
  out[0] = TCC_VERSION;
  out[1] = PROFIL_LANG;
  out[2] = 0x00;
  out[3] = t.opcode;
  out.writeUInt32BE(t.sequence, 4);
  out.writeBigUInt64BE(t.messageId, 8);
  t.sessionId.copy(out, 16);
  out.writeUInt32BE(t.sourceId, 32);
  out.writeUInt32BE(t.destId, 36);
  out[40] = t.format;
  out.writeUInt32BE(t.payload.length, 41);
  t.payload.copy(out, TAILLE_ENTETE_TCC);
  out.writeUInt32BE(crc32Ieee(out.subarray(0, TAILLE_ENTETE_TCC + t.payload.length)), TAILLE_ENTETE_TCC + t.payload.length);
  return out;
}

export function decodeTrameTcc(raw: Buffer): TrameTcc {
  if (raw.length < TAILLE_ENTETE_TCC + 4) {
    throw new Error('trame trop courte');
  }
  if (raw[0] !== TCC_VERSION || raw[2] !== 0x00) {
    throw new Error('version ou flags invalides');
  }
  const n = raw.readUInt32BE(41);
  if (n > CHARGE_MAX_TCC) {
    throw new Error('PAYLOAD_LENGTH > 65 486');
  }
  if (raw.length !== TAILLE_ENTETE_TCC + n + 4) {
    throw new Error('longueur de trame incohérente');
  }
  const bodyEnd = TAILLE_ENTETE_TCC + n;
  if (crc32Ieee(raw.subarray(0, bodyEnd)) !== raw.readUInt32BE(bodyEnd)) {
    throw new Error('CRC-32 invalide');
  }
  return {
    sequence: raw.readUInt32BE(4),
    messageId: raw.readBigUInt64BE(8),
    sessionId: raw.subarray(16, 32),
    sourceId: raw.readUInt32BE(32),
    destId: raw.readUInt32BE(36),
    opcode: raw[3],
    format: raw[40],
    payload: raw.subarray(TAILLE_ENTETE_TCC, bodyEnd)
  };
}
