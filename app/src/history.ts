import AsyncStorage from '@react-native-async-storage/async-storage';

// What the app remembers between visits: which stories Today has shown and
// which ones were opened. It lives on the device only.

// How many story ids each list keeps; a day of feeds is about 200 stories.
export const HISTORY_LIMIT = 1000;

export type History = {
  // Ids shown on Today on earlier visits, or null before the first visit.
  seen: string[] | null;
  // Ids of stories opened.
  read: string[];
};

// remember adds ids to list, oldest first, once each, and keeps the newest
// HISTORY_LIMIT.
export function remember(list: string[], ids: string[]): string[] {
  const out = [...list];
  const have = new Set(list);
  for (const id of ids) {
    if (!have.has(id)) {
      have.add(id);
      out.push(id);
    }
  }
  return out.slice(-HISTORY_LIMIT);
}

// newSince returns the ids in current that earlier visits didn't show. On the
// first visit nothing is new, since everything would be.
export function newSince(seen: string[] | null, current: string[]): Set<string> {
  if (!seen) return new Set();
  const before = new Set(seen);
  return new Set(current.filter((id) => !before.has(id)));
}

function ids(v: unknown): string[] {
  return Array.isArray(v) ? v.filter((x): x is string => typeof x === 'string') : [];
}

export function parseHistory(raw: string | null): History {
  if (!raw) return { seen: null, read: [] };
  try {
    const v = JSON.parse(raw) as { seen?: unknown; read?: unknown };
    return { seen: Array.isArray(v.seen) ? ids(v.seen) : null, read: ids(v.read) };
  } catch {
    return { seen: null, read: [] };
  }
}

const KEY = 'feedbrief.history';

export async function loadHistory(): Promise<History> {
  return parseHistory(await AsyncStorage.getItem(KEY));
}

export async function saveHistory(h: History): Promise<void> {
  await AsyncStorage.setItem(KEY, JSON.stringify(h));
}
