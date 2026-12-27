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

	"github.com/davermorgan/togglenest/libs/go/caller"
	"github.com/davermorgan/togglenest/services/identity/internal/accounts"
)

type Config struct {
	// Port to listen on when running as an HTTP server. PORT, default 8181.
	Port int
	// MongoURI: MONGODB_URI. Required.
	MongoURI string
	// MongoDatabase: MONGODB_DATABASE, default identity.
	MongoDatabase string
	// SignUp: IDENTITY_SIGN_UP, invite (default) or open (ADR 0006).
	SignUp accounts.SignUp
	// Operators: IDENTITY_OPERATORS, comma-separated subs of the people who
	// run this deployment. They can join without a code, and make codes.
	Operators []string
	// OperatorACR: IDENTITY_OPERATOR_ACR, comma-separated acr values strong
	// enough for operator operations (ADR 0029). Any sign-in will do if empty.
	OperatorACR []string
	// MaxMembers: IDENTITY_MAX_MEMBERS, how many people an organisation can
	// have, from 1 to 100 (default), counting invites waiting (ADR 0028).
	MaxMembers int
	// FlagsURL: IDENTITY_FLAGS_URL, the flags API through the gateway, like
	// http://localhost:8180/api/flags. Without it, operators can't remove
	// accounts and organisations (ADR 0030).
	FlagsURL string
	// SDKURL: IDENTITY_SDK_URL, the base URL apps ask for flags at, shown to
	// operators (ADR 0034).
	SDKURL string
	// Links: IDENTITY_LINKS, to the tools that watch this deployment, shown
	// to operators: one a line, a name and then a URL (ADR 0034).
	Links []accounts.Link
	// LogLevel is debug, info, warn or error. LOG_LEVEL, default info.
	LogLevel slog.Level
}

// Load reads the config using getenv (os.Getenv outside tests).
func Load(getenv func(string) string) (Config, error) {
	c := Config{
		Port:          8181,
		MongoURI:      getenv("MONGODB_URI"),
		MongoDatabase: getenv("MONGODB_DATABASE"),
		SignUp:        accounts.ByInvite,
		MaxMembers:    accounts.MaxMembers,
		LogLevel:      slog.LevelInfo,
	}
	var errs []error
	if c.MongoURI == "" {
		errs = append(errs, errors.New("MONGODB_URI is required"))
	}
	if c.MongoDatabase == "" {
		c.MongoDatabase = "identity"
	}
	if v := getenv("PORT"); v != "" {
		p, err := strconv.Atoi(v)
		if err != nil || p < 1 || p > 65535 {
			errs = append(errs, fmt.Errorf("PORT %q isn't a port number", v))
		}
		c.Port = p
	}
	switch v := accounts.SignUp(strings.ToLower(strings.TrimSpace(getenv("IDENTITY_SIGN_UP")))); v {
	case "":
	case accounts.ByInvite, accounts.Open:
		c.SignUp = v
	default:
		errs = append(errs, fmt.Errorf("IDENTITY_SIGN_UP %q isn't invite or open", v))
	}
	if v := getenv("IDENTITY_MAX_MEMBERS"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > accounts.MaxMembers {
			errs = append(errs, fmt.Errorf("IDENTITY_MAX_MEMBERS %q isn't a number from 1 to %d", v, accounts.MaxMembers))
		}
		c.MaxMembers = n
	}
	if c.FlagsURL = strings.TrimSpace(getenv("IDENTITY_FLAGS_URL")); c.FlagsURL != "" {
		if u, err := url.Parse(c.FlagsURL); err != nil || u.Host == "" || u.Scheme != "http" && u.Scheme != "https" {
			errs = append(errs, fmt.Errorf("IDENTITY_FLAGS_URL %q isn't an http or https URL", c.FlagsURL))
		}
	}
	if c.SDKURL = strings.TrimSpace(getenv("IDENTITY_SDK_URL")); c.SDKURL != "" && !webAddress(c.SDKURL) {
		errs = append(errs, fmt.Errorf("IDENTITY_SDK_URL %q isn't an http or https URL", c.SDKURL))
	}
	for line := range strings.Lines(getenv("IDENTITY_LINKS")) {
		words := strings.Fields(line)
		if len(words) == 0 {
			continue
		}
		last := len(words) - 1
		// Not the line itself: it could have a password in it.
		if last == 0 || !webAddress(words[last]) {
			errs = append(errs, errors.New("an IDENTITY_LINKS line isn't a name and then an http or https URL without a password"))
			continue
		}
		c.Links = append(c.Links, accounts.Link{Name: strings.Join(words[:last], " "), URL: words[last]})
	}
	for sub := range strings.SplitSeq(getenv("IDENTITY_OPERATORS"), ",") {
		sub = strings.TrimSpace(sub)
		if sub == "" {
			continue
		}
		if !caller.Valid(sub) {
			errs = append(errs, fmt.Errorf("IDENTITY_OPERATORS entry %q isn't a subject", sub))
			continue
		}
		c.Operators = append(c.Operators, sub)
	}
	for acr := range strings.SplitSeq(getenv("IDENTITY_OPERATOR_ACR"), ",") {
		acr = strings.TrimSpace(acr)
		if acr == "" {
			continue
		}
		// They're sent as acr_values, separated by spaces.
		if strings.ContainsAny(acr, " \t") {
			errs = append(errs, fmt.Errorf("IDENTITY_OPERATOR_ACR entry %q has a space in it", acr))
			continue
		}
		c.OperatorACR = append(c.OperatorACR, acr)
	}
	if v := getenv("LOG_LEVEL"); v != "" {
		if err := c.LogLevel.UnmarshalText([]byte(strings.ToUpper(v))); err != nil {
			errs = append(errs, fmt.Errorf("LOG_LEVEL %q isn't debug, info, warn or error", v))
		}
	}
	return c, errors.Join(errs...)
}

// webAddress is whether v is an http or https URL with no sign-in in it.
func webAddress(v string) bool {
	u, err := url.Parse(v)
	return err == nil && u.Host != "" && u.User == nil && (u.Scheme == "http" || u.Scheme == "https")
}
