// Package serviceworker runs a program in a service worker: between the pages
// and the network, to work offline or to receive notifications.
//
// The page registers it. The address must change with the program, else the
// browsers keep the old one, for example with a version:
//
//	dom.Win().Navigator().ServiceWorker().Register("hogosuru-sw.js?wasm=app.wasm&v=12")
//
// The program may be the one of the page itself:
//
//	func main() {
//		if serviceworker.Inside() {
//			serviceworker.Serve(serviceworker.Handlers{
//				Install:  func(dom.ExtendableEvent) error { return serviceworker.Precache("v12", "/", "main.css") },
//				Activate: func(dom.ExtendableEvent) error { return serviceworker.KeepCaches("v12") },
//				Fetch:    serviceworker.CacheFirst("v12"),
//			})
//		}
//		...
//	}
//
// hogosuru-sw.js (see package glue) must be at the root of the pages to serve,
// with wasm_exec.js.
package serviceworker
