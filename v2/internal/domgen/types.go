package main

import (
	"fmt"
	"slices"
	"strings"

	"github.com/realPy/hogosuru/v2/internal/webidl"
)

type kind int

const (
	kVoid kind = iota
	kString
	kEnum
	kBool
	kInt
	kInt64
	kFloat
	kIface
	kDict
	kAny
	kList
	kPromise
	kNodeOrText
	kBytes
)

// typ is a WebIDL type with its Go equivalent.
type typ struct {
	kind     kind
	idl      string // without alias
	goName   string
	nullable bool
	elem     *typ
}

var basic = map[string]typ{
	"undefined": {kind: kVoid, goName: "struct{}"},
	"DOMString": {kind: kString, goName: "string"}, "USVString": {kind: kString, goName: "string"},
	"ByteString": {kind: kString, goName: "string"},
	"boolean":    {kind: kBool, goName: "bool"},
	"byte":       {kind: kInt, goName: "int"}, "octet": {kind: kInt, goName: "int"},
	"short": {kind: kInt, goName: "int"}, "unsigned short": {kind: kInt, goName: "int"},
	"long": {kind: kInt, goName: "int"}, "unsigned long": {kind: kInt, goName: "int"},
	"long long": {kind: kInt64, goName: "int64"}, "unsigned long long": {kind: kInt64, goName: "int64"},
	"float": {kind: kFloat, goName: "float64"}, "unrestricted float": {kind: kFloat, goName: "float64"},
	"double": {kind: kFloat, goName: "float64"}, "unrestricted double": {kind: kFloat, goName: "float64"},
	"DOMHighResTimeStamp": {kind: kFloat, goName: "float64"},
	"ArrayBuffer":         {kind: kBytes, goName: "[]byte"}, "Uint8Array": {kind: kBytes, goName: "[]byte"},
	"any": {kind: kAny}, "object": {kind: kAny},
}

// resolve returns false if the type is not supported.
func (g *generator) resolve(t webidl.Type) (typ, bool) {
	if d, ok := g.typedefs[t.Name]; ok {
		d.Nullable = d.Nullable || t.Nullable
		return g.resolve(d)
	}
	if t.Name == "" {
		return g.union(t)
	}
	if b, ok := basic[t.Name]; ok {
		b.idl, b.nullable = t.Name, t.Nullable
		return b, true
	}
	r := typ{idl: t.Name, goName: t.Name, nullable: t.Nullable}
	switch {
	case t.Name == "sequence" || t.Name == "FrozenArray" || t.Name == "Promise":
		e, ok := g.resolve(t.Args[0])
		if !ok || e.nullable || e.kind == kList || e.kind == kPromise || e.kind == kNodeOrText {
			return r, false
		}
		r.kind, r.elem = kList, &e
		if t.Name == "Promise" {
			r.kind = kPromise
		}
	case g.enums[t.Name] != nil:
		r.kind = kEnum
	case g.dicts[t.Name] != nil:
		r.kind = kDict
	case selected[t.Name]:
		r.kind = kIface
	default:
		return r, false
	}
	return r, true
}

// union picks the most useful member of a union.
func (g *generator) union(t webidl.Type) (typ, bool) {
	var all []webidl.Type
	for _, a := range t.Args {
		if !strings.HasPrefix(a.Name, "Trusted") {
			all = append(all, a)
		}
	}
	has := func(name string) bool {
		return slices.ContainsFunc(all, func(a webidl.Type) bool { return a.Name == name })
	}
	if len(all) == 2 && has("Node") && has("DOMString") {
		return typ{kind: kNodeOrText, goName: "NodeOrText"}, true
	}
	if len(all) == 1 {
		all[0].Nullable = all[0].Nullable || t.Nullable
		return g.resolve(all[0])
	}
	for _, a := range all {
		if g.dicts[a.Name] != nil {
			return g.resolve(a)
		}
	}
	// Several interfaces: the nearest common ancestor.
	if len(all) > 0 {
		for name := all[0].Name; selected[name]; name = g.ifaces[name].parent {
			if !slices.ContainsFunc(all, func(a webidl.Type) bool { return !selected[a.Name] || !g.isA(a.Name, name) }) {
				return typ{kind: kIface, idl: name, goName: name, nullable: t.Nullable}, true
			}
		}
	}
	return typ{}, false
}

func (g *generator) useType(t typ) {
	switch t.kind {
	case kEnum, kDict:
		g.use(t.idl)
	case kList, kPromise:
		g.useType(*t.elem)
	}
}

// paramType returns the Go type of an argument.
func (g *generator) paramType(t typ) string {
	switch t.kind {
	case kIface:
		if g.hasChildren(t.idl) {
			return "Any" + t.idl
		}
	case kAny:
		return "core.Arg"
	case kList:
		return "[]" + g.paramType(*t.elem)
	}
	return t.goName
}

// resultType returns the Go type of a result.
func (g *generator) resultType(t typ) string {
	switch t.kind {
	case kAny:
		return "core.Ref"
	case kList:
		return "[]" + g.resultType(*t.elem)
	case kPromise:
		return "Promise[" + g.resultType(*t.elem) + "]"
	}
	return t.goName
}

// argument converts the Go expression v to a core.Arg.
func (g *generator) argument(t typ, v string) string {
	switch t.kind {
	case kString:
		return "core.String(" + v + ")"
	case kEnum:
		return "enumArg(" + v + ")"
	case kBool:
		return "core.Bool(" + v + ")"
	case kInt:
		return "core.Int(" + v + ")"
	case kInt64:
		return "core.Float(float64(" + v + "))"
	case kFloat:
		return "core.Float(" + v + ")"
	case kIface:
		return "argOf(" + v + ")"
	case kNodeOrText:
		return v + ".nodeOrText()"
	case kDict:
		return v + ".arg()"
	case kList:
		return fmt.Sprintf("listArg(%s, func(v %s) core.Arg { return %s })", v, g.paramType(*t.elem), g.argument(*t.elem, "v"))
	}
	return v
}

// converter returns a function converting a core.Ref.
func (g *generator) converter(t typ) (string, bool) {
	switch t.kind {
	case kVoid:
		return "toVoid", true
	case kString:
		return "toString", true
	case kBool:
		return "toBool", true
	case kBytes:
		return "toBytes", true
	case kAny:
		return "toRef", true
	case kIface:
		return "to[" + t.goName + "]", true
	}
	return "", false
}
