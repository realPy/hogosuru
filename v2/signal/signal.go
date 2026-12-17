// Package signal provides values that notify what depends on them.
//
//	first, last := signal.New("Ada"), signal.New("Lovelace")
//	full := signal.Computed(func() string { return first.Get() + " " + last.Get() })
//	e := signal.Effect(func() { println(full.Get()) }) // prints Ada Lovelace
//	last.Set("Byron")                                  // prints Ada Byron
//	e.Stop()
//
// What an effect depends on is what it read during its last run. Effects run
// synchronously, before Set returns, in their order of subscription, once for
// each change even if they depend on it in several ways.
//
// The functions given to Effect and Computed must not block.
package signal

// source is a Signal or a Memo.
type source interface {
	refresh() // updates the value if needed
	base() *node
}

// node is the part common to the sources.
type node struct {
	version  uint32
	subs     []*dep // nil when removed, to be cheap and to keep the order
	removed  int
	onFirst  func() // called when the first dependent arrives
	onLast   func() // called when the last one leaves
	children int
}

func (n *node) base() *node { return n }

// dep is the dependency of an observer on a source.
type dep struct {
	src     source
	version uint32 // the one read
	index   int    // in subs, -1 if not subscribed
	obs     *observer
}

// observer is the part common to what depends on sources.
type observer struct {
	deps   []*dep
	notify func()
	active bool // subscribed to its dependencies
}

var (
	current *observer // the one running
	depth   int       // batches in progress
	queue   []*Subscription
)

func (n *node) subscribe(d *dep) {
	if n.children == 0 && n.onFirst != nil {
		n.onFirst()
	}
	n.children++
	d.index = len(n.subs)
	n.subs = append(n.subs, d)
}

func (n *node) unsubscribe(d *dep) {
	if d.index < 0 {
		return
	}
	n.subs[d.index] = nil
	d.index = -1
	n.children--
	n.removed++
	if n.children == 0 && n.onLast != nil {
		n.onLast()
	}
	// Not while notifying: queueing does not unsubscribe anything.
	if n.removed > 16 && n.removed > len(n.subs)/2 {
		kept := n.subs[:0]
		for _, s := range n.subs {
			if s != nil {
				s.index = len(kept)
				kept = append(kept, s)
			}
		}
		clear(n.subs[len(kept):])
		n.subs, n.removed = kept, 0
	}
}

func (n *node) notifyAll() {
	for _, s := range n.subs {
		if s != nil {
			s.obs.notify()
		}
	}
}

// track records that the running observer reads s.
func track(s source) {
	o := current
	if o == nil {
		return
	}
	n := s.base()
	// Reading several times in a row the same source is common.
	// Comparing the nodes: comparing interfaces links reflection with TinyGo.
	if l := len(o.deps); l > 0 && o.deps[l-1].src.base() == n {
		return
	}
	d := &dep{src: s, version: n.version, index: -1, obs: o}
	o.deps = append(o.deps, d)
	if o.active {
		n.subscribe(d)
	}
}

// changed reports whether a dependency has a new value.
func (o *observer) changed() bool {
	for _, d := range o.deps {
		d.src.refresh()
		if d.src.base().version != d.version {
			return true
		}
	}
	return false
}

// run calls f and records what it reads.
func (o *observer) run(f func()) {
	old := o.deps
	o.deps = make([]*dep, 0, len(old))
	prev := current
	current = o
	defer func() {
		current = prev
		// After subscribing to the new ones, so that a shared Memo stays active.
		for _, d := range old {
			d.src.base().unsubscribe(d)
		}
	}()
	f()
}

func (o *observer) activate(on bool) {
	o.active = on
	for _, d := range o.deps {
		if on {
			d.src.base().subscribe(d)
		} else {
			d.src.base().unsubscribe(d)
		}
	}
}

// Signal is a value that can be changed.
type Signal[T any] struct {
	node
	v     T
	equal func(a, b T) bool
}

// New returns a Signal. Setting an equal value has no effect.
func New[T comparable](v T) *Signal[T] {
	return &Signal[T]{v: v, equal: func(a, b T) bool { return a == b }}
}

// NewFunc is New for the types that cannot be compared, such as slices. If
// equal is nil, setting a value always notifies.
func NewFunc[T any](v T, equal func(a, b T) bool) *Signal[T] {
	return &Signal[T]{v: v, equal: equal}
}

func (s *Signal[T]) refresh() {}

