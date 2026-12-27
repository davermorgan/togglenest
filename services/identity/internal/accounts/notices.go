package accounts

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Notices operators post in the web app (ADR 0033).

// Notice is something people see until it ends or they dismiss it.
type Notice struct {
	ID uuid.UUID
	// OrganisationID is who it's for, or nil for everyone.
	OrganisationID *uuid.UUID
	NoticeContent
}

// NoticeContent is what can be changed.
type NoticeContent struct {
	// Message is text with Markdown links.
	Message string
	// Level is information or warning.
	Level            string
	StartsAt, EndsAt time.Time
}

const (
	// NoticesKeptFor is how long after it ends a notice is deleted.
	NoticesKeptFor = 365 * 24 * time.Hour
	// MostNotices is how many operators see.
	MostNotices = 100
)

var (
	ErrNoNotice       = errors.New("no such notice")
	ErrNoticeEnded    = errors.New("the notice has ended")
	ErrNoticeTimes    = errors.New("the notice would end before it starts, or already have ended")
	ErrNoOrganisation = errors.New("no such organisation")
)

// Notices returns the current ones for someone, but those they dismissed.
func (s *Service) Notices(ctx context.Context, caller string) ([]Notice, error) {
	ms, err := s.store.Memberships(ctx, caller)
	if err != nil {
		return nil, err
	}
	orgs := make([]uuid.UUID, len(ms))
	for i, m := range ms {
		orgs[i] = m.OrganisationID
	}
	return s.store.CurrentNotices(ctx, caller, orgs, s.opts.Now().UTC())
}

// DismissNotice stops someone being shown a notice, or returns ErrNoNotice.
func (s *Service) DismissNotice(ctx context.Context, caller string, id uuid.UUID) error {
	return s.store.DismissNotice(ctx, caller, id, s.opts.Now().UTC())
}

// AnyNotices lists the latest MostNotices. Operators only.
func (s *Service) AnyNotices(ctx context.Context, by Caller) ([]Notice, error) {
	if err := s.CheckOperator(by); err != nil {
		return nil, err
	}
	return s.store.LatestNotices(ctx)
}

func (s *Service) checkNotice(c NoticeContent) (NoticeContent, error) {
	c.Message = strings.TrimSpace(c.Message)
	if !c.EndsAt.After(c.StartsAt) || !c.EndsAt.After(s.opts.Now()) {
		return c, ErrNoticeTimes
	}
	return c, nil
}

func (s *Service) noticeAction(by Caller, name ActionName, id uuid.UUID) (Action, error) {
	return newAction(by, name, Target{Type: NoticeTarget, ID: id.String()}, "", s.opts.Now().UTC())
}

// CreateNotice posts a notice, to an organisation or, if it's nil, everyone.
// Operators only.
func (s *Service) CreateNotice(ctx context.Context, by Caller, organisationID *uuid.UUID, c NoticeContent) (Notice, error) {
	if err := s.CheckOperator(by); err != nil {
		return Notice{}, err
	}
	c, err := s.checkNotice(c)
	if err != nil {
		return Notice{}, err
	}
	if organisationID != nil {
		if _, err := s.store.Organisation(ctx, *organisationID); errors.Is(err, ErrNotMember) {
			return Notice{}, ErrNoOrganisation
		} else if err != nil {
			return Notice{}, err
		}
	}
	id, err := uuid.NewV7()
	if err != nil {
		return Notice{}, err
	}
	a, err := s.noticeAction(by, NoticeCreated, id)
	if err != nil {
		return Notice{}, err
	}
	n := Notice{ID: id, OrganisationID: organisationID, NoticeContent: c}
	return n, s.store.CreateNotice(ctx, n, a)
}

// ChangeNotice changes one that hasn't ended. Operators only.
func (s *Service) ChangeNotice(ctx context.Context, by Caller, id uuid.UUID, c NoticeContent) (Notice, error) {
	if err := s.CheckOperator(by); err != nil {
		return Notice{}, err
	}
	c, err := s.checkNotice(c)
	if err != nil {
		return Notice{}, err
	}
	a, err := s.noticeAction(by, NoticeChanged, id)
	if err != nil {
		return Notice{}, err
	}
	return s.store.ChangeNotice(ctx, id, func(Notice) NoticeContent { return c }, a)
}

// EndNotice ends one that hasn't ended. Operators only.
func (s *Service) EndNotice(ctx context.Context, by Caller, id uuid.UUID) (Notice, error) {
	if err := s.CheckOperator(by); err != nil {
		return Notice{}, err
	}
	a, err := s.noticeAction(by, NoticeEnded, id)
	if err != nil {
		return Notice{}, err
	}
	return s.store.ChangeNotice(ctx, id, func(n Notice) NoticeContent {
		c := n.NoticeContent
		c.EndsAt = a.At
		// It may not have started.
		if c.StartsAt.After(c.EndsAt) {
			c.StartsAt = c.EndsAt
		}
		return c
	}, a)
}
