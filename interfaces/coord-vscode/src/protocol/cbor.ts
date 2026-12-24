export type CborValue = number | string | Buffer | CborValue[] | Map<string, CborValue>;

function encodeHead(major: number, length: number): Buffer {
  if (length < 24) {
    return Buffer.from([major | length]);
  }
  if (length < 256) {
    return Buffer.from([major | 0x18, length]);
  }
  if (length < 65536) {
    const b = Buffer.alloc(3);
    b[0] = major | 0x19;
    b.writeUInt16BE(length, 1);
    return b;
  }
  const b = Buffer.alloc(5);
  b[0] = major | 0x1a;
  b.writeUInt32BE(length, 1);
  return b;
}

export function encodeCbor(value: CborValue): Buffer {
  if (typeof value === 'number') {
    if (!Number.isInteger(value) || value < 0) {
      throw new Error('cbor: seuls les entiers positifs sont supportés');
    }
    if (value < 24) {
      return Buffer.from([value]);
    }
    if (value < 256) {
      return Buffer.from([0x18, value]);
    }
    if (value < 65536) {
      return encodeHead(0x00, value);
    }
    return encodeHead(0x00, value);
  }
  if (typeof value === 'string') {
    const data = Buffer.from(value, 'utf8');
    return Buffer.concat([encodeHead(0x60, data.length), data]);
  }
  if (Buffer.isBuffer(value)) {
    return Buffer.concat([encodeHead(0x40, value.length), value]);
  }
  if (Array.isArray(value)) {
    return Buffer.concat([encodeHead(0x80, value.length), ...value.map(encodeCbor)]);
  }
  if (value instanceof Map) {
    const keys = [...value.keys()].sort((a, b) => Buffer.compare(Buffer.from(a, 'utf8'), Buffer.from(b, 'utf8')));
    const parts: Buffer[] = [encodeHead(0xa0, value.size)];
    for (const key of keys) {
      if (typeof key !== 'string') {
        throw new Error('cbor: clés textuelles uniquement');
      }
      parts.push(encodeCbor(key), encodeCbor(value.get(key) as CborValue));
    }
    return Buffer.concat(parts);
  }
  throw new Error('cbor: type non supporté');
}

export class CborDecodeError extends Error {}

export function decodeCbor(data: Buffer): { value: CborValue; rest: Buffer } {
  if (data.length === 0) {
    throw new CborDecodeError('cbor: vide');
  }
  const ib = data[0];
  const major = ib >> 5;
  const ai = ib & 0x1f;
  let off = 1;
  let arg: number;
  if (ai < 24) {
    arg = ai;
  } else if (ai === 24) {
    arg = data[1];
    off = 2;
  } else if (ai === 25) {
    arg = data.readUInt16BE(1);
    off = 3;
  } else if (ai === 26) {
    arg = data.readUInt32BE(1);
    off = 5;
  } else {
    throw new CborDecodeError('cbor: longueur indéfinie ou réservée interdite');
  }
  switch (major) {
    case 0:
      return { value: arg, rest: data.subarray(off) };
    case 2: {
      const end = off + arg;
      if (data.length < end) {
        throw new CborDecodeError('cbor: bstr tronqué');
      }
      return { value: Buffer.from(data.subarray(off, end)), rest: data.subarray(end) };
    }
    case 3: {
      const end = off + arg;
      if (data.length < end) {
        throw new CborDecodeError('cbor: texte tronqué');
      }
      return { value: data.subarray(off, end).toString('utf8'), rest: data.subarray(end) };
    }
    case 4: {
      const items: CborValue[] = [];
      let rest = data.subarray(off);
      for (let i = 0; i < arg; i++) {
        const r = decodeCbor(rest);
        items.push(r.value);
        rest = r.rest;
      }
      return { value: items, rest };
    }
    case 5: {
      const map = new Map<string, CborValue>();
      let rest = data.subarray(off);
      for (let i = 0; i < arg; i++) {
        const k = decodeCbor(rest);
        if (typeof k.value !== 'string') {
          throw new CborDecodeError('cbor: clé de map non textuelle');
        }
        if (map.has(k.value)) {
          throw new CborDecodeError('cbor: clé dupliquée');
        }
        const v = decodeCbor(k.rest);
        map.set(k.value, v.value);
        rest = v.rest;
      }
      return { value: map, rest };
    }
    default:
      throw new CborDecodeError('cbor: type majeur non supporté');
  }
}

export function decodeCborStrict(data: Buffer): CborValue {
  const r = decodeCbor(data);
  if (r.rest.length !== 0) {
    throw new CborDecodeError('cbor: octets après l’objet');
  }
  return r.value;
}

export function cborMap(value: CborValue): Map<string, CborValue> {
  if (!(value instanceof Map)) {
    throw new CborDecodeError('cbor: objet attendu');
  }
  return value;
}
