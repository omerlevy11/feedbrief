import { useEffect, useState } from 'react';

import type { Client } from './api';
import { push, type PushStatus } from './push';
import type { Morning } from './TopicsScreen';

// The morning notification's state for the Topics screen. Opening the app,
// or changing topics, sends the subscription again so the server has it
// after a restart and knows the topics.
export function useMorning(client: Client | null, topics: string[]): Morning {
  const [status, setStatus] = useState<PushStatus | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    if (!client) return;
    let current = true;
    push.status(client).then(
      (s) => current && setStatus(s),
      () => current && setStatus('unsupported'),
    );
    return () => {
      current = false;
    };
  }, [client]);

  const topicKey = topics.join(',');
  useEffect(() => {
    if (!client) return;
    push.resync(client, topicKey ? topicKey.split(',') : []).catch(() => {});
  }, [client, topicKey]);

  async function run(action: (c: Client) => Promise<void>, failure: string) {
    if (!client) return;
    setBusy(true);
    setError(null);
    try {
      await action(client);
    } catch {
      setError(failure);
    } finally {
      setBusy(false);
    }
  }

  return {
    status,
    busy,
    error,
    onChange: (on) =>
      run(async (c) => {
        setStatus(await (on ? push.turnOn(c, topics) : push.turnOff(c)));
      }, "Couldn't change the morning notification. Try again."),
    onTest: () =>
      run(async (c) => {
        await c.sendTestPush();
      }, "Couldn't send a test. Try again."),
  };
}
