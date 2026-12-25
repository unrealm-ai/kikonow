package repository

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"github.com/unrealm-ai/kikonow/backend/internal/manager/service"
	"strings"
	"time"
)

func (s *Store) ReceiveTriggerGithub(ctx context.Context, id, signature, event, delivery string, body []byte, now time.Time) (service.TriggerReceipt, bool, error) {
	var out service.TriggerReceipt
	bad := func() (service.TriggerReceipt, bool, error) {
		return out, false, service.Fail("trigger_authentication_failed", 401, "触发器认证失败")
	}
	if !service.ValidID(id) || len(body) == 0 || len(body) > 256*1024 || !strings.HasPrefix(signature, "sha256=") {
		return bad()
	}
	sig, e := hex.DecodeString(strings.TrimPrefix(signature, "sha256="))
	if e != nil || len(sig) != 32 || strings.ToLower(signature) != signature {
		return bad()
	}
	tx, e := s.DB.BeginTx(ctx, nil)
	if e != nil {
		return out, false, e
	}
	defer func() { _ = tx.Rollback() }() //nolint:errcheck // Commit owns success.
	// Authenticate the webhook signature before taking FOR UPDATE row locks.
	kind, rawCfg, e := readTriggerMeta(ctx, tx, id)
	if e != nil {
		return out, false, hookLookupError(e)
	}
	if kind != "webhook" {
		return bad()
	}
	var c service.TriggerWebhookConfig
	if e = strictJSON(rawCfg, &c); e != nil || c.Adapter != "github_issue" {
		return bad()
	}
	matchedKey, match, e := s.verifyGithubCredential(ctx, tx, id, body, sig)
	if e != nil {
		return out, false, e
	}
	if !match {
		return bad()
	}
	b, e := lockTriggerAcceptance(ctx, tx, id)
	if e != nil {
		return out, false, hookLookupError(e)
	}
	if b.Kind != "webhook" || strictJSON(b.Config, &c) != nil || c.Adapter != "github_issue" {
		return bad()
	}
	// Recheck credential status under the trigger row lock to close TOCTOU with RevokeTriggerCredential.
	active, e := triggerCredentialActive(ctx, tx, id, matchedKey)
	if e != nil {
		return out, false, e
	}
	if !active {
		return bad()
	}
	if !b.Enabled && event != "ping" {
		return out, false, service.Fail("trigger_disabled", 403, "触发器已停用")
	}
	var ignored bool
	e = finishHookIngress(ctx, tx, b, func() error {
		command, skip, err := service.GithubTriggerCommand(body, event, delivery, c)
		if err != nil {
			return err
		}
		ignored = skip
		if skip {
			return nil
		}
		hash := sha256.Sum256(body)
		out, err = s.acceptTriggerTx(ctx, tx, b, service.TriggerAcceptance{TriggerID: id, BindingVersion: b.Version, EventID: command.EventID, BodyHash: hex.EncodeToString(hash[:]), Command: command, OccurredAt: now})
		if err != nil || out.Duplicate || !c.HookConfigured || command.GithubIssue == nil || c.Repository == command.GithubIssue.Repository {
			return err
		}
		// The trigger is locked and the new event is accepted in this
		// transaction. A display-only update must not revoke admitted work.
		// Bump the edit version to prevent a stale management form overwriting
		// the new name; leave min_execution_version and credentials untouched.
		_, err = tx.ExecContext(ctx, `UPDATE manager_triggers SET config=jsonb_set(config,'{repository}',to_jsonb($2::text)),version=version+1,updated_at=clock_timestamp() WHERE id=$1`, id, command.GithubIssue.Repository)
		return err
	})
	return out, ignored && e == nil, e
}
func (s *Store) verifyGithubCredential(ctx context.Context, tx *sql.Tx, id string, body, sig []byte) (string, bool, error) {
	return s.matchTriggerCredential(ctx, tx, id, func(secret []byte) bool {
		mac := hmac.New(sha256.New, secret)
		_, _ = mac.Write(body)
		return hmac.Equal(sig, mac.Sum(nil))
	})
}
func (s *Store) matchTriggerCredential(ctx context.Context, tx *sql.Tx, id string, matches func([]byte) bool) (string, bool, error) {
	a, e := s.triggerCipher()
	if e != nil {
		return "", false, e
	}
	rows, e := tx.QueryContext(ctx, `SELECT key_id,ciphertext FROM manager_trigger_credentials WHERE trigger_id=$1 AND status='active' ORDER BY key_id LIMIT 5`, id)
	if e != nil {
		return "", false, e
	}
	defer func() { _ = rows.Close() }() //nolint:errcheck // Explicit close below.
	matchedKey := ""
	for rows.Next() {
		var key string
		var raw []byte
		if e = rows.Scan(&key, &raw); e != nil {
			return "", false, errors.Join(e, rows.Close())
		}
		if len(raw) < a.NonceSize() {
			continue
		}
		secret, err := a.Open(nil, raw[:a.NonceSize()], raw[a.NonceSize():], []byte(id+":"+key))
		if err != nil {
			continue
		}
		if matches(secret) {
			matchedKey = key
		}
	}
	return matchedKey, matchedKey != "", errors.Join(rows.Err(), rows.Close())
}
