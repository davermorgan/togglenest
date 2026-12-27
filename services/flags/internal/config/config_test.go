package config_test

import (
	"log/slog"
	"strings"
	"testing"

	"github.com/davermorgan/togglenest/services/flags/internal/config"
	"github.com/davermorgan/togglenest/services/flags/internal/flags"
)

func env(vars map[string]string) func(string) string {
	return func(k string) string { return vars[k] }
}

func TestLoad(t *testing.T) {
	c, err := config.Load(env(map[string]string{"MONGODB_URI": "mongodb://localhost", "FLAGS_IDENTITY_URL": "http://localhost:8180/api/identity"}))
	if err != nil {
		t.Fatal(err)
	}
	if c.Port != 8182 || c.MongoDatabase != "flags" || c.LogLevel != slog.LevelInfo {
		t.Fatalf("config = %+v", c)
	}
	c, err = config.Load(env(map[string]string{
		"MONGODB_URI": "mongodb://localhost", "FLAGS_IDENTITY_URL": "https://x.example/api/identity",
		"MONGODB_DATABASE": "f", "PORT": "9000", "LOG_LEVEL": "warn",
	}))
	if err != nil || c.Port != 9000 || c.MongoDatabase != "f" || c.LogLevel != slog.LevelWarn {
		t.Fatalf("config = %+v %v", c, err)
	}
}

func TestErrors(t *testing.T) {
	_, err := config.Load(env(map[string]string{"FLAGS_IDENTITY_URL": "identity", "PORT": "0", "LOG_LEVEL": "loud"}))
	for _, want := range []string{"MONGODB_URI", "FLAGS_IDENTITY_URL", "PORT", "LOG_LEVEL"} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("error doesn't mention %s: %v", want, err)
		}
	}
}

func TestLimits(t *testing.T) {
	vars := map[string]string{"MONGODB_URI": "mongodb://localhost", "FLAGS_IDENTITY_URL": "https://x.example/api/identity",
		"FLAGS_MAX_PROJECTS": "3", "FLAGS_MAX_FLAGS": "200", "FLAGS_MAX_SDK_KEYS": "10", "FLAGS_MAX_REQUESTS_PER_SECOND": "20"}
	c, err := config.Load(env(vars))
	if want := (flags.Limits{Projects: 3, Flags: 200, SDKKeys: 10, RequestsPerSecond: 20}); err != nil || c.Limits != want {
		t.Errorf("limits = %+v, %v", c.Limits, err)
	}
	vars["FLAGS_MAX_PROJECTS"], vars["FLAGS_MAX_FLAGS"] = "0", "lots"
	if _, err := config.Load(env(vars)); err == nil || !strings.Contains(err.Error(), "FLAGS_MAX_PROJECTS") || !strings.Contains(err.Error(), "FLAGS_MAX_FLAGS") {
		t.Errorf("bad limits: %v", err)
	}
}
