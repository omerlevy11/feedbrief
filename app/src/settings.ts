// Where the app keeps the server address and token: the device's secure
// store (Keychain on iPhone, Keystore on Android). settings.web.ts is the
// browser version.
import * as SecureStore from 'expo-secure-store';

import { parseTopics } from './topicsFormat';

export { parseServerUrl } from './serverUrl';

export type Settings = { serverUrl: string; token: string };

const URL_KEY = 'feedbrief.serverUrl';
const TOKEN_KEY = 'feedbrief.token';

export async function loadSettings(): Promise<Settings | null> {
  const [serverUrl, token] = await Promise.all([
    SecureStore.getItemAsync(URL_KEY),
    SecureStore.getItemAsync(TOKEN_KEY),
  ]);
  return serverUrl && token ? { serverUrl, token } : null;
}

export async function saveSettings(s: Settings): Promise<void> {
  await SecureStore.setItemAsync(URL_KEY, s.serverUrl);
  await SecureStore.setItemAsync(TOKEN_KEY, s.token);
}

export async function clearSettings(): Promise<void> {
  await SecureStore.deleteItemAsync(URL_KEY);
  await SecureStore.deleteItemAsync(TOKEN_KEY);
}

const TOPICS_KEY = 'feedbrief.topics';

// loadTopics returns the topics chosen in the picker; empty means all.
export async function loadTopics(): Promise<string[]> {
  return parseTopics(await SecureStore.getItemAsync(TOPICS_KEY));
}

export async function saveTopics(topics: string[]): Promise<void> {
  await SecureStore.setItemAsync(TOPICS_KEY, JSON.stringify(topics));
}
