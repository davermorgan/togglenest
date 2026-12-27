package httpapi

import (
	"context"
	"errors"

	"github.com/davermorgan/togglenest/services/identity/internal/accounts"
	"github.com/davermorgan/togglenest/services/identity/internal/api"
)

// Notices operators post in the web app (ADR 0033).

func notice(n accounts.Notice) api.Notice {
	return api.Notice{Id: n.ID, OrganisationId: n.OrganisationID, Message: n.Message, Level: api.NoticeLevel(n.Level), StartsAt: n.StartsAt, EndsAt: n.EndsAt}
}

func noticeList(ns []accounts.Notice) api.NoticeList {
	out := api.NoticeList{Items: make([]api.Notice, len(ns))}
	for i, n := range ns {
		out.Items[i] = notice(n)
	}
	return out
}

func (s *server) ListNotices(ctx context.Context, _ api.ListNoticesRequestObject) (api.ListNoticesResponseObject, error) {
	ns, err := s.svc.Notices(ctx, callerID(ctx))
	if err != nil {
		return nil, err
	}
	return api.ListNotices200JSONResponse(noticeList(ns)), nil
}

func (s *server) DismissNotice(ctx context.Context, req api.DismissNoticeRequestObject) (api.DismissNoticeResponseObject, error) {
	err := s.svc.DismissNotice(ctx, callerID(ctx), req.NoticeId)
	if errors.Is(err, accounts.ErrNoNotice) {
		return api.DismissNotice404ApplicationProblemPlusJSONResponse{NoNoticeApplicationProblemPlusJSONResponse: api.NoNoticeApplicationProblemPlusJSONResponse(notFound())}, nil
	}
	if err != nil {
		return nil, err
	}
	return api.DismissNotice204Response{}, nil
}

func (s *server) ListAnyNotices(ctx context.Context, _ api.ListAnyNoticesRequestObject) (api.ListAnyNoticesResponseObject, error) {
	ns, err := s.svc.AnyNotices(ctx, signedIn(ctx))
	if p, ok := s.refused(err); ok {
		return api.ListAnyNotices403ApplicationProblemPlusJSONResponse{NotOperatorApplicationProblemPlusJSONResponse: p}, nil
	}
	if err != nil {
		return nil, err
	}
	return api.ListAnyNotices200JSONResponse(noticeList(ns)), nil
}

func badTimes() api.ValidationFailedApplicationProblemPlusJSONResponse {
	return api.ValidationFailedApplicationProblemPlusJSONResponse(validationFailed([]fieldError{{Field: "endsAt", Message: "has to be in the future, and after it starts"}}))
}

func (s *server) CreateNotice(ctx context.Context, req api.CreateNoticeRequestObject) (api.CreateNoticeResponseObject, error) {
	b := req.Body
	n, err := s.svc.CreateNotice(ctx, signedIn(ctx), b.OrganisationId,
		accounts.NoticeContent{Message: b.Message, Level: string(b.Level), StartsAt: b.StartsAt, EndsAt: b.EndsAt})
	if p, ok := s.refused(err); ok {
		return api.CreateNotice403ApplicationProblemPlusJSONResponse{NotOperatorApplicationProblemPlusJSONResponse: p}, nil
	}
	switch {
	case errors.Is(err, accounts.ErrNoticeTimes):
		return api.CreateNotice400ApplicationProblemPlusJSONResponse{ValidationFailedApplicationProblemPlusJSONResponse: badTimes()}, nil
	case errors.Is(err, accounts.ErrNoOrganisation):
		return api.CreateNotice400ApplicationProblemPlusJSONResponse{ValidationFailedApplicationProblemPlusJSONResponse: api.ValidationFailedApplicationProblemPlusJSONResponse(
			validationFailed([]fieldError{{Field: "organisationId", Message: "isn't an organisation here"}}))}, nil
	case err != nil:
		return nil, err
	}
	s.acted(ctx, accounts.NoticeCreated)
	s.log.InfoContext(ctx, "notice created")
	return api.CreateNotice201JSONResponse(notice(n)), nil
}

func (s *server) ChangeNotice(ctx context.Context, req api.ChangeNoticeRequestObject) (api.ChangeNoticeResponseObject, error) {
	b := req.Body
	n, err := s.svc.ChangeNotice(ctx, signedIn(ctx), req.NoticeId,
		accounts.NoticeContent{Message: b.Message, Level: string(b.Level), StartsAt: b.StartsAt, EndsAt: b.EndsAt})
	if p, ok := s.refused(err); ok {
		return api.ChangeNotice403ApplicationProblemPlusJSONResponse{NotOperatorApplicationProblemPlusJSONResponse: p}, nil
	}
	switch {
	case errors.Is(err, accounts.ErrNoticeTimes):
		return api.ChangeNotice400ApplicationProblemPlusJSONResponse{ValidationFailedApplicationProblemPlusJSONResponse: badTimes()}, nil
	case errors.Is(err, accounts.ErrNoNotice):
		return api.ChangeNotice404ApplicationProblemPlusJSONResponse{NoNoticeApplicationProblemPlusJSONResponse: api.NoNoticeApplicationProblemPlusJSONResponse(notFound())}, nil
	case errors.Is(err, accounts.ErrNoticeEnded):
		return api.ChangeNotice409ApplicationProblemPlusJSONResponse(noticeEnded()), nil
	case err != nil:
		return nil, err
	}
	s.acted(ctx, accounts.NoticeChanged)
	s.log.InfoContext(ctx, "notice changed")
	return api.ChangeNotice200JSONResponse(notice(n)), nil
}

func (s *server) EndNotice(ctx context.Context, req api.EndNoticeRequestObject) (api.EndNoticeResponseObject, error) {
	n, err := s.svc.EndNotice(ctx, signedIn(ctx), req.NoticeId)
	if p, ok := s.refused(err); ok {
		return api.EndNotice403ApplicationProblemPlusJSONResponse{NotOperatorApplicationProblemPlusJSONResponse: p}, nil
	}
	switch {
	case errors.Is(err, accounts.ErrNoNotice):
		return api.EndNotice404ApplicationProblemPlusJSONResponse{NoNoticeApplicationProblemPlusJSONResponse: api.NoNoticeApplicationProblemPlusJSONResponse(notFound())}, nil
	case errors.Is(err, accounts.ErrNoticeEnded):
		return api.EndNotice409ApplicationProblemPlusJSONResponse(noticeEnded()), nil
	case err != nil:
		return nil, err
	}
	s.acted(ctx, accounts.NoticeEnded)
	s.log.InfoContext(ctx, "notice ended")
	return api.EndNotice200JSONResponse(notice(n)), nil
}
