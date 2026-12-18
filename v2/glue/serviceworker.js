// Runs the program given by ?wasm= in a service worker. See package
// serviceworker. The browser stops a service worker when idle and starts it
// again for each event, hence the copy of the program in a cache.
importScripts("wasm_exec.js");

const PROGRAM = "hogosuru-program";
const address = new URL(new URL(self.location).searchParams.get("wasm"), self.location).href;
// Changing any parameter of the script gives a new program.
const key = address + (address.includes("?") ? "&" : "?") + "sw=" + encodeURIComponent(new URL(self.location).search);

const program = async () => {
  const cache = await caches.open(PROGRAM);
  let r = await cache.match(key);
  if (!r) {
    r = await fetch(address, { cache: "no-cache" });
    if (r.ok) await cache.put(key, r.clone());
  }
  return r;
};

let handle;
const ready = new Promise((resolve, reject) => {
  // Called by the program once it has its handlers.
  globalThis.hogosuruServe = (f) => { handle = f; resolve(); };
  start(program()).catch(reject);
});
ready.catch((e) => console.error(e));

// Handlers must be there as soon as the script is evaluated.
for (const type of ["install", "activate", "push", "notificationclick", "message"]) {
  addEventListener(type, (e) => e.waitUntil(ready.then(async () => {
    if (type === "activate") {
      const cache = await caches.open(PROGRAM);
      for (const r of await cache.keys()) if (r.url !== key) await cache.delete(r);
    }
    await handle(type, e);
  })));
}
addEventListener("fetch", (e) => {
  // Without the program, or an answer from it, the network answers.
  const network = () => fetch(e.request);
  e.respondWith(ready.then(() => handle("fetch", e)).then((r) => r ?? network(), (err) => {
    console.error(err);
    return network();
  }));
});
