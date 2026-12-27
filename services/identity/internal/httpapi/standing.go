package httpapi

import (
	"context"
	"errors"

	"github.com/davermorgan/togglenest/libs/go/telemetry"
	"github.com/davermorgan/togglenest/services/identity/internal/accounts"
	"github.com/davermorgan/togglenest/services/identity/internal/api"
)

// Suspending and removing accounts and organisations (ADR 0030). What's
// logged is the action's metric and the organisation: never the reason.

// suspended is how a standing is shown, or nil if nothing's stopped. There's
// no reason to give while something's being deleted.
func (s *server) suspended(st accounts.Standing) *api.Suspended {
	if !s.svc.Stopped(st) {
		return nil
	}
	out := &api.Suspended{}
	if now := s.svc.Suspended(st); now != nil {
		out.Reason, out.Until = &now.Reason, now.Until
	}
	return out
}

func untilPast() api.Problem {
	return validationFailed([]fieldError{{Field: "until", Message: "has to be in the future"}})
}

// unfinished records why a removal stopped part of the way: it has to be
// done again.
func (s *server) unfinished(ctx context.Context, err error) {
	telemetry.Error(ctx, err)
	s.log.ErrorContext(ctx, "removal unfinished", "error", err)
}

func (s *server) SuspendAccount(ctx context.Context, req api.SuspendAccountRequestObject) (api.SuspendAccountResponseObject, error) {
	err := s.svc.SuspendAccount(ctx, signedIn(ctx), req.Body.Id, req.Body.Reason, req.Body.Until)
	if p, ok := s.refused(err); ok {
		return api.SuspendAccount403ApplicationProblemPlusJSONResponse{NotOperatorApplicationProblemPlusJSONResponse: p}, nil
	}
	switch {
	case errors.Is(err, accounts.ErrUntilPast):
		return api.SuspendAccount400ApplicationProblemPlusJSONResponse{ValidationFailedApplicationProblemPlusJSONResponse: api.ValidationFailedApplicationProblemPlusJSONResponse(untilPast())}, nil
	case errors.Is(err, accounts.ErrNotJoined):
		return api.SuspendAccount404ApplicationProblemPlusJSONResponse(noAccount()), nil
	case errors.Is(err, accounts.ErrIsOperator):
		return api.SuspendAccount409ApplicationProblemPlusJSONResponse(isOperator()), nil
	case err != nil:
		return nil, err
	}
	s.acted(ctx, accounts.AccountSuspended)
	a, err := s.svc.AnyAccount(ctx, signedIn(ctx), req.Body.Id)
	if err != nil {
		return nil, err
	}
	return api.SuspendAccount200JSONResponse(s.foundAccount(a)), nil
}

func (s *server) LiftAccount(ctx context.Context, req api.LiftAccountRequestObject) (api.LiftAccountResponseObject, error) {
	err := s.svc.LiftAccount(ctx, signedIn(ctx), req.Body.Id, req.Body.Reason)
	if p, ok := s.refused(err); ok {
		return api.LiftAccount403ApplicationProblemPlusJSONResponse{NotOperatorApplicationProblemPlusJSONResponse: p}, nil
	}
	switch {
	case errors.Is(err, accounts.ErrNotJoined):
		return api.LiftAccount404ApplicationProblemPlusJSONResponse(noAccount()), nil
	case errors.Is(err, accounts.ErrIsOperator):
		return api.LiftAccount409ApplicationProblemPlusJSONResponse(isOperator()), nil
	case errors.Is(err, accounts.ErrNotSuspended):
		return api.LiftAccount409ApplicationProblemPlusJSONResponse(notSuspended()), nil
	case err != nil:
		return nil, err
	}
	s.acted(ctx, accounts.AccountLifted)
	a, err := s.svc.AnyAccount(ctx, signedIn(ctx), req.Body.Id)
	if err != nil {
		return nil, err
	}
	return api.LiftAccount200JSONResponse(s.foundAccount(a)), nil
}

func (s *server) RemoveAccount(ctx context.Context, req api.RemoveAccountRequestObject) (api.RemoveAccountResponseObject, error) {
	err := s.svc.RemoveAccount(ctx, signedIn(ctx), req.Body.Id, req.Body.Reason)
	if errors.Is(err, accounts.ErrRemovalUnfinished) {
		s.unfinished(ctx, err)
		return api.RemoveAccount503ApplicationProblemPlusJSONResponse(removalUnfinished()), nil
	}
	if p, ok := s.refused(err); ok {
		return api.RemoveAccount403ApplicationProblemPlusJSONResponse{NotOperatorApplicationProblemPlusJSONResponse: p}, nil
	}
	switch {
	case errors.Is(err, accounts.ErrNotJoined):
		return api.RemoveAccount404ApplicationProblemPlusJSONResponse(noAccount()), nil
	case errors.Is(err, accounts.ErrIsOperator):
		return api.RemoveAccount409ApplicationProblemPlusJSONResponse(isOperator()), nil
	case errors.Is(err, accounts.ErrLastOwner):
		return api.RemoveAccount409ApplicationProblemPlusJSONResponse(onlyOwnerOfTeam()), nil
	case err != nil:
		return nil, err
	}
	s.acted(ctx, accounts.AccountRemoved)
	return api.RemoveAccount204Response{}, nil
}

