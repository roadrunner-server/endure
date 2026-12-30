package endure

import (
	"log/slog"
	"reflect"

	"github.com/roadrunner-server/endure/v2/internal/graph"
	"github.com/roadrunner-server/errors"
)

func (e *Endure) init(initArgs map[reflect.Type][]reflect.Type) error {
	const op = errors.Op("endure_initialize")
	vertices := e.graph.TopologicalOrder()
	if len(vertices) == 0 {
		return errors.E(op, errors.Str("error occurred, nothing to run"))
	}

vertexLoop:
	for _, v := range vertices {
		if !v.IsActive() {
			continue
		}

		args := initArgs[v.ID()]
		inVals := make([]reflect.Value, 1, 1+len(args))
		inVals[0] = reflect.ValueOf(v.Plugin())

		for _, argType := range args {
			matches := e.registrar.ImplementsExcept(argType, v.ID())
			if len(matches) == 0 {
				e.disableVertex(v, initArgs)
				continue vertexLoop
			}

			val, err := matches[0].Value()
			if err != nil {
				return errors.E(op, err)
			}
			inVals = append(inVals, val)
		}

		initMethod, _ := v.ID().MethodByName(InitMethodName)
		ret := initMethod.Func.Call(inVals)
		if err, ok := reflect.TypeAssert[error](ret[0]); ok && err != nil {
			if errors.Is(errors.Disabled, err) {
				e.log.Debug("plugin disabled", slog.String("name", v.ID().String()))
				e.disableVertex(v, initArgs)
				continue vertexLoop
			}

			return err
		}

		e.registrar.MarkInitialized(v.ID())
	}

	for _, v := range vertices {
		if v.IsActive() {
			return nil
		}
	}

	return errors.E(op, errors.Str("all plugins are disabled, nothing to serve"))
}

func (e *Endure) disableVertex(root *graph.Vertex, initArgs map[reflect.Type][]reflect.Type) {
	queue := []*graph.Vertex{root}

	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]

		if !cur.IsActive() {
			continue
		}

		e.graph.Deactivate(cur)
		e.registrar.Remove(cur.ID())
		if cur != root {
			e.log.Debug("destination plugin disabled because dependency was disabled", slog.String("name", cur.ID().String()))
		}

		for _, dep := range e.graph.ActiveInitDependents(cur) {
			if !e.hasAllInitDeps(dep, initArgs[dep.ID()]) {
				queue = append(queue, dep)
			}
		}
	}
}
