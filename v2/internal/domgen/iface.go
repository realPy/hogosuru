package main

import (
	"fmt"
	"slices"
	"strings"

	"github.com/realPy/hogosuru/v2/internal/names"
	"github.com/realPy/hogosuru/v2/internal/webidl"
)

func (g *generator) iface(i *iface) {
	g.methods = map[string]bool{}
	if i.namespace {
		g.namespace(i)
		return
	}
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
		case legacy(m) && !notLegacy[full]:
		case m.Static && m.Kind == webidl.Attribute:
			g.staticAttribute(i.name, m)
		case m.Kind == webidl.Attribute:
			g.attribute(i.name, m)
		case m.Kind == webidl.Iterable: // below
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
	for _, m := range i.members {
		if m.Kind == webidl.Iterable {
			g.iterable(i.name, m)
		}
	}
	for _, e := range extraEvents[i.name] {
		typ, ev, _ := strings.Cut(e, ":")
		g.event(i.name, typ, ev)
	}
	g.constants(i.name, consts)
}

func (g *generator) constants(owner string, consts []webidl.Member) {
	if len(consts) == 0 {
		return
	}
	g.p("const (\n")
	for _, c := range consts {
		g.p("%s%s = %s\n", owner, names.Export(c.Name), c.Value)
	}
	g.p(")\n\n")
}

// namespace generates functions, such as CSSEscape for CSS.escape.
func (g *generator) namespace(i *iface) {
	var consts []webidl.Member
	done := map[string]bool{}
	for _, m := range i.members {
		switch {
		case m.Kind == webidl.Const:
			consts = append(consts, m)
		case m.Kind == webidl.Attribute:
			g.staticAttribute(i.name, m)
		case m.Kind == webidl.Operation && !done[m.Name]:
			done[m.Name] = true
			g.operation(i.name, names.Export(m.Name), m)
		}
	}
	g.constants(i.name, consts)
}

// topLevel returns a name for a function that is not a method.
func (g *generator) topLevel(name string) string {
	if g.ifaces[name] != nil || g.dicts[name] != nil || g.enums[name] != nil || g.functions[name] {
		name = "Get" + name
	}
	g.functions[name] = true
	return name
}

func (g *generator) staticAttribute(owner string, m webidl.Member) {
	t, ok := g.resolve(m.Type)
	c, ok2 := g.converter(t)
	if !ok || !ok2 {
		g.skip(owner, m, "type")
		return
	}
	g.useType(t)
	name := g.topLevel(owner + names.Export(m.Name))
	g.p("// %s: %s\nfunc %s() (%s, error) { return read(static(%s), %s, %s) }\n\n", name, m, name, g.resultType(t), g.name(owner), g.name(m.Name), c)
}

