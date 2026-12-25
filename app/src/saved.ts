import AsyncStorage from '@react-native-async-storage/async-storage';

import type { Story } from './api';

// Saved stories are kept whole on the device, because the server only
// serves the last day's stories.

// How many saved stories are kept; saving more drops the oldest.
export const SAVED_LIMIT = 200;

// toggleSaved saves story at the top of the list, or removes it if it is
// already saved.
export function toggleSaved(list: Story[], story: Story): Story[] {
  if (list.some((s) => s.id === story.id)) return list.filter((s) => s.id !== story.id);
  return [story, ...list].slice(0, SAVED_LIMIT);
}

function isStory(v: unknown): v is Story {
  if (typeof v !== 'object' || v === null) return false;
  const s = v as Record<string, unknown>;
  return ['id', 'title', 'url', 'source'].every((k) => typeof s[k] === 'string');
}

export function parseSaved(raw: string | null): Story[] {
  if (!raw) return [];
  try {
    const v: unknown = JSON.parse(raw);
    return Array.isArray(v) ? v.filter(isStory) : [];
  } catch {
    return [];
  }
}

const KEY = 'feedbrief.saved';

export async function loadSaved(): Promise<Story[]> {
  return parseSaved(await AsyncStorage.getItem(KEY));
}

export async function storeSaved(list: Story[]): Promise<void> {
  await AsyncStorage.setItem(KEY, JSON.stringify(list));
}
