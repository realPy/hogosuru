package main

import "regexp"

// specs are the files read, in order. Their interfaces go to dom/z_<spec>.go.
var specs = []string{
	"dom", "html", "uievents", "pointerevents", "input-events", "touch-events", "cssom", "cssom-view",
	"geometry", "FileAPI", "fullscreen", "clipboard-apis", "xhr", "fetch", "url", "urlpattern",
	"streams", "encoding", "compression", "websockets", "service-workers", "push-api", "notifications",
	"permissions", "storage", "web-locks", "fs", "entries-api", "selection-api",
	"intersection-observer", "resize-observer", "reporting", "hr-time", "performance-timeline",
	"navigation-timing", "resource-timing", "server-timing", "user-timing", "paint-timing",
	"event-timing", "largest-contentful-paint", "web-animations", "web-animations-2",
	"scroll-animations", "css-animations", "css-animations-2", "css-transitions", "css-transitions-2",
	"css-view-transitions", "css-font-loading", "css-highlight-api",
	"css-conditional", "css-conditional-5", "css-cascade", "css-cascade-6", "css-contain",
	"css-counter-styles", "css-fonts", "css-fonts-5", "css-nesting", "css-properties-values-api",
	"css-anchor-position", "css-typed-om", "mathml-core", "SVG", "geolocation", "gamepad", "orientation-event",
	"screen-orientation", "screen-wake-lock", "vibration", "beacon", "badging", "web-share",
	"pointerlock", "picture-in-picture", "media-playback-quality", "media-capabilities", "media-source",
	"mediacapture-streams", "mediastream-recording", "mediasession", "encrypted-media", "webvtt",
	"webaudio", "speech-api", "webcodecs", "webrtc", "webrtc-encoded-transform", "webtransport",
	"webauthn", "credential-management", "cookiestore", "trusted-types", "CSP",
	"scroll-to-text-fragment", "webidl", "referrer-policy", "webgl1", "webgl2", "webgpu",
}

// selected are the interfaces to generate. It is filled with the ones that all
// browsers have, in webref/baseline.txt, with their parents. A member using
// another interface is left out: adding one here only adds to the API.
var selected = set(
	"DragEvent", "TouchEvent", "Touch", "TouchList", // missing from Safari on computers
	"MediaStreamTrackEvent", "HTMLElement", "SVGElement", "SVGGraphicsElement", "SVGSVGElement",
	// Used by the others, but not known as separate interfaces by MDN.
	"CSSStyleProperties", "DeviceMotionEventAcceleration", "DeviceMotionEventRotationRate", "DeviceChangeEvent",
	"MediaKeys", "MediaKeySession", "MediaKeySystemAccess", "MediaKeyStatusMap", "TrustedTypePolicyFactory", "FontFaceSetLoadEvent",
)

// excluded matches the interfaces of the baseline that are not generated.
var excluded = regexp.MustCompile(`^(ANGLE|EXT|OES|OVR|WEBGL|KHR|NV)_|^WebGLVertexArrayObjectOES$|` + // extensions of WebGL
	`^IDB|^(Crypto|CryptoKey|SubtleCrypto)$|` + // packages storage and webcrypto
	// Only exist inside of workers and worklets.
	`GlobalScope$|^(WorkerNavigator|WorkerLocation|AudioWorkletProcessor|FileReaderSync|FileSystemSyncAccessHandle|RTCRtpScriptTransformer)$|` +
	`^HTMLUnknownElement$|` +
	// A type derived from Element has hundreds of methods, that the compiler
	// repeats for each one: the 90 types of SVG took gigabytes of memory. See
	// kept, and NewSVG.
	`^SVG`)

// aliases completes the typedefs of the specifications.
var aliases = map[string]string{"WindowProxy": "Window", "CSSOMString": "DOMString",
	"SVGRect": "DOMRect", "SVGPoint": "DOMPoint", "SVGMatrix": "DOMMatrix", "AlgorithmIdentifier": "any"}

// ownNames are used by dom.go.
var ownNames = []string{
	"hidden", "requestAnimationFrame", "createElement", "createElementNS", "length", "from", "Array", "entries",
	"size", "get", "set", "has", "add", "delete", "clear", "getContext", "dataset",
	"next", "done", "value",
}

// once are the operations calling their functions at most once, that can then be
// freed.
var once = set(
	"HTMLCanvasElement.toBlob", "Window.queueMicrotask", "Geolocation.getCurrentPosition", "DataTransferItem.getAsString",
	"FileSystemDirectoryReader.readEntries", "FileSystemEntry.getParent", "FileSystemDirectoryEntry.getFile",
	"FileSystemDirectoryEntry.getDirectory", "FileSystemFileEntry.file", "Document.startViewTransition",
	"HTMLVideoElement.requestVideoFrameCallback", "BaseAudioContext.decodeAudioData", "LockManager.request",
)

