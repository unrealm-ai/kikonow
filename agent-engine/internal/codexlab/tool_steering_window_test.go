package codexlab

import (
	"net/http/httptest"
	"testing"
	"time"
)

func TestToolSteeringWindowHoldsOnlyUnfinishedReply(t *testing.T) {
	var win ToolSteeringWindow
	if win.Hold() != nil {
		t.Fatal("idle bridge admits a steer")
	}
	rec := httptest.NewRecorder()
	w, finish := win.wrap(rec)
	defer finish()
	release := win.Hold()
	if release == nil {
		t.Fatal("in-flight response did not admit a steer")
	}
	done := make(chan struct{})
	started := make(chan struct{})
	go func() {
		close(started)
		w.WriteHeader(201)
		close(done)
	}()
	<-started
	select {
	case <-done:
		t.Fatal("response crossed its boundary while admission was held")
	case <-time.After(20 * time.Millisecond):
	}
	release()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("response never unblocked")
	}
	if rec.Code != 201 || win.Available() || win.Hold() != nil {
		t.Fatal("completed response incorrectly remained steerable")
	}
}
