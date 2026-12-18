// Package worker runs a program in a web worker, beside the page: a long
// computation there does not freeze the page. The worker has no DOM.
//
// The program may be the one of the page itself:
//
//	func main() {
//		if worker.Inside() {
//			p := worker.Page()
//			p.OnMessage(func(msg core.Ref) {
//				s, _ := msg.Text()
//				p.Post(core.String(compute(s)))
//			})
//			select {}
//		}
//		w, err := worker.Start("app.wasm")
//		w.OnMessage(func(msg core.Ref) { ... })
//		w.Post(core.String("data"))
//		...
//	}
//
// hogosuru-worker.js (see package glue) must be next to the page, with
// hogosuru.js and wasm_exec.js.
package worker