// renames shortens the names made from the arguments of overloaded operations.
var renames = map[string]string{
	"FormData.AppendNameBlobValue":                                     "AppendBlob",
	"FormData.SetNameBlobValue":                                        "SetBlob",
	"LockManager.RequestNameOptionsCallback":                           "RequestWith",
	"CanvasRenderingContext2D.SetTransformTransform":                   "SetTransformMatrix",
	"OffscreenCanvasRenderingContext2D.SetTransformTransform":          "SetTransformMatrix",
	"CanvasRenderingContext2D.DrawImageImageSxSySwShDxDyDwDh":          "DrawImagePart",
	"OffscreenCanvasRenderingContext2D.DrawImageImageSxSySwShDxDyDwDh": "DrawImagePart",
	"Window.CreateImageBitmapImageSxSySwSh":                            "CreateImageBitmapPart",
	"ImageData.NewImageDataDataSw":                                     "NewImageDataFrom",
	"CookieStore.GetOptions":                                           "GetWith",
	"CookieStore.GetAllOptions":                                        "GetAllWith",
	"URLPattern.NewURLPatternInputOptions":                             "NewURLPatternInput",
}

// notLegacy are members marked as legacy in the specifications, but common.
var notLegacy = set("Element.insertAdjacentElement", "Element.insertAdjacentText")

// outputs are the arguments receiving data: a copy of Go bytes would be useless.
var outputs = set("destination", "dstData")

// skipped are members written by hand in dom.go, or not wanted.
var skipped = set(
	"HTMLElement.hidden",                                              // by hand: boolean or "until-found"
	"EventTarget.addEventListener", "EventTarget.removeEventListener", // core.Ref.Listen
	"Window.window", "Window.self", "Window.frames", // the window itself
	"Window.captureEvents", "Window.releaseEvents", "Window.status",
	"MouseEvent.layerX", "MouseEvent.layerY",
	"Window.setTimeout", "Window.setInterval", "Window.clearTimeout", "Window.clearInterval", // package time
	"HTMLCanvasElement.getContext", "OffscreenCanvas.getContext", // by hand, with the right type
	"HTMLElement.dataset", "SVGElement.dataset", "MathMLElement.dataset", // Data and SetData
	"Window.requestAnimationFrame",                                     // by hand, freeing the function
	"UIEvent.which", "KeyboardEvent.charCode", "KeyboardEvent.keyCode", // deprecated
)

// throws are the attributes that browsers may refuse to read.
var throws = set("Window.localStorage", "Window.sessionStorage", "Storage.length")

// types replaces the type of an attribute, an argument or a result.
var types = map[string]string{
	// null only for documents and doctypes.
	"Node.textContent": "DOMString",
	// They return their argument: a second Ref to it would only be a leak.
	"Node.appendChild()":            "undefined",
	"Node.insertBefore()":           "undefined",
	"Node.removeChild()":            "undefined",
	"Node.replaceChild()":           "undefined",
	"Element.removeAttributeNode()": "undefined",
	// Or the index of an option.
	"HTMLSelectElement.add(before)":     "HTMLElement",
	"HTMLOptionsCollection.add(before)": "HTMLElement",
	// Promises in the latest draft, nothing in most browsers.
	"Element.scroll()":         "undefined",
	"Element.scrollTo()":       "undefined",
	"Element.scrollBy()":       "undefined",
	"Element.scrollIntoView()": "undefined",
	"Window.scroll()":          "undefined",
	"Window.scrollTo()":        "undefined",
	"Window.scrollBy()":        "undefined",
}

// eventTypes decides for the events of events.json that are ambiguous.
var eventTypes = map[string]string{
	"Window.error":  "ErrorEvent",
	"Element.focus": "FocusEvent", "Element.blur": "FocusEvent",
	"Window.focus": "FocusEvent", "Window.blur": "FocusEvent",
}

// extraEvents have no "on" attribute.
var extraEvents = map[string][]string{
	"Element": {
		"focusin:FocusEvent", "focusout:FocusEvent",
		"compositionstart:CompositionEvent", "compositionupdate:CompositionEvent", "compositionend:CompositionEvent",
	},
	"Document": {"DOMContentLoaded:Event"},
}

func set(names ...string) map[string]bool {
	m := make(map[string]bool, len(names))
	for _, n := range names {
		m[n] = true
	}
	return m
}
