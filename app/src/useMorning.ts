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
  const [setupCode, setSetupCode] = useState<string | null>(null);
  const [copy, setCopy] = useState<'copied' | 'failed' | null>(null);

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

  // Made ahead, so Copy writes to the clipboard straight from the tap, as
  // Safari requires.
  useEffect(() => {
    if (!client || status !== 'on') return;
    let current = true;
    push.setupCode(client, topicKey ? topicKey.split(',') : []).then(
      (c) => current && setSetupCode(c),
      () => current && setSetupCode(null),
    );
    return () => {
      current = false;
    };
  }, [client, status, topicKey]);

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
    setupCode: status === 'on' ? setupCode : null,
    copy,
    onCopyCode: () => {
      if (!setupCode || status !== 'on') return;
      const clipboard = typeof navigator !== 'undefined' ? navigator.clipboard : undefined;
      if (!clipboard) {
        setCopy('failed');
        return;
      }
      clipboard.writeText(setupCode).then(
        () => setCopy('copied'),
        () => setCopy('failed'),
      );
    },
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