// iterable generates the methods of iterable<>, maplike<> and setlike<>.
func (g *generator) iterable(owner string, m webidl.Member) {
	if strings.HasPrefix(m.Type.Name, "async") {
		g.skip(owner, m, "asynchronous iteration")
		return
	}
	var types []typ
	var convs []string
	for _, a := range m.Type.Args {
		t, ok := g.resolve(a)
		c, ok2 := g.converter(t)
		if !ok || !ok2 {
			g.skip(owner, m, "type")
			return
		}
		g.useType(t)
		types, convs = append(types, t), append(convs, c)
	}
	last := types[len(types)-1]
	value := g.resultType(last)
	if !g.methods["All"] {
		g.methods["All"] = true
		if len(types) == 2 {
			g.p("// All iterates over a copy of the keys and the values.\nfunc (o %s) All() iter.Seq2[%s, %s] { return pairs(o.Ref, %s, %s) }\n\n", owner, g.resultType(types[0]), value, convs[0], convs[1])
		} else {
			g.p("// All iterates over a copy of the values.\nfunc (o %s) All() iter.Seq2[int, %s] { return values(o.Ref, %s) }\n\n", owner, value, convs[0])
		}
	}
	if m.Type.Name == "iterable" {
		return
	}
	method := func(name, decl, body string) {
		if !g.methods[name] {
			g.methods[name] = true
			g.p("// %s is the method %s of a JavaScript %s.\nfunc (o %s) %s%s { %s }\n\n", name, strings.ToLower(name[:1])+name[1:], map[string]string{"maplike": "Map", "setlike": "Set"}[m.Type.Name], owner, name, decl, body)
		}
	}
	key := g.paramType(types[0])
	method("Size", "() int", "return int(getFloat(o.Ref, n_size))")
	method("Has", "(key "+key+") (bool, error)", "return o.Ref.CallBool(n_has, "+g.argument(types[0], "key")+")")
	if len(types) == 2 {
		method("Get", "(key "+key+") ("+value+", error)", "\nr, err := o.Ref.CallRef(n_get, "+g.argument(types[0], "key")+")\nreturn convert(r, err, "+convs[1]+")\n")
	}
	if m.ReadOnly {
		return
	}
	if len(types) == 2 {
		method("Set", "(key "+key+", v "+g.paramType(last)+") error", "return o.Ref.Call(n_set, "+g.argument(types[0], "key")+", "+g.argument(last, "v")+")")
	} else {
		method("Add", "(key "+key+") error", "return o.Ref.Call(n_add, "+g.argument(types[0], "key")+")")
	}
	method("Delete", "(key "+key+") (bool, error)", "return o.Ref.CallBool(n_delete, "+g.argument(types[0], "key")+")")
	method("Clear", "() error", "return o.Ref.Call(n_clear)")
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
	if !ok || t.kind == kNodeOrText || t.kind == kCallback || t.kind == kFloats {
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
			kFloat: "getFloat", kIface: "getOwned", kAny: "getOwned", kRecord: "getOwned",
		}[t.kind]
		// An object has its own null.
		ok := t.nullable && (t.kind == kString || t.kind == kEnum || t.kind == kBool || t.kind == kInt || t.kind == kInt64 || t.kind == kFloat)
		if ok {
			get += "OK"
		}
		call := fmt.Sprintf("%s(o.Ref, %s)", get, n)
		convert := t.kind == kEnum || t.kind == kInt || t.kind == kInt64
		conv := ""
		if t.kind == kDict || t.kind == kBytes {
			conv, _ = g.converter(t)
		} else if t.elem != nil {
			conv, _ = g.converter(*t.elem)
		}
		switch {
		case t.kind == kList:
			g.p("%s%s() %s { return getList(o.Ref, %s, %s) }\n\n", recv, name, result, n, conv)
		case t.kind == kPromise:
			g.p("%s%s() %s { return %s{getOwned(o.Ref, %s), %s} }\n\n", recv, name, result, result, n, conv)
		case t.kind == kDict || t.kind == kBytes:
			g.p("%s%s() %s { return getWith(o.Ref, %s, %s) }\n\n", recv, name, result, n, conv)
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
	if m.ReadOnly || t.kind == kPromise || g.hasCallback(t) || !g.declare(owner, "Set"+name, m) {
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
		// From before the promises.
		if first.Type.Name == "Promise" && slices.ContainsFunc(m.Args, func(a webidl.Arg) bool { return a.Name == "successCallback" }) {
			g.skip(owner, m, "replaced by a promise")
			continue
		}
		// f(a) and f(a, b) are f(a, optional b).
		if n := len(first.Args); len(m.Args) > n && sameArgs(first.Args, m.Args[:n]) {
			args := append(slices.Clone(first.Args), m.Args[n:]...)
			for i := n; i < len(args); i++ {
				args[i].Optional = true
			}
			first.Args = args
			continue
		}
		// send(data) with several types of data is a single method.
		if sameNames(first.Args, m.Args) {
			first.Args = merge(first.Args, m.Args)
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
		if suffix == "" {
			for _, a := range m.Args {
				suffix += names.Export(a.Name)
			}
		}
		long := name + suffix
		if short := renames[owner+"."+long]; short != "" {
			long = short
		}
		g.operation(owner, long, m)
	}
}

func sameNames(a, b []webidl.Arg) bool {
	return slices.EqualFunc(a, b, func(a, b webidl.Arg) bool {
		return a.Name == b.Name && a.Optional == b.Optional && a.Variadic == b.Variadic
	})
}

// merge accepts the types of both lists.
func merge(a, b []webidl.Arg) []webidl.Arg {
	out := slices.Clone(a)
	for i := range out {
		if x, y := out[i].Type, b[i].Type; x.String() != y.String() {
			u := webidl.Type{Args: []webidl.Type{x, y}}
			if x.Name == "" {
				u.Args = append(slices.Clone(x.Args), y)
			}
			out[i].Type = u
		}
	}
	return out
}

func sameArgs(a, b []webidl.Arg) bool {
	for i := range a {
		if a[i].Type.String() != b[i].Type.String() || a[i].Name != b[i].Name {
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
	if !ok || ret.kind == kNodeOrText {
		g.skip(owner, m, "result")
		return
	}
	var conv string
	switch ret.kind {
	case kList, kPromise:
		if conv, ok = g.converter(*ret.elem); !ok {
			g.skip(owner, m, "result")
			return
		}
	case kDict, kBytes:
		conv, _ = g.converter(ret)
	}
	var required, optional []string // parameters
	var values, extra []string      // the same as core.Arg
	variadic, callbacks := "", false
	for _, a := range m.Args {
		if t := types[owner+"."+m.Name+"("+a.Name+")"]; t != "" {
			a.Type = webidl.Type{Name: t}
		}
		t, ok := g.resolve(a.Type)
		if ok && t.kind == kBytes && outputs[a.Name] {
			t = typ{kind: kAny}
		}
		if g.hasCallback(t) {
			callbacks = true
		}
		if !ok {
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
	if m.Static {
		name = g.topLevel(owner + name)
	} else if !ctor && !g.declare(owner, name, m) {
		return
	} else if ctor {
		if g.functions[name] {
			g.skip(owner, m, "duplicate")
			return
		}
		g.functions[name] = true
	}
	g.useType(ret)

	decl := func(name string, params []string, pre, args string) {
		// The functions given live as long as the object using them, unless they
		// are called once.
		after := ""
		if callbacks && strings.Contains(pre+args, "fn") {
			switch {
			case once[owner+"."+m.Name]:
				pre = "fn := &funcs{once: true}\n" + pre
			case ctor:
				pre = "fn := &funcs{}\n" + pre
				after = "fn.keep(v.Ref, err)\n"
			case m.Static:
				pre = "fn := &funcs{}\n" + pre
			default:
				pre = "fn := &funcs{owner: o.Ref}\n" + pre
			}
		}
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
		if m.Static {
			recv = "func " + name
			call = func(suffix string) string {
				return fmt.Sprintf("static(%s).Call%s(%s)", g.name(owner), suffix, strings.TrimSuffix(g.name(m.Name)+", "+args, ", "))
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
			g.p("%s (v %s, err error) {\n%sv.Ref, err = %s\n%sreturn\n}\n\n", recv, result, pre, call("Ref"), after)
		case ret.kind == kDict || ret.kind == kBytes:
			g.p("%s (%s, error) {\n%sr, err := %s\nreturn convert(r, err, %s)\n}\n\n", recv, result, pre, call("Ref"), conv)
		case ret.kind == kAny || ret.kind == kRecord || ret.kind == kCallback:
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
		if len(optional) > 1 && (m.Static || ctor || g.declare(owner, name+"With", m)) {
			decl(name+"With", append(required, optional...), "", strings.Join(append(values, extra...), ", "))
		}
	}
}
