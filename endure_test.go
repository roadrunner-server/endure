package endure

import (
	"bytes"
	"context"
	stderrors "errors"
	"log/slog"
	"net"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/roadrunner-server/endure/v2/dep"
	"github.com/roadrunner-server/errors"
)

func quietLogger() *slog.Logger {
	return slog.New(slog.DiscardHandler)
}

type noopPlugin struct{}

func (n *noopPlugin) Init() error { return nil }

type nilOutProvider struct{}

func (n *nilOutProvider) Init() error          { return nil }
func (n *nilOutProvider) Provides() []*dep.Out { return []*dep.Out{nil} }

type boundNilTypeOutProvider struct{}

func (m *boundNilTypeOutProvider) Init() error { return nil }
func (m *boundNilTypeOutProvider) Provides() []*dep.Out {
	out := dep.Provide[ifaceA](func() *providedA { return &providedA{} })
	out.Type = nil
	return []*dep.Out{out}
}

type boundNonIfaceOutProvider struct{}

func (m *boundNonIfaceOutProvider) Init() error { return nil }
func (m *boundNonIfaceOutProvider) Provides() []*dep.Out {
	out := dep.Provide[ifaceA](func() *providedA { return &providedA{} })
	out.Type = reflect.TypeFor[int]()
	return []*dep.Out{out}
}

type manualUnboundOutProvider struct{}

func (m *manualUnboundOutProvider) Init() error { return nil }
func (m *manualUnboundOutProvider) Provides() []*dep.Out {
	return []*dep.Out{{Type: reflect.TypeFor[ifaceA]()}}
}

type missingInitPlugin struct{}

type primitiveInitPlugin struct{}

func (p *primitiveInitPlugin) Init(int) error { return nil }

type structInitPlugin struct{}

func (s *structInitPlugin) Init(noopPlugin) error { return nil }

type noReturnInitPlugin struct{}

func (n *noReturnInitPlugin) Init() {}

type twoReturnInitPlugin struct{}

func (t *twoReturnInitPlugin) Init() (int, error) { return 0, nil }

type nonErrorReturnInitPlugin struct{}

func (n *nonErrorReturnInitPlugin) Init() string { return "" }

type nilInCollector struct{}

func (n *nilInCollector) Init() error         { return nil }
func (n *nilInCollector) Collects() []*dep.In { return []*dep.In{nil} }

type manualEmptyInCollector struct{}

func (m *manualEmptyInCollector) Init() error         { return nil }
func (m *manualEmptyInCollector) Collects() []*dep.In { return []*dep.In{{}} }

type manualNonIfaceInCollector struct{}

func (m *manualNonIfaceInCollector) Init() error { return nil }
func (m *manualNonIfaceInCollector) Collects() []*dep.In {
	return []*dep.In{{Type: reflect.TypeFor[int](), Callback: func(any) {}}}
}

type manualNilCallbackCollector struct{}

func (m *manualNilCallbackCollector) Init() error { return nil }
func (m *manualNilCallbackCollector) Collects() []*dep.In {
	return []*dep.In{{Type: reflect.TypeFor[ifaceA](), Callback: nil}}
}

type failingInitPlugin struct{ err error }

func (f *failingInitPlugin) Init() error { return f.err }

