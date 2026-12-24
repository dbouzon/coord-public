import * as assert from 'node:assert';
import { decodeFrames, encodeFrame } from '../src/protocol/codec';
import { validateOpenMissionRequest } from '../src/protocol/validation';

export function testEncodeDecodeRoundTrip(): void {
  const a = encodeFrame('{"op":"ping"}');
  const b = encodeFrame('deuxième trame');
  const { frames, rest } = decodeFrames(Buffer.concat([a, b]));
  assert.deepStrictEqual(frames, ['{"op":"ping"}', 'deuxième trame']);
  assert.strictEqual(rest.length, 0);
}

export function testDecodePartialFrame(): void {
  const full = encodeFrame('trame coupée');
  const cut = full.subarray(0, full.length - 3);
  const { frames, rest } = decodeFrames(cut);
  assert.deepStrictEqual(frames, []);
  assert.ok(rest.length > 0);
}

export function testDecodeRejectsOversizedFrame(): void {
  const header = Buffer.alloc(4);
  header.writeUInt32BE(5 * 1024 * 1024, 0);
  assert.throws(() => decodeFrames(header));
}

export function testValidateOpenMissionRequest(): void {
  const req = validateOpenMissionRequest({
    title: 'Mission test',
    objective: 'Prouver le squelette',
    project: 'coord',
    version: 'v1.2',
    participants: ['alice', 'bob']
  });
  assert.strictEqual(req.title, 'Mission test');
  assert.throws(() => validateOpenMissionRequest({ title: '', objective: 'x', project: 'p', version: 'v', participants: [] }));
}
