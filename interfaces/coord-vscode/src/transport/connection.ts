import { EventEmitter } from 'node:events';
import * as net from 'node:net';
import * as tls from 'node:tls';
import { createHash } from 'node:crypto';
import { decodeFrames, encodeFrame } from '../protocol/codec';
import { isLoopback } from './loopback';

export interface TransportOptions {
  host: string;
  port: number;
  useTls: boolean;
  serverName?: string;
  trustFingerprint?: string;
  delaiNegociationMs?: number;
  delaiLectureMs?: number;
}

const DELAI_NEGOCIATION_MS = 10000;
const DELAI_LECTURE_MS = 30000;

function normalizeFingerprint(value: string): string {
  return value.replace(/:/g, '').trim().toLowerCase();
}

export class TransportConnection extends EventEmitter {
  private socket: net.Socket | tls.TLSSocket | null = null;
  private buffer = Buffer.alloc(0);
  private rawMode = false;
  private delaiLectureMs = DELAI_LECTURE_MS;
  private rawWaiters: { n: number; resolve: (b: Buffer) => void; reject: (e: Error) => void; timer?: NodeJS.Timeout }[] = [];

  setRawMode(v: boolean): void {
    this.rawMode = v;
  }

  async connect(options: TransportOptions): Promise<void> {
    this.close();
    if (!isLoopback(options.host) && !options.useTls) {
      throw new Error('TLS is required outside loopback');
    }
    if (options.useTls && !options.serverName) {
      throw new Error('TLS server name is required');
    }

    const delaiNegociation = options.delaiNegociationMs ?? DELAI_NEGOCIATION_MS;
    const delaiLecture = options.delaiLectureMs ?? DELAI_LECTURE_MS;
    if (options.useTls) {
      const socket = tls.connect({
        host: options.host,
        port: options.port,
        servername: options.serverName,
        rejectUnauthorized: true
      });
      await this.waitForHandshake(socket, 'secureConnect', delaiNegociation);
      if (options.trustFingerprint) {
        const cert = socket.getPeerCertificate();
        if (!cert || !cert.raw) {
          throw new Error('no peer certificate');
        }
        const fingerprint = createHash('sha256').update(cert.raw).digest('hex');
        if (fingerprint !== normalizeFingerprint(options.trustFingerprint)) {
          socket.destroy();
          throw new Error('server certificate fingerprint mismatch');
        }
      }
      this.attach(socket, delaiLecture);
    } else {
      const socket = net.connect({ host: options.host, port: options.port });
      await this.waitForHandshake(socket, 'connect', delaiNegociation);
      this.attach(socket, delaiLecture);
    }
  }

  private waitForHandshake(socket: net.Socket | tls.TLSSocket, event: 'connect' | 'secureConnect', delaiMs: number): Promise<void> {
    return new Promise<void>((resolve, reject) => {
      const timer = setTimeout(() => {
        socket.destroy();
        reject(new Error('délai de négociation dépassé'));
      }, delaiMs);
      const onError = (err: Error): void => {
        clearTimeout(timer);
        socket.destroy();
        reject(err);
      };
      socket.once(event, () => {
        clearTimeout(timer);
        socket.off('error', onError);
        resolve();
      });
      socket.once('error', onError);
    });
  }

  private attach(socket: net.Socket | tls.TLSSocket, delaiLectureMs: number): void {
    this.socket = socket;
    this.delaiLectureMs = delaiLectureMs;
    socket.setTimeout(delaiLectureMs);
    socket.on('timeout', () => {
      socket.destroy(new Error('délai de lecture dépassé'));
    });
    socket.on('data', (chunk: Buffer) => {
      this.buffer = Buffer.concat([this.buffer, chunk]);
      this.pump();
    });
    socket.on('error', (err: Error) => {
      for (const waiter of this.rawWaiters.splice(0)) {
        if (waiter.timer) {
          clearTimeout(waiter.timer);
        }
        waiter.reject(err);
      }
      if (this.listenerCount('error') > 0) {
        this.emit('error', err);
      }
    });
    socket.on('close', () => {
      this.socket = null;
      for (const waiter of this.rawWaiters.splice(0)) {
        if (waiter.timer) {
          clearTimeout(waiter.timer);
        }
        waiter.reject(new Error('connection closed'));
      }
      if (this.listenerCount('close') > 0) {
        this.emit('close');
      }
    });
  }

  private pump(): void {
    while (this.rawWaiters.length > 0 && this.buffer.length >= this.rawWaiters[0].n) {
      const waiter = this.rawWaiters.shift();
      if (waiter?.timer) {
        clearTimeout(waiter.timer);
      }
      waiter?.resolve(this.buffer.subarray(0, waiter.n));
      this.buffer = this.buffer.subarray(waiter?.n ?? 0);
    }
    if (!this.rawMode && this.rawWaiters.length === 0 && this.listenerCount('frame') > 0) {
      try {
        const { frames, rest } = decodeFrames(this.buffer);
        this.buffer = rest;
        for (const frame of frames) {
          this.emit('frame', frame);
        }
      } catch (err) {
        if (this.listenerCount('error') > 0) {
          this.emit('error', err as Error);
        }
      }
    }
  }

  send(payload: string): void {
    if (!this.socket) {
      throw new Error('not connected');
    }
    this.socket.write(encodeFrame(payload));
  }

  sendRaw(data: Buffer): void {
    if (!this.socket) {
      throw new Error('not connected');
    }
    this.socket.write(data);
  }

  readRawExact(n: number): Promise<Buffer> {
    if (n < 0) {
      return Promise.reject(new Error('readRawExact: n négatif'));
    }
    if (this.buffer.length >= n) {
      const out = Buffer.from(this.buffer.subarray(0, n));
      this.buffer = this.buffer.subarray(n);
      return Promise.resolve(out);
    }
    return new Promise<Buffer>((resolve, reject) => {
      // Échéance absolue de lecture : même un flux lent continu (quelques
      // octets réguliers) ne peut pas prolonger indéfiniment l'attente.
      const waiter: { n: number; resolve: (b: Buffer) => void; reject: (e: Error) => void; timer?: NodeJS.Timeout } = {
        n,
        resolve: (b) => resolve(Buffer.from(b)),
        reject
      };
      waiter.timer = setTimeout(() => {
        const i = this.rawWaiters.indexOf(waiter);
        if (i >= 0) {
          this.rawWaiters.splice(i, 1);
        }
        waiter.reject(new Error('délai de lecture absolu dépassé'));
        this.close();
      }, this.delaiLectureMs);
      this.rawWaiters.push(waiter);
    });
  }

  close(): void {
    for (const waiter of this.rawWaiters.splice(0)) {
      if (waiter.timer) {
        clearTimeout(waiter.timer);
      }
      waiter.reject(new Error('connection closed'));
    }
    if (this.socket) {
      this.socket.destroy();
      this.socket = null;
    }
    this.buffer = Buffer.alloc(0);
  }
}
