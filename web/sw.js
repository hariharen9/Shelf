// Shelf service worker: caches the app shell only. Item data, downloads, and
// the event stream always go to the network so state is never stale.
const CACHE = "shelf-shell-v1";
const SHELL = [
  "/",
  "/manifest.webmanifest",
  "/icon.png",
  "/pwa/icon-192.png",
  "/pwa/icon-512.png",
  "/pwa/icon-maskable-512.png",
  "/pwa/apple-touch-icon.png",
  "/fonts/geist-latin.woff2",
  "/fonts/geist-mono-latin.woff2",
];
const BYPASS = ["/api/", "/dl/", "/zip", "/events", "/login", "/qr.png", "/Shelf.apk"];

self.addEventListener("install", (event) => {
  event.waitUntil(
    caches.open(CACHE)
      .then((cache) => cache.addAll(SHELL))
      .then(() => self.skipWaiting())
  );
});

self.addEventListener("activate", (event) => {
  event.waitUntil(
    caches.keys()
      .then((keys) => Promise.all(keys.filter((k) => k !== CACHE).map((k) => caches.delete(k))))
      .then(() => self.clients.claim())
  );
});

self.addEventListener("fetch", (event) => {
  const request = event.request;
  if (request.method !== "GET") return;

  const url = new URL(request.url);
  if (url.origin !== self.location.origin) return;
  if (BYPASS.some((prefix) => url.pathname.startsWith(prefix))) return;

  if (request.mode === "navigate") {
    event.respondWith(
      fetch(request)
        .then((response) => {
          if (response.ok) {
            const copy = response.clone();
            caches.open(CACHE).then((cache) => cache.put("/", copy)).catch(() => {});
          }
          return response;
        })
        .catch(() =>
          caches.match("/").then(
            (hit) => hit || new Response("Offline", { status: 503, headers: { "Content-Type": "text/plain" } })
          )
        )
    );
    return;
  }

  const isStatic =
    url.pathname.startsWith("/pwa/") ||
    url.pathname.startsWith("/fonts/") ||
    url.pathname === "/icon.png" ||
    url.pathname === "/manifest.webmanifest";
  if (!isStatic) return;

  event.respondWith(
    caches.match(request).then(
      (hit) =>
        hit ||
        fetch(request).then((response) => {
          if (response.ok) {
            const copy = response.clone();
            caches.open(CACHE).then((cache) => cache.put(request, copy)).catch(() => {});
          }
          return response;
        })
    )
  );
});
