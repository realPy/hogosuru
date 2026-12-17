//go:build js && wasm

package module

import "github.com/realPy/hogosuru/v2/core"

var (
	nHogosuru = core.N("hogosuru")
	nStart    = core.N("start")
)

// Load starts the program at the address url. It may be compressed with gzip,
// for the servers that do not do it. Load returns once main waits for events.
// Call it from a goroutine, not from a callback.
func Load(url string) error { return start(core.String(url)) }

// Run starts a program given by its content.
func Run(wasm []byte) error { return start(core.Bytes(wasm)) }

func start(src core.Arg) error {
	h, err := core.Global.GetOwned(nHogosuru) // set by hogosuru.js
	if err != nil {
		return err
	}
	p, err := h.CallRef(nStart, src)
	if err != nil {
		return err
	}
	defer p.Release()
	v, err := p.Await()
	v.Release()
	return err
}
