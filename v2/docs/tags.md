# Tags

`hogogen` reads the tags of the structs of a package, and writes the code using
them in `hogosuru_gen.go`. It runs with `go generate`, from a line in a file
without build constraint:

```go
//go:generate go run github.com/realPy/hogosuru/v2/cmd/hogogen
```

The tags are checked there, with the position of the mistake: a type of element
not matching its selector, a malformed selector, an unknown event or option.
Nothing is read by reflection while the page runs.

## hogosuru: elements

A struct having fields tagged `hogosuru` gets a method `Bind(s *core.Scope,
root dom.Parent) error`, which `c.Render` calls. Each tag is a CSS selector,
searched in the element rendered, and the first element found is taken:

```go
type Login struct {
	Name   dom.HTMLInputElement  `hogosuru:"#name"`
	Submit dom.HTMLButtonElement `hogosuru:"form button.ok"`
	Any    dom.HTMLElement       `hogosuru:"section > p"`
	Hint   dom.HTMLSpanElement   `hogosuru:".hint" optional:"true"`
}
```

| Field | Takes |
|---|---|
| a type of `dom` | the first element matching; it must exist and be of this type |
| with `optional:"true"` | the same, or a null element if there is none (`IsNull()`) |
| a slice of a type of `dom` | all of them, with the prefix `[]`: `hogosuru:"[]ul.menu > li"` |
| a struct having itself such tags | the element, in which its own fields are searched |
| a `*signal.Signal` or `*signal.Memo` | shows the value in the element, see below |

The type must match the element: `hogosuru:"button"` on a
`dom.HTMLInputElement` is refused by `hogogen`. `dom.HTMLElement` and
`dom.Element` accept any.

For a slice, an empty selector means the elements of its type: `[]` on a
`[]dom.HTMLDivElement` is `[]div`. For the types having several elements, `[]`
is all of them, and a suffix chooses one: `[]:1` is `h1` on a
`[]dom.HTMLHeadingElement`, `[]:body` is `tbody` on a
`[]dom.HTMLTableSectionElement`.

The elements are found once, when binding: an element added later is not.

## on: events

```go
Form dom.HTMLFormElement `hogosuru:"form" on:"submit:Send,reset:Clear"`
```

`on` gives the methods called by events of the element, as
`event:Method,event:Method`. Each method receives the type of the event:

```go
func (v *Login) Send(e dom.SubmitEvent) { e.PreventDefault(); ... }
func (v *Login) Clear(dom.Event)        { ... }
```

| Events | Type |
|---|---|
| `click`, `pointerdown`, `pointerup`, `contextmenu`… | `dom.PointerEvent` |
| `keydown`, `keyup` | `dom.KeyboardEvent` |
| `input`, `beforeinput` | `dom.InputEvent` |
| `submit` | `dom.SubmitEvent` |
| `focus`, `blur`, `focusin`, `focusout` | `dom.FocusEvent` |
| `dragover`, `drop`… | `dom.DragEvent` |
| `change`, `scroll`, `load`, `reset`… | `dom.Event` |

The compiler tells the type expected if the method has another one. The
listeners are removed when the scope closes: with the component, for those of
`Render`.

## Signals: text, attribute, property

A field `*signal.Signal[T]` or `*signal.Memo[T]`, with `T` a `string`, `bool`,
`int` or `float64`, shows its value in the element, and again at each change:

```go
Title   *signal.Signal[string] `hogosuru:"h1"`                  // its text
Link    *signal.Memo[string]   `hogosuru:"a" attr:"href"`        // an attribute
Busy    *signal.Signal[bool]   `hogosuru:"button" prop:"disabled"` // a property
Hidden  *signal.Memo[bool]     `hogosuru:"aside" attr:"hidden"`  // a bool attribute: present or not
Text    *signal.Signal[string] `hogosuru:"input" prop:"value"`   // two ways
Checked *signal.Signal[bool]   `hogosuru:"input[type=checkbox]" prop:"checked"` // two ways
```

- Without `attr` or `prop`, the value is the text of the element. A number is
  shown in decimal.
- `attr:"name"` sets an attribute. With a `bool`, the attribute is present when
  `true` and removed when `false`.
- `prop:"name"` sets a property of the element, such as `disabled`, `value` or
  `placeholder`.
- With `prop:"value"` on a `Signal[string]`, or `prop:"checked"` on a
  `Signal[bool]`, the signal also receives what the user enters.
- `attr` and `prop` exclude each other; `on` is for elements, not signals.

A nil `Signal` is created when binding; a string then starts with what the page
contains. A `Memo` must be set before, as it is computed from something only you
know.

Several fields may designate the same element: one for the element, one for its
text, one for an attribute.

## indexeddb: records

A struct whose fields are tagged `indexeddb` can be kept in IndexedDB with
package `storage`. `hogogen` writes its conversion and its schema:

```go
type Pattern struct {
	ID     int      `indexeddb:"store=pattern,version=1,keypath=id,autoincrement"`
	Color  string   `indexeddb:"index=indexcolor,unique"`
	Color2 string   `indexeddb:"index=color2:indexcolor2"`
	Colors []string `indexeddb:"index=indexcolor3,multientry"`
	Value  string
	Cache  string   `indexeddb:"-"`
}
```

| Option | Meaning |
|---|---|
| `store=name` | the store, on the field of the key |
| `version=n` | the version of the schema, 1 by default; raise it to add a store or an index |
| `keypath=name` | this field is the key, under this name |
| `autoincrement` | the browser numbers the records; the key must be a number, set by `Add` |
| `index=name` | an index on this field, searched by `Where` and `Find` |
| `index=key:name` | the same, with the name of the field in the database |
| `unique` | two records cannot have the same value |
| `multientry` | on a slice: each of its values is indexed |
| `-` | not stored |

Each exported field is stored under its name in lower case. The types stored are
the strings, the numbers, `bool`, `[]byte`, the slices of these, and the types
based on them. Another type is refused by `hogogen`: mark it `-`.

```go
db, err := storage.Open("app", Pattern{})
patterns := storage.In[Pattern](db)
err = patterns.Add(&p)                                  // p.ID is set
red, err := patterns.Where("indexcolor", core.String("red"))
page, err := patterns.Find(storage.Query{Index: "indexcolor", Reverse: true, Offset: 20, Limit: 10})
```

All the functions of `storage` wait for the browser: call them from a goroutine,
from `main` or from `Load`, never directly from an event. `db.Update` groups
several operations, on one or more stores, in a transaction. See the
[documentation of storage](https://pkg.go.dev/github.com/realPy/hogosuru/v2/storage).
