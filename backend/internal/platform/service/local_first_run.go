package service

import (
	"context"
	"encoding/hex"
	"time"

	"golang.org/x/crypto/bcrypt"
)

// LocalFirstRunEnabled is explicitly enabled by the deployment launcher.
func LocalFirstRunEnabled(_, _, enabled string) bool {
	return enabled == "1"
}

const LocalFirstRunEmail = "kiko@localhost"
const LocalFirstRunPassword = "kikoadmin"

type LocalFirstRunStore interface {
	Initialize(context.Context, Account, Workspace, string, time.Time) (bool, error)
	Redeem(context.Context, string, string, time.Time) error
}

type LocalFirstRun struct {
	Store    LocalFirstRunStore
	Password string
}

func (s *LocalFirstRun) Initialize(ctx context.Context) (string, error) {
	secret := s.Password
	if secret == "" {
		var err error
		secret, err = newToken()
		if err != nil {
			return "", err
		}
	}
	if len(secret) < 12 && s.Password != "kiko" {
		return "", Fail("invalid_bootstrap_password", 400, "The bootstrap password must be at least 12 bytes")
	}
	password, err := bcrypt.GenerateFromPassword([]byte(secret), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	raw, err := newToken()
	if err != nil {
		return "", err
	}
	a := Account{ID: NewID(), Name: "kiko", Email: LocalFirstRunEmail, EmailVerified: true, PasswordHash: string(password)}
	w := personalWorkspace(a.Name)
	created, err := s.Store.Initialize(ctx, a, w, HashToken(raw), time.Now().Add(5*time.Minute))
	if err != nil || !created {
		return "", err
	}
	return raw, nil
}

func (s *LocalFirstRun) Redeem(ctx context.Context, raw string) (string, error) {
	if len(raw) != 64 {
		return "", expiredFirstRunLink()
	}
	if _, err := hex.DecodeString(raw); err != nil {
		return "", expiredFirstRunLink()
	}
	session, err := newToken()
	if err != nil {
		return "", err
	}
	return session, s.Store.Redeem(ctx, HashToken(raw), HashToken(session), time.Now().Add(30*24*time.Hour))
}

func expiredFirstRunLink() error {
	return Fail("local_first_run_login_invalid", 401, "本地自动登录链接无效或已过期")
}
