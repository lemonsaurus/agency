package session

import (
	"context"
	"sync"
	"time"

	"github.com/lemonsaurus/agency/internal/tmux"
)

const (
	// pidsFresh is how long the pane list answers every requester. Pi polls
	// whoami and label from every pane; each lookup used to fork a tmux
	// client running list-panes -a.
	pidsFresh = 2 * time.Second
	// pidsRetry is how soon a requester the list does not hold may refresh
	// it: a pane started a moment ago.
	pidsRetry = 250 * time.Millisecond
)

// pidCache is the server's pane pids, shared by concurrent requesters and
// refreshed by one of them at a time.
type pidCache struct {
	list func(ctx context.Context) ([]tmux.PaneInfo, error)

	mu    sync.Mutex
	load  sync.Mutex
	panes []tmux.PaneInfo
	at    time.Time
}

// find returns the pane list and the pane in lineage, refreshing the list
// when it is stale or, not too often, when it lacks the requester.
func (c *pidCache) find(ctx context.Context, lineage map[int]bool) ([]tmux.PaneInfo, string, error) {
	panes, err := c.get(ctx, pidsFresh)
	if err != nil {
		return nil, "", err
	}
	if id := paneIn(panes, lineage); id != "" {
		return panes, id, nil
	}
	if panes, err = c.get(ctx, pidsRetry); err != nil {
		return nil, "", err
	}
	return panes, paneIn(panes, lineage), nil
}

// get returns a list no older than age, loading it when needed.
func (c *pidCache) get(ctx context.Context, age time.Duration) ([]tmux.PaneInfo, error) {
	if panes, ok := c.current(age); ok {
		return panes, nil
	}
	c.load.Lock()
	defer c.load.Unlock()
	if panes, ok := c.current(age); ok {
		return panes, nil
	}
	panes, err := c.list(ctx)
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	c.panes, c.at = panes, time.Now()
	c.mu.Unlock()
	return panes, nil
}

func (c *pidCache) current(age time.Duration) ([]tmux.PaneInfo, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.panes, !c.at.IsZero() && time.Since(c.at) < age
}

// forget drops the list after panes start or end.
func (c *pidCache) forget() {
	c.mu.Lock()
	c.at = time.Time{}
	c.mu.Unlock()
}

func paneIn(panes []tmux.PaneInfo, lineage map[int]bool) string {
	for _, pane := range panes {
		if lineage[pane.PID] {
			return pane.ID
		}
	}
	return ""
}