// Get returns the value. An effect calling it depends on s.
func (s *Signal[T]) Get() T {
	track(s)
	return s.v
}

// Peek returns the value without depending on s.
func (s *Signal[T]) Peek() T { return s.v }

// Set changes the value, and runs the effects depending on it.
func (s *Signal[T]) Set(v T) {
	if s.equal != nil && s.equal(s.v, v) {
		return
	}
	s.v = v
	s.version++
	Batch(s.notifyAll)
}

// Update sets the value to f(value).
func (s *Signal[T]) Update(f func(T) T) { s.Set(f(s.v)) }

// Memo is a value computed from others, when needed.
type Memo[T any] struct {
	node
	obs   observer
	f     func() T
	v     T
	equal func(a, b T) bool
	ready bool // computed once
	stale bool // a dependency may have changed
}

// Computed returns the Memo of f. Nothing depending on it runs when the result
// remains equal.
func Computed[T comparable](f func() T) *Memo[T] {
	return ComputedFunc(f, func(a, b T) bool { return a == b })
}

// ComputedFunc is Computed for the types that cannot be compared. If equal is
// nil, a new result always differs from the previous one.
func ComputedFunc[T any](f func() T, equal func(a, b T) bool) *Memo[T] {
	m := &Memo[T]{f: f, equal: equal}
	m.obs.notify = func() {
		if !m.stale {
			m.stale = true
			m.notifyAll()
		}
	}
	// Subscribed only while something depends on it: it needs no Stop. It has
	// always just been refreshed when a dependent arrives.
	m.onFirst = func() { m.obs.activate(true); m.stale = false }
	m.onLast = func() { m.obs.activate(false) }
	return m
}

func (m *Memo[T]) refresh() {
	if m.ready && (m.obs.active && !m.stale || !m.obs.changed()) {
		m.stale = false
		return
	}
	var v T
	m.obs.run(func() { v = m.f() })
	if !m.ready || m.equal == nil || !m.equal(m.v, v) {
		m.v = v
		m.version++
	}
	m.ready, m.stale = true, false
}

// Get returns the value, computed if needed. An effect calling it depends on m.
func (m *Memo[T]) Get() T {
	m.refresh()
	track(m)
	return m.v
}

// Subscription is a running effect.
type Subscription struct {
	obs     observer
	f       func()
	queued  bool
	stopped bool
	runs    int // during this batch
}

// Effect calls f, then again each time a value it has read changes. Changing
// in f a value it reads is allowed, as long as it settles.
func Effect(f func()) *Subscription {
	s := &Subscription{f: f}
	s.obs.active = true
	s.obs.notify = func() {
		if !s.queued && !s.stopped {
			s.queued = true
			queue = append(queue, s)
		}
	}
	Batch(func() { s.obs.run(f) })
	return s
}

// Stop ends the effect.
func (s *Subscription) Stop() {
	s.stopped = true
	s.obs.activate(false)
	s.obs.deps = nil
}

const maxRuns = 100

// Batch calls f and runs the effects after it, instead of after each change.
func Batch(f func()) {
	depth++
	defer func() { depth-- }()
	f()
	if depth > 1 {
		return
	}
	var done []*Subscription
	defer func() {
		for _, s := range done {
			s.runs = 0
		}
	}()
	for len(queue) > 0 {
		s := queue[0]
		queue = queue[1:]
		s.queued = false
		if s.stopped || !s.obs.changed() {
			continue
		}
		if s.runs++; s.runs == 1 {
			done = append(done, s)
		}
		if s.runs > maxRuns {
			queue = nil
			s.Stop()
			panic("signal: an effect keeps changing what it depends on")
		}
		s.obs.run(s.f)
		if s.stopped { // by itself
			s.Stop()
		}
	}
	queue = nil
}

// Untrack calls f without depending on what it reads.
func Untrack(f func()) {
	prev := current
	current = nil
	defer func() { current = prev }()
	f()
}

var named = map[string]any{}

// Named returns the Signal shared under a name, created with the value initial
// by the first call. It connects parts of a program that do not know each
// other; otherwise a package variable does the same and is checked by the
// compiler. It panics if the name is already used with another type.
func Named[T comparable](name string, initial T) *Signal[T] {
	v, ok := named[name]
	if !ok {
		s := New(initial)
		named[name] = s
		return s
	}
	s, ok := v.(*Signal[T])
	if !ok {
		panic("signal: " + name + " already exists with another type")
	}
	return s
}
