package gateway

import (
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

// Config comes from environment variables only (ADR 0004).
type Config struct {
	// Port: PORT, default 8080.
	Port int
	// Issuer: OIDC_ISSUER, the iss tokens must have. Required.
	Issuer string
	// JWKSURL: OIDC_JWKS_URL, where to get signing keys. Default: the issuer's /jwks.
	JWKSURL string
	// Audience: OIDC_AUDIENCE, the web app's client ID. Required.
	Audience string
	// Routes: ROUTES, comma-separated service=url pairs, e.g.
	// flags=http://host.docker.internal:8182. Required.
	Routes []Route
	// Open: OPEN, comma-separated paths under /api/<service>/ that any
	// method reaches with no token, and so with no X-User-Id, as API
	// Gateway's routes without an authorizer do. The service authenticates
	// them itself, like OFREP's SDK keys (ADR 0007). Each covers the path
	// and everything under it. E.g. /api/flags/ofrep. Optional.
	Open []string
	// CORSOrigins: CORS_ORIGINS, comma-separated origins that browsers on
	// other sites may call the open paths from, or * for any (ADR 0007).
	// Optional: none.
	CORSOrigins []string
}

func LoadConfig(getenv func(string) string) (Config, error) {
	c := Config{
		Port:     8080,
		Issuer:   getenv("OIDC_ISSUER"),
		JWKSURL:  getenv("OIDC_JWKS_URL"),
		Audience: getenv("OIDC_AUDIENCE"),
	}
	var errs []error
	if c.Issuer == "" {
		errs = append(errs, errors.New("OIDC_ISSUER is required"))
	} else if c.JWKSURL == "" {
		c.JWKSURL = strings.TrimSuffix(c.Issuer, "/") + "/jwks"
	}
	if c.Audience == "" {
		errs = append(errs, errors.New("OIDC_AUDIENCE is required"))
	}
	if v := getenv("PORT"); v != "" {
		p, err := strconv.Atoi(v)
		if err != nil || p < 1 || p > 65535 {
			errs = append(errs, fmt.Errorf("PORT %q isn't a port number", v))
		}
		c.Port = p
	}

	routes := getenv("ROUTES")
	if strings.TrimSpace(routes) == "" {
		errs = append(errs, errors.New("ROUTES is required, e.g. flags=http://localhost:8182"))
	}
	for pair := range strings.SplitSeq(routes, ",") {
		pair = strings.TrimSpace(pair)
		if pair == "" {
			continue
		}
		name, target, ok := strings.Cut(pair, "=")
		u, err := url.Parse(target)
		if !ok || name == "" || strings.Contains(name, "/") || err != nil || u.Scheme == "" || u.Host == "" {
			errs = append(errs, fmt.Errorf("ROUTES entry %q isn't service=http://host:port", pair))
			continue
		}
		c.Routes = append(c.Routes, Route{Service: name, Target: u})
	}
	for p := range strings.SplitSeq(getenv("OPEN"), ",") {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		rest, isAPI := strings.CutPrefix(p, Prefix+"/")
		name, under, _ := strings.Cut(rest, "/")
		known := slices.ContainsFunc(c.Routes, func(r Route) bool { return r.Service == name })
		if !isAPI || strings.HasSuffix(p, "/") || under == "" || !known {
			errs = append(errs, fmt.Errorf("OPEN entry %q isn't a path under one of ROUTES' services, like /api/flags/ofrep", p))
			continue
		}
		c.Open = append(c.Open, p)
	}
	for o := range strings.SplitSeq(getenv("CORS_ORIGINS"), ",") {
		o = strings.TrimSpace(o)
		if o == "" {
			continue
		}
		if u, err := url.Parse(o); o != "*" && (err != nil || u.Scheme == "" || u.Host == "" || u.Path != "") {
			errs = append(errs, fmt.Errorf("CORS_ORIGINS entry %q isn't an origin like https://app.example.com, or *", o))
			continue
		}
		c.CORSOrigins = append(c.CORSOrigins, o)
	}
	return c, errors.Join(errs...)
}