func TestRegisterValidation(t *testing.T) {
	t.Parallel()

	var typedNil *noopPlugin

	cases := []struct {
		name    string
		plugin  any
		wantErr bool
	}{
		{name: "nil plugin", plugin: nil, wantErr: true},
		{name: "value struct", plugin: noopPlugin{}, wantErr: true},
		{name: "typed nil pointer", plugin: typedNil, wantErr: true},
		{name: "pointer to int", plugin: new(42), wantErr: true},
		{name: "nil provider entry", plugin: &nilOutProvider{}, wantErr: true},
		{name: "bound provider with nil type", plugin: &boundNilTypeOutProvider{}, wantErr: true},
		{name: "bound provider with non-interface type", plugin: &boundNonIfaceOutProvider{}, wantErr: true},
		{name: "unbound manual provider entry", plugin: &manualUnboundOutProvider{}, wantErr: true},
		{name: "valid plugin pointer", plugin: &noopPlugin{}, wantErr: false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			c := New(nil, WithLogger(quietLogger()))
			err := c.Register(tc.plugin)
			if (err != nil) != tc.wantErr {
				t.Fatalf("Register error = %v, wantErr %v", err, tc.wantErr)
			}
			if tc.wantErr && c.graph.Len() != 0 {
				t.Fatalf("failed Register left %d vertices in graph", c.graph.Len())
			}
		})
	}

	t.Run("duplicate registration logs warning and keeps single plugin", func(t *testing.T) {
		t.Parallel()

		c := New(nil, WithLogger(quietLogger()))
		if err := c.Register(&noopPlugin{}); err != nil {
			t.Fatalf("first Register failed: %v", err)
		}
		if err := c.Register(&noopPlugin{}); err != nil {
			t.Fatalf("second Register failed: %v", err)
		}
		if c.graph.Len() != 1 {
			t.Fatalf("expected 1 vertex, got %d", c.graph.Len())
		}
	})

	t.Run("RegisterAll returns error on invalid plugin", func(t *testing.T) {
		t.Parallel()

		c := New(nil, WithLogger(quietLogger()))
		if err := c.RegisterAll(&noopPlugin{}, noopPlugin{}); err == nil {
			t.Fatal("expected error from RegisterAll")
		}
	})
}

func TestInitValidation(t *testing.T) {
	t.Parallel()

	fatalErr := stderrors.New("fatal init error")

	cases := []struct {
		name   string
		plugin any
	}{
		{name: "empty container", plugin: nil},
		{name: "missing Init", plugin: &missingInitPlugin{}},
		{name: "primitive Init arg", plugin: &primitiveInitPlugin{}},
		{name: "struct Init arg", plugin: &structInitPlugin{}},
		{name: "zero return Init", plugin: &noReturnInitPlugin{}},
		{name: "two return Init", plugin: &twoReturnInitPlugin{}},
		{name: "non-error return Init", plugin: &nonErrorReturnInitPlugin{}},
		{name: "nil collector entry", plugin: &nilInCollector{}},
		{name: "empty manual collector entry", plugin: &manualEmptyInCollector{}},
		{name: "non-interface manual collector entry", plugin: &manualNonIfaceInCollector{}},
		{name: "nil callback manual collector entry", plugin: &manualNilCallbackCollector{}},
		{name: "fatal Init error", plugin: &failingInitPlugin{err: fatalErr}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			c := New(nil, WithLogger(quietLogger()))
			if tc.plugin != nil {
				if err := c.Register(tc.plugin); err != nil {
					t.Fatalf("Register failed: %v", err)
				}
			}

			if err := c.Init(); err == nil {
				t.Fatal("expected Init error")
			}
			if _, err := c.Serve(); err == nil {
				t.Fatal("expected Serve error after failed Init")
			}
			if err := c.Stop(); err == nil {
				t.Fatal("expected Stop error after failed Init")
			}
		})
	}
}

type (
	ifaceA interface{ a() }
	ifaceB interface{ b() }
)

type disabledA struct{}

func (d *disabledA) Init() error { return errors.E(errors.Disabled) }
func (d *disabledA) a()          {}

type backupA struct{ label string }

func (b *backupA) Init() error { return nil }
func (b *backupA) a()          {}

type providedA struct{ label string }

func (p *providedA) a() {}

type providerForA struct{ label string }

func (p *providerForA) Init() error          { return nil }
func (p *providerForA) Provides() []*dep.Out { return []*dep.Out{dep.Provide[ifaceA](p.ProvideA)} }
func (p *providerForA) ProvideA() *providedA { return &providedA{label: p.label} }

type depB struct{ got ifaceA }

func (d *depB) Init(a ifaceA) error { d.got = a; return nil }
func (d *depB) Name() string        { return "depB" }
func (d *depB) b()                  {}

type depC struct{}

func (d *depC) Init(ifaceB) error { return nil }
func (d *depC) Name() string      { return "depC" }

type survivorD struct{}

func (s *survivorD) Init() error { return nil }
func (s *survivorD) Name() string {
	return "survivorD"
}

type collectorOfA struct{ items []ifaceA }

func (c *collectorOfA) Init() error { return nil }
func (c *collectorOfA) Name() string {
	return "collectorOfA"
}
func (c *collectorOfA) Collects() []*dep.In {
	return []*dep.In{
		dep.Collect(func(v ifaceA) {
			c.items = append(c.items, v)
		}),
	}
}

