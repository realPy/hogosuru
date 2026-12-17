//go:build js && wasm

package dom_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/realPy/hogosuru/v2/core"
	"github.com/realPy/hogosuru/v2/dom"
)

func receive[T any](t *testing.T, ch chan T) T {
	t.Helper()
	select {
	case v := <-ch:
		return v
	case <-time.After(5 * time.Second):
		t.Fatal("nothing received")
		panic("")
	}
}

func TestObservers(t *testing.T) {
	div := parse(t, `<p style="width:50px;height:20px"></p>`)
	p := div.FirstElementChild()

	sizes := make(chan float64, 9)
	ro := must[dom.ResizeObserver](t)(dom.NewResizeObserver(func(entries []dom.ResizeObserverEntry, o dom.ResizeObserver) {
		sizes <- entries[0].ContentRect().Width()
	}))
	ok(t, ro.Observe(p))
	eq(t, receive(t, sizes), 50)
	ok(t, p.SetAttribute("style", "width:70px;height:20px"))
	eq(t, receive(t, sizes), 70)
	ok(t, ro.Disconnect())
	ro.Release()

	visible := make(chan bool, 9)
	io := must[dom.IntersectionObserver](t)(dom.NewIntersectionObserver(func(entries []dom.IntersectionObserverEntry, _ dom.IntersectionObserver) {
		visible <- entries[0].IsIntersecting()
	}, dom.IntersectionObserverInit{RootMargin: "10px"}))
	ok(t, io.Observe(p))
	eq(t, receive(t, visible), true)
	io.Release()

	changes := make(chan string, 9)
	mo := must[dom.MutationObserver](t)(dom.NewMutationObserver(func(list []dom.MutationRecord, _ dom.MutationObserver) {
		for _, m := range list {
			name, _ := m.AttributeName()
			changes <- m.Type() + name
		}
	}))
	ok(t, mo.Observe(p, dom.MutationObserverInit{ChildList: true, Attributes: dom.Ptr(true)}))
	ok(t, p.SetID("x"))
	ok(t, p.Append(dom.Str("text")))
	eq(t, receive(t, changes), "attributesid")
	eq(t, receive(t, changes), "childList")
	ok(t, mo.Disconnect())
	mo.Release()
}

func TestDataAndSVG(t *testing.T) {
	div := parse(t, `<p data-user-id="3"></p>`)
	p := div.FirstElementChild()
	v, set := p.Data("user-id")
	eq(t, v, "3")
	eq(t, set, true)
	ok(t, p.SetData("x", "é"))
	_, set = p.Data("nope")
	eq(t, set, false)

	svg, circle := must[dom.SVGElement](t)(dom.NewSVG("svg")), must[dom.SVGElement](t)(dom.NewSVG("circle"))
	defer svg.Release()
	defer circle.Release()
	ok(t, circle.SetAttribute("r", "5"))
	ok(t, svg.Append(circle))
	ok(t, div.Append(svg))
	g, found := dom.As[dom.SVGGraphicsElement](circle)
	eq(t, found, true)
	box := must[dom.DOMRect](t)(g.GetBBox())
	defer box.Release()
	eq(t, box.Width(), 10)
	ok(t, p.InsertAdjacentText("beforeend", "end"))
	eq(t, p.TextContent(), "end")
}

func TestCanvas(t *testing.T) {
	parse(t, "")
	c := dom.NewCanvas()
	defer c.Release()
	ok(t, c.SetWidth(10))
	ok(t, c.SetHeight(10))
	ctx := must[dom.CanvasRenderingContext2D](t)(c.Context2D(dom.CanvasRenderingContext2DSettings{WillReadFrequently: true}))
	defer ctx.Release()
	ok(t, ctx.SetFillStyle(core.String("#ff0000")))
	ok(t, ctx.FillRect(0, 0, 5, 5))
	copied := dom.NewCanvas()
	defer copied.Release()
	other := must[dom.CanvasRenderingContext2D](t)(copied.Context2D())
	defer other.Release()
	ok(t, other.DrawImage(c.Arg(), 3, 0))
	ok(t, other.DrawImageWith(c.Arg(), 0, 10, 20, 20))
	ok(t, other.DrawImagePart(c.Arg(), 0, 0, 5, 5, 100, 100, 1, 1))
	for x, y := range map[int]int{7: 0, 2: 12, 100: 100} {
		px := must[dom.ImageData](t)(other.GetImageData(x, y, 1, 1))
		eq(t, string(must[[]byte](t)(px.Data().Bytes())), "\xff\x00\x00\xff")
		px.Release()
	}
	pattern := must[dom.CanvasPattern](t)(other.CreatePattern(c.Arg(), "repeat"))
	ok(t, other.SetFillStyle(pattern.Arg()))
	pattern.Release()
	bitmap := must[dom.ImageBitmap](t)(must[dom.Promise[dom.ImageBitmap]](t)(dom.Win().CreateImageBitmapPart(c.Arg(), 0, 0, 4, 3)).Await())
	eq(t, bitmap.Width(), 4)
	bitmap.Release()
	img := must[dom.ImageData](t)(ctx.GetImageData(4, 0, 2, 1))
	defer img.Release()
	eq(t, string(must[[]byte](t)(img.Data().Bytes())), "\xff\x00\x00\xff\x00\x00\x00\x00")
	blob := make(chan string, 1)
	ok(t, c.ToBlob(func(b dom.Blob) { blob <- b.Type() }))
	eq(t, receive(t, blob), "image/png")
	if _, err := c.WebGPU(); err != nil {
		t.Fatal(err)
	}
}

