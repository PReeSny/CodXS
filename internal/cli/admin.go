package cli

import (
	"context"
	"errors"
	"os"
	"time"

	"github.com/PReeSny/codxs/internal/appserver"
	"github.com/PReeSny/codxs/internal/config"
	"github.com/PReeSny/codxs/internal/monitor"
	"github.com/PReeSny/codxs/internal/tui"
)

// Administration always targets one exact registration. Only explicit daemon
// actions may change process state. Never serialize Health or raw RPC results.
func (a *App) administer(op string, args []string) int {
	action := "status"
	if op == "daemon" {
		if len(args) != 2 {
			return 2
		}
		action, args = args[0], args[1:]
		if action != "status" && action != "start" && action != "stop" {
			return 2
		}
	}
	if len(args) != 1 {
		return 2
	}
	name := args[0]
	cfg, err := config.LoadAvailable()
	if err != nil {
		return 1
	}
	p, ok := cfg.Profiles[name]
	if !ok || (a.expectedID != "" && p.ID != a.expectedID) {
		a.reason = "unknown_profile"
		return 1
	}
	dir, err := config.ManagerConfigDir()
	if err != nil {
		return 1
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	data := object{"name": name, "id": p.ID}
	if op == "daemon" && action == "start" && !a.preview {
		if a.preflight(cfg, name, p) != nil {
			return 1
		}
	}
	err = config.WithProfile(name, p, func() error {
		m := &appserver.Manager{Home: dir}
		health := m.Status(ctx, name)
		if (health.Error != "" && health.PID == 0) || (health.PID != 0 && health.Home != p.CodexHome) {
			return errors.New("invalid daemon registration")
		}
		if op == "daemon" {
			switch action {
			case "start":
				manager, err := appserver.NewManager(dir)
				if err != nil {
					return err
				}
				if !a.preview {
					if !health.Running {
						if _, err := a.syncMCPProfile(p, true, cfg.Sharing); err != nil {
							return err
						}
					}
					started, err := manager.Start(ctx, name, p.CodexHome)
					if err != nil {
						return err
					}
					health = started
				}
			case "stop":
				if !a.preview {
					if err := m.Stop(ctx, name, false); err != nil {
						return err
					}
					health = m.Status(ctx, name)
				}
			}
			data["action"] = action
			data["running"], data["healthy"], data["pid"] = health.Running, health.Healthy, health.PID
			return nil
		}
		if op == "instances" {
			data["managed_running"] = health.Running
			if health.Running {
				data["managed_pid"] = health.PID
			}
			data["external_pids"] = monitor.ExternalPIDs(name, p, health.PID)
			return nil
		}
		if !health.Running && (op == "models" || op == "limits" || op == "account") {
			d, e := tui.QueryRegistration(ctx, p, op)
			if e != nil {
				a.reason = string(appserver.QueryProblem(e))
				if errors.Is(e, os.ErrNotExist) || errors.Is(e, os.ErrInvalid) {
					a.reason = "query_unavailable"
				}
				return e
			}
			for k, v := range d {
				data[k] = v
			}
			return nil
		}
		if !health.Healthy {
			a.reason = "daemon_required"
			return errors.New("start profile daemon first")
		}
		data["source"] = "daemon"
		client, err := appserver.DialState(ctx, health.State)
		if err != nil {
			a.reason = string(appserver.QueryProblem(err))
			return err
		}
		defer client.Close()
		err = a.queryProfile(ctx, client, op, data)
		if err != nil {
			a.reason = string(appserver.QueryProblem(err))
		}
		if errors.Is(err, errNoLimits) {
			a.reason = "query_unavailable"
		}
		return err
	})
	if err != nil {
		return 1
	}
	a.result = data
	return 0
}

var errNoLimits = errors.New("no limits available")

func (a *App) queryProfile(ctx context.Context, c *appserver.Client, op string, data object) error {
	switch op {
	case "models":
		models, err := c.Models(ctx)
		data["models"] = models
		return err
	case "account":
		account, err := c.Account(ctx)
		appserver.ProjectAccount(data, account.Account)
		if a.internalView && account.Account != nil {
			data["workspace"], data["email"] = account.Account.WorkspaceName, account.Account.Email
		}
		return err
	case "limits":
		r, err := c.RateLimits(ctx)
		if err != nil {
			return err
		}
		if !r.ProjectLimits(data) {
			return errNoLimits
		}
		return nil
	case "usage":
		r, err := c.Usage(ctx)
		data["summary"], data["daily"] = r.Summary, r.DailyUsageBuckets
		return err
	case "mcps":
		servers, err := c.MCPServers(ctx)
		data["servers"] = servers
		return err
	}
	return errors.New("unsupported query")
}

func (a *App) collect(op string, args []string) int {
	if len(args) != 1 {
		return 2
	}
	c, e := config.LoadAvailable()
	if e != nil {
		return 1
	}
	names := config.SortedProfileNames(c)
	single := args[0] != "--all"
	if single {
		if p, ok := c.Profiles[args[0]]; !ok || a.expectedID != "" && p.ID != a.expectedID {
			a.reason = "unknown_profile"
			return 1
		}
		names = args
	}
	rows := map[string]object{}
	failures := []string{}
	if !single {
		failures = append(failures, c.Unavailable...)
	}
	groups := map[string][]string{}
	seen := map[string]bool{}
	duplicate := map[string]bool{}
	for _, n := range names {
		pr := c.Profiles[n]
		if op == "limits" {
			worker := App{expectedID: pr.ID, selected: n}
			if worker.administer("limits", []string{n}) != 0 {
				failures = append(failures, n)
				continue
			}
			rows[n] = worker.result.(object)
			continue
		}
		var group, workspace, plan string
		err := config.WithProfile(n, pr, func() error {
			var err error
			group, workspace, plan, err = tui.GroupEvidence(context.Background(), pr)
			return err
		})
		if err != nil {
			if single {
				a.reason = string(appserver.QueryProblem(err))
				return 1
			}
			failures = append(failures, n)
			continue
		}
		rows[n] = object{"name": n, "id": pr.ID, "authenticated": true, "plan": plan, "verified_identity": group != "", "manual_group": pr.Group != ""}
		if group != "" {
			if seen[group+"/"+workspace] {
				duplicate[group] = true
			}
			seen[group+"/"+workspace] = true
			groups[group] = append(groups[group], n)
		}
	}
	for group, members := range groups {
		for _, n := range members {
			if duplicate[group] {
				rows[n]["ambiguous"] = true
			} else if len(members) > 1 {
				rows[n]["same_identity"] = members
			}
		}
	}
	if single {
		if rows[args[0]] == nil {
			a.reason = "query_unavailable"
			return 1
		}
		a.result = rows[args[0]]
		return 0
	}
	a.result = object{"profiles": rows, "failed": failures, "partial": len(failures) > 0}
	return 0
}
