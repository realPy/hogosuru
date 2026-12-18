package main

import (
	"go/ast"
	"strings"
)

// kinds gives, for the basic types, the conversion to a core.Arg and the
// function of package storage reading it.
var kinds = map[string][2]string{
	"string": {"core.String(string(%))", "String"},
	"bool":   {"core.Bool(bool(%))", "Bool"},
	"int":    {"core.Int(int(%))", "Number"},
	"int8":   {"core.Int(int(%))", "Number"}, "int16": {"core.Int(int(%))", "Number"}, "int32": {"core.Int(int(%))", "Number"},
	"uint8": {"core.Int(int(%))", "Number"}, "uint16": {"core.Int(int(%))", "Number"},
	"int64": {"core.Float(float64(%))", "Number"}, "uint": {"core.Float(float64(%))", "Number"},
	"uint32": {"core.Float(float64(%))", "Number"}, "uint64": {"core.Float(float64(%))", "Number"},
	"float64": {"core.Float(float64(%))", "Number"}, "float32": {"core.Float(float64(%))", "Number"},
}

// basic returns the name of a type, and of the basic type it is based on.
func (u *unit) basic(t ast.Expr) (name, base string) {
	id, ok := t.(*ast.Ident)
	if !ok {
		return "", ""
	}
	base = id.Name
	if base == "byte" {
		base = "uint8"
	}
	if local, ok := u.types[base].(*ast.Ident); ok {
		base = local.Name
	}
	if _, ok := kinds[base]; !ok {
		return id.Name, ""
	}
	return id.Name, base
}

type index struct{ name, key, options string }

func (u *unit) store(name string, fields []field) {
	var store, version, keyPath string
	auto := false
	var indexes []index
	var encode, decode, setKey strings.Builder
	version = "1"
	for _, f := range fields {
		tag := f.tag.Get("indexeddb")
		if tag == "-" || !ast.IsExported(f.name) {
			continue
		}
		key := strings.ToLower(f.name)
		var ix index
		isKey := false
		for _, o := range strings.Split(tag, ",") {
			k, v, _ := strings.Cut(strings.TrimSpace(o), "=")
			switch k {
			case "":
			case "store":
				store = v
			case "version":
				version = v
			case "keypath":
				keyPath, key, isKey = v, v, true
			case "autoincrement":
				auto = true
			case "index":
				// "key:name" or "name"
				if a, b, ok := strings.Cut(v, ":"); ok {
					ix.name, key = b, a
				} else {
					ix.name = v
				}
			case "unique":
				ix.options += "Unique: true, "
			case "multientry":
				ix.options += "MultiEntry: true, "
			default:
				f.fail("indexeddb: unknown option %q", k)
			}
		}
		if ix.name != "" {
			ix.key = key
			indexes = append(indexes, ix)
		} else if ix.options != "" {
			f.fail("indexeddb: unique and multientry need an index")
		}
		for _, r := range key {
			if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_') {
				f.fail("indexeddb: the key %q is not a simple name", key)
				return
			}
		}
		u.names[key] = true
		n, v := nameVar(key), "v."+f.name

		if a, ok := f.typ.(*ast.ArrayType); ok && a.Len == nil {
			elem, base := u.basic(a.Elt)
			switch {
			case base == "uint8":
				encode.WriteString("f.Add(" + n + ", core.Bytes(" + v + "))\n")
				decode.WriteString("if " + v + ", err = storage.Bytes(r, " + n + ")" + check)
			case base == "":
				f.fail("indexeddb: type not supported")
			default:
				encode.WriteString("f.Add(" + n + ", storage.Array(" + v + ", func(e " + elem + ") core.Arg { return " + strings.Replace(kinds[base][0], "%", "e", 1) + " }))\n")
				read := map[string]string{"String": "Text", "Bool": "Bool", "Number": "Float"}[kinds[base][1]]
				decode.WriteString("if " + v + ", err = storage.List(r, " + n + ", func(r core.Ref) (" + elem + ", error) { e, err := r." + read + "(); return " + elem + "(e), err })" + check)
			}
			continue
		}
		goType, base := u.basic(f.typ)
		if base == "" {
			f.fail("indexeddb: type not supported; use a string, a number, a bool, a slice of these, or indexeddb:\"-\"")
			continue
		}
		add := "f.Add(" + n + ", " + strings.Replace(kinds[base][0], "%", v, 1) + ")\n"
		if isKey && auto {
			if kinds[base][1] != "Number" {
				f.fail("indexeddb: autoincrement needs a number")
			}
			add = "if " + v + " != 0 {\n" + add + "}\n"
			setKey.WriteString("k, err := r.Float()\n" + v + " = " + goType + "(k)\nreturn err\n")
		}
		encode.WriteString(add)
		decode.WriteString("if x, err := storage." + kinds[base][1] + "(r, " + n + ")" + strings.TrimSuffix(check, "\n") + " else {\n" + v + " = " + goType + "(x)\n}\n")
	}
	if keyPath == "" {
		fields[0].fail("indexeddb: the store %s has no keypath", store)
		return
	}
	u.use("core")
	u.use("storage")
	u.p("// StorageSchema describes the store of %s.\nfunc (%s) StorageSchema() storage.Schema {\nreturn storage.Schema{Store: %q, Version: %s, KeyPath: %q, AutoIncrement: %t, Indexes: []storage.Index{\n", name, name, store, version, keyPath, auto)
	for _, i := range indexes {
		u.p("{Name: %q, KeyPath: %q, %s},\n", i.name, i.key, strings.TrimSuffix(i.options, ", "))
	}
	u.p("}}\n}\n\n")
	u.p("// StorageEncode converts v to an object.\nfunc (v %s) StorageEncode() core.Arg {\nvar f core.Fields\n%sreturn f.Arg()\n}\n\n", name, &encode)
	u.p("// StorageDecode reads v from an object.\nfunc (v *%s) StorageDecode(r core.Ref) (err error) {\n%sreturn nil\n}\n\n", name, &decode)
	if setKey.Len() == 0 {
		setKey.WriteString("return nil\n")
	}
	u.p("// StorageSetKey receives the key given by the browser.\nfunc (v *%s) StorageSetKey(r core.Ref) error {\n%s}\n\n", name, &setKey)
}
