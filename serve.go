package endure

import (
	"context"
	"log/slog"

	"github.com/roadrunner-server/errors"
)

func (e *Endure) serve() (<-chan *Result, error) {
	vertices := e.graph.TopologicalOrder()
	if len(vertices) == 0 {
		return nil, errors.E(errors.Str("error occurred, nothing to run"))
	}

	pollCtx, pollCancel := context.WithCancel(context.Background())
	resultsCh := make(chan *Result)

	for _, v := range vertices {
		if !v.IsActive() {
			continue
		}

		svc, ok := v.Plugin().(Service)
		if !ok {
			continue
		}

		vertexID := v.ID().String()
		e.log.Debug("calling serve method", slog.String("plugin", vertexID))

		errCh := svc.Serve()
		if errCh == nil {
			continue
		}

		select {
		case err, ok := <-errCh:
			if !ok {
				continue
			}
			if err != nil {
				pollCancel()
				e.pollWG.Wait()
				return nil, errors.E(
					errors.FunctionCall,
					errors.Errorf("serve error from the plugin %s stopping execution, error: %v", vertexID, err),
				)
			}
			e.poll(pollCtx, vertexID, errCh, resultsCh)
		default:
			e.poll(pollCtx, vertexID, errCh, resultsCh)
		}
	}

	e.pollCancel = pollCancel
	e.userResultsCh = resultsCh
	e.serving = true

	return resultsCh, nil
}

func (e *Endure) poll(ctx context.Context, vertexID string, errCh <-chan error, resultsCh chan<- *Result) {
	e.pollWG.Go(func() {
		for {
			select {
			case <-ctx.Done():
				return
			case err, ok := <-errCh:
				if !ok {
					return
				}
				if err == nil {
					continue
				}
				e.log.Error("plugin returned an error from the Serve method", slog.Any("error", err), slog.String("plugin", vertexID))
				select {
				case resultsCh <- &Result{
					Error:    err,
					VertexID: vertexID,
				}:
				case <-ctx.Done():
					return
				}
			}
		}
	})
}

func (e *Endure) stopPollers() {
	if e.pollCancel != nil {
		e.pollCancel()
		e.pollWG.Wait()
		e.pollCancel = nil
	}

	if e.userResultsCh != nil {
		close(e.userResultsCh)
		e.userResultsCh = nil
	}

	e.serving = false
}
