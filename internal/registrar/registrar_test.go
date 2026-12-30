package registrar

import (
	"errors"
	"reflect"
	"testing"

	"github.com/roadrunner-server/endure/v2/dep"
)

type greeter interface {
	Greet() string
}

type directPlugin struct{}

func (d *directPlugin) Greet() string { return "direct" }

type directHeavyPlugin struct{}

func (d *directHeavyPlugin) Greet() string { return "heavy" }

type namedGreeting struct {
	msg string
}

func (n *namedGreeting) Greet() string { return n.msg }

type multiProviderPlugin struct {
	err error
}

func (m *multiProviderPlugin) First() *namedGreeting { return &namedGreeting{msg: "first"} }
func (m *multiProviderPlugin) Second() *namedGreeting {
	return &namedGreeting{msg: "second"}
}
func (m *multiProviderPlugin) Failing() (*namedGreeting, error) {
	return nil, m.err
}

type selfAndProviderPlugin struct{}

func (s *selfAndProviderPlugin) Greet() string         { return "self-direct" }
func (s *selfAndProviderPlugin) Extra() *namedGreeting { return &namedGreeting{msg: "extra"} }

func TestRegistrarImplementsExceptAndValues(t *testing.T) {
	t.Parallel()

	target := reflect.TypeFor[greeter]()
	r := New()

	pDirect := &directPlugin{}
	pHeavy := &directHeavyPlugin{}
	pMulti := &multiProviderPlugin{}
	pSelf := &selfAndProviderPlugin{}

	r.InsertPlugin(reflect.TypeOf(pDirect), pDirect, 10)
	r.InsertPlugin(reflect.TypeOf(pHeavy), pHeavy, 50)
	r.InsertPlugin(reflect.TypeOf(pMulti), pMulti, 10)
	r.InsertProvider(reflect.TypeOf(pMulti), dep.Bind((*greeter)(nil), pMulti.First))
	r.InsertProvider(reflect.TypeOf(pMulti), dep.Bind((*greeter)(nil), pMulti.Second))
	r.InsertPlugin(reflect.TypeOf(pSelf), pSelf, 5)
	r.InsertProvider(reflect.TypeOf(pSelf), dep.Bind((*greeter)(nil), pSelf.Extra))

	// Excluding pSelf leaves heavy, direct, and two distinct provider matches from pMulti.
	matches := r.ImplementsExcept(target, reflect.TypeOf(pSelf))
	if len(matches) != 4 {
		t.Fatalf("expected 4 matches, got %d", len(matches))
	}
	if matches[0].Plugin != pHeavy || matches[1].Plugin != pDirect {
		t.Fatalf("unexpected priority order: %+v", matches)
	}
	if matches[2].Method != "First" || matches[3].Method != "Second" {
		t.Fatalf("unexpected provider methods: %q, %q", matches[2].Method, matches[3].Method)
	}

	// Uninitialized match must return an error.
	if _, err := matches[0].Value(); err == nil {
		t.Fatal("expected error before MarkInitialized")
	}

	r.MarkInitialized(reflect.TypeOf(pMulti))
	v1, err := matches[2].Value()
	if err != nil {
		t.Fatalf("unexpected error from First: %v", err)
	}
	v2, err := matches[3].Value()
	if err != nil {
		t.Fatalf("unexpected error from Second: %v", err)
	}
	if v1.Interface().(greeter).Greet() != "first" || v2.Interface().(greeter).Greet() != "second" {
		t.Fatalf("unexpected provider values: %v, %v", v1.Interface(), v2.Interface())
	}

	// Direct implementation takes precedence over provider methods on the same plugin.
	selfMatches := r.ImplementsExcept(target, reflect.TypeOf(pDirect))
	var foundSelf int
	for _, m := range selfMatches {
		if m.Plugin == pSelf {
			foundSelf++
			if m.Method != "" {
				t.Fatalf("expected direct match without provider method, got %q", m.Method)
			}
		}
	}
	if foundSelf != 1 {
		t.Fatalf("expected exactly 1 match for pSelf, got %d", foundSelf)
	}
}

