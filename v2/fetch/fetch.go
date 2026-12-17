//go:build js && wasm

package fetch

import (
	"errors"
	"strconv"

	"github.com/realPy/hogosuru/v2/core"
)

var (
	nFetch       = core.N("fetch")
	nMethod      = core.N("method")
	nHeaders     = core.N("headers")
	nBody        = core.N("body")
	nSignal      = core.N("signal")
	nCredentials = core.N("credentials")
	nStatus      = core.N("status")
	nOK          = core.N("ok")
	nURL         = core.N("url")
	nGet         = core.N("get")
	nText        = core.N("text")
	nJSON        = core.N("json")
	nArrayBuffer = core.N("arrayBuffer")
)

// Request gives the options of a request. The zero value is a GET.
type Request struct {
	Method  string
	Headers map[string]string
	// Body is a core.String, core.Bytes, or the Arg of a FormData or a Blob.
	Body core.Arg
	// Credentials is "omit", "same-origin" (by default) or "include".
	Credentials string
	// Signal is an AbortSignal, to cancel the request.
	Signal core.Ref
}

// Response is the answer of a server.
type Response struct {
	Ref    core.Ref
	Status int
	OK     bool   // the status is 2xx
	URL    string // after the redirections
}

// Do makes a request. The error is about the network: a status such as 404 is
// not one. The response must be closed.
func Do(url string, r Request) (*Response, error) {
	var o core.Fields
	if r.Method != "" {
		o.Add(nMethod, core.String(r.Method))
	}
	if len(r.Headers) > 0 {
		var pairs []core.Arg
		for k, v := range r.Headers {
			pairs = append(pairs, core.Array(core.String(k), core.String(v)))
		}
		o.Add(nHeaders, core.Array(pairs...))
	}
	if r.Body != (core.Arg{}) {
		o.Add(nBody, r.Body)
	}
	if r.Credentials != "" {
		o.Add(nCredentials, core.String(r.Credentials))
	}
	if !r.Signal.IsNull() {
		o.Add(nSignal, r.Signal.Arg())
	}
	ref, err := await(core.Global.CallRef(nFetch, core.String(url), o.Arg()))
	if err != nil {
		return nil, err
	}
	resp := &Response{Ref: ref}
	if resp.Status, err = ref.GetInt(nStatus); err == nil {
		if resp.OK, err = ref.GetBool(nOK); err == nil {
			resp.URL, err = ref.GetString(nURL)
		}
	}
	if err != nil {
		resp.Close()
		return nil, err
	}
	return resp, nil
}

func await(promise core.Ref, err error) (core.Ref, error) {
	if err != nil {
		return core.Null, err
	}
	defer promise.Release()
	return promise.Await()
}

// Close frees the response.
func (r *Response) Close() { r.Ref.Release() }

// Header returns a header, empty if it is missing.
func (r *Response) Header(name string) string {
	h, err := r.Ref.GetOwned(nHeaders)
	if err != nil {
		return ""
	}
	v, _ := h.CallString(nGet, core.String(name))
	return v
}

// Text returns the body. A body can only be read once.
func (r *Response) Text() (string, error) {
	v, err := await(r.Ref.CallRef(nText))
	if err != nil {
		return "", err
	}
	defer v.Release()
	return v.Text()
}

// Bytes returns the body.
func (r *Response) Bytes() ([]byte, error) {
	v, err := await(r.Ref.CallRef(nArrayBuffer))
	if err != nil {
		return nil, err
	}
	defer v.Release()
	return v.Bytes()
}

// JSON returns the body decoded by the browser, to be released.
func (r *Response) JSON() (core.Ref, error) { return await(r.Ref.CallRef(nJSON)) }

func get(url string) (*Response, error) {
	r, err := Do(url, Request{})
	if err == nil && !r.OK {
		r.Close()
		return nil, errors.New("fetch: " + url + ": HTTP " + strconv.Itoa(r.Status))
	}
	return r, err
}

// Text returns the content of url. A status other than 2xx is an error.
func Text(url string) (string, error) {
	r, err := get(url)
	if err != nil {
		return "", err
	}
	defer r.Close()
	return r.Text()
}

// Bytes returns the content of url. A status other than 2xx is an error.
func Bytes(url string) ([]byte, error) {
	r, err := get(url)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	return r.Bytes()
}
