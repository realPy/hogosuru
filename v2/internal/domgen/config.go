package main

// specs are the files read, in order. Extended names go to dom/z_<spec>.go.
var specs = []string{
	"dom", "html", "uievents", "pointerevents", "input-events", "cssom", "cssom-view",
	"geometry", "FileAPI", "fullscreen", "css-animations", "css-transitions", "clipboard-apis", "xhr",
}

// selected are the interfaces to generate, in addition to the ones of HTML
// elements. A member using another interface is skipped: adding an interface
// here only adds to the API.
var selected = set(
	"EventTarget", "Node", "Element", "HTMLElement", "Document", "DocumentFragment", "ShadowRoot",
	"CharacterData", "Text", "Comment", "Attr", "NamedNodeMap", "NodeList", "HTMLCollection", "DOMTokenList",
	"HTMLMediaElement", "HTMLOptionsCollection", "HTMLFormControlsCollection", "RadioNodeList", "ValidityState",
	"CSSStyleDeclaration", "CSSStyleProperties", "DOMRectReadOnly", "DOMRect",
	"Blob", "File", "FileList", "DataTransfer", "FormData",
	"Window", "Location", "History", "Storage",
	"Event", "CustomEvent", "UIEvent", "MouseEvent", "PointerEvent", "WheelEvent", "KeyboardEvent",
	"InputEvent", "FocusEvent", "CompositionEvent", "DragEvent", "ClipboardEvent", "SubmitEvent",
	"FormDataEvent", "ToggleEvent", "AnimationEvent", "TransitionEvent", "HashChangeEvent",
	"PopStateEvent", "PageTransitionEvent", "StorageEvent", "MessageEvent", "ErrorEvent",
	"PromiseRejectionEvent", "BeforeUnloadEvent", "CommandEvent", "MediaQueryList", "MediaQueryListEvent", "DOMRectList",
)

// aliases completes the typedefs of the specifications.
var aliases = map[string]string{"WindowProxy": "Window", "CSSOMString": "DOMString"}

// ownNames are used by dom.go.
var ownNames = []string{"hidden", "requestAnimationFrame", "createElement", "length"}

// skipped are members written by hand in dom.go, or not wanted.
var skipped = set(
	"HTMLElement.hidden",                                              // by hand: boolean or "until-found"
	"EventTarget.addEventListener", "EventTarget.removeEventListener", // core.Ref.Listen
	"Window.window", "Window.self", "Window.frames", // the window itself
	"Window.captureEvents", "Window.releaseEvents", "Window.status",
	"MouseEvent.layerX", "MouseEvent.layerY",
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

// initialisms are the words not written in camel case in Go.
var initialisms = map[string]string{
	"Id": "ID", "Ids": "IDs", "Url": "URL", "Uri": "URI", "Html": "HTML", "Css": "CSS", "Xml": "XML",
	"Dom": "DOM", "Ns": "NS", "Json": "JSON", "Cdata": "CDATA",
}

// words splits the names of events, all in lower case.
var words = set(
	"abort", "after", "animation", "aux", "before", "begin", "blur", "cancel", "can", "capture", "change", "changed",
	"changing", "click", "close", "command", "composition", "context", "copy", "cue", "cut", "data", "dbl",
	"down", "drag", "drop", "duration", "emptied", "end", "ended", "enter", "error", "focus", "form",
	"fullscreen", "got", "handled", "hash", "hide", "in", "input", "invalid", "iteration", "key", "language",
	"leave", "load", "loaded", "lost", "match", "menu", "message", "meta", "mouse", "move", "offline", "online",
	"out", "over", "page", "paste", "pause", "play", "playing", "pointer", "policy", "pop", "press", "print",
	"progress", "rate", "raw", "ready", "rejection", "reset", "resize", "restored", "reveal", "run", "scroll",
	"security", "seeked", "seeking", "select", "selection", "show", "slot", "snap", "stalled", "start", "state",
	"storage", "submit", "suspend", "swap", "through", "time", "toggle", "transition", "unhandled", "unload",
	"up", "update", "violation", "visibility", "volume", "waiting", "wheel",
)

func set(names ...string) map[string]bool {
	m := make(map[string]bool, len(names))
	for _, n := range names {
		m[n] = true
	}
	return m
}