type missingDepRoot struct{}

func (m *missingDepRoot) Init(ifaceA) error { return nil }
func (m *missingDepRoot) b()                {}

type missingDepMid struct{}

func (m *missingDepMid) Init(ifaceB) error { return nil }
func (m *missingDepMid) c()                {}

type ifaceC interface{ c() }

type missingDepLeaf struct{}

func (m *missingDepLeaf) Init(ifaceC) error { return nil }

type fanoutIface interface{ fan() }

type disabledFanoutRoot struct{}

func (d *disabledFanoutRoot) Init() error { return errors.E(errors.Disabled) }
func (d *disabledFanoutRoot) a()          {}
func (d *disabledFanoutRoot) fan()        {}

type fanoutSurvived struct{ got fanoutIface }

func (f *fanoutSurvived) Init(v fanoutIface) error { f.got = v; return nil }
func (f *fanoutSurvived) Name() string             { return "fanoutSurvived" }

type fanoutProvider struct{}

func (f *fanoutProvider) Init() error          { return nil }
func (f *fanoutProvider) Name() string         { return "fanoutProvider" }
func (f *fanoutProvider) Provides() []*dep.Out { return []*dep.Out{dep.Provide[fanoutIface](f.Make)} }
func (f *fanoutProvider) Make() *fanoutImpl    { return &fanoutImpl{} }

type fanoutImpl struct{}

func (f *fanoutImpl) fan() {}

func TestCascadingDisabledBehavior(t *testing.T) {
	t.Parallel()

	t.Run("multi-hop chain disables cleanly while survivor runs", func(t *testing.T) {
		t.Parallel()

		c := New(nil, WithLogger(quietLogger()))
		if err := c.RegisterAll(&disabledA{}, &depB{}, &depC{}, &survivorD{}); err != nil {
			t.Fatalf("RegisterAll failed: %v", err)
		}
		if err := c.Init(); err != nil {
			t.Fatalf("Init failed: %v", err)
		}

		got := c.Plugins()
		want := []string{"survivorD"}
		if !slices.Equal(got, want) {
			t.Fatalf("Plugins() = %v, want %v", got, want)
		}
	})

	t.Run("direct replacement keeps dependent alive", func(t *testing.T) {
		t.Parallel()

		b := &depB{}
		backup := &backupA{label: "backup"}
		c := New(nil, WithLogger(quietLogger()))
		if err := c.RegisterAll(&disabledA{}, backup, b); err != nil {
			t.Fatalf("RegisterAll failed: %v", err)
		}
		if err := c.Init(); err != nil {
			t.Fatalf("Init failed: %v", err)
		}
		if b.got != backup {
			t.Fatalf("expected backupA, got %#v", b.got)
		}
	})

	t.Run("provider replacement keeps dependent alive and injects value", func(t *testing.T) {
		t.Parallel()

		b := &depB{}
		c := New(nil, WithLogger(quietLogger()))
		if err := c.RegisterAll(&disabledA{}, &providerForA{label: "from-provider"}, b); err != nil {
			t.Fatalf("RegisterAll failed: %v", err)
		}
		if err := c.Init(); err != nil {
			t.Fatalf("Init failed: %v", err)
		}
		got, ok := b.got.(*providedA)
		if !ok || got.label != "from-provider" {
			t.Fatalf("expected providedA{from-provider}, got %#v", b.got)
		}
	})

	t.Run("fanout keeps dependent with replacement and disables dependent without", func(t *testing.T) {
		t.Parallel()

		surv := &fanoutSurvived{}
		c := New(nil, WithLogger(quietLogger()))
		if err := c.RegisterAll(&disabledFanoutRoot{}, &depB{}, &fanoutProvider{}, surv); err != nil {
			t.Fatalf("RegisterAll failed: %v", err)
		}
		if err := c.Init(); err != nil {
			t.Fatalf("Init failed: %v", err)
		}
		if surv.got == nil {
			t.Fatal("expected fanoutSurvived to receive provided value")
		}
		got := c.Plugins()
		if slices.Contains(got, "depB") || !slices.Contains(got, "fanoutSurvived") {
			t.Fatalf("unexpected active plugins: %v", got)
		}
	})

	t.Run("missing init dependency cascades at edge resolution", func(t *testing.T) {
		t.Parallel()

		c := New(nil, WithLogger(quietLogger()))
		if err := c.RegisterAll(&missingDepLeaf{}, &missingDepMid{}, &missingDepRoot{}, &survivorD{}); err != nil {
			t.Fatalf("RegisterAll failed: %v", err)
		}
		if err := c.Init(); err != nil {
			t.Fatalf("Init failed: %v", err)
		}
		order := c.graph.TopologicalOrder()
		if len(order) != 1 || order[0].ID() != reflect.TypeFor[*survivorD]() {
			t.Fatalf("TopologicalOrder() = %v, want [*survivorD]", order)
		}
		if got := c.Plugins(); !slices.Equal(got, []string{"survivorD"}) {
			t.Fatalf("Plugins() = %v, want [survivorD]", got)
		}
	})

	t.Run("collector stays active when collected plugin disables", func(t *testing.T) {
		t.Parallel()

		col := &collectorOfA{}
		c := New(nil, WithLogger(quietLogger()))
		if err := c.RegisterAll(&disabledA{}, col); err != nil {
			t.Fatalf("RegisterAll failed: %v", err)
		}
		if err := c.Init(); err != nil {
			t.Fatalf("Init failed: %v", err)
		}
		if len(col.items) != 0 {
			t.Fatalf("expected 0 collected items, got %d", len(col.items))
		}
		if got := c.Plugins(); !slices.Equal(got, []string{"collectorOfA"}) {
			t.Fatalf("Plugins() = %v, want [collectorOfA]", got)
		}
	})
}

