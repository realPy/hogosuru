# What browsers offer, and v2

Source: the definitions of W3C webref (2026-12), crossed with the browser
support published by MDN (`@mdn/browser-compat-data` 8.1.14). Only what is
available without a flag in Chrome, Firefox **and** Safari, and not deprecated,
is counted: `internal/webref/baseline.txt`.

v2 covers 560 of these 704 interfaces, nearly all generated in `dom`. Packages
written by hand make the most common ones easier: `fetch`, `websocket`, `stream`,
`storage`, `serviceworker`, `worker`, `webcrypto`, `locale`, and `ui.Define` for
custom elements.

Only a sample of the generated interfaces is tested: the DOM, events, observers,
canvas in two dimensions, files, forms, addresses, the navigator, locks, abort
signals, channels, the data channels of WebRTC and private directories. WebGL,
WebGPU, audio, the calls of WebRTC, WebCodecs, media, WebAuthn and WebTransport
compile, but have never been run.

## Left out on purpose

| What | Interfaces | Instead |
|---|---|---|
| Elements of SVG | 91 | `dom.NewSVG("circle")` and `SetAttribute`; `SVGElement`, `SVGGraphicsElement` and `SVGSVGElement` exist |
| Extensions of WebGL | 37 | `GetExtension` gives a `core.Ref` |
| Inside of workers and worklets | 12 | packages `worker` and `serviceworker` |
| Cursors of IndexedDB | 3 | `Find`, `Each` and `Modify` in `storage` |
| The `aria...` attributes of `Element` | - | `SetAttribute("aria-label", ...)` |

The compiler repeats the methods of `Element` for each type derived from it. The
elements of SVG, and the attributes `aria`, took several gigabytes of memory to
compile, whether or not a program used them. Check the memory needed before
adding such types:

```sh
GOOS=js GOARCH=wasm /usr/bin/time -v go build -a ./dom
```

## Still to do

- The format JWK, `wrapKey` and `unwrapKey` in `webcrypto`.
- A router using the `Navigation` API.
- Drawing on a canvas in batches.
- Components rendered in an `AudioWorklet`, or drawing with WebGL.

## Not planned

Missing from at least one of the three engines, for example USB (in v1), serial
ports, Bluetooth, HID, payments, NFC, background synchronization, sensors, the
battery, or the models built in Chrome.

## Limits of the generator

- asynchronous iteration: `FileSystemDirectoryHandle.Each` and package `stream`
  are written by hand;
- results of several possible types, given as a `core.Ref`;
- a member marked as legacy is ignored, unless listed in `config.go`.
