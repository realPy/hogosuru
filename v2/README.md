# hogosuru v2

Work in progress: only the core exists. The API will change.

v2 is a separate module, `github.com/realPy/hogosuru/v2`, not compatible with
v1. It requires Go 1.24, for `go:wasmexport` and strings in `go:wasmimport`.

| Path | Content |
|---|---|
| `core` | bridge to JavaScript: refs, calls, callbacks, templates and batches |
| `glue` | `hogosuru.js`, the browser side |
| `cmd/hogorun` | runs a program or tests in a headless Chrome |
| `bench` | speed and size compared to JavaScript, v1 and `syscall/js` |

## Usage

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

`bench/size/button` is the complete program. The page loads it with
`hogosuru.js` and the `wasm_exec.js` of the Go version used to build it
(`$(go env GOROOT)/lib/wasm/wasm_exec.js`):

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
GOOS=js GOARCH=wasm go test -exec /tmp/hogorun ./core

cd bench
GOOS=js GOARCH=wasm go run -exec "/tmp/hogorun -unsafe-eval" ./rows # v1 needs eval
./size.sh
```

## Next steps

1. Validate TinyGo: the runtime of standard Go alone is about 420 KB with
   brotli, so a small binary depends on it. Untested so far.
2. `dom` package generated from WebIDL.
3. Components and signals.
4. Router, migration guide, js-framework-benchmark.
