// Package webref holds the definitions of the web platform.
package webref

import (
	_ "embed"
	"encoding/json"
)

//go:embed elements.json
var elements []byte

// Elements returns the interface of each element of HTML, by tag.
func Elements() map[string]string {
	var list struct {
		Elements []struct{ Name, Interface string }
	}
	if err := json.Unmarshal(elements, &list); err != nil {
		panic(err)
	}
	m := make(map[string]string, len(list.Elements))
	for _, e := range list.Elements {
		m[e.Name] = e.Interface
	}
	return m
}