type multiProvider struct {
	failErr error
}

func (m *multiProvider) Init() error { return nil }
func (m *multiProvider) Provides() []*dep.Out {
	return []*dep.Out{
		dep.Provide[ifaceA](m.First),
		dep.Provide[ifaceA](m.Second),
	}
}
func (m *multiProvider) First() (*providedA, error) {
	if m.failErr != nil {
		return nil, m.failErr
	}
	return &providedA{label: "first"}, nil
}
func (m *multiProvider) Second() *providedA {
	return &providedA{label: "second"}
}

type nilIfaceProvider struct{}

func (n *nilIfaceProvider) Init() error { return nil }
func (n *nilIfaceProvider) Provides() []*dep.Out {
	return []*dep.Out{dep.Provide[ifaceA](n.ProvideNil)}
}
func (n *nilIfaceProvider) ProvideNil() ifaceA { return nil }

func TestProvidesErrorAndMultipleMethods(t *testing.T) {
	t.Parallel()

	t.Run("distinct provider methods deliver distinct values", func(t *testing.T) {
		t.Parallel()

		col := &collectorOfA{}
		c := New(nil, WithLogger(quietLogger()))
		if err := c.RegisterAll(&multiProvider{}, col); err != nil {
			t.Fatalf("RegisterAll failed: %v", err)
		}
		if err := c.Init(); err != nil {
			t.Fatalf("Init failed: %v", err)
		}

		if len(col.items) != 2 {
			t.Fatalf("expected 2 items, got %d", len(col.items))
		}
		got := []string{col.items[0].(*providedA).label, col.items[1].(*providedA).label}
		if !slices.Equal(got, []string{"first", "second"}) {
			t.Fatalf("unexpected collected labels: %v", got)
		}
	})

	t.Run("provider error fails Init cleanly", func(t *testing.T) {
		t.Parallel()

		sentinel := stderrors.New("provide failed")
		c := New(nil, WithLogger(quietLogger()))
		if err := c.RegisterAll(&multiProvider{failErr: sentinel}, &depB{}); err != nil {
			t.Fatalf("RegisterAll failed: %v", err)
		}
		err := c.Init()
		rrErr, ok := stderrors.AsType[*errors.Error](err)
		if !ok || !stderrors.Is(rrErr.Err, sentinel) {
			t.Fatalf("expected sentinel error wrapped in *errors.Error, got %v", err)
		}
	})

	t.Run("nil interface from provider passes nil to collector without panic", func(t *testing.T) {
		t.Parallel()

		col := &collectorOfA{}
		c := New(nil, WithLogger(quietLogger()))
		if err := c.RegisterAll(&nilIfaceProvider{}, col); err != nil {
			t.Fatalf("RegisterAll failed: %v", err)
		}
		if err := c.Init(); err != nil {
			t.Fatalf("Init failed: %v", err)
		}
		if len(col.items) != 1 || col.items[0] != nil {
			t.Fatalf("expected single nil item, got %#v", col.items)
		}
	})
}

