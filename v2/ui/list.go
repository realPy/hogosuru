//go:build js && wasm

package ui

import (
	"strconv"
	"strings"

	"github.com/realPy/hogosuru/v2/core"
	"github.com/realPy/hogosuru/v2/dom"
)

// List displays a slice, with one clone of a template for each item. Only what
// changes is sent to the browser, in a single call.
//
//	l := ui.NewList[User, int](`<li><b><!--$--></b> <button $>x</button></li>`)
//	l.Text(0, func(u User) string { return u.Name })
//	l.On(1, "click", func(u User, _ dom.Event) { remove(u.ID) })
//	err := l.Mount(c, ul, func(u User) int { return u.ID }, users.Get)
//
// The slots are the ones of core.NewTemplate.
type List[T any, K comparable] struct {
	html   string
	tpl    core.Template
	values []value[T]
	events []handler[T]

	c     *Context
	host  dom.Element
	key   func(T) K
	rows  []*row[T]
	byKey map[K]*row[T]
	byID  map[int]*row[T]
	id    string // of the list
	last  int    // id of the last row
	pass  int
	b     core.Batch
}

type value[T any] struct {
	slot int
	attr *core.Name // nil for a text
	f    func(T) string
}

type handler[T any] struct {
	slot  int
	event string
	f     func(T, dom.Event)
}

type row[T any] struct {
	item  T
	id    int
	root  core.Ref
	shown []string   // by value
	slots []core.Ref // by value, found when first changed
	pass  int        // last update having it
	index int        // previous position, -1 if new
}

// The browser keeps the row of an element in this property.
var nRow = core.N("$row")

var lists int

// NewList returns a list whose items are shown with a template.
func NewList[T any, K comparable](html string) *List[T, K] { return &List[T, K]{html: html} }

// Text shows f(item) in a slot. f may read a Signal.
func (l *List[T, K]) Text(slot int, f func(T) string) {
	l.values = append(l.values, value[T]{slot, nil, f})
}

// Attr shows f(item) in an attribute of a slot; the attribute is removed if it
// is empty. f may read a Signal.
func (l *List[T, K]) Attr(slot int, name string, f func(T) string) {
	l.values = append(l.values, value[T]{slot, core.N(name), f})
}

// On calls f for the events of a slot. There is a single listener for the list:
// the event must bubble, use focusin and not focus.
func (l *List[T, K]) On(slot int, event string, f func(T, dom.Event)) {
	l.events = append(l.events, handler[T]{slot, event, f})
}

// Mount shows the list in host, which must have no other content. It is updated
// when a Signal read by items changes. key gives a different value for each
// item, allowing to move its elements instead of changing them.
func (l *List[T, K]) Mount(c *Context, host dom.AnyElement, key func(T) K, items func() []T) error {
	if l.c != nil {
		panic("ui: list mounted twice")
	}
	t, err := template(l.html)
	if err != nil {
		return err
	}
	lists++
	l.c, l.host, l.key, l.tpl, l.id = c, dom.ElementOf(host), key, t, strconv.Itoa(lists)+":"
	l.byKey, l.byID = map[K]*row[T]{}, map[int]*row[T]{}
	c.Defer(func() { l.update(nil); l.flush() })
	seen := map[string]bool{}
	for _, h := range l.events {
		if !seen[h.event] {
			seen[h.event] = true
			err := c.Scope.Listen(l.host.Ref, core.N(h.event), 0, func(r core.Ref) { l.dispatch(h.event, r) })
			if err != nil {
				return err
			}
		}
	}
	c.Effect(func() {
		l.update(items())
		l.flush()
	})
	return nil
}

func (l *List[T, K]) flush() {
	if err := l.b.Flush(); err != nil {
		OnError(err)
	}
}

