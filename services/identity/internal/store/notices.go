package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"github.com/davermorgan/togglenest/services/identity/internal/accounts"
)

// Notices, and who dismissed which (ADR 0033).

type noticeDoc struct {
	ID string `bson:"_id"`
	// OrganisationID is missing if it's for everyone.
	OrganisationID string    `bson:"organisationId,omitempty"`
	Message        string    `bson:"message"`
	Level          string    `bson:"level"`
	StartsAt       time.Time `bson:"startsAt"`
	EndsAt         time.Time `bson:"endsAt"`
}

// dismissalDoc's ID is the account's and the notice's.
type dismissalDoc struct {
	ID        string    `bson:"_id"`
	AccountID string    `bson:"accountId"`
	NoticeID  string    `bson:"noticeId"`
	At        time.Time `bson:"at"`
}

func toNotice(d noticeDoc) (accounts.Notice, error) {
	n := accounts.Notice{NoticeContent: accounts.NoticeContent{Message: d.Message, Level: d.Level, StartsAt: d.StartsAt, EndsAt: d.EndsAt}}
	var err error
	if n.ID, err = uuid.Parse(d.ID); err != nil {
		return n, fmt.Errorf("notice's ID %q: %w", d.ID, err)
	}
	if d.OrganisationID != "" {
		org, err := uuid.Parse(d.OrganisationID)
		if err != nil {
			return n, fmt.Errorf("notice %s's organisation ID: %w", d.ID, err)
		}
		n.OrganisationID = &org
	}
	return n, nil
}

func fromNotice(n accounts.Notice) noticeDoc {
	d := noticeDoc{ID: n.ID.String(), Message: n.Message, Level: n.Level, StartsAt: n.StartsAt, EndsAt: n.EndsAt}
	if n.OrganisationID != nil {
		d.OrganisationID = n.OrganisationID.String()
	}
	return d
}

// findNotices are newest first: their IDs start with the time (UUIDv7).
func (s *Store) findNotices(ctx context.Context, filter bson.M) ([]accounts.Notice, error) {
	cur, err := s.notices.Find(ctx, filter, options.Find().SetSort(bson.M{"_id": -1}).SetLimit(accounts.MostNotices))
	if err != nil {
		return nil, err
	}
	var docs []noticeDoc
	if err := cur.All(ctx, &docs); err != nil {
		return nil, err
	}
	out := make([]accounts.Notice, len(docs))
	for i, d := range docs {
		if out[i], err = toNotice(d); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (s *Store) LatestNotices(ctx context.Context) ([]accounts.Notice, error) {
	return s.findNotices(ctx, bson.M{})
}

func (s *Store) CurrentNotices(ctx context.Context, account string, organisations []uuid.UUID, at time.Time) ([]accounts.Notice, error) {
	forThem := bson.A{nil} // matches those without one
	for _, id := range organisations {
		forThem = append(forThem, id.String())
	}
	dismissed := []string{}
	if err := s.dismissals.Distinct(ctx, "noticeId", bson.M{"accountId": account}).Decode(&dismissed); err != nil {
		return nil, err
	}
	return s.findNotices(ctx, bson.M{
		"startsAt": bson.M{"$lte": at}, "endsAt": bson.M{"$gt": at},
		"organisationId": bson.M{"$in": forThem}, "_id": bson.M{"$nin": dismissed},
	})
}

func (s *Store) DismissNotice(ctx context.Context, account string, id uuid.UUID, at time.Time) error {
	n, err := s.notices.CountDocuments(ctx, bson.M{"_id": id.String()})
	if err != nil {
		return err
	}
	if n == 0 {
		return accounts.ErrNoNotice
	}
	d := dismissalDoc{ID: account + "/" + id.String(), AccountID: account, NoticeID: id.String(), At: at}
	_, err = s.dismissals.ReplaceOne(ctx, bson.M{"_id": d.ID}, d, options.Replace().SetUpsert(true))
	return err
}

func (s *Store) CreateNotice(ctx context.Context, n accounts.Notice, a accounts.Action) error {
	return s.inTransaction(ctx, func(ctx context.Context) error {
		if _, err := s.notices.InsertOne(ctx, fromNotice(n)); err != nil {
			return err
		}
		return s.record(ctx, a)
	})
}

func (s *Store) ChangeNotice(ctx context.Context, id uuid.UUID, to func(accounts.Notice) accounts.NoticeContent, a accounts.Action) (accounts.Notice, error) {
	var n accounts.Notice
	err := s.inTransaction(ctx, func(ctx context.Context) error {
		var d noticeDoc
		err := s.notices.FindOne(ctx, bson.M{"_id": id.String()}).Decode(&d)
		if errors.Is(err, mongo.ErrNoDocuments) {
			return accounts.ErrNoNotice
		}
		if err != nil {
			return err
		}
		if n, err = toNotice(d); err != nil {
			return err
		}
		if !n.EndsAt.After(a.At) {
			return accounts.ErrNoticeEnded
		}
		n.NoticeContent = to(n)
		if _, err := s.notices.ReplaceOne(ctx, bson.M{"_id": d.ID}, fromNotice(n)); err != nil {
			return err
		}
		return s.record(ctx, a)
	})
	return n, err
}
