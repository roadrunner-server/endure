package dep

import (
	"reflect"
	"testing"
)

type barBaz interface {
	Bar()
}

type barBazImpl struct{}

func (b *barBazImpl) Bar() {}

func TestFitsAndCollect(t *testing.T) {
	t.Parallel()

	t.Run("fits invokes callback with value", func(t *testing.T) {
		t.Parallel()

		var got any
		in := Fits(func(p any) {
			got = p
		}, (*barBaz)(nil))

		if in.Type != reflect.TypeFor[barBaz]() {
			t.Fatalf("unexpected type: got %v, want %v", in.Type, reflect.TypeFor[barBaz]())
		}

		impl := &barBazImpl{}
		in.Callback(impl)
		if got != impl {
			t.Fatalf("unexpected callback value: got %v, want %v", got, impl)
		}
	})

	t.Run("collect invokes typed callback", func(t *testing.T) {
		t.Parallel()

		var got barBaz
		in := Collect(func(v barBaz) {
			got = v
		})

		if in.Type != reflect.TypeFor[barBaz]() {
			t.Fatalf("unexpected type: got %v, want %v", in.Type, reflect.TypeFor[barBaz]())
		}

		impl := &barBazImpl{}
		in.Callback(impl)
		if got != impl {
			t.Fatalf("unexpected callback value: got %v, want %v", got, impl)
		}
	})

	t.Run("collect passes nil interface without panic", func(t *testing.T) {
		t.Parallel()

		var got barBaz = &barBazImpl{}
		in := Collect(func(v barBaz) {
			got = v
		})

		in.Callback(nil)
		if got != nil {
			t.Fatalf("expected nil value, got %v", got)
		}
	})
}

func TestFitsAndCollectPanics(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		fn   func()
	}{
		{
			name: "fits nil callback",
			fn:   func() { _ = Fits(nil, (*barBaz)(nil)) },
		},
		{
			name: "fits nil type",
			fn:   func() { _ = Fits(func(any) {}, nil) },
		},
		{
			name: "fits non-pointer type",
			fn:   func() { _ = Fits(func(any) {}, barBazImpl{}) },
		},
		{
			name: "fits pointer to struct",
			fn:   func() { _ = Fits(func(any) {}, (*barBazImpl)(nil)) },
		},
		{
			name: "collect nil callback",
			fn:   func() { _ = Collect[barBaz](nil) },
		},
		{
			name: "collect non-interface type",
			fn:   func() { _ = Collect(func(barBazImpl) {}) },
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			assertPanics(t, tc.fn)
		})
	}
}

func assertPanics(t *testing.T, fn func()) {
	t.Helper()

	defer func() {
		if r := recover(); r == nil {
			t.Fatal("expected panic, got none")
		}
	}()

	fn()
}
