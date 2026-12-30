package service

import (
	"context"
	"time"
)

// These are read-only operations, not a claim that document writes or arbitrary
// resource access are authorized. No response data or credentials are persisted.
var wecomHealthCapabilities = []string{"groups", "messages", "contacts", "documents", "meetings", "calendar", "todos"}

type WecomPermissionResult struct {
	Status            string     `json:"status"`
	ProviderCode      int        `json:"provider_error_code,omitempty"`
	CheckedAt         *time.Time `json:"checked_at,omitempty"`
	LastCheckFailedAt *time.Time `json:"last_check_failed_at,omitempty"`
}

type WecomPermissionHealthView struct {
	BindingID  string                           `json:"binding_id"`
	Generation int64                            `json:"connection_generation"`
	Revision   int64                            `json:"config_revision"`
	Checking   bool                             `json:"checking"`
	Results    map[string]WecomPermissionResult `json:"results"`
}

type WecomPermissionHealthJob struct {
	BindingID      string `json:"binding_id"`
	Generation     int64  `json:"connection_generation"`
	Revision       int64  `json:"config_revision"`
	IdentityEpoch  int64  `json:"identity_epoch"`
	TenantID       string `json:"external_tenant_id"`
	LeaseToken     string `json:"lease_token"`
	ChatID         string `json:"chat_id,omitempty"`
	HistoryEnabled bool   `json:"history_enabled"`
}

type WecomPermissionHealthCompletion struct {
	WecomPermissionHealthJob
	Results map[string]WecomPermissionResult `json:"results"`
}

type WecomPermissionObservation struct {
	BindingID    string `json:"binding_id"`
	Generation   int64  `json:"connection_generation"`
	Revision     int64  `json:"config_revision"`
	Capability   string `json:"capability"`
	ProviderCode int    `json:"provider_error_code"`
}

type WecomPermissionHealthStore interface {
	Read(context.Context, ChannelBinding, string, bool) (WecomPermissionHealthView, error)
	Claim(context.Context) ([]WecomPermissionHealthJob, error)
	AuthorizeHistory(context.Context, WecomPermissionHealthJob) error
	Complete(context.Context, WecomPermissionHealthCompletion) error
	Observe(context.Context, WecomPermissionObservation) error
}

type WecomPermissionHealth struct {
	Channels *ChannelService
	Store    WecomPermissionHealthStore
}

func (s *WecomPermissionHealth) Read(ctx context.Context, w, actor, agent string, refresh bool) (WecomPermissionHealthView, error) {
	b, err := s.Channels.GetProvider(ctx, w, actor, agent, "wecom")
	if err != nil {
		return WecomPermissionHealthView{}, err
	}
	return s.Store.Read(ctx, b, actor, refresh)
}

func WecomPermissionStatus(code int) string {
	switch code {
	case 850003:
		return "expired"
	case 850002, 48002:
		return "denied"
	case 853006:
		return "unsupported"
	case 40001, 40014, 42001, 853004:
		return "authentication_failed"
	default:
		return "unavailable"
	}
}

func ValidWecomPermissionCapability(capability string) bool {
	for _, key := range wecomHealthCapabilities {
		if capability == key {
			return true
		}
	}
	return false
}

func WecomPermissionResults() map[string]WecomPermissionResult {
	out := make(map[string]WecomPermissionResult, len(wecomHealthCapabilities))
	for _, key := range wecomHealthCapabilities {
		out[key] = WecomPermissionResult{Status: "not_checked"}
	}
	return out
}

// Validate the bounded worker result; timestamps are assigned by Backend.
func ValidateWecomPermissionResults(results map[string]WecomPermissionResult) bool {
	if len(results) != len(wecomHealthCapabilities) {
		return false
	}
	for key, r := range results {
		if !ValidWecomPermissionCapability(key) || r.CheckedAt != nil || r.LastCheckFailedAt != nil {
			return false
		}
		if r.ProviderCode != 0 {
			if r.Status != WecomPermissionStatus(r.ProviderCode) {
				return false
			}
		} else {
			switch r.Status {
			case "available", "not_checked", "unsupported", "unavailable", "denied", "authentication_failed":
			default:
				return false
			}
		}
	}
	return true
}
