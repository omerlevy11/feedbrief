// Web Push for the morning notification. On an iPhone it needs the site
// added to the Home Screen; Safari tabs there have no push.
import type { Client } from './api';

export type PushStatus = 'unsupported' | 'needs-home-screen' | 'blocked' | 'off' | 'on';

export type PushEnv = {
  supported: boolean;
  ios: boolean;
  standalone: boolean;
  permission: () => NotificationPermission;
  register: () => Promise<ServiceWorkerRegistration>;
  appUrl: string;
};

function keyBytes(key: string): Uint8Array {
  const b64 = key.replace(/-/g, '+').replace(/_/g, '/');
  const raw = atob(b64 + '='.repeat((4 - (b64.length % 4)) % 4));
  return Uint8Array.from(raw, (c) => c.charCodeAt(0));
}

function sameKey(a: ArrayBuffer | null | undefined, b: Uint8Array): boolean {
  if (!a) return false;
  const x = new Uint8Array(a);
  return x.length === b.length && x.every((v, i) => v === b[i]);
}

export function createPush(env: PushEnv) {
  // Loaded by status(), so turnOn() can subscribe straight from the tap:
  // Safari wants subscribe() called within the tap's handler.
  let reg: ServiceWorkerRegistration | null = null;
  let key: Uint8Array | null = null;

  async function prepare(client: Client) {
    reg ??= await env.register();
    key ??= keyBytes(await client.getPushKey());
    return { reg, key };
  }

  return {
    async status(client: Client): Promise<PushStatus> {
      if (!env.supported) return env.ios && !env.standalone ? 'needs-home-screen' : 'unsupported';
      if (env.permission() === 'denied') return 'blocked';
      const { reg } = await prepare(client);
      return (await reg.pushManager.getSubscription()) ? 'on' : 'off';
    },

    async turnOn(client: Client, topics: string[]): Promise<PushStatus> {
      // No await before subscribe() when status() already prepared both.
      const ready = reg && key ? { reg, key } : await prepare(client);
      let sub: PushSubscription;
      try {
        sub = await ready.reg.pushManager.subscribe({ userVisibleOnly: true, applicationServerKey: ready.key as BufferSource });
      } catch (e) {
        if (env.permission() === 'denied') return 'blocked';
        throw e;
      }
      await client.savePushSubscription(sub.toJSON(), topics, env.appUrl);
      return 'on';
    },

    async turnOff(client: Client): Promise<PushStatus> {
      const { reg } = await prepare(client);
      const sub = await reg.pushManager.getSubscription();
      if (sub) {
        await sub.unsubscribe();
        await client.deletePushSubscription(sub.endpoint);
      }
      return 'off';
    },

    // A setup code is this device's subscription, topics and address as
    // base64url JSON. Saved in the server's FEEDBRIEF_PUSH_DEVICES setting,
    // it keeps the device subscribed across server restarts.
    async setupCode(client: Client, topics: string[]): Promise<string | null> {
      if (!env.supported) return null;
      const { reg } = await prepare(client);
      const sub = await reg.pushManager.getSubscription();
      if (!sub) return null;
      const json = JSON.stringify({ ...sub.toJSON(), topics, app_url: env.appUrl });
      const bytes = new TextEncoder().encode(json);
      return btoa(String.fromCharCode(...bytes))
        .replace(/\+/g, '-')
        .replace(/\//g, '_')
        .replace(/=+$/, '');
    },

    // The server keeps subscriptions in memory, so the app sends its own
    // again on every open, with the topics it shows now.
    async resync(client: Client, topics: string[]): Promise<void> {
      if (!env.supported || env.permission() !== 'granted') return;
      const { reg, key } = await prepare(client);
      const sub = await reg.pushManager.getSubscription();
      if (!sub) return;
      if (!sameKey(sub.options.applicationServerKey, key)) {
        // Made with an old server key (the token changed); it can't work.
        await sub.unsubscribe();
        return;
      }
      await client.savePushSubscription(sub.toJSON(), topics, env.appUrl);
    },
  };
}

function browserEnv(): PushEnv {
  const supported =
    typeof window !== 'undefined' && typeof navigator !== 'undefined' && 'serviceWorker' in navigator && 'PushManager' in window && 'Notification' in window;
  return {
    supported,
    ios: typeof navigator !== 'undefined' && /iPhone|iPad|iPod/.test(navigator.userAgent),
    standalone:
      typeof window !== 'undefined' &&
      ((navigator as { standalone?: boolean }).standalone === true ||
        window.matchMedia?.('(display-mode: standalone)').matches === true),
    permission: () => (supported ? Notification.permission : 'denied'),
    register: () => navigator.serviceWorker.register('/sw.js'),
    appUrl: typeof window !== 'undefined' && window.location ? window.location.origin + '/' : '',
  };
}

export const push = createPush(browserEnv());
