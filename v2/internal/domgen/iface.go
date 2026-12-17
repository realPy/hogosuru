package main

import (
	"fmt"
	"strings"

	"github.com/realPy/hogosuru/v2/internal/names"
	"github.com/realPy/hogosuru/v2/internal/webidl"
)

func (g *generator) iface(i *iface) {
	g.methods = map[string]bool{}
	parent := i.parent
	if parent == "" {
		parent = "object"
	}
	g.p("// %s is documented at https://developer.mozilla.org/docs/Web/API/%s.\ntype %s struct{ %s }\n\n", i.name, i.name, i.name, parent)
	g.p("func (*%s) ctor() *core.Name { return %s }\n\n", i.name, g.name(i.name))
	if g.hasChildren(i.name) {
		g.p("// Any%s is a %s, or a type derived from it.\ntype Any%s interface {\nObject\nis%s()\n}\n\nfunc (%s) is%s() {}\n\n",
			i.name, i.name, i.name, i.name, i.name, i.name)
	}

	var consts []webidl.Member
	ops := map[string][]webidl.Member{}
	var order []string
	for _, m := range i.members {
		full := i.name + "." + m.Name
		switch {
		case skipped[full]:
		case m.Kind == webidl.Const:
			consts = append(consts, m)
		case legacy(m):
		case m.Static:
			g.skip(i.name, m, "static")
		case m.Kind == webidl.Attribute:
			g.attribute(i.name, m)
		case m.Kind == webidl.Iterable:
			g.skip(i.name, m, "iterable")
		case m.Kind == webidl.Constructor && strings.HasPrefix(i.name, "HTML"):
			// For custom elements only.
		case m.Kind == webidl.Operation && m.Name == "":
			if m.Special != "stringifier" && !indexed(m) {
				g.skip(i.name, m, "unnamed")
			}
		default:
			if m.Kind == webidl.Constructor {
				m.Name = "constructor"
			}
			if ops[m.Name] == nil {
				order = append(order, m.Name)
			}
			ops[m.Name] = append(ops[m.Name], m)
		}
	}
	for _, name := range order {
		g.operations(i.name, ops[name])
	}
	for _, m := range i.members {
		if indexed(m) {
			g.iterator(i.name, m)
		}
	}
	for _, e := range extraEvents[i.name] {
		typ, ev, _ := strings.Cut(e, ":")
		g.event(i.name, typ, ev)
	}
	if len(consts) > 0 {
		g.p("const (\n")
		for _, c := range consts {
			g.p("%s%s = %s\n", i.name, names.Export(c.Name), c.Value)
		}
		g.p(")\n\n")
	}
}

func legacy(m webidl.Member) bool {
	return strings.Contains(m.Comment, "legacy") || strings.Contains(m.Comment, "historical") ||
		strings.HasPrefix(m.Name, "init") && strings.HasSuffix(m.Name, "Event")
}

func indexed(m webidl.Member) bool {
	return m.Kind == webidl.Operation && m.Special == "getter" && len(m.Args) == 1 && m.Args[0].Type.Name == "unsigned long"
}

// declare reports whether the method is new, and remembers it.
func (g *generator) declare(owner, method string, m webidl.Member) bool {
	if g.methods[method] {
		g.skip(owner, m, "duplicate")
		return false
	}
	g.methods[method] = true
	return true
}

