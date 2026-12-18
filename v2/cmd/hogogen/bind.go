package main

import (
	"go/ast"
	"maps"
	"slices"
	"strings"

	"github.com/realPy/hogosuru/v2/internal/names"
	"github.com/realPy/hogosuru/v2/internal/webref"
)

var elements = webref.Elements() // tag -> interface

// tagsOf returns the elements of an interface.
func tagsOf(iface string) []string {
	var tags []string
	for _, t := range slices.Sorted(maps.Keys(elements)) {
		if elements[t] == iface {
			tags = append(tags, t)
		}
	}
	return tags
}

func (u *unit) bind(name string, fields []field) {
	u.use("core")
	u.use("dom")
	u.p("// Bind links the fields of v to the elements of root, until s is closed.\nfunc (v *%s) Bind(s *core.Scope, root dom.Parent) (err error) {\n", name)
	for _, f := range fields {
		u.bindField(f)
	}
	u.p("return nil\n}\n\n")
}

const check = "; err != nil {\nreturn err\n}\n"

func (u *unit) bindField(f field) {
	sel := strings.TrimSpace(f.tag.Get("hogosuru"))
	optional := f.tag.Get("optional") == "true"
	typ := f.typ
	list := false
	if a, ok := typ.(*ast.ArrayType); ok && a.Len == nil {
		list, typ = true, a.Elt
	}
	pkg, tname := f.qualified(typ)
	rest, prefixed := strings.CutPrefix(sel, "[]")
	if prefixed != list {
		f.fail("the prefix [] is for slices, and slices need it")
		return
	}
	sel = strings.TrimSpace(rest)

	local := "" // struct having its own tags
	if id, ok := typ.(*ast.Ident); ok && u.hasTags(id.Name) {
		local = id.Name
	}
	var sig *signalField
	if p, ok := typ.(*ast.StarExpr); ok && !list {
		sig = f.signal(p.X)
	}
	switch {
	case pkg == "dom":
		if list && (sel == "" || sel[0] == ':') {
			sel = expand(tname, sel)
		}
		if t := lastTag(sel); t != "" && len(tagsOf(tname)) > 0 && tname != "HTMLElement" && elements[t] != "" && elements[t] != tname {
			f.fail("<%s> is a dom.%s, not a dom.%s", t, elements[t], tname)
			return
		}
	case local != "" || sig != nil:
	default:
		f.fail("must be a type of package dom, a struct with hogosuru tags, a *signal.Signal or a *signal.Memo; or a slice of the first two")
		return
	}
	if sel == "" {
		f.fail("empty selector")
		return
	}
	if !balanced(sel) {
		f.fail("malformed selector %q", sel)
		return
	}

	u.use("bind")
	on := f.tag.Get("on")
	fv := "v." + f.name
	switch {
	case local != "" && list:
		u.p("{\nroots, err := bind.All[dom.Element](s, root, %q, %q)\nif err != nil {\nreturn err\n}\n", f.name, sel)
		u.p("%s = make([]%s, len(roots))\nfor i, e := range roots {\nif err := %s[i].Bind(s, e)%s}\n}\n", fv, local, fv, check)
	case local != "":
		u.p("if e, err := bind.One[dom.Element](s, root, %q, %q, %t)%s else if !e.IsNull() {\nif err := %s.Bind(s, e)%s}\n", f.name, sel, optional, strings.TrimSuffix(check, "\n"), fv, check)
	case sig != nil:
		u.p("if e, err := bind.One[dom.Element](s, root, %q, %q, %t)%s else if !e.IsNull() {\n", f.name, sel, optional, strings.TrimSuffix(check, "\n"))
		u.bindSignal(f, *sig)
		u.p("}\n")
	case list:
		u.p("if %s, err = bind.All[dom.%s](s, root, %q, %q)%s", fv, tname, f.name, sel, check)
		if on != "" {
			u.p("for _, e := range %s {\n", fv)
			u.events(f, "e", on)
			u.p("}\n")
		}
	default:
		u.p("if %s, err = bind.One[dom.%s](s, root, %q, %q, %t)%s", fv, tname, f.name, sel, optional, check)
		if on != "" && optional {
			u.p("if !%s.IsNull() {\n", fv)
		}
		u.events(f, fv, on)
		if on != "" && optional {
			u.p("}\n")
		}
	}
	if on != "" && pkg != "dom" {
		f.fail("the tag on is for elements")
	}
}

func (u *unit) hasTags(name string) bool {
	s, ok := u.types[name].(*ast.StructType)
	return ok && slices.ContainsFunc(s.Fields.List, func(f *ast.Field) bool {
		return f.Tag != nil && strings.Contains(f.Tag.Value, "hogosuru:")
	})
}

func (u *unit) events(f field, e, on string) {
	if on == "" {
		return
	}
	for _, h := range strings.Split(on, ",") {
		ev, method, ok := strings.Cut(strings.TrimSpace(h), ":")
		word, known := names.ExportEvent(ev)
		if !ok || !known || method == "" {
			f.fail("on: expected \"event:Method\", found %q", h)
			return
		}
		u.p("s.Defer(%s.On%s(v.%s).Stop)\n", e, word, method)
	}
}

