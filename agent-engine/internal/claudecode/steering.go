package claudecode

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/unrealm-ai/kikoteam/agent-engine/internal/harness"
)

// ToolSteering keeps a currently unfinished MCP reply from crossing the
// native input boundary before the SDK acknowledges the new command.
type ToolSteering interface {
	Available() bool
	Hold() func()
}

type streamInput struct {
	mu                sync.Mutex
	file              *os.File
	session           string
	stopped           bool
	resultHasReceipts bool
	next              *nativeSteer
	removed           []string
}

type nativeSteer struct {
	id, text string
	ack      chan struct{}
	started  bool
}

func (s *streamInput) write(id, text string, deadline time.Time) (int, error) {
	return s.writeMessage(id, "", text, deadline)
}

func (s *streamInput) writeMessage(id, reminder, text string, deadline time.Time) (int, error) {
	if e := s.file.SetWriteDeadline(deadline); e != nil {
		return 0, e
	}
	var content any = text
	if reminder != "" {
		content = []map[string]string{
			{"type": "text", "text": reminder},
			{"type": "text", "text": text},
		}
	}
	b, e := json.Marshal(map[string]any{"type": "user", "session_id": s.session, "uuid": id,
		"message": map[string]any{"role": "user", "content": content}, "parent_tool_use_id": nil})
	if e != nil {
		return 0, e
	}
	return s.file.Write(append(b, '\n'))
}

func commandID() (string, error) {
	var b [16]byte
	if _, e := rand.Read(b[:]); e != nil {
		return "", e
	}
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:]), nil
}

func (c *Client) Steer(ctx context.Context, text string) (string, error) {
	if c.cfg.ToolSteering == nil {
		return "", harness.ErrSteerNotAdmitted
	}
	release := c.cfg.ToolSteering.Hold()
	if release == nil {
		return "", harness.ErrSteerWindowClosed
	}
	defer release()
	c.mu.Lock()
	s := c.stream
	c.mu.Unlock()
	if s == nil {
		return "", harness.ErrSteerNotAdmitted
	}
	if ctx.Err() != nil {
		return "", harness.ErrSteerWindowClosed
	}
	deadline, done := context.WithTimeout(ctx, 750*time.Millisecond)
	defer done()
	d, _ := deadline.Deadline()
	id, e := commandID()
	if e != nil {
		return "", harness.ErrSteerWindowClosed
	}
	n := &nativeSteer{id: id, text: text, ack: make(chan struct{}, 1)}
	s.mu.Lock()
	if s.stopped {
		s.mu.Unlock()
		return "", harness.ErrSteerNotAdmitted
	}
	if s.next != nil {
		s.mu.Unlock()
		return "", harness.ErrSteerWindowClosed
	}
	s.next = n
	written, e := s.write(id, text, d)
	if e != nil && written == 0 {
		s.next = nil
	}
	s.mu.Unlock()
	if e != nil {
		// stdin may have accepted bytes before reporting the failure. Don't
		// replay this input without a positive native removal receipt.
		if written == 0 {
			return "", harness.ErrSteerNotAdmitted
		}
		return "queued", nil
	}
	select {
	case <-n.ack:
	case <-deadline.Done():
		// An ACK missing after a write is not evidence of non-delivery.
	}
	return "queued", nil
}

func (c *Client) TakeQueue(context.Context) ([]string, error) {
	c.mu.Lock()
	s := c.stream
	c.mu.Unlock()
	if s == nil {
		return nil, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.removed
	s.removed = nil
	return out, nil
}

func (s *streamInput) lifecycle(p packet) {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := s.next
	if n == nil || n.id != p.CommandUUID {
		return
	}
	switch p.State {
	case "queued":
		select {
		case n.ack <- struct{}{}:
		default:
		}
	case "started":
		n.started = true
	case "cancelled", "discarded":
		if !n.started {
			s.removed = append(s.removed, n.text)
			s.next = nil
		}
	}
}

func (s *streamInput) admit(emit func(harness.Event)) {
	s.mu.Lock()
	n := s.next
	if n == nil || !n.started || s.stopped {
		s.mu.Unlock()
		return
	}
	s.next = nil
	s.mu.Unlock()
	emit(harness.Event{Kind: harness.UserMessage, Text: n.text, UserTextKnown: true})
}

// On a clean end, the first result's explicit UUID ledger and the drained
// lifecycle stream prove that an input which never started was not processed.
func (s *streamInput) collectUnstarted() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.resultHasReceipts && s.next != nil && !s.next.started {
		s.removed = append(s.removed, s.next.text)
		s.next = nil
	}
}
