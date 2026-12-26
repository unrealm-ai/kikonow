package service

import (
	"errors"
	"strings"
	"testing"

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
		var failure *Error
		if !errors.As(err, &failure) || failure.Code != "invalid_password" || failure.Status != 400 || hash != "" {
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
