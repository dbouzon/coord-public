const HEADER_BYTES = 4;
const MAX_FRAME_BYTES = 1024 * 1024;

export function encodeFrame(payload: string): Buffer {
  const body = Buffer.from(payload, 'utf8');
  if (body.length > MAX_FRAME_BYTES) {
    throw new Error(`frame too large: ${body.length} bytes`);
  }
  const header = Buffer.alloc(HEADER_BYTES);
  header.writeUInt32BE(body.length, 0);
  return Buffer.concat([header, body]);
}

export interface DecodeResult {
  frames: string[];
  rest: Buffer;
}

export function decodeFrames(buffer: Buffer): DecodeResult {
  const frames: string[] = [];
  let offset = 0;
  while (buffer.length - offset >= HEADER_BYTES) {
    const length = buffer.readUInt32BE(offset);
    if (length > MAX_FRAME_BYTES) {
      throw new Error(`frame too large: ${length} bytes`);
    }
    if (buffer.length - offset - HEADER_BYTES < length) {
      break;
    }
    const body = buffer.subarray(offset + HEADER_BYTES, offset + HEADER_BYTES + length);
    frames.push(body.toString('utf8'));
    offset += HEADER_BYTES + length;
  }
  return { frames, rest: buffer.subarray(offset) };
}
