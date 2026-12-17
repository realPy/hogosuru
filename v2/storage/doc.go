// Package storage keeps structs in the database of the browser, IndexedDB. The
// command hogogen generates what it needs from the tags of the structs:
//
//	//go:generate go run github.com/realPy/hogosuru/v2/cmd/hogogen
//
//	type Pattern struct {
//		ID     int      `indexeddb:"store=pattern,version=1,keypath=id,autoincrement"`
//		Color  string   `indexeddb:"index=indexcolor,unique"`
//		Color2 string   `indexeddb:"index=color2:indexcolor2"` // key:index
//		Colors []string `indexeddb:"index=indexcolor3,multientry"`
//		Value  string
//		Cache  string   `indexeddb:"-"` // not stored
//	}
//
//	db, err := storage.Open("app", Pattern{})
//	patterns := storage.In[Pattern](db)
//	err = patterns.Add(&p) // p.ID is set
//	list, err := patterns.Where("indexcolor", core.String("red"))
//
// Each operation is saved on its own: use Update to group several of them, on one
// or more stores. Find, Each and Modify read the records one by one, to have only
// some of them, in another order, or to change many:
//
//	page, err := patterns.Find(storage.Query{Index: "indexcolor", Reverse: true, Offset: 20, Limit: 10})
//
// Each exported field is stored under its name in lower case. All the functions
// wait for the browser: call them from a goroutine, not from a callback.
package storage