func TestFilesAndForms(t *testing.T) {
	// Their statics are kept by the window.
	dom.URLCanParse("x")
	dom.CSSSupports("color", "red")
	for range must[dom.URLSearchParams](t)(dom.NewURLSearchParams()).All() {
	}
	div := parse(t, `<form><input name="a" value="1"><input name="b" value="é"></form>`)
	form, _ := dom.As[dom.HTMLFormElement](div.FirstElementChild())
	fd := must[dom.FormData](t)(dom.NewFormDataWith(form, nil))
	defer fd.Release()
	file := must[dom.File](t)(dom.NewFile([]core.Arg{core.String("ab"), core.Bytes([]byte{99})}, "f.txt", dom.FilePropertyBag{Type: "text/plain"}))
	defer file.Release()
	eq(t, file.Size(), 3)
	ok(t, fd.AppendBlob("f", file))
	got := ""
	for k, v := range fd.All() {
		if s, err := v.Text(); err == nil {
			got += k + "=" + s + " "
		} else {
			got += k + ":" + dom.Wrap[dom.File](v).Name()
		}
		v.Release()
	}
	eq(t, got, "a=1 b=é f:f.txt")

	u := must[dom.URL](t)(dom.NewURL("../x?q=1&r=2", "https://example.com/a/b"))
	defer u.Release()
	eq(t, u.Href(), "https://example.com/x?q=1&r=2")
	ok(t, u.SearchParams().Append("s", "a b"))
	got = ""
	for k, v := range u.SearchParams().All() {
		got += k + v
	}
	eq(t, got, "q1r2sa b")
	eq(t, u.Search(), "?q=1&r=2&s=a+b")
	address := must[string](t)(dom.URLCreateObjectURL(file.Arg()))
	eq(t, strings.HasPrefix(address, "blob:"), true)
	ok(t, dom.URLRevokeObjectURL(address))

	eq(t, must[string](t)(dom.CSSEscape("a.b")), `a\.b`)
}

func TestNavigator(t *testing.T) {
	n := dom.Win().Navigator()
	if n.Language() == "" || len(n.Languages()) == 0 || n.UserAgent() == "" {
		t.Error("no language")
	}
	e := must[dom.StorageEstimate](t)(must[dom.Promise[dom.StorageEstimate]](t)(n.Storage().Estimate()).Await())
	if e.Quota == nil || *e.Quota <= 0 {
		t.Errorf("%+v", e)
	}
	// Without the focus, a page may not write in the clipboard: only the type of
	// the error is checked.
	if p, err := n.Clipboard().WriteText("x"); err != nil {
		t.Error(err)
	} else if _, err := p.Await(); err != nil && !strings.Contains(err.Error(), "NotAllowedError") {
		t.Error(err)
	}
	ran := make(chan string, 1)
	p := must[dom.Promise[core.Ref]](t)(n.Locks().Request("l", func(l dom.Lock) core.Arg {
		ran <- l.Name()
		return core.Int(4)
	}))
	v := must[core.Ref](t)(p.Await())
	defer v.Release()
	eq(t, must[float64](t)(v.Float()), 4)
	eq(t, receive(t, ran), "l")
}

func TestAbort(t *testing.T) {
	s := must[dom.AbortSignal](t)(dom.AbortSignalTimeout(10))
	defer s.Release()
	ch := make(chan string, 1)
	defer s.OnAbort(func(dom.Event) { ch <- "aborted" }).Stop()
	eq(t, receive(t, ch), "aborted")
	eq(t, s.Aborted(), true)
	eq(t, strings.HasPrefix(s.Reason().Err().Error(), "TimeoutError"), true)

	c := must[dom.AbortController](t)(dom.NewAbortController())
	defer c.Release()
	ok(t, c.Abort(core.String("why")))
	eq(t, must[string](t)(c.Signal().Reason().Text()), "why")

	h := must[dom.Headers](t)(dom.NewHeaders())
	defer h.Release()
	ok(t, h.Append("X-A", "1"))
	got := ""
	for k, v := range h.All() {
		got += k + v
	}
	eq(t, got, "x-a1")

	var sent string
	bc := must[dom.BroadcastChannel](t)(dom.NewBroadcastChannel("c"))
	other := must[dom.BroadcastChannel](t)(dom.NewBroadcastChannel("c"))
	done := make(chan struct{})
	l := other.OnMessage(func(e dom.MessageEvent) { sent, _ = e.Data().Text(); close(done) })
	ok(t, bc.PostMessage(core.String("hi")))
	<-done
	eq(t, sent, "hi")
	l.Stop()
	for _, c := range []dom.BroadcastChannel{bc, other} {
		c.Close()
		c.Release()
	}
}

