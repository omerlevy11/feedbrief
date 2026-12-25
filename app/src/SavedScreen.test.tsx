import { fireEvent, render, screen } from '@testing-library/react-native';

import type { Story } from './api';
import { SavedScreen } from './SavedScreen';

const story: Story = {
  id: 'a',
  title: 'Quake hits coast',
  url: 'https://example.com/a',
  source: 'BBC World',
  category: 'world',
  publishedAt: null,
  summary: '',
  imageUrl: null,
  alsoReportedBy: [],
  confirmedBy: 1,
};

test('lists saved stories and opens one', async () => {
  const onOpenStory = jest.fn();
  await render(<SavedScreen stories={[story]} onOpenStory={onOpenStory} onBack={jest.fn()} />);

  await fireEvent.press(screen.getByText('Quake hits coast'));

  expect(onOpenStory).toHaveBeenCalledWith(story);
});

test('explains how to save when the list is empty', async () => {
  await render(<SavedScreen stories={[]} onOpenStory={jest.fn()} onBack={jest.fn()} />);

  expect(screen.getByText(/Nothing saved yet/)).toBeOnTheScreen();
});

test('goes back', async () => {
  const onBack = jest.fn();
  await render(<SavedScreen stories={[]} onOpenStory={jest.fn()} onBack={onBack} />);

  await fireEvent.press(screen.getByRole('button', { name: 'Back' }));

  expect(onBack).toHaveBeenCalled();
});
