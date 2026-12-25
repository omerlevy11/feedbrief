import { act, renderHook, waitFor } from '@testing-library/react-native';

import type { Client } from './api';
import { push } from './push';
import { useMorning } from './useMorning';

jest.mock('./push', () => ({
  push: { status: jest.fn(), turnOn: jest.fn(), turnOff: jest.fn(), resync: jest.fn(), setupCode: jest.fn() },
}));
const mocked = push as jest.Mocked<typeof push>;

const client = { sendTestPush: jest.fn(async () => 1) } as unknown as Client;

beforeEach(() => {
  jest.clearAllMocks();
  mocked.status.mockResolvedValue('off');
  mocked.resync.mockResolvedValue();
  mocked.setupCode.mockResolvedValue(null);
});

test('loads the status and sends the subscription again with the topics', async () => {
  mocked.status.mockResolvedValue('on');
  const { result } = await renderHook(() => useMorning(client, ['tech']));

  await waitFor(() => expect(result.current.status).toBe('on'));
  expect(mocked.resync).toHaveBeenCalledWith(client, ['tech']);
});

test('turning on updates the status', async () => {
  mocked.turnOn.mockResolvedValue('on');
  const { result } = await renderHook(() => useMorning(client, []));
  await waitFor(() => expect(result.current.status).toBe('off'));

  await act(async () => result.current.onChange(true));

  expect(mocked.turnOn).toHaveBeenCalledWith(client, []);
  expect(result.current.status).toBe('on');
});

test('a failure is shown, not thrown', async () => {
  mocked.turnOn.mockRejectedValue(new Error('push service down'));
  const { result } = await renderHook(() => useMorning(client, []));
  await waitFor(() => expect(result.current.status).toBe('off'));

  await act(async () => result.current.onChange(true));

  expect(result.current.error).toBe("Couldn't change the morning notification. Try again.");
  expect(result.current.busy).toBe(false);
});

test('a test send asks the server', async () => {
  const { result } = await renderHook(() => useMorning(client, []));
  await act(async () => result.current.onTest());
  expect(client.sendTestPush).toHaveBeenCalled();
});

test('once on, the setup code is ready to copy straight from the tap', async () => {
  mocked.status.mockResolvedValue('on');
  mocked.setupCode.mockResolvedValue('CODE');
  const writeText = jest.fn(async () => {});
  Object.assign(globalThis, { navigator: { clipboard: { writeText } } });
  const { result } = await renderHook(() => useMorning(client, ['tech']));
  await waitFor(() => expect(result.current.setupCode).toBe('CODE'));

  await act(async () => result.current.onCopyCode());

  expect(writeText).toHaveBeenCalledWith('CODE');
  expect(result.current.copy).toBe('copied');
});
