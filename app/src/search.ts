import type { Story } from './api';

// fold lowercases text and drops accents, so "CAFE" finds "Café".
function fold(text: string): string {
  return text.normalize('NFD').replace(/[\u0300-\u036f]/g, '').toLowerCase();
}

// searchStories returns the stories whose headline, summary or outlet holds
// every word of the query, in the order given (the server's ranking).
export function searchStories(stories: Story[], query: string): Story[] {
  const words = fold(query).split(/\s+/).filter(Boolean);
  if (words.length === 0) return [];
  return stories.filter((s) => {
    const text = fold(`${s.title} ${s.summary} ${s.source}`);
    return words.every((w) => text.includes(w));
  });
}
