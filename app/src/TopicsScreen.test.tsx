import { fireEvent, render, screen } from '@testing-library/react-native';

import { ApiError, type Client, type Topic } from './api';
import { TopicsScreen } from './TopicsScreen';

function client(getTopics: () => Promise<Topic[]>): Client {
  return { getDigest: jest.fn(), getStory: jest.fn(), getTopics: jest.fn(getTopics) } as unknown as Client;
}

const topics = async () => [
  { name: 'tech', stories: 4 },
  { name: 'world', stories: 12 },
];

test('lists the server topics with story counts', async () => {
  await render(<TopicsScreen client={client(topics)} selected={[]} onChange={jest.fn()} onDone={jest.fn()} />);

  expect(await screen.findByText('World')).toBeOnTheScreen();
  expect(screen.getByText('12 stories')).toBeOnTheScreen();
  expect(screen.getByText('Showing all topics')).toBeOnTheScreen();
});

test('turning a topic on and off updates the selection', async () => {
  const onChange = jest.fn();
  const { rerender } = await render(
    <TopicsScreen client={client(topics)} selected={[]} onChange={onChange} onDone={jest.fn()} />,
  );

  await fireEvent(await screen.findByRole('switch', { name: 'World' }), 'valueChange', true);
  expect(onChange).toHaveBeenLastCalledWith(['world']);

  await rerender(<TopicsScreen client={client(topics)} selected={['world', 'tech']} onChange={onChange} onDone={jest.fn()} />);
  await fireEvent(await screen.findByRole('switch', { name: 'Tech' }), 'valueChange', false);
  expect(onChange).toHaveBeenLastCalledWith(['world']);
});

test('shows an error when topics cannot load', async () => {
  await render(
    <TopicsScreen
      client={client(async () => {
        throw new ApiError('network', 'Network request failed');
      })}
      selected={[]}
      onChange={jest.fn()}
      onDone={jest.fn()}
    />,
  );

  expect(await screen.findByText(/Can't reach the server/)).toBeOnTheScreen();
});

test('Done closes the picker', async () => {
  const onDone = jest.fn();
  await render(<TopicsScreen client={client(topics)} selected={[]} onChange={jest.fn()} onDone={onDone} />);

  await fireEvent.press(screen.getByRole('button', { name: 'Done' }));

  expect(onDone).toHaveBeenCalled();
});
