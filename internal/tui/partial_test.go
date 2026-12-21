package tui

import (
	"strings"
	"testing"

	"github.com/PReeSny/codxs/internal/config"
	"github.com/PReeSny/codxs/internal/sharedmcp"
)

func TestD06PartialReview(t *testing.T) {
	p := synthetic(t)
	p.cfg.Sharing = &config.Sharing{SourceID: "alpha", MCP: true, Skills: true}
	p.do("sharedMenu")
	mixed := record{"id": "beta", "error": "mcp_unavailable", "skills": sharedmcp.SkillPlan{Install: []string{"guide"}}}
	plan := record{"source": "alpha", "source_id": "alpha", "review": "digest", "enabled": true, "mcp": true, "skills": true,
		"failed": []string{"beta"}, "pending": []string{"beta"}, "targets": []string{"beta", "gamma"},
		"profiles": record{"beta": mixed, "gamma": record{"id": "gamma"}}}
	p.showReview(plan)
	view := p.View()
	if !strings.Contains(view, "MCP settings unavailable") || strings.Contains(view, "Plan unavailable") || p.submit() != nil || p.mode != "confirm" || p.action != "approve" {
		t.Fatal("valid partial plan rejected", view)
	}
	p.cancelForm()
	mixed["id"] = "changed"
	p.showReview(plan)
	if p.submit() != nil || p.mode == "confirm" {
		t.Fatal("accepted stale registration")
	}
}
