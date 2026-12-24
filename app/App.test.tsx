import { fireEvent, render, screen } from '@testing-library/react-native';

import App from './App';
import * as settings from './src/settings';

jest.mock('./src/settings', () => ({
  ...jest.requireActual('./src/settings'),
  loadSettings: jest.fn(),
  saveSettings: jest.fn(async () => {}),
  clearSettings: jest.fn(async () => {}),
}));

jest.mock('./src/api', () => {
  const actual = jest.requireActual('./src/api');
  return {
    ...actual,
    createClient: () => ({
      getDigest: async () => {
        throw new actual.ApiError('unauthorized', 'unauthorized', 401);
      },
      getStory: jest.fn(),
      getTopics: jest.fn(),
    }),
  };
});

const loadSettings = settings.loadSettings as jest.Mock;

test('asks to connect when nothing is saved', async () => {
  loadSettings.mockResolvedValue(null);
  await render(<App />);
  expect(await screen.findByText('Connect to your server')).toBeOnTheScreen();
});

test('shows Today for the saved server, and disconnecting goes back to connect', async () => {
  loadSettings.mockResolvedValue({ serverUrl: 'https://h.example.com', token: 'wrong' });
  await render(<App />);

  expect(await screen.findByText(/token is wrong/)).toBeOnTheScreen();
  await fireEvent.press(screen.getByRole('button', { name: 'Disconnect' }));

  expect(settings.clearSettings).toHaveBeenCalled();
  expect(await screen.findByText('Connect to your server')).toBeOnTheScreen();
});
