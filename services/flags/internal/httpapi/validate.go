package httpapi

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers"
	"github.com/getkin/kin-openapi/routers/gorillamux"

	"github.com/davermorgan/togglenest/services/flags/internal/api"
)

const uuidPattern = `^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`

func init() {
	// kin-openapi only checks the formats it's told about. Its own UUID
	// pattern stops at version 5; IDs here are version 7 (and Cognito's are 4).
	openapi3.DefineStringFormatValidator("uuid", openapi3.NewRegexpFormatValidator(uuidPattern))
}

// validator checks each request against the spec embedded in package api, so
// the limits in the spec (lengths, enums, required fields) are the ones
// enforced. Problems come back as 400 validation_failed, listing each field.
// An unknown path, or a path parameter that can't be an ID, is a 404: there's
// no such resource. Requests to OFREP's operations get OFREP's errors.
func validator(log *slog.Logger) (func(http.Handler) http.Handler, error) {
	doc, err := api.GetSwagger()
	if err != nil {
		return nil, fmt.Errorf("load spec: %w", err)
	}
	router, err := gorillamux.NewRouter(doc)
	if err != nil {
		return nil, fmt.Errorf("route spec: %w", err)
	}
	opts := &openapi3filter.Options{
		MultiError: true,
		// The gateway checks tokens; the caller middleware checks X-User-Id.
		AuthenticationFunc: openapi3filter.NoopAuthenticationFunc,
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			route, params, err := router.FindRoute(r)
			switch {
			case errors.Is(err, routers.ErrMethodNotAllowed):
				writeProblem(w, methodNotAllowed())
				return
			case err != nil:
				writeProblem(w, notFound())
				return
			}
			err = openapi3filter.ValidateRequest(r.Context(), &openapi3filter.RequestValidationInput{
				Request:    r,
				PathParams: params,
				Route:      route,
				Options:    opts,
			})
			if err != nil {
				if isOFREP(r.URL.Path) {
					// OFREP has its own error shapes (ADR 0001).
					writeOFREPInvalid(w, r, err)
					return
				}
				writeProblem(w, requestProblem(r.Context(), log, err))
				return
			}
			next.ServeHTTP(w, r)
		})
	}, nil
}

// requestProblem turns kin-openapi's errors into one Problem.
func requestProblem(ctx context.Context, log *slog.Logger, err error) api.Problem {
	var tooBig *http.MaxBytesError
	if errors.As(err, &tooBig) {
		return tooLarge()
	}
	var fields []fieldError
	pathParam := false
	collect(err, &fields, &pathParam)
	if pathParam {
		return notFound()
	}
	if len(fields) == 0 {
		log.WarnContext(ctx, "unrecognised validation error", "error", err)
		fields = []fieldError{{Field: "", Message: err.Error()}}
	}
	return validationFailed(fields)
}

// collect walks kin-openapi's error tree. It switches on concrete types
// rather than using errors.As, because openapi3.MultiError matches errors.As
// for any type one of its members has, which would skip a level.
func collect(err error, fields *[]fieldError, pathParam *bool) {
	switch e := err.(type) {
	case openapi3.MultiError:
		for _, m := range e {
			collect(m, fields, pathParam)
		}
	case *openapi3filter.RequestError:
		switch {
		case e.Parameter != nil && e.Parameter.In == openapi3.ParameterInPath:
			*pathParam = true
		case e.Parameter != nil:
			addSchemaErrors(e.Err, e.Parameter.Name, "isn't valid", fields)
		case e.RequestBody != nil:
			msg := "the body isn't valid JSON"
			if e.Err == nil || errors.Is(e.Err, openapi3filter.ErrInvalidRequired) {
				msg = "a body is needed"
			}
			addSchemaErrors(e.Err, "", msg, fields)
		default:
			*fields = append(*fields, fieldError{Field: "", Message: e.Error()})
		}
	case *openapi3.SchemaError:
		addSchemaErrors(e, "", e.Reason, fields)
	default:
		*fields = append(*fields, fieldError{Field: "", Message: err.Error()})
	}
}

// addSchemaErrors adds one field error per schema error in err, or one for
// field with fallback as its message if err has none.
func addSchemaErrors(err error, field, fallback string, fields *[]fieldError) {
	before := len(*fields)
	walkSchemaErrors(err, field, fields)
	if len(*fields) == before {
		*fields = append(*fields, fieldError{Field: field, Message: fallback})
	}
}

func walkSchemaErrors(err error, prefix string, fields *[]fieldError) {
	switch e := err.(type) {
	case *openapi3.SchemaError:
		field := joinField(prefix, e.JSONPointer())
		// allOf reports the branches that failed in Origin (with full paths):
		// report those instead.
		if e.Origin != nil {
			before := len(*fields)
			walkSchemaErrors(e.Origin, prefix, fields)
			if len(*fields) > before {
				return
			}
		}
		f := fieldError{Field: field, Message: e.Reason}
		if !slices.Contains(*fields, f) {
			*fields = append(*fields, f)
		}
	case openapi3.MultiError:
		for _, m := range e {
			walkSchemaErrors(m, prefix, fields)
		}
	case interface{ Unwrap() []error }:
		for _, m := range e.Unwrap() {
			walkSchemaErrors(m, prefix, fields)
		}
	case interface{ Unwrap() error }:
		walkSchemaErrors(e.Unwrap(), prefix, fields)
	}
}

// joinField writes a JSON pointer as variants.on.
func joinField(prefix string, pointer []string) string {
	var b strings.Builder
	b.WriteString(prefix)
	for _, p := range pointer {
		if p != "" && strings.Trim(p, "0123456789") == "" {
			b.WriteString("[" + p + "]")
			continue
		}
		if b.Len() > 0 {
			b.WriteByte('.')
		}
		b.WriteString(p)
	}
	return b.String()
}
