// Minimal SSH-2 client using Node built-in crypto only.
'use strict';
const net = require('net');
const crypto = require('crypto');
const DEBUG = !!process.env.SSHDEBUG;
const log = (...a) => { if (DEBUG) process.stderr.write('[dbg] ' + a.join(' ') + '\n'); };

class Buf {
  constructor() { this.parts = []; }
  raw(b) { this.parts.push(b); return this; }
  u8(n) { return this.raw(Buffer.from([n & 0xff])); }
  u32(n) { const b = Buffer.alloc(4); b.writeUInt32BE(n >>> 0); return this.raw(b); }
  str(s) { if (typeof s === 'string') s = Buffer.from(s, 'utf8'); return this.u32(s.length).raw(s); }
  mpint(v) {
    v = Buffer.from(v);
    while (v.length > 1 && v[0] === 0) v = v.slice(1);
    if (v.length === 1 && v[0] === 0) return this.str(Buffer.alloc(0));
    if (v[0] & 0x80) v = Buffer.concat([Buffer.from([0]), v]);
    return this.str(v);
  }
  bool(b) { return this.u8(b ? 1 : 0); }
  out() { return Buffer.concat(this.parts); }
}
class Reader {
  constructor(b) { this.b = b; this.p = 0; }
  u8() { return this.b[this.p++]; }
  u32() { const v = this.b.readUInt32BE(this.p); this.p += 4; return v; }
  str() { const l = this.u32(); const v = this.b.slice(this.p, this.p + l); this.p += l; return v; }
  bool() { return this.u8() !== 0; }
}

const sha256 = (b) => crypto.createHash('sha256').update(b).digest();
function Kmpint(K) {
  let v = Buffer.from(K);
  while (v.length > 1 && v[0] === 0) v = v.slice(1);
  if (v.length === 1 && v[0] === 0) v = Buffer.alloc(0);
  if (v.length && (v[0] & 0x80)) v = Buffer.concat([Buffer.from([0]), v]);
  return v.length ? v : Buffer.alloc(0);
}
function makeCtr(key, iv) {
  let counter = Buffer.from(iv);
  let ks = null, pos = 0;
  const nextBlock = () => {
    const c = crypto.createCipheriv('aes-128-ctr', key, counter);
    const out = c.update(Buffer.alloc(16));
    for (let i = 15; i >= 0; i--) { if (counter[i] === 255) counter[i] = 0; else { counter[i]++; break; } }
    return out;
  };
  return { crypt(buf) {
    const out = Buffer.alloc(buf.length);
    for (let i = 0; i < buf.length; i++) { if (!ks || pos >= 16) { ks = nextBlock(); pos = 0; } out[i] = buf[i] ^ ks[pos++]; }
    return out;
  } };
}

class SSHClient {
  constructor(o) {
    this.host = o.host; this.port = o.port || 22;
    this.username = o.username; this.privateKey = o.privateKey;
    this.onFingerprint = o.onFingerprint;
    this.rxBuf = Buffer.alloc(0); this.pktPlain = null; this.queue = []; this.waiters = [];
    this.seq = 0; this.rseq = 0; this.encrypted = false;
    this.localChan = 0; this.bannerDone = false;
  }
  seqBuf(n) { const b = Buffer.alloc(4); b.writeUInt32BE(n); return b; }

  sendPlain(payload) {
    let pad = 8 - ((5 + payload.length) % 8);
    if (pad < 4) pad += 8;
    const pkt = new Buf().u32(1 + payload.length + pad).u8(pad).raw(payload).raw(Buffer.alloc(pad)).out();
    this.sock.write(pkt);
    this.seq = (this.seq + 1) >>> 0;
  }
  sendEnc(payload) {
    let pad = 16 - ((5 + payload.length) % 16);
    if (pad < 4) pad += 16;
    const pkt = new Buf().u32(1 + payload.length + pad).u8(pad).raw(payload).raw(Buffer.alloc(pad)).out();
    const e = this.encS.crypt(pkt);
    const mac = crypto.createHmac('sha256', this.macc).update(this.seqBuf(this.seq)).update(pkt).digest();
    this.sock.write(Buffer.concat([e, mac]));
    this.seq = (this.seq + 1) >>> 0;
  }
  send(p) { (this.encrypted ? this.sendEnc : this.sendPlain).call(this, p); }

