package appserver

import "regexp"

// Keep the public projection separate from the UI quota cache and raw RPC.
type PublicQuota struct {
	Quota
	PlanType             *string        `json:"plan_type"`
	Credits              *publicCredits `json:"credits"`
	SpendControlReached  *bool          `json:"spend_control_reached"`
	IndividualLimit      *publicLimit   `json:"individual_limit"`
	RateLimitReachedType *string        `json:"rate_limit_reached_type"`
}

type publicCredits struct {
	HasCredits *bool   `json:"has_credits"`
	Unlimited  *bool   `json:"unlimited"`
	Balance    *string `json:"balance"`
}

type publicLimit struct {
	Unit             *string `json:"unit"`
	Limit            *string `json:"limit"`
	Used             *string `json:"used"`
	RemainingPercent *int    `json:"remaining_percent"`
	ResetsAt         *int64  `json:"resets_at"`
}

var decimalAmount = regexp.MustCompile(`^-?[0-9]+(\.[0-9]+)?$`)

func amount(s *string) *string {
	if s == nil || !decimalAmount.MatchString(*s) {
		return nil
	}
	return s
}

func (r RateLimitSnapshot) publicQuota() PublicQuota {
	q := PublicQuota{Quota: r.Quota(), SpendControlReached: r.SpendControlReached, RateLimitReachedType: r.RateLimitReachedType}
	if r.PlanType != "" {
		q.PlanType = &r.PlanType
	}
	if c := r.Credits; c != nil {
		q.Credits = &publicCredits{HasCredits: c.HasCredits, Unlimited: c.Unlimited, Balance: amount(c.Balance)}
	}
	if l := r.IndividualLimit; l != nil {
		capValue := amount(l.Limit)
		if l.Limit != nil && *l.Limit == "unlimited" {
			capValue = l.Limit
		}
		q.IndividualLimit = &publicLimit{Unit: l.Unit, Limit: capValue, Used: amount(l.Used), RemainingPercent: l.RemainingPercent, ResetsAt: l.ResetsAt}
	}
	return q
}

// ProjectLimits reports whether the temporary query yielded usable evidence.
func (r RateLimitsResponse) ProjectLimits(data map[string]any) bool {
	byID := map[string]PublicQuota{}
	for id, s := range r.RateLimitsByLimitID {
		byID[id] = s.publicQuota()
	}
	q := r.RateLimits.publicQuota()
	data["limits"], data["by_id"] = q, byID
	data["ordinary_usage_allowed"] = r.OrdinaryUsageAllowed
	// Neither credits nor a spend cap authorizes additional charges.
	data["additional_billing"] = "unknown"
	return q.Primary != nil || q.Secondary != nil || len(byID) > 0 ||
		q.Credits != nil || q.IndividualLimit != nil || q.SpendControlReached != nil ||
		q.RateLimitReachedType != nil || q.PlanType != nil || r.OrdinaryUsageAllowed != nil
}
