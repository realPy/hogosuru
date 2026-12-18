# hogosuru v2

Web applications in Go: components, signals, struct tags, router, and a typed
access to the browser. Work in progress, the API may still change.

v2 is a separate module, `github.com/realPy/hogosuru/v2`, not compatible with
v1. It requires Go 1.24, or TinyGo 0.45 for production.

```go
//go:generate go run github.com/realPy/hogosuru/v2/cmd/hogogen

type Counter struct {
	Count *signal.Signal[int]   `hogosuru:"b"`
	Add   dom.HTMLButtonElement `hogosuru:"button" on:"click:Click"`
}

func (v *Counter) Mount(c *ui.Context) error {
	return c.Render(`<p><b></b> <button>+1</button></p>`, v)
}

func (v *Counter) Click(dom.PointerEvent) {
	v.Count.Update(func(n int) int { return n + 1 })
}

func main() {
	if err := ui.Run(dom.Doc().Body(), &Counter{}); err != nil {
		panic(err)
	}
	select {}
}
```

The [documentation](docs/README.md) starts from an empty directory, and the
[examples](examples) run as they are: a counter, a list of tasks kept in
IndexedDB with a router, a computation in a worker.

| Package | Content |
|---|---|
| `ui` | components, keyed list, router |
| `signal` | values notifying what depends on them |
| `bind` | fields of a struct linked to elements by tags |
| `dom` | the DOM, its events and most of the other APIs, generated from W3C webref |
| `storage` | structs in IndexedDB, with indexes, transactions and cursors |
| `fetch` | HTTP requests, with time limits and the progress of uploads |
| `websocket` | messages with a server |
| `stream` | streams of the browser as `io.Reader` and `io.Writer` |
| `locale` | dates, numbers and lists in the language of the user |
| `webcrypto` | hashes, signatures, encryption, with the Web Crypto API |
| `worker` | programs in web workers |
| `serviceworker` | offline pages and notifications |
| `module` | other programs loaded on demand |
| `core` | bridge to JavaScript, used by the others |
| `glue` | JavaScript files to serve |
| `cmd/hogogen` | generates the code of the tags `hogosuru` and `indexeddb` |
| `cmd/hogorun` | runs a program or tests in a headless Chrome, or an application in a visible one |

## Page

```html
<script src="wasm_exec.js"></script>
<script type="module">
  import { run } from "./hogosuru.js";
  run("app.wasm");
</script>
```

`hogosuru.js` is in `glue`, with `hogosuru-worker.js` for the workers and
`hogosuru-sw.js` for the service workers.
`wasm_exec.js` comes from the compiler used:
`$(go env GOROOT)/lib/wasm/wasm_exec.js`, or
`$(tinygo env TINYGOROOT)/targets/wasm_exec.js`.

No `eval` is used: a Content-Security-Policy with `'wasm-unsafe-eval'` suffices.

## From v1

| v1 | v2 |
|---|---|
| `htmlstruct.Unmarshal(d, &w)` | `w.Bind(&scope, d)`, with the same tags, checked by `go generate` |
| `keyobservable` | `signal.Signal[T]`; `signal.Named` to share one by its name |
| `routing.Rendering` | `ui.Component`; `ui.Loader` to wait before showing |
| `DefaultRendering` | `Router.Layout` |
| `HASHROUTE`, `STDROUTE` | `ui.Hash`, `ui.Path` |
| `OnUnload` | `Context.Defer`; listeners and refs are freed without it |
| autodiscover | `dom.As[dom.HTMLInputElement](e)` |
| `storage`, tag `indexeddb` | `storage`, with the same tags; it waits instead of returning a promise |
| `LoadWasm`, `LoadCompressedWasm` | `module.Load` |
| `worker`, `dedicatedworkerglobalscope` | `worker` |
| `serviceworker...`, `pushmanager` | `serviceworker`, `dom` |
| `websocket`, `stream`, `date` | `websocket`, `stream`, `locale` |
| the other packages of `base` | `dom` |
| `document.New()`, `div.AppendChild(x.Node)` | `dom.Doc()`, `div.AppendChild(x)` |

[ROADMAP.md](ROADMAP.md) tells what is covered, what is not, and what has never
been tested. What is missing remains reachable with `core`.

## Go or TinyGo

