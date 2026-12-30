package registrar

import (
	"cmp"
	"errors"
	"maps"
	"reflect"
	"slices"

	"github.com/roadrunner-server/endure/v2/dep"
)

type provider struct {
	retType reflect.Type
	method  string
	call    func() (reflect.Value, error)
}

type entry struct {
	plugin      any
	pluginType  reflect.Type
	weight      uint
	order       int
	initialized bool
	providers   []*provider
}

// Match represents a plugin or provider method that satisfies a requested interface.
type Match struct {
	Plugin        any
	PluginType    reflect.Type
	Method        string
	Weight        uint
	order         int
	providerIndex int
	provider      *provider
	entry         *entry
}

// Value returns the initialized plugin value or invokes the bound provider method.
func (m Match) Value() (reflect.Value, error) {
	if m.entry == nil || !m.entry.initialized {
		return reflect.Value{}, errors.New("dependency value is not initialized")
	}

	if m.provider == nil {
		return reflect.ValueOf(m.Plugin), nil
	}

	return m.provider.call()
}

// Registrar tracks registered plugins, their provider bindings, and initialization state.
type Registrar struct {
	entries   map[reflect.Type]*entry
	nextOrder int
}

// New creates an empty dependency registrar.
func New() *Registrar {
	return &Registrar{
		entries: make(map[reflect.Type]*entry),
	}
}

// InsertPlugin records a plugin entry with its scheduling weight.
func (r *Registrar) InsertPlugin(pluginType reflect.Type, plugin any, weight uint) {
	if existing, ok := r.entries[pluginType]; ok {
		existing.plugin = plugin
		existing.weight = weight
		return
	}

	r.entries[pluginType] = &entry{
		plugin:     plugin,
		pluginType: pluginType,
		weight:     weight,
		order:      r.nextOrder,
	}
	r.nextOrder++
}

// InsertProvider attaches a provider binding to an existing plugin entry.
func (r *Registrar) InsertProvider(pluginType reflect.Type, out *dep.Out) {
	if out == nil {
		return
	}

	e, ok := r.entries[pluginType]
	if !ok {
		return
	}

	e.providers = append(e.providers, &provider{
		retType: out.Type,
		method:  out.Method,
		call:    out.Call,
	})
}

// MarkInitialized marks the plugin entry as initialized so its values can be resolved.
func (r *Registrar) MarkInitialized(pluginType reflect.Type) {
	if e, ok := r.entries[pluginType]; ok {
		e.initialized = true
	}
}

// Remove deletes a plugin entry from the registrar.
func (r *Registrar) Remove(pluginType reflect.Type) {
	delete(r.entries, pluginType)
}

// Clean removes all entries and resets registration ordering.
func (r *Registrar) Clean() {
	clear(r.entries)
	r.nextOrder = 0
}

// ImplementsExcept returns all matches implementing target except the exclude plugin type.
// Direct plugin implementations take precedence over provider methods on the same plugin.
// Results sort by highest weight first, then by earliest registration order.
func (r *Registrar) ImplementsExcept(target, exclude reflect.Type) []Match {
	var matches []Match

	for e := range maps.Values(r.entries) {
		if e.pluginType == exclude {
			continue
		}

		if e.pluginType.Implements(target) {
			matches = append(matches, Match{
				Plugin:        e.plugin,
				PluginType:    e.pluginType,
				Weight:        e.weight,
				order:         e.order,
				providerIndex: -1,
				entry:         e,
			})
			continue
		}

		for idx, p := range e.providers {
			if p.retType.Implements(target) {
				matches = append(matches, Match{
					Plugin:        e.plugin,
					PluginType:    e.pluginType,
					Method:        p.method,
					Weight:        e.weight,
					order:         e.order,
					providerIndex: idx,
					provider:      p,
					entry:         e,
				})
			}
		}
	}

	slices.SortFunc(matches, func(a, b Match) int {
		if c := cmp.Compare(b.Weight, a.Weight); c != 0 {
			return c
		}
		if c := cmp.Compare(a.order, b.order); c != 0 {
			return c
		}
		return cmp.Compare(a.providerIndex, b.providerIndex)
	})

	return matches
}