  onData(d) {
    this.rxBuf = Buffer.concat([this.rxBuf, d]);
    log('rx', d.length, 'total', this.rxBuf.length);
    try {
      if (!this.bannerDone) {
        let idx;
        while ((idx = this.rxBuf.indexOf(0x0a)) >= 0) {
          const line = this.rxBuf.slice(0, idx).toString('utf8').trim();
          this.rxBuf = this.rxBuf.slice(idx + 1);
          if (line.startsWith('SSH-')) { this.VS = line; this.bannerDone = true; this.VC = 'SSH-2.0-NodeMinimal_1.0'; log('banner:', line); break; }
        }
        if (!this.bannerDone) return;
      }
      this.feed();
    } catch (e) { this.err = e; log('feed error:', e.message); this.sock.destroy(); }
  }
  feed() {
    for (;;) {
      if (this.encrypted) {
        // Stateful CTR decryption: never decrypt the same ciphertext byte twice.
        // pktPlain holds plaintext of the packet in progress; its length equals
        // the number of ciphertext bytes already consumed from rxBuf.
        const macLen = 32;
        if (!this.pktPlain) this.pktPlain = Buffer.alloc(0);
        const decTo = (upto) => {
          const have = Math.min(upto, this.rxBuf.length);
          if (have > this.pktPlain.length)
            this.pktPlain = Buffer.concat([this.pktPlain, this.decS.crypt(this.rxBuf.slice(this.pktPlain.length, have))]);
        };
        if (this.pktPlain.length < 16) { decTo(16); if (this.pktPlain.length < 16) return; }
        const pktLen = this.pktPlain.readUInt32BE(0);
        if (pktLen < 5 || pktLen > 35000) throw new Error('bad pktlen ' + pktLen);
        const total = 4 + pktLen;
        decTo(total);
        if (this.pktPlain.length < total) return;
        if (this.rxBuf.length < total + macLen) return;
        const mac = this.rxBuf.slice(total, total + macLen);
        const whole = this.pktPlain.slice(0, total);
        const expect = crypto.createHmac('sha256', this.macs).update(this.seqBuf(this.rseq)).update(whole).digest();
        if (!mac.equals(expect)) throw new Error('MAC mismatch');
        const padLen = whole[4];
        const payload = whole.slice(5, whole.length - padLen);
        this.rxBuf = this.rxBuf.slice(total + macLen);
        this.pktPlain = null;
        this.rseq = (this.rseq + 1) >>> 0;
        log('rx msg', payload[0]);
        this.dispatch(payload);
      } else {
        const cBlock = 8;
        if (this.rxBuf.length < cBlock) return;
        const pktLen = this.rxBuf.readUInt32BE(0);
        if (pktLen < 5 || pktLen > 35000) throw new Error('bad pktlen ' + pktLen);
        const total = 4 + pktLen;
        if (this.rxBuf.length < total) return;
        const whole = this.rxBuf.slice(0, total);
        const padLen = whole[4];
        const payload = whole.slice(5, whole.length - padLen);
        this.rxBuf = this.rxBuf.slice(total);
        this.rseq = (this.rseq + 1) >>> 0;
        log('rx msg (plain)', payload[0]);
        this.dispatch(payload);
      }
    }
  }
  dispatch(p) {
    for (let i = 0; i < this.waiters.length; i++) {
      if (this.waiters[i].predict(p)) { const w = this.waiters.splice(i, 1)[0]; w.resolve(p); return; }
    }
    // auto-answer global requests (e.g. hostkeys-00@openssh.com)
    if (p[0] === 80) {
      const r = new Reader(p.slice(1));
      const name = r.str().toString();
      const wr = r.bool();
      log('global request', name, 'wr', wr);
      if (wr) this.send(Buffer.from([82])); // REQUEST_FAILURE
      return;
    }
    this.queue.push(p);
  }
  recv(predict, timeoutMs) {
    for (let i = 0; i < this.queue.length; i++) if (predict(this.queue[i])) return Promise.resolve(this.queue.splice(i, 1)[0]);
    return new Promise((resolve, reject) => {
      const w = { predict, resolve };
      this.waiters.push(w);
      const t = setTimeout(() => {
        const i = this.waiters.indexOf(w);
        if (i >= 0) { this.waiters.splice(i, 1); reject(new Error('recv timeout')); }
      }, timeoutMs || 30000);
      const orig = w.resolve;
      w.resolve = (p) => { clearTimeout(t); orig(p); };
    });
  }
  static isType(t) { return (p) => p[0] === t; }

