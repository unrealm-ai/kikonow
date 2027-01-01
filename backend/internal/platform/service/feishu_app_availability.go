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

type feishuAvailabilityStore interface {
	ClaimFeishuAvailabilityCheck(context.Context) (*FeishuPermissionClaim, error)
	FinishFeishuAvailabilityCheck(context.Context, FeishuPermissionClaim) error
	SetFeishuAvailability(context.Context, FeishuPermissionClaim, string, string) error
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

// CheckNextAvailability advances an explicit app-availability request on Backend.
func (s *FeishuSetupService) CheckNextAvailability(ctx context.Context) (bool, error) {
	store, ok := s.Channels.Store.(feishuAvailabilityStore)
	if !ok {
		return false, nil
	}
	claim, err := store.ClaimFeishuAvailabilityCheck(ctx)
	if err != nil || claim == nil {
		return false, err
	}
	call, cancel := context.WithTimeout(ctx, 65*time.Second)
	defer cancel()
	err = s.advanceFeishuAvailability(call, store, *claim)
	finish, stop := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer stop()
	return true, errors.Join(err, store.FinishFeishuAvailabilityCheck(finish, *claim))
}

func (s *FeishuSetupService) advanceFeishuAvailability(ctx context.Context, store feishuAvailabilityStore, claim FeishuPermissionClaim) error {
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
	if !ok || !supported {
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
	// Confirm the installation before attempting a configuration write.
	diagnostics, err := s.diagnoseBinding(ctx, b)
	if err != nil {
		return err
	}
	if diagnostics.ErrorCode == "feishu_identity_mismatch" {
		return store.SetFeishuAvailability(ctx, claim, "waiting_permission", "failed")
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
	if !dispatched {
		// Only a definite loss of management permission ends the request
		// here. The binding/lease guard also leaves any replacement alone.
		if fail, ok := errors.AsType[*Error](err); ok && (fail.Status == 403 || fail.Status == 404) {
			return store.SetFeishuAvailability(finish, claim, "waiting_permission", "failed")
		}
		return nil
	}
	status := "applied"
	if err != nil {
		status = "uncertain"
		if fail, ok := errors.AsType[*Error](err); ok && fail.Code == "feishu_app_availability_rejected" {
			status = "failed"
		}
	}
	return store.SetFeishuAvailability(finish, claim, "applying", status)
}
