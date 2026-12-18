// Package webidl parses WebIDL, the language in which web specifications
// describe their interfaces. See https://webidl.spec.whatwg.org/.
package webidl

import (
	"fmt"
	"strings"
)

// Type is the type of a value.
type Type struct {
	Name     string // "DOMString", "unsigned long", "sequence"...; empty for a union
	Args     []Type // type arguments, or members of a union
	Nullable bool
}

func (t Type) String() string {
	args := make([]string, len(t.Args))
	for i, a := range t.Args {
		args[i] = a.String()
	}
	s := t.Name
	switch {
	case t.Name == "":
		s = "(" + strings.Join(args, " or ") + ")"
	case len(args) > 0:
		s += "<" + strings.Join(args, ", ") + ">"
	}
	if t.Nullable {
		s += "?"
	}
	return s
}

// Arg is an argument of an operation.
type Arg struct {
	Name     string
	Type     Type
	Optional bool
	Variadic bool
	Default  string // as written, empty if none
}

func (a Arg) String() string {
	s := a.Type.String()
	if a.Variadic {
		s += "..."
	}
	s += " " + a.Name
	if a.Optional {
		s = "optional " + s
	}
	if a.Default != "" {
		s += " = " + a.Default
	}
	return s
}

// Kind is the kind of a Member.
type Kind int

const (
	Attribute Kind = iota
	Operation
	Constructor
	Const
	Field    // of a dictionary
	Iterable // iterable, maplike or setlike; Type.Name says which
)

// Member is a member of an interface or a dictionary.
type Member struct {
	Kind     Kind
	Name     string // may be empty for a special operation
	Type     Type
	Args     []Arg
	Value    string // of a constant, or default value of a field
	ReadOnly bool
	Static   bool
	Required bool
	Special  string // getter, setter, deleter or stringifier
	Comment  string // at the end of the line
}

func (m Member) String() string {
	var s string
	if m.Static {
		s = "static "
	}
	if m.Special != "" {
		s += m.Special + " "
	}
	switch m.Kind {
	case Attribute:
		if m.ReadOnly {
			s += "readonly "
		}
		return s + "attribute " + m.Type.String() + " " + m.Name
	case Const:
		return "const " + m.Type.String() + " " + m.Name + " = " + m.Value
	case Field, Iterable:
		return s + m.Type.String() + " " + m.Name
	}
	args := make([]string, len(m.Args))
	for i, a := range m.Args {
		args[i] = a.String()
	}
	if m.Kind == Constructor {
		s += "constructor"
	} else {
		s += strings.TrimSpace(m.Type.String() + " " + m.Name)
	}
	return s + "(" + strings.Join(args, ", ") + ")"
}

// Def is a definition.
type Def struct {
	Kind     string // interface, mixin, callback interface, callback, dictionary, namespace, enum, typedef or includes
	Name     string
	Partial  bool
	Inherits string   // parent, or mixin included by Name
	Members  []Member // the signature of a callback is its only member
	Values   []string // of an enum
	Type     Type     // of a typedef
}

// Parse parses a WebIDL source.
func Parse(src string) (defs []Def, err error) {
	p := &parser{src: src, line: 1}
	defer func() {
		if r := recover(); r != nil {
			e, ok := r.(syntaxError)
			if !ok {
				panic(r)
			}
			defs, err = nil, fmt.Errorf("line %d: %s", p.line, string(e))
		}
	}()
	p.next()
	for p.tok != "" {
		defs = append(defs, p.definition())
	}
	return defs, nil
}

type syntaxError string

type parser struct {
	src     string
	pos     int
	line    int
	tok     string // current token, empty at the end
	comment string // comment found after tok, on the same line
}

