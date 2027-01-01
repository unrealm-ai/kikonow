package service

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"
)

func TestPasswordHashBounds(t *testing.T) {
	for _, invalid := range []string{
		"",
		"1234567",
		strings.Repeat("密", 2), // 6 UTF-8 bytes
		strings.Repeat("a", 73),
		strings.Repeat("密", 25), // 75 UTF-8 bytes
	} {
		hash, err := passwordHash(invalid)
		if failure, ok := errors.AsType[*Error](err); !ok || failure.Code != "invalid_password" || failure.Status != 400 || hash != "" {
			t.Fatalf("passwordHash(%q) = (%q, %v), want 400 invalid_password", invalid, hash, err)
		}
	}

	for _, valid := range []string{
		"12345678",
		"123456789",
		strings.Repeat("密", 3), // 9 UTF-8 bytes
		strings.Repeat("a", 72),
		strings.Repeat("密", 24), // 72 UTF-8 bytes
	} {
		hash, err := passwordHash(valid)
		if err != nil {
			t.Fatalf("passwordHash(%q) failed: %v", valid, err)
		}
		if err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(valid)); err != nil {
			t.Fatalf("bcrypt compare failed for %q: %v", valid, err)
		}
	}
}

type stubPasswordStore struct {
	AuthStore
	account     Account
	allowCount  map[string]int
	changeCalls int
	lastNewHash string
}

func (s *stubPasswordStore) Allow(_ context.Context, key string, limit int, _ time.Duration) error {
	if s.allowCount == nil {
		s.allowCount = map[string]int{}
	}
	s.allowCount[key]++
	if s.allowCount[key] > limit {
		return Fail("rate_limited", 429, "请求过于频繁，请稍后重试")
	}
	return nil
}

func (s *stubPasswordStore) AccountByID(_ context.Context, _ string) (Account, error) {
	return s.account, nil
}

func (s *stubPasswordStore) ChangePassword(_ context.Context, _, _, expectedOldHash, newHash string) (Account, error) {
	if s.account.PasswordHash != expectedOldHash {
		return Account{}, Fail("password_state_changed", 409, "账号密码状态已变化，请刷新后重试")
	}
	s.changeCalls++
	s.lastNewHash = newHash
	s.account.PasswordHash = newHash
	s.account.HasPassword = true
	return s.account, nil
}

func TestChangePasswordValidationAndPolicy(t *testing.T) {
	ctx := t.Context()
	oldHash, err := passwordHash("old-password-1")
	if err != nil {
		t.Fatal(err)
	}

	assertErr := func(err error, wantStatus int, wantCode string) {
		t.Helper()
		if failure, ok := errors.AsType[*Error](err); !ok || failure.Status != wantStatus || failure.Code != wantCode {
			t.Fatalf("got error %v, want %d %s", err, wantStatus, wantCode)
		}
	}

	// 1. Account with existing password: validation rules & happy path.
	store := &stubPasswordStore{
		account: Account{ID: "acc-1", Email: "alice@example.test", Name: "Alice", HasPassword: true, PasswordHash: oldHash},
	}
	svc := &AuthService{Store: store}

	_, err = svc.ChangePassword(ctx, "acc-1", "tok-1", "", "new-password-1", "127.0.0.1")
	assertErr(err, 400, "current_password_required")

	_, err = svc.ChangePassword(ctx, "acc-1", "tok-1", "old-password-1", "short", "127.0.0.1")
	assertErr(err, 400, "invalid_password")

	_, err = svc.ChangePassword(ctx, "acc-1", "tok-1", "old-password-1", strings.Repeat("a", 73), "127.0.0.1")
	assertErr(err, 400, "invalid_password")

	_, err = svc.ChangePassword(ctx, "acc-1", "tok-1", "wrong-password", "new-password-1", "127.0.0.1")
	assertErr(err, 401, "invalid_current_password")

	_, err = svc.ChangePassword(ctx, "acc-1", "tok-1", strings.Repeat("x", 73), "new-password-1", "127.0.0.1")
	assertErr(err, 401, "invalid_current_password")

	_, err = svc.ChangePassword(ctx, "acc-1", "tok-1", "old-password-1", "old-password-1", "127.0.0.1")
	assertErr(err, 400, "password_unchanged")

	updated, err := svc.ChangePassword(ctx, "acc-1", "tok-1", "old-password-1", "new-password-1", "127.0.0.1")
	if err != nil {
		t.Fatalf("valid ChangePassword failed: %v", err)
	}
	if !updated.HasPassword || store.changeCalls != 1 {
		t.Fatalf("unexpected updated account: %+v calls=%d", updated, store.changeCalls)
	}
	if err = bcrypt.CompareHashAndPassword([]byte(store.lastNewHash), []byte("new-password-1")); err != nil {
		t.Fatalf("stored hash does not match new password: %v", err)
	}

	// 2. Account with email but no password yet (OAuth / legacy OTP): set initial password.
	oauthStore := &stubPasswordStore{
		account: Account{ID: "acc-oauth", Email: "oauth@example.test", Name: "OAuth User", EmailVerified: true},
	}
	oauthSvc := &AuthService{Store: oauthStore}

	_, err = oauthSvc.ChangePassword(ctx, "acc-oauth", "tok-2", "unexpected-old", "new-password-2", "127.0.0.1")
	assertErr(err, 400, "invalid_request")

	_, err = oauthSvc.ChangePassword(ctx, "acc-oauth", "tok-2", "", "1234567", "127.0.0.1")
	assertErr(err, 400, "invalid_password")

	updatedOAuth, err := oauthSvc.ChangePassword(ctx, "acc-oauth", "tok-2", "", "oauth-pass-123", "127.0.0.1")
	if err != nil || !updatedOAuth.HasPassword {
		t.Fatalf("initial password set failed: %+v %v", updatedOAuth, err)
	}

	// 3. Email-less & passwordless account (WeChat/SMS only): must bind email first.
	wxStore := &stubPasswordStore{
		account: Account{ID: "acc-wx", Name: "WeChat User"},
	}
	wxSvc := &AuthService{Store: wxStore}
	_, err = wxSvc.ChangePassword(ctx, "acc-wx", "tok-3", "", "wechat-pass-123", "127.0.0.1")
	assertErr(err, 400, "email_required_for_password")

	// 4. Rate limit kicks in after 10 account attempts.
	rlStore := &stubPasswordStore{
		account: Account{ID: "acc-rl", Email: "rl@example.test", Name: "RL", HasPassword: true, PasswordHash: oldHash},
	}
	rlSvc := &AuthService{Store: rlStore}
	for range 10 {
		_, err = rlSvc.ChangePassword(ctx, "acc-rl", "tok-rl", "wrong-pass", "valid-new-pass", "127.0.0.1")
		assertErr(err, 401, "invalid_current_password")
	}
	_, err = rlSvc.ChangePassword(ctx, "acc-rl", "tok-rl", "old-password-1", "valid-new-pass", "127.0.0.1")
	assertErr(err, 429, "rate_limited")
}
