import fs from 'fs';
import path from 'path';
import vm from 'vm';

// Runs public/sw.js against a stand-in for the service worker global.
function loadWorker() {
  const handlers: Record<string, (e: unknown) => void> = {};
  const shown: { title: string; options: { body: string; data: { url: string } } }[] = [];
  const opened: string[] = [];
  const self = {
    addEventListener: (name: string, fn: (e: unknown) => void) => (handlers[name] = fn),
    registration: { showNotification: async (title: string, options: never) => shown.push({ title, options }) },
    clients: { matchAll: async () => [], openWindow: async (url: string) => opened.push(url) },
    location: { origin: 'https://f.example' },
  };
  vm.runInNewContext(fs.readFileSync(path.join(__dirname, 'public', 'sw.js'), 'utf8'), { self, URL });
  return { handlers, shown, opened };
}

test('shows the morning notification from the server JSON', async () => {
  const { handlers, shown } = loadWorker();
  let wait: Promise<unknown> = Promise.resolve();
  const payload = { web_push: 8030, notification: { title: "Today's top stories", body: 'One\nTwo', navigate: 'https://f.example/' } };
  handlers.push({ data: { json: () => payload }, waitUntil: (p: Promise<unknown>) => (wait = p) });
  await wait;

  expect(shown).toEqual([
    expect.objectContaining({ title: "Today's top stories", options: expect.objectContaining({ body: 'One\nTwo', data: { url: 'https://f.example/' } }) }),
  ]);
});

test('tapping the notification opens the app', async () => {
  const { handlers, opened } = loadWorker();
  let wait: Promise<unknown> = Promise.resolve();
  handlers.notificationclick({
    notification: { close: () => {}, data: { url: 'https://f.example/' } },
    waitUntil: (p: Promise<unknown>) => (wait = p),
  });
  await wait;

  expect(opened).toEqual(['https://f.example/']);
});
