package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/getkin/kin-openapi/openapi3"

	"github.com/davermorgan/togglenest/libs/go/telemetry"
	"github.com/davermorgan/togglenest/services/flags/internal/flags"
)

// OFREPPath is where the OpenFeature Remote Evaluation Protocol's operations
// are (ADR 0001). They're authenticated by SDK key, not by a signed-in user
// (ADR 0007), and answer in OFREP's shapes rather than Problem Details.
const OFREPPath = BasePath + "/ofrep/"

func isOFREP(path string) bool {
	return strings.HasPrefix(path, OFREPPath)
}

// APIKeyHeader is one of the two ways OFREP providers send a key; the other
// is Authorization: Bearer.
const APIKeyHeader = "X-API-Key"

type sdkKeyContext struct{}

// sdkKeys authenticates OFREP requests by their SDK key, and puts the key in
// the context. Without a valid one the answer is 401 with no body, as OFREP
// says.
func sdkKeys(svc *flags.Service, log *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		secret := r.Header.Get(APIKeyHeader)
		if secret == "" {
			if scheme, token, ok := strings.Cut(r.Header.Get("Authorization"), " "); ok && strings.EqualFold(scheme, "Bearer") {
				secret = strings.TrimSpace(token)
			}
		}
		key, err := svc.Authenticate(r.Context(), secret)
		if errors.Is(err, flags.ErrUnknownKey) {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if err != nil {
			telemetry.Error(r.Context(), err)
			log.ErrorContext(r.Context(), "couldn't check SDK key", "error", err)
			writeOFREPError(w, http.StatusInternalServerError, map[string]string{"errorDetails": "Something went wrong"})
			return
		}
		ctx := telemetry.With(r.Context(),
			ProjectID.String(key.ProjectID.String()), Environment.String(key.Environment), SDKKeyID.String(key.ID.String()))
		ctx = context.WithValue(ctx, sdkKeyContext{}, key)
		ok, retryAfter, asked := svc.Allow(ctx, key)
		request := flags.Requests{Single: 1}
		switch {
		case !ok:
			request = flags.Requests{Refused: 1}
		case strings.TrimSuffix(r.URL.Path, "/") == OFREPPath+"v1/evaluate/flags":
			request = flags.Requests{Bulk: 1}
		}
		saved := svc.CountRequest(ctx, key, request)
		defer func() {
			// Neither is this request's problem: both are tried again later.
			if err := asked(); err != nil && !errors.Is(err, flags.ErrNotFound) {
				telemetry.Error(ctx, err)
				log.WarnContext(ctx, "couldn't get the SDK key's rate; using the last one", "error", err)
			}
			if err := saved(); err != nil {
				telemetry.Error(ctx, err)
				log.WarnContext(ctx, "couldn't save evaluation counts; will try again", "error", err)
			}
		}()
		if !ok {
			w.Header().Set("Retry-After", strconv.Itoa(retryAfter))
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// sdkKey is the request's SDK key: set on every OFREP operation, since
// sdkKeys refuses requests without one.
func sdkKey(ctx context.Context) flags.SDKKey {
	k, _ := ctx.Value(sdkKeyContext{}).(flags.SDKKey)
	return k
}

// writeOFREPInvalid answers a request that doesn't match the spec as OFREP
// says: a single evaluation with its key and an error code, a bulk one with
// an error code only.
func writeOFREPInvalid(w http.ResponseWriter, r *http.Request, err error) {
	// A body that parsed but doesn't match the schema has a bad context;
	// anything else didn't parse.
	code := "PARSE_ERROR"
	var schema *openapi3.SchemaError
	if errors.As(err, &schema) {
		code = "INVALID_CONTEXT"
	}
	body := map[string]string{"errorCode": code, "errorDetails": "The request isn't a valid OFREP evaluation request"}
	if key, single := strings.CutPrefix(r.URL.Path, OFREPPath+"v1/evaluate/flags/"); single {
		body["key"] = key
	}
	writeOFREPError(w, http.StatusBadRequest, body)
}

func writeOFREPError(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
