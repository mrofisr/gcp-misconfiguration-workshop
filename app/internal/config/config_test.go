package config

import (
	"strings"
	"testing"
)

func env(values map[string]string) func(string) string {
	return func(key string) string { return values[key] }
}

func TestLoad(t *testing.T) {
	longKey := strings.Repeat("k", MinSessionKeyBytes)

	tests := []struct {
		name    string
		values  map[string]string
		wantErr string
		check   func(t *testing.T, cfg Config)
	}{
		{
			name:    "missing bucket",
			values:  map[string]string{"SESSION_KEY": longKey},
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
			values: map[string]string{"BUCKET_NAME": "b", "SESSION_KEY": longKey},
			check: func(t *testing.T, cfg Config) {
				if cfg.Dev || cfg.Port != "8080" || string(cfg.SessionKey) != longKey {
					t.Errorf("unexpected config: %+v", cfg)
				}
			},
		},
		{
			name:   "development defaults",
			values: map[string]string{"APP_ENV": "development", "BUCKET_NAME": "local-docs", "PORT": "9000"},
			check: func(t *testing.T, cfg Config) {
				if !cfg.Dev || cfg.Port != "9000" || string(cfg.SessionKey) != DevSessionKey {
					t.Errorf("unexpected config: %+v", cfg)
				}
			},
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
