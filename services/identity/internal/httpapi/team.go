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

// Who's in an organisation, and inviting people to it (ADR 0028).

// memberChange is the attribute saying what a member change was: joined,
// left, removed or role.
const memberChange = attribute.Key("togglenest.identity.member_change")

func (s *server) memberChanged(ctx context.Context, change string) {
	s.members.Add(ctx, 1, metric.WithAttributes(memberChange.String(change)))
	s.log.InfoContext(ctx, "organisation members changed", "change", change)
}

// Shared responses, as the generated types want them.
func notMemberResponse() api.NotMemberApplicationProblemPlusJSONResponse {
	return api.NotMemberApplicationProblemPlusJSONResponse(notMember())
}

func notOwnerResponse() api.NotOwnerApplicationProblemPlusJSONResponse {
	return api.NotOwnerApplicationProblemPlusJSONResponse(notOwner())
}

func lastOwnerResponse() api.LastOwnerApplicationProblemPlusJSONResponse {
	return api.LastOwnerApplicationProblemPlusJSONResponse(lastOwner())
}

func member(m accounts.OrganisationMember, caller string) api.Member {
	return api.Member{Id: m.ID, DisplayName: m.DisplayName, Role: api.Role(m.Role), You: m.AccountID == caller, JoinedAt: m.CreatedAt, MadeOwnerByOperatorAt: m.OperatorMadeOwnerAt}
}

func teamInvite(i accounts.TeamInvite) api.TeamInvite {
	out := api.TeamInvite{Id: i.ID, Code: accounts.FormatCode(i.Code), Role: api.Role(i.Role), CreatedAt: i.CreatedAt, ExpiresAt: i.ExpiresAt}
	if i.Note != "" {
		out.Note = &i.Note
	}
	return out
}

func (s *server) ListMembers(ctx context.Context, req api.ListMembersRequestObject) (api.ListMembersResponseObject, error) {
	ctx = telemetry.With(ctx, OrganisationID.String(req.OrganisationId.String()))
	ms, err := s.svc.Members(ctx, callerID(ctx), req.OrganisationId)
	if errors.Is(err, accounts.ErrNotMember) {
		return api.ListMembers404ApplicationProblemPlusJSONResponse{NotMemberApplicationProblemPlusJSONResponse: notMemberResponse()}, nil
	}
	if err != nil {
		return nil, err
	}
	out := api.ListMembers200JSONResponse{Items: make([]api.Member, 0, len(ms))}
	for _, m := range ms {
		out.Items = append(out.Items, member(m, callerID(ctx)))
	}
	return out, nil
}

func (s *server) ChangeMember(ctx context.Context, req api.ChangeMemberRequestObject) (api.ChangeMemberResponseObject, error) {
	ctx = telemetry.With(ctx, OrganisationID.String(req.OrganisationId.String()))
	m, err := s.svc.ChangeRole(ctx, callerID(ctx), req.OrganisationId, req.MemberId, accounts.Role(req.Body.Role))
	switch {
	case errors.Is(err, accounts.ErrNotMember):
		return api.ChangeMember404ApplicationProblemPlusJSONResponse{NotMemberApplicationProblemPlusJSONResponse: notMemberResponse()}, nil
	case errors.Is(err, accounts.ErrNotOwner):
		return api.ChangeMember403ApplicationProblemPlusJSONResponse{NotOwnerApplicationProblemPlusJSONResponse: notOwnerResponse()}, nil
	case errors.Is(err, accounts.ErrLastOwner):
		return api.ChangeMember409ApplicationProblemPlusJSONResponse{LastOwnerApplicationProblemPlusJSONResponse: lastOwnerResponse()}, nil
	case err != nil:
		return nil, err
	}
	s.memberChanged(ctx, "role")
	return api.ChangeMember200JSONResponse(member(m, callerID(ctx))), nil
}

func (s *server) RemoveMember(ctx context.Context, req api.RemoveMemberRequestObject) (api.RemoveMemberResponseObject, error) {
	ctx = telemetry.With(ctx, OrganisationID.String(req.OrganisationId.String()))
	left, err := s.svc.RemoveMember(ctx, callerID(ctx), req.OrganisationId, req.MemberId)
	switch {
	case errors.Is(err, accounts.ErrNotMember):
		return api.RemoveMember404ApplicationProblemPlusJSONResponse{NotMemberApplicationProblemPlusJSONResponse: notMemberResponse()}, nil
	case errors.Is(err, accounts.ErrNotOwner):
		return api.RemoveMember403ApplicationProblemPlusJSONResponse{NotOwnerApplicationProblemPlusJSONResponse: notOwnerResponse()}, nil
	case errors.Is(err, accounts.ErrLastOwner):
		return api.RemoveMember409ApplicationProblemPlusJSONResponse{LastOwnerApplicationProblemPlusJSONResponse: lastOwnerResponse()}, nil
	case err != nil:
		return nil, err
	}
	if left {
		s.memberChanged(ctx, "left")
	} else {
		s.memberChanged(ctx, "removed")
	}
	return api.RemoveMember204Response{}, nil
}

