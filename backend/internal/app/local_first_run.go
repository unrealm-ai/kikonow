package app

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/unrealm-ai/kikoteam/backend/internal/config"
	mprepo "github.com/unrealm-ai/kikoteam/backend/internal/platform/modelproxy/repository"
	"github.com/unrealm-ai/kikoteam/backend/internal/platform/repository"
	"github.com/unrealm-ai/kikoteam/backend/internal/platform/service"
)

func localFirstRunEnabled(origin, proxies string) bool {
	return os.Getenv("KIKO_HOST_INSTALL") != "1" && service.LocalFirstRunEnabled(origin, proxies, os.Getenv("KIKO_LOCAL_FIRST_RUN"))
}

// LocalFirstRun runs from the local launcher, never from a browser request.
func LocalFirstRun(stdout, stderr io.Writer) int {
	cfg, err := config.Load()
	if err != nil {
		reportBootstrapError(stderr, "Unable to read local first-run configuration")
		return 1
	}
	if !localFirstRunEnabled(strings.TrimRight(cfg.Server.Origin, "/"), cfg.Server.TrustedProxies) {
		return 0
	}
	db, err := sql.Open("pgx", cfg.DSN)
	if err != nil {
		reportBootstrapError(stderr, "Unable to connect to the local database for first-run setup")
		return 1
	}
	defer db.Close() //nolint:errcheck // This disposable command owns no long-running transaction.
	ctx, cancel := context.WithTimeout(context.Background(), 35*time.Second)
	defer cancel()
	auth := &repository.AuthStore{DB: db, InitCredits: mprepo.Signup}
	password := os.Getenv("KIKO_BOOTSTRAP_PASSWORD")
	generated := password == ""
	if generated {
		var bytes [24]byte
		if _, err := rand.Read(bytes[:]); err != nil {
			reportBootstrapError(stderr, "Unable to generate the first-run password")
			return 1
		}
		password = hex.EncodeToString(bytes[:])
	}
	first := &service.LocalFirstRun{Store: &repository.LocalFirstRunStore{Auth: auth}, Password: password}
	raw, err := first.Initialize(ctx)
	if err != nil {
		// Do not log the login token, DSN or raw provider error.
		reportBootstrapError(stderr, "Unable to finish local first-run setup")
		if raw == "" {
			return 1
		}
	}
	if raw != "" {
		if _, err := fmt.Fprintln(stdout, raw); err != nil {
			return 1
		}
		if generated {
			if _, err := fmt.Fprintln(stdout, password); err != nil {
				return 1
			}
		}
	}
	return 0
}

// HostInstallInit runs after the database migrations and never creates an account.
func HostInstallInit(stderr io.Writer) int {
	cfg, err := config.Load()
	if err != nil {
		reportBootstrapError(stderr, "Unable to read host installation configuration")
		return 1
	}
	db, err := sql.Open("pgx", cfg.DSN)
	if err != nil {
		reportBootstrapError(stderr, "Unable to connect to the host database")
		return 1
	}
	defer db.Close() //nolint:errcheck // This disposable command owns no long-running transaction.
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if err := (&repository.DeveloperModeStore{DB: db}).InitializeHostDeveloperMode(ctx); err != nil {
		reportBootstrapError(stderr, "Unable to initialize host developer mode")
		return 1
	}
	return 0
}

func reportBootstrapError(stderr io.Writer, message string) {
	fmt.Fprintln(stderr, message) //nolint:errcheck // Diagnostic only; a broken stderr cannot report its own write error.
}
