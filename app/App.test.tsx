import { fireEvent, render, screen } from '@testing-library/react-native';

import App from './App';
import * as settings from './src/settings';

jest.mock('./src/settings', () => ({
  ...jest.requireActual('./src/settings'),
  loadSettings: jest.fn(),
  saveSettings: jest.fn(async () => {}),
  clearSettings: jest.fn(async () => {}),
}));

const loadSettings = settings.loadSettings as jest.Mock;

test('asks to connect when nothing is saved', async () => {
  loadSettings.mockResolvedValue(null);
  await render(<App />);
  expect(await screen.findByText('Connect to your server')).toBeOnTheScreen();
});

test('shows the saved server and can disconnect', async () => {
  loadSettings.mockResolvedValue({ serverUrl: 'https://h.example.com', token: 't' });
  await render(<App />);

  expect(await screen.findByText('Connected to https://h.example.com')).toBeOnTheScreen();
  await fireEvent.press(screen.getByRole('button', { name: 'Disconnect' }));

  expect(settings.clearSettings).toHaveBeenCalled();
  expect(await screen.findByText('Connect to your server')).toBeOnTheScreen();
});