func (g *generator) attribute(owner string, m webidl.Member) {
	if t := types[owner+"."+m.Name]; t != "" {
		m.Type = webidl.Type{Name: t}
	}
	if strings.HasSuffix(m.Type.Name, "EventHandler") {
		if typ := m.Name[2:]; !strings.HasPrefix(typ, "webkit") {
			g.event(owner, typ, g.eventType(owner, typ))
		}
		return
	}
	t, ok := g.resolve(m.Type)
	if !ok || t.kind == kNodeOrText || t.kind == kDict || t.kind == kPromise || t.kind == kBytes ||
		t.kind == kList && t.elem.kind != kString {
		g.skip(owner, m, "type")
		return
	}
	name := names.Export(m.Name)
	if !g.declare(owner, name, m) {
		return
	}
	g.useType(t)
	n := g.name(m.Name)
	result := g.resultType(t)
	g.p("// %s: %s\n", name, m)
	recv := fmt.Sprintf("func (o %s) ", owner)
	if throws[owner+"."+m.Name] {
		if t.kind == kIface {
			g.p("%s%s() (v %s, err error) {\nv.Ref, err = o.Ref.GetOwned(%s)\nreturn\n}\n\n", recv, name, result, n)
		} else {
			g.p("%s%s() (%s, error) { return o.Ref.GetInt(%s) }\n\n", recv, name, result, n)
		}
	} else {
		get := map[kind]string{
			kString: "getString", kEnum: "getString", kBool: "getBool", kInt: "getFloat", kInt64: "getFloat",
			kFloat: "getFloat", kIface: "getOwned", kAny: "getOwned", kList: "getStrings",
		}[t.kind]
		// An object has its own null.
		ok := t.nullable && t.kind != kIface && t.kind != kAny && t.kind != kList
		if ok {
			get += "OK"
		}
		call := fmt.Sprintf("%s(o.Ref, %s)", get, n)
		convert := t.kind == kEnum || t.kind == kInt || t.kind == kInt64
		switch {
		case t.kind == kIface:
			g.p("%s%s() (v %s) {\nv.Ref = %s\nreturn\n}\n\n", recv, name, result, call)
		case ok && convert:
			g.p("%s%s() (%s, bool) {\nv, ok := %s\nreturn %s(v), ok\n}\n\n", recv, name, result, call, result)
		case ok:
			g.p("%s%s() (%s, bool) { return %s }\n\n", recv, name, result, call)
		case convert:
			g.p("%s%s() %s { return %s(%s) }\n\n", recv, name, result, result, call)
		default:
			g.p("%s%s() %s { return %s }\n\n", recv, name, result, call)
		}
	}
	if m.ReadOnly || !g.declare(owner, "Set"+name, m) {
		return
	}
	body := fmt.Sprintf("o.Ref.Set(%s, %s)", n, g.argument(t, "v"))
	if t.kind == kString {
		body = fmt.Sprintf("o.Ref.SetString(%s, v)", n)
	}
	g.p("// Set%s sets %s.\n%sSet%s(v %s) error { return %s }\n\n", name, m.Name, recv, name, g.paramType(t), body)
}

func (g *generator) event(owner, typ, ev string) {
	m := webidl.Member{Name: "on" + typ, Type: webidl.Type{Name: ev}}
	if !selected[ev] {
		g.skip(owner, m, "event")
		return
	}
	word, ok := names.ExportEvent(typ)
	if !ok {
		g.skip(owner, m, "unknown words")
		return
	}
	name := "On" + word
	if !g.declare(owner, name, m) {
		return
	}
	g.p("// %s listens to %q. The event is only valid during the call.\nfunc (o %s) %s(f func(%s), opts ...core.ListenOption) core.Listener {\n", name, typ, owner, name, ev)
	g.p("return listen(o.Ref, %s, opts, func(r core.Ref) {\nvar e %s\ne.Ref = r\nf(e)\n})\n}\n\n", g.name(typ), ev)
}

func (g *generator) iterator(owner string, m webidl.Member) {
	t, ok := g.resolve(m.Type)
	if !ok || t.kind != kIface && t.kind != kString || !g.declare(owner, "All", m) {
		g.skip(owner, m, "iterator")
		return
	}
	conv, _ := g.converter(t)
	note := "The items belong to it,\n// and are released with it."
	if t.kind == kString {
		conv, note = "takeString", "It can change during the loop."
	}
	g.p("// All iterates over the items. %s\nfunc (o %s) All() iter.Seq2[int, %s] { return all(o.Ref, %s) }\n\n", note, owner, g.resultType(t), conv)
}

// operations generates the methods of an overloaded operation.
func (g *generator) operations(owner string, list []webidl.Member) {
	first := list[0]
	var rest []webidl.Member
	for _, m := range list[1:] {
		// f(a) and f(a, b) are f(a, optional b).
		if n := len(first.Args); len(m.Args) > n && sameArgs(first.Args, m.Args[:n]) {
			args := append([]webidl.Arg{}, m.Args...)
			for i := n; i < len(args); i++ {
				args[i].Optional = true
			}
			first.Args = args
			continue
		}
		rest = append(rest, m)
	}
	name := names.Export(first.Name)
	if first.Kind == webidl.Constructor {
		name = "New" + owner
	}
	g.operation(owner, name, first)
	for _, m := range rest {
		suffix := ""
		for _, a := range m.Args {
			if !a.Optional {
				suffix += names.Export(a.Name)
			}
		}
		g.operation(owner, name+suffix, m)
	}
}

func sameArgs(a, b []webidl.Arg) bool {
	for i := range a {
		if a[i].Type.String() != b[i].Type.String() {
			return false
		}
	}
	return true
}

