// Package httpapi serves the identity API (api/identity/openapi.yaml) over
// HTTP, using the server code generated in package api.
package httpapi

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"

	"github.com/davermorgan/togglenest/libs/go/caller"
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
	strict := api.NewStrictHandlerWithOptions(s, []api.StrictMiddlewareFunc{operation}, api.StrictHTTPServerOptions{
		RequestErrorHandlerFunc: func(w http.ResponseWriter, r *http.Request, err error) {
			// Bodies are already checked against the spec, so this is rare.
			writeProblem(w, validationFailed([]fieldError{{Field: "", Message: err.Error()}}))
		},
		ResponseErrorHandlerFunc: func(w http.ResponseWriter, r *http.Request, err error) {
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
	h = caller.Middleware(h)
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

func (s *server) account(a accounts.Account, ms []accounts.Membership) api.Account {
	orgs := make([]api.AccountOrganisation, 0, len(ms))
	for _, m := range ms {
		orgs = append(orgs, api.AccountOrganisation{Id: m.OrganisationID, Name: m.OrganisationName, Role: api.Role(m.Role)})
	}
	return api.Account{Id: a.ID, DisplayName: a.DisplayName, Operator: s.svc.IsOperator(a.ID), CreatedAt: a.CreatedAt, Organisations: orgs}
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
	return api.GetMembership200JSONResponse{OrganisationId: m.OrganisationID, AccountId: m.AccountID, Role: api.Role(m.Role)}, nil
}

func (s *server) CreateInviteCode(ctx context.Context, req api.CreateInviteCodeRequestObject) (api.CreateInviteCodeResponseObject, error) {
	var note string
	var days int
	if req.Body.Note != nil {
		note = *req.Body.Note
	}
	if req.Body.ExpiresInDays != nil {
		days = *req.Body.ExpiresInDays
	}
	c, err := s.svc.CreateInviteCode(ctx, signedIn(ctx), note, days)
	if p, ok := s.refused(err); ok {
		return api.CreateInviteCode403ApplicationProblemPlusJSONResponse{NotOperatorApplicationProblemPlusJSONResponse: p}, nil
	}
	if err != nil {
		return nil, err
	}
	s.invited.Add(ctx, 1)
	s.acted(ctx, accounts.InviteCodeCreated)
	s.log.InfoContext(ctx, "invite code created", "expiresAt", c.ExpiresAt)
	return api.CreateInviteCode201JSONResponse(inviteCode(c)), nil
}

func (s *server) ListInviteCodes(ctx context.Context, req api.ListInviteCodesRequestObject) (api.ListInviteCodesResponseObject, error) {
	limit, cursor := 20, ""
	if req.Params.Limit != nil {
		limit = *req.Params.Limit
	}
	if req.Params.Cursor != nil {
		cursor = *req.Params.Cursor
	}
	page, err := s.svc.InviteCodes(ctx, signedIn(ctx), limit, cursor)
	if p, ok := s.refused(err); ok {
		return api.ListInviteCodes403ApplicationProblemPlusJSONResponse{NotOperatorApplicationProblemPlusJSONResponse: p}, nil
	}
	switch {
	case errors.Is(err, accounts.ErrInvalidCursor):
		return api.ListInviteCodes400ApplicationProblemPlusJSONResponse{ValidationFailedApplicationProblemPlusJSONResponse: api.ValidationFailedApplicationProblemPlusJSONResponse(invalidCursor())}, nil
	case err != nil:
		return nil, err
	}
	out := api.ListInviteCodes200JSONResponse{Items: make([]api.InviteCode, 0, len(page.Items))}
	for _, c := range page.Items {
		out.Items = append(out.Items, inviteCode(c))
	}
	if page.NextCursor != "" {
		out.NextCursor = &page.NextCursor
	}
	return out, nil
}

func inviteCode(c accounts.InviteCode) api.InviteCode {
	out := api.InviteCode{Code: accounts.FormatCode(c.Code), CreatedAt: c.CreatedAt, ExpiresAt: c.ExpiresAt, UsedAt: c.UsedAt}
	if c.Note != "" {
		out.Note = &c.Note
	}
	return out
}
