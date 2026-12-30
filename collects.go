package endure

import (
	"github.com/roadrunner-server/errors"
)

func (e *Endure) collects() error {
	const op = errors.Op("endure_collects")
	vertices := e.graph.TopologicalOrder()

	for _, v := range vertices {
		if !v.IsActive() {
			continue
		}

		collector, ok := v.Plugin().(Collector)
		if !ok {
			continue
		}

		for _, in := range collector.Collects() {
			matches := e.registrar.ImplementsExcept(in.Type, v.ID())
			for _, m := range matches {
				val, err := m.Value()
				if err != nil {
					return errors.E(op, err)
				}
				in.Callback(val.Interface())
			}
		}
	}

	return nil
}
