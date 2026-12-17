package signal

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"
)

func eq[T any](t *testing.T, got, want T) {
	t.Helper()
	if g, w := fmt.Sprint(got), fmt.Sprint(want); g != w {
		t.Fatalf("got %s, want %s", g, w)
	}
}

func TestEffect(t *testing.T) {
	a := New(1)
	var got []int
	e := Effect(func() { got = append(got, a.Get()+a.Get()) })
	a.Set(2)
	a.Set(2)
	a.Update(func(v int) int { return v + 1 })
	e.Stop()
	e.Stop()
	a.Set(9)
	eq(t, got, []int{2, 4, 6})
	eq(t, a.children, 0)
}

func TestDynamicDependencies(t *testing.T) {
	useA, a, b := New(true), New("a1"), New("b1")
	var got []string
	e := Effect(func() {
		if useA.Get() {
			got = append(got, a.Get())
		} else {
			got = append(got, b.Get())
		}
	})
	defer e.Stop()
	b.Set("b2")
	useA.Set(false)
	a.Set("a2")
	b.Set("b3")
	eq(t, got, []string{"a1", "b2", "b3"})
}

func TestMemo(t *testing.T) {
	a := New(1)
	computed, runs := 0, 0
	parity := Computed(func() int { computed++; return a.Get() % 2 })
	double := Computed(func() int { return parity.Get() * 2 })
	eq(t, computed, 0) // lazy
	eq(t, double.Get(), 2)
	eq(t, double.Get(), 2)
	eq(t, computed, 1)
	eq(t, a.children, 0) // not observed: no subscription
	// Diamond: one run per change, with consistent values.
	e := Effect(func() {
		runs++
		if double.Get() != parity.Get()*2 {
			t.Error("glitch")
		}
	})
	a.Set(3)
	eq(t, runs, 1)
	a.Set(4)
	eq(t, runs, 2)
	eq(t, double.Get(), 0)
	e.Stop()
	eq(t, a.children, 0)
	a.Set(5)
	eq(t, double.Get(), 2)
}

// The dependencies of a memo change while it is observed.
func TestMemoDynamic(t *testing.T) {
	c, a, b := New(true), New(1), New(10)
	m := Computed(func() int {
		if c.Get() {
			return a.Get()
		}
		return b.Get()
	})
	var got []int
	e := Effect(func() { got = append(got, m.Get()) })
	c.Set(false)
	a.Set(2)
	b.Set(20)
	c.Set(true)
	b.Set(30)
	a.Set(3)
	e.Stop()
	eq(t, got, []int{1, 10, 20, 2, 3})
	eq(t, a.children+b.children+c.children, 0)
}

func TestBatch(t *testing.T) {
	a, b := New(1), New(1)
	var got []int
	e := Effect(func() { got = append(got, a.Get()*b.Get()) })
	defer e.Stop()
	Batch(func() {
		a.Set(2)
		Batch(func() { b.Set(3) })
		eq(t, len(got), 1)
	})
	Batch(func() { a.Set(5); a.Set(2) })
	eq(t, got[:2], []int{1, 6})
}

func TestSelfUpdateAndCycle(t *testing.T) {
	a := New(0)
	e := Effect(func() {
		if v := a.Get(); v < 5 {
			a.Set(v + 1)
		}
	})
	eq(t, a.Get(), 5)
	e.Stop()

	defer func() {
		if recover() == nil {
			t.Error("expected a panic")
		}
		// Still usable.
		n := 0
		defer Effect(func() { a.Get(); n++ }).Stop()
		a.Set(-1)
		eq(t, n, 2)
	}()
	Effect(func() { a.Set(a.Get() + 1) })
}

func TestStopDuringRun(t *testing.T) {
	a := New(0)
	var e, other *Subscription
	runs, others := 0, 0
	e = Effect(func() {
		runs++
		if a.Get() == 1 {
			other.Stop()
			e.Stop()
			a.Get()
		}
	})
	other = Effect(func() { others++; a.Get() })
	a.Set(1)
	a.Set(2)
	eq(t, runs, 2)
	eq(t, others, 1)
	eq(t, a.children, 0)
}

