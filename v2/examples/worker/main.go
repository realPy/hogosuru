//go:build js && wasm

// Command worker counts prime numbers in a web worker: the page stays
// responsive during the computation. The same program runs on both sides.
package main

import (
	"strconv"

	"github.com/realPy/hogosuru/v2/core"
	"github.com/realPy/hogosuru/v2/dom"
	"github.com/realPy/hogosuru/v2/signal"
	"github.com/realPy/hogosuru/v2/ui"
	"github.com/realPy/hogosuru/v2/worker"
)

type Page struct {
	Form   dom.HTMLFormElement    `hogosuru:"form" on:"submit:Count"`
	Limit  *signal.Signal[string] `hogosuru:"input" prop:"value"`
	Busy   *signal.Signal[bool]   `hogosuru:"button" prop:"disabled"`
	Result *signal.Signal[string] `hogosuru:"output"`
	w      *worker.Worker
}

func (p *Page) Mount(c *ui.Context) error {
	p.Busy, p.Result = signal.New(false), signal.New("")
	err := c.Render(`<form>
<label>Primes below <input type="number" min="2" value="20000000"></label>
<button>Count</button>
<p><output></output></p>
<p>The page stays responsive meanwhile: select this text.</p>
</form>`, p)
	if err != nil {
		return err
	}
	stop, err := p.w.OnMessage(func(msg core.Ref) {
		s, _ := msg.Text()
		p.Result.Set(s)
		p.Busy.Set(false)
	})
	if err != nil {
		return err
	}
	c.Defer(stop)
	return p.w.OnError(func(err error) {
		p.Result.Set("The worker failed: " + err.Error())
		p.Busy.Set(false)
	})
}

func (p *Page) Count(e dom.SubmitEvent) {
	e.PreventDefault()
	p.Busy.Set(true)
	p.Result.Set("Counting…")
	p.w.Post(core.String(p.Limit.Peek()))
}

// primes counts the primes below n, with a sieve.
func primes(n int) int {
	composite := make([]bool, n)
	count := 0
	for i := 2; i < n; i++ {
		if composite[i] {
			continue
		}
		count++
		// i*i would overflow with TinyGo, where an int has 32 bits.
		if i > (n-1)/i {
			continue
		}
		for j := i * i; j < n; j += i {
			composite[j] = true
		}
	}
	return count
}

func main() {
	if worker.Inside() {
		page := worker.Page()
		page.OnMessage(func(msg core.Ref) {
			s, _ := msg.Text()
			n, err := strconv.Atoi(s)
			if err != nil || n < 2 {
				page.Post(core.String("Not a number above 1"))
				return
			}
			page.Post(core.String(strconv.Itoa(primes(n)) + " primes below " + s))
		})
		select {}
	}
	w, err := worker.Start("app.wasm")
	if err != nil {
		panic(err)
	}
	if err := ui.Run(dom.Doc().Body(), &Page{w: w}); err != nil {
		panic(err)
	}
	select {}
}
