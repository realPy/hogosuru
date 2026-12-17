# hogosuru v2

Work in progress: the core and the DOM exist. The API will change.

v2 is a separate module, `github.com/realPy/hogosuru/v2`, not compatible with
v1. It requires Go 1.24, for `go:wasmexport` and strings in `go:wasmimport`.

| Path | Content |
|---|---|
| `dom` | typed access to the DOM and to events, generated from W3C webref |
| `core` | bridge to JavaScript: refs, calls, callbacks, templates and batches |
| `glue` | `hogosuru.js`, the browser side |
| `cmd/hogorun` | runs a program or tests in a headless Chrome |
| `bench` | speed and size compared to JavaScript, v1 and `syscall/js` |

## Usage

```go
name, btn, out := dom.NewInput(), dom.NewButton(), dom.NewP()
btn.SetTextContent("Hello")
btn.OnClick(func(dom.PointerEvent) { out.SetTextContent("Hello " + name.Value()) })
err := dom.Doc().Body().Append(name, btn, out)
```

This is `bench/size/dom`. The documentation of `dom` gives the conventions:
conversions, null values, errors and ownership.

`core` groups many changes in a single call, which is much faster:

```go
var nClick = core.N("click")

t, err := core.NewTemplate("<button><!--$--></button>")
// ...
var b core.Batch
btn := b.Clone(t)
label := b.SlotRef(0)
b.Text(label, "click")
b.Append(body, btn)
err = b.Flush() // a single call to JavaScript

l, err := btn.Listen(nClick, 0, func(core.Ref) {
	b.Text(label, "ok")
	b.Flush()
})
```

`bench/size/button` is the complete program. A page loads a program with
`hogosuru.js` and the `wasm_exec.js` of the Go version used to build it
(`$(go env GOROOT)/lib/wasm/wasm_exec.js`), or of TinyGo
(`$(tinygo env TINYGOROOT)/targets/wasm_exec.js`):

```html
<script src="wasm_exec.js"></script>
<script type="module">
  import { run } from "./hogosuru.js";
  run("app.wasm");
</script>
```

No `eval` is used: a Content-Security-Policy with `'wasm-unsafe-eval'` suffices.

Refs are not garbage collected, they must be released, for example with a
`core.Scope`. See the documentation of `core`.

## Tests

```sh
go build -o /tmp/hogorun ./cmd/hogorun
GOOS=js GOARCH=wasm go test -exec /tmp/hogorun ./core ./dom

cd bench
GOOS=js GOARCH=wasm go run -exec "/tmp/hogorun -unsafe-eval" ./rows # v1 needs eval
./size.sh
```

With TinyGo:

```sh
tinygo test -target wasm -v -c -o /tmp/core.wasm ./core
/tmp/hogorun -wasm-exec "$(tinygo env TINYGOROOT)/targets/wasm_exec.js" /tmp/core.wasm
```

## Go or TinyGo

Same source, same tests. `bench/size/button`, compressed with brotli, and 1000
rows from a template (about 4 to 5 ms in plain JavaScript):

| Compiler | Size | 1000 rows |
|---|---|---|
| Go 1.27 | 454 KB | 5.5 to 6 ms |
| TinyGo 0.45, `-no-debug -opt=z` | 19 KB (the same for `bench/size/dom`) | 5.5 ms |
| TinyGo 0.45, `-no-debug -opt=2` | 24 KB | 4.5 ms |

Use Go to develop and TinyGo in production. To stay small, the packages of v2
must not import `fmt`, `reflect` or `encoding/json`, nor compare interfaces,
errors included: use `core.IsNull(err)`.

## Next steps

1. Components and signals.
2. Router, migration guide, js-framework-benchmark.
3. More interfaces in `dom`: fetch, canvas, IndexedDB, workers... The list is in
   `internal/domgen/config.go`; `go run ../internal/domgen -v`, from `dom`,
   shows what is left out.