func (g *generator) operation(owner, name string, m webidl.Member) {
	if t := types[owner+"."+m.Name+"()"]; t != "" {
		m.Type = webidl.Type{Name: t}
	}
	ctor := m.Kind == webidl.Constructor
	if ctor {
		m.Type = webidl.Type{Name: owner}
	}
	ret, ok := g.resolve(m.Type)
	if !ok || ret.kind == kDict || ret.kind == kNodeOrText || ret.kind == kBytes {
		g.skip(owner, m, "result")
		return
	}
	var conv string
	if ret.kind == kList || ret.kind == kPromise {
		if conv, ok = g.converter(*ret.elem); !ok {
			g.skip(owner, m, "result")
			return
		}
	}
	var required, optional []string // parameters
	var values, extra []string      // the same as core.Arg
	variadic := ""
	for _, a := range m.Args {
		if t := types[owner+"."+m.Name+"("+a.Name+")"]; t != "" {
			a.Type = webidl.Type{Name: t}
		}
		t, ok := g.resolve(a.Type)
		if !ok || t.kind == kPromise || t.kind == kBytes {
			// Ignoring an optional argument would make it a breaking change to
			// support it later.
			g.skip(owner, m, "argument")
			return
		}
		g.useType(t)
		v := names.Param(a.Name)
		switch {
		case a.Variadic:
			variadic = v
			required = append(required, v+" ..."+g.paramType(t))
			extra = []string{g.argument(t, "v")}
		case a.Optional:
			optional = append(optional, v+" "+g.paramType(t))
			extra = append(extra, g.argument(t, v))
		default:
			required = append(required, v+" "+g.paramType(t))
			values = append(values, g.argument(t, v))
		}
	}
	if !g.declare(owner, name, m) {
		return
	}
	g.useType(ret)

	decl := func(name string, params []string, pre, args string) {
		g.p("// %s: %s\n", name, m)
		recv := fmt.Sprintf("func (o %s) %s", owner, name)
		call := func(suffix string) string {
			return fmt.Sprintf("o.Ref.Call%s(%s)", suffix, strings.TrimSuffix(g.name(m.Name)+", "+args, ", "))
		}
		if ctor {
			recv = "func " + name
			call = func(string) string {
				return fmt.Sprintf("construct(%s)", strings.TrimSuffix(g.name(owner)+", "+args, ", "))
			}
		}
		recv += "(" + strings.Join(params, ", ") + ")"
		result := g.resultType(ret)
		number := map[kind]string{kString: "String", kEnum: "String", kBool: "Bool", kInt: "Float", kInt64: "Float", kFloat: "Float"}[ret.kind]
		convert := ret.kind == kEnum || ret.kind == kInt || ret.kind == kInt64
		switch {
		case ret.kind == kVoid:
			g.p("%s error {\n%sreturn %s\n}\n\n", recv, pre, call(""))
		case ret.kind == kIface:
			g.p("%s (v %s, err error) {\n%sv.Ref, err = %s\nreturn\n}\n\n", recv, result, pre, call("Ref"))
		case ret.kind == kAny:
			g.p("%s (core.Ref, error) {\n%sreturn %s\n}\n\n", recv, pre, call("Ref"))
		case ret.kind == kList:
			g.p("%s (%s, error) {\n%sr, err := %s\nreturn list(r, err, %s)\n}\n\n", recv, result, pre, call("Ref"), conv)
		case ret.kind == kPromise:
			g.p("%s (%s, error) {\n%sr, err := %s\nreturn %s{r, %s}, err\n}\n\n", recv, result, pre, call("Ref"), result, conv)
		case ret.nullable && convert:
			g.p("%s (%s, bool, error) {\n%sv, ok, err := orNull(%s)\nreturn %s(v), ok, err\n}\n\n", recv, result, pre, call(number), result)
		case ret.nullable:
			g.p("%s (%s, bool, error) {\n%sreturn orNull(%s)\n}\n\n", recv, result, pre, call(number))
		case convert:
			g.p("%s (%s, error) {\n%sv, err := %s\nreturn %s(v), err\n}\n\n", recv, result, pre, call(number), result)
		default:
			g.p("%s (%s, error) {\n%sreturn %s\n}\n\n", recv, result, pre, call(number))
		}
	}
	start := "args := []core.Arg{" + strings.Join(values, ", ") + "}\n"
	switch {
	case variadic != "":
		decl(name, required, fmt.Sprintf("%sfor _, v := range %s {\nargs = append(args, %s)\n}\n", start, variadic, extra[0]), "args...")
	case len(optional) == 1:
		v, typ, _ := strings.Cut(optional[0], " ")
		pre := fmt.Sprintf("%sfor _, %s := range %s[:min(1, len(%s))] {\nargs = append(args, %s)\n}\n", start, v, v, v, extra[0])
		decl(name, append(required, v+" ..."+typ), pre, "args...")
	default:
		decl(name, required, "", strings.Join(values, ", "))
		if len(optional) > 1 && g.declare(owner, name+"With", m) {
			decl(name+"With", append(required, optional...), "", strings.Join(append(values, extra...), ", "))
		}
	}
}
