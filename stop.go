package endure

import (
	"context"
	stderrors "errors"
	"log/slog"
	"slices"
	"sync"
	"sync/atomic"

	"github.com/roadrunner-server/endure/v2/internal/graph"
	"github.com/roadrunner-server/errors"
)

func (e *Endure) stop() error {
	vertices := e.graph.TopologicalOrder()
	if len(vertices) == 0 {
		return errors.E(errors.Str("error occurred, nothing to run"))
	}

	active := make([]*graph.Vertex, 0, len(vertices))
	activeSet := make(map[*graph.Vertex]struct{}, len(vertices))
	for _, v := range vertices {
		if !v.IsActive() {
			continue
		}
		active = append(active, v)
		activeSet[v] = struct{}{}
	}

	if len(active) == 0 {
		return nil
	}

	remaining := make(map[*graph.Vertex]*atomic.Int32, len(active))
	providers := make(map[*graph.Vertex][]*graph.Vertex, len(active))
	roots := make([]*graph.Vertex, 0, len(active))
	for _, u := range active {
		var deps int32
		for _, dest := range e.graph.ActiveDependents(u) {
			if _, ok := activeSet[dest]; !ok {
				continue
			}
			deps++
			providers[dest] = append(providers[dest], u)
		}
		if deps == 0 {
			roots = append(roots, u)
		}
		cnt := &atomic.Int32{}
		cnt.Store(deps)
		remaining[u] = cnt
	}

	var (
		mu   sync.Mutex
		errs []error
		wg   sync.WaitGroup
	)

	var stopVertex func(v *graph.Vertex)
	stopVertex = func(v *graph.Vertex) {
		if svc, ok := v.Plugin().(Service); ok {
			e.log.Debug("calling stop function", slog.String("plugin", v.ID().String()))

			ctx, cancel := context.WithTimeout(context.Background(), e.stopTimeout)
			err := svc.Stop(ctx)
			cancel()

			if err != nil {
				e.log.Error("failed to stop the plugin", slog.String("name", v.ID().String()), slog.Any("error", err))
				mu.Lock()
				errs = append(errs, err)
				mu.Unlock()
			}
		}

		for _, provider := range providers[v] {
			if remaining[provider].Add(-1) == 0 {
				wg.Go(func() {
					stopVertex(provider)
				})
			}
		}
	}

	for _, v := range slices.Backward(roots) {
		wg.Go(func() {
			stopVertex(v)
		})
	}

	wg.Wait()

	return stderrors.Join(errs...)
}
