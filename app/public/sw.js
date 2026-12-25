// Shows the morning notification. The server sends Declarative Web Push
// JSON ({"web_push": 8030, "notification": {...}}); Safari 18.4 and later
// can show it without this script, and other browsers need it.
self.addEventListener('push', (event) => {
  let n = {};
  try {
    n = (event.data && event.data.json().notification) || {};
  } catch {
    n = {};
  }
  const title = n.title || 'feedbrief';
  event.waitUntil(
    self.registration.showNotification(title, {
      body: n.body || '',
      icon: '/icon-192.png',
      lang: n.lang || 'en',
      data: { url: n.navigate || '/' },
    }),
  );
});

self.addEventListener('notificationclick', (event) => {
  event.notification.close();
  const url = (event.notification.data && event.notification.data.url) || '/';
  event.waitUntil(
    self.clients.matchAll({ type: 'window', includeUncontrolled: true }).then((windows) => {
      for (const w of windows) {
        if (new URL(w.url).origin === self.location.origin && 'focus' in w) return w.focus();
      }
      return self.clients.openWindow(url);
    }),
  );
});
