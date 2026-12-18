# Getting started

You need Go 1.24 or later, and a browser. TinyGo 0.45 is optional, for small
programs in production.

## A module

```sh
mkdir hello && cd hello
go mod init example.com/hello
go get github.com/realPy/hogosuru/v2
```

## The program

A program for the browser is built for `GOOS=js GOARCH=wasm`: its files start
with a build constraint, so that the tools of your computer ignore them.

`main.go`:

```go
//go:build js && wasm

package main

import (
	"github.com/realPy/hogosuru/v2/dom"
	"github.com/realPy/hogosuru/v2/signal"
	"github.com/realPy/hogosuru/v2/ui"
)

type Hello struct {
	Name     *signal.Signal[string] `hogosuru:"input" prop:"value"`
	Greeting *signal.Memo[string]   `hogosuru:"output"`
}

func (v *Hello) Mount(c *ui.Context) error {
	v.Name = signal.New("world")
	v.Greeting = signal.Computed(func() string { return "Hello, " + v.Name.Get() + "!" })
	return c.Render(`<p><input> <output></output></p>`, v)
}

func main() {
	if err := ui.Run(dom.Doc().Body(), &Hello{}); err != nil {
		panic(err)
	}
	select {} // the page lives on: main must not return
}
```

The tags link the fields to the elements of the HTML: `Name` follows what is
typed in the `<input>`, and the `<output>` shows `Greeting`, computed again at
each change. See [components](components.md) and [tags](tags.md).

The code applying the tags is generated before the build, rather than found by
reflection while the page runs. `generate.go`, a file *without* build
constraint, since `go generate` ignores the others:

```go
package main

//go:generate go run github.com/realPy/hogosuru/v2/cmd/hogogen
```

```sh
go generate
```

writes `hogosuru_gen.go`. Run it again after changing a tag. It also checks
them: a malformed selector, an element of the wrong type for its field, an
unknown event, is reported here with its line, not in the browser.

## The page

`index.html`:

```html
<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta http-equiv="Content-Security-Policy" content="default-src 'self'; script-src 'self' 'wasm-unsafe-eval'">
<title>Hello</title>
<script src="wasm_exec.js"></script>
<script src="start.js" type="module"></script>
</head>
<body></body>
</html>
```

`start.js`:

```js
import { run } from "./hogosuru.js";

run("app.wasm");
```

hogosuru needs no `eval`: the policy above, which forbids it and any script
written in the HTML itself, is enough.

## Build and run

```sh
GOOS=js GOARCH=wasm go build -o app.wasm .
cp "$(go env GOROOT)/lib/wasm/wasm_exec.js" .
install -m 644 "$(go list -m -f '{{.Dir}}' github.com/realPy/hogosuru/v2)/glue/hogosuru.js" .
python3 -m http.server
```

and open http://localhost:8000. Any server of static files works, as long as it
sends `app.wasm` as `application/wasm`. `install` rather than `cp`, as the files
of the module cache are read-only.

`hogosuru.js` must come from the same version of hogosuru as the program:
copy it again after `go get -u`. Package `glue` also embeds it, for a server
written in Go.

## In production: TinyGo

The same source, built by TinyGo, is about twenty times smaller:

```sh
tinygo build -target wasm -no-debug -opt=z -o app.wasm .
cp "$(tinygo env TINYGOROOT)/targets/wasm_exec.js" .
```

`wasm_exec.js` comes from the compiler used: Go and TinyGo each have theirs.
See [size and speed](size.md), and its differences with Go: an `int` has 32
bits there.

## Smaller: brotli

A program compressed with brotli is about a quarter smaller than with gzip, but
browsers decompress brotli only over https. `hogosuru.js` decompresses it
itself:

```sh
brotli -q 11 app.wasm   # writes app.wasm.br
install -m 644 "$(go list -m -f '{{.Dir}}' github.com/realPy/hogosuru/v2)/glue/hogosuru-brotli.wasm" .
```

and in `start.js`, `run("app.wasm.br")`. Serve `app.wasm.br` as it is, with no
`Content-Encoding`: `python3 -m http.server` does. If the browser can
decompress brotli, it does it; otherwise `hogosuru-brotli.wasm`, next to
`hogosuru.js`, is loaded, only then. Only the program benefits: the CSS and the
scripts are loaded by the browser. Sizes and times are in the
[README](../README.md#brotli).

## Your editor

gopls must also know that the files are for the browser, or it ignores them.
For VS Code, in `.vscode/settings.json`:

```json
{ "gopls": { "build.env": { "GOOS": "js", "GOARCH": "wasm" } } }
```

## Tests

`cmd/hogorun` runs a program, or tests, in a Chrome without window:

```sh
go install github.com/realPy/hogosuru/v2/cmd/hogorun@latest
GOOS=js GOARCH=wasm go test -exec hogorun ./...
```

The tests then have a real page: they can render a component, click, and check
the DOM. `CHROME` gives the browser if it is not found.

## Run the application

`hogorun` also opens the application in a Chrome with a window, with the files
of its folder:

```sh
GOOS=js GOARCH=wasm go build -o /tmp/app.wasm .
hogorun -headless=false -static . -index index.html -as app.wasm /tmp/app.wasm
```

- `-static` serves the files of the folder for the addresses hogorun does not
  answer, whatever the method: a `PUT` gets the file of its address, and is
  printed;
- `-index` is the page served at `/`, instead of the one of hogorun, with no
  Content-Security-Policy: it starts the program as in production
  (`run("app.wasm")`); `wasm_exec.js` and `hogosuru.js` come from hogorun;
- `-as` serves the program also at that address.

The output of the program is then in the console of the browser. Closing the
window, or Ctrl+C, stops hogorun. With `go run -exec`, which gives no flags, use
`HOGORUN_STATIC`, `HOGORUN_INDEX`, `HOGORUN_AS`, `HOGORUN_WS` and
`HOGORUN_HEADLESS=off`.

`-ws /ws` stands for the WebSocket of the server at that address: hogorun
accepts the connections of the page and prints what it sends. The page, or the
console of the browser, makes the server send a message with
`hogorunWS.send`, added to the page by hogorun:

```js
await hogorunWS.send({ state: "on" }); // a value is sent as JSON, a string as it is
```

It sends the message to every open connection, and gives how many received
it; it fails when none is open.

## Next

- [examples](../examples): a counter, a list of tasks kept in IndexedDB with a
  router, a computation in a worker;
- [components](components.md), to build a real application.
