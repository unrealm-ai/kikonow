package repository

import (
	"context"
	"time"
)

const channelMaintenanceBatch = 50

// Each statement commits independently of normal claims. A maintenance error
// is retried by the next poll without discarding an unrelated healthy claim.
// When MaintenanceInterval is configured, each stage is throttled so 1s claim
// polling does not run repeated maintenance sweeps on idle tables.
func (s *Store) runChannelMaintenance(ctx context.Context, stage, query string, args ...any) {
	if !s.maintenanceDue(stage) {
		return
	}
	step, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	if _, err := s.DB.ExecContext(step, query, args...); err != nil && ctx.Err() == nil {
		s.channelLog(ctx, "channel.maintenance_retry", "stage", stage, "error_code", channelErrorCode(err))
	}
}

func (s *Store) maintenanceDue(stage string) bool {
	if s.MaintenanceInterval <= 0 {
		return true
	}
	now := time.Now()
	s.maintenanceMu.Lock()
	defer s.maintenanceMu.Unlock()
	if s.maintenanceAt == nil {
		s.maintenanceAt = make(map[string]time.Time)
	}
	if last, ok := s.maintenanceAt[stage]; ok && now.Sub(last) < s.MaintenanceInterval {
		return false
	}
	s.maintenanceAt[stage] = now
	return true
}

// Keep a contended row from consuming an entire materialization stage.
func runChannelMaterializationItem(ctx context.Context, run func(context.Context) error) error {
	step, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	return run(step)
}