type orderRecorder struct {
	mu    sync.Mutex
	init  []string
	serve []string
}

func (r *orderRecorder) recordInit(name string) {
	r.mu.Lock()
	r.init = append(r.init, name)
	r.mu.Unlock()
}

func (r *orderRecorder) recordServe(name string) {
	r.mu.Lock()
	r.serve = append(r.serve, name)
	r.mu.Unlock()
}

type weightedBase struct {
	rec *orderRecorder
}

func (w *weightedBase) Init() error                { w.rec.recordInit("base"); return nil }
func (w *weightedBase) Serve() chan error          { w.rec.recordServe("base"); return nil }
func (w *weightedBase) Stop(context.Context) error { return nil }
func (w *weightedBase) Weight() uint               { return 1 }
func (w *weightedBase) a()                         {}
func (w *weightedBase) Name() string               { return "base" }

type weightedDep struct {
	rec *orderRecorder
}

func (w *weightedDep) Init(ifaceA) error          { w.rec.recordInit("dep"); return nil }
func (w *weightedDep) Serve() chan error          { w.rec.recordServe("dep"); return nil }
func (w *weightedDep) Stop(context.Context) error { return nil }
func (w *weightedDep) Weight() uint               { return 100 }
func (w *weightedDep) Name() string               { return "dep" }

type rootW1 struct{ rec *orderRecorder }

func (r *rootW1) Init() error                { r.rec.recordInit("w1"); return nil }
func (r *rootW1) Serve() chan error          { r.rec.recordServe("w1"); return nil }
func (r *rootW1) Stop(context.Context) error { return nil }
func (r *rootW1) Weight() uint               { return 1 }

type rootW50 struct{ rec *orderRecorder }

func (r *rootW50) Init() error                { r.rec.recordInit("w50"); return nil }
func (r *rootW50) Serve() chan error          { r.rec.recordServe("w50"); return nil }
func (r *rootW50) Stop(context.Context) error { return nil }
func (r *rootW50) Weight() uint               { return 50 }

type rootW100 struct{ rec *orderRecorder }

func (r *rootW100) Init() error                { r.rec.recordInit("w100"); return nil }
func (r *rootW100) Serve() chan error          { r.rec.recordServe("w100"); return nil }
func (r *rootW100) Stop(context.Context) error { return nil }
func (r *rootW100) Weight() uint               { return 100 }

func TestWeightedInitAndServeOrder(t *testing.T) {
	t.Parallel()

	t.Run("dependency order overrides dependent weight", func(t *testing.T) {
		t.Parallel()

		rec := &orderRecorder{}
		c := New(nil, WithLogger(quietLogger()))
		if err := c.RegisterAll(&weightedDep{rec: rec}, &weightedBase{rec: rec}); err != nil {
			t.Fatalf("RegisterAll failed: %v", err)
		}
		if err := c.Init(); err != nil {
			t.Fatalf("Init failed: %v", err)
		}
		if _, err := c.Serve(); err != nil {
			t.Fatalf("Serve failed: %v", err)
		}
		if err := c.Stop(); err != nil {
			t.Fatalf("Stop failed: %v", err)
		}

		want := []string{"base", "dep"}
		if !slices.Equal(rec.init, want) || !slices.Equal(rec.serve, want) {
			t.Fatalf("got init=%v serve=%v, want %v", rec.init, rec.serve, want)
		}
	})

	t.Run("independent plugins order by weight descending", func(t *testing.T) {
		t.Parallel()

		rec := &orderRecorder{}
		c := New(nil, WithLogger(quietLogger()))
		if err := c.RegisterAll(&rootW1{rec: rec}, &rootW100{rec: rec}, &rootW50{rec: rec}); err != nil {
			t.Fatalf("RegisterAll failed: %v", err)
		}
		if err := c.Init(); err != nil {
			t.Fatalf("Init failed: %v", err)
		}
		if _, err := c.Serve(); err != nil {
			t.Fatalf("Serve failed: %v", err)
		}
		if err := c.Stop(); err != nil {
			t.Fatalf("Stop failed: %v", err)
		}

		want := []string{"w100", "w50", "w1"}
		if !slices.Equal(rec.init, want) || !slices.Equal(rec.serve, want) {
			t.Fatalf("got init=%v serve=%v, want %v", rec.init, rec.serve, want)
		}
	})
}

