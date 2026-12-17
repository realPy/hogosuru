// Package bind links the fields of a struct to the elements of a page, from
// their tags. The command hogogen generates a Bind method for each struct
// having such tags:
//
//	//go:generate go run github.com/realPy/hogosuru/v2/cmd/hogogen
//
//	type Login struct {
//		Name   dom.HTMLInputElement   `hogosuru:"#name"`
//		Items  []dom.HTMLLIElement    `hogosuru:"[]ul.menu > li"`
//		Submit dom.HTMLButtonElement  `hogosuru:"button.ok" on:"click:Send"`
//		Title  *signal.Signal[string] `hogosuru:"h1"`
//		User   *signal.Signal[string] `hogosuru:"#name" prop:"value"`
//		Footer Footer                 `hogosuru:"footer"`
//	}
//
//	func (l *Login) Send(e dom.PointerEvent) { ... }
//
//	var scope core.Scope
//	err := login.Bind(&scope, dom.Doc()) // until scope.Close()
//
// # Fields
//
// The tag hogosuru is a CSS selector, and the first element found is taken. It
// must exist and have the type of the field, unless the field also has the tag
// optional:"true".
//
// A slice takes all the elements, with the prefix []. An empty selector then
// means the elements of the type: [] for a []dom.HTMLDivElement is []div. For
// the types having several elements, [] is all of them and []:1 is h1, []:body
// is tbody.
//
// A struct that has itself such tags is bound inside of the element.
//
// # Events
//
// The tag on gives the methods to call, as "event:Method,event:Method".
//
// # Signals
//
// A *signal.Signal or a *signal.Memo of a string, a bool or a number is
// displayed as the text of the element, or as an attribute with attr:"name", or
// a property with prop:"name". With prop:"value" or prop:"checked", a Signal
// also receives what the user enters. A nil Signal is created; if it is a
// string, it starts with what the page contains.
package bind
