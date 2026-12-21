package tui

import (
	"testing"

	"github.com/PReeSny/codxs/internal/config"
)

func TestD04ApprovalIsExplicit(t *testing.T) {
	p := synthetic(t)
	p.cfg.Profiles["origin"] = config.Profile{ID: "origin"}
	for _, auto := range []bool{false, true} {
		for _, tc := range []struct {
			status   string
			approved bool
			want     string
		}{
			{"Preview required", false, "Preview required"},
			{"In sync", false, "Configuration in sync"},
			{"Updated", false, "Configuration updated"},
			{"", false, "Ready"},
			{"Unknown", false, "Review required"},
			{"Pending conflicts", true, "Pending conflicts"},
		} {
			s := &config.Sharing{SourceID: "origin", MCP: true, Auto: auto, ManagedAuto: true, Approved: tc.approved, Status: tc.status}
			p.cfg.Sharing = s
			if got := p.shareStatus(); got != tc.want || s.Approved != tc.approved {
				t.Errorf("auto=%v status=%q got %q, want %q", auto, tc.status, got, tc.want)
			}
		}
	}
	p.cfg.Sharing = &config.Sharing{SourceID: "origin", MCP: true, Approved: true}
	if got := p.shareStatus(); got != "Approved" {
		t.Fatal(got)
	}
}
