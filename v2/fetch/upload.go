//go:build js && wasm

package fetch

import (
	"errors"
	"strings"

	"github.com/realPy/hogosuru/v2/core"
)

var (
	nXHR          = core.N("XMLHttpRequest")
	nOpen         = core.N("open")
	nSetHeader    = core.N("setRequestHeader")
	nAllHeaders   = core.N("getAllResponseHeaders")
	nResponseType = core.N("responseType")
	nResponseURL  = core.N("responseURL")
	nResponse     = core.N("response")
	nWithCreds    = core.N("withCredentials")
	nUpload       = core.N("upload")
	nSend         = core.N("send")
	nAbort        = core.N("abort")
	nAborted      = core.N("aborted")
	nProgress     = core.N("progress")
	nLoad         = core.N("load")
	nLoaded       = core.N("loaded")
	nTotal        = core.N("total")
	nError        = core.N("error")
	nResponseCtor = core.N("Response")
)

// Upload is Do, a POST by default, calling progress while the body is sent: with
// the number of bytes sent and their total, 0 if it is not known. The last call
// is for the whole body. progress must not wait.
//
// fetch, in the browsers, does not tell the progress: Upload uses XMLHttpRequest.
// Unlike Do, the response is only available once it is entirely received.
func Upload(url string, r Request, progress func(sent, total int64)) (*Response, error) {
	ctor, err := core.Global.GetOwned(nXHR)
	if err != nil {
		return nil, err
	}
	x, err := ctor.New()
	if err != nil {
		return nil, err
	}
	var s core.Scope
	defer s.Close()
	s.Own(x)
	if r.Method == "" {
		r.Method = "POST"
	}
	if err := x.Call(nOpen, core.String(r.Method), core.String(url)); err != nil {
		return nil, err
	}
	for k, v := range r.Headers {
		if err := x.Call(nSetHeader, core.String(k), core.String(v)); err != nil {
			return nil, err
		}
	}
	if r.Credentials == "include" {
		if err := x.Set(nWithCreds, core.Bool(true)); err != nil {
			return nil, err
		}
	}
	if r.Timeout > 0 {
		if err := x.Set(nTimeout, core.Int(r.Timeout)); err != nil {
			return nil, err
		}
	}
	if err := x.SetString(nResponseType, "arraybuffer"); err != nil {
		return nil, err
	}

	end := make(chan error, 1)
	for name, err := range map[*core.Name]error{
		nLoad:    nil,
		nError:   errors.New("fetch: " + url + ": network error"),
		nTimeout: &core.Error{Name: "TimeoutError", Message: "signal timed out"},
		nAbort:   &core.Error{Name: "AbortError", Message: "the request was cancelled"},
	} {
		if err := s.Listen(x, name, 0, func(core.Ref) {
			select {
			case end <- err:
			default:
			}
		}); err != nil {
			return nil, err
		}
	}
	if progress != nil {
		// Listening to the upload makes the browser ask the permission to another
		// site, hence only if wanted.
		up, err := x.GetOwned(nUpload)
		if err != nil {
			return nil, err
		}
		report := func(e core.Ref) {
			sent, _ := e.GetFloat(nLoaded)
			total, _ := e.GetFloat(nTotal)
			progress(int64(sent), int64(total))
		}
		// load has the final numbers, that progress may not have.
		for _, name := range []*core.Name{nProgress, nLoad} {
			if err := s.Listen(up, name, 0, report); err != nil {
				return nil, err
			}
		}
	}
	if !r.Signal.IsNull() {
		if aborted, err := r.Signal.GetBool(nAborted); err != nil {
			return nil, err
		} else if aborted {
			return nil, &core.Error{Name: "AbortError", Message: "the request was cancelled"}
		}
		if err := s.Listen(r.Signal, nAbort, 0, func(core.Ref) { x.Call(nAbort) }); err != nil {
			return nil, err
		}
	}
	body := r.Body
	if body == (core.Arg{}) {
		body = core.Null.Arg()
	}
	if err := x.Call(nSend, body); err != nil {
		return nil, err
	}
	if err := <-end; err != nil {
		return nil, err
	}
	return response(x)
}

// response makes the same Response as Do.
func response(x core.Ref) (*Response, error) {
	status, err := x.GetInt(nStatus)
	if err != nil {
		return nil, err
	}
	address, err := x.GetString(nResponseURL)
	if err != nil {
		return nil, err
	}
	raw, err := x.CallString(nAllHeaders)
	if err != nil && !core.IsNull(err) {
		return nil, err
	}
	var headers []core.Arg
	for _, line := range strings.Split(raw, "\r\n") {
		if k, v, ok := strings.Cut(line, ":"); ok {
			headers = append(headers, core.Array(core.String(k), core.String(strings.TrimSpace(v))))
		}
	}
	body, err := x.GetOwned(nResponse)
	if err != nil {
		return nil, err
	}
	content := body.Arg()
	if status == 204 || status == 205 || status == 304 { // never have a body
		content = core.Null.Arg()
	}
	var o core.Fields
	o.Add(nStatus, core.Int(status))
	o.Add(nHeaders, core.Array(headers...))
	ctor, err := core.Global.GetOwned(nResponseCtor)
	if err != nil {
		return nil, err
	}
	ref, err := ctor.New(content, o.Arg())
	if err != nil {
		return nil, err
	}
	return &Response{Ref: ref, Status: status, OK: status >= 200 && status < 300, URL: address}, nil
}
