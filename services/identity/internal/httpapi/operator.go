package httpapi

import (
	"context"
	"errors"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"

	"github.com/davermorgan/togglenest/libs/go/telemetry"
	"github.com/davermorgan/togglenest/services/identity/internal/accounts"
	"github.com/davermorgan/togglenest/services/identity/internal/api"
)

// The admin console's operations (ADR 0029).

// operatorAction is the attribute for what an operator did.
const operatorAction = attribute.Key("togglenest.operator.action")

// acted counts an operator's action. The record of it is the store's job.
func (s *server) acted(ctx context.Context, name accounts.ActionName) {
	s.actions.Add(ctx, 1, metric.WithAttributes(operatorAction.String(string(name))))
}

// refused turns the errors every operator operation can have into its 403.
func (s *server) refused(err error) (api.NotOperatorApplicationProblemPlusJSONResponse, bool) {
	switch {
	case errors.Is(err, accounts.ErrNotOperator):
		return api.NotOperatorApplicationProblemPlusJSONResponse(notOperator()), true
	case errors.Is(err, accounts.ErrStepUp):
		return api.NotOperatorApplicationProblemPlusJSONResponse(stepUp(s.svc.OperatorACR())), true
	}
	return api.NotOperatorApplicationProblemPlusJSONResponse{}, false
}

// pageOf is which page a list operation was asked for.
func pageOf(limit *int, cursor *string) (int, string) {
	l, c := 20, ""
	if limit != nil {
		l = *limit
	}
	if cursor != nil {
		c = *cursor
	}
	return l, c
}

func nextCursor(c string) *string {
	if c == "" {
		return nil
	}
	return &c
}

func badCursor() api.ValidationFailedApplicationProblemPlusJSONResponse {
	return api.ValidationFailedApplicationProblemPlusJSONResponse(invalidCursor())
}

func (s *server) CheckOperator(ctx context.Context, _ api.CheckOperatorRequestObject) (api.CheckOperatorResponseObject, error) {
	if p, ok := s.refused(s.svc.CheckOperator(signedIn(ctx))); ok {
		return api.CheckOperator403ApplicationProblemPlusJSONResponse{NotOperatorApplicationProblemPlusJSONResponse: p}, nil
	}
	return api.CheckOperator204Response{}, nil
}

func (s *server) ListOperatorActions(ctx context.Context, req api.ListOperatorActionsRequestObject) (api.ListOperatorActionsResponseObject, error) {
	limit, cursor := pageOf(req.Params.Limit, req.Params.Cursor)
	page, err := s.svc.Actions(ctx, signedIn(ctx), limit, cursor)
	if p, ok := s.refused(err); ok {
		return api.ListOperatorActions403ApplicationProblemPlusJSONResponse{NotOperatorApplicationProblemPlusJSONResponse: p}, nil
	}
	if errors.Is(err, accounts.ErrInvalidCursor) {
		return api.ListOperatorActions400ApplicationProblemPlusJSONResponse{ValidationFailedApplicationProblemPlusJSONResponse: badCursor()}, nil
	}
	if err != nil {
		return nil, err
	}
	out := api.ListOperatorActions200JSONResponse{Items: make([]api.OperatorAction, 0, len(page.Items))}
	for _, a := range page.Items {
		item := api.OperatorAction{Id: a.ID, Action: string(a.Name), At: a.At}
		item.Operator.Id = a.OperatorID
		if a.OperatorName != "" {
			item.Operator.DisplayName = &a.OperatorName
		}
		item.Target.Type, item.Target.Id = a.Target.Type, a.Target.ID
		if a.Reason != "" {
			item.Reason = &a.Reason
		}
		out.Items = append(out.Items, item)
	}
	out.NextCursor = nextCursor(page.NextCursor)
	return out, nil
}

func (s *server) FindAccounts(ctx context.Context, req api.FindAccountsRequestObject) (api.FindAccountsResponseObject, error) {
	limit, cursor := pageOf(req.Params.Limit, req.Params.Cursor)
	page, err := s.svc.FindAccounts(ctx, signedIn(ctx), text(req.Params.Search), limit, cursor)
	if p, ok := s.refused(err); ok {
		return api.FindAccounts403ApplicationProblemPlusJSONResponse{NotOperatorApplicationProblemPlusJSONResponse: p}, nil
	}
	if errors.Is(err, accounts.ErrInvalidCursor) {
		return api.FindAccounts400ApplicationProblemPlusJSONResponse{ValidationFailedApplicationProblemPlusJSONResponse: badCursor()}, nil
	}
	if err != nil {
		return nil, err
	}
	out := api.FindAccounts200JSONResponse{Items: make([]api.FoundAccount, 0, len(page.Items)), NextCursor: nextCursor(page.NextCursor)}
	for _, a := range page.Items {
		out.Items = append(out.Items, api.FoundAccount{Id: a.ID, DisplayName: a.DisplayName, CreatedAt: a.CreatedAt})
	}
	return out, nil
}

