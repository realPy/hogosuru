// Package names converts the names of the web platform to Go names.
package names

import (
	"go/token"
	"strings"
)

// split cuts a camelCase, kebab-case or SNAKE_CASE name in words.
func split(s string) []string {
	var out []string
	for _, part := range strings.FieldsFunc(s, func(r rune) bool { return r == '-' || r == '_' || r == ' ' || r == '/' || r == '.' || r == '+' }) {
		if strings.ToUpper(part) == part && strings.Contains(s, "_") {
			out = append(out, strings.ToLower(part))
			continue
		}
		start := 0
		for i := 1; i < len(part); i++ {
			if isUpper(part[i]) && (!isUpper(part[i-1]) || i+1 < len(part) && isLower(part[i+1])) {
				out = append(out, part[start:i])
				start = i
			}
		}
		out = append(out, part[start:])
	}
	return out
}

func isUpper(c byte) bool { return c >= 'A' && c <= 'Z' }
func isLower(c byte) bool { return c >= 'a' && c <= 'z' }

func title(w string) string {
	w = strings.ToUpper(w[:1]) + w[1:]
	if i := initialisms[w]; i != "" {
		return i
	}
	return w
}

// Export returns the exported Go name of s.
func Export(s string) string {
	var b strings.Builder
	for _, w := range split(s) {
		b.WriteString(title(w))
	}
	return b.String()
}

// Param returns a Go name for an argument.
func Param(s string) string {
	s = strings.ReplaceAll(s, "-", "_")
	if token.IsKeyword(s) || s == "o" || s == "args" || s == "string" || s == "len" || s == "append" || s == "core" {
		return s + "_"
	}
	return s
}

// ExportEvent returns the Go name of an event such as "pointerdown", and
// whether all of its words are known.
func ExportEvent(s string) (string, bool) {
	if strings.ToLower(s) != s {
		return Export(s), true
	}
	// best[i] is the shortest list of words making s[:i].
	best := make([][]string, len(s)+1)
	best[0] = []string{}
	for i := 1; i <= len(s); i++ {
		for j := 0; j < i; j++ {
			if best[j] != nil && words[s[j:i]] && (best[i] == nil || len(best[j])+1 < len(best[i])) {
				best[i] = append(append([]string{}, best[j]...), s[j:i])
			}
		}
	}
	if best[len(s)] == nil {
		return title(s), false
	}
	return Export(strings.Join(best[len(s)], "-")), true
}

// initialisms are the words not written in camel case in Go.
var initialisms = map[string]string{
	"Id": "ID", "Ids": "IDs", "Url": "URL", "Uri": "URI", "Html": "HTML", "Css": "CSS", "Xml": "XML",
	"Dom": "DOM", "Ns": "NS", "Json": "JSON", "Cdata": "CDATA",
}

// words splits the names of events, all in lower case.
var words = set(
	"abort", "absolute", "add", "after", "amount", "animation", "audio", "aux", "available", "before", "begin",
	"blur", "boundary", "buffer", "buffered", "can", "cancel", "candidate", "capture", "change", "changed",
	"changing", "channel", "click", "close", "closed", "closing", "command", "complete", "composition",
	"connected", "connection", "context", "controller", "copy", "cue", "current", "cut", "data", "dbl", "dequeue",
	"device", "disconnected", "dispose", "done", "down", "drag", "drop", "duration", "emptied", "encrypted",
	"end", "ended", "enter", "entry", "error", "exit", "finish", "focus", "for", "form", "found", "full",
	"fullscreen", "gamepad", "gathering", "got", "handled", "hash", "hide", "ice", "in", "input", "invalid",
	"iteration", "key", "language", "leave", "load", "loaded", "loading", "lock", "lost", "low", "mark", "match",
	"menu", "message", "meta", "motion", "mouse", "move", "mute", "navigate", "needed", "negotiation", "no",
	"offline", "online", "open", "orientation", "out", "over", "page", "pair", "paste", "pause", "picture",
	"play", "playing", "pointer", "policy", "pop", "press", "print", "processor", "progress", "rate", "raw",
	"ready", "rejection", "release", "remove", "removed", "repeat", "reset", "resize", "resource", "restored",
	"result", "resume", "reveal", "run", "scroll", "security", "seeked", "seeking", "select", "selected",
	"selection", "show", "signaling", "sink", "slot", "snap", "sound", "source", "speech", "stalled", "start",
	"state", "statuses", "stop", "storage", "submit", "success", "suspend", "swap", "through", "time", "timing",
	"toggle", "tone", "touch", "track", "transition", "uncaptured", "unhandled", "unload", "unmute", "up",
	"update", "violation", "visibility", "voices", "volume", "waiting", "wheel",
)

func set(names ...string) map[string]bool {
	m := make(map[string]bool, len(names))
	for _, n := range names {
		m[n] = true
	}
	return m
}
