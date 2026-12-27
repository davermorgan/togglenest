// Package httpapi serves the identity API (api/identity/openapi.yaml) over
// HTTP, using the server code generated in package api.
package httpapi

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"

	"github.com/davermorgan/togglenest/libs/go/caller"
	"github.com/davermorgan/togglenest/libs/go/onbehalf"
	"github.com/davermorgan/togglenest/libs/go/telemetry"
	"github.com/davermorgan/togglenest/services/identity/internal/accounts"
	"github.com/davermorgan/togglenest/services/identity/internal/api"
)

// BasePath is where the gateway sends the service's requests: the spec's
// server URL. Locations in responses start with it.
const BasePath = "/identity"

// MaxBodyBytes is the largest request body accepted.
const MaxBodyBytes = 64 << 10

// Scope names the service's spans and metrics.
const Scope = "github.com/davermorgan/togglenest/services/identity"

// OrganisationID is the attribute for the organisation a request is about
// (docs/development/observability.md).
const OrganisationID = attribute.Key("togglenest.organisation.id")

// NewHandler returns the service's HTTP handler. Every request goes through,
// in order: tracing, recovering from panics, reading the caller from
// X-User-Id, limiting the body size, and validating against the spec.
func NewHandler(svc *accounts.Service, log *slog.Logger) (http.Handler, error) {
	validate, err := validator(log)
	if err != nil {
		return nil, err
	}
	s, err := newServer(svc, log)
	if err != nil {
		return nil, err
	}
	strict := api.NewStrictHandlerWithOptions(s, []api.StrictMiddlewareFunc{s.notSuspended, operation}, api.StrictHTTPServerOptions{
		RequestErrorHandlerFunc: func(w http.ResponseWriter, r *http.Request, err error) {
			// Bodies are already checked against the spec, so this is rare.
			writeProblem(w, validationFailed([]fieldError{{Field: "", Message: err.Error()}}))
		},
		ResponseErrorHandlerFunc: func(w http.ResponseWriter, r *http.Request, err error) {
			if p, ok := suspended(err); ok {
				writeProblem(w, p)
				return
			}
			telemetry.Error(r.Context(), err)
			log.ErrorContext(r.Context(), "request failed", "method", r.Method, "path", r.URL.Path, "error", err)
			writeProblem(w, internalError())
		},
	})
	routes := api.HandlerWithOptions(strict, api.StdHTTPServerOptions{
		BaseURL: BasePath,
		ErrorHandlerFunc: func(w http.ResponseWriter, r *http.Request, err error) {
			writeProblem(w, validationFailed([]fieldError{{Field: "", Message: err.Error()}}))
		},
	})

	var h http.Handler = routes
	h = validate(h)
	h = limitBody(h)
	h = caller.Middleware(onbehalfOfOperators(h))
	h = recoverer(log, h)
	h = telemetry.Middleware(h)
	return h, nil
}

// operation names each request's span after its operation in the spec.
func operation(f api.StrictHandlerFunc, operationID string) api.StrictHandlerFunc {
	return func(ctx context.Context, w http.ResponseWriter, r *http.Request, req any) (any, error) {
		telemetry.Operation(ctx, operationID, r.Pattern)
		return f(ctx, w, r, req)
	}
}

// notSuspended refuses callers who operators have stopped (ADR 0030),
// whatever they ask for but their own account, which says why.
func (s *server) notSuspended(f api.StrictHandlerFunc, operationID string) api.StrictHandlerFunc {
	return func(ctx context.Context, w http.ResponseWriter, r *http.Request, req any) (any, error) {
		if operationID != "GetMe" {
			if err := s.svc.CheckAccount(ctx, callerID(ctx)); err != nil {
				return nil, err
			}
		}
		return f(ctx, w, r, req)
	}
}

// onbehalfOfOperators keeps the caller's token for the operator operations
// that call the flags service. Nothing else here calls another service.
func onbehalfOfOperators(next http.Handler) http.Handler {
	keep := onbehalf.Middleware(next)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, BasePath+"/operator/") {
			keep.ServeHTTP(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func limitBody(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, MaxBodyBytes)
		next.ServeHTTP(w, r)
	})
}

func recoverer(log *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if v := recover(); v != nil {
				if v == http.ErrAbortHandler {
					panic(v)
				}
				telemetry.Error(r.Context(), fmt.Errorf("panic: %v", v))
				log.ErrorContext(r.Context(), "panic", "method", r.Method, "path", r.URL.Path, "panic", v)
				writeProblem(w, internalError())
			}
		}()
		next.ServeHTTP(w, r)
	})
}

// server implements the generated api.StrictServerInterface.
type server struct {
	svc         *accounts.Service
	log         *slog.Logger
	joined      metric.Int64Counter
	invited     metric.Int64Counter
	teamInvited metric.Int64Counter
	members     metric.Int64Counter
	actions     metric.Int64Counter
}