  async connect() {
    await new Promise((resolve, reject) => {
      this.sock = net.connect(this.port, this.host, resolve);
      this.sock.on('error', reject);
      this.sock.setTimeout(20000, () => { this.sock.destroy(); reject(new Error('connect timeout')); });
    });
    this.sock.setTimeout(0);
    this.sock.on('close', () => { this.closed = true; log('socket closed'); });
    this.sock.on('data', (d) => this.onData(d));
    this.sock.write('SSH-2.0-NodeMinimal_1.0\r\n');
    const t0 = Date.now();
    while (!this.bannerDone) {
      if (this.err) throw this.err;
      if (Date.now() - t0 > 15000) throw new Error('banner timeout');
      await new Promise(r => setTimeout(r, 50));
    }
    await this.kex();
    await this.auth();
    return this;
  }

  async kex() {
    const cookie = crypto.randomBytes(16);
    const nl = (s) => new Buf().str(s).out();
    const IC = new Buf().u8(20).raw(cookie)
      .raw(nl('curve25519-sha256')).raw(nl('ssh-ed25519'))
      .raw(nl('aes128-ctr')).raw(nl('aes128-ctr'))
      .raw(nl('hmac-sha2-256')).raw(nl('hmac-sha2-256'))
      .raw(nl('none')).raw(nl('none')).raw(nl('')).raw(nl(''))
      .bool(false).u32(0).out();
    this.send(IC);
    const IS = await this.recv(SSHClient.isType(20), 15000);
    log('got kexinit');
    const kp = crypto.generateKeyPairSync('x25519');
    const eRaw = kp.publicKey.export({ type: 'spki', format: 'der' }).slice(-32);
    this.send(new Buf().u8(30).str(eRaw).out());
    const reply = await this.recv((p) => p[0] === 31 || p[0] === 2, 15000);
    if (reply[0] !== 31) throw new Error('kex error');
    const r = new Reader(reply.slice(1));
    const hostKeyBlob = r.str(); const fRaw = r.str(); const sigBlob = r.str();
    const hr = new Reader(hostKeyBlob);
    if (hr.str().toString() !== 'ssh-ed25519') throw new Error('unsupported host key');
    const hostPubRaw = hr.str();
    const fp = crypto.createHash('sha256').update(hostKeyBlob).digest('base64').replace(/=+$/, '');
    log('host fp SHA256:' + fp);
    if (this.onFingerprint) { const ok = await this.onFingerprint(fp); if (!ok) throw new Error('host key rejected'); }
    const spki = Buffer.concat([Buffer.from('302a300506032b656e032100', 'hex'), fRaw]);
    const serverPub = crypto.createPublicKey({ key: spki, format: 'der', type: 'spki' });
    const K = crypto.diffieHellman({ privateKey: kp.privateKey, publicKey: serverPub });
    this.H = sha256(new Buf().str(this.VC).str(this.VS).str(IC).str(IS).str(hostKeyBlob).str(eRaw).str(fRaw).mpint(Kmpint(K)).out());
    this.sessionId = this.H;
    const sr = new Reader(sigBlob);
    if (sr.str().toString() !== 'ssh-ed25519') throw new Error('bad host sig type');
    const sigRaw = sr.str();
    const hspki = Buffer.concat([Buffer.from('302a300506032b6570032100', 'hex'), hostPubRaw]);
    const hkey = crypto.createPublicKey({ key: hspki, format: 'der', type: 'spki' });
    if (!crypto.verify(null, this.H, hkey, sigRaw)) throw new Error('host key verification failed');
    log('host sig OK');
    const deriv = (c) => sha256(new Buf().str(Kmpint(K)).raw(this.H).raw(Buffer.from(c)).raw(this.H).out());
    const ext = (k1) => { let out = k1; while (out.length < 32) out = Buffer.concat([out, sha256(new Buf().str(Kmpint(K)).raw(this.H).raw(out).out())]); return out; };
    this.encS = makeCtr(ext(deriv('C')).slice(0, 16), deriv('A').slice(0, 16));
    this.decS = makeCtr(ext(deriv('D')).slice(0, 16), deriv('B').slice(0, 16));
    this.macc = ext(deriv('E')); this.macs = ext(deriv('F'));
    this.send(Buffer.from([21]));
    await this.recv(SSHClient.isType(21), 15000);
    this.encrypted = true;
    this.feed();
    log('encrypted');
    return this;
  }

