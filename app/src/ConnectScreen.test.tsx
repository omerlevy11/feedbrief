import { fireEvent, render, screen } from '@testing-library/react-native';

import { ApiError } from './api';
import { ConnectScreen } from './ConnectScreen';

async function setup(check: (url: string, token: string) => Promise<void>) {
  const onConnected = jest.fn();
  await render(<ConnectScreen check={check} onConnected={onConnected} />);
  return { onConnected };
}

async function fillAndSubmit(url: string, token: string) {
  await fireEvent.changeText(screen.getByLabelText('Server address'), url);
  await fireEvent.changeText(screen.getByLabelText('Token'), token);
  await fireEvent.press(screen.getByRole('button', { name: 'Connect' }));
}

test('connects with a working address and token', async () => {
  const check = jest.fn(async () => {});
  const { onConnected } = await setup(check);

  await fillAndSubmit('feedbrief.onrender.com/', ' s3cret ');

  expect(check).toHaveBeenCalledWith('https://feedbrief.onrender.com', 's3cret');
  expect(onConnected).toHaveBeenCalledWith({ serverUrl: 'https://feedbrief.onrender.com', token: 's3cret' });
});

test('rejects a plain http address on the internet', async () => {
  const check = jest.fn(async () => {});
  const { onConnected } = await setup(check);

  await fillAndSubmit('http://feedbrief.onrender.com', 's3cret');

  expect(await screen.findByText(/https address/)).toBeOnTheScreen();
  expect(check).not.toHaveBeenCalled();
  expect(onConnected).not.toHaveBeenCalled();
});

test('asks for a token', async () => {
  const check = jest.fn(async () => {});
  await setup(check);

  await fillAndSubmit('https://h.example.com', '  ');

  expect(await screen.findByText('Enter the token.')).toBeOnTheScreen();
  expect(check).not.toHaveBeenCalled();
});

test.each([
  [new ApiError('unauthorized', 'unauthorized', 401), /token is wrong/],
  [new ApiError('network', 'Network request failed'), /Can't reach the server/],
  [new ApiError('server', 'HTTP 500', 500), /server answered with an error/],
])('shows a message when the check fails (%#)', async (err, message) => {
  const { onConnected } = await setup(async () => {
    throw err;
  });

  await fillAndSubmit('https://h.example.com', 's3cret');

  expect(await screen.findByText(message)).toBeOnTheScreen();
  expect(onConnected).not.toHaveBeenCalled();
});

test('accepts a server that is still waking up', async () => {
  const { onConnected } = await setup(async () => {
    throw new ApiError('not_ready', 'the first refresh has not finished yet', 503);
  });

  await fillAndSubmit('https://h.example.com', 's3cret');

  expect(onConnected).toHaveBeenCalled();
});