func newServer(svc *accounts.Service, log *slog.Logger) (*server, error) {
	m := otel.Meter(Scope)
	s := &server{svc: svc, log: log}
	var err error
	if s.joined, err = m.Int64Counter("togglenest.identity.accounts.joined", metric.WithUnit("{account}"), metric.WithDescription("Accounts made by joining, by whether an invite code was used.")); err != nil {
		return nil, err
	}
	if s.invited, err = m.Int64Counter("togglenest.identity.invite_codes.created", metric.WithUnit("{code}"), metric.WithDescription("Invite codes made by operators.")); err != nil {
		return nil, err
	}
	if s.teamInvited, err = m.Int64Counter("togglenest.identity.team_invites.created", metric.WithUnit("{invite}"), metric.WithDescription("Team invites made by organisations' owners.")); err != nil {
		return nil, err
	}
	if s.members, err = m.Int64Counter("togglenest.identity.members.changes", metric.WithUnit("{change}"), metric.WithDescription("Changes to who's in an organisation, by what changed.")); err != nil {
		return nil, err
	}
	if s.actions, err = m.Int64Counter("togglenest.identity.operator.actions", metric.WithUnit("{action}"), metric.WithDescription("Things operators did, by action.")); err != nil {
		return nil, err
	}
	return s, nil
}

var _ api.StrictServerInterface = (*server)(nil)

// callerID is set on every operation: caller.Middleware rejects requests
// without one.
func callerID(ctx context.Context) string {
	id, _ := caller.FromContext(ctx)
	return id
}

// signedIn is the caller, and how strongly they signed in.
func signedIn(ctx context.Context) accounts.Caller {
	return accounts.Caller{ID: callerID(ctx), ACR: caller.ACR(ctx)}
}

func (s *server) accountOrganisations(ms []accounts.Membership) []api.AccountOrganisation {
	orgs := make([]api.AccountOrganisation, 0, len(ms))
	for _, m := range ms {
		orgs = append(orgs, api.AccountOrganisation{Id: m.OrganisationID, Name: m.OrganisationName, Role: api.Role(m.Role), Suspended: s.suspended(m.OrganisationStanding)})
	}
	return orgs
}

func (s *server) account(a accounts.Account, ms []accounts.Membership) api.Account {
	return api.Account{Suspended: s.suspended(a.Standing), Id: a.ID, DisplayName: a.DisplayName, Operator: s.svc.IsOperator(a.ID), CreatedAt: a.CreatedAt, Organisations: s.accountOrganisations(ms)}
}

func (s *server) GetMe(ctx context.Context, _ api.GetMeRequestObject) (api.GetMeResponseObject, error) {
	a, ms, err := s.svc.Me(ctx, callerID(ctx))
	if errors.Is(err, accounts.ErrNotJoined) {
		return api.GetMe404ApplicationProblemPlusJSONResponse(notJoined()), nil
	}
	if err != nil {
		return nil, err
	}
	return api.GetMe200JSONResponse(s.account(a, ms)), nil
}

func (s *server) Join(ctx context.Context, req api.JoinRequestObject) (api.JoinResponseObject, error) {
	in := accounts.JoinInput{DisplayName: req.Body.DisplayName}
	if req.Body.OrganisationName != nil {
		in.OrganisationName = *req.Body.OrganisationName
	}
	if req.Body.InviteCode != nil {
		in.InviteCode = *req.Body.InviteCode
	}
	a, ms, err := s.svc.Join(ctx, callerID(ctx), in)
	switch {
	case errors.Is(err, accounts.ErrInviteRequired):
		return api.Join403ApplicationProblemPlusJSONResponse(inviteRequired()), nil
	case errors.Is(err, accounts.ErrInviteInvalid):
		s.log.InfoContext(ctx, "invite code refused")
		return api.Join403ApplicationProblemPlusJSONResponse(inviteInvalid()), nil
	case errors.Is(err, accounts.ErrAlreadyJoined):
		return api.Join409ApplicationProblemPlusJSONResponse(alreadyJoined()), nil
	case errors.Is(err, accounts.ErrOrganisationFull):
		return api.Join409ApplicationProblemPlusJSONResponse(organisationFull()), nil
	case err != nil:
		return nil, err
	}
	ctx = telemetry.With(ctx, OrganisationID.String(ms[0].OrganisationID.String()))
	s.joined.Add(ctx, 1, metric.WithAttributes(attribute.Bool("togglenest.identity.invited", in.InviteCode != "" && !s.svc.IsOperator(a.ID))))
	s.log.InfoContext(ctx, "joined")
	if len(ms) > 1 { // with a team invite
		s.memberChanged(ctx, "joined")
	}
	loc := BasePath + "/me"
	return api.Join201JSONResponse{Body: s.account(a, ms), Headers: api.Join201ResponseHeaders{Location: &loc}}, nil
}

func (s *server) GetMembership(ctx context.Context, req api.GetMembershipRequestObject) (api.GetMembershipResponseObject, error) {
	ctx = telemetry.With(ctx, OrganisationID.String(req.OrganisationId.String()))
	m, err := s.svc.Membership(ctx, callerID(ctx), req.OrganisationId)
	if errors.Is(err, accounts.ErrNotMember) {
		return api.GetMembership404ApplicationProblemPlusJSONResponse(notMember()), nil
	}
	if err != nil {
		return nil, err
	}
	stopped := s.svc.Stopped(m.OrganisationStanding)
	return api.GetMembership200JSONResponse{OrganisationSuspended: &stopped, OrganisationId: m.OrganisationID, AccountId: m.AccountID, Role: api.Role(m.Role)}, nil
}