  async auth() {
    this.send(new Buf().u8(5).str('ssh-userauth').out());
    await this.recv(SSHClient.isType(6), 20000);
    // answer any global requests with REQUEST_FAILURE while waiting
    const globalPred = (p) => { if (p[0] === 80) { const r = new Reader(p.slice(1)); const name = r.str().toString(); const wr = r.bool(); if (wr) { log('global request', name, '-> failure'); this.send(Buffer.from([82])); } return true; } return false; };
    const gh = this.recv(globalPred, 100);
    gh.catch(() => {});
    const priv = crypto.createPrivateKey({ key: this.privateKey, format: 'pem' });
    const jwk = priv.export({ format: 'jwk' });
    const b64 = (s) => Buffer.from(s.replace(/-/g, '+').replace(/_/g, '/'), 'base64');
    const pubBlob = new Buf().str('ssh-rsa').mpint(b64(jwk.e)).mpint(b64(jwk.n)).out();
    const algo = 'rsa-sha2-256';
    const reqNoSig = new Buf().u8(50).str(this.username).str('ssh-connection').str('publickey')
      .bool(true).str(algo).str(pubBlob).out();
    const sig = crypto.sign('sha256', new Buf().str(this.sessionId).raw(reqNoSig).out(), priv);
    this.send(new Buf().u8(50).str(this.username).str('ssh-connection').str('publickey')
      .bool(true).str(algo).str(pubBlob).str(new Buf().str(algo).str(sig).out()).out());
    const resp = await this.recv((p) => p[0] === 52 || p[0] === 51 || p[0] === 60 || p[0] === 2, 20000);
    if (resp[0] !== 52) {
      const r = new Reader(resp.slice(1));
      throw new Error('auth failed msg=' + resp[0] + (resp[0] === 51 ? ' ' + r.str().toString() : resp[0] === 60 ? ' (partial success)' : ''));
    }
    log('auth OK');
    return this;
  }

