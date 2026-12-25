import AsyncStorage from '@react-native-async-storage/async-storage';

import type { Digest } from './api';

// The last digest loaded, kept on the device so Today opens at once, even
// offline or while a sleeping server wakes. Only one is kept, for the
// topics it was loaded with.

const KEY = 'feedbrief.lastDigest';

type Stored = { topics: string; digest: Digest };

export function parseCachedDigest(raw: string | null, topics: string): Digest | null {
  if (!raw) return null;
  try {
    const v = JSON.parse(raw) as Partial<Stored>;
    const d = v?.digest;
    if (v?.topics !== topics || !d || typeof d.updatedAt !== 'string' || !Array.isArray(d.stories) || !Array.isArray(d.failedFeeds)) {
      return null;
    }
    return d;
  } catch {
    return null;
  }
}

export async function loadCachedDigest(topics: string[]): Promise<Digest | null> {
  return parseCachedDigest(await AsyncStorage.getItem(KEY), topics.join(','));
}

export async function storeCachedDigest(topics: string[], digest: Digest): Promise<void> {
  const stored: Stored = { topics: topics.join(','), digest };
  await AsyncStorage.setItem(KEY, JSON.stringify(stored));
}
