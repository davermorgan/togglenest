package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/davermorgan/togglenest/services/flags/internal/api"
	"github.com/davermorgan/togglenest/services/flags/internal/flags"
)

// Problems the service returns from its management operations (RFC 9457).
// code is what clients act on. OFREP's operations answer in OFREP's own
// shapes instead (ofrep.go).

// problem builds a Problem whose type is the code in kebab case, like paths
// (api/README.md): version_conflict is /problems/version-conflict.
func problem(status int, code, title string) api.Problem {
	return api.Problem{Type: "/problems/" + strings.ReplaceAll(code, "_", "-"), Title: title, Status: status, Code: code}
}

type fieldError = struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

func validationFailed(fields []fieldError) api.Problem {
	p := problem(http.StatusBadRequest, "validation_failed", "The request isn't valid")
	if len(fields) > 0 {
		p.Errors = &fields
	}
	return p
}

func fromValidationError(ve *flags.ValidationError) api.Problem {
	fields := make([]fieldError, 0, len(ve.Fields))
	for _, f := range ve.Fields {
		fields = append(fields, fieldError{Field: f.Field, Message: f.Message})
	}
	return validationFailed(fields)
}

func invalidCursor() api.Problem {
	return validationFailed([]fieldError{{Field: "cursor", Message: "isn't a cursor from a previous page"}})
}

func notFound() api.Problem {
	return problem(http.StatusNotFound, "not_found", "There's nothing here")
}

func notMember() api.Problem {
	return problem(http.StatusForbidden, "not_member", "You're not in that organisation")
}

func flagExists() api.Problem {
	return problem(http.StatusConflict, "flag_exists", "The project already has a flag with that key")
}

// refused is the answer to anything an operator has stopped (ADR 0030), or
// that's over a limit (ADR 0032), whichever operation it was.
func refused(err error) (api.Problem, bool) {
	var limit *flags.LimitError
	switch {
	case errors.As(err, &limit):
		return problem(http.StatusConflict, "limit_reached", limit.Error()), true
	case errors.Is(err, flags.ErrAccountSuspended):
		return problem(http.StatusForbidden, "account_suspended", "Your account is suspended"), true
	case errors.Is(err, flags.ErrOrganisationSuspended):
		return problem(http.StatusForbidden, "organisation_suspended", "The organisation is suspended, so nothing in it can be changed"), true
	}
	return api.Problem{}, false
}

func alreadyRevoked() api.Problem {
	return problem(http.StatusConflict, "already_revoked", "That key has already been revoked")
}

func versionConflict() api.Problem {
	return problem(http.StatusConflict, "version_conflict", "This flag has changed since you started")
}

// Responses for things outside the spec's documented errors.

func methodNotAllowed() api.Problem {
	return problem(http.StatusMethodNotAllowed, "method_not_allowed", "That method isn't allowed here")
}

func tooLarge() api.Problem {
	return problem(http.StatusRequestEntityTooLarge, "too_large", "The request is too large")
}

func internalError() api.Problem {
	return problem(http.StatusInternalServerError, "internal", "Something went wrong")
}

func writeProblem(w http.ResponseWriter, p api.Problem) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(p.Status)
	_ = json.NewEncoder(w).Encode(p)
}
