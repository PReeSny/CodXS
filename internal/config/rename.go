package config

import (
	"errors"
	"strings"
)

// Rename changes only registry keys. The caller must hold the registry transaction.
func (c *Config) Rename(old, next string) (Profile, error) {
	p, ok := c.Profiles[old]
	if !ok {
		return Profile{}, errors.New("unknown profile")
	}
	if err := ValidateProfileName(next); err != nil {
		return Profile{}, err
	}
	if old == next {
		return p, nil
	}
	for name := range c.Profiles {
		if name != old && strings.EqualFold(name, next) {
			return Profile{}, errors.New("profile name in use")
		}
	}
	delete(c.Profiles, old)
	c.Profiles[next] = p
	if c.DefaultProfile == old {
		c.DefaultProfile = next
	}
	for path, owner := range c.Bindings {
		if owner == old {
			c.Bindings[path] = next
		}
	}
	return p, nil
}

// WithProfile keeps a selected registration stable during daemon startup.
// A queued launch must not reuse a name that now belongs to another ID.
func WithProfile(name string, selected Profile, launch func() error) error {
	path, err := ConfigPath()
	if err != nil {
		return err
	}
	unlock, err := lockConfigShared(path)
	if err != nil {
		return err
	}
	defer unlock()
	c, err := readRegistry(path, map[string]Profile{})
	if err != nil {
		return err
	}
	current, ok := c.Profiles[name]
	if !ok || current.ID != selected.ID || current.CodexHome != selected.CodexHome || current.Identity != selected.Identity {
		return errors.New("profile registration changed before startup")
	}
	return launch()
}
