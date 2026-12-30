package endure

import (
	"context"
	stderrors "errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/pprof"
	"os"
	"reflect"
	"sync"
	"time"

	"github.com/roadrunner-server/endure/v2/dep"
	"github.com/roadrunner-server/endure/v2/internal/graph"
	"github.com/roadrunner-server/endure/v2/internal/registrar"
	"github.com/roadrunner-server/errors"
)

const (
	defaultStopTimeout         = 30 * time.Second
	defaultProfilerStopTimeout = 5 * time.Second
	defaultReadHeaderTimeout   = 5 * time.Minute
)

// Endure manages plugin registration, dependency resolution, initialization, serving, and shutdown.
type Endure struct {
	mu          sync.RWMutex
	registrar   *registrar.Registrar
	graph       *graph.Graph
	log         *slog.Logger
	stopTimeout time.Duration

	profilerAddr string
	profilerSrv  *http.Server
	profilerWG   sync.WaitGroup

	visualize bool
	dotWriter io.Writer

	serving       bool
	pollCancel    context.CancelFunc
	pollWG        sync.WaitGroup
	userResultsCh chan *Result
}

// Options configures an Endure container during New.
type Options func(endure *Endure)

// New returns an empty Endure container configured with level and options.
func New(level slog.Leveler, options ...Options) *Endure {
	c := &Endure{
		registrar:   registrar.New(),
		graph:       graph.New(),
		stopTimeout: defaultStopTimeout,
		log:         buildLogger(level),
		dotWriter:   os.Stderr,
	}

	for _, option := range options {
		if option != nil {
			option(c)
		}
	}

	return c
}

func buildLogger(level slog.Leveler) *slog.Logger {
	if level == nil {
		level = slog.LevelDebug
	}

	opts := &slog.HandlerOptions{Level: level}
	var handler slog.Handler
	if level.Level() <= slog.LevelDebug {
		handler = slog.NewTextHandler(os.Stderr, opts)
	} else {
		handler = slog.NewJSONHandler(os.Stderr, opts)
	}

	return slog.New(handler).With(slog.String("logger", "endure"))
}

// Register adds a plugin pointer to the container without calling its lifecycle methods.
func (e *Endure) Register(vertex any) error {
	const op = errors.Op("endure_register")
	e.mu.Lock()
	defer e.mu.Unlock()

	if vertex == nil {
		return errors.E(op, errors.Register, errors.Str("plugin cannot be nil"))
	}

	t := reflect.TypeOf(vertex)
	if t.Kind() != reflect.Pointer || t.Elem().Kind() != reflect.Struct {
		return errors.E(op, errors.Register, errors.Str("you must pass a pointer to a struct"))
	}

	if reflect.ValueOf(vertex).IsNil() {
		return errors.E(op, errors.Register, errors.Str("plugin pointer cannot be nil"))
	}

	if e.graph.HasVertex(t) {
		e.log.Warn("already registered", slog.String("plugin", t.String()))
		return nil
	}

	var providerOuts []*dep.Out
	if val, ok := vertex.(Provider); ok {
		outDeps := val.Provides()
		providerOuts = make([]*dep.Out, 0, len(outDeps))
		for _, out := range outDeps {
			if out == nil || out.Type == nil || out.Type.Kind() != reflect.Interface {
				return errors.E(op, errors.Providers, errors.Errorf("plugin %s returned an invalid provider entry", t.String()))
			}
			providerOuts = append(providerOuts, out)
		}
	}

	weight := uint(1)
	if val, ok := vertex.(Weighted); ok {
		weight = val.Weight()
		e.log.Debug(
			"weight added",
			slog.String("type", t.Elem().String()),
			slog.String("kind", t.Elem().Kind().String()),
			slog.Uint64("value", uint64(weight)),
		)
	}

	e.graph.AddVertex(t, vertex, weight)
	e.registrar.InsertPlugin(t, vertex, weight)

	e.log.Debug(
		"type registered",
		slog.String("type", t.Elem().String()),
		slog.String("kind", t.Elem().Kind().String()),
		slog.String("method", "plugin"),
	)

	for _, out := range providerOuts {
		e.registrar.InsertProvider(t, out)
		e.log.Debug(
			"provided type registered",
			slog.String("type", out.Type.String()),
			slog.String("kind", out.Type.Kind().String()),
			slog.String("method", out.Method),
		)
	}

	return nil
}