func isIdent(c byte) bool {
	return c == '_' || c == '-' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

func (p *parser) fail(format string, a ...any) { panic(syntaxError(fmt.Sprintf(format, a...))) }

// skip ignores spaces and comments. It returns the first comment if it is on
// the line of the previous token.
func (p *parser) skip() string {
	comment, line := "", p.line
	for p.pos < len(p.src) {
		rest := p.src[p.pos:]
		n := 1
		switch {
		case rest[0] == '\n':
			p.line++
		case rest[0] <= ' ':
		case strings.HasPrefix(rest, "//"), strings.HasPrefix(rest, "/*"):
			end, size := "\n", 0
			if rest[1] == '*' {
				end, size = "*/", 2
			}
			i := strings.Index(rest, end)
			if i < 0 {
				i, size = len(rest), 0
			}
			if p.line == line && comment == "" {
				comment = strings.TrimSpace(rest[2:i])
			}
			p.line += strings.Count(rest[:i], "\n")
			n = i + size
		default:
			return comment
		}
		p.pos += n
	}
	return comment
}

func (p *parser) next() string {
	prev := p.tok
	p.skip()
	if p.pos == len(p.src) {
		p.tok, p.comment = "", ""
		return prev
	}
	rest := p.src[p.pos:]
	n := 1
	switch {
	case rest[0] == '"':
		i := strings.IndexByte(rest[1:], '"')
		if i < 0 {
			p.fail("unterminated string")
		}
		n = i + 2
	case strings.HasPrefix(rest, "..."):
		n = 3
	case isIdent(rest[0]):
		for n < len(rest) && (isIdent(rest[n]) || rest[n] == '.' && rest[0] != '_' && (rest[0] < 'A')) {
			n++
		}
	}
	p.tok = rest[:n]
	p.pos += n
	// Look at the comment without consuming it, for line numbers.
	pos, line := p.pos, p.line
	p.comment = p.skip()
	p.pos, p.line = pos, line
	return prev
}

func (p *parser) accept(tok string) bool {
	if p.tok == tok {
		p.next()
		return true
	}
	return false
}

func (p *parser) expect(tok string) {
	if !p.accept(tok) {
		p.fail("expected %q, found %q", tok, p.tok)
	}
}

func (p *parser) ident() string {
	if p.tok == "" || !isIdent(p.tok[0]) {
		p.fail("expected an identifier, found %q", p.tok)
	}
	return strings.TrimPrefix(p.next(), "_")
}

// extAttrs ignores extended attributes: they matter to browsers, not to callers.
func (p *parser) extAttrs() {
	for p.accept("[") {
		for depth := 1; depth > 0; p.next() {
			switch p.tok {
			case "[":
				depth++
			case "]":
				depth--
			case "":
				p.fail("unterminated extended attributes")
			}
		}
	}
}

func (p *parser) typ() Type {
	p.extAttrs()
	var t Type
	if p.accept("(") {
		for {
			t.Args = append(t.Args, p.typ())
			if !p.accept("or") {
				break
			}
		}
		p.expect(")")
	} else {
		t.Name = p.ident()
		if t.Name == "unrestricted" || t.Name == "unsigned" {
			t.Name += " " + p.ident()
		}
		if strings.HasSuffix(t.Name, "long") && p.accept("long") {
			t.Name += " long"
		}
		if p.accept("<") {
			for {
				t.Args = append(t.Args, p.typ())
				if !p.accept(",") {
					break
				}
			}
			p.expect(">")
		}
	}
	t.Nullable = p.accept("?")
	return t
}

// value returns a constant or a default value, as written.
func (p *parser) value() string {
	v := p.next()
	if v == "[" || v == "{" {
		v += p.next()
	}
	return v
}

func (p *parser) args() []Arg {
	var args []Arg
	p.expect("(")
	for p.tok != ")" {
		p.extAttrs()
		a := Arg{Optional: p.accept("optional")}
		a.Type = p.typ()
		a.Variadic = p.accept("...")
		a.Name = p.ident()
		if p.accept("=") {
			a.Default = p.value()
		}
		args = append(args, a)
		if !p.accept(",") {
			break
		}
	}
	p.expect(")")
	return args
}

func (p *parser) member(dict bool) Member {
	p.extAttrs()
	var m Member
	if dict {
		m.Kind = Field
		m.Required = p.accept("required")
		m.Type = p.typ()
		m.Name = p.ident()
		if p.accept("=") {
			m.Value = p.value()
		}
		return m
	}
	if p.accept("const") {
		m.Kind = Const
		m.Type = p.typ()
		m.Name = p.ident()
		p.expect("=")
		m.Value = p.value()
		return m
	}
	if p.accept("constructor") {
		m.Kind = Constructor
		m.Args = p.args()
		return m
	}
	for {
		switch p.tok {
		case "static":
			m.Static = true
		case "readonly":
			m.ReadOnly = true
		case "inherit", "async":
		case "getter", "setter", "deleter", "stringifier":
			m.Special = p.tok
		case "attribute":
			p.next()
			m.Type = p.typ()
			m.Name = p.ident()
			return m
		case "iterable", "async_iterable", "maplike", "setlike":
			m.Kind = Iterable
			m.Type = p.typ()
			if p.tok == "(" {
				m.Args = p.args()
			}
			return m
		case ";": // "stringifier;"
			m.Kind = Operation
			m.Type.Name = "DOMString"
			return m
		default:
			m.Kind = Operation
			m.Type = p.typ()
			if p.tok != "(" {
				m.Name = p.ident()
			}
			m.Args = p.args()
			return m
		}
		p.next()
	}
}

func (p *parser) definition() Def {
	p.extAttrs()
	d := Def{Partial: p.accept("partial")}
	first := p.ident()
	switch first {
	case "callback":
		if p.accept("interface") {
			d.Kind = "callback interface"
			break
		}
		d.Kind = first
		d.Name = p.ident()
		p.expect("=")
		m := Member{Kind: Operation, Type: p.typ()}
		m.Args = p.args()
		d.Members = []Member{m}
		p.expect(";")
		return d
	case "interface":
		d.Kind = first
		if p.accept("mixin") {
			d.Kind = "mixin"
		}
	case "dictionary", "namespace":
		d.Kind = first
	case "enum":
		d.Kind = first
		d.Name = p.ident()
		p.expect("{")
		for p.tok != "}" {
			d.Values = append(d.Values, strings.Trim(p.next(), `"`))
			if !p.accept(",") {
				break
			}
		}
		p.expect("}")
		p.expect(";")
		return d
	case "typedef":
		d.Kind = first
		d.Type = p.typ()
		d.Name = p.ident()
		p.expect(";")
		return d
	default:
		p.expect("includes")
		d.Kind, d.Name, d.Inherits = "includes", first, p.ident()
		p.expect(";")
		return d
	}
	d.Name = p.ident()
	if p.accept(":") {
		d.Inherits = p.ident()
	}
	p.expect("{")
	for p.tok != "}" {
		m := p.member(d.Kind == "dictionary")
		if p.tok == ";" {
			m.Comment = p.comment
		}
		p.expect(";")
		d.Members = append(d.Members, m)
	}
	p.expect("}")
	p.expect(";")
	return d
}
