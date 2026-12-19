package runtime

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/unrealm-ai/kikoteam/agent-engine/internal/integration"
	"github.com/unrealm-ai/kikoteam/agent-engine/internal/repository"
)

func TestBlockedRunnerSessionCanReleaseIdleSlotWithoutClaiming(t *testing.T) {
	for _, reason := range []string{"remote_tool_outcome_unknown", "native_identity_uncommitted"} {
		t.Run(reason, func(t *testing.T) {
			var activeCount int
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if err := json.NewEncoder(w).Encode(integration.Activity{
					Verified: true,
					Active:   activeCount,
				}); err != nil {
					t.Error(err)
				}
			}))
			defer srv.Close()

			runner := &integration.Runner{URL: srv.URL, Token: "token", HTTP: srv.Client()}
			worker := &Worker{Idle: time.Millisecond}
			zero := 0
			block := reason
			current := repository.Work{
				Assignment:      repository.Assignment{SessionID: NewID()},
				BackgroundCount: &zero,
				BlockReason:     &block,
			}
			var verifiedQuiet, verifiedSettled bool
			var relay processCompletionRelay
			if !worker.refreshRunnerState(t.Context(), &current, runner, &verifiedQuiet, &verifiedSettled, &relay) {
				t.Fatal("refreshRunnerState must succeed for blocked session once Runner activity is known")
			}
			if verifiedQuiet || !verifiedSettled {
				t.Fatalf("got verifiedQuiet=%v verifiedSettled=%v, want false and true", verifiedQuiet, verifiedSettled)
			}
			current.PendingInput = true
			if canAttemptClaim(current) {
				t.Fatal("blocked session must still forbid claiming inputs")
			}
			current.PendingInput = false
			if !idleReleasable(current, time.Now().Add(-time.Second), worker.Idle, verifiedQuiet, verifiedSettled) {
				t.Fatal("quiet blocked session with zero background processes should be idle-releasable")
			}

			// Active background process must keep the Engine slot pinned even when blocked.
			activeCount = 1
			one := 1
			current.BackgroundCount = &one
			if !worker.refreshRunnerState(t.Context(), &current, runner, &verifiedQuiet, &verifiedSettled, &relay) {
				t.Fatal("refreshRunnerState failed with active background process")
			}
			if idleReleasable(current, time.Now().Add(-time.Second), worker.Idle, verifiedQuiet, verifiedSettled) {
				t.Fatal("blocked session with active background process must not release slot")
			}
		})
	}
}