func TestRegistrarDuplicateProviderBindings(t *testing.T) {
	t.Parallel()

	target := reflect.TypeFor[greeter]()
	r := New()
	p := &multiProviderPlugin{}
	pt := reflect.TypeOf(p)

	r.InsertPlugin(pt, p, 1)
	r.InsertProvider(pt, dep.Bind((*greeter)(nil), p.First))
	r.InsertProvider(pt, dep.Bind((*greeter)(nil), p.First))

	matches := r.ImplementsExcept(target, nil)
	if len(matches) != 2 {
		t.Fatalf("expected 2 duplicate provider matches, got %d", len(matches))
	}
}

func TestRegistrarProviderErrorAndLifecycle(t *testing.T) {
	t.Parallel()

	sentinel := errors.New("boom")
	r := New()
	p := &multiProviderPlugin{err: sentinel}
	pt := reflect.TypeOf(p)

	r.InsertPlugin(pt, p, 1)
	r.InsertProvider(pt, nil) // ignored safely
	r.InsertProvider(pt, dep.Bind((*greeter)(nil), p.Failing))
	r.MarkInitialized(pt)

	matches := r.ImplementsExcept(reflect.TypeFor[greeter](), nil)
	if len(matches) != 1 {
		t.Fatalf("expected 1 match, got %d", len(matches))
	}
	if _, err := matches[0].Value(); !errors.Is(err, sentinel) {
		t.Fatalf("expected sentinel error, got %v", err)
	}

	r.Remove(pt)
	if got := r.ImplementsExcept(reflect.TypeFor[greeter](), nil); len(got) != 0 {
		t.Fatalf("expected 0 matches after Remove, got %d", len(got))
	}

	r.InsertPlugin(pt, p, 1)
	r.Clean()
	if got := r.ImplementsExcept(reflect.TypeFor[greeter](), nil); len(got) != 0 {
		t.Fatalf("expected 0 matches after Clean, got %d", len(got))
	}

	var empty Match
	if _, err := empty.Value(); err == nil {
		t.Fatal("expected error for zero Match")
	}
}

type stubGreeter[T any] struct{}

func (s *stubGreeter[T]) Greet() string { return "stub" }

func TestRegistrarSortStabilityAboveCutoff(t *testing.T) {
	t.Parallel()

	target := reflect.TypeFor[greeter]()
	r := New()

	fillers := []any{
		&stubGreeter[int]{},
		&stubGreeter[int8]{},
		&stubGreeter[int16]{},
		&stubGreeter[int32]{},
		&stubGreeter[int64]{},
		&stubGreeter[uint]{},
		&stubGreeter[uint8]{},
		&stubGreeter[uint16]{},
		&stubGreeter[uint32]{},
		&stubGreeter[uint64]{},
		&stubGreeter[uintptr]{},
		&stubGreeter[float32]{},
		&stubGreeter[float64]{},
		&stubGreeter[string]{},
		&stubGreeter[bool]{},
	}

	for _, f := range fillers[:7] {
		r.InsertPlugin(reflect.TypeOf(f), f, 10)
	}

	p := &multiProviderPlugin{}
	pt := reflect.TypeOf(p)
	r.InsertPlugin(pt, p, 10)
	r.InsertProvider(pt, dep.Bind((*greeter)(nil), p.First))
	r.InsertProvider(pt, dep.Bind((*greeter)(nil), p.Second))

	for _, f := range fillers[7:] {
		r.InsertPlugin(reflect.TypeOf(f), f, 10)
	}

	for range 20 {
		matches := r.ImplementsExcept(target, nil)
		if len(matches) != len(fillers)+2 {
			t.Fatalf("expected %d matches, got %d", len(fillers)+2, len(matches))
		}
		if matches[7].Plugin != p || matches[7].Method != "First" {
			t.Fatalf("expected First at index 7, got %+v", matches[7])
		}
		if matches[8].Plugin != p || matches[8].Method != "Second" {
			t.Fatalf("expected Second at index 8, got %+v", matches[8])
		}
	}
}
