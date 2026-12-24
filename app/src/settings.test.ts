import * as SecureStore from 'expo-secure-store';

import { clearSettings, loadSettings, loadTopics, parseServerUrl, saveSettings, saveTopics } from './settings';

jest.mock('expo-secure-store', () => {
  const store = new Map<string, string>();
  return {
    getItemAsync: jest.fn(async (k: string) => store.get(k) ?? null),
    setItemAsync: jest.fn(async (k: string, v: string) => {
      store.set(k, v);
    }),
    deleteItemAsync: jest.fn(async (k: string) => {
      store.delete(k);
    }),
  };
});

describe('parseServerUrl', () => {
  test.each([
    ['https://feedbrief.onrender.com', 'https://feedbrief.onrender.com'],
    ['  https://feedbrief.onrender.com/  ', 'https://feedbrief.onrender.com'],
    ['feedbrief.onrender.com', 'https://feedbrief.onrender.com'],
    ['http://localhost:8080', 'http://localhost:8080'],
    ['http://192.168.1.20:8080/', 'http://192.168.1.20:8080'],
  ])('%s becomes %s', (input, want) => {
    expect(parseServerUrl(input)).toBe(want);
  });

  test.each(['', 'http://feedbrief.onrender.com', 'ftp://x.com', 'https://', 'not a url'])(
    '%s is rejected',
    (input) => {
      expect(parseServerUrl(input)).toBeNull();
    },
  );
});

test('settings round-trip through the secure store and can be cleared', async () => {
  expect(await loadSettings()).toBeNull();

  await saveSettings({ serverUrl: 'https://h.example.com', token: 's3cret' });
  expect(await loadSettings()).toEqual({ serverUrl: 'https://h.example.com', token: 's3cret' });
  expect(SecureStore.setItemAsync).toHaveBeenCalled();

  await clearSettings();
  expect(await loadSettings()).toBeNull();
});

test('chosen topics round-trip and default to all', async () => {
  expect(await loadTopics()).toEqual([]);
  await saveTopics(['world', 'tech']);
  expect(await loadTopics()).toEqual(['world', 'tech']);
});
