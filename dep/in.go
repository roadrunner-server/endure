package dep

import (
	"reflect"
)

// In declares an interface dependency collected by a plugin callback.
type In struct {
	Type     reflect.Type
	Callback func(any)
}

// Fits declares a collector callback for the interface type pointed to by tp.
// Pass a typed nil interface pointer, for example (*MyInterface)(nil).
func Fits(callback func(p any), tp any) *In {
	if callback == nil {
		panic("callback function cannot be nil")
	}

	t := reflect.TypeOf(tp)
	if t == nil || t.Kind() != reflect.Pointer || t.Elem().Kind() != reflect.Interface {
		panic("type must be a pointer to an interface, for example (*FooBar)(nil)")
	}

	return &In{
		Type:     t.Elem(),
		Callback: callback,
	}
}

// Collect declares a typed collector callback for interface T.
func Collect[T any](callback func(T)) *In {
	if callback == nil {
		panic("callback function cannot be nil")
	}

	t := reflect.TypeFor[T]()
	if t.Kind() != reflect.Interface {
		panic("type parameter must be an interface")
	}

	return &In{
		Type: t,
		Callback: func(p any) {
			if p == nil {
				var zero T
				callback(zero)
				return
			}
			callback(p.(T))
		},
	}
}
