//go:build js && wasm

package storage

import (
	"errors"

	"github.com/realPy/hogosuru/v2/core"
)

// Schema describes a store.
type Schema struct {
	Store         string
	Version       int
	KeyPath       string
	AutoIncrement bool
	Indexes       []Index
}

// Index is an index of a store.
type Index struct {
	Name, KeyPath      string
	Unique, MultiEntry bool
}

// Record is a struct with the generated methods.
type Record interface {
	StorageSchema() Schema
	StorageEncode() core.Arg
}

// Pointer is implemented by the pointers to a Record.
type Pointer[T any] interface {
	*T
	StorageDecode(core.Ref) error
	StorageSetKey(core.Ref) error
}

var (
	nIndexedDB   = core.N("indexedDB")
	nOpen        = core.N("open")
	nDelete      = core.N("deleteDatabase")
	nSuccess     = core.N("success")
	nError       = core.N("error")
	nUpgrade     = core.N("upgradeneeded")
	nChange      = core.N("versionchange")
	nResult      = core.N("result")
	nVersion     = core.N("version")
	nClose       = core.N("close")
	nTransaction = core.N("transaction")
	nObjectStore = core.N("objectStore")
	nStoreNames  = core.N("objectStoreNames")
	nIndexNames  = core.N("indexNames")
	nContains    = core.N("contains")
	nCreateStore = core.N("createObjectStore")
	nCreateIndex = core.N("createIndex")
	nKeyPath     = core.N("keyPath")
	nAuto        = core.N("autoIncrement")
	nUnique      = core.N("unique")
	nMulti       = core.N("multiEntry")
	nComplete    = core.N("complete")
	nAbort       = core.N("abort")
	nAdd         = core.N("add")
	nPut         = core.N("put")
	nGet         = core.N("get")
	nGetAll      = core.N("getAll")
	nRemove      = core.N("delete")
	nClear       = core.N("clear")
	nCount       = core.N("count")
	nIndex       = core.N("index")
	nLength      = core.N("length")
	nKeyRange    = core.N("IDBKeyRange")
	nBound       = core.N("bound")
	nLowerBound  = core.N("lowerBound")
	nUpperBound  = core.N("upperBound")
)

// DB is an open database.
type DB struct {
	ref    core.Ref
	scope  core.Scope
	stores []string
}