Use Go to develop and TinyGo for production: same source, same tests. Sizes
with brotli, and script time for 1000 rows (Chrome 155, i7-4770HQ; plain
JavaScript takes about 4 to 5 ms with a template):

| | Go 1.27 | TinyGo 0.45 `-no-debug -opt=z` | and `-scheduler=none` |
|---|---|---|---|
| `bench/size/button` | 454 KB | 19 KB | 9 KB |
| `bench/size/app` | 517 KB | 45 KB | 26 KB |
| 1000 rows, `bench/list` | 11 ms | 8 ms | |

`-scheduler=none` is for the programs without goroutines: not with `storage`,
`fetch`, `webcrypto`, `module` or `ui.Loader`. The compiler refuses them.

The first compilation of `dom` is long and needs about 2 GB of memory (16 s with
Go, 40 s with TinyGo here); it is then kept in the cache. A program only contains
what it uses.

To stay small, the packages of v2 must not import `fmt`, `reflect` or
`encoding/json`, nor compare interfaces, errors included (use
`core.IsNull(err)`), nor call `strconv.Atoi`.

## Brotli

Browsers accept `Content-Encoding: br` only over https, and Chrome 155 has no
`DecompressionStream("brotli")`. `hogosuru.js` decompresses a program whose
address ends with `.br` (or given with `{ brotli: true }`): with the browser if
it can, or else with `hogosuru-brotli.wasm`, loaded from next to
`hogosuru.js` only then. `hogosuru-worker.js` and `module.Load` do the same.

```sh
brotli -q 11 app.wasm              # app.wasm.br
```

```js
run("app.wasm.br");
```

Serve `app.wasm.br` as it is, without `Content-Encoding` (any type, such as
`application/octet-stream`), and `hogosuru-brotli.wasm` next to `hogosuru.js`.
A server that sends `Content-Encoding: br` anyway still works: the program
arrives decompressed and is used as it is. Only the program gains: the CSS and
scripts that the browser loads itself are not decompressed.

A Go program of 6.77 MB (Chrome 155, i7-4770HQ, local server):

| | size | decompression | compiled from the stream |
|---|---|---|---|
| none | 6 768 848 | | 16 ms (not streamed) |
| `gzip -9`, `DecompressionStream` | 1 622 582 | 28 ms | 36 ms |
| `brotli -q 11`, `hogosuru-brotli.wasm` | 1 161 718 | 78 ms | 87 ms |

The decoder weighs 181 873 bytes, 87 382 with gzip; it is loaded once, about
20 ms the first time here, and cached by the browser afterwards. Brotli saves
28 % of the program: 460 KB here. Against the 50 ms more of decompression, it
pays below about 70 Mbit/s once the decoder is cached, and below about 30 Mbit/s
the first time, if the decoder is served without compression. The decoder takes memory for the window
of the stream, freed at its end: 16 MB for this program, 2 MB for a stream of
300 KB.

The decoder is built by TinyGo from the module in `glue/brotli`
([andybalholm/brotli](https://github.com/andybalholm/brotli)), which v2 does
not depend on: `go generate` there rebuilds it, in docker or with
`TINYGO=tinygo`, and `glue/hogosuru-brotli.sum` records what it was built from.

## Tests

```sh
go generate ./... && go test ./...
go build -o /tmp/hogorun ./cmd/hogorun
GOOS=js GOARCH=wasm go test -exec /tmp/hogorun ./core ./dom ./signal ./bind ./ui ./storage ./fetch ./webcrypto ./websocket ./stream ./locale ./worker ./serviceworker ./module

# With TinyGo, from the directory of a package:
tinygo test -target wasm -v -c -o /tmp/test.wasm .
/tmp/hogorun -wasm-exec "$(tinygo env TINYGOROOT)/targets/wasm_exec.js" /tmp/test.wasm

cd bench
GOOS=js GOARCH=wasm go run -exec "/tmp/hogorun -unsafe-eval" ./rows # v1 needs eval
GOOS=js GOARCH=wasm go run -exec /tmp/hogorun ./list
TINYGO=tinygo ./size.sh

# The brotli decoder, in its own module:
cd ../glue/brotli
go test ./... && GOOS=js GOARCH=wasm go test -exec /tmp/hogorun .
```

To add interfaces to `dom`, complete `internal/domgen/config.go`; `go run
../internal/domgen -v`, from `dom`, shows what is left out.
