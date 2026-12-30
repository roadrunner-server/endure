package endure

import (
	"context"

	"github.com/roadrunner-server/endure/v2/dep"
)

const (
	// InitMethodName is the required initialization method name for plugins.
	InitMethodName = "Init"
	// ServeMethodName is the Serve method name for Service plugins.
	ServeMethodName = "Serve"
	// StopMethodName is the Stop method name for Service plugins.
	StopMethodName = "Stop"
)

// Result contains an asynchronous Serve error reported by a plugin vertex.
type Result struct {
	Error    error
	VertexID string
}

type (
	// Service defines optional start and stop lifecycle methods for a plugin.
	Service interface {
		// Serve starts the plugin and returns a channel for runtime errors.
		Serve() chan error
		// Stop stops the plugin before ctx expires.
		Stop(context.Context) error
	}

	// Named provides an optional user-friendly plugin name.
	Named interface {
		// Name returns the user-friendly name of the plugin.
		Name() string
	}

	// Provider declares service edges provided by plugin methods.
	Provider interface {
		// Provides returns provider bindings exposed to other plugins.
		Provides() []*dep.Out
	}

	// Weighted assigns a scheduling weight used as a tie-breaker in topological order.
	Weighted interface {
		Weight() uint
	}

	// Collector declares interface dependencies received through callbacks.
	Collector interface {
		// Collects returns collector callbacks matched against registered plugins.
		Collects() []*dep.In
	}
)
