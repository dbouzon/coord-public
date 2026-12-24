import * as assert from 'node:assert';
import Module = require('node:module');

interface VscodeSimule {
  window: {
    showInputBox: (options?: unknown) => Promise<string | undefined>;
    showInformationMessage: (message: string) => Promise<unknown>;
  };
}

async function avecVscodeSimule<T>(vscodeSimule: VscodeSimule, fn: () => Promise<T>): Promise<T> {
  const m = Module as unknown as { _load: (request: string, ...rest: unknown[]) => unknown };
  const original = m._load;
  m._load = function (request: string, ...rest: unknown[]): unknown {
    if (request === 'vscode') {
      return vscodeSimule;
    }
    return original.call(this, request, ...rest);
  };
  try {
    delete require.cache[require.resolve('../src/commands/setSecret')];
    return await fn();
  } finally {
    m._load = original;
    delete require.cache[require.resolve('../src/commands/setSecret')];
  }
}

export async function testSetSecretStockeLeSecretSaisi(): Promise<void> {
  const secretValide = 'BwkJCQgJCQgJCQgJCQgJCQgJCQgJCQgJCQgJCQgJCQg=';
  const infos: string[] = [];
  let optionsSaisie: { validateInput?: (value: string) => string | undefined } | undefined;
  const vscodeSimule: VscodeSimule = {
    window: {
      showInputBox: async (options?: unknown) => {
        optionsSaisie = options as typeof optionsSaisie;
        return secretValide;
      },
      showInformationMessage: async (message: string) => {
        infos.push(message);
        return undefined;
      }
    }
  };
  const stocke: string[] = [];
  const session = { storeSecret: async (s: string): Promise<void> => { stocke.push(s); } };
  await avecVscodeSimule(vscodeSimule, async () => {
    const mod = require('../src/commands/setSecret') as { setSecretCommand: (s: typeof session) => Promise<void> };
    await mod.setSecretCommand(session);
  });
  assert.deepStrictEqual(stocke, [secretValide]);
  assert.strictEqual(infos.length, 1);
  assert.match(infos[0], /secret enregistr/i);
  assert.strictEqual(optionsSaisie?.validateInput?.('trop-court'), 'Secret invalide : 32 octets attendus');
  assert.strictEqual(optionsSaisie?.validateInput?.(secretValide), undefined);
}

export async function testSetSecretAnnuleSansSecret(): Promise<void> {
  const vscodeSimule: VscodeSimule = {
    window: {
      showInputBox: async () => undefined,
      showInformationMessage: async () => undefined
    }
  };
  const stocke: string[] = [];
  const session = { storeSecret: async (s: string): Promise<void> => { stocke.push(s); } };
  await avecVscodeSimule(vscodeSimule, async () => {
    const mod = require('../src/commands/setSecret') as { setSecretCommand: (s: typeof session) => Promise<void> };
    await mod.setSecretCommand(session);
  });
  assert.deepStrictEqual(stocke, []);
}