// text is an optional string, or "".
func text(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func (s *server) GetAnyAccount(ctx context.Context, req api.GetAnyAccountRequestObject) (api.GetAnyAccountResponseObject, error) {
	a, err := s.svc.AnyAccount(ctx, signedIn(ctx), req.Params.Id)
	if p, ok := s.refused(err); ok {
		return api.GetAnyAccount403ApplicationProblemPlusJSONResponse{NotOperatorApplicationProblemPlusJSONResponse: p}, nil
	}
	if errors.Is(err, accounts.ErrNotJoined) {
		return api.GetAnyAccount404ApplicationProblemPlusJSONResponse(noAccount()), nil
	}
	if err != nil {
		return nil, err
	}
	return api.GetAnyAccount200JSONResponse(s.foundAccount(a)), nil
}

func (s *server) foundAccount(a accounts.FoundAccount) api.FoundAccountDetail {
	out := api.FoundAccountDetail{
		Id: a.ID, DisplayName: a.DisplayName, CreatedAt: a.CreatedAt, Operator: a.Operator,
		Organisations: s.accountOrganisations(a.Memberships), Suspended: s.suspended(a.Standing), Removing: &a.Removing,
	}
	if a.InviteCode != nil {
		out.InviteCode = &struct {
			Code string  `json:"code"`
			Note *string `json:"note,omitempty"`
		}{Code: accounts.FormatCode(a.InviteCode.Code)}
		if a.InviteCode.Note != "" {
			out.InviteCode.Note = &a.InviteCode.Note
		}
	}
	return out
}

func (s *server) FindOrganisations(ctx context.Context, req api.FindOrganisationsRequestObject) (api.FindOrganisationsResponseObject, error) {
	limit, cursor := pageOf(req.Params.Limit, req.Params.Cursor)
	page, err := s.svc.FindOrganisations(ctx, signedIn(ctx), text(req.Params.Search), limit, cursor)
	if p, ok := s.refused(err); ok {
		return api.FindOrganisations403ApplicationProblemPlusJSONResponse{NotOperatorApplicationProblemPlusJSONResponse: p}, nil
	}
	if errors.Is(err, accounts.ErrInvalidCursor) {
		return api.FindOrganisations400ApplicationProblemPlusJSONResponse{ValidationFailedApplicationProblemPlusJSONResponse: badCursor()}, nil
	}
	if err != nil {
		return nil, err
	}
	out := api.FindOrganisations200JSONResponse{Items: make([]api.FoundOrganisation, 0, len(page.Items)), NextCursor: nextCursor(page.NextCursor)}
	for _, o := range page.Items {
		out.Items = append(out.Items, api.FoundOrganisation{Id: o.ID, Name: o.Name, CreatedAt: o.CreatedAt})
	}
	return out, nil
}

func (s *server) foundOrganisation(o accounts.Organisation, ms []accounts.OrganisationMember) api.FoundOrganisationDetail {
	out := api.FoundOrganisationDetail{Id: o.ID, Name: o.Name, CreatedAt: o.CreatedAt, Members: make([]api.FoundMember, 0, len(ms)), Suspended: s.suspended(o.Standing), Removing: &o.Removing}
	for _, m := range ms {
		out.Members = append(out.Members, api.FoundMember{Id: m.ID, AccountId: m.AccountID, DisplayName: m.DisplayName, Role: api.Role(m.Role), JoinedAt: m.CreatedAt})
	}
	return out
}

func (s *server) GetAnyOrganisation(ctx context.Context, req api.GetAnyOrganisationRequestObject) (api.GetAnyOrganisationResponseObject, error) {
	ctx = telemetry.With(ctx, OrganisationID.String(req.OrganisationId.String()))
	o, ms, err := s.svc.AnyOrganisation(ctx, signedIn(ctx), req.OrganisationId)
	if p, ok := s.refused(err); ok {
		return api.GetAnyOrganisation403ApplicationProblemPlusJSONResponse{NotOperatorApplicationProblemPlusJSONResponse: p}, nil
	}
	if errors.Is(err, accounts.ErrNotMember) {
		return api.GetAnyOrganisation404ApplicationProblemPlusJSONResponse{NotMemberApplicationProblemPlusJSONResponse: notMemberResponse()}, nil
	}
	if err != nil {
		return nil, err
	}
	return api.GetAnyOrganisation200JSONResponse(s.foundOrganisation(o, ms)), nil
}

func (s *server) MakeOwner(ctx context.Context, req api.MakeOwnerRequestObject) (api.MakeOwnerResponseObject, error) {
	ctx = telemetry.With(ctx, OrganisationID.String(req.OrganisationId.String()))
	by := signedIn(ctx)
	err := s.svc.MakeOwner(ctx, by, req.OrganisationId, req.Body.MemberId, req.Body.Reason)
	if p, ok := s.refused(err); ok {
		return api.MakeOwner403ApplicationProblemPlusJSONResponse{NotOperatorApplicationProblemPlusJSONResponse: p}, nil
	}
	switch {
	case errors.Is(err, accounts.ErrNotMember):
		return api.MakeOwner404ApplicationProblemPlusJSONResponse{NotMemberApplicationProblemPlusJSONResponse: notMemberResponse()}, nil
	case errors.Is(err, accounts.ErrAlreadyOwner):
		return api.MakeOwner409ApplicationProblemPlusJSONResponse(alreadyOwner()), nil
	case err != nil:
		return nil, err
	}
	s.acted(ctx, accounts.OwnerMade)
	s.memberChanged(ctx, "role")
	o, ms, err := s.svc.AnyOrganisation(ctx, by, req.OrganisationId)
	if err != nil {
		return nil, err
	}
	return api.MakeOwner200JSONResponse(s.foundOrganisation(o, ms)), nil
}