func (s *server) SuspendOrganisation(ctx context.Context, req api.SuspendOrganisationRequestObject) (api.SuspendOrganisationResponseObject, error) {
	ctx = telemetry.With(ctx, OrganisationID.String(req.OrganisationId.String()))
	err := s.svc.SuspendOrganisation(ctx, signedIn(ctx), req.OrganisationId, req.Body.Reason, req.Body.Until)
	if p, ok := s.refused(err); ok {
		return api.SuspendOrganisation403ApplicationProblemPlusJSONResponse{NotOperatorApplicationProblemPlusJSONResponse: p}, nil
	}
	switch {
	case errors.Is(err, accounts.ErrUntilPast):
		return api.SuspendOrganisation400ApplicationProblemPlusJSONResponse{ValidationFailedApplicationProblemPlusJSONResponse: api.ValidationFailedApplicationProblemPlusJSONResponse(untilPast())}, nil
	case errors.Is(err, accounts.ErrNotMember):
		return api.SuspendOrganisation404ApplicationProblemPlusJSONResponse{NotMemberApplicationProblemPlusJSONResponse: notMemberResponse()}, nil
	case err != nil:
		return nil, err
	}
	s.acted(ctx, accounts.OrganisationSuspended)
	o, ms, err := s.svc.AnyOrganisation(ctx, signedIn(ctx), req.OrganisationId)
	if err != nil {
		return nil, err
	}
	return api.SuspendOrganisation200JSONResponse(s.foundOrganisation(o, ms)), nil
}

func (s *server) LiftOrganisation(ctx context.Context, req api.LiftOrganisationRequestObject) (api.LiftOrganisationResponseObject, error) {
	ctx = telemetry.With(ctx, OrganisationID.String(req.OrganisationId.String()))
	err := s.svc.LiftOrganisation(ctx, signedIn(ctx), req.OrganisationId, req.Body.Reason)
	if p, ok := s.refused(err); ok {
		return api.LiftOrganisation403ApplicationProblemPlusJSONResponse{NotOperatorApplicationProblemPlusJSONResponse: p}, nil
	}
	switch {
	case errors.Is(err, accounts.ErrNotMember):
		return api.LiftOrganisation404ApplicationProblemPlusJSONResponse{NotMemberApplicationProblemPlusJSONResponse: notMemberResponse()}, nil
	case errors.Is(err, accounts.ErrNotSuspended):
		return api.LiftOrganisation409ApplicationProblemPlusJSONResponse(notSuspended()), nil
	case err != nil:
		return nil, err
	}
	s.acted(ctx, accounts.OrganisationLifted)
	o, ms, err := s.svc.AnyOrganisation(ctx, signedIn(ctx), req.OrganisationId)
	if err != nil {
		return nil, err
	}
	return api.LiftOrganisation200JSONResponse(s.foundOrganisation(o, ms)), nil
}

func (s *server) RemoveOrganisation(ctx context.Context, req api.RemoveOrganisationRequestObject) (api.RemoveOrganisationResponseObject, error) {
	ctx = telemetry.With(ctx, OrganisationID.String(req.OrganisationId.String()))
	err := s.svc.RemoveOrganisation(ctx, signedIn(ctx), req.OrganisationId, req.Body.Reason)
	if errors.Is(err, accounts.ErrRemovalUnfinished) {
		s.unfinished(ctx, err)
		return api.RemoveOrganisation503ApplicationProblemPlusJSONResponse(removalUnfinished()), nil
	}
	if p, ok := s.refused(err); ok {
		return api.RemoveOrganisation403ApplicationProblemPlusJSONResponse{NotOperatorApplicationProblemPlusJSONResponse: p}, nil
	}
	switch {
	case errors.Is(err, accounts.ErrNotMember):
		return api.RemoveOrganisation404ApplicationProblemPlusJSONResponse{NotMemberApplicationProblemPlusJSONResponse: notMemberResponse()}, nil
	case err != nil:
		return nil, err
	}
	s.acted(ctx, accounts.OrganisationRemoved)
	return api.RemoveOrganisation204Response{}, nil
}
