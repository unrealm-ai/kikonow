package service

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"
)

const (
	SMSPurposeAuth          = "auth"
	SMSCodeResendSeconds    = 60
	SMSCodeRetrySeconds     = 1
	SMSCodeSendLeaseSeconds = 30
)

type SMSChallenge struct {
	ID, Phone, Purpose, Hash string
	ExpiresAt                time.Time
}

type SMSAuthTx interface {
	AuthTx
	FindAccountByPhone(context.Context, string) (Account, error)
	VerifyPhone(context.Context, string) error
}

type SMSAuthStore interface {
	IssueSMS(context.Context, SMSChallenge) error
	FinishSMSChallengeSend(context.Context, string, bool) error
	ConsumeSMS(context.Context, SMSChallenge, func(SMSAuthTx) error) error
}

type SMSSender interface {
	SendCode(context.Context, string, string, string) error
}

func (s *AuthService) SMSPolicy(ctx context.Context) (SMSPolicy, error) {
	if s.ReadSMSPolicy != nil {
		return s.ReadSMSPolicy(ctx)
	}
	return SMSPolicy{Enabled: s.SMSCodeEnabled}, nil
}

func (s *AuthService) smsStore() SMSAuthStore {
	if s.SMSStore != nil {
		return s.SMSStore
	}
	if store, ok := s.Store.(SMSAuthStore); ok {
		return store
	}
	return nil
}

func (s *AuthService) smsCodeHash(id, code string) string {
	return s.codeHash(id, "sms:"+code)
}

func isSixDigitCode(code string) bool {
	if len(code) != 6 {
		return false
	}
	for i := range 6 {
		if code[i] < '0' || code[i] > '9' {
			return false
		}
	}
	return true
}

// RequestSMSCode sends a single-use 6-digit SMS code for unified sign-in / sign-up.
func (s *AuthService) RequestSMSCode(ctx context.Context, rawPhone, purpose, source string) (ChallengeReceipt, error) {
	policy, err := s.SMSPolicy(ctx)
	if err != nil {
		return ChallengeReceipt{}, err
	}
	if !policy.Enabled {
		return ChallengeReceipt{}, Fail("sms_code_disabled", 403, "当前部署未启用短信验证码登录，请使用邮箱登录或联系管理员")
	}
	store := s.smsStore()
	if store == nil || s.SMSSender == nil {
		return ChallengeReceipt{}, Fail("sms_code_disabled", 403, "当前部署未启用短信验证码登录，请使用邮箱登录或联系管理员")
	}
	phone, err := NormalizeChinaPhone(rawPhone)
	if err != nil {
		return ChallengeReceipt{}, err
	}
	purpose = strings.TrimSpace(purpose)
	if purpose == "" {
		purpose = SMSPurposeAuth
	}
	if purpose != SMSPurposeAuth {
		return ChallengeReceipt{}, Fail("invalid_purpose", 400, "短信验证码用途无效")
	}
	if err = s.Store.Allow(ctx, "sms-ip:"+HashToken(source), 20, time.Hour); err != nil {
		return ChallengeReceipt{}, err
	}
	if err = s.Store.Allow(ctx, "sms-phone:"+HashToken(phone), 10, time.Hour); err != nil {
		return ChallengeReceipt{}, err
	}
	n, err := rand.Int(rand.Reader, big.NewInt(1000000))
	if err != nil {
		return ChallengeReceipt{}, err
	}
	code := fmt.Sprintf("%06d", n.Int64())
	id := NewID()
	exp := s.now().Add(5 * time.Minute)
	challenge := SMSChallenge{ID: id, Phone: phone, Purpose: purpose, Hash: s.smsCodeHash(id, code), ExpiresAt: exp}
	if err = store.IssueSMS(ctx, challenge); err != nil {
		return ChallengeReceipt{}, err
	}
	sendCtx, cancelSend := context.WithTimeout(context.WithoutCancel(ctx), 20*time.Second)
	sendErr := s.SMSSender.SendCode(sendCtx, phone, purpose, code)
	cancelSend()
	finishCtx, cancelFinish := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancelFinish()
	if err = store.FinishSMSChallengeSend(finishCtx, id, sendErr == nil); err != nil {
		return ChallengeReceipt{}, fmt.Errorf("record sms challenge send result: %w", err)
	}
	if sendErr != nil {
		return ChallengeReceipt{}, RetryEmailCode("sms_delivery_failed", 503, "短信验证码发送失败，请稍后重试", SMSCodeRetrySeconds)
	}
	return ChallengeReceipt{ID: id, ExpiresAt: exp, ResendAfter: SMSCodeResendSeconds}, nil
}

// AuthenticateSMS verifies an SMS code and signs in an existing account or atomically creates a new one.
func (s *AuthService) AuthenticateSMS(ctx context.Context, rawPhone, code, challengeID, source string) (Account, string, bool, error) {
	policy, err := s.SMSPolicy(ctx)
	if err != nil {
		return Account{}, "", false, err
	}
	if !policy.Enabled {
		return Account{}, "", false, Fail("sms_code_disabled", 403, "当前部署未启用短信验证码登录，请使用邮箱登录或联系管理员")
	}
	store := s.smsStore()
	if store == nil {
		return Account{}, "", false, Fail("sms_code_disabled", 403, "当前部署未启用短信验证码登录，请使用邮箱登录或联系管理员")
	}
	phone, err := NormalizeChinaPhone(rawPhone)
	if err != nil {
		return Account{}, "", false, err
	}
	code = strings.TrimSpace(code)
	challengeID = strings.TrimSpace(challengeID)
	if !isSixDigitCode(code) || challengeID == "" {
		return Account{}, "", false, Fail("invalid_code", 400, "验证码错误、已使用或已过期")
	}
	if err = s.Store.Allow(ctx, "sms-auth:"+HashToken(source+":"+phone), 20, 15*time.Minute); err != nil {
		return Account{}, "", false, err
	}
	token, err := newToken()
	if err != nil {
		return Account{}, "", false, err
	}
	var account Account
	created := false
	err = store.ConsumeSMS(ctx, SMSChallenge{
		ID:      challengeID,
		Phone:   phone,
		Purpose: SMSPurposeAuth,
		Hash:    s.smsCodeHash(challengeID, code),
	}, func(tx SMSAuthTx) error {
		existing, findErr := tx.FindAccountByPhone(ctx, phone)
		if findErr != nil && !errors.Is(findErr, ErrNotFound) {
			return findErr
		}
		if findErr == nil {
			if !existing.PhoneVerified {
				if err := tx.VerifyPhone(ctx, existing.ID); err != nil {
					return err
				}
			}
			issued, err := tx.CreateSession(ctx, HashToken(token), existing.ID, s.now().Add(30*24*time.Hour))
			if err != nil {
				return err
			}
			account = issued
			created = false
			return nil
		}
		if err := s.requireLegalConsent(ctx); err != nil {
			return err
		}
		fresh := Account{
			ID:            NewID(),
			Phone:         phone,
			PhoneVerified: true,
			Name:          DefaultSMSDisplayName(phone),
		}
		if err := tx.CreateAccount(ctx, fresh); err != nil {
			return err
		}
		if err := tx.CreatePersonalWorkspace(ctx, fresh.ID, personalWorkspace(fresh.Name)); err != nil {
			return err
		}
		issued, err := tx.CreateSession(ctx, HashToken(token), fresh.ID, s.now().Add(30*24*time.Hour))
		if err != nil {
			return err
		}
		account = issued
		created = true
		return nil
	})
	if err != nil {
		return Account{}, "", false, err
	}
	return account, token, created, nil
}