// Two connections in the same page, exchanging texts and bytes.
func TestWebRTC(t *testing.T) {
	parse(t, "")
	var s core.Scope
	defer s.Close()
	a := must[dom.RTCPeerConnection](t)(dom.NewRTCPeerConnection())
	b := must[dom.RTCPeerConnection](t)(dom.NewRTCPeerConnection(dom.RTCConfiguration{IceServers: []dom.RTCIceServer{}}))
	for from, to := range map[dom.RTCPeerConnection]dom.RTCPeerConnection{a: b, b: a} {
		s.Own(from.Ref)
		s.Defer(func() { from.Close() })
		s.Defer(from.OnIceCandidate(func(e dom.RTCPeerConnectionIceEvent) {
			c := e.Candidate()
			if c.IsNull() {
				return
			}
			init, err := c.ToJSON()
			if err != nil {
				t.Error(err)
				return
			}
			p, err := to.AddIceCandidate(init)
			if err != nil {
				t.Error(err)
			}
			p.Release()
		}).Stop)
	}
	got := make(chan string, 4)
	s.Defer(b.OnDataChannel(func(e dom.RTCDataChannelEvent) {
		c := dom.Wrap[dom.RTCDataChannel](s.Own(must[core.Ref](t)(e.Channel().Ref.Dup())))
		ok(t, c.SetBinaryType(dom.BinaryTypeArraybuffer))
		s.Defer(c.OnMessage(func(e dom.MessageEvent) {
			if text, err := e.Data().Text(); err == nil {
				got <- c.Label() + ":" + text
				ok(t, c.Send(core.String("answer")))
			} else {
				got <- string(must[[]byte](t)(e.Data().Bytes()))
			}
		}).Stop)
	}).Stop)
	c := must[dom.RTCDataChannel](t)(a.CreateDataChannel("files"))
	s.Own(c.Ref)
	open, answer := make(chan bool, 1), make(chan string, 1)
	s.Defer(c.OnOpen(func(dom.Event) { open <- true }).Stop)
	s.Defer(c.OnMessage(func(e dom.MessageEvent) { answer <- must[string](t)(e.Data().Text()) }).Stop)

	done := func(p dom.Promise[struct{}], err error) {
		t.Helper()
		ok(t, err)
		_, err = p.Await()
		ok(t, err)
	}
	offer := must[dom.RTCSessionDescriptionInit](t)(must[dom.Promise[dom.RTCSessionDescriptionInit]](t)(a.CreateOffer()).Await())
	done(a.SetLocalDescription(dom.RTCLocalSessionDescriptionInit(offer)))
	done(b.SetRemoteDescription(offer))
	reply := must[dom.RTCSessionDescriptionInit](t)(must[dom.Promise[dom.RTCSessionDescriptionInit]](t)(b.CreateAnswer()).Await())
	eq(t, reply.Type, dom.RTCSdpTypeAnswer)
	done(b.SetLocalDescription(dom.RTCLocalSessionDescriptionInit(reply)))
	done(a.SetRemoteDescription(reply))
	receive(t, open)
	ok(t, c.Send(core.String("héllo")))
	ok(t, c.Send(core.Bytes([]byte{0, 1, 255})))
	eq(t, receive(t, got), "files:héllo")
	eq(t, receive(t, got), "\x00\x01\xff")
	eq(t, receive(t, answer), "answer")
	eq(t, a.ConnectionState(), dom.RTCPeerConnectionStateConnected)
}

func TestDirectory(t *testing.T) {
	parse(t, "")
	root := must[dom.FileSystemDirectoryHandle](t)(must[dom.Promise[dom.FileSystemDirectoryHandle]](t)(dom.Win().Navigator().Storage().GetDirectory()).Await())
	defer root.Release()
	for _, name := range []string{"a.txt", "é.txt"} {
		f := must[dom.FileSystemFileHandle](t)(must[dom.Promise[dom.FileSystemFileHandle]](t)(root.GetFileHandle(name, dom.FileSystemGetFileOptions{Create: true})).Await())
		f.Release()
	}
	seen := map[string]bool{}
	ok(t, root.Each(func(name string, h dom.FileSystemHandle) error {
		seen[name] = h.Name() == name && h.Kind() == dom.FileSystemHandleKindFile
		h.Release()
		return nil
	}))
	eq(t, len(seen), 2)
	eq(t, seen["a.txt"] && seen["é.txt"], true)
	stop := errors.New("stop")
	eq(t, root.Each(func(_ string, h dom.FileSystemHandle) error { h.Release(); return stop }), stop)
	for name := range seen {
		_, err := must[dom.Promise[struct{}]](t)(root.RemoveEntry(name)).Await()
		ok(t, err)
	}
}
