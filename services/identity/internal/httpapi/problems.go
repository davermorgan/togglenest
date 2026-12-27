package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/davermorgan/togglenest/services/identity/internal/accounts"
	"github.com/davermorgan/togglenest/services/identity/internal/api"
)

// Problems the service returns (RFC 9457). code is what clients act on.

// problem builds a Problem whose type is the code in kebab case, like paths
// (api/README.md): invite_required is /problems/invite-required.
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

func invalidCursor() api.Problem {
	return validationFailed([]fieldError{{Field: "cursor", Message: "isn't a cursor from a previous page"}})
}

func notJoined() api.Problem {
	return problem(http.StatusNotFound, "not_joined", "You haven't joined yet")
}

// noAccount is notJoined for an operator looking for someone else.
func noAccount() api.Problem {
	return problem(http.StatusNotFound, "not_joined", "There's no such account")
}

func alreadyJoined() api.Problem {
	return problem(http.StatusConflict, "already_joined", "You've already joined")
}

func inviteRequired() api.Problem {
	return problem(http.StatusForbidden, "invite_required", "You need an invite code to join")
}

func inviteInvalid() api.Problem {
	return problem(http.StatusForbidden, "invite_invalid", "That invite code can't be used")
}

// suspended is the answer to anything an operator has stopped (ADR 0030),
// whichever operation it was.
func suspended(err error) (api.Problem, bool) {
	switch {
	case errors.Is(err, accounts.ErrAccountSuspended):
		return problem(http.StatusForbidden, "account_suspended", "Your account is suspended"), true
	case errors.Is(err, accounts.ErrOrganisationSuspended):
		return problem(http.StatusForbidden, "organisation_suspended", "The organisation is suspended, so nothing in it can be changed"), true
	}
	return api.Problem{}, false
}

func noticeEnded() api.Problem {
	return problem(http.StatusConflict, "notice_ended", "That notice has ended")
}

func notSuspended() api.Problem {
	return problem(http.StatusConflict, "not_suspended", "It isn't suspended")
}

func isOperator() api.Problem {
	return problem(http.StatusConflict, "is_operator", "They run this Togglenest, which only its configuration can change")
}

func onlyOwnerOfTeam() api.Problem {
	return problem(http.StatusConflict, "last_owner", "They're the only owner of an organisation that others are in: make someone else an owner, or remove it, first")
}

func removalUnfinished() api.Problem {
	return problem(http.StatusServiceUnavailable, "removal_unfinished", "The projects and flags couldn't be deleted, so it's only been locked. Try again to finish")
}

func inviteSpent() api.Problem {
	return problem(http.StatusConflict, "invite_spent", "That code has been used or revoked, or has expired")
}

func notMember() api.Problem {
	return problem(http.StatusNotFound, "not_member", "There's no such organisation")
}

func notOwner() api.Problem {
	return problem(http.StatusForbidden, "not_owner", "Only the organisation's owners can do that")
}

func lastOwner() api.Problem {
	return problem(http.StatusConflict, "last_owner", "An organisation needs an owner: make someone else one first")
}

func alreadyOwner() api.Problem {
	return problem(http.StatusConflict, "already_owner", "They're an owner already")
}

func alreadyMember() api.Problem {
	return problem(http.StatusConflict, "already_member", "You're already in that organisation")
}

func organisationFull() api.Problem {
	return problem(http.StatusConflict, "organisation_full", "That organisation has no room for anyone else")
}

// noRoomToInvite is organisationFull for the owner inviting someone.
func noRoomToInvite() api.Problem {
	return problem(http.StatusConflict, "organisation_full", "There's no room for anyone else, counting the invites waiting")
}

func tooManyInvites() api.Problem {
	return problem(http.StatusConflict, "too_many_invites", "Too many invites are waiting: withdraw one first")
}

func notOperator() api.Problem {
	return problem(http.StatusForbidden, "not_operator", "Only operators can do that")
}

// stepUp tells an operator's app what to ask the identity provider for.
func stepUp(acr []string) api.Problem {
	p := problem(http.StatusForbidden, "step_up_required", "Sign in again, more securely, to do that")
	values := strings.Join(acr, " ")
	p.AcrValues = &values
	return p
}

// notFound is for paths the spec doesn't have, or path parameters that
// can't be valid.
func notFound() api.Problem {
	return problem(http.StatusNotFound, "not_found", "There's nothing here")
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
