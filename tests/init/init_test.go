package init

import (
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/roadrunner-server/endure/v2"
	"github.com/roadrunner-server/endure/v2/tests/init/plugins/plugin2"
	"github.com/roadrunner-server/endure/v2/tests/init/plugins/plugin3"
	"github.com/roadrunner-server/endure/v2/tests/init/plugins/plugin4"
	"github.com/stretchr/testify/assert"
)

func TestEndure_MainThread_Serve(t *testing.T) {
	c := endure.New(slog.LevelDebug)

	assert.NoError(t, c.Register(&plugin4.Plugin4{}))
	assert.NoError(t, c.Init())

	res, err := c.Serve()
	assert.NoError(t, err)

	wg := &sync.WaitGroup{}

	wg.Add(1)
	go func() {
		for r := range res {
			assert.Error(t, r.Error)
			wg.Done()
		}
	}()
	wg.Wait()
	assert.NoError(t, c.Stop())
}

func TestEndure_MainThread_Init(t *testing.T) {
	c := endure.New(slog.LevelDebug)

	assert.NoError(t, c.Register(&plugin3.Plugin3{}))
	assert.NoError(t, c.Init())

	res, err := c.Serve()
	assert.NoError(t, err)

	wg := &sync.WaitGroup{}

	start := time.Now()
	wg.Add(1)
	go func() {
		for r := range res {
			if r.Error != nil {
				assert.NoError(t, c.Stop())
				wg.Done()
			}
		}
	}()
	wg.Wait()

	// elapsed time should not exceed 11 seconds as configured
	assert.Less(t, time.Since(start), 11*time.Second)
}

func TestEndure_Init(t *testing.T) {
	c := endure.New(slog.LevelDebug)

	assert.NoError(t, c.Register(&plugin2.Plugin2{}))
	assert.Error(t, c.Init())

	_, err := c.Serve()
	assert.Error(t, err)

	assert.Error(t, c.Stop())
}
