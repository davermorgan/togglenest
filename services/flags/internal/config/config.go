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
