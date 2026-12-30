package endure

import (
	"log/slog"
	"reflect"

	"github.com/roadrunner-server/endure/v2/internal/graph"
	"github.com/roadrunner-server/errors"
)

func initArgTypes(t reflect.Type) ([]reflect.Type, error) {
	initMethod, ok := t.MethodByName(InitMethodName)
	if !ok {
		return nil, errors.Errorf("plugin %s must implement Init(...) error", t.String())
	}

	if initMethod.Type.NumOut() != 1 || initMethod.Type.Out(0) != reflect.TypeFor[error]() {
		return nil, errors.Errorf("plugin %s Init method must return only error", t.String())
	}

	argCount := initMethod.Type.NumIn() - 1
	if argCount <= 0 {
		return nil, nil
	}

	args := make([]reflect.Type, argCount)
	for i := range argCount {
		argType := initMethod.Type.In(i + 1)
		if argType.Kind() != reflect.Interface {
			return nil, errors.Errorf("plugin %s Init argument %s must be an interface", t.String(), argType.String())
		}
		args[i] = argType
	}

	return args, nil
}

func (e *Endure) hasAllInitDeps(v *graph.Vertex, argTypes []reflect.Type) bool {
	for _, argType := range argTypes {
		if len(e.registrar.ImplementsExcept(argType, v.ID())) == 0 {
			return false
		}
	}
	return true
}

func (e *Endure) resolveEdges() (map[reflect.Type][]reflect.Type, error) {
	vertices := e.graph.Vertices()
	initArgs := make(map[reflect.Type][]reflect.Type, len(vertices))

	for _, v := range vertices {
		args, err := initArgTypes(v.ID())
		if err != nil {
			return nil, err
		}
		initArgs[v.ID()] = args

		if collector, ok := v.Plugin().(Collector); ok {
			for _, in := range collector.Collects() {
				if in == nil || in.Type == nil || in.Type.Kind() != reflect.Interface || in.Callback == nil {
					return nil, errors.Errorf("plugin %s returned an invalid collector entry", v.ID().String())
				}
			}
		}
	}

	// Prune plugins whose required Init dependencies cannot be satisfied, repeating until stable.
	for {
		removed := false
		for _, v := range vertices {
			if !v.IsActive() {
				continue
			}
			if !e.hasAllInitDeps(v, initArgs[v.ID()]) {
				e.graph.Deactivate(v)
				e.registrar.Remove(v.ID())
				e.log.Debug("plugin disabled, not enough Init dependencies", slog.String("name", v.ID().String()))
				removed = true
			}
		}
		if !removed {
			break
		}
	}

	for _, v := range vertices {
		if !v.IsActive() {
			continue
		}

		for _, argType := range initArgs[v.ID()] {
			for _, m := range e.registrar.ImplementsExcept(argType, v.ID()) {
				e.graph.AddEdge(graph.InitConnection, m.PluginType, v.ID())
				e.log.Debug(
					"init edge found",
					slog.String("src", m.PluginType.String()),
					slog.String("dest", v.ID().String()),
				)
			}
		}

		collector, ok := v.Plugin().(Collector)
		if !ok {
			continue
		}
		for _, in := range collector.Collects() {
			for _, m := range e.registrar.ImplementsExcept(in.Type, v.ID()) {
				e.graph.AddEdge(graph.CollectsConnection, m.PluginType, v.ID())
				e.log.Debug(
					"collects edge found",
					slog.String("method", m.Method),
					slog.String("src", m.PluginType.String()),
					slog.String("dest", v.ID().String()),
				)
			}
		}
	}

	e.graph.TopologicalSort()

	sorted := e.graph.TopologicalOrder()
	inOrder := make(map[*graph.Vertex]struct{}, len(sorted))
	for _, v := range sorted {
		inOrder[v] = struct{}{}
	}

	// Exclude cyclic vertices and their dependents so later phases never resolve against them.
	for _, v := range vertices {
		if !v.IsActive() {
			continue
		}
		if _, ok := inOrder[v]; ok {
			continue
		}
		e.log.Warn("topological sort, plugin disabled", slog.String("plugin", v.ID().String()))
		e.graph.Deactivate(v)
		e.registrar.Remove(v.ID())
	}

	return initArgs, nil
}
