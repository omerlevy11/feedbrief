import { fireEvent, render, screen } from '@testing-library/react-native';

import { ApiError, type Client, type Topic } from './api';
import { type Morning, TopicsScreen } from './TopicsScreen';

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

test('with all topics showing, every switch is on', async () => {
  await render(<TopicsScreen client={client(topics)} selected={[]} onChange={jest.fn()} onDone={jest.fn()} />);

  expect(await screen.findByRole('switch', { name: 'World' })).toHaveProp('value', true);
  expect(screen.getByRole('switch', { name: 'Tech' })).toHaveProp('value', true);
});

test('turning one off from all keeps the rest', async () => {
  const onChange = jest.fn();
  await render(<TopicsScreen client={client(topics)} selected={[]} onChange={onChange} onDone={jest.fn()} />);

  await fireEvent(await screen.findByRole('switch', { name: 'Tech' }), 'valueChange', false);

  expect(onChange).toHaveBeenLastCalledWith(['world']);
});

test('turning the last one back on goes back to all', async () => {
  const onChange = jest.fn();
  await render(<TopicsScreen client={client(topics)} selected={['world']} onChange={onChange} onDone={jest.fn()} />);

  expect(await screen.findByRole('switch', { name: 'Tech' })).toHaveProp('value', false);
  await fireEvent(screen.getByRole('switch', { name: 'Tech' }), 'valueChange', true);

  expect(onChange).toHaveBeenLastCalledWith([]);
});

test('the last topic showing cannot be turned off', async () => {
  await render(<TopicsScreen client={client(topics)} selected={['world']} onChange={jest.fn()} onDone={jest.fn()} />);

  expect(await screen.findByRole('switch', { name: 'World' })).toBeDisabled();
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

function morning(over: Partial<Morning> = {}): Morning {
  return { status: 'off', busy: false, error: null, onChange: jest.fn(), onTest: jest.fn(), setupCode: null, copy: null, onCopyCode: jest.fn(), ...over };
}

test('the morning switch turns the notification on', async () => {
  const m = morning();
  await render(<TopicsScreen client={client(topics)} selected={[]} onChange={jest.fn()} onDone={jest.fn()} morning={m} />);

  expect(screen.getByText('Your top 3 stories at 7:00 every morning.')).toBeOnTheScreen();
  await fireEvent(screen.getByRole('switch', { name: 'Morning headlines' }), 'valueChange', true);

  expect(m.onChange).toHaveBeenCalledWith(true);
  expect(screen.queryByRole('button', { name: 'Send a test now' })).toBeNull();
});

test('when it is on, a test can be sent', async () => {
  const m = morning({ status: 'on' });
  await render(<TopicsScreen client={client(topics)} selected={[]} onChange={jest.fn()} onDone={jest.fn()} morning={m} />);

  expect(screen.getByRole('switch', { name: 'Morning headlines' })).toHaveProp('value', true);
  await fireEvent.press(screen.getByRole('button', { name: 'Send a test now' }));

  expect(m.onTest).toHaveBeenCalled();
});

test('in a Safari tab it explains the Home Screen step instead of a switch', async () => {
  await render(
    <TopicsScreen client={client(topics)} selected={[]} onChange={jest.fn()} onDone={jest.fn()} morning={morning({ status: 'needs-home-screen' })} />,
  );

  expect(screen.getByText(/Add to Home Screen/)).toBeOnTheScreen();
  expect(screen.queryByRole('switch', { name: 'Morning headlines' })).toBeNull();
});

test('blocked notifications point to Settings', async () => {
  await render(
    <TopicsScreen client={client(topics)} selected={[]} onChange={jest.fn()} onDone={jest.fn()} morning={morning({ status: 'blocked' })} />,
  );

  expect(screen.getByText(/Settings > Notifications/)).toBeOnTheScreen();
});

test('without push support there is no morning section', async () => {
  await render(
    <TopicsScreen client={client(topics)} selected={[]} onChange={jest.fn()} onDone={jest.fn()} morning={morning({ status: 'unsupported' })} />,
  );

  expect(screen.queryByText('Morning headlines')).toBeNull();
});

test('when it is on, the setup code can be copied, with where to paste it', async () => {
  const m = morning({ status: 'on', setupCode: 'abc', onCopyCode: jest.fn() });
  await render(<TopicsScreen client={client(topics)} selected={[]} onChange={jest.fn()} onDone={jest.fn()} morning={m} />);

  await fireEvent.press(screen.getByRole('button', { name: 'Copy setup code' }));

  expect(m.onCopyCode).toHaveBeenCalled();
  expect(screen.getByText(/FEEDBRIEF_PUSH_DEVICES/)).toBeOnTheScreen();
});

test('if copying fails, the code is shown to copy by hand', async () => {
  const m = morning({ status: 'on', setupCode: 'abc123', copy: 'failed' });
  await render(<TopicsScreen client={client(topics)} selected={[]} onChange={jest.fn()} onDone={jest.fn()} morning={m} />);

  expect(screen.getByText('abc123')).toBeOnTheScreen();
});
