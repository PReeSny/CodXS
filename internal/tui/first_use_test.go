package tui

import (
	"errors"
	"strings"
	"testing"

	"github.com/PReeSny/codxs/internal/config"
)

func TestFirstUseLabelsAndSharing(t *testing.T) {
	p := synthetic(t)
	clear(p.cfg.Profiles)
	const a, b, email = "account-1234567890", "account-0987654321", "alex@example.invalid"
	p.cfg.DefaultProfile = a
	if len(p.resourceOptions()) != 1 {
		t.Fatal("inactive controls")
	}
	for n, w := range map[string]string{a: "Personal", b: "Business"} {
		pr := config.Profile{ID: n, External: n == b, Identity: "verified"}
		if n == b {
			pr.DisplayName = "Studio"
		}
		p.cfg.Profiles[n] = pr
		p.reports[n] = report{id: n, email: email, workspace: w, localIdentity: localIdentity{person: "subject", address: email, workspaceID: w, plan: w}}
	}
	if len(p.list()) != 3 || p.focusGroup != "" || p.selected() != "" {
		t.Fatal("expected expanded group without focus")
	}
	p.cfg.Sharing = &config.Sharing{MCP: true, Auto: true}
	if len(p.resourceOptions()) != 7 || !strings.Contains(p.shareStatus(), "Blocked") {
		t.Fatal(p.shareStatus())
	}
	p.cfg.Sharing.SourceID = a
	if !strings.Contains(p.shareStatus(), "requested") {
		t.Fatal(p.shareStatus())
	}
	for _, mode := range []string{"masked", "full", "hidden"} {
		p.settings["email"] = mode
		check := func(v string) {
			t.Helper()
			if strings.Contains(v, "account-") || mode != "full" && strings.Contains(v, email) || mode == "hidden" && strings.Contains(v, "@") {
				t.Fatal(v)
			}
		}
		checkMenu := func() {
			check(p.caption + " " + p.notice)
			for _, o := range p.choices {
				check(o.label)
			}
		}
		p.changeSharing("source")
		checkMenu()
		if p.choices[0].value != a || p.choices[1].value != b || !strings.Contains(p.choices[1].label, "· Studio (Business)") || !strings.Contains(p.choices[1].label, displayEmail(email, mode)) {
			t.Fatal(p.choices)
		}
		p.changeSharing("recipients")
		checkMenu()
		if len(p.choices) != 3 || p.choices[2].value != b || p.choices[0].key != "Source" || p.choices[1].label != "Destinations" {
			t.Fatal(p.choices)
		}
		p.adminSetting("default")
		checkMenu()
		p.showReview(record{"source": a, "targets": []string{b}, "review": "digest"})
		checkMenu()
		p.focusWorkspaces(p.groupKey(a))
		p.selectName(b)
		p.editWorkspace()
		checkMenu()
		p.do("remove")
		checkMenu()
	}
	p.finish(result{action: "launch", err: errors.New("PRIVATE_MARKER")})
	if strings.Contains(p.notice, "PRIVATE_MARKER") {
		t.Fatal(p.notice)
	}
	p.finish(result{action: "launch", err: LaunchIssue("sharing")})
	if !strings.Contains(p.notice, "Sync failed") {
		t.Fatal(p.notice)
	}
}

func TestDistinctMaskedSelectors(t *testing.T) {
	p := synthetic(t)
	p.settings["email"] = "masked"
	for _, n := range []string{"alpha", "beta"} {
		p.reports[n] = report{email: "alex@example.invalid", workspace: "Personal"}
	}
	if p.workspaceLabel("alpha") == p.workspaceLabel("beta") {
		t.Fatal("identical labels")
	}
}
