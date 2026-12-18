package appserver

import (
	"context"
	"errors"
	"time"
)

// Model exposes only picker metadata, excluding server descriptions and prompts.
type Model struct {
	ID            string `json:"id"`
	Model         string `json:"model"`
	DisplayName   string `json:"displayName"`
	Default       bool   `json:"isDefault"`
	DefaultEffort string `json:"defaultReasoningEffort"`
	Efforts       []struct {
		Effort string `json:"reasoningEffort"`
	} `json:"supportedReasoningEfforts"`
}

func (c *Client) Models(ctx context.Context) ([]Model, error) {
	all := []Model{}
	seen := map[string]bool{}
	params := map[string]any{"limit": 100, "includeHidden": false}
	for {
		var page struct {
			Data []Model `json:"data"`
			Next string  `json:"nextCursor"`
		}
		if err := c.Call(ctx, "model/list", params, &page); err != nil {
			return nil, err
		}
		if page.Data == nil || seen[page.Next] {
			return nil, errors.New("invalid model page")
		}
		all = append(all, page.Data...)
		if page.Next == "" {
			return all, nil
		}
		seen[page.Next] = true
		params["cursor"] = page.Next
	}
}

type Window struct {
	Used    int     `json:"used_percent"`
	Minutes *int64  `json:"duration_minutes"`
	Reset   *int64  `json:"resets_at"`
	UTC     *string `json:"resets_at_utc"`
}

func window(w *RateLimitWindow) *Window {
	if w == nil {
		return nil
	}
	result := &Window{Used: w.UsedPercent, Minutes: w.WindowDurationMins, Reset: w.ResetsAt}
	if w.ResetsAt != nil {
		s := time.Unix(*w.ResetsAt, 0).UTC().Format(time.RFC3339)
		result.UTC = &s
	}
	return result
}

type Quota struct {
	ID        string  `json:"id"`
	Name      string  `json:"name"`
	Primary   *Window `json:"primary"`
	Secondary *Window `json:"secondary"`
}

func (r RateLimitSnapshot) Quota() Quota {
	return Quota{ID: r.LimitID, Name: r.LimitName, Primary: window(r.Primary), Secondary: window(r.Secondary)}
}
