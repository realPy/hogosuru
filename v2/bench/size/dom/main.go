//go:build js && wasm

// Command dom is the page of size/button written with package dom, with a text
// field, to check that only what is used is linked.
package main

import "github.com/realPy/hogosuru/v2/dom"

func main() {
	name, btn, out := dom.NewInput(), dom.NewButton(), dom.NewP()
	name.SetPlaceholder("Name")
	btn.SetTextContent("Hello")
	btn.OnClick(func(dom.PointerEvent) { out.SetTextContent("Hello " + name.Value()) })
	if err := dom.Doc().Body().Append(name, btn, out); err != nil {
		panic(err)
	}
	select {}
}
