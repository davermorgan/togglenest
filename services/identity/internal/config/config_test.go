package config_test

import (
	"log/slog"
	"strings"
	"testing"

	"github.com/davermorgan/togglenest/services/identity/internal/accounts"
	"github.com/davermorgan/togglenest/services/identity/internal/config"
)

func env(vars map[string]string) func(string) string {
	return func(k string) string { return vars[k] }
}

func TestDefaults(t *testing.T) {
	c, err := config.Load(env(map[string]string{"MONGODB_URI": "mongodb://localhost"}))
	if err != nil {
		t.Fatal(err)
	}
	if c.Port != 8181 || c.MongoDatabase != "identity" || c.SignUp != accounts.ByInvite || c.MaxMembers != accounts.MaxMembers || c.LogLevel != slog.LevelInfo || len(c.Operators) != 0 {
		t.Fatalf("config = %+v", c)
	}
}

func TestEverything(t *testing.T) {
	c, err := config.Load(env(map[string]string{
		"MONGODB_URI": "mongodb://localhost", "MONGODB_DATABASE": "id", "PORT": "9000",
		"IDENTITY_SIGN_UP": " Open ", "IDENTITY_MAX_MEMBERS": "6", "IDENTITY_OPERATORS": "a, b,", "IDENTITY_OPERATOR_ACR": "urn:mfa, 3", "IDENTITY_FLAGS_URL": "https://flags.example/api/flags", "LOG_LEVEL": "debug",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if c.Port != 9000 || c.MongoDatabase != "id" || c.SignUp != accounts.Open || c.MaxMembers != 6 || c.LogLevel != slog.LevelDebug ||
		len(c.Operators) != 2 || len(c.OperatorACR) != 2 || c.OperatorACR[0] != "urn:mfa" || c.Operators[1] != "b" {
		t.Fatalf("config = %+v", c)
	}
}

func TestErrors(t *testing.T) {
	_, err := config.Load(env(map[string]string{
		"PORT": "eighty", "IDENTITY_SIGN_UP": "anyone", "IDENTITY_MAX_MEMBERS": "101", "IDENTITY_OPERATORS": "ok, not ok", "IDENTITY_OPERATOR_ACR": "m f a", "IDENTITY_FLAGS_URL": "gateway:8080", "LOG_LEVEL": "loud",
	}))
	for _, want := range []string{"MONGODB_URI", "PORT", "IDENTITY_SIGN_UP", "IDENTITY_MAX_MEMBERS", `"not ok"`, "IDENTITY_OPERATOR_ACR", "IDENTITY_FLAGS_URL", "LOG_LEVEL"} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("error doesn't mention %s: %v", want, err)
		}
	}
}
