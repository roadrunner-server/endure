package dep

import (
	"errors"
	"fmt"
	"reflect"
	"runtime"
	"strings"
)

// Out declares an interface dependency provided by a plugin method.
type Out struct {
	Type   reflect.Type
	Method string
	call   func() (reflect.Value, error)
}

// IsBound reports whether o has a bound provider function.
func (o *Out) IsBound() bool {
	return o != nil && o.call != nil
}

// Call invokes the bound provider function and returns its value or error.
func (o *Out) Call() (reflect.Value, error) {
	if o == nil || o.call == nil {
		return reflect.Value{}, errors.New("provider function is not bound")
	}

	return o.call()
}

// Bind declares a provider function returning an implementation of the interface pointed to by tp.
// Pass a typed nil interface pointer, for example (*MyInterface)(nil).
func Bind(tp any, method any) *Out {
	t := reflect.TypeOf(tp)
	if t == nil || t.Kind() != reflect.Pointer || t.Elem().Kind() != reflect.Interface {
		panic("type must be a pointer to an interface, for example (*FooBar)(nil)")
	}

	return newOut(t.Elem(), method)
}

// Provide declares a provider function returning an implementation of interface T.
func Provide[T any](method any) *Out {
	t := reflect.TypeFor[T]()
	if t.Kind() != reflect.Interface {
		panic("type parameter must be an interface")
	}

	return newOut(t, method)
}

func newOut(iface reflect.Type, method any) *Out {
	if method == nil {
		panic("provider function cannot be nil")
	}

	r := reflect.TypeOf(method)
	if r.Kind() != reflect.Func {
		panic("provider must be a function")
	}

	fnVal := reflect.ValueOf(method)
	if fnVal.IsNil() {
		panic("provider function cannot be nil")
	}

	if r.NumIn() > 0 {
		panic("provider function must not accept arguments")
	}

	switch r.NumOut() {
	case 1:
		if !r.Out(0).Implements(iface) {
			panic(fmt.Sprintf("provider return type %s does not implement %s", r.Out(0), iface))
		}
	case 2:
		if !r.Out(0).Implements(iface) {
			panic(fmt.Sprintf("provider return type %s does not implement %s", r.Out(0), iface))
		}
		if r.Out(1) != reflect.TypeFor[error]() {
			panic("second return value of provider function must be error")
		}
	default:
		panic("provider function must return (T) or (T, error)")
	}

	call := func() (reflect.Value, error) {
		vals := fnVal.Call(nil)
		if len(vals) == 2 {
			if err, ok := reflect.TypeAssert[error](vals[1]); ok && err != nil {
				return reflect.Value{}, err
			}
		}

		return vals[0], nil
	}

	return &Out{
		Type:   iface,
		Method: funcName(fnVal),
		call:   call,
	}
}

func funcName(fn reflect.Value) string {
	f := runtime.FuncForPC(fn.Pointer())
	if f == nil {
		return ""
	}

	name := f.Name()
	if _, after, ok := strings.CutLast(name, "."); ok {
		name = after
	}

	return strings.TrimSuffix(name, "-fm")
}
