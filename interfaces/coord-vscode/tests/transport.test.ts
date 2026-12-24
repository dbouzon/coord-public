import * as assert from 'node:assert';
import * as net from 'node:net';
import { isLoopback } from '../src/transport/loopback';
import { TransportConnection } from '../src/transport/connection';

export function testIsLoopback(): void {
  assert.ok(isLoopback('127.0.0.1'));
  assert.ok(isLoopback('::1'));
  assert.ok(isLoopback('localhost'));
  assert.ok(!isLoopback('192.168.1.10'));
  assert.ok(!isLoopback('coord.example.com'));
}

export async function testPlaintextRefusedOutsideLoopback(): Promise<void> {
  const conn = new TransportConnection();
  await assert.rejects(
    conn.connect({ host: 'coord.example.com', port: 7700, useTls: false }),
    /TLS is required outside loopback/
  );
}

export async function testTlsRequiresServerName(): Promise<void> {
  const conn = new TransportConnection();
  await assert.rejects(
    conn.connect({ host: 'coord.example.com', port: 7700, useTls: true }),
    /TLS server name is required/
  );
}

export async function testDelaiLectureServeurMuet(): Promise<void> {
  const srv = net.createServer((socket) => {
    socket.on('data', () => undefined);
  });
  await new Promise<void>((r) => srv.listen(0, '127.0.0.1', () => r()));
  const port = (srv.address() as net.AddressInfo).port;
  try {
    const conn = new TransportConnection();
    conn.setRawMode(true);
    await conn.connect({ host: '127.0.0.1', port, useTls: false, delaiLectureMs: 200 });
    await assert.rejects(() => conn.readRawExact(10), /délai de lecture/);
    conn.close();
  } finally {
    srv.close();
  }
}

export async function testDelaiNegociationTls(): Promise<void> {
  const srv = net.createServer((socket) => {
    socket.on('data', () => undefined);
  });
  await new Promise<void>((r) => srv.listen(0, '127.0.0.1', () => r()));
  const port = (srv.address() as net.AddressInfo).port;
  try {
    const conn = new TransportConnection();
    await assert.rejects(
      conn.connect({ host: '127.0.0.1', port, useTls: true, serverName: 'test.local', delaiNegociationMs: 200 }),
      /délai de négociation dépassé/
    );
  } finally {
    srv.close();
  }
}

export async function testFluxLentContinuDeadlineAbsolu(): Promise<void> {
  const srv = net.createServer((socket) => {
    let i = 0;
    const timer = setInterval(() => {
      socket.write('x');
      if (++i > 200) {
        clearInterval(timer);
      }
    }, 50);
    socket.on('close', () => clearInterval(timer));
  });
  await new Promise<void>((r) => srv.listen(0, '127.0.0.1', () => r()));
  const port = (srv.address() as net.AddressInfo).port;
  try {
    const conn = new TransportConnection();
    conn.setRawMode(true);
    await conn.connect({ host: '127.0.0.1', port, useTls: false, delaiLectureMs: 300 });
    // Le serveur envoie 1 octet toutes les 50 ms : l'inactivité du socket ne
    // se déclenche jamais, seule l'échéance absolue de lecture peut rejeter.
    await assert.rejects(() => conn.readRawExact(100), /délai de lecture absolu dépassé/);
    conn.close();
  } finally {
    srv.close();
  }
}