func (l *List[T, K]) update(items []T) {
	l.pass++
	b, host := &l.b, l.host.Ref
	rows := make([]*row[T], len(items))
	kept := 0
	for i, item := range items {
		k := l.key(item)
		r := l.byKey[k]
		if r == nil {
			l.last++
			r = &row[T]{id: l.last, index: -1, shown: make([]string, len(l.values))}
			r.root = b.Clone(l.tpl)
			l.byKey[k] = r
			if len(l.events) > 0 {
				l.byID[r.id] = r
				b.PropString(r.root, nRow, l.id+strconv.Itoa(r.id))
			}
		} else if r.pass == l.pass {
			panic("ui: two items of a list have the same key")
		} else {
			kept++
		}
		r.item, r.pass = item, l.pass
		l.show(r)
		rows[i] = r
	}

	// Remove.
	if kept < len(l.rows) {
		if kept == 0 {
			b.Text(host, "")
		}
		for _, r := range l.rows {
			if r.pass == l.pass {
				continue
			}
			if kept > 0 {
				b.Remove(r.root)
			}
			b.Release(r.root)
			for _, s := range r.slots {
				b.Release(s)
			}
			delete(l.byID, r.id)
		}
		// The keys of the removed rows are only known from their items.
		for _, r := range l.rows {
			if r.pass != l.pass {
				delete(l.byKey, l.key(r.item))
			}
		}
	}

	// Place, from the last one. The longest series already in order stays.
	still := stable(rows)
	next := core.Null
	for i := len(rows) - 1; i >= 0; i-- {
		r := rows[i]
		if !still[i] {
			b.Insert(host, r.root, next)
		}
		next = r.root
	}
	for i, r := range rows {
		r.index = i
	}
	l.rows = rows
}

// show records the changes of the values of a row.
func (l *List[T, K]) show(r *row[T]) {
	b := &l.b
	for i, v := range l.values {
		s := v.f(r.item)
		if s == r.shown[i] {
			continue
		}
		r.shown[i] = s
		if r.index < 0 { // just cloned
			if v.attr == nil {
				b.SlotText(v.slot, s)
			} else {
				b.SlotAttr(v.slot, v.attr, s)
			}
			continue
		}
		if r.slots == nil {
			r.slots = make([]core.Ref, len(l.values))
		}
		if r.slots[i] == core.Null {
			r.slots[i] = b.CloneSlot(l.tpl, r.root, v.slot)
		}
		switch {
		case v.attr == nil:
			b.Text(r.slots[i], s)
		case s == "":
			b.RemoveAttr(r.slots[i], v.attr)
		default:
			b.Attr(r.slots[i], v.attr, s)
		}
	}
}

// stable tells which rows can stay in place: the new ones cannot, and the
// others are a longest increasing subsequence of the previous positions.
func stable[T any](rows []*row[T]) []bool {
	still := make([]bool, len(rows))
	ordered, last := true, -1
	for i, r := range rows {
		if r.index >= 0 {
			still[i] = true
			ordered = ordered && r.index > last
			last = r.index
		}
	}
	if ordered {
		return still
	}
	clear(still)
	var tails []int // tails[n] ends the best sequence of n+1 rows
	prev := make([]int, len(rows))
	for i, r := range rows {
		if r.index < 0 {
			continue
		}
		lo, hi := 0, len(tails)
		for lo < hi {
			if mid := (lo + hi) / 2; rows[tails[mid]].index < r.index {
				lo = mid + 1
			} else {
				hi = mid
			}
		}
		prev[i] = -1
		if lo > 0 {
			prev[i] = tails[lo-1]
		}
		if lo == len(tails) {
			tails = append(tails, i)
		} else {
			tails[lo] = i
		}
	}
	for i := tails[len(tails)-1]; i >= 0; i = prev[i] {
		still[i] = true
	}
	return still
}

// dispatch finds the row and the slot of an event.
func (l *List[T, K]) dispatch(event string, ev core.Ref) {
	e := dom.Wrap[dom.Event](ev)
	target, ok := dom.As[dom.Node](e.Target())
	if !ok {
		return
	}
	var r *row[T]
	for n := target; !n.IsNull(); n = n.ParentNode() {
		s, err := n.Ref.GetString(nRow)
		if id, ok := strings.CutPrefix(s, l.id); err == nil && ok {
			// strconv.Atoi would link 10 KB of reflection with TinyGo.
			n := 0
			for _, c := range id {
				n = n*10 + int(c-'0')
			}
			r = l.byID[n]
			break
		}
	}
	if r == nil {
		return
	}
	for _, h := range l.events {
		if h.event != event || l.byID[r.id] != r {
			continue // or removed by a previous handler
		}
		var b core.Batch
		slot := dom.Wrap[dom.Node](b.CloneSlot(l.tpl, r.root, h.slot))
		err := b.Flush()
		in := false
		if err == nil {
			in, err = slot.Contains(target)
		}
		slot.Release()
		if err != nil {
			OnError(err)
		} else if in {
			h.f(r.item, e)
		}
	}
}
