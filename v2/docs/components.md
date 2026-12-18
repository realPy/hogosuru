# Components

An application is a tree of components. A component is a type with a method
`Mount`, which renders its HTML and links it to its fields:

```go
type Counter struct {
	Count *signal.Signal[int]   `hogosuru:"b"`
	Add   dom.HTMLButtonElement `hogosuru:"button" on:"click:Click"`
}

func (v *Counter) Mount(c *ui.Context) error {
	v.Count = signal.New(0)
	return c.Render(`<p><b></b> <button>+1</button></p>`, v)
}

func (v *Counter) Click(dom.PointerEvent) {
	v.Count.Update(func(n int) int { return n + 1 })
}
```

`ui.Run(host, &Counter{})` mounts the first one. `ui.Func` makes a component of
a function, for the small ones:

```go
about := ui.Func(func(c *ui.Context) error { return c.Render(`<p>About</p>`) })
```

## The Context

`Mount` receives a `*ui.Context`, the life of the component on the page:

| | |
|---|---|
| `c.Render(html, views...)` | adds the HTML to the host, and binds the views to it |
| `c.Mount(host, child)` | adds a child in an element; returns a function removing it |
| `c.Show(host, f)` | shows the component returned by `f`, again when what it reads changes |
| `c.Effect(f)` | runs `f`, and again when a signal it read changes |
| `c.Defer(f)` | calls `f` when the component leaves |
| `c.Alive()` | reports whether it is still there, for a goroutine having waited |
| `c.Scope` | what is released when it leaves, see [the browser](browser.md) |
| `c.Host`, `c.Route` | its element, and the current page for a router |

When a component leaves, everything attached to its Context leaves with it: its
elements, listeners, effects and children. There is no `OnUnload` to write.

The HTML of `Render` is a constant with a single root element. It is parsed once
by the browser, then cloned: the data are never put in it, they are shown by
signals, which also avoids any injection of HTML.

## Signals

A `signal.Signal` is a value that tells what depends on it when it changes:

```go
name := signal.New("Ada")
greeting := signal.Computed(func() string { return "Hello " + name.Get() })
e := signal.Effect(func() { println(greeting.Get()) }) // prints Hello Ada
name.Set("Grace")                                       // prints Hello Grace
e.Stop()
```

- `Get` reads, and makes the effect or the memo running depend on the value.
  `Peek` reads without that, for example in an event handler.
- `Set` changes it, `Update(func(old) new)` changes it from its value.
- `signal.Computed` is a `Memo`: a value computed from others, again only
  when they change, and which notifies only if its result differs.
- `signal.New` needs a comparable type. For a slice or a map, `NewFunc(v,
  equal)` takes a comparison, or `nil` to notify at each `Set`. The value given
  must then be a new slice: changing the old one in place is not seen.
- `signal.Batch(f)` runs the effects once after several changes.
- `signal.Untrack(f)` reads without depending.
- `signal.Named(name, v)` shares a signal by its name, between parts of a
  program that do not know each other.

Effects run synchronously, before `Set` returns. The functions given to `Effect`
and `Computed` must not block.

A field of a component that is a signal is shown in the page by its tag: as text,
an attribute or a property, see [tags](tags.md). A field left nil is created by
the binding; a `Memo` must be set before `Render`, as it has no other value to
have.

## Lists

`ui.List` shows a slice with one clone of a template for each item. When the
slice changes, only what differs is sent to the browser, in one call; with a
key for each item, its elements are moved rather than rebuilt.

```go
l := ui.NewList[Task, int](`<li $><span $><!--$--></span> <button $>x</button></li>`)
l.Attr(0, "class", func(t Task) string {
	if t.Done {
		return "done"
	}
	return ""
})
l.Text(2, func(t Task) string { return t.Text })
l.On(1, "click", func(t Task, _ dom.Event) { toggle(t.ID) })
l.On(3, "click", func(t Task, _ dom.Event) { remove(t.ID) })
err := l.Mount(c, ul, func(t Task) int { return t.ID }, tasks.Get)
```

The slots are the elements marked with the attribute `$` and the texts marked
`<!--$-->`, numbered from 0 in the order of the template. Here 0 is the `<li>`,
1 the `<span>`, 2 the text in it, 3 the button.

- `Text(slot, f)` sets a text, `Attr(slot, name, f)` an attribute, removed when
  `f` returns `""`.
- `On(slot, event, f)` listens with a single listener for the whole list: the
  event must bubble, `focusin` rather than `focus`.
- `Mount(c, host, key, items)`: `host` must have no other content, `items` is
  called again when a signal it reads changes.

A list of 1000 rows takes about 8 ms with TinyGo, and 4 to 5 ms in plain JavaScript.
For items needing their own component, `c.Mount` in an effect does it, at a
higher cost.

## Conditions

`c.Show` replaces a component when what its function reads changes:

```go
c.Show(v.Box, func() ui.Component {
	if !loggedIn.Get() {
		return &Login{}
	}
	return &Account{}
})
```

`nil` shows nothing. To change only when a condition changes, and not at each
change of what it is made of, read it from a `Memo`:

```go
big := signal.Computed(func() bool { return count.Get() >= 10 })
c.Show(v.Note, func() ui.Component {
	if big.Get() { // not count.Get(): it would rebuild the note at each click
		return &Note{}
	}
	return nil
})
```

## Router

```go
r := ui.NewRouter(ui.Hash)
r.Layout = &Frame{}
r.Handle("/", func(ui.Route) ui.Component { return &Home{} })
r.Handle("/user/{id}", func(rt ui.Route) ui.Component { return &User{ID: rt.Param("id")} })
r.Handle("/files/{path...}", func(rt ui.Route) ui.Component { return &Files{Path: rt.Param("path")} })
r.NotFound = func(ui.Route) ui.Component { return &Missing{} }
err := r.Start(dom.Doc().Body())
```

- `ui.Hash` uses the fragment, `/index.html#/user/3`, and works with any
  server. `ui.Path` uses the path, `/user/3`: the server must answer with the
  application for every route, and `Base` gives its prefix, such as `"/app"`.
  The links to the routes then change the page without reloading it.
- When several patterns match, the most specific is taken, whatever their order.
- `rt.Param(name)` gives a part of the path, `rt.Query(name)` of the query.
- `r.Go(route)`, `r.Replace(route)` change the page, `r.URL(route)` gives the
  address for a link, and `r.Current` is a signal of the path shown.
- The `Layout` surrounds the pages and stays when the page changes. Its method
  `Outlet` returns the element receiving them.

### Loading before showing

A page implementing `ui.Loader` has its method `Load` called in a goroutine
before being shown. It may wait for the network or a database; the previous page
stays meanwhile, and if the user goes elsewhere first, the page is never mounted:

```go
func (p *User) Load(rt ui.Route) error {
	text, err := fetch.Text("/api/user/" + rt.Param("id"))
	if err != nil {
		return err
	}
	p.data = text
	return nil
}
```

## Custom elements

`ui.Define` makes a component usable in any HTML, also written outside of the
program, as a custom element:

```go
ui.Define("my-counter", []string{"start"}, func(e *ui.Element) ui.Component {
	return &Counter{Start: e.Attr("start")} // a Signal following the attribute
})
```

```html
<my-counter start="3"></my-counter>
```

The name must contain a dash. The component is mounted each time the element
enters a page, and leaves with it.

## A complete example

[examples/todo](../examples/todo) uses all of it: a layout, two pages, a loader,
a keyed list, signals and tags, with the tasks kept in IndexedDB.
