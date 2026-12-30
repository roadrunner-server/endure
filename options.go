package endure

import (
	"log/slog"
	"time"
)

const defaultProfilerAddr = "0.0.0.0:6061"

// GracefulShutdownTimeout sets the per-plugin timeout used during Stop.
// Non-positive durations are ignored.
func GracefulShutdownTimeout(to time.Duration) Options {
	return func(endure *Endure) {
		if to > 0 {
			endure.stopTimeout = to
		}
	}
}

// Visualize writes the resolved dependency graph in Graphviz DOT format to stderr during Init.
func Visualize() Options {
	return func(endure *Endure) {
		endure.visualize = true
	}
}

// EnableProfiler starts a net/http/pprof server on 0.0.0.0:6061 during Serve until Stop is called.
func EnableProfiler() Options {
	return func(endure *Endure) {
		endure.profilerAddr = defaultProfilerAddr
	}
}

// WithLogger sets a custom slog.Logger for the container.
// A nil logger is ignored.
func WithLogger(log *slog.Logger) Options {
	return func(endure *Endure) {
		if log != nil {
			endure.log = log
		}
	}
}
