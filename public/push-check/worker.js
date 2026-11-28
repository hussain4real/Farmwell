// A separate scope keeps push diagnostics away from Farmwell's offline worker.
self.addEventListener('install', (event) => {
    event.waitUntil(self.skipWaiting());
});
