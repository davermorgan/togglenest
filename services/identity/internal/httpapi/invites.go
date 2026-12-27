package httpapi

import (
	"context"
	"errors"

	"github.com/davermorgan/togglenest/services/identity/internal/accounts"
	"github.com/davermorgan/togglenest/services/identity/internal/api"
)

// Invite codes, for operators (ADR 0006, ADR 0029).

func inviteCode(c accounts.InviteCode) api.InviteCode {
	out := api.InviteCode{Code: accounts.FormatCode(c.Code), CreatedAt: c.CreatedAt, ExpiresAt: c.ExpiresAt, UsedAt: c.UsedAt, RevokedAt: c.RevokedAt}
	if c.Note != "" {
		out.Note = &c.Note
	}
	if c.UsedByName != "" {
		out.UsedBy = &struct {
			DisplayName string `json:"displayName"`
			Id          string `json:"id"`
		}{DisplayName: c.UsedByName, Id: c.UsedBy}
	}
	return out
}

func (s *server) createInviteCodes(ctx context.Context, count int, note *string, days *int) ([]accounts.InviteCode, error) {
	d := 0
	if days != nil {
		d = *days
	}
	cs, err := s.svc.CreateInviteCodes(ctx, signedIn(ctx), count, text(note), d)
	if err != nil {
		return nil, err
	}
	s.invited.Add(ctx, int64(count))
	for range cs {
		s.acted(ctx, accounts.InviteCodeCreated)
	}
	s.log.InfoContext(ctx, "invite codes created", "count", count, "expiresAt", cs[0].ExpiresAt)
	return cs, nil
}

func (s *server) CreateInviteCode(ctx context.Context, req api.CreateInviteCodeRequestObject) (api.CreateInviteCodeResponseObject, error) {
	cs, err := s.createInviteCodes(ctx, 1, req.Body.Note, req.Body.ExpiresInDays)
	if p, ok := s.refused(err); ok {
		return api.CreateInviteCode403ApplicationProblemPlusJSONResponse{NotOperatorApplicationProblemPlusJSONResponse: p}, nil
	}
	if err != nil {
		return nil, err
	}
	return api.CreateInviteCode201JSONResponse(inviteCode(cs[0])), nil
}

func (s *server) CreateInviteCodes(ctx context.Context, req api.CreateInviteCodesRequestObject) (api.CreateInviteCodesResponseObject, error) {
	cs, err := s.createInviteCodes(ctx, req.Body.Count, req.Body.Note, req.Body.ExpiresInDays)
	if p, ok := s.refused(err); ok {
		return api.CreateInviteCodes403ApplicationProblemPlusJSONResponse{NotOperatorApplicationProblemPlusJSONResponse: p}, nil
	}
	if err != nil {
		return nil, err
	}
	out := api.CreateInviteCodes201JSONResponse{Items: make([]api.InviteCode, 0, len(cs))}
	for _, c := range cs {
		out.Items = append(out.Items, inviteCode(c))
	}
	return out, nil
}

func (s *server) ListInviteCodes(ctx context.Context, req api.ListInviteCodesRequestObject) (api.ListInviteCodesResponseObject, error) {
	limit, cursor := pageOf(req.Params.Limit, req.Params.Cursor)
	var state accounts.InviteCodeState
	if req.Params.State != nil {
		state = accounts.InviteCodeState(*req.Params.State)
	}
	page, err := s.svc.InviteCodes(ctx, signedIn(ctx), state, text(req.Params.Note), limit, cursor)
	if p, ok := s.refused(err); ok {
		return api.ListInviteCodes403ApplicationProblemPlusJSONResponse{NotOperatorApplicationProblemPlusJSONResponse: p}, nil
	}
	if errors.Is(err, accounts.ErrInvalidCursor) {
		return api.ListInviteCodes400ApplicationProblemPlusJSONResponse{ValidationFailedApplicationProblemPlusJSONResponse: badCursor()}, nil
	}
	if err != nil {
		return nil, err
	}
	out := api.ListInviteCodes200JSONResponse{Items: make([]api.InviteCode, 0, len(page.Items)), NextCursor: nextCursor(page.NextCursor)}
	for _, c := range page.Items {
		out.Items = append(out.Items, inviteCode(c))
	}
	return out, nil
}

func (s *server) RevokeInviteCode(ctx context.Context, req api.RevokeInviteCodeRequestObject) (api.RevokeInviteCodeResponseObject, error) {
	c, err := s.svc.RevokeInviteCode(ctx, signedIn(ctx), req.Body.Code, req.Body.Reason)
	if p, ok := s.refused(err); ok {
		return api.RevokeInviteCode403ApplicationProblemPlusJSONResponse{NotOperatorApplicationProblemPlusJSONResponse: p}, nil
	}
	switch {
	case errors.Is(err, accounts.ErrNoInviteCode):
		return api.RevokeInviteCode404ApplicationProblemPlusJSONResponse(notFound()), nil
	case errors.Is(err, accounts.ErrInviteSpent):
		return api.RevokeInviteCode409ApplicationProblemPlusJSONResponse(inviteSpent()), nil
	case err != nil:
		return nil, err
	}
	s.acted(ctx, accounts.InviteCodeRevoked)
	s.log.InfoContext(ctx, "invite code revoked")
	return api.RevokeInviteCode200JSONResponse(inviteCode(c)), nil
}

func (s *server) GetJoined(ctx context.Context, req api.GetJoinedRequestObject) (api.GetJoinedResponseObject, error) {
	j, err := s.svc.Joined(ctx, signedIn(ctx), text(req.Params.Note))
	if p, ok := s.refused(err); ok {
		return api.GetJoined403ApplicationProblemPlusJSONResponse{NotOperatorApplicationProblemPlusJSONResponse: p}, nil
	}
	if err != nil {
		return nil, err
	}
	return api.GetJoined200JSONResponse{Codes: j.Codes, Joined: j.Joined, OrganisationIds: j.OrganisationIDs}, nil
}

func (s *server) GetDeployment(ctx context.Context, _ api.GetDeploymentRequestObject) (api.GetDeploymentResponseObject, error) {
	d, err := s.svc.Deployment(ctx, signedIn(ctx))
	if p, ok := s.refused(err); ok {
		return api.GetDeployment403ApplicationProblemPlusJSONResponse{NotOperatorApplicationProblemPlusJSONResponse: p}, nil
	}
	if err != nil {
		return nil, err
	}
	out := api.GetDeployment200JSONResponse{
		Service: api.Service{
			Version: d.About.Version, Commit: optional(d.About.Commit),
			Telemetry: d.About.Telemetry, DatabaseReachable: d.DatabaseReachable,
		},
		Environment: optional(d.About.Environment), SdkUrl: optional(d.SDKURL),
		SignUp: api.DeploymentSignUp(d.SignUp), MaxMembers: d.MaxMembers,
	}
	out.Links = make([]struct {
		Name string `json:"name"`
		Url  string `json:"url"`
	}, len(d.Links))
	for i, l := range d.Links {
		out.Links[i].Name, out.Links[i].Url = l.Name, l.URL
	}
	return out, nil
}

// optional leaves out what isn't set.
func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
