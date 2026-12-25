// The native app has no morning notification yet; only the website does.
import type { Client } from './api';

export type PushStatus = 'unsupported' | 'needs-home-screen' | 'blocked' | 'off' | 'on';

export const push = {
  async status(_client: Client): Promise<PushStatus> {
    return 'unsupported';
  },
  async turnOn(_client: Client, _topics: string[]): Promise<PushStatus> {
    return 'unsupported';
  },
  async turnOff(_client: Client): Promise<PushStatus> {
    return 'unsupported';
  },
  async resync(_client: Client, _topics: string[]): Promise<void> {},
  async setupCode(_client: Client, _topics: string[]): Promise<string | null> {
    return null;
  },
};
