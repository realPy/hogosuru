//go:build js && wasm

// Command button is a minimal interactive page, to measure the size of core.
package main

import "github.com/realPy/hogosuru/v2/core"

var (
	nBody   = core.N("body")
	nAppend = core.N("append")
	nClick  = core.N("click")
)

func main() {
	if err := run(); err != nil {
		panic(err)
	}
	select {}
}

func run() error {
	t, err := core.NewTemplate("<button><!--$--></button>")
	if err != nil {
		return err
	}
	body, err := core.Document.Get(nBody)
	if err != nil {
		return err
	}
	var b core.Batch
	btn := b.Clone(t)
	label := b.SlotRef(0)
	b.Text(label, "click")
	b.Append(body, btn)
	if err := b.Flush(); err != nil {
		return err
	}
	_, err = btn.Listen(nClick, 0, func(core.Ref) {
		b.Text(label, "ok")
		b.Flush()
	})
	return err
}
