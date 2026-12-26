package service

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"time"
)

const smsTestReceiptLifetime = 10 * time.Minute
const smsTestReceiptPayloadSize = 8 + sha256.Size

// Only expiry and an authenticated tag travel to the browser. The effective
// secret is part of the tag's keyed input but never appears in the receipt.
func (s *SMSSettingsService) signSMSTestReceipt(actor string, in SMSSettingsDraft, deadline uint64) (string, error) {
	if len(s.Secret) < 32 {
		return "", errors.New("SMS test receipt signing unavailable")
	}
	mac := hmac.New(sha256.New, s.Secret)
	msg := binary.BigEndian.AppendUint64(make([]byte, 0, smsTestReceiptPayloadSize), deadline)
	_, _ = mac.Write([]byte("kiko:platform:sms-test-receipt:v1:"))
	_, _ = mac.Write(msg)
	var version [8]byte
	binary.BigEndian.PutUint64(version[:], uint64(in.Version))
	_, _ = mac.Write(version[:])
	ttlMode := byte(0)
	if in.TemplateIncludeTTL {
		ttlMode = 1
	}
	_, _ = mac.Write([]byte{ttlMode})
	for _, value := range []string{
		actor,
		in.Provider,
		in.SignName,
		in.TemplateCode,
		in.Region,
		in.SDKAppID,
		in.AccessKeyID,
		in.AccessKeySecret,
	} {
		var size [binary.MaxVarintLen64]byte
		n := binary.PutUvarint(size[:], uint64(len(value)))
		_, _ = mac.Write(size[:n])
		_, _ = mac.Write([]byte(value))
	}
	return base64.RawURLEncoding.EncodeToString(mac.Sum(msg)), nil
}

func (s *SMSSettingsService) issueSMSTestReceipt(actor string, in SMSSettingsDraft, now time.Time) (string, error) {
	return s.signSMSTestReceipt(actor, in, uint64(now.Add(smsTestReceiptLifetime).Unix()))
}

func (s *SMSSettingsService) validSMSTestReceipt(actor string, in SMSSettingsDraft, now time.Time) bool {
	raw := in.TestReceipt
	if len(raw) != base64.RawURLEncoding.EncodedLen(smsTestReceiptPayloadSize) {
		return false
	}
	msg, err := base64.RawURLEncoding.Strict().DecodeString(raw)
	if err != nil || len(msg) != smsTestReceiptPayloadSize {
		return false
	}
	deadline := binary.BigEndian.Uint64(msg)
	if deadline <= uint64(now.Unix()) {
		return false
	}
	expected, err := s.signSMSTestReceipt(actor, in, deadline)
	return err == nil && hmac.Equal([]byte(raw), []byte(expected))
}
