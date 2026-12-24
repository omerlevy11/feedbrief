// Browser version of settings.ts: expo-secure-store has no web support, so
// the address and token go in this site's localStorage.
import type { Settings } from './settings';

export { parseServerUrl } from './serverUrl';
export type { Settings };

const KEY = 'feedbrief.settings';

export async function loadSettings(): Promise<Settings | null> {
  const raw = globalThis.localStorage?.getItem(KEY);
  if (!raw) return null;
  try {
    const s = JSON.parse(raw) as Partial<Settings>;
    return s.serverUrl && s.token ? { serverUrl: s.serverUrl, token: s.token } : null;
  } catch {
    return null;
  }
}

export async function saveSettings(s: Settings): Promise<void> {
  globalThis.localStorage?.setItem(KEY, JSON.stringify(s));
}

export async function clearSettings(): Promise<void> {
  globalThis.localStorage?.removeItem(KEY);
}