func TestUntrack(t *testing.T) {
	a, b := New(1), New(1)
	runs := 0
	e := Effect(func() { runs++; a.Get(); Untrack(func() { b.Get() }); b.Peek() })
	defer e.Stop()
	b.Set(2)
	eq(t, runs, 1)
	a.Set(2)
	eq(t, runs, 2)
}

func TestOrderAndCompaction(t *testing.T) {
	a := New(0)
	var order []int
	var subs []*Subscription
	for i := range 1000 {
		subs = append(subs, Effect(func() {
			if a.Get() > 0 {
				order = append(order, i)
			}
		}))
	}
	for i, s := range subs {
		if i%10 != 0 {
			s.Stop()
		}
	}
	a.Set(1)
	eq(t, len(order), 100)
	eq(t, slices.IsSorted(order), true)
	if len(a.subs) > 300 {
		t.Errorf("%d entries kept", len(a.subs))
	}
}

func TestNotComparable(t *testing.T) {
	s := NewFunc([]int{1}, nil)
	n := 0
	defer Effect(func() { n += len(s.Get()) }).Stop()
	s.Update(func(v []int) []int { return append(v, 2) })
	eq(t, n, 3)
	c := NewFunc([]int{1}, slices.Equal)
	m := 0
	defer Effect(func() { m++; c.Get() }).Stop()
	c.Set([]int{1})
	eq(t, m, 1)
}

func TestNamed(t *testing.T) {
	a := Named("user", "ada")
	eq(t, Named("user", "ignored") == a, true)
	defer func() {
		if recover() == nil {
			t.Error("expected a panic")
		}
	}()
	Named("user", 1)
}

func BenchmarkSet(b *testing.B) {
	a := New(0)
	defer Effect(func() { a.Get() }).Stop()
	b.ReportAllocs()
	for i := range b.N {
		a.Set(i + 1)
	}
}

// Random graphs: what is displayed must always be what a fresh computation
// gives, and an effect must run only if one of its values changed.
func TestRandomGraphs(t *testing.T) {
	for seed := range uint64(300) {
		r := rand.New(rand.NewPCG(seed, 1))
		var signals []*Signal[int]
		var reads []func() int // what can be read: signals, then memos
		var plain []func() int // the same without memo
		for i := range 4 {
			s := New(i)
			signals = append(signals, s)
			reads, plain = append(reads, s.Get), append(plain, s.Peek)
		}
		for range 8 {
			a, b, c, mod := r.IntN(len(reads)), r.IntN(len(reads)), r.IntN(len(reads)), 2+r.IntN(4)
			compute := func(from []func() int) func() int {
				return func() int {
					if from[a]()%2 == 0 { // the dependencies change
						return (from[b]() + 1) % mod
					}
					return (from[c]() * 3) % mod
				}
			}
			m := Computed(compute(reads))
			plain = append(plain, compute(plain))
			reads = append(reads, m.Get)
		}
		shown, effects := make([]int, len(reads)), make([]*Subscription, len(reads))
		start := func(i int) {
			first, last := true, 0
			effects[i] = Effect(func() {
				v := reads[i]()
				// A signal may change and come back in a batch.
				if !first && v == last && i >= len(signals) {
					t.Fatalf("seed %d: useless run", seed)
				}
				first, last, shown[i] = false, v, v
			})
		}
		for i := range reads {
			start(i)
		}
		for range 60 {
			switch r.IntN(5) {
			case 0:
				if i := r.IntN(len(reads)); effects[i] != nil {
					effects[i].Stop()
					effects[i] = nil
				} else {
					start(i)
				}
			case 1:
				Batch(func() {
					signals[r.IntN(4)].Set(r.IntN(6))
					signals[r.IntN(4)].Set(r.IntN(6))
				})
			default:
				signals[r.IntN(4)].Set(r.IntN(6))
			}
			for i := range reads {
				if effects[i] != nil && shown[i] != plain[i]() {
					t.Fatalf("seed %d: node %d shows %d, want %d", seed, i, shown[i], plain[i]())
				}
			}
		}
		for _, e := range effects {
			if e != nil {
				e.Stop()
			}
		}
		for _, s := range signals {
			eq(t, s.children, 0)
		}
	}
}
