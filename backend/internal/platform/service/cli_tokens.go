package service

import (
	"context"
	"sync"
	"time"
)

type cliTokenKey struct {
	workspace, employee, provider string
	pin                           RuntimeAccountPin
}

type cliTokenEntry struct {
	ready chan struct{}
	issue CLIIssuance
	err   error
}

// Process-local only. A pending entry coalesces concurrent exchanges for the
// same pinned connection. Invalidation removes it even during provider I/O.
type cliTokenCache struct {
	mu      sync.Mutex
	entries map[cliTokenKey]*cliTokenEntry
}

func (c *cliTokenCache) invalidate(w, employee, plugin string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for key := range c.entries {
		if key.workspace == w && key.employee == employee && key.pin.PluginID == plugin {
			delete(c.entries, key)
		}
	}
}

func (c *cliTokenCache) get(ctx context.Context, key cliTokenKey, provider CLIProvider, fields map[string]string) (map[string]string, error) {
	c.mu.Lock()
	if c.entries == nil {
		c.entries = map[cliTokenKey]*cliTokenEntry{}
	}
	for k, v := range c.entries {
		if v.ready == nil && time.Until(v.issue.ExpiresAt) <= time.Minute {
			delete(c.entries, k)
		}
	}
	if entry := c.entries[key]; entry != nil {
		ready := entry.ready
		c.mu.Unlock()
		if ready != nil {
			select {
			case <-ready:
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
		return entry.issue.Fields, entry.err
	}
	entry := &cliTokenEntry{ready: make(chan struct{})}
	c.entries[key] = entry
	c.mu.Unlock()
	issue, err := provider(ctx, fields)
	if err == nil && !issue.ExpiresAt.IsZero() && !issue.ExpiresAt.After(time.Now()) {
		err = Fail("cli_unavailable", 502, "CLI 执行凭据已过期")
	}
	if err != nil {
		issue = CLIIssuance{}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	entry.issue, entry.err = issue, err
	close(entry.ready)
	entry.ready = nil
	if c.entries[key] == entry && (err != nil || time.Until(issue.ExpiresAt) <= time.Minute || len(c.entries) > 1024) {
		delete(c.entries, key)
	}
	return issue.Fields, err
}

func (s *PluginService) injectCLI(ctx context.Context, w, employee string, pin RuntimeAccountPin, secret string, env map[string]string) error {
	def := cliCatalog()[pin.PluginID]
	fields, err := def.Auth.parse(secret)
	if err != nil {
		return err
	}
	var issued map[string]string
	if def.Auth.Type == "custom" {
		provider := s.CLIProviders[def.Auth.Provider]
		if provider == nil {
			return Fail("cli_unavailable", 503, "CLI 认证未配置")
		}
		key := cliTokenKey{w, employee, def.Auth.Provider, pin}
		issued, err = s.cliTokens.get(ctx, key, provider, fields)
		if err != nil {
			return err
		}
	}
	if err = def.inject(env, fields, issued); err != nil && issued != nil {
		// A malformed exchange must not poison the connection until expiry.
		s.cliTokens.invalidate(w, employee, pin.PluginID)
	}
	return err
}
