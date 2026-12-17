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

`bench/size/app` is a complete example, with a router and a list.

| Package | Content |
|---|---|
| `ui` | components, keyed list, router |
| `signal` | values notifying what depends on them |
| `bind` | fields of a struct linked to elements by tags |
| `dom` | the DOM and its events, generated from W3C webref |
| `storage` | structs in IndexedDB |
| `fetch` | HTTP requests |
| `webcrypto` | hashes, signatures, encryption, with the Web Crypto API |
| `worker` | programs in web workers |
| `module` | other programs loaded on demand |
| `core` | bridge to JavaScript, used by the others |
| `glue` | JavaScript files to serve |
| `cmd/hogogen` | generates the code of the tags `hogosuru` and `indexeddb` |
| `cmd/hogorun` | runs a program or tests in a headless Chrome |

## Page

```html
<script src="wasm_exec.js"></script>
<script type="module">
  import { run } from "./hogosuru.js";
  run("app.wasm");
</script>
```

`hogosuru.js` is in `glue`, with `hogosuru-worker.js` for the workers.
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
| `document.New()`, `div.AppendChild(x.Node)` | `dom.Doc()`, `div.AppendChild(x)` |

Not yet there: service workers, WebSocket, the clipboard, streams... They remain
reachable with `core`. [ROADMAP.md](ROADMAP.md) lists what browsers offer and v2
lacks, by priority.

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

To stay small, the packages of v2 must not import `fmt`, `reflect` or
`encoding/json`, nor compare interfaces, errors included (use
`core.IsNull(err)`), nor call `strconv.Atoi`.

## Tests

```sh
go generate ./... && go test ./...
go build -o /tmp/hogorun ./cmd/hogorun
GOOS=js GOARCH=wasm go test -exec /tmp/hogorun ./core ./dom ./signal ./bind ./ui ./storage ./fetch ./webcrypto ./worker ./module

# With TinyGo, from the directory of a package:
tinygo test -target wasm -v -c -o /tmp/test.wasm .
/tmp/hogorun -wasm-exec "$(tinygo env TINYGOROOT)/targets/wasm_exec.js" /tmp/test.wasm

cd bench
GOOS=js GOARCH=wasm go run -exec "/tmp/hogorun -unsafe-eval" ./rows # v1 needs eval
GOOS=js GOARCH=wasm go run -exec /tmp/hogorun ./list
TINYGO=tinygo ./size.sh
```

To add interfaces to `dom`, complete `internal/domgen/config.go`; `go run
../internal/domgen -v`, from `dom`, shows what is left out.