func TestPluginsLoggingAndVisualize(t *testing.T) {
	t.Parallel()

	t.Run("Plugins uses Named and falls back to type string", func(t *testing.T) {
		t.Parallel()

		c := New(nil, WithLogger(quietLogger()))
		if err := c.RegisterAll(&survivorD{}, &noopPlugin{}); err != nil {
			t.Fatalf("RegisterAll failed: %v", err)
		}
		if err := c.Init(); err != nil {
			t.Fatalf("Init failed: %v", err)
		}

		got := c.Plugins()
		want := []string{"survivorD", "*endure.noopPlugin"}
		if !slices.Equal(got, want) {
			t.Fatalf("Plugins() = %v, want %v", got, want)
		}
	})

	t.Run("logging options and dynamic LevelVar", func(t *testing.T) {
		t.Parallel()

		var buf bytes.Buffer
		custom := slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug}))
		c := New(slog.LevelError, WithLogger(custom), WithLogger(nil), GracefulShutdownTimeout(-time.Second), nil)
		if c.stopTimeout != defaultStopTimeout {
			t.Fatalf("non-positive timeout overwrote default: %v", c.stopTimeout)
		}
		if err := c.Register(&noopPlugin{}); err != nil {
			t.Fatalf("Register failed: %v", err)
		}
		if buf.Len() == 0 {
			t.Fatal("expected custom logger to receive log output")
		}

		ctx := t.Context()
		if !buildLogger(nil).Enabled(ctx, slog.LevelDebug) {
			t.Fatal("expected New(nil) logger to enable debug")
		}
		infoLog := buildLogger(slog.LevelInfo)
		if _, ok := infoLog.Handler().(*slog.JSONHandler); !ok {
			t.Fatalf("expected JSONHandler for info level, got %T", infoLog.Handler())
		}

		var lv slog.LevelVar
		lv.Set(slog.LevelError)
		dynLog := buildLogger(&lv)
		if dynLog.Enabled(ctx, slog.LevelInfo) {
			t.Fatal("expected info disabled before LevelVar update")
		}
		lv.Set(slog.LevelInfo)
		if !dynLog.Enabled(ctx, slog.LevelInfo) {
			t.Fatal("expected info enabled after LevelVar update")
		}
	})

	t.Run("Visualize writes DOT output to dotWriter", func(t *testing.T) {
		t.Parallel()

		var buf bytes.Buffer
		c := New(nil, WithLogger(quietLogger()), Visualize())
		c.dotWriter = &buf
		if err := c.RegisterAll(&backupA{}, &depB{}); err != nil {
			t.Fatalf("RegisterAll failed: %v", err)
		}
		if err := c.Init(); err != nil {
			t.Fatalf("Init failed: %v", err)
		}
		if !strings.Contains(buf.String(), "digraph endure") || !strings.Contains(buf.String(), "\"*endure.backupA\" -> \"*endure.depB\"") {
			t.Fatalf("unexpected DOT output:\n%s", buf.String())
		}
	})
}

type chanService struct {
	serveFn func() chan error
	calls   atomic.Int32
}

func (s *chanService) Init() error                { return nil }
func (s *chanService) Serve() chan error          { s.calls.Add(1); return s.serveFn() }
func (s *chanService) Stop(context.Context) error { return nil }

type immediateErrService struct {
	err error
}

func (s *immediateErrService) Init() error { return nil }
func (s *immediateErrService) Serve() chan error {
	ch := make(chan error, 1)
	ch <- s.err
	return ch
}
func (s *immediateErrService) Stop(context.Context) error { return nil }

