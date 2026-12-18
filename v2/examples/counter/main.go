//go:build js && wasm

// Command counter is the smallest component: a value, a value computed from it,
// and two buttons.
package main

import (
	"github.com/realPy/hogosuru/v2/dom"
	"github.com/realPy/hogosuru/v2/signal"
	"github.com/realPy/hogosuru/v2/ui"
)

type Counter struct {
	// A signal shown as the text of <output>.
	Count *signal.Signal[int] `hogosuru:"output"`
	// A memo shown as an attribute: a bool adds or removes it.
	Big *signal.Memo[bool] `hogosuru:"p" attr:"data-big"`
	// Elements, with the methods called by their events.
	Add   dom.HTMLButtonElement `hogosuru:"button.add" on:"click:Increment"`
	Reset dom.HTMLButtonElement `hogosuru:"button.reset" on:"click:Zero"`
	Note  dom.HTMLDivElement    `hogosuru:"div.note"`
}

func (v *Counter) Mount(c *ui.Context) error {
	v.Count = signal.New(0)
	v.Big = signal.Computed(func() bool { return v.Count.Get() >= 10 })
	err := c.Render(`<section>
<p>Clicked <output></output> times</p>
<button class="add">+1</button> <button class="reset">Reset</button>
<div class="note"></div>
</section>`, v)
	if err != nil {
		return err
	}
	// Show replaces what it shows when a signal it reads changes. It reads a
	// Memo: it runs again when Big changes, not at each click.
	c.Show(v.Note, func() ui.Component {
		if !v.Big.Get() {
			return nil
		}
		return ui.Func(func(c *ui.Context) error { return c.Render(`<p><em>That is a lot of clicks.</em></p>`) })
	})
	return nil
}

func (v *Counter) Increment(dom.PointerEvent) { v.Count.Update(func(n int) int { return n + 1 }) }

func (v *Counter) Zero(dom.PointerEvent) { v.Count.Set(0) }

func main() {
	if err := ui.Run(dom.Doc().Body(), &Counter{}); err != nil {
		panic(err)
	}
	select {}
}
