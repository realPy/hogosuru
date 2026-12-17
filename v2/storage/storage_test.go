//go:build js && wasm

package storage_test

import (
	"errors"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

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

type Account struct {
	Name    string `indexeddb:"store=account,keypath=name"`
	Balance int    `indexeddb:"index=bybalance"`
}

type Entry struct {
	ID     int `indexeddb:"store=entry,keypath=id,autoincrement"`
	Amount int
}

func openBank(t *testing.T) *storage.DB {
	t.Helper()
	ok(t, storage.Delete("bank"))
	db, err := storage.Open("bank", Account{}, Entry{})
	ok(t, err)
	refs := core.LiveRefs()
	t.Cleanup(func() {
		if n := core.LiveRefs(); n > refs+1 { // IDBKeyRange, kept
			t.Errorf("leak: %d refs -> %d", refs, n)
		}
		db.Close()
		ok(t, storage.Delete("bank"))
	})
	return db
}

func balances(t *testing.T, db *storage.DB) string {
	t.Helper()
	all, err := storage.In[Account](db).All()
	ok(t, err)
	s := ""
	for _, a := range all {
		s += a.Name + strconv.Itoa(a.Balance) + " "
	}
	n, err := storage.In[Entry](db).Count()
	ok(t, err)
	return s + strconv.Itoa(n)
}

func TestTransaction(t *testing.T) {
	db := openBank(t)
	ok(t, storage.In[Account](db).Put(Account{"a", 100}, Account{"b", 0}))
	transfer := func(amount int, end error) error {
		return db.Update(func(tx *storage.Tx) error {
			accounts := storage.In[Account](tx)
			a, _, err := accounts.Get(core.String("a"))
			ok(t, err)
			b, _, err := accounts.Get(core.String("b"))
			ok(t, err)
			a.Balance, b.Balance = a.Balance-amount, b.Balance+amount
			ok(t, accounts.Put(a, b))
			e := Entry{Amount: amount}
			ok(t, storage.In[Entry](tx).Add(&e))
			// What was written is already seen here.
			again, _, err := accounts.Get(core.String("b"))
			ok(t, err)
			if e.ID == 0 || again.Balance != b.Balance {
				t.Errorf("%+v %+v", e, again)
			}
			return end
		})
	}
	ok(t, transfer(30, nil))
	if got := balances(t, db); got != "a70 b30 1" {
		t.Fatal(got)
	}
	why := errors.New("why not")
	if err := transfer(10, why); err != why {
		t.Fatal(err)
	}
	if got := balances(t, db); got != "a70 b30 1" {
		t.Fatal("not cancelled: ", got)
	}

	// The failure of an operation cancels all, even if it is ignored.
	err := db.Update(func(tx *storage.Tx) error {
		accounts := storage.In[Account](tx)
		ok(t, accounts.Put(Account{"c", 1}))
		if err := accounts.Add(&Account{"a", 5}); err == nil || !strings.Contains(err.Error(), "ConstraintError") {
			t.Errorf("got %v", err)
		}
		return nil
	}, Account{})
	if err == nil {
		t.Fatal("expected an error")
	}
	if got := balances(t, db); got != "a70 b30 1" {
		t.Fatal("not cancelled: ", got)
	}

	// Transactions on the same stores wait for each other.
	results := make(chan error, 10)
	for range 10 {
		go func() { results <- transfer(1, nil) }()
	}
	for range 10 {
		ok(t, <-results)
	}
	if got := balances(t, db); got != "a60 b40 11" {
		t.Fatal(got)
	}

	err = db.View(func(tx *storage.Tx) error {
		n, err := storage.In[Entry](tx).Count()
		if n != 11 {
			t.Errorf("%d entries", n)
		}
		ok(t, err)
		return storage.In[Entry](tx).Clear()
	})
	if err == nil || !strings.Contains(err.Error(), "ReadOnlyError") {
		t.Fatalf("got %v", err)
	}
	// A store that was not asked.
	err = db.Update(func(tx *storage.Tx) error { return storage.In[Entry](tx).Clear() }, Account{})
	if err == nil || !strings.Contains(err.Error(), "NotFoundError") {
		t.Fatalf("got %v", err)
	}
	// Waiting for something else ends the transaction: an error, not a hang.
	err = db.Update(func(tx *storage.Tx) error {
		time.Sleep(20 * time.Millisecond)
		return storage.In[Account](tx).Clear()
	})
	if err == nil {
		t.Fatal("expected an error")
	}
	if got := balances(t, db); got != "a60 b40 11" {
		t.Fatal(got)
	}
}

func TestCursor(t *testing.T) {
	db := openBank(t)
	accounts := storage.In[Account](db)
	for i := range 10 {
		ok(t, accounts.Put(Account{string(rune('a' + i)), 10 * ((i * 7) % 10)}))
	}
	find := func(q storage.Query) string {
		t.Helper()
		list, err := accounts.Find(q)
		ok(t, err)
		s := ""
		for _, a := range list {
			s += a.Name
		}
		return s
	}
	high, err := storage.AtLeast(core.Int(70))
	ok(t, err)
	defer high.Release()
	for _, c := range []struct {
		q    storage.Query
		want string
	}{
		{storage.Query{}, "abcdefghij"},
		{storage.Query{Reverse: true, Limit: 3}, "jih"},
		{storage.Query{Offset: 8}, "ij"},
		{storage.Query{Offset: 2, Limit: 2}, "cd"},
		{storage.Query{Offset: 20}, ""},
		{storage.Query{Index: "bybalance", Limit: 3}, "adg"},
		{storage.Query{Index: "bybalance", Value: high.Arg()}, "beh"},
		{storage.Query{Index: "bybalance", Value: high.Arg(), Reverse: true, Offset: 1}, "eb"},
		{storage.Query{Value: core.String("c")}, "c"},
	} {
		if got := find(c.q); got != c.want {
			t.Errorf("%+v: got %s, want %s", c.q, got, c.want)
		}
	}
	if n, err := accounts.CountWhere("bybalance", high.Arg()); err != nil || n != 3 {
		t.Error(n, err)
	}

	seen := 0
	ok(t, accounts.Each(storage.Query{}, func(a Account) error {
		if seen++; a.Name == "c" {
			return storage.Stop
		}
		return nil
	}))
	if seen != 3 {
		t.Errorf("%d seen", seen)
	}

	change := func(end error) error {
		return accounts.Modify(storage.Query{}, func(a *Account) (storage.Action, error) {
			switch {
			case a.Name == "i":
				return storage.Remove, end
			case a.Balance >= 70:
				return storage.Remove, nil
			case a.Name < "d":
				a.Balance++
				return storage.Save, nil
			}
			return storage.Keep, nil
		})
	}
	why := errors.New("why not")
	if err := change(why); err != why {
		t.Fatal(err)
	}
	if got := find(storage.Query{}); got != "abcdefghij" {
		t.Fatal("not cancelled: ", got)
	}
	ok(t, change(storage.Stop)) // i is deleted, j is not seen
	if got := balances(t, db); got != "a1 c41 d10 f50 g20 j30 0" {
		t.Fatal(got)
	}

	// Cursors in a transaction, with other operations.
	ok(t, db.Update(func(tx *storage.Tx) error {
		return storage.In[Account](tx).Each(storage.Query{}, func(a Account) error {
			return storage.In[Entry](tx).Add(&Entry{Amount: a.Balance})
		})
	}))
	if got := balances(t, db); got != "a1 c41 d10 f50 g20 j30 6" {
		t.Fatal(got)
	}
}
