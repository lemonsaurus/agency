package session

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/lemonsaurus/agency/internal/tmux"
)

// Concurrent requesters share one list-panes; a requester the list lacks
// refreshes it at most every pidsRetry; forget makes the next one reload.
func TestPidCacheSharesOneListPanes(t *testing.T) {
	var calls atomic.Int32
	panes := []tmux.PaneInfo{{ID: "%1", PID: 100}}
	c := &pidCache{list: func(context.Context) ([]tmux.PaneInfo, error) {
		calls.Add(1)
		time.Sleep(20 * time.Millisecond)
		return panes, nil
	}}
	ctx := context.Background()
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, id, err := c.find(ctx, map[int]bool{100: true}); err != nil || id != "%1" {
				t.Errorf("find = %q, %v", id, err)
			}
		}()
	}
	wg.Wait()
	if n := calls.Load(); n != 1 {
		t.Fatalf("list-panes ran %d times for 20 requesters", n)
	}
	panes = append(panes, tmux.PaneInfo{ID: "%2", PID: 200})
	if _, id, _ := c.find(ctx, map[int]bool{200: true}); id != "" || calls.Load() != 1 {
		t.Fatalf("a fresh list was reloaded at once: %q, %d calls", id, calls.Load())
	}
	time.Sleep(pidsRetry)
	if _, id, _ := c.find(ctx, map[int]bool{200: true}); id != "%2" || calls.Load() != 2 {
		t.Fatalf("a missing requester did not reload: %q, %d calls", id, calls.Load())
	}
	c.forget()
	if _, _, _ = c.find(ctx, map[int]bool{100: true}); calls.Load() != 3 {
		t.Fatalf("forget did not reload: %d calls", calls.Load())
	}
}