// RegisterAll registers one or more plugins in the container.
func (e *Endure) RegisterAll(plugins ...any) error {
	const op = errors.Op("endure_register_all")
	for _, plugin := range plugins {
		if err := e.Register(plugin); err != nil {
			return errors.E(op, err)
		}
	}

	return nil
}

// Init resolves dependencies, sorts the graph, initializes active plugins, and runs collectors.
func (e *Endure) Init() error {
	const op = errors.Op("endure_initialize")
	e.mu.Lock()
	defer e.mu.Unlock()

	if e.graph.Len() == 0 {
		return errors.E(op, errors.Str("no plugins registered"))
	}

	initArgs, err := e.resolveEdges()
	if err != nil {
		e.clean()
		return errors.E(op, errors.Init, err)
	}

	if e.visualize {
		if err := e.graph.WriteDot(e.dotWriter); err != nil {
			e.log.Error("failed to write graph visualization", slog.Any("error", err))
		}
	}

	if err := e.init(initArgs); err != nil {
		e.clean()
		return err
	}

	if err := e.collects(); err != nil {
		e.clean()
		return err
	}

	return nil
}

// Serve starts all active Service plugins in topological order.
// Repeated calls while serving return the existing result channel.
func (e *Endure) Serve() (<-chan *Result, error) {
	e.mu.Lock()
	defer e.mu.Unlock()

	if e.serving {
		return e.userResultsCh, nil
	}

	e.log.Debug("preparing to serve")

	resCh, err := e.serve()
	if err != nil {
		return nil, err
	}

	if e.profilerAddr != "" && e.profilerSrv == nil {
		e.startProfiler(e.profilerAddr)
	}

	e.log.Debug("serving")

	return resCh, nil
}

// Stop stops the profiler, error pollers, and all active Service plugins in reverse dependency order.
func (e *Endure) Stop() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	defer e.stopProfiler()

	e.stopPollers()

	if e.graph.Len() == 0 {
		return errors.E(errors.Str("no plugins registered"))
	}

	e.log.Debug("calling stop")

	return e.stop()
}

// Plugins returns the names of active plugins in topological order.
func (e *Endure) Plugins() []string {
	e.mu.RLock()
	defer e.mu.RUnlock()

	vertices := e.graph.TopologicalOrder()
	plugins := make([]string, 0, len(vertices))

	for _, v := range vertices {
		if !v.IsActive() {
			continue
		}

		if val, ok := v.Plugin().(Named); ok {
			plugins = append(plugins, val.Name())
			continue
		}

		plugins = append(plugins, v.ID().String())
	}

	return plugins
}

func (e *Endure) clean() {
	e.stopProfiler()
	e.graph.Clean()
	e.registrar.Clean()
}

func (e *Endure) startProfiler(addr string) string {
	var lc net.ListenConfig
	ln, err := lc.Listen(context.Background(), "tcp", addr)
	if err != nil {
		e.log.Error("failed to start profiler listener", slog.String("addr", addr), slog.Any("error", err))
		return ""
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/debug/pprof/", pprof.Index)
	mux.HandleFunc("/debug/pprof/cmdline", pprof.Cmdline)
	mux.HandleFunc("/debug/pprof/profile", pprof.Profile)
	mux.HandleFunc("/debug/pprof/symbol", pprof.Symbol)
	mux.HandleFunc("/debug/pprof/trace", pprof.Trace)

	srv := &http.Server{
		ReadHeaderTimeout: defaultReadHeaderTimeout,
		Handler:           mux,
	}
	e.profilerSrv = srv

	e.profilerWG.Go(func() {
		if err := srv.Serve(ln); err != nil && !stderrors.Is(err, http.ErrServerClosed) {
			e.log.Error("profiler server failed", slog.Any("error", err))
		}
	})

	return ln.Addr().String()
}

func (e *Endure) stopProfiler() {
	if e.profilerSrv == nil {
		return
	}

	timeout := min(e.stopTimeout, defaultProfilerStopTimeout)
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	if err := e.profilerSrv.Shutdown(ctx); err != nil {
		e.log.Error("failed to stop profiler server", slog.Any("error", err))
		_ = e.profilerSrv.Close()
	}
	e.profilerWG.Wait()
	e.profilerSrv = nil
}
