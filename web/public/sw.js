const cacheName = "shopclass-public-v1";
const publicNavigationPrefixes = ["/", "/search", "/products/"];
const privateNavigationPrefixes = [
  "/api/",
  "/account",
  "/admin",
  "/cart",
  "/checkout",
  "/login",
  "/orders",
  "/seller",
  "/verify",
];

function isPublicNavigation(url) {
  return (
    publicNavigationPrefixes.some((prefix) => prefix === "/" ? url.pathname === "/" : url.pathname.startsWith(prefix)) &&
    !privateNavigationPrefixes.some((prefix) => url.pathname.startsWith(prefix))
  );
}

async function networkFirst(request) {
  try {
    const response = await fetch(request);
    if (response.ok) {
      const cache = await caches.open(cacheName);
      await cache.put(request, response.clone());
    }
    return response;
  } catch {
    const cached = await caches.match(request);
    if (cached) return cached;
    return new Response("ShopClass is unavailable offline.", {
      status: 503,
      headers: { "content-type": "text/plain; charset=utf-8" },
    });
  }
}

self.addEventListener("install", (event) => {
  event.waitUntil(self.skipWaiting());
});

self.addEventListener("activate", (event) => {
  event.waitUntil(
    caches.keys()
      .then((keys) => Promise.all(keys.filter((key) => key !== cacheName).map((key) => caches.delete(key))))
      .then(() => self.clients.claim()),
  );
});

self.addEventListener("fetch", (event) => {
  const request = event.request;
  const url = new URL(request.url);
  if (request.method !== "GET" || url.origin !== self.location.origin) return;
  if (url.pathname.startsWith("/api/") || privateNavigationPrefixes.some((prefix) => url.pathname.startsWith(prefix))) return;

  if (request.mode === "navigate" && isPublicNavigation(url)) {
    event.respondWith(networkFirst(request));
    return;
  }

  if (url.pathname.startsWith("/_next/static/") || url.pathname === "/icon.svg" || url.pathname === "/manifest.webmanifest") {
    event.respondWith(
      caches.match(request).then((cached) => {
        if (cached) return cached;
        return fetch(request).then((response) => {
          if (response.ok) {
            const copy = response.clone();
            void caches.open(cacheName).then((cache) => cache.put(request, copy));
          }
          return response;
        });
      }),
    );
  }
});
