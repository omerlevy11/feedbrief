// timeAgo says how long ago a story was published, in a few words, or
// null when the feed gave no date. Times in the future (clock skew) count
// as just now.
export function timeAgo(iso: string | null, now: Date = new Date()): string | null {
  if (!iso) return null;
  const minutes = Math.floor((now.getTime() - new Date(iso).getTime()) / 60000);
  if (minutes < 1) return 'Just now';
  if (minutes < 60) return `${minutes} min ago`;
  const hours = Math.floor(minutes / 60);
  if (hours < 24) return `${hours} h ago`;
  if (hours < 48) return 'Yesterday';
  return `${Math.floor(hours / 24)} days ago`;
}
