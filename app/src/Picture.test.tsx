import { fireEvent, render, screen } from '@testing-library/react-native';

import { Picture, largerPicture } from './Picture';

const bbc = 'https://ichef.bbci.co.uk/ace/standard/240/cpsprodpb/1971/live/d78c.jpg';

test('asks BBC for a wider version of its feed picture', () => {
  expect(largerPicture(bbc)).toBe('https://ichef.bbci.co.uk/ace/standard/976/cpsprodpb/1971/live/d78c.jpg');
});

test('leaves other pictures alone', () => {
  const guardian = 'https://i.guim.co.uk/img/media/abc/master/3572.jpg?width=700&quality=85&s=sig';
  expect(largerPicture(guardian)).toBe(guardian);
  expect(largerPicture('https://example.com/ace/standard/240/a.jpg')).toBe('https://example.com/ace/standard/240/a.jpg');
});

test('falls back to the feed picture when the wider one fails to load', async () => {
  await render(<Picture testID="p" uri={bbc} style={{ width: 10, height: 10 }} />);
  expect(screen.getByTestId('p')).toHaveProp('source', { uri: largerPicture(bbc) });

  await fireEvent(screen.getByTestId('p'), 'error');

  expect(screen.getByTestId('p')).toHaveProp('source', { uri: bbc });
});
