import * as assert from 'node:assert';
import { crc8 } from '../src/protocol/crc8';
import { buildPacket, empreinteJcs } from '../src/protocol/langPacket';
import { CborValue, decodeCborStrict, encodeCbor } from '../src/protocol/cbor';
import { decodeTrameTcc, encodeTrameTcc, TAILLE_SESSION } from '../src/protocol/tcc';

export function testCrc8VecteurSpec(): void {
  assert.strictEqual(crc8('123456789'), 0xf4);
}

export function testEmpreinteJcsVecteurSpec(): void {
  const empreinte = empreinteJcs({
    id: '0183f2a1-7c21-7abc-8f3d-2e9a1b4c5d6e',
    tour: 14,
    depart: 'ia_critique@atelier-01',
    arrivee: 'atelier-01',
    intention: 'VERDICT',
    payload: 'm1 : INTEGRE - <clair> & précis\n'
  });
  assert.strictEqual(empreinte, 'sha256-jcs:38c6499cc4ee02ad8e84d93e1fe70ce1c259380b410f9718acaab5aaed4922ff');
}

export function testBuildPacketNormaliseCrlf(): void {
  const packet = buildPacket({
    id: '0183f2a1-7c21-7abc-8f3d-2e9a1b4c5d6e',
    lang_version: '0.6',
    tour: 14,
    depart: 'ia_critique@atelier-01',
    arrivee: 'atelier-01',
    intention: 'VERDICT',
    payload: 'm1 : INTEGRE - <clair> & précis\r\n',
    horodatage: '2026-12-10T21:15:00Z'
  });
  assert.strictEqual(packet.empreinte, 'sha256-jcs:38c6499cc4ee02ad8e84d93e1fe70ce1c259380b410f9718acaab5aaed4922ff');
}

export function testCborCanoniqueClesTriees(): void {
  const encoded = encodeCbor(new Map<string, CborValue>([['v', 1], ['machine', 'm']]));
  assert.deepStrictEqual([...encoded], [0xa2, 0x67, 0x6d, 0x61, 0x63, 0x68, 0x69, 0x6e, 0x65, 0x61, 0x6d, 0x61, 0x76, 0x01]);
}

export function testCborDecodeStrictAccord(): void {
  const corps = encodeCbor(new Map<string, CborValue>([
    ['v', 2], ['wire', 'tcc/0.2'], ['profile', 1], ['cap', 'coord.lang.admission.v1'],
    ['session_id', Buffer.alloc(16, 7)]
  ]));
  const v = decodeCborStrict(corps);
  assert.ok(v instanceof Map);
  assert.strictEqual(v.get('v'), 2);
  assert.strictEqual(v.get('wire'), 'tcc/0.2');
  const sid = v.get('session_id');
  assert.ok(Buffer.isBuffer(sid) && sid.length === 16);
  assert.throws(() => decodeCborStrict(Buffer.concat([corps, Buffer.from([0x00])])), /octets après/);
}

export function testTrameTccRoundTrip(): void {
  const trame = {
    sequence: 7,
    messageId: 42n,
    sessionId: Buffer.alloc(TAILLE_SESSION, 9),
    sourceId: 1,
    destId: 2,
    opcode: 0x01,
    format: 0x01,
    payload: Buffer.from('{"hello":"world"}', 'utf8')
  };
  const wire = encodeTrameTcc(trame);
  assert.strictEqual(wire.length, 45 + trame.payload.length + 4);
  const back = decodeTrameTcc(wire);
  assert.strictEqual(back.sequence, 7);
  assert.strictEqual(back.messageId, 42n);
  assert.deepStrictEqual(back.payload, trame.payload);
}

export function testTrameTccRejetteCrcCorrompu(): void {
  const trame = {
    sequence: 1,
    messageId: 1n,
    sessionId: Buffer.alloc(TAILLE_SESSION, 1),
    sourceId: 0,
    destId: 1,
    opcode: 0x01,
    format: 0x01,
    payload: Buffer.from('x')
  };
  const wire = encodeTrameTcc(trame);
  wire[wire.length - 1] ^= 0xff;
  assert.throws(() => decodeTrameTcc(wire), /CRC-32/);
}
