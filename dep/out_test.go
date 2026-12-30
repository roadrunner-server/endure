package dep

import (
	"errors"
	"reflect"
	"testing"
)

type fooBar interface {
	Foo()
	Bar()
}

type testStruct struct{}

func (ts *testStruct) Foo() {}
func (ts *testStruct) Bar() {}

type plugin struct {
	err error
}

func (p *plugin) F() (*testStruct, error) {
	if p.err != nil {
		return nil, p.err
	}
	return &testStruct{}, nil
}

func (p *plugin) Concrete() *testStruct {
	return &testStruct{}
}

func (p *plugin) Iface() fooBar {
	return &testStruct{}
}

func TestBindAndProvide(t *testing.T) {
	t.Parallel()

	sentinel := errors.New("provider failed")

	cases := []struct {
		name       string
		build      func() *Out
		wantMethod string
		wantErr    error
	}{
		{
			name: "bind method returning concrete",
			build: func() *Out {
				p := &plugin{}
				return Bind((*fooBar)(nil), p.Concrete)
			},
			wantMethod: "Concrete",
		},
		{
			name: "bind method returning interface",
			build: func() *Out {
				p := &plugin{}
				return Bind((*fooBar)(nil), p.Iface)
			},
			wantMethod: "Iface",
		},
		{
			name: "bind method returning concrete and nil error",
			build: func() *Out {
				p := &plugin{}
				return Bind((*fooBar)(nil), p.F)
			},
			wantMethod: "F",
		},
		{
			name: "bind method returning error",
			build: func() *Out {
				p := &plugin{err: sentinel}
				return Bind((*fooBar)(nil), p.F)
			},
			wantMethod: "F",
			wantErr:    sentinel,
		},
		{
			name: "provide generic method returning concrete and error",
			build: func() *Out {
				p := &plugin{}
				return Provide[fooBar](p.F)
			},
			wantMethod: "F",
		},
		{
			name: "bind closure",
			build: func() *Out {
				return Bind((*fooBar)(nil), func() fooBar {
					return &testStruct{}
				})
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			out := tc.build()
			if !out.IsBound() {
				t.Fatal("expected IsBound to return true")
			}
			if out.Type != reflect.TypeFor[fooBar]() {
				t.Fatalf("unexpected type: got %v, want %v", out.Type, reflect.TypeFor[fooBar]())
			}
			if tc.wantMethod != "" && out.Method != tc.wantMethod {
				t.Fatalf("unexpected method: got %q, want %q", out.Method, tc.wantMethod)
			}

			val, err := out.Call()
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("unexpected error: got %v, want %v", err, tc.wantErr)
			}
			if tc.wantErr == nil && !val.IsValid() {
				t.Fatal("expected valid value, got zero reflect.Value")
			}
		})
	}
}

func TestOutCallUnbound(t *testing.T) {
	t.Parallel()

	var nilOut *Out
	if nilOut.IsBound() {
		t.Fatal("expected nil Out not to be bound")
	}
	if _, err := nilOut.Call(); err == nil {
		t.Fatal("expected error for nil Out")
	}

	empty := &Out{}
	if empty.IsBound() {
		t.Fatal("expected empty Out not to be bound")
	}
	if _, err := empty.Call(); err == nil {
		t.Fatal("expected error for unbound Out")
	}
}

func TestBindAndProvidePanics(t *testing.T) {
	t.Parallel()

	var typedNilFn func() *testStruct

	cases := []struct {
		name string
		fn   func()
	}{
		{
			name: "bind typed nil function",
			fn:   func() { _ = Bind((*fooBar)(nil), typedNilFn) },
		},
		{
			name: "provide typed nil function",
			fn:   func() { _ = Provide[fooBar](typedNilFn) },
		},
		{
			name: "bind nil type",
			fn:   func() { _ = Bind(nil, func() *testStruct { return nil }) },
		},
		{
			name: "bind non-pointer type",
			fn:   func() { _ = Bind(testStruct{}, func() *testStruct { return nil }) },
		},
		{
			name: "bind pointer to struct",
			fn:   func() { _ = Bind((*testStruct)(nil), func() *testStruct { return nil }) },
		},
		{
			name: "provide non-interface type",
			fn:   func() { _ = Provide[testStruct](func() *testStruct { return nil }) },
		},
		{
			name: "bind nil method",
			fn:   func() { _ = Bind((*fooBar)(nil), nil) },
		},
		{
			name: "bind non-function method",
			fn:   func() { _ = Bind((*fooBar)(nil), "not-a-func") },
		},
		{
			name: "bind method with arguments",
			fn:   func() { _ = Bind((*fooBar)(nil), func(int) *testStruct { return nil }) },
		},
		{
			name: "bind method with zero returns",
			fn:   func() { _ = Bind((*fooBar)(nil), func() {}) },
		},
		{
			name: "bind method with three returns",
			fn:   func() { _ = Bind((*fooBar)(nil), func() (*testStruct, error, int) { return nil, nil, 0 }) },
		},
		{
			name: "bind method with non-implementing return",
			fn:   func() { _ = Bind((*fooBar)(nil), func() string { return "" }) },
		},
		{
			name: "bind method with non-error second return",
			fn:   func() { _ = Bind((*fooBar)(nil), func() (*testStruct, string) { return nil, "" }) },
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			assertPanics(t, tc.fn)
		})
	}
}
