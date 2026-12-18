# The browser from Go

## References

A JavaScript value is designated in Go by a `core.Ref`, a plain integer. The
types of `dom` wrap one: a `dom.HTMLInputElement` is a Ref with the methods of
an input. A call goes from WebAssembly to JavaScript through imports dedicated
to it, not through `syscall/js`, which makes it one to two orders of magnitude
cheaper.

### Ownership

The garbage collector of Go does not see what a Ref designates, and that of
JavaScript does not see the Ref: the value stays alive in JavaScript until the
Ref is released. Whoever obtains one releases it, directly or through a
`core.Scope`:

```go
div := dom.NewDiv()
defer div.Release()
```

```go
var s core.Scope
input := s.Own(...)        // released by s.Close()
s.Defer(func() { ... })    // called by s.Close()
s.Close()
```

In practice, there is seldom anything to write:

- the elements bound by tags, the listeners and the effects belong to the scope
  given to `Bind`; in a component, it is `c.Scope`, closed when it leaves;
- the argument of a callback, such as an event, is released when the callback
  returns. Use `Dup` to keep it: `r, err := e.Ref.Dup()` gives a Ref with its
  own life;
- a Ref obtained with `GetOwned` belongs to the one it comes from, and is
  released with it.

A Ref released is never reused for another value while a copy of it may
remain: using it returns an error, it never reaches another object.
`core.LiveRefs()` gives the number of Refs alive, to find a leak in a test.

### Errors

A JavaScript exception is returned as an error, a `*core.Error` with its
`Name` (`"TypeError"`, `"NotFoundError"`…) and its `Message`. Nothing panics. A
result `null` or `undefined` where an object was expected gives `core.ErrNull`:
test it with `core.IsNull(err)`, which, unlike `errors.Is`, adds nothing to the
size of the program.

## Waiting

The browser runs everything on one thread, and a callback of JavaScript, an
event for example, runs on its stack: it must not block. What waits, a promise
(`Await`), `fetch`, `storage`, `webcrypto`, `module.Load`, is called from a
goroutine:

```go
func (v *Page) Save(dom.PointerEvent) {
	go func() {
		if err := store.Put(v.record()); err != nil {
			v.Error.Set(err.Error())
		}
	}()
}
```

`main` and the method `Load` of a page of the router already run in a
goroutine, and may wait directly. A goroutine may change signals: the page is
updated as from an event.

A component may leave while a goroutine waits: `c.Alive()` tells whether it is
still there.

## Package dom

`dom` is generated from the WebIDL of the specifications (W3C webref), for the
interfaces that Chrome, Firefox and Safari all have: the DOM, HTML and its
elements, events, CSS, canvas, WebGL, audio, media, WebRTC, files, the
clipboard, notifications, permissions, observers, and more. [ROADMAP.md](../ROADMAP.md)
lists what is covered.

```go
doc := dom.Doc()       // document
win := dom.Win()       // window
p, err := doc.QuerySelector("p.note")
a := dom.NewA()        // document.createElement("a")
a.SetHref("/help")
a.SetTextContent("Help")
p.Append(a)
```

The names follow the specification, in Go style:

- an attribute `x` gives `X()` and `SetX(v)`; a method `foo()` gives `Foo()`;
- an event `click` gives `OnClick(func(dom.PointerEvent)) core.Listener`, to
  stop with `Stop()`;
- a constructor gives `NewX(...)`, a static method `XMethod(...)`;
- an optional argument comes last, as a variadic or in a struct of options;
- a method existing with several signatures has a name for each:
  `Slice` and `SliceWith`, `DrawImage` and `DrawImagePart`;
- a promise gives a `dom.Promise[T]`, read by `Await()` from a goroutine;
- a dictionary gives a struct, an enumeration a string type with constants.

A value received as a general type is converted with `dom.As`, which checks it:

```go
if input, ok := dom.As[dom.HTMLInputElement](e.Target()); ok {
	println(input.Value())
}
```

`dom.Wrap[T](ref)` gives a type without checking.

## What is around dom

| Package | For |
|---|---|
| `fetch` | HTTP requests with a time limit; `Upload` follows the progress |
| `websocket` | messages with a server: `Dial`, then `Read` and `Write` |
| `stream` | the streams of the browser as `io.Reader` and `io.Writer` |
| `storage` | structs in IndexedDB, see [tags](tags.md#indexeddb-records) |
| `webcrypto` | random numbers, hashes, signatures, encryption, derivation of keys |
| `locale` | dates, numbers, lists and plurals in the language of the user |
| `worker` | a program in a web worker, beside the page |
| `serviceworker` | offline pages, push notifications |
| `module` | other programs loaded on demand, to split a big application |

`net/http` and `encoding/json` also work in a browser, but make a program much
bigger: `fetch`, and the `JSON` of the browser through `core`, avoid them.

## What is not in dom

Everything remains reachable with `core`:

```go
var (
	nNavigator = core.N("navigator")
	nVibrate   = core.N("vibrate")
)

nav, err := core.Global.GetOwned(nNavigator) // globalThis.navigator
if err != nil {
	return err
}
defer nav.Release()
ok, err := nav.CallBool(nVibrate, core.Int(200))
```

- `core.N` makes a name once, kept in a variable.
- `Get`, `GetString`, `GetInt`, `Set`, `Call`, `CallRef`, `New` work on any
  value.
- `core.String`, `core.Int`, `core.Bool`, `ref.Arg()`… make the arguments, and
  `core.Fields` makes an object.
- `core.NewCallback` makes a JavaScript function of a Go one, `core.NewPromise`
  a promise.

## Workers

The same program can run in the page and in a worker:

```go
func main() {
	if worker.Inside() {
		page := worker.Page()
		page.OnMessage(func(msg core.Ref) {
			s, _ := msg.Text()
			page.Post(core.String(compute(s)))
		})
		select {}
	}
	w, err := worker.Start("app.wasm")
	...
}
```

`hogosuru-worker.js`, in `glue`, must be next to the page. The worker has no
DOM. See [examples/worker](../examples/worker).

## Several programs on one page

`module.Load("editor.wasm")` starts another program in the page, for a part of
an application only loaded when needed. Each program has its own memory and its
own signals: they communicate through the page, with events or custom elements
(`ui.Define`). They must be built by the same compiler, since they share
`wasm_exec.js`.
