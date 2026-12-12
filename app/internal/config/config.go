// Package config reads and validates the portal's runtime settings.
package config

import (
	"errors"
	"fmt"
	"strings"

	"app/internal/auth"
)

// DevSessionKey is the fixed key used only in development mode. It is public
// on purpose: local sessions protect nothing.
const DevSessionKey = "dev-only-not-secret-dev-only-not-secret"

// MinSessionKeyBytes is the shortest session key accepted outside development.
const MinSessionKeyBytes = 32

// Config is the validated runtime configuration.
type Config struct {
	Dev        bool
	BucketName string
	SessionKey []byte
	Port       string
	// Accounts are the identities that may sign in: PORTAL_ACCOUNTS, or the
	// fixed dev accounts in development mode when it is unset.
	Accounts *auth.Accounts
	// DevAccounts is true when the fixed dev accounts are in use.
	DevAccounts bool
}

// Load reads settings through getenv (os.Getenv in production) and fails fast
// with an error that names every missing or invalid setting.
func Load(getenv func(string) string) (Config, error) {
	cfg := Config{
		Dev:        strings.EqualFold(strings.TrimSpace(getenv("APP_ENV")), "development"),
		BucketName: strings.TrimSpace(getenv("BUCKET_NAME")),
		Port:       strings.TrimSpace(getenv("PORT")),
	}
	if cfg.Port == "" {
		cfg.Port = "8080"
	}

	var problems []string
	if cfg.BucketName == "" {
		problems = append(problems, "BUCKET_NAME is required")
	}

	key := getenv("SESSION_KEY")
	switch {
	case key == "" && cfg.Dev:
		key = DevSessionKey
	case key == "":
		problems = append(problems, "SESSION_KEY is required outside development")
	case len(key) < MinSessionKeyBytes:
		problems = append(problems, fmt.Sprintf("SESSION_KEY must be at least %d bytes", MinSessionKeyBytes))
	}
	cfg.SessionKey = []byte(key)

	accounts := getenv("PORTAL_ACCOUNTS")
	if strings.TrimSpace(accounts) == "" && cfg.Dev {
		cfg.Accounts = auth.DevAccounts()
		cfg.DevAccounts = true
	} else if parsed, err := auth.ParseAccounts(accounts); err != nil {
		problems = append(problems, err.Error())
	} else {
		cfg.Accounts = parsed
	}

	if len(problems) > 0 {
		return Config{}, errors.New("invalid configuration: " + strings.Join(problems, "; "))
	}
	return cfg, nil
}
