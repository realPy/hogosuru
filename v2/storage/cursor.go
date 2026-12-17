//go:build js && wasm

package storage

import (
	"errors"

	"github.com/realPy/hogosuru/v2/core"
)

var (
	nOpenCursor = core.N("openCursor")
	nContinue   = core.N("continue")
	nAdvance    = core.N("advance")
	nValue      = core.N("value")
	nUpdate     = core.N("update")
)

// Query selects and orders records. The zero value is all of them, by key.
type Query struct {
	// Index gives the order and the meaning of Value, instead of the key.
	Index string
	// Value is the only one wanted, or the Arg of a Range. Not set, it is all.
	Value core.Arg
	// Reverse starts with the last one.
	Reverse bool
	// Offset is the number of records to skip.
	Offset int
	// Limit is the highest number of records, 0 for no limit.
	Limit int
}

// Stop is returned by the function given to Each or to Modify to end it, without
// being an error.
var Stop = errors.New("storage: stop")

// Find returns the records of a query. Unlike Where, it only reads the ones
// wanted, for example for the page of a list.
func (t Table[T, P]) Find(q Query) (list []T, err error) {
	err = t.Each(q, func(v T) error {
		list = append(list, v)
		return nil
	})
	return list, err
}

// Each calls f for the records of a query, one at a time: they are never all in
// memory. f must not wait for anything else than the transaction, if it is called
// in one.
func (t Table[T, P]) Each(q Query, f func(v T) error) error {
	return t.walk(q, read, func(_, value core.Ref) error {
		var v T
		if err := P(&v).StorageDecode(value); err != nil {
			return err
		}
		return f(v)
	})
}

// Action is what to do with a record given to Modify.
type Action int

const (
	Keep   Action = iota // leave it as it was
	Save                 // save its new value, with the same key
	Remove               // delete it
)

// Modify calls f for the records of a query, to change or delete some of them.
// It is a single transaction: with an error, nothing is changed.
func (t Table[T, P]) Modify(q Query, f func(v *T) (Action, error)) error {
	return t.walk(q, write, func(cursor, value core.Ref) error {
		var v T
		if err := P(&v).StorageDecode(value); err != nil {
			return err
		}
		action, stop := f(&v)
		if stop != nil && !isStop(stop) {
			return stop
		}
		// If the request fails, so does the transaction.
		var err error
		switch action {
		case Save:
			err = cursor.Call(nUpdate, v.StorageEncode())
		case Remove:
			err = cursor.Call(nRemove)
		}
		if err != nil {
			return err
		}
		return stop
	})
}

// isStop avoids to compare interfaces, which links reflection with TinyGo.
func isStop(err error) bool { return err.Error() == Stop.Error() }

func (t Table[T, P]) walk(q Query, mode string, f func(cursor, value core.Ref) error) error {
	return t.from(q.Index, mode, func(from core.Ref) error {
		value, direction := q.Value, "next"
		if value == (core.Arg{}) {
			value = core.Null.Arg()
		}
		if q.Reverse {
			direction = "prev"
		}
		req, err := from.CallRef(nOpenCursor, value, core.String(direction))
		if err != nil {
			return err
		}
		defer req.Release()
		skip := q.Offset
		for n := 0; ; {
			// The same request gives each record in turn.
			cursor, err := wait(req)
			if err != nil || cursor.IsNull() {
				return err
			}
			if skip > 0 {
				err = cursor.Call(nAdvance, core.Int(skip))
				skip = 0
			} else {
				var v core.Ref
				if v, err = cursor.GetOwned(nValue); err == nil {
					err = f(cursor, v)
				}
				if n++; err == nil && (q.Limit == 0 || n < q.Limit) {
					err = cursor.Call(nContinue)
				} else if err == nil || isStop(err) {
					cursor.Release()
					return nil
				}
			}
			cursor.Release()
			if err != nil {
				return err
			}
		}
	})
}
