# What browsers offer and v2 lacks

Source: the definitions of W3C webref (2026-12), crossed with the browser
support published by MDN (`@mdn/browser-compat-data` 8.1.14). Only what is
available without a flag in Chrome, Firefox **and** Safari, and not deprecated,
is counted.

v2 covers 136 of these 704 interfaces. Many of the others are very specialized:
SVG (94 with the filters), WebGL and its extensions (54), WebGPU (36),
audio (34), typed CSS (28), WebRTC (25). Everything remains reachable with
`core`.

How an interface can be added:

- **list**: by adding it to `internal/domgen/config.go`;
- **generator**: the generator must first learn something, see the end;
- **hand**: a small package of its own is better than a translation.

## 1. Most needed

| API | Interfaces | How | In v1 |
|---|---|---|---|
| Navigator | `Navigator`: language, online state, user agent, `sendBeacon` | list | yes |
| Clipboard | `Clipboard`, `ClipboardItem` | list, then hand for the items | yes |
| Dates and numbers for the user | `Intl`, `Date` (JavaScript, not in webref) | hand | `Date` |
| WebSocket | `WebSocket`, `CloseEvent` | hand | yes |
| Server-sent events | `EventSource` | list | yes |
| Cancellation, time limit | `AbortController`, `AbortSignal`, for `fetch` and listeners | list, generator (static) | yes |
| Observers | `IntersectionObserver`, `ResizeObserver`, `MutationObserver` | generator (callbacks) | no |
| `dataset` | `DOMStringMap` | hand | no |
| Accessibility | `role` and the 50 or so `aria...` attributes of `Element` | list (another specification) | no |
| Other members | `insertAdjacentElement`, `insertAdjacentText`, `Element.part`, `FormData.get` | generator (wrongly seen as legacy; union) | partly |
| Files | creation of a `Blob` or a `File`, `URL.createObjectURL`, `FileReader`, `DataTransferItem` | hand | partly |
| Timers of the page | `setTimeout`, `requestIdleCallback`, `performance.now` | hand; `time` already works | no |

## 2. For a larger application

| API | Interfaces | How | In v1 |
|---|---|---|---|
| Service workers, offline | `ServiceWorker...` (4), `Cache`, `CacheStorage`, `Client...`, `FetchEvent` | hand | yes |
| Notifications, push | `Notification`, `PushManager`, `PushSubscription` | hand | push |
| Streams | `ReadableStream`, `WritableStream`, `TransformStream`, as `io.Reader` and `io.Writer` | hand | yes |
| Progress of an upload | `XMLHttpRequest`, `ProgressEvent` | hand | yes |
| Compression | `CompressionStream`, `DecompressionStream` | hand, after the streams | yes |
| Canvas | `CanvasRenderingContext2D`, `Path2D`, `ImageData`, `ImageBitmap`, `OffscreenCanvas` | generator (unions); calls should be batched | no |
| Between tabs | `BroadcastChannel`, `MessageChannel`, `SharedWorker`, `LockManager` | list, hand | channel |
| Files of the user | `FileSystem...Handle`: the private storage of the site | hand | no |
| IndexedDB | cursors, ranges of keys, several operations in a transaction | hand, in `storage` | cursors |
| Permissions, storage | `Permissions`, `StorageManager` (quota, persistence) | list | permissions |
| Selection | `Selection`, `Range`, `StaticRange` | list | no |
| Animations | `Element.animate`, `Animation`, `startViewTransition` | list, generator (callbacks) | no |
| Custom elements | `CustomElementRegistry`, `ElementInternals` | hand: needs a class in hogosuru.js | no |
| Navigation | `Navigation`: could replace the history in `ui.Router` | hand | no |
| Style sheets | `CSSStyleSheet`, `CSSRule...`, `MediaList`, `FontFace` | list | partly |

## 3. Specialized

Each deserves a package only if a project needs it.

| Domain | Interfaces |
|---|---|
| Camera, microphone, recording | `MediaDevices`, `MediaStream`, `MediaRecorder` |
| Calls | WebRTC (25) |
| Sound | Web Audio (34), `SpeechSynthesis`, `SpeechRecognition` |
| Video | `MediaSource`, `TextTrack`, WebCodecs (12), `MediaSession`, picture-in-picture |
| 3D and computing | WebGL, WebGPU |
| SVG | the elements (`SVGElement` and 93 others) |
| Sign in with a device | `PublicKeyCredential`, `CredentialsContainer` |
| Device | geolocation, orientation, `Gamepad`, `WakeLock`, `Screen` |
| Network | `WebTransport` |
| Measures | `Performance...`, `ReportingObserver` |
| Encrypted keys | `wrapKey`, `unwrapKey`, and the format JWK, in `webcrypto` |

## Not planned

Missing from at least one of the three engines, for example USB (in v1), serial
ports, Bluetooth, HID, payments, NFC, background synchronization, sensors, the
battery, or the models built in Chrome.

## Limits of the generator

- functions given as arguments, hence the observers;
- static methods, such as `AbortSignal.timeout`;
- results and attributes of several possible types, such as `getContext`;
- `iterable`, `maplike` and `setlike`;
- a member marked as legacy is ignored, even if it is common.
