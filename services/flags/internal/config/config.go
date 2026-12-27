// Package config reads the service's settings from environment variables
// only, so the same build runs in Docker Compose and on Lambda (ADR 0004).
// .env.example lists them.
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strconv"
	"strings"

	"github.com/davermorgan/togglenest/services/flags/internal/flags"
)

type Config struct {
	// Port to listen on when running as an HTTP server. PORT, default 8182.
	Port int
	// MongoURI: MONGODB_URI. Required.
	MongoURI string
	// MongoDatabase: MONGODB_DATABASE, default flags.
	MongoDatabase string
	// IdentityURL is the identity API's base URL through the gateway, asked
	// who belongs to which organisation (ADR 0005), e.g.
	// http://localhost:8180/api/identity. FLAGS_IDENTITY_URL. Required.
	IdentityURL string
	// Limits are what each organisation can have, unless an operator gave it
	// its own (ADR 0032): FLAGS_MAX_PROJECTS, FLAGS_MAX_FLAGS,
	// FLAGS_MAX_SDK_KEYS and FLAGS_MAX_REQUESTS_PER_SECOND. None by default.
	Limits flags.Limits
	// LogLevel is debug, info, warn or error. LOG_LEVEL, default info.
	LogLevel slog.Level
}

// Load reads the config using getenv (os.Getenv outside tests).
func Load(getenv func(string) string) (Config, error) {
	c := Config{
		Port:          8182,
		MongoURI:      getenv("MONGODB_URI"),
		MongoDatabase: getenv("MONGODB_DATABASE"),
		IdentityURL:   getenv("FLAGS_IDENTITY_URL"),
		LogLevel:      slog.LevelInfo,
	}
	var errs []error
	if c.MongoURI == "" {
		errs = append(errs, errors.New("MONGODB_URI is required"))
	}
	if c.MongoDatabase == "" {
		c.MongoDatabase = "flags"
	}
	if u, err := url.Parse(c.IdentityURL); c.IdentityURL == "" || err != nil || u.Scheme == "" || u.Host == "" {
		errs = append(errs, fmt.Errorf("FLAGS_IDENTITY_URL %q isn't a URL like http://localhost:8180/api/identity", c.IdentityURL))
	}
	for name, limit := range map[string]*int{
		"FLAGS_MAX_PROJECTS": &c.Limits.Projects, "FLAGS_MAX_FLAGS": &c.Limits.Flags,
		"FLAGS_MAX_SDK_KEYS": &c.Limits.SDKKeys, "FLAGS_MAX_REQUESTS_PER_SECOND": &c.Limits.RequestsPerSecond,
	} {
		v := getenv(name)
		if v == "" {
			continue
		}
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 1_000_000 {
			errs = append(errs, fmt.Errorf("%s %q isn't a number from 1 to 1000000: leave it out for no limit", name, v))
		}
		*limit = n
	}
	if v := getenv("PORT"); v != "" {
		p, err := strconv.Atoi(v)
		if err != nil || p < 1 || p > 65535 {
			errs = append(errs, fmt.Errorf("PORT %q isn't a port number", v))
		}
		c.Port = p
	}
	if v := getenv("LOG_LEVEL"); v != "" {
		if err := c.LogLevel.UnmarshalText([]byte(strings.ToUpper(v))); err != nil {
			errs = append(errs, fmt.Errorf("LOG_LEVEL %q isn't debug, info, warn or error", v))
		}
	}
	return c, errors.Join(errs...)
}
