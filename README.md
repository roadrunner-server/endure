# Endure
<p align="center">
<a href="https://roadrunner.dev" target="_blank">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="https://github.com/roadrunner-server/.github/assets/8040338/e6bde856-4ec6-4a52-bd5b-bfe78736c1ff">
    <img align="center" src="https://github.com/roadrunner-server/.github/assets/8040338/040fb694-1dd3-4865-9d29-8e0748c2c8b8">
  </picture>
</a>
</p>
<p align="center">
 <a href="https://pkg.go.dev/github.com/roadrunner-server/endure/v2?tab=doc"><img src="https://godoc.org/github.com/roadrunner-server/endure/v2?status.svg"></a>
 <a href="https://github.com/roadrunner-server/endure/actions"><img src="https://github.com/roadrunner-server/endure/workflows/Linux/badge.svg" alt=""></a>
 <a href="https://github.com/roadrunner-server/endure/actions"><img src="https://github.com/roadrunner-server/endure/workflows/macOS/badge.svg" alt=""></a>
 <a href="https://github.com/roadrunner-server/endure/actions"><img src="https://github.com/roadrunner-server/endure/workflows/Windows/badge.svg" alt=""></a>
 <a href="https://github.com/roadrunner-server/endure/actions"><img src="https://github.com/roadrunner-server/endure/workflows/Linters/badge.svg" alt=""></a>
 <a href="https://codecov.io/gh/roadrunner-server/endure"><img src="https://codecov.io/gh/roadrunner-server/endure/branch/master/graph/badge.svg?token=itNaiZ6ALN"/></a>
 <a href="https://discord.gg/spiralphp"><img src="https://img.shields.io/badge/discord-chat-magenta.svg"></a>
</p>

RoadRunner is an open-source (MIT licensed) high-performance PHP application server, load balancer, and process manager.

Endure is an open-source (MIT licensed) Go plugin container with Inversion of Control (IoC).

## Features

- Resolves interface dependencies across plugins.
- Sorts plugins topologically to initialize and serve dependencies first, and stops them in reverse dependency order.
- Uses plugin weights as a tie-breaker among ready plugins in topological order.
- Supports collector callbacks for middleware and extension plugins.
- Reports asynchronous runtime errors from `Serve` through a result channel.

## Installation

```sh
go get -u github.com/roadrunner-server/endure/v2
```

## Quick Start

Create a container with a `log/slog` level and optional configuration functions.

```go
container := endure.New(slog.LevelDebug, endure.Visualize())
```

Register pointers to plugin structs with `Register` or `RegisterAll`. Registration order does not change dependency order.

```go
err := container.RegisterAll(
	&httpPlugin{},
	&dbPlugin{},
	&loggerPlugin{},
)
if err != nil {
	panic(err)
}
```

Initialize and start the container.

```go
if err := container.Init(); err != nil {
	panic(err)
}

errCh, err := container.Serve()
if err != nil {
	panic(err)
}
```

Read runtime errors from `errCh`, then stop the container.

```go
for e := range errCh {
	println(e.VertexID, e.Error.Error())
	if err := container.Stop(); err != nil {
		panic(err)
	}
	break
}
```

## Plugin Interfaces

Every plugin must implement `Init(...) error`. All other interfaces are optional.

```go
package sample

import (
	"context"

	"github.com/roadrunner-server/endure/v2/dep"
)

type Service interface {
	Serve() chan error
	Stop(context.Context) error
}

type Named interface {
	Name() string
}

type Weighted interface {
	Weight() uint
}

type Provider interface {
	Provides() []*dep.Out
}

type Collector interface {
	Collects() []*dep.In
}
```

- `Init(...) error` (required): receives interface dependencies implemented or provided by other registered plugins.
- `Service` (optional): starts the plugin in `Serve` and stops it before the context deadline in `Stop`.
- `Named` (optional): returns a user-friendly name used by `Plugins()`.
- `Weighted` (optional): returns a priority weight used to break ties among ready vertices in topological order.
- `Provider` (optional): exposes extra interface dependencies via `dep.Bind` or generic `dep.Provide[T]`.
- `Collector` (optional): accepts matching interface dependencies via `dep.Fits` or generic `dep.Collect[T]`.

## Provider and Collector Helpers

Use `dep.Provide[T]` and `dep.Collect[T]` for typed bindings, or `dep.Bind` and `dep.Fits` for compatibility with older callers.

```go
func (l *Logger) Provides() []*dep.Out {
	return []*dep.Out{
		dep.Provide[SuperLogger](l.LoggerInstance),
	}
}

func (s *Server) Collects() []*dep.In {
	return []*dep.In{
		dep.Collect(func(m Middleware) {
			s.middlewares = append(s.middlewares, m)
		}),
	}
}
```

## Options

- `GracefulShutdownTimeout(d time.Duration)`: sets the per-plugin shutdown timeout used during `Stop`. Non-positive values are ignored.
- `Visualize()`: writes the resolved dependency graph in Graphviz DOT format to `stderr` during `Init`.
- `WithLogger(log *slog.Logger)`: sets a custom `slog.Logger`. A nil logger is ignored.
- `EnableProfiler()`: starts a `net/http/pprof` server on `0.0.0.0:6061` during `Serve` until `Stop` is called.

See [examples/sample_1](examples/sample_1) for a complete runnable example.
