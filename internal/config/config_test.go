package config

import (
	"log/slog"
	"os"
	"testing"
)

func TestConfig(t *testing.T) {
	settings := map[string]string{"REACT_DEMO_DATABASE_URL": "postgres://localhost/app"}
	get := func(key, fallback string) string {
		if value, ok := settings[key]; ok {
			return value
		}
		return fallback
	}
	cfg, err := parse(get)
	if err != nil || cfg.Addr != "127.0.0.1:8080" || cfg.LogLevel != slog.LevelInfo {
		t.Fatalf("invalid defaults: %+v %v", cfg, err)
	}
	for _, tc := range []struct{ key, value string }{
		{"REACT_DEMO_ADDR", ":8080"},
		{"REACT_DEMO_ADDR", "localhost:0"},
		{"REACT_DEMO_ADDR", "localhost:65536"},
		{"REACT_DEMO_LOG_LEVEL", "unknown"},
		{"REACT_DEMO_DATABASE_URL", " "},
	} {
		settings[tc.key] = tc.value
		if _, err := parse(get); err == nil {
			t.Errorf("accepted %s=%q", tc.key, tc.value)
		}
		delete(settings, tc.key)
	}
}

func TestEnvironmentOverridesFile(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.WriteFile(".env", []byte("REACT_DEMO_DATABASE_URL=postgres://localhost/old\n"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("REACT_DEMO_ADDR", "localhost:8000")
	t.Setenv("REACT_DEMO_LOG_LEVEL", "debug")
	t.Setenv("REACT_DEMO_DATABASE_URL", "postgres://localhost/current")
	cfg, err := Load()
	if err != nil || cfg.DatabaseURL != "postgres://localhost/current" || cfg.LogLevel != slog.LevelDebug {
		t.Fatalf("environment override failed: %+v %v", cfg, err)
	}
	t.Setenv("REACT_DEMO_DATABASE_URL", "")
	if _, err := Load(); err == nil {
		t.Fatal("empty environment value unexpectedly fell back to .env")
	}
}
