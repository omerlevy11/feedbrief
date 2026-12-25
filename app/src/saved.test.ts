import type { Story } from './api';
import { SAVED_LIMIT, parseSaved, toggleSaved } from './saved';

function story(id: string): Story {
  return {
    id,
    title: `Story ${id}`,
    url: `https://example.com/${id}`,
    source: 'BBC World',
    category: 'world',
    publishedAt: null,
    summary: '',
    imageUrl: null,
    alsoReportedBy: [],
    confirmedBy: 1,
  };
}

test('saving puts the story first, saving again removes it', () => {
  const once = toggleSaved([story('a')], story('b'));
  expect(once.map((s) => s.id)).toEqual(['b', 'a']);
  expect(toggleSaved(once, story('a')).map((s) => s.id)).toEqual(['b']);
});

test('keeps at most the newest saved stories', () => {
  let list: Story[] = [];
  for (let i = 0; i < SAVED_LIMIT + 3; i++) list = toggleSaved(list, story(`s${i}`));
  expect(list).toHaveLength(SAVED_LIMIT);
  expect(list[0].id).toBe(`s${SAVED_LIMIT + 2}`);
});

test('reads saved stories and drops anything that is not a story', () => {
  const raw = JSON.stringify([story('a'), { id: 'x' }, 'junk']);
  expect(parseSaved(raw).map((s) => s.id)).toEqual(['a']);
  expect(parseSaved(null)).toEqual([]);
  expect(parseSaved('not json')).toEqual([]);
});
