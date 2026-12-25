import type { Story } from './api';
import { searchStories } from './search';

function story(over: Partial<Story>): Story {
  return {
    id: 'id',
    title: 'Title',
    url: 'https://example.com/1',
    source: 'BBC World',
    category: 'world',
    publishedAt: null,
    summary: '',
    imageUrl: null,
    alsoReportedBy: [],
    confirmedBy: 1,
    ...over,
  };
}

const stories = [
  story({ id: 'a', title: 'Quake hits Japan coast', summary: 'A strong earthquake struck.' }),
  story({ id: 'b', title: 'New chip announced', summary: 'Faster phones in Japan next year.', source: 'BBC Technology' }),
  story({ id: 'c', title: 'Café prices rise', source: 'The Guardian Business' }),
];

const ids = (q: string) => searchStories(stories, q).map((s) => s.id);

test('finds words in the headline or the summary, in the server order', () => {
  expect(ids('japan')).toEqual(['a', 'b']);
  expect(ids('earthquake')).toEqual(['a']);
});

test('needs every word to match', () => {
  expect(ids('japan chip')).toEqual(['b']);
});

test('ignores case and accents', () => {
  expect(ids('CAFE')).toEqual(['c']);
});

test('finds stories by outlet', () => {
  expect(ids('guardian')).toEqual(['c']);
});

test('an empty search finds nothing', () => {
  expect(ids('   ')).toEqual([]);
});