  async exec(command, timeoutMs = 90000) {
    const chan = this.localChan++;
    this.send(new Buf().u8(90).str('session').u32(chan).u32(0x7fffffff).u32(0x8000).out());
    const open = await this.recv((p) => p[0] === 91 || p[0] === 92, 20000);
    if (open[0] !== 91) { const r = new Reader(open.slice(1)); throw new Error('channel open failed: ' + r.str().toString()); }
    const or = new Reader(open.slice(1));
    const rcpt = or.u32(); // our local channel id echoed back
    const serverChan = or.u32(); // server's channel id for subsequent requests
    this.send(new Buf().u8(98).u32(serverChan).str('exec').bool(true).str(command).out());
    let stdout = '', stderr = '', exitStatus = null, closed = false;
    const chanPred = (p) => {
      if ([94, 95, 96, 97, 98, 99].includes(p[0])) {
        const r = new Reader(p.slice(1));
        const rcpt = r.u32();
        if (rcpt !== chan && rcpt !== serverChan) return false;
        if (p[0] === 94) stdout += r.str().toString('utf8');
        else if (p[0] === 95) { r.u32(); stderr += r.str().toString('utf8'); }
        else if (p[0] === 96) { /* window adjust */ }
        else if (p[0] === 97) closed = true;
        else if (p[0] === 98) {
          const t = r.str().toString();
          if (t === 'exit-status') {
            // OpenSSH sends a want_reply boolean between the name and the
            // status (payload has 5 trailing bytes, not 4): the exit status is
            // the last 4 bytes of the request. Reading it at a fixed offset
            // always yielded 0.
            const rem = r.b.slice(r.p);
            exitStatus = rem.length >= 4 ? rem.readUInt32BE(rem.length - 4) : 0;
          } else if (t === 'exit-signal') { exitStatus = -1; }
        }
        return true;
      }
      if (p[0] === 2) { const r = new Reader(p.slice(1)); throw new Error('disconnect: ' + r.str().toString()); }
      return false;
    };
    const deadline = Date.now() + timeoutMs;
    while (!closed) {
      if (this.closed || this.err) throw this.err || new Error('connection closed');
      try { await this.recv(chanPred, Math.max(1000, deadline - Date.now())); }
      catch (e) { if (Date.now() > deadline) throw new Error('exec timeout'); continue; }
    }
    if (exitStatus === null) { try { const p = await this.recv(chanPred, 2000); void p; } catch (e) {} }
    return { stdout, stderr, exitStatus };
  }
  close() { try { this.sock.end(); this.sock.destroy(); } catch (e) {} }
}

module.exports = { SSHClient, Buf, Reader };

if (require.main === module) {
  const fs = require('fs');
  const [host, user, keyPath, ...cmdParts] = process.argv.slice(2);
  const command = cmdParts.join(' ');
  const key = fs.readFileSync(keyPath, 'utf8');
  (async () => {
    const c = new SSHClient({ host, username: user, privateKey: key });
    c.onFingerprint = async (fp) => {
      process.stderr.write('[hostkey] SHA256:' + fp + '\n');
      const known = require('path').dirname(keyPath) + '/known_' + host.replace(/[^a-z0-9.:-]/gi,'_');
      let prev = null;
      try { prev = fs.readFileSync(known, 'utf8').trim(); } catch (e) {}
      if (prev === fp) return true;
      if (prev === null) { fs.writeFileSync(known, fp); process.stderr.write('[hostkey] accepted (pinned)\n'); return true; }
      process.stderr.write('[hostkey] WARNING: host key changed!\n');
      return false;
    };
    await c.connect();
    const res = await c.exec(command, 150000);
    c.close();
    // Flush stdout/stderr to pipes/files BEFORE exit: process.exit() does not
    // wait for stream buffers and silently truncates output (~64KB pipe buffer).
    await new Promise((resolve) => {
      process.stdout.write(res.stdout, () => {
        process.stderr.write(res.stderr, () => resolve());
      });
    });
    process.exit(res.exitStatus === null ? 0 : res.exitStatus);
  })().catch((e) => { console.error('SSH error:', e.message); process.exit(1); });
}
