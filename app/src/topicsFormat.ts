// Shared by the native and web settings modules. On the web, './settings'
// resolves to settings.web.ts, so shared code can't live in settings.ts.

export function parseTopics(raw: string | null): string[] {
  if (!raw) return [];
  try {
    const v: unknown = JSON.parse(raw);
    return Array.isArray(v) ? v.filter((t): t is string => typeof t === 'string') : [];
  } catch {
    return [];
  }
}