func TestServeStopAndPollerLifecycle(t *testing.T) {
	t.Parallel()

	t.Run("rapid errors do not race and Stop closes resultsCh", func(t *testing.T) {
		t.Parallel()

		errCh := make(chan error, 10)
		svc := &chanService{serveFn: func() chan error { return errCh }}
		c := New(nil, WithLogger(quietLogger()))
		if err := c.Register(svc); err != nil {
			t.Fatalf("Register failed: %v", err)
		}
		if err := c.Init(); err != nil {
			t.Fatalf("Init failed: %v", err)
		}

		resCh, err := c.Serve()
		if err != nil {
			t.Fatalf("Serve failed: %v", err)
		}

		// Second Serve is idempotent.
		resCh2, err := c.Serve()
		if err != nil || resCh2 != resCh || svc.calls.Load() != 1 {
			t.Fatalf("unexpected second Serve result: err=%v sameCh=%v calls=%d", err, resCh2 == resCh, svc.calls.Load())
		}

		const sendCount = 5
		for range sendCount {
			errCh <- stderrors.New("runtime error")
		}

		for range sendCount {
			r := <-resCh
			if r == nil || r.Error == nil || r.VertexID != "*endure.chanService" {
				t.Fatalf("unexpected result: %+v", r)
			}
		}

		if err := c.Stop(); err != nil {
			t.Fatalf("Stop failed: %v", err)
		}
		if _, ok := <-resCh; ok {
			t.Fatal("expected resultsCh to be closed after Stop")
		}
	})

	t.Run("Stop called inside resultsCh loop does not deadlock", func(t *testing.T) {
		t.Parallel()

		errCh := make(chan error, 1)
		svc := &chanService{serveFn: func() chan error { return errCh }}
		c := New(nil, WithLogger(quietLogger()))
		if err := c.Register(svc); err != nil {
			t.Fatalf("Register failed: %v", err)
		}
		if err := c.Init(); err != nil {
			t.Fatalf("Init failed: %v", err)
		}

		resCh, err := c.Serve()
		if err != nil {
			t.Fatalf("Serve failed: %v", err)
		}

		errCh <- stderrors.New("trigger stop")
		for range resCh {
			if err := c.Stop(); err != nil {
				t.Fatalf("Stop failed: %v", err)
			}
		}
	})

	t.Run("immediate Serve error cancels prior pollers and allows Stop", func(t *testing.T) {
		t.Parallel()

		openCh := make(chan error, 1)
		first := &chanService{serveFn: func() chan error { return openCh }}
		second := &immediateErrService{err: stderrors.New("boot failed")}

		c := New(nil, WithLogger(quietLogger()))
		if err := c.RegisterAll(first, second); err != nil {
			t.Fatalf("RegisterAll failed: %v", err)
		}
		if err := c.Init(); err != nil {
			t.Fatalf("Init failed: %v", err)
		}
		if _, err := c.Serve(); err == nil {
			t.Fatal("expected Serve error")
		}
		if err := c.Stop(); err != nil {
			t.Fatalf("expected Stop after Serve error to succeed, got %v", err)
		}
	})

	t.Run("closed channel and initial nil error are handled cleanly", func(t *testing.T) {
		t.Parallel()

		closedCh := make(chan error)
		close(closedCh)
		nilThenErrCh := make(chan error, 2)
		nilThenErrCh <- nil
		nilThenErrCh <- stderrors.New("later error")

		closedSvc := &chanService{serveFn: func() chan error { return closedCh }}

		type secondSvc struct {
			chanService
		}
		s2 := &secondSvc{serveFn: func() chan error { return nilThenErrCh }}

		c := New(nil, WithLogger(quietLogger()))
		if err := c.RegisterAll(closedSvc, s2); err != nil {
			t.Fatalf("RegisterAll failed: %v", err)
		}
		if err := c.Init(); err != nil {
			t.Fatalf("Init failed: %v", err)
		}
		resCh, err := c.Serve()
		if err != nil {
			t.Fatalf("Serve failed: %v", err)
		}

		r := <-resCh
		if r == nil || r.Error == nil || r.Error.Error() != "later error" {
			t.Fatalf("unexpected result: %+v", r)
		}
		if err := c.Stop(); err != nil {
			t.Fatalf("Stop failed: %v", err)
		}
	})
}

