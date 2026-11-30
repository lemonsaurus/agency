package ipc

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/lemonsaurus/agency/internal/budget"
)

func TestStartedTypesTheNoticeWhenTheRequesterHasNoBridge(t *testing.T) {
	handler := &mockHandler{}
	a := NewAdmission(context.Background(), handler, budget.New(budget.DefaultLimits, ""), t.TempDir())
	a.Started(budget.Started{Ticket: budget.Ticket{ID: "q-13", Label: "Deploy", Pane: "%5177"}, PaneID: "%5446"},
		func(string, string) bool { return false })
	if len(handler.sends) != 1 {
		t.Fatalf("sends %+v, want the notice typed into the requester", handler.sends)
	}
	send := handler.sends[0]
	if send.pane != "%5177" || !send.enter || !strings.Contains(send.text, "started as %5446") {
		t.Errorf("send %+v", send)
	}
}

func TestStartedUsesTheBridgeWhenItTakesTheNotice(t *testing.T) {
	handler := &mockHandler{}
	a := NewAdmission(context.Background(), handler, budget.New(budget.DefaultLimits, ""), t.TempDir())
	a.Started(budget.Started{Ticket: budget.Ticket{ID: "q-1", Pane: "%2"}, PaneID: "%3"},
		func(string, string) bool { return true })
	if len(handler.sends) != 0 {
		t.Errorf("sends %+v, want none", handler.sends)
	}
}

// Panes may not create systemd units, so the daemon moves an admitted job's
// process, the socket peer, into its scope; a waiting job stays put.
func TestAdmittedJobIsPlacedByTheDaemon(t *testing.T) {
	s := NewServer("", &mockHandler{})
	var placed []string
	s.PlaceJob = func(ticket string, pid int) { placed = append(placed, fmt.Sprintf("%s %d", ticket, pid)) }
	s.placeJob(budget.Decision{Admitted: false, Ticket: "j-1"}, 4242)
	s.placeJob(budget.Decision{Admitted: true, Ticket: "j-2"}, 4242)
	if len(placed) != 1 || placed[0] != "j-2 4242" {
		t.Fatalf("placed %v", placed)
	}
}
