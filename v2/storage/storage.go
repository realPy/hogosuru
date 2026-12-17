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
	ref   core.Ref
	scope core.Scope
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
		t, err := db.begin(s.Store, "readonly")
		if err != nil {
			return false, err
		}
		for _, i := range s.Indexes {
			if found, err = contains(t.store, nIndexNames, i.Name); err != nil || !found {
				t.release()
				return true, err
			}
		}
		t.release()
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

// settle waits for one of two events of r.
func settle(r core.Ref, done, failed *core.Name) error {
	ch := make(chan error, 1)
	var s core.Scope
	defer s.Close()
	if err := s.Listen(r, done, 0, func(core.Ref) { ch <- nil }); err != nil {
		return err
	}
	err := s.Listen(r, failed, 0, func(core.Ref) {
		e, err := r.Get(nError)
		if err == nil {
			err = e.Err()
			e.Release()
		}
		ch <- err
	})
	if err != nil {
		return err
	}
	return <-ch
}

// wait waits for a request, and returns its result.
func wait(req core.Ref) (core.Ref, error) {
	if err := settle(req, nSuccess, nError); err != nil {
		return core.Null, err
	}
	return req.Get(nResult)
}

// tx is a transaction on one store. The browser ends it as soon as it has no
// more request: there is one for each operation.
type tx struct{ ref, store core.Ref }

func (db *DB) begin(store, mode string) (tx, error) {
	t, err := db.ref.CallRef(nTransaction, core.String(store), core.String(mode))
	if err != nil {
		return tx{}, err
	}
	s, err := t.CallRef(nObjectStore, core.String(store))
	if err != nil {
		t.Release()
	}
	return tx{t, s}, err
}

func (t tx) release() {
	t.store.Release()
	t.ref.Release()
}

// Table is the store of a type of record.
type Table[T Record, P Pointer[T]] struct {
	db    *DB
	store string
}

// In returns the store of T.
func In[T Record, P Pointer[T]](db *DB) Table[T, P] {
	var v T
	return Table[T, P]{db, v.StorageSchema().Store}
}

// write runs f, and waits until its changes are saved. They all are, or none.
func (t Table[T, P]) write(f func(store core.Ref) error) error {
	x, err := t.db.begin(t.store, "readwrite")
	if err != nil {
		return err
	}
	defer x.release()
	if err := f(x.store); err != nil {
		x.ref.Call(nAbort)
		return err
	}
	return settle(x.ref, nComplete, nAbort)
}

// Add saves new records. It fails if one already exists. The records receive
// the keys chosen by the browser.
func (t Table[T, P]) Add(records ...*T) error {
	var reqs core.Scope
	defer reqs.Close()
	list := make([]core.Ref, len(records))
	err := t.write(func(store core.Ref) error {
		for i, r := range records {
			req, err := store.CallRef(nAdd, (*r).StorageEncode())
			if err != nil {
				return err
			}
			list[i] = reqs.Own(req)
		}
		return nil
	})
	if err != nil {
		return err
	}
	for i, req := range list {
		key, err := req.GetOwned(nResult)
		if err == nil {
			err = P(records[i]).StorageSetKey(key)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// Put saves records, replacing the ones having the same key.
func (t Table[T, P]) Put(records ...T) error {
	return t.write(func(store core.Ref) error {
		for _, r := range records {
			if err := store.Call(nPut, r.StorageEncode()); err != nil {
				return err
			}
		}
		return nil
	})
}

// Delete deletes the record having a key, if it exists, or the ones of the Arg of
// a Range.
func (t Table[T, P]) Delete(key core.Arg) error {
	return t.write(func(store core.Ref) error { return store.Call(nRemove, key) })
}

// Clear deletes all the records.
func (t Table[T, P]) Clear() error {
	return t.write(func(store core.Ref) error { return store.Call(nClear) })
}

// request makes a request on the store, or on an index, and gives its result.
func (t Table[T, P]) request(index string, method *core.Name, args []core.Arg, f func(core.Ref) error) error {
	x, err := t.db.begin(t.store, "readonly")
	if err != nil {
		return err
	}
	defer x.release()
	from := x.store
	if index != "" {
		if from, err = x.store.CallRef(nIndex, core.String(index)); err != nil {
			return err
		}
		defer from.Release()
	}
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
func (t Table[T, P]) Count() (n int, err error) {
	err = t.request("", nCount, nil, func(r core.Ref) error {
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
