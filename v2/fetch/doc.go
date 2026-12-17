// Package fetch makes HTTP requests. It is much smaller than net/http, which
// also works in a browser.
//
//	text, err := fetch.Text("main.html")
//
//	r, err := fetch.Do("app/data", fetch.Request{Method: "POST", Body: core.String(data)})
//	if err != nil {
//		return err // no answer: see r.OK for the status
//	}
//	defer r.Close()
//
// All the functions wait for the answer: call them from a goroutine, or from
// ui.Loader, not from a callback.
package fetch
