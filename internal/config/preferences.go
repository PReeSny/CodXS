package config

import (
	"errors"
	"regexp"
	"slices"
)

type Preferences struct {
	Permission string `json:"permission,omitempty"`
	Sandbox    string `json:"sandbox,omitempty"`
	Approval   string `json:"approval,omitempty"`
	YOLO       bool   `json:"yolo,omitempty"`
	Model      string `json:"model,omitempty"`
	Effort     string `json:"effort,omitempty"`
}

var modelID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:/+-]{0,127}$`)

func EffortLevels() []string {
	return []string{"none", "minimal", "low", "medium", "high", "xhigh", "max", "ultra", "persistent"}
}

func (p Preferences) Mode() string {
	if p.YOLO {
		return "yolo"
	}
	if p.Permission == "" {
		return "inherited"
	}
	return p.Permission
}
func (p Preferences) Policy() (string, string) {
	switch p.Mode() {
	case "standard":
		return "workspace-write", "on-request"
	case "yolo":
		return "danger-full-access", "never"
	case "custom":
		return p.Sandbox, p.Approval
	}
	return "", ""
}
func (p Preferences) Validate() error {
	if p.Permission == "custom" {
		if p.YOLO || (p.Sandbox != "read-only" && p.Sandbox != "workspace-write") || (p.Approval != "never" && p.Approval != "on-request") {
			return errors.New("invalid custom sandbox or approval")
		}
	} else if p.Permission != "" && (p.Permission != "standard" || p.YOLO) || p.Sandbox != "" || p.Approval != "" {
		return errors.New("invalid permission mode")
	}
	if p.Model != "" && !modelID.MatchString(p.Model) {
		return errors.New("invalid model identifier")
	}
	if p.Effort != "" && !slices.Contains(EffortLevels(), p.Effort) {
		return errors.New("invalid reasoning effort")
	}
	return nil
}

// SetPreferences updates only the selected registration inside a transaction.
func (c *Config) SetPreferences(name string, prefs Preferences) error {
	p, ok := c.Profiles[name]
	if !ok {
		return errors.New("unknown profile")
	}
	if err := prefs.Validate(); err != nil {
		return err
	}
	p.Preferences = prefs
	c.Profiles[name] = p
	return nil
}
