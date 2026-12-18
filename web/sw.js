/* Jotty service worker (M5).
 *
 * Scope of caching: ONLY same-origin GET requests under /assets/ (hashed,
 * immutable CSS / JS / SVG files). HTML pages, /api/*, /admin*, /media/*,
 * /avatar/*, /sw.js, /manifest.webmanifest and every non-GET request are never
 * intercepted or cached — they always go straight to the network. Offline
 * drafts for the editor are kept in localStorage by app.js, not here.
 */
const CACHE = 'jotty-assets-v1';

self.addEventListener('install', () => {
  self.skipWaiting();
});

self.addEventListener('activate', (event) => {
  event.waitUntil(
    caches.keys()
      .then((keys) => Promise.all(keys.filter((k) => k !== CACHE).map((k) => caches.delete(k))))
      .then(() => self.clients.claim())
  );
});

self.addEventListener('fetch', (event) => {
  const req = event.request;
  if (req.method !== 'GET') return;
  let url;
  try {
    url = new URL(req.url);
  } catch (e) {
    return;
  }
  if (url.origin !== self.location.origin) return;
  if (!url.pathname.startsWith('/assets/')) return;
  event.respondWith(
    caches.open(CACHE).then((cache) =>
      cache.match(req).then((hit) => {
        if (hit) return hit;
        return fetch(req).then((resp) => {
          if (resp && resp.ok && resp.type === 'basic') cache.put(req, resp.clone());
          return resp;
        });
      })
    )
  );
});