type signalField struct {
	typ  string // string, bool, int or float64
	memo bool
}

func (f field) signal(t ast.Expr) *signalField {
	x, ok := t.(*ast.IndexExpr)
	if !ok {
		return nil
	}
	pkg, name := f.qualified(x.X)
	id, isIdent := x.Index.(*ast.Ident)
	if pkg != "signal" || name != "Signal" && name != "Memo" || !isIdent {
		return nil
	}
	if !slices.Contains([]string{"string", "bool", "int", "float64"}, id.Name) {
		return nil
	}
	return &signalField{id.Name, name == "Memo"}
}

func (u *unit) bindSignal(f field, sig signalField) {
	v := "v." + f.name
	attr, prop := f.tag.Get("attr"), f.tag.Get("prop")
	if attr != "" && prop != "" {
		f.fail("attr and prop exclude each other")
		return
	}
	if !sig.memo {
		zero := map[string]string{"string": "e.TextContent()", "bool": "false", "int": "0", "float64": "0.0"}[sig.typ]
		if sig.typ == "string" && prop != "" {
			zero = `""`
			if prop == "value" {
				zero = "dom.Wrap[dom.HTMLInputElement](e.Ref).Value()"
			}
		}
		if sig.typ == "string" && attr != "" {
			u.p("if %s == nil {\nvalue, _, _ := e.GetAttribute(%q)\n%s = %s.New(value)\n}\n", v, attr, v, u.use("signal"))
		} else {
			if sig.typ == "bool" && prop == "checked" {
				zero = "dom.Wrap[dom.HTMLInputElement](e.Ref).Checked()"
			}
			u.p("if %s == nil {\n%s = %s.New(%s)\n}\n", v, v, u.use("signal"), zero)
		}
	}
	text := v + ".Get"
	switch sig.typ {
	case "bool":
		text = "func() string { return strconv.FormatBool(" + v + ".Get()) }"
	case "int":
		text = "func() string { return strconv.Itoa(" + v + ".Get()) }"
	case "float64":
		text = "func() string { return strconv.FormatFloat(" + v + ".Get(), 'f', -1, 64) }"
	}
	arg := map[string]string{"string": "String", "bool": "Bool", "int": "Int", "float64": "Float"}[sig.typ]
	switch {
	case attr != "" && sig.typ == "bool":
		u.p("bind.Flag(s, e, %q, %s.Get)\n", attr, v)
		return
	case prop == "value" && sig.typ == "string" && !sig.memo:
		u.p("bind.Value(s, e, %s)\n", v)
		return
	case prop == "checked" && sig.typ == "bool" && !sig.memo:
		u.p("bind.Checked(s, e, %s)\n", v)
		return
	case prop != "":
		u.p("bind.Prop(s, e, %q, func() core.Arg { return core.%s(%s.Get()) })\n", prop, arg, v)
		return
	case attr != "":
		u.p("bind.Attr(s, e, %q, %s)\n", attr, text)
	default:
		u.p("bind.Text(s, e, %s)\n", text)
	}
	if sig.typ != "string" {
		u.use("strconv")
	}
}

// expand returns the selector of the elements of a type. suffix may complete
// the name of an element (:1 for h1, :body for tbody), or be a pseudo-class.
func expand(iface, suffix string) string {
	tags := tagsOf(iface)
	if len(tags) == 0 {
		return ""
	}
	if suffix == "" {
		return strings.Join(tags, ",")
	}
	for _, prefix := range []string{"h", "t"} {
		if t := prefix + suffix[1:]; slices.Contains(tags, t) {
			return t
		}
	}
	if len(tags) == 1 {
		return tags[0] + suffix
	}
	return ":is(" + strings.Join(tags, ",") + ")" + suffix
}

// scan calls f for the characters of a selector outside of brackets and quotes.
// It reports whether these are balanced.
func scan(sel string, f func(i int, c byte)) bool {
	var stack []byte
	for i := 0; i < len(sel); i++ {
		c := sel[i]
		top := byte(0)
		if len(stack) > 0 {
			top = stack[len(stack)-1]
		}
		switch {
		case c == '\\':
			i++
		case top == '"' || top == '\'':
			if c == top {
				stack = stack[:len(stack)-1]
			}
		case c == '"' || c == '\'' || c == '(' || c == '[':
			stack = append(stack, c)
		case c == ')' || c == ']':
			if c == ')' && top != '(' || c == ']' && top != '[' {
				return false
			}
			stack = stack[:len(stack)-1]
		case len(stack) == 0:
			f(i, c)
		}
	}
	return len(stack) == 0
}

func balanced(sel string) bool { return scan(sel, func(int, byte) {}) }

// lastTag returns the tag that a selector designates, empty if it is unknown.
func lastTag(sel string) string {
	start, list := 0, false
	scan(sel, func(i int, c byte) {
		switch c {
		case ' ', '>', '+', '~':
			start = i + 1
		case ',':
			list = true
		}
	})
	if list {
		return ""
	}
	last := sel[start:]
	end := strings.IndexFunc(last, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-')
	})
	if end >= 0 {
		last = last[:end]
	}
	return strings.ToLower(last)
}