func TestProfilerServesHTTPAndStops(t *testing.T) {
	t.Parallel()

	t.Run("EnableProfiler starts on Serve and stops on Stop", func(t *testing.T) {
		t.Parallel()

		c := New(nil, WithLogger(quietLogger()), EnableProfiler())
		if c.profilerAddr != defaultProfilerAddr {
			t.Fatalf("profilerAddr = %q, want %q", c.profilerAddr, defaultProfilerAddr)
		}
		if c.profilerSrv != nil {
			t.Fatal("expected profiler to remain stopped after New")
		}

		c.profilerAddr = "127.0.0.1:0"
		if err := c.Register(&noopPlugin{}); err != nil {
			t.Fatalf("Register failed: %v", err)
		}
		if err := c.Init(); err != nil {
			t.Fatalf("Init failed: %v", err)
		}
		if c.profilerSrv != nil {
			t.Fatal("expected profiler to remain stopped after Init")
		}

		if _, err := c.Serve(); err != nil {
			t.Fatalf("Serve failed: %v", err)
		}
		if c.profilerSrv == nil {
			t.Fatal("expected profiler to start during Serve")
		}

		if err := c.Stop(); err != nil {
			t.Fatalf("Stop failed: %v", err)
		}
		if c.profilerSrv != nil {
			t.Fatal("expected profiler to stop during Stop")
		}
	})

	t.Run("EnableProfiler does not start profiler on failed Serve", func(t *testing.T) {
		t.Parallel()

		c := New(nil, WithLogger(quietLogger()), EnableProfiler())
		c.profilerAddr = "127.0.0.1:0"
		defer c.stopProfiler()

		if err := c.Register(&immediateErrService{err: stderrors.New("boom")}); err != nil {
			t.Fatalf("Register failed: %v", err)
		}
		if err := c.Init(); err != nil {
			t.Fatalf("Init failed: %v", err)
		}
		if _, err := c.Serve(); err == nil {
			t.Fatal("expected Serve error")
		}
		if c.profilerSrv != nil {
			t.Fatal("expected profiler to remain stopped on failed Serve")
		}
	})

	t.Run("HTTP endpoint serves 200 OK on ephemeral port", func(t *testing.T) {
		t.Parallel()

		c := New(nil, WithLogger(quietLogger()))
		c.startProfiler("127.0.0.1:0")
		if c.profilerSrv == nil {
			t.Fatal("startProfiler failed")
		}
		defer func() {
			c.stopProfiler()
			if c.profilerSrv != nil {
				t.Fatal("expected profiler server to be nil after stopProfiler")
			}
		}()

		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://"+c.profilerSrv.Addr+"/debug/pprof/", nil)
		if err != nil {
			t.Fatalf("NewRequestWithContext failed: %v", err)
		}
		var client http.Client
		resp, err := client.Do(req)
		if err != nil {
			t.Fatalf("GET /debug/pprof/ failed: %v", err)
		}
		defer func() { _ = resp.Body.Close() }()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("unexpected status code: got %d, want %d", resp.StatusCode, http.StatusOK)
		}
	})

	t.Run("stopProfiler forces Close when Shutdown times out", func(t *testing.T) {
		t.Parallel()

		var lc net.ListenConfig
		ln, err := lc.Listen(t.Context(), "tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatalf("Listen failed: %v", err)
		}

		entered := make(chan struct{})
		release := make(chan struct{})
		defer close(release)

		srv := &http.Server{
			ReadHeaderTimeout: defaultReadHeaderTimeout,
			Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				close(entered)
				<-release
				w.WriteHeader(http.StatusOK)
			}),
		}

		c := New(nil, WithLogger(quietLogger()), GracefulShutdownTimeout(30*time.Millisecond))
		c.profilerSrv = srv
		c.profilerWG.Go(func() {
			_ = srv.Serve(ln)
		})

		reqDone := make(chan error, 1)
		go func() {
			req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://"+ln.Addr().String()+"/", nil)
			if err != nil {
				reqDone <- err
				return
			}
			var client http.Client
			resp, err := client.Do(req)
			if err == nil {
				_ = resp.Body.Close()
			}
			reqDone <- err
		}()

		select {
		case <-entered:
		case err := <-reqDone:
			t.Fatalf("request finished before reaching handler: %v", err)
		case <-time.After(5 * time.Second):
			t.Fatal("timed out waiting for request to reach handler")
		}

		c.stopProfiler()
		if c.profilerSrv != nil {
			t.Fatal("expected profiler server to be nil after stopProfiler")
		}

		select {
		case err := <-reqDone:
			if err == nil {
				t.Fatal("expected active request to terminate when profiler closed")
			}
		case <-time.After(5 * time.Second):
			t.Fatal("timed out waiting for active request to terminate after stopProfiler")
		}
	})
}
