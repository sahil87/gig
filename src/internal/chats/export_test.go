package chats

import (
	"sync"
	"testing"
)

// TestEnsureExportDirConcurrentFirstUse models two exporters racing to create
// the same chain on first use: one wins each Mkdir, the rest must re-inspect
// what the winner created instead of failing.
func TestEnsureExportDirConcurrentFirstUse(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir())

	const n = 16
	start := make(chan struct{})
	errs := make(chan error, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			_, err := ensureExportDir("opencode")
			errs <- err
		}()
	}
	close(start)
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Errorf("concurrent first use failed: %v", err)
		}
	}
}
