package service

import (
	"context"
	"errors"
	"slices"
	"time"
)

type feishuAppAvailabilityProvider interface {
	ExpandAppAvailability(context.Context, string, string, func() error) error
}

func requestsAppAvailability(profile *FeishuPermissionProfile) bool {
	return profile != nil && slices.ContainsFunc(profile.Groups, func(group FeishuPermissionGroup) bool {
		return slices.Contains(group.Scopes, FeishuAppAvailabilityScope)
	})
}

func sameFeishuBinding(live, prior ChannelBinding) bool {
	return live.Enabled && live.ID == prior.ID && live.AppID == prior.AppID &&
		live.Generation == prior.Generation && live.IdentityEpoch == prior.IdentityEpoch
}

func (s *FeishuSetupService) advanceFeishuAvailability(ctx context.Context, store feishuPermissionStore, claim FeishuPermissionClaim, identityMismatch bool) error {
	switch claim.Availability {
	case "applying":
		// Another worker dispatched this before its lease expired. Do not
		// replay an operation that may already have changed the app.
		return store.SetFeishuAvailability(ctx, claim, "applying", "uncertain")
	case "waiting_permission":
	default:
		return nil
	}

	inventoryProvider, ok := s.Provider.(feishuSupplementProvider)
	updater, supported := s.Provider.(feishuAppAvailabilityProvider)
	if !ok || !supported || identityMismatch {
		return store.SetFeishuAvailability(ctx, claim, "waiting_permission", "failed")
	}
	b := claim.Binding
	secret, err := s.Channels.open(b)
	if err != nil {
		return store.SetFeishuAvailability(ctx, claim, "waiting_permission", "failed")
	}
	inventory, err := inventoryProvider.PermissionInventory(ctx, b.AppID, secret)
	if err != nil || inventory[FeishuAppAvailabilityScope] != "granted" {
		return nil
	}

	dispatched := false
	err = updater.ExpandAppAvailability(ctx, b.AppID, secret, func() error {
		live, err := s.Channels.GetProvider(ctx, b.WorkspaceID, claim.AvailabilityActor, b.AgentID, "feishu")
		if err != nil {
			return err
		}
		if !sameFeishuBinding(live, b) {
			return Fail("feishu_supplement_binding_changed", 409, "飞书绑定已变化")
		}
		if err := store.SetFeishuAvailability(ctx, claim, "waiting_permission", "applying"); err != nil {
			return err
		}
		dispatched = true
		return nil
	})

	finish, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	var fail *Error
	if !dispatched {
		// Only a definite loss of management permission ends the request
		// here. The binding/lease guard also leaves any replacement alone.
		if errors.As(err, &fail) && (fail.Status == 403 || fail.Status == 404) {
			return store.SetFeishuAvailability(finish, claim, "waiting_permission", "failed")
		}
		return nil
	}
	status := "applied"
	if err != nil {
		status = "uncertain"
		if errors.As(err, &fail) && fail.Code == "feishu_app_availability_rejected" {
			status = "failed"
		}
	}
	return store.SetFeishuAvailability(finish, claim, "applying", status)
}
