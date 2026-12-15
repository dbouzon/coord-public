import binascii, concurrent.futures, json, random, re, statistics, struct, threading, time, unittest
from pathlib import Path

# Independent experimental envelope oracle based on COORD-RAIL v3.9 I.2-I.5.
# This is not the COORD production implementation.
HEADER = struct.Struct(">BBBBIQ16sIIBI")
SID = bytes.fromhex("0123456789abcdef0123456789abcdef")
WIRE_VECTORS = [('V1', '0102000100000001a1b2c3d4e5f607180123456789abcdef0123456789abcdef0000000100000002010000001c44454d20504c414e0a73c3a963757269736572206c274150490a2e0a0a4dda6a'), ('V1b', '0102000100000001a1b2c3d4e5f607180123456789abcdef0123456789abcdef0000000100000002010000001a52455120504c414e0a73656375726520746865204150490a2e0a98d27317'), ('V2', '010100040000000718273645aabbccdd0123456789abcdef0123456789abcdef000000010000000002000000387b22696e74656e74696f6e223a22494e464f222c226f626a6574223a22616e6e7561697265222c2273657373696f6e223a226c697665227da5a00503'), ('V3', '010200010000000211223344556677880000000000000000000000000000000000000003000000000100000000f7e6b0cd')]
PRESENTATION_VECTORS = [('1', '26', 'ac034d46', 'v1.1', 'REQ PLAN\nsecure the API\n.\n'), ('2', '55', '29c58ebf', 'v1.1', 'ANS #1 PLAN\nenable mTLS\ntest the certificates\ndeploy\n.\n'), ('3', '54', '4df1b2ad', 'v1.1', 'VOTE - #2.2\nthe expired certificate case is missing\n.\n'), ('4', '71', '5134ab94', 'v1.1', 'PATCH #2\n2= test valid and expired certificates\n3+ plan the rollback\n.\n'), ('5', '12', 'a495b7d8', 'v1.1', 'VOTE + #4\n.\n'), ('6', '6', 'daf5859f', 'v1.1', 'END\n.\n'), ('7', '12', '20ccb6d3', 'v1.1', 'VOTE + #6\n.\n')]
assert HEADER.size == 45

class Reject(Exception):
    pass

def frame(payload=b"", *, profile=2, opcode=1, fmt=1, mid=1, seq=1, sid=SID):
    h = HEADER.pack(1, profile, 0, opcode, seq, mid, sid, 1, 2, fmt, len(payload))
    data = h + payload
    return data + struct.pack(">I", binascii.crc32(data) & 0xffffffff)

class Receiver:
    def __init__(self, sid=SID):
        self.sid = sid
        self.seen = set()
        self.lock = threading.Lock()
    def accept(self, data):
        if len(data) < 49:
            raise Reject("E_FORMAT")
        ver, prof, flags, op, seq, mid, sid, src, dst, fmt, n = HEADER.unpack_from(data)
        if ver != 1: raise Reject("E_VERSION")
        if prof not in (1, 2): raise Reject("E_PROFIL")
        if op not in range(1, 7): raise Reject("E_OPCODE")
        if flags != 0 or fmt not in (1, 2, 3, 4): raise Reject("E_FORMAT")
        if n > 65535 or (prof == 2 and n > 5710) or len(data) != 49 + n:
            raise Reject("E_TAILLE")
        if binascii.crc32(data[:-4]) & 0xffffffff != struct.unpack(">I", data[-4:])[0]:
            raise Reject("E_CRC")
        if sid != self.sid: raise Reject("E_SESSION")
        with self.lock:
            if mid in self.seen: raise Reject("E_REPLAY")
            self.seen.add(mid)
        return data[45:-4]

class Stream:
    def __init__(self, receiver):
        self.receiver = receiver
        self.buf = bytearray()
        self.target = 45
    def feed(self, chunk):
        out = []
        view = memoryview(chunk)
        pos = 0
        while pos < len(view):
            take = min(self.target - len(self.buf), len(view) - pos)
            self.buf.extend(view[pos:pos+take])
            pos += take
            if len(self.buf) == self.target:
                if self.target == 45:
                    ver, prof, flags, op, seq, mid, sid, src, dst, fmt, n = HEADER.unpack(self.buf)
                    if n > 65535 or (prof == 2 and n > 5710):
                        raise Reject("E_TAILLE")
                    self.target = 49 + n
                else:
                    out.append(self.receiver.accept(bytes(self.buf)))
                    self.buf.clear()
                    self.target = 45
        return out
    def finish(self):
        if self.buf: raise Reject("E_FORMAT")

def vectors():
    for name, hexdata in WIRE_VECTORS:
        yield name, bytes.fromhex(hexdata)

