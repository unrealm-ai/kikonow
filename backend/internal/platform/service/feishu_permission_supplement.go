package service

import (
	"context"
	"net/url"
	"time"
)

// FeishuScopeInventory contains only application-identity grants. A configured
// scope that is not active is not a missing declaration and must not be reapplied.
type FeishuScopeInventory map[string]string

type FeishuPermissionSupplement struct {
	Missing         []string   `json:"missing"`
	Awaiting        []string   `json:"awaiting"`
	Unconfirmed     []string   `json:"unconfirmed"`
	VerificationURL string     `json:"verification_url,omitempty"`
	ExpiresAt       *time.Time `json:"expires_at,omitempty"`
}

type feishuSupplementProvider interface {
	PermissionInventory(context.Context, string, string) (FeishuScopeInventory, error)
	BeginPermissionUpdate(context.Context, string, []string) (FeishuBegin, error)
}

func feishuPermissionDelta(inventory FeishuScopeInventory) FeishuPermissionSupplement {
	out := FeishuPermissionSupplement{Missing: []string{}, Awaiting: []string{}, Unconfirmed: []string{}}
	for _, p := range FeishuPermissions() {
		// This permission only applies to the new-registration flow; an existing
		// binding must never opt into automatic all-employee directory expansion.
		if p.Scope == FeishuContactRangeScope {
			continue
		}
		if p.Scope == FeishuReceiptReactionScope && inventory["im:message"] == "granted" {
			continue
		}
		state, exists := inventory[p.Scope]
		switch {
		case !exists:
			out.Missing = append(out.Missing, p.Scope)
		case state == "awaiting":
			out.Awaiting = append(out.Awaiting, p.Scope)
		case state != "granted":
			out.Unconfirmed = append(out.Unconfirmed, p.Scope)
		}
	}
	return out
}

func (s *FeishuSetupService) PermissionSupplement(ctx context.Context, workspace, actor, agent string, prepare bool) (FeishuPermissionSupplement, error) {
	var empty FeishuPermissionSupplement
	p, ok := s.Provider.(feishuSupplementProvider)
	if !ok {
		return empty, Fail("feishu_supplement_unavailable", 503, "暂时无法申请飞书补充权限")
	}
	binding, err := s.Channels.GetProvider(ctx, workspace, actor, agent, "feishu")
	if err != nil {
		return empty, err
	}
	if !binding.Enabled || binding.AppID == "" || len(binding.Ciphertext) == 0 {
		return empty, Fail("feishu_supplement_binding_unavailable", 409, "请先启用现有飞书绑定")
	}
	secret, err := s.Channels.open(binding)
	if err != nil {
		return empty, Fail("feishu_supplement_binding_unavailable", 409, "当前飞书绑定凭据不可用")
	}
	inventory, err := p.PermissionInventory(ctx, binding.AppID, secret)
	if err != nil {
		return empty, err
	}
	if inventory == nil {
		return empty, Fail("feishu_supplement_inventory_unavailable", 502, "飞书未返回完整权限清单")
	}
	out := feishuPermissionDelta(inventory)
	if prepare && len(out.Missing) > 0 {
		if err = s.verifySupplementBinding(ctx, workspace, actor, agent, binding); err != nil {
			return empty, err
		}
		link, err := p.BeginPermissionUpdate(ctx, binding.AppID, out.Missing)
		if err != nil {
			return empty, err
		}
		uri, err := url.Parse(link.URL)
		if err != nil || uri.Scheme != "https" || uri.User != nil || uri.Port() != "" ||
			(uri.Hostname() != "open.feishu.cn" && uri.Hostname() != "accounts.feishu.cn") ||
			uri.Query().Get("clientID") != binding.AppID || uri.Query().Get("createOnly") == "true" || uri.Query().Get("user_code") == "" ||
			link.ExpiresIn < 1 || link.ExpiresIn > 600 {
			return empty, Fail("feishu_supplement_invalid_link", 502, "飞书未返回此应用的确认链接")
		}
		expires := s.now().Add(time.Duration(link.ExpiresIn) * time.Second)
		out.VerificationURL, out.ExpiresAt = uri.String(), &expires
	}
	if err = s.verifySupplementBinding(ctx, workspace, actor, agent, binding); err != nil {
		return empty, err
	}
	return out, nil
}

func (s *FeishuSetupService) verifySupplementBinding(ctx context.Context, workspace, actor, agent string, prior ChannelBinding) error {
	live, err := s.Channels.GetProvider(ctx, workspace, actor, agent, "feishu")
	if err != nil {
		return err
	}
	if !live.Enabled || live.ID != prior.ID || live.AppID != prior.AppID ||
		live.Generation != prior.Generation || live.IdentityEpoch != prior.IdentityEpoch {
		return Fail("feishu_supplement_binding_changed", 409, "飞书绑定已变化，请刷新后再申请权限")
	}
	return nil
}
