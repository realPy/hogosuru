//go:build js && wasm

package storage_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/realPy/hogosuru/v2/core"
	"github.com/realPy/hogosuru/v2/storage"
)

type color string

type Pattern struct {
	ID      int64    `indexeddb:"store=pattern,version=2,keypath=id,autoincrement"`
	Color   color    `indexeddb:"index=bycolor,unique"`
	Size    int      `indexeddb:"index=size:bysize"`
	Tags    []string `indexeddb:"index=bytag,multientry"`
	Ratio   float32
	OK      bool
	Data    []byte
	Numbers []int
	Cache   string `indexeddb:"-"`
}

// PatternV1 is an older version of Pattern.
type PatternV1 struct {
	ID    int64 `indexeddb:"store=pattern,keypath=id,autoincrement"`
	Color string
}

type User struct {
	Login string `indexeddb:"store=user,keypath=login"`
	Age   int
}

func ok(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestStorage(t *testing.T) {
	ok(t, storage.Delete("test"))
	old, err := storage.Open("test", PatternV1{})
	ok(t, err)
	v1 := PatternV1{Color: "grey"}
	ok(t, storage.In[PatternV1](old).Add(&v1))
	old.Close()

	refs := core.LiveRefs()
	db, err := storage.Open("test", Pattern{})
	ok(t, err)
	table := storage.In[Pattern](db)
	p := Pattern{Color: "red", Size: 3, Tags: []string{"a", "é"}, Ratio: 1.5, OK: true, Data: []byte{0, 255}, Numbers: []int{1, 2}, Cache: "x"}
	q := Pattern{Color: "blue", Size: 3, Tags: []string{"a"}}
	ok(t, table.Add(&p, &q))
	if p.ID != 2 || q.ID != 3 {
		t.Fatalf("ids %d, %d", p.ID, q.ID)
	}
	got, found, err := table.Get(core.Int(2))
	ok(t, err)
	p.Cache = ""
	if !found || !reflect.DeepEqual(got, p) {
		t.Fatalf("got %+v", got)
	}
	got, found, err = table.Get(core.Int(1)) // written by the older version
	ok(t, err)
	if !found || got.Color != "grey" || got.Tags != nil {
		t.Fatalf("got %+v", got)
	}
	_, found, err = table.Get(core.Int(99))
	ok(t, err)
	if found {
		t.Fatal("found")
	}

	// All or nothing: the second one breaks the unique index.
	err = table.Add(&Pattern{Color: "new"}, &Pattern{Color: "red"})
	if err == nil || !strings.Contains(err.Error(), "ConstraintError") {
		t.Fatalf("got %v", err)
	}
	n, err := table.Count()
	ok(t, err)
	if n != 3 {
		t.Fatalf("%d records", n)
	}
	for index, want := range map[string]struct {
		v core.Arg
		n int
	}{"bycolor": {core.String("red"), 1}, "bysize": {core.Int(3), 2}, "bytag": {core.String("é"), 1}} {
		list, err := table.Where(index, want.v)
		ok(t, err)
		if len(list) != want.n {
			t.Errorf("%s: %d records", index, len(list))
		}
	}
	for want, f := range map[int]func() (storage.Range, error){
		2: func() (storage.Range, error) { return storage.AtLeast(core.Int(2)) },
		1: func() (storage.Range, error) { return storage.AtMost(core.Int(1)) },
		3: func() (storage.Range, error) { return storage.Between(core.Int(1), core.Int(3)) },
	} {
		r, err := f()
		ok(t, err)
		list, err := table.Range(r)
		ok(t, err)
		r.Release()
		if len(list) != want {
			t.Errorf("range: %d records, want %d", len(list), want)
		}
	}
	prefix, err := storage.Prefix("b")
	ok(t, err)
	blue, err := table.Where("bycolor", prefix.Arg())
	ok(t, err)
	prefix.Release()
	if len(blue) != 1 || blue[0].Color != "blue" {
		t.Errorf("prefix: %+v", blue)
	}
	q.Size = 9
	ok(t, table.Put(q))
	ok(t, table.Delete(core.Int(1)))
	all, err := table.All()
	ok(t, err)
	if len(all) != 2 || all[1].Size != 9 {
		t.Fatalf("got %+v", all)
	}
	db.Close()

	// A new store without changing any version.
	db, err = storage.Open("test", Pattern{}, User{})
	ok(t, err)
	users := storage.In[User](db)
	ok(t, users.Put(User{"ada", 36}))
	u, _, err := users.Get(core.String("ada"))
	ok(t, err)
	if u.Age != 36 {
		t.Fatalf("got %+v", u)
	}
	ok(t, users.Clear())
	db.Close()
	if n := core.LiveRefs(); n > refs+1 { // IDBKeyRange, kept
		t.Errorf("leak: %d refs -> %d", refs, n)
	}
	ok(t, storage.Delete("test"))
}