class Tests(unittest.TestCase):
    def rejected(self, code, fn, *args):
        with self.assertRaises(Reject) as cm: fn(*args)
        self.assertEqual(str(cm.exception), code)
    def test_01_vectors(self):
        for name, data in vectors():
            with self.subTest(name=name):
                self.assertEqual(binascii.crc32(data[:-4]) & 0xffffffff, int.from_bytes(data[-4:], "big"))
                sid = data[16:32]
                Receiver(sid).accept(data)
                self.assertEqual(len(data), 49 + int.from_bytes(data[41:45], "big"))
    def test_02_single_bit_mutations(self):
        data = frame(b"REQ PLAN\nsecure the API\n.\n")
        for i in range(len(data)):
            for bit in range(8):
                bad = bytearray(data); bad[i] ^= 1 << bit
                with self.assertRaises(Reject): Receiver().accept(bad)
    def test_03_truncation(self):
        data = frame(b"hello world")
        for n in range(len(data)):
            with self.assertRaises(Reject): Receiver().accept(data[:n])
    def test_04_replay_and_state(self):
        r = Receiver(); data = frame(b"abc")
        self.rejected("E_CRC", r.accept, data[:-1] + bytes([data[-1]^1]))
        self.assertEqual(r.accept(data), b"abc")
        self.rejected("E_REPLAY", r.accept, data)
    def test_05_session(self):
        r = Receiver(bytes(16))
        self.rejected("E_SESSION", r.accept, frame())
        self.assertFalse(r.seen)
    def test_06_boundaries(self):
        for n in (0, 1, 5709, 5710):
            self.assertEqual(len(Receiver().accept(frame(bytes(n)))), n)
        for n in (5711, 65535, 65536):
            self.rejected("E_TAILLE", Receiver().accept, frame(bytes(n)))
        for n in (60000, 65535):
            self.assertEqual(len(Receiver().accept(frame(bytes(n), profile=1, opcode=4, fmt=2))), n)
        self.rejected("E_TAILLE", Receiver().accept, frame(bytes(65536), profile=1))
    def test_07_header_length_bomb(self):
        data = bytearray(frame())
        data[41:45] = b"\xff"*4
        stream = Stream(Receiver())
        self.rejected("E_TAILLE", stream.feed, data[:45])
        self.assertLessEqual(len(stream.buf), 45)
    def test_08_fragmentation(self):
        rng = random.Random(712)
        payloads = [rng.randbytes(rng.randrange(0, 5711)) for _ in range(1000)]
        data = b"".join(frame(p, mid=i+1, seq=i+1) for i,p in enumerate(payloads))
        stream = Stream(Receiver()); got = []; p = 0
        while p < len(data):
            size = rng.randrange(1, 4097)
            got.extend(stream.feed(data[p:p+size])); p += size
        stream.finish()
        self.assertEqual(got, payloads)
    def test_09_concurrent_duplicate(self):
        r = Receiver(); data = frame(b"same")
        def attempt(_):
            try: r.accept(data); return "OK"
            except Reject as e: return str(e)
        with concurrent.futures.ThreadPoolExecutor(max_workers=32) as pool:
            result = list(pool.map(attempt, range(1000)))
        self.assertEqual(result.count("OK"), 1)
        self.assertEqual(result.count("E_REPLAY"), 999)
    def test_10_many_messages(self):
        r = Receiver()
        for i in range(100000):
            r.accept(frame(b"x", mid=i, seq=i))
        self.assertEqual(len(r.seen), 100000)
    def test_11_coalesced_and_partial(self):
        stream = Stream(Receiver())
        self.assertEqual(stream.feed(frame(b"a",mid=1)+frame(b"b",mid=2)), [b"a", b"b"])
        stream.feed(frame(b"c",mid=3)[:-1])
        self.rejected("E_FORMAT", stream.finish)
    def test_12_random_noise(self):
        rng = random.Random(813)
        for _ in range(10000):
            with self.assertRaises(Reject): Receiver().accept(rng.randbytes(rng.randrange(0, 256)))

def presentation_checks():
    results = []
    for seq, n, crc, version, body in PRESENTATION_VECTORS:
        b = body.encode()
        computed = binascii.crc32(f"{seq}\n{len(b)}\n{version}\n".encode()+b) & 0xffffffff
        results.append({"frame":int(seq), "length_expected":int(n), "length_actual":len(b),
                        "crc_expected":crc, "crc_actual":f"{computed:08x}",
                        "match":int(n)==len(b) and crc==f"{computed:08x}"})
    return results

if __name__ == "__main__":
    start = time.perf_counter()
    suite = unittest.defaultTestLoader.loadTestsFromTestCase(Tests)
    result = unittest.TextTestRunner(verbosity=2).run(suite)
    elapsed = time.perf_counter()-start
    timings = []
    for size, count in [(0, 100000), (5710, 20000)]:
        data = [frame(bytes(size), mid=i, seq=i) for i in range(count)]
        receiver = Receiver()
        start = time.perf_counter()
        for item in data: receiver.accept(item)
        sec = time.perf_counter()-start
        timings.append({"payload_bytes":size,"frames":count,"seconds":round(sec,4),
                        "frames_per_second":round(count/sec)})
    print(json.dumps({"tests":result.testsRun,"failures":len(result.failures),"errors":len(result.errors),
                      "test_seconds":round(elapsed,4),"presentation":presentation_checks(),
                      "oracle_benchmark":timings},ensure_ascii=False,indent=2))
    raise SystemExit(0 if result.wasSuccessful() else 1)

