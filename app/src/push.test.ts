import type { Client } from './api';
import { createPush, type PushEnv } from './push.web';

const KEY = 'BAEC'; // base64url of bytes 4, 1, 2

type FakeSub = { endpoint: string; options: { applicationServerKey: ArrayBuffer }; toJSON: () => object; unsubscribe: jest.Mock };

function fakeEnv(opts: { supported?: boolean; ios?: boolean; standalone?: boolean; permission?: NotificationPermission; subscribed?: boolean } = {}) {
  let sub: FakeSub | null = null;
  const makeSub = (key: Uint8Array): FakeSub => ({
    endpoint: 'https://web.push.apple.com/abc',
    options: { applicationServerKey: key.buffer as ArrayBuffer },
    toJSON: () => ({ endpoint: 'https://web.push.apple.com/abc', keys: { p256dh: 'p', auth: 'a' } }),
    unsubscribe: jest.fn(async () => {
      sub = null;
      return true;
    }),
  });
  if (opts.subscribed) sub = makeSub(new Uint8Array([4, 1, 2]));
  const pushManager = {
    getSubscription: jest.fn(async () => sub),
    subscribe: jest.fn(async ({ applicationServerKey }: { applicationServerKey: Uint8Array }) => {
      sub = makeSub(applicationServerKey);
      return sub;
    }),
  };
  const env: PushEnv = {
    supported: opts.supported ?? true,
    ios: opts.ios ?? true,
    standalone: opts.standalone ?? true,
    permission: () => opts.permission ?? 'default',
    register: jest.fn(async () => ({ pushManager }) as unknown as ServiceWorkerRegistration),
    appUrl: 'https://f.example/',
  };
  return { env, pushManager, current: () => sub, setSub: (k: Uint8Array) => (sub = makeSub(k)) };
}

function fakeClient() {
  return {
    getPushKey: jest.fn(async () => KEY),
    savePushSubscription: jest.fn(async () => {}),
    deletePushSubscription: jest.fn(async () => {}),
  } as unknown as Client & { savePushSubscription: jest.Mock; deletePushSubscription: jest.Mock };
}

test('in an iPhone Safari tab it asks for the Home Screen first', async () => {
  const { env } = fakeEnv({ supported: false, standalone: false });
  expect(await createPush(env).status(fakeClient())).toBe('needs-home-screen');
});

test('a browser without push is unsupported', async () => {
  const { env } = fakeEnv({ supported: false, ios: false });
  expect(await createPush(env).status(fakeClient())).toBe('unsupported');
});

test('blocked notifications show as blocked', async () => {
  const { env } = fakeEnv({ permission: 'denied' });
  expect(await createPush(env).status(fakeClient())).toBe('blocked');
});

test('turning on subscribes with the server key and saves it with the topics', async () => {
  const { env, pushManager } = fakeEnv();
  const client = fakeClient();
  const push = createPush(env);
  expect(await push.status(client)).toBe('off');

  expect(await push.turnOn(client, ['tech'])).toBe('on');

  expect(pushManager.subscribe).toHaveBeenCalledWith({ userVisibleOnly: true, applicationServerKey: new Uint8Array([4, 1, 2]) });
  expect(client.savePushSubscription).toHaveBeenCalledWith(
    { endpoint: 'https://web.push.apple.com/abc', keys: { p256dh: 'p', auth: 'a' } },
    ['tech'],
    'https://f.example/',
  );
});

test('turning off unsubscribes and tells the server', async () => {
  const { env, current } = fakeEnv({ subscribed: true });
  const client = fakeClient();
  const push = createPush(env);
  expect(await push.status(client)).toBe('on');

  expect(await push.turnOff(client)).toBe('off');

  expect(current()).toBeNull();
  expect(client.deletePushSubscription).toHaveBeenCalledWith('https://web.push.apple.com/abc');
});

test('opening the app sends the subscription again, with the current topics', async () => {
  const { env } = fakeEnv({ subscribed: true, permission: 'granted' });
  const client = fakeClient();

  await createPush(env).resync(client, ['world']);

  expect(client.savePushSubscription).toHaveBeenCalledWith(expect.anything(), ['world'], 'https://f.example/');
});

test('a subscription made with an old server key is dropped instead', async () => {
  const { env, current, setSub } = fakeEnv({ permission: 'granted' });
  setSub(new Uint8Array([4, 9, 9]));
  const client = fakeClient();

  await createPush(env).resync(client, []);

  expect(current()).toBeNull();
  expect(client.savePushSubscription).not.toHaveBeenCalled();
});

function decodeCode(code: string) {
  const b64 = code.replace(/-/g, '+').replace(/_/g, '/');
  return JSON.parse(atob(b64 + '='.repeat((4 - (b64.length % 4)) % 4)));
}

test('the setup code holds the subscription, topics and app address', async () => {
  const { env } = fakeEnv({ subscribed: true, permission: 'granted' });
  const code = await createPush(env).setupCode(fakeClient(), ['tech']);

  expect(code).toMatch(/^[A-Za-z0-9_-]+$/);
  expect(decodeCode(code!)).toEqual({
    endpoint: 'https://web.push.apple.com/abc',
    keys: { p256dh: 'p', auth: 'a' },
    topics: ['tech'],
    app_url: 'https://f.example/',
  });
});

test('there is no setup code without a subscription', async () => {
  const { env } = fakeEnv();
  expect(await createPush(env).setupCode(fakeClient(), [])).toBeNull();
});
