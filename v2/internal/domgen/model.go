package main

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/realPy/hogosuru/v2/internal/webidl"
)

type iface struct {
	name, parent, spec string
	members            []webidl.Member
	namespace          bool
}

type event struct{ typ, iface string }

type model struct {
	ifaces    map[string]*iface
	order     []string // selected interfaces, in order of definition
	dicts     map[string]*iface
	enums     map[string][]string
	typedefs  map[string]webidl.Type
	callbacks map[string]webidl.Member
	tags      []tag
	events    map[string][]eventSource
}

type tag struct{ name, iface string }

type eventSource struct {
	iface   string
	targets []string
}

func readJSON(path string, v any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

func load(dir string) (*model, error) {
	m := &model{
		ifaces: map[string]*iface{}, dicts: map[string]*iface{}, enums: map[string][]string{},
		typedefs: map[string]webidl.Type{}, events: map[string][]eventSource{},
		callbacks: map[string]webidl.Member{},
	}
	for k, v := range aliases {
		m.typedefs[k] = webidl.Type{Name: v}
	}

	baseline, err := os.ReadFile(filepath.Join(dir, "baseline.txt"))
	if err != nil {
		return nil, err
	}
	for _, name := range strings.Fields(string(baseline)) {
		if !excluded.MatchString(name) {
			selected[name] = true
		}
	}
	var elements struct {
		Elements []struct {
			Name, Interface string
			Obsolete        bool
		}
	}
	if err := readJSON(filepath.Join(dir, "elements.json"), &elements); err != nil {
		return nil, err
	}
	for _, e := range elements.Elements {
		if !e.Obsolete {
			selected[e.Interface] = true
			m.tags = append(m.tags, tag{e.Name, e.Interface})
		}
	}
	var events []struct {
		Type, Interface string
		Targets         []struct{ Target string }
	}
	if err := readJSON(filepath.Join(dir, "events.json"), &events); err != nil {
		return nil, err
	}
	for _, e := range events {
		s := eventSource{iface: e.Interface}
		for _, t := range e.Targets {
			s.targets = append(s.targets, t.Target)
		}
		m.events[e.Type] = append(m.events[e.Type], s)
	}

	mixins := map[string][]webidl.Member{}
	var partials, includes []webidl.Def
	var all []string
	for _, spec := range specs {
		src, err := os.ReadFile(filepath.Join(dir, spec+".idl"))
		if err != nil {
			return nil, err
		}
		defs, err := webidl.Parse(string(src))
		if err != nil {
			return nil, fmt.Errorf("%s: %v", spec, err)
		}
		for _, d := range defs {
			switch d.Kind {
			case "interface", "dictionary", "namespace":
				// The partial interfaces of elements in the HTML standard itself
				// hold their obsolete members.
				if d.Partial {
					if !(spec == "html" && strings.HasPrefix(d.Name, "HTML")) {
						partials = append(partials, d)
					}
					continue
				}
				i := &iface{name: d.Name, parent: d.Inherits, spec: spec, members: d.Members}
				if d.Kind == "namespace" {
					for n := range i.members {
						i.members[n].Static = i.members[n].Kind != webidl.Const
					}
					i.namespace = true
				}
				if d.Kind == "dictionary" {
					m.dicts[d.Name] = i
				} else {
					m.ifaces[d.Name] = i
					all = append(all, d.Name)
				}
			case "mixin":
				mixins[d.Name] = append(mixins[d.Name], d.Members...)
			case "includes":
				includes = append(includes, d)
			case "callback":
				m.callbacks[d.Name] = d.Members[0]
			case "callback interface":
				for _, f := range d.Members {
					if f.Kind == webidl.Operation {
						m.callbacks[d.Name] = f
					}
				}
			case "enum":
				m.enums[d.Name] = d.Values
			case "typedef":
				m.typedefs[d.Name] = d.Type
			}
		}
	}
	for _, d := range partials {
		if d.Kind == "namespace" {
			for n := range d.Members {
				d.Members[n].Static = d.Members[n].Kind != webidl.Const
			}
		}
		if i := m.ifaces[d.Name]; i != nil && d.Kind != "dictionary" {
			i.members = append(i.members, d.Members...)
		}
		if i := m.dicts[d.Name]; i != nil && d.Kind == "dictionary" {
			i.members = append(i.members, d.Members...)
		}
	}
	for _, d := range includes {
		name := d.Name
		// Listening to any element is possible, and what QuerySelector returns
		// is an Element.
		if d.Inherits == "GlobalEventHandlers" && name == "HTMLElement" {
			name = "Element"
		}
		if d.Inherits == "GlobalEventHandlers" && name != "Element" && m.isA(name, "Element") {
			continue // inherited
		}
		if i := m.ifaces[name]; i != nil {
			i.members = append(i.members, mixins[d.Inherits]...)
		}
	}
	for _, name := range all {
		if m.ifaces[name].namespace {
			selected[name] = true
		}
	}
	for _, name := range slices.Sorted(maps.Keys(selected)) {
		i := m.ifaces[name]
		if i == nil {
			return nil, fmt.Errorf("interface %s not found", name)
		}
		for i.parent != "" && !selected[i.parent] {
			selected[i.parent] = true
			i = m.ifaces[i.parent]
		}
	}
	for _, name := range all {
		if selected[name] {
			m.order = append(m.order, name)
		}
	}
	return m, nil
}

// isA reports whether name is parent, or inherits from it.
func (m *model) isA(name, parent string) bool {
	for name != parent {
		i := m.ifaces[name]
		if i == nil {
			return false
		}
		name = i.parent
	}
	return true
}

func (m *model) hasChildren(name string) bool {
	return slices.ContainsFunc(m.order, func(n string) bool { return m.ifaces[n].parent == name })
}

// fields returns the members of a dictionary, with the inherited ones first.
func (m *model) fields(name string) []webidl.Member {
	d := m.dicts[name]
	if d == nil {
		return nil
	}
	return append(slices.Clone(m.fields(d.parent)), d.members...)
}

// eventType returns the interface of an event of owner, empty if ambiguous.
func (m *model) eventType(owner, typ string) string {
	if t := eventTypes[owner+"."+typ]; t != "" {
		return t
	}
	found := ""
	for _, s := range m.events[typ] {
		if !slices.ContainsFunc(s.targets, func(t string) bool {
			return m.isA(t, owner) || m.isA(owner, t)
		}) {
			continue
		}
		if found != "" && found != s.iface {
			return ""
		}
		found = s.iface
	}
	if found == "" && (owner == "Document" || owner == "Window") {
		// An event bubbling from an element.
		return m.eventType("Element", typ)
	}
	if found == "" {
		return "Event"
	}
	return found
}
