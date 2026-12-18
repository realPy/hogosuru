package main

import (
	"fmt"
	"slices"
	"strings"

	"github.com/realPy/hogosuru/v2/internal/names"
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
	kFloats   // []float32
	kCallback // only as an argument
	kRecord   // map[string]T, only as an argument
)

// typ is a WebIDL type with its Go equivalent.
type typ struct {
	kind     kind
	idl      string // without alias
	goName   string
	nullable bool
	elem     *typ
	fn       *webidl.Member // signature of a callback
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
	"any": {kind: kAny}, "object": {kind: kAny}, "bigint": {kind: kAny},
	"ArrayBufferView": {kind: kAny}, "SharedArrayBuffer": {kind: kAny}, "DataView": {kind: kAny},
	"Int8Array": {kind: kAny}, "Int16Array": {kind: kAny}, "Int32Array": {kind: kAny}, "Float32Array": {kind: kAny},
	"Uint16Array": {kind: kAny}, "Uint32Array": {kind: kAny}, "Float64Array": {kind: kAny}, "Uint8ClampedArray": {kind: kAny},
}

// resolve returns false if the type is not supported.
func (g *generator) resolve(t webidl.Type) (typ, bool) {
	switch t.Name {
	case "BufferSource", "AllowSharedBufferSource":
		return typ{kind: kBytes, goName: "[]byte", nullable: t.Nullable}, true
	case "Float32List":
		return typ{kind: kFloats, goName: "[]float32", nullable: t.Nullable}, true
	}
	if b, ok := basic[t.Name]; ok {
		b.idl, b.nullable = t.Name, t.Nullable
		return b, true
	}
	if f, ok := g.callbacks[t.Name]; ok {
		return typ{kind: kCallback, fn: &f, nullable: t.Nullable}, true
	}
	if d, ok := g.typedefs[t.Name]; ok {
		d.Nullable = d.Nullable || t.Nullable
		return g.resolve(d)
	}
	if t.Name == "" {
		return g.union(t)
	}
	r := typ{idl: t.Name, goName: t.Name, nullable: t.Nullable}
	switch {
	case t.Name == "sequence" || t.Name == "FrozenArray" || t.Name == "ObservableArray" || t.Name == "Promise":
		e, ok := g.resolve(t.Args[0])
		if !ok || e.kind == kPromise || e.kind == kNodeOrText || e.kind == kCallback {
			return r, false
		}
		r.kind, r.elem = kList, &e
		if t.Name == "Promise" {
			r.kind = kPromise
		}
	case t.Name == "record":
		e, ok := g.resolve(t.Args[1])
		if !ok {
			return r, false
		}
		r.kind, r.elem = kRecord, &e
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
		if a.Name == "undefined" {
			t.Nullable = true
		} else if !strings.HasPrefix(a.Name, "Trusted") {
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
			a.Nullable = a.Nullable || t.Nullable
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
	// Anything else is left to the caller, if it knows at least one of the types.
	for _, a := range all {
		if _, ok := g.resolve(a); ok {
			return typ{kind: kAny, nullable: t.Nullable}, true
		}
	}
	return typ{}, false
}

func (g *generator) useType(t typ) {
	switch t.kind {
	case kEnum, kDict:
		g.use(t.idl)
	case kList, kPromise, kRecord:
		g.useType(*t.elem)
	case kCallback:
		for _, a := range t.fn.Args {
			if r, ok := g.resolve(a.Type); ok {
				g.converter(r) // marks the dictionaries to decode
				g.useType(r)
			}
		}
		if r, ok := g.resolve(t.fn.Type); ok {
			g.useType(r)
		}
	}
}

// paramType returns the Go type of an argument.
func (g *generator) paramType(t typ) string {
	switch t.kind {
	case kIface:
		if g.hasChildren(t.idl) {
			return "Any" + t.idl
		}
	case kAny, kPromise:
		return "core.Arg"
	case kList:
		return "[]" + g.paramType(*t.elem)
	case kRecord:
		return "map[string]" + g.paramType(*t.elem)
	case kCallback:
		var args []string
		for _, a := range t.fn.Args {
			r, ok := g.resolve(a.Type)
			if !ok {
				break // the following ones cannot be given either
			}
			v := ""
			if a.Variadic {
				v = "..."
			}
			args = append(args, names.Param(a.Name)+" "+v+g.resultType(r))
		}
		s := "func(" + strings.Join(args, ", ") + ")"
		if r, ok := g.resolve(t.fn.Type); ok && returns(r) {
			s += " " + g.paramType(r)
		}
		return s
	}
	return t.goName
}

// returns reports whether a callback must give a result.
func returns(t typ) bool { return t.kind != kVoid && t.kind != kAny }

// resultType returns the Go type of a result.
func (g *generator) resultType(t typ) string {
	switch t.kind {
	case kAny, kCallback:
		return "core.Ref"
	case kList:
		return "[]" + g.resultType(*t.elem)
	case kPromise:
		return "Promise[" + g.resultType(*t.elem) + "]"
	case kRecord:
		return "core.Ref"
	}
	return t.goName
}

// hasCallback reports whether converting a t needs the variable fn.
func (g *generator) hasCallback(t typ) bool {
	switch t.kind {
	case kCallback:
		return true
	case kList, kRecord:
		return g.hasCallback(*t.elem)
	case kDict:
		has, known := g.callbackDicts[t.idl]
		if !known {
			g.callbackDicts[t.idl] = false // for the recursive ones
			for _, f := range g.fields(t.idl) {
				if r, ok := g.resolve(f.Type); ok && g.hasCallback(r) {
					has = true
				}
			}
			g.callbackDicts[t.idl] = has
		}
		return has
	}
	return false
}

// argument converts the Go expression v to a core.Arg. A callback uses the
// variable fn, see operation.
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
	case kBytes:
		return "core.Bytes(" + v + ")"
	case kFloats:
		return "core.Float32s(" + v + ")"
	case kIface:
		return "argOf(" + v + ")"
	case kNodeOrText:
		return v + ".nodeOrText()"
	case kDict:
		if g.hasCallback(t) {
			return v + ".arg(fn)"
		}
		return v + ".arg()"
	case kList:
		return fmt.Sprintf("listArg(%s, func(v %s) core.Arg { return %s })", v, g.paramType(*t.elem), g.argument(*t.elem, "v"))
	case kRecord:
		return fmt.Sprintf("recordArg(%s, func(v %s) core.Arg { return %s })", v, g.paramType(*t.elem), g.argument(*t.elem, "v"))
	case kCallback:
		var args []string
		for i, a := range t.fn.Args {
			r, ok := g.resolve(a.Type)
			if !ok {
				break
			}
			c, _ := g.converter(r)
			if r.kind == kList {
				item, _ := g.converter(*r.elem)
				c = fmt.Sprintf("itemsOf(%s)", item)
			}
			if a.Variadic {
				args = append(args, fmt.Sprintf("restOf(a, %d, %s)...", i, c))
				break
			}
			args = append(args, fmt.Sprintf("argAt(a, %d, %s)", i, c))
		}
		call := v + "(" + strings.Join(args, ", ") + ")"
		if r, ok := g.resolve(t.fn.Type); ok && returns(r) {
			call = "return " + g.argument(r, call)
		} else {
			call += "\nreturn core.Arg{}"
		}
		return fmt.Sprintf("fn.arg(%s == nil, func(a []core.Ref) core.Arg {\n%s\n})", v, call)
	}
	return v
}

// converter returns a function converting a core.Ref, of which it takes the
// ownership.
func (g *generator) converter(t typ) (string, bool) {
	switch t.kind {
	case kVoid:
		return "toVoid", true
	case kString:
		return "toString", true
	case kEnum:
		return "toEnum[" + t.goName + "]", true
	case kBool:
		return "toBool", true
	case kInt, kInt64, kFloat:
		return "toNumber[" + t.goName + "]", true
	case kBytes:
		return "toBytes", true
	case kAny, kCallback, kRecord:
		return "toRef", true
	case kIface:
		return "to[" + t.goName + "]", true
	case kDict:
		if !g.decoded[t.idl] {
			g.decoded[t.idl] = true
			for _, f := range g.fields(t.idl) { // also to decode
				if r, ok := g.resolve(f.Type); ok {
					g.converter(r)
				}
			}
		}
		return "toDict[" + t.goName + "]", true
	case kList:
		if c, ok := g.converter(*t.elem); ok {
			return fmt.Sprintf("func(r core.Ref) (%s, error) { return list(r, nil, %s) }", g.resultType(t), c), true
		}
	}
	return "", false
}
