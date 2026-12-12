package config

import (
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"
)

func env(values map[string]string) func(string) string {
	return func(key string) string { return values[key] }
}

func TestLoad(t *testing.T) {
	longKey := strings.Repeat("k", MinSessionKeyBytes)
	hash, err := bcrypt.GenerateFromPassword([]byte("ayu-password"), 10)
	if err != nil {
		t.Fatal(err)
	}
	accounts := `{"accounts":[{"username":"ayu","role":"editor","hash":"` + string(hash) + `"}]}`

	tests := []struct {
		name    string
		values  map[string]string
		wantErr string
		check   func(t *testing.T, cfg Config)
	}{
		{
			name:    "missing bucket",
			values:  map[string]string{"SESSION_KEY": longKey, "PORTAL_ACCOUNTS": accounts},
			wantErr: "BUCKET_NAME",
		},
		{
			name:    "missing key in production",
			values:  map[string]string{"BUCKET_NAME": "b"},
			wantErr: "SESSION_KEY is required",
		},
		{
			name:    "short key in production",
			values:  map[string]string{"BUCKET_NAME": "b", "SESSION_KEY": "short"},
			wantErr: "at least 32 bytes",
		},
		{
			name:   "production ok",
			values: map[string]string{"BUCKET_NAME": "b", "SESSION_KEY": longKey, "PORTAL_ACCOUNTS": accounts},
			check: func(t *testing.T, cfg Config) {
				if cfg.Dev || cfg.DevAccounts || cfg.Port != "8080" || string(cfg.SessionKey) != longKey {
					t.Errorf("unexpected config: %+v", cfg)
				}
				if _, ok := cfg.Accounts.Authenticate("ayu", "ayu-password"); !ok {
					t.Errorf("configured account ayu does not sign in")
				}
			},
		},
		{
			name:   "development defaults",
			values: map[string]string{"APP_ENV": "development", "BUCKET_NAME": "local-docs", "PORT": "9000"},
			check: func(t *testing.T, cfg Config) {
				if !cfg.Dev || !cfg.DevAccounts || cfg.Port != "9000" || string(cfg.SessionKey) != DevSessionKey {
					t.Errorf("unexpected config: %+v", cfg)
				}
				if _, ok := cfg.Accounts.Authenticate("bima", "bima-local-dev"); !ok {
					t.Errorf("dev account bima does not sign in")
				}
			},
		},
		{
			name:    "missing accounts in production",
			values:  map[string]string{"BUCKET_NAME": "b", "SESSION_KEY": longKey},
			wantErr: "PORTAL_ACCOUNTS is required",
		},
		{
			name:    "plain password instead of a hash",
			values:  map[string]string{"BUCKET_NAME": "b", "SESSION_KEY": longKey, "PORTAL_ACCOUNTS": `{"accounts":[{"username":"ayu","role":"editor","hash":"hunter2"}]}`},
			wantErr: "ayu: hash must be bcrypt",
		},
		{
			name:    "invalid accounts still fail in development",
			values:  map[string]string{"APP_ENV": "development", "BUCKET_NAME": "b", "PORTAL_ACCOUNTS": "{"},
			wantErr: "PORTAL_ACCOUNTS is not valid JSON",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			cfg, err := Load(env(test.values))
			if test.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), test.wantErr) {
					t.Fatalf("Load() error = %v, want it to mention %q", err, test.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("Load() error = %v", err)
			}
			test.check(t, cfg)
		})
	}
}

func TestDevKeyIsLongEnough(t *testing.T) {
	if len(DevSessionKey) < MinSessionKeyBytes {
		t.Fatalf("DevSessionKey is %d bytes, want >= %d", len(DevSessionKey), MinSessionKeyBytes)
	}
}