func (s *server) ListTeamInvites(ctx context.Context, req api.ListTeamInvitesRequestObject) (api.ListTeamInvitesResponseObject, error) {
	ctx = telemetry.With(ctx, OrganisationID.String(req.OrganisationId.String()))
	is, err := s.svc.TeamInvites(ctx, callerID(ctx), req.OrganisationId)
	switch {
	case errors.Is(err, accounts.ErrNotMember):
		return api.ListTeamInvites404ApplicationProblemPlusJSONResponse{NotMemberApplicationProblemPlusJSONResponse: notMemberResponse()}, nil
	case errors.Is(err, accounts.ErrNotOwner):
		return api.ListTeamInvites403ApplicationProblemPlusJSONResponse{NotOwnerApplicationProblemPlusJSONResponse: notOwnerResponse()}, nil
	case err != nil:
		return nil, err
	}
	out := api.ListTeamInvites200JSONResponse{Items: make([]api.TeamInvite, 0, len(is))}
	for _, i := range is {
		out.Items = append(out.Items, teamInvite(i))
	}
	return out, nil
}

func (s *server) CreateTeamInvite(ctx context.Context, req api.CreateTeamInviteRequestObject) (api.CreateTeamInviteResponseObject, error) {
	ctx = telemetry.With(ctx, OrganisationID.String(req.OrganisationId.String()))
	in := accounts.TeamInviteInput{Role: accounts.Role(req.Body.Role)}
	if req.Body.Note != nil {
		in.Note = *req.Body.Note
	}
	if req.Body.ExpiresInDays != nil {
		in.ExpiresInDays = *req.Body.ExpiresInDays
	}
	i, err := s.svc.CreateTeamInvite(ctx, callerID(ctx), req.OrganisationId, in)
	switch {
	case errors.Is(err, accounts.ErrNotMember):
		return api.CreateTeamInvite404ApplicationProblemPlusJSONResponse{NotMemberApplicationProblemPlusJSONResponse: notMemberResponse()}, nil
	case errors.Is(err, accounts.ErrNotOwner):
		return api.CreateTeamInvite403ApplicationProblemPlusJSONResponse{NotOwnerApplicationProblemPlusJSONResponse: notOwnerResponse()}, nil
	case errors.Is(err, accounts.ErrTooManyInvites):
		return api.CreateTeamInvite409ApplicationProblemPlusJSONResponse(tooManyInvites()), nil
	case errors.Is(err, accounts.ErrOrganisationFull):
		return api.CreateTeamInvite409ApplicationProblemPlusJSONResponse(noRoomToInvite()), nil
	case err != nil:
		return nil, err
	}
	s.teamInvited.Add(ctx, 1)
	s.log.InfoContext(ctx, "team invite created", "role", i.Role, "expiresAt", i.ExpiresAt)
	return api.CreateTeamInvite201JSONResponse(teamInvite(i)), nil
}

func (s *server) WithdrawTeamInvite(ctx context.Context, req api.WithdrawTeamInviteRequestObject) (api.WithdrawTeamInviteResponseObject, error) {
	ctx = telemetry.With(ctx, OrganisationID.String(req.OrganisationId.String()))
	err := s.svc.WithdrawTeamInvite(ctx, callerID(ctx), req.OrganisationId, req.InviteId)
	switch {
	case errors.Is(err, accounts.ErrNotMember):
		return api.WithdrawTeamInvite404ApplicationProblemPlusJSONResponse(notMember()), nil
	case errors.Is(err, accounts.ErrNoTeamInvite):
		return api.WithdrawTeamInvite404ApplicationProblemPlusJSONResponse(notFound()), nil
	case errors.Is(err, accounts.ErrNotOwner):
		return api.WithdrawTeamInvite403ApplicationProblemPlusJSONResponse{NotOwnerApplicationProblemPlusJSONResponse: notOwnerResponse()}, nil
	case err != nil:
		return nil, err
	}
	s.log.InfoContext(ctx, "team invite withdrawn")
	return api.WithdrawTeamInvite204Response{}, nil
}

func (s *server) AcceptTeamInvite(ctx context.Context, req api.AcceptTeamInviteRequestObject) (api.AcceptTeamInviteResponseObject, error) {
	m, err := s.svc.AcceptTeamInvite(ctx, callerID(ctx), req.Body.Code)
	switch {
	case errors.Is(err, accounts.ErrNotJoined):
		return api.AcceptTeamInvite404ApplicationProblemPlusJSONResponse(notJoined()), nil
	case errors.Is(err, accounts.ErrInviteInvalid):
		s.log.InfoContext(ctx, "team invite refused")
		return api.AcceptTeamInvite403ApplicationProblemPlusJSONResponse(inviteInvalid()), nil
	case errors.Is(err, accounts.ErrAlreadyMember):
		return api.AcceptTeamInvite409ApplicationProblemPlusJSONResponse(alreadyMember()), nil
	case errors.Is(err, accounts.ErrOrganisationFull):
		return api.AcceptTeamInvite409ApplicationProblemPlusJSONResponse(organisationFull()), nil
	case err != nil:
		return nil, err
	}
	ctx = telemetry.With(ctx, OrganisationID.String(m.OrganisationID.String()))
	s.memberChanged(ctx, "joined")
	return api.AcceptTeamInvite200JSONResponse{Id: m.OrganisationID, Name: m.OrganisationName, Role: api.Role(m.Role)}, nil
}
