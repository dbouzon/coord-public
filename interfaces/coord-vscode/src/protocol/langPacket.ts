import { createHash } from 'node:crypto';

export interface LangPacket {
  id: string;
  lang_version: string;
  tour: number;
  depart: string;
  arrivee: string;
  intention: string;
  horodatage: string;
  empreinte: string;
  payload: string;
}

function normalizePayload(payload: string): string {
  return payload.replace(/\r\n/g, '\n');
}

export function empreinteJcs(packet: Omit<LangPacket, 'horodatage' | 'empreinte' | 'lang_version'> & { payload: string }): string {
  const canonical = JSON.stringify([
    packet.id,
    packet.tour,
    packet.depart,
    packet.arrivee,
    packet.intention,
    normalizePayload(packet.payload)
  ]);
  return 'sha256-jcs:' + createHash('sha256').update(canonical, 'utf8').digest('hex');
}

export function buildPacket(input: Omit<LangPacket, 'empreinte' | 'horodatage'> & { horodatage?: string }): LangPacket {
  const payload = normalizePayload(input.payload);
  const packet: LangPacket = {
    id: input.id,
    lang_version: input.lang_version,
    tour: input.tour,
    depart: input.depart,
    arrivee: input.arrivee,
    intention: input.intention,
    horodatage: input.horodatage ?? new Date().toISOString(),
    empreinte: '',
    payload
  };
  packet.empreinte = empreinteJcs(packet);
  return packet;
}