// Open opens a database, and creates the stores and the indexes that are
// missing. The version is the highest one of the records, but adding a record or
// an index does not require to change it.
func Open(name string, records ...Record) (*DB, error) {
	var schemas []Schema
	version := 1
	for _, r := range records {
		s := r.StorageSchema()
		schemas = append(schemas, s)
		version = max(version, s.Version)
	}
	db, err := open(name, version, schemas)
	var e *core.Error
	if errors.As(err, &e) && e.Name == "VersionError" { // already more recent
		db, err = open(name, 0, schemas)
	}
	if err != nil {
		return nil, err
	}
	missing, err := db.missing(schemas)
	if err == nil && missing {
		v, verr := db.ref.GetInt(nVersion)
		db.Close()
		if verr != nil {
			return nil, verr
		}
		return open(name, v+1, schemas)
	}
	if err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

func factory() (core.Ref, error) {
	f, err := core.Global.GetOwned(nIndexedDB)
	if err == nil && f.IsNull() {
		err = errors.New("storage: no IndexedDB in this browser")
	}
	return f, err
}

func open(name string, version int, schemas []Schema) (*DB, error) {
	f, err := factory()
	if err != nil {
		return nil, err
	}
	args := []core.Arg{core.String(name)}
	if version > 0 {
		args = append(args, core.Int(version))
	}
	req, err := f.CallRef(nOpen, args...)
	if err != nil {
		return nil, err
	}
	defer req.Release()
	var upgradeErr error
	l, err := req.Listen(nUpgrade, 0, func(core.Ref) { upgradeErr = upgrade(req, schemas) })
	if err != nil {
		return nil, err
	}
	defer l.Stop()
	ref, err := wait(req)
	if upgradeErr != nil {
		err = upgradeErr
	}
	if err != nil {
		ref.Release()
		return nil, err
	}
	db := &DB{ref: ref}
	for _, s := range schemas {
		db.stores = append(db.stores, s.Store)
	}
	// Let another tab upgrade the database.
	err = db.scope.Listen(ref, nChange, 0, func(core.Ref) { ref.Call(nClose) })
	return db, err
}

// upgrade runs in the transaction of the upgrade, hence without waiting.
func upgrade(req core.Ref, schemas []Schema) error {
	db, err := req.Get(nResult)
	if err != nil {
		return err
	}
	defer db.Release()
	tx, err := req.Get(nTransaction)
	if err != nil {
		return err
	}
	defer tx.Release()
	for _, s := range schemas {
		found, err := contains(db, nStoreNames, s.Store)
		if err != nil {
			return err
		}
		var store core.Ref
		if found {
			store, err = tx.CallRef(nObjectStore, core.String(s.Store))
		} else {
			var o core.Fields
			o.Add(nKeyPath, core.String(s.KeyPath))
			o.Add(nAuto, core.Bool(s.AutoIncrement))
			store, err = db.CallRef(nCreateStore, core.String(s.Store), o.Arg())
		}
		if err != nil {
			return err
		}
		defer store.Release()
		for _, i := range s.Indexes {
			found, err := contains(store, nIndexNames, i.Name)
			if err != nil {
				return err
			}
			if found {
				continue
			}
			var o core.Fields
			o.Add(nUnique, core.Bool(i.Unique))
			o.Add(nMulti, core.Bool(i.MultiEntry))
			if err := store.Call(nCreateIndex, core.String(i.Name), core.String(i.KeyPath), o.Arg()); err != nil {
				return err
			}
		}
	}
	return nil
}

func contains(r core.Ref, list *core.Name, name string) (bool, error) {
	l, err := r.Get(list)
	if err != nil {
		return false, err
	}
	defer l.Release()
	return l.CallBool(nContains, core.String(name))
}

func (db *DB) missing(schemas []Schema) (bool, error) {
	for _, s := range schemas {
		found, err := contains(db.ref, nStoreNames, s.Store)
		if err != nil || !found {
			return true, err
		}
		if len(s.Indexes) == 0 {
			continue
		}
		found = true
		err = db.run(s.Store, read, func(store core.Ref) error {
			for _, i := range s.Indexes {
				ok, err := contains(store, nIndexNames, i.Name)
				if err != nil {
					return err
				}
				found = found && ok
			}
			return nil
		})
		if err != nil || !found {
			return true, err
		}
	}
	return false, nil
}

// Close closes the database.
func (db *DB) Close() {
	db.scope.Close()
	db.ref.Call(nClose)
	db.ref.Release()
}

// Delete deletes a database, which must be closed.
func Delete(name string) error {
	f, err := factory()
	if err != nil {
		return err
	}
	req, err := f.CallRef(nDelete, core.String(name))
	if err != nil {
		return err
	}
	defer req.Release()
	_, err = wait(req)
	return err
}

// expect listens to the two possible events of r, and returns a function waiting
// for one of them, and giving the error of the second. It listens until s closes.
func expect(s *core.Scope, r core.Ref, done, failed *core.Name) (wait func() error, err error) {
	ch := make(chan error, 1)
	if err := s.Listen(r, done, 0, func(core.Ref) { ch <- nil }); err != nil {
		return nil, err
	}
	err = s.Listen(r, failed, 0, func(core.Ref) {
		e, err := r.Get(nError)
		if err == nil && e.IsNull() {
			err = errAborted
		} else if err == nil {
			err = e.Err()
			e.Release()
		}
		ch <- err
	})
	return func() error { return <-ch }, err
}

var errAborted = errors.New("storage: transaction cancelled")

// wait waits for a request, and returns its result.
func wait(req core.Ref) (core.Ref, error) {
	var s core.Scope
	defer s.Close()
	done, err := expect(&s, req, nSuccess, nError)
	if err == nil {
		err = done()
	}
	if err != nil {
		return core.Null, err
	}
	return req.Get(nResult)
}

// Source is a *DB or a *Tx.
type Source interface {
	// run calls f with a store. With a DB, it waits for the changes to be saved.
	run(store, mode string, f func(store core.Ref) error) error
}

const (
	read  = "readonly"
	write = "readwrite"
)

func (db *DB) run(store, mode string, f func(store core.Ref) error) error {
	return db.transaction([]string{store}, mode, func(tx *Tx) error { return tx.run(store, mode, f) })
}

func (db *DB) transaction(stores []string, mode string, f func(*Tx) error) error {
	names := make([]core.Arg, len(stores))
	for i, s := range stores {
		names[i] = core.String(s)
	}
	ref, err := db.ref.CallRef(nTransaction, core.Array(names...), core.String(mode))
	if err != nil {
		return err
	}
	defer ref.Release()
	var s core.Scope
	defer s.Close()
	done, err := expect(&s, ref, nComplete, nAbort)
	if err != nil {
		return err
	}
	tx := &Tx{ref}
	if err := f(tx); err != nil {
		// Already cancelled if a request failed.
		ref.Call(nAbort)
		done()
		return err
	}
	return done()
}

// Tx is a transaction: what is done with it is entirely saved, or not at all.
type Tx struct{ ref core.Ref }

// Update calls f with a transaction, to read and to write:
//
//	err := db.Update(func(tx *storage.Tx) error {
//		accounts := storage.In[Account](tx)
//		a, _, err := accounts.Get(core.String("a"))
//		if err != nil {
//			return err
//		}
//		a.Balance -= 10
//		if err := accounts.Put(a); err != nil {
//			return err
//		}
//		return storage.In[Entry](tx).Add(&Entry{Amount: 10})
//	}, Account{}, Entry{})
//
// The records are the ones used; without any, it is all the stores. Other
// transactions on them wait.
//
// Nothing is saved if f returns an error, or if an operation fails, even if f
// ignores its error. In f, only wait for operations of the transaction: the
// browser ends it as soon as the program waits for something else, such as a
// download.
func (db *DB) Update(f func(tx *Tx) error, records ...Record) error {
	return db.with(write, f, records)
}

// View is Update, only to read. Several can run at the same time.
func (db *DB) View(f func(tx *Tx) error, records ...Record) error {
	return db.with(read, f, records)
}

func (db *DB) with(mode string, f func(*Tx) error, records []Record) error {
	stores := db.stores
	if len(records) > 0 {
		stores = nil
		for _, r := range records {
			stores = append(stores, r.StorageSchema().Store)
		}
	}
	return db.transaction(stores, mode, f)
}

func (tx *Tx) run(store, _ string, f func(store core.Ref) error) error {
	s, err := tx.ref.CallRef(nObjectStore, core.String(store))
	if err != nil {
		return err
	}
	defer s.Release()
	return f(s)
}

// Table is the store of a type of record.
type Table[T Record, P Pointer[T]] struct {
	src   Source
	store string
}

// In returns the store of T. With a *DB, each operation is saved on its own.
func In[T Record, P Pointer[T]](src Source) Table[T, P] {
	var v T
	return Table[T, P]{src, v.StorageSchema().Store}
}

// writeAll makes the requests of f, and waits for all of them.
func (t Table[T, P]) writeAll(n int, f func(store core.Ref, i int) (core.Ref, error), result func(i int, r core.Ref) error) error {
	return t.src.run(t.store, write, func(store core.Ref) error {
		var s core.Scope
		defer s.Close()
		reqs, waits := make([]core.Ref, n), make([]func() error, n)
		for i := range n {
			req, err := f(store, i)
			if err != nil {
				return err
			}
			reqs[i] = s.Own(req)
			if waits[i], err = expect(&s, req, nSuccess, nError); err != nil {
				return err
			}
		}
		var first error
		for i := range n {
			err := waits[i]()
			if err == nil && result != nil {
				var r core.Ref
				if r, err = reqs[i].GetOwned(nResult); err == nil {
					err = result(i, r)
				}
			}
			if first == nil {
				first = err
			}
		}
		return first
	})
}

// Add saves new records. It fails if one already exists, and none is saved. The
// records receive the keys chosen by the browser.
func (t Table[T, P]) Add(records ...*T) error {
	return t.writeAll(len(records), func(store core.Ref, i int) (core.Ref, error) {
		return store.CallRef(nAdd, (*records[i]).StorageEncode())
	}, func(i int, key core.Ref) error { return P(records[i]).StorageSetKey(key) })
}

// Put saves records, replacing the ones having the same key.
func (t Table[T, P]) Put(records ...T) error {
	return t.writeAll(len(records), func(store core.Ref, i int) (core.Ref, error) {
		return store.CallRef(nPut, records[i].StorageEncode())
	}, nil)
}

// Delete deletes the record having a key, if it exists, or the ones of the Arg of
// a Range.
func (t Table[T, P]) Delete(key core.Arg) error {
	return t.writeAll(1, func(store core.Ref, _ int) (core.Ref, error) { return store.CallRef(nRemove, key) }, nil)
}

// Clear deletes all the records.
func (t Table[T, P]) Clear() error {
	return t.writeAll(1, func(store core.Ref, _ int) (core.Ref, error) { return store.CallRef(nClear) }, nil)
}

// from calls f with the store, or with one of its indexes.
func (t Table[T, P]) from(index, mode string, f func(core.Ref) error) error {
	return t.src.run(t.store, mode, func(store core.Ref) error {
		if index == "" {
			return f(store)
		}
		i, err := store.CallRef(nIndex, core.String(index))
		if err != nil {
			return err
		}
		defer i.Release()
		return f(i)
	})
}

// request makes a request, and gives its result.
func (t Table[T, P]) request(index string, method *core.Name, args []core.Arg, f func(core.Ref) error) error {
	return t.from(index, read, func(from core.Ref) error {
		req, err := from.CallRef(method, args...)
		if err != nil {
			return err
		}
		defer req.Release()
		r, err := wait(req)
		if err != nil {
			return err
		}
		defer r.Release()
		return f(r)
	})
}

// Get returns the record having a key, and whether it exists.
func (t Table[T, P]) Get(key core.Arg) (v T, found bool, err error) {
	err = t.request("", nGet, []core.Arg{key}, func(r core.Ref) error {
		if found = !r.IsNull(); !found {
			return nil
		}
		return P(&v).StorageDecode(r)
	})
	return v, found && err == nil, err
}

// All returns the records, by increasing key.
func (t Table[T, P]) All() ([]T, error) { return t.list("", nil) }

// Range returns the records whose keys are in r.
func (t Table[T, P]) Range(r Range) ([]T, error) { return t.list("", []core.Arg{r.Arg()}) }

// Where returns the records having a value in an index. The value may be the Arg
// of a Range.
func (t Table[T, P]) Where(index string, value core.Arg) ([]T, error) {
	return t.list(index, []core.Arg{value})
}

func (t Table[T, P]) list(index string, args []core.Arg) (list []T, err error) {
	err = t.request(index, nGetAll, args, func(r core.Ref) error {
		n, err := r.GetInt(nLength)
		if err != nil {
			return err
		}
		list = make([]T, n)
		for i := range list {
			o, err := r.At(i)
			if err == nil {
				err = P(&list[i]).StorageDecode(o)
				o.Release()
			}
			if err != nil {
				return err
			}
		}
		return nil
	})
	return list, err
}

// Count returns the number of records.
func (t Table[T, P]) Count() (int, error) { return t.count("", nil) }

// CountWhere returns the number of records having a value in an index, or a key
// if the index is empty. The value may be the Arg of a Range.
func (t Table[T, P]) CountWhere(index string, value core.Arg) (int, error) {
	return t.count(index, []core.Arg{value})
}

func (t Table[T, P]) count(index string, args []core.Arg) (n int, err error) {
	err = t.request(index, nCount, args, func(r core.Ref) error {
		f, err := r.Float()
		n = int(f)
		return err
	})
	return n, err
}

// Range is a set of keys, given with Arg to Where or Delete. It must be released.
type Range struct{ ref core.Ref }

// Arg converts the range to a key.
func (r Range) Arg() core.Arg { return r.ref.Arg() }

// Release frees the range.
func (r Range) Release() { r.ref.Release() }

func keyRange(method *core.Name, args ...core.Arg) (Range, error) {
	c, err := core.Global.GetOwned(nKeyRange)
	if err != nil {
		return Range{}, err
	}
	r, err := c.CallRef(method, args...)
	return Range{r}, err
}

// Between returns the keys from first to last, both included.
func Between(first, last core.Arg) (Range, error) { return keyRange(nBound, first, last) }

// AtLeast returns the keys from first, included.
func AtLeast(first core.Arg) (Range, error) { return keyRange(nLowerBound, first) }

// AtMost returns the keys until last, included.
func AtMost(last core.Arg) (Range, error) { return keyRange(nUpperBound, last) }

// Prefix returns the texts starting with s.
func Prefix(s string) (Range, error) {
	return keyRange(nBound, core.String(s), core.String(s+"\uffff"))
}

// The functions below are called by the generated code. A field missing from an
// older record has the zero value.

func zero[T any](v T, err error) (T, error) {
	if core.IsNull(err) {
		err = nil
	}
	return v, err
}

// String reads a field.
func String(r core.Ref, n *core.Name) (string, error) { return zero(r.GetString(n)) }

// Number reads a field.
func Number(r core.Ref, n *core.Name) (float64, error) { return zero(r.GetFloat(n)) }

// Bool reads a field.
func Bool(r core.Ref, n *core.Name) (bool, error) { return zero(r.GetBool(n)) }

// Bytes reads a field.
func Bytes(r core.Ref, n *core.Name) ([]byte, error) {
	b, err := r.Get(n)
	if err != nil || b.IsNull() {
		return nil, err
	}
	defer b.Release()
	return b.Bytes()
}

// List reads a field.
func List[T any](r core.Ref, n *core.Name, item func(core.Ref) (T, error)) ([]T, error) {
	a, err := r.Get(n)
	if err != nil || a.IsNull() {
		return nil, err
	}
	defer a.Release()
	size, err := a.GetInt(nLength)
	if err != nil {
		return nil, err
	}
	list := make([]T, size)
	for i := range list {
		e, err := a.At(i)
		if err != nil {
			return nil, err
		}
		list[i], err = item(e)
		e.Release()
		if err != nil {
			return nil, err
		}
	}
	return list, nil
}

// Array converts a field.
func Array[T any](list []T, item func(T) core.Arg) core.Arg {
	args := make([]core.Arg, len(list))
	for i, v := range list {
		args[i] = item(v)
	}
	return core.Array(args...)
}
