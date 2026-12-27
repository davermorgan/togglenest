package store

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"github.com/davermorgan/togglenest/services/identity/internal/accounts"
)

// Suspending and removing accounts and organisations (ADR 0030).

// standingDoc is part of an account's document, and an organisation's. It has
// to be a named field there: bson skips an embedded unexported one.
type standingDoc struct {
	Suspension *suspensionDoc `bson:"suspension,omitempty"`
	Removing   bool           `bson:"removing,omitempty"`
}

type suspensionDoc struct {
	Reason string     `bson:"reason"`
	Until  *time.Time `bson:"until,omitempty"`
}

func (d standingDoc) standing() accounts.Standing {
	s := accounts.Standing{Removing: d.Removing}
	if d.Suspension != nil {
		s.Suspension = &accounts.Suspension{Reason: d.Suspension.Reason, Until: d.Suspension.Until}
	}
	return s
}

func toAccount(d accountDoc) accounts.Account {
	return accounts.Account{ID: d.ID, DisplayName: d.DisplayName, CreatedAt: d.CreatedAt, Standing: d.Standing.standing()}
}

func (s *Store) SuspendAccount(ctx context.Context, id string, to *accounts.Suspension, a accounts.Action) error {
	return s.suspend(ctx, s.accounts, id, to, a, accounts.ErrNotJoined)
}

func (s *Store) SuspendOrganisation(ctx context.Context, id uuid.UUID, to *accounts.Suspension, a accounts.Action) error {
	return s.suspend(ctx, s.organisations, id.String(), to, a, accounts.ErrNotMember)
}

func (s *Store) suspend(ctx context.Context, c *mongo.Collection, id string, to *accounts.Suspension, a accounts.Action, none error) error {
	return s.inTransaction(ctx, func(ctx context.Context) error {
		var d struct {
			Standing standingDoc `bson:",inline"`
		}
		err := c.FindOne(ctx, bson.M{"_id": id}).Decode(&d)
		if errors.Is(err, mongo.ErrNoDocuments) {
			return none
		}
		if err != nil {
			return err
		}
		change := bson.M{"$unset": bson.M{"suspension": ""}}
		if to != nil {
			change = bson.M{"$set": bson.M{"suspension": suspensionDoc{Reason: to.Reason, Until: to.Until}}}
		} else if d.Standing.standing().Suspended(a.At) == nil {
			return accounts.ErrNotSuspended
		}
		if _, err := c.UpdateByID(ctx, id, change); err != nil {
			return err
		}
		return s.record(ctx, a)
	})
}

var removing = bson.M{"$set": bson.M{"removing": true}}

func (s *Store) StartRemovingOrganisation(ctx context.Context, id uuid.UUID) error {
	res, err := s.organisations.UpdateByID(ctx, id.String(), removing)
	if err == nil && res.MatchedCount == 0 {
		return accounts.ErrNotMember
	}
	return err
}

func (s *Store) RemoveOrganisation(ctx context.Context, id uuid.UUID, a accounts.Action) error {
	return s.inTransaction(ctx, func(ctx context.Context) error {
		res, err := s.organisations.DeleteOne(ctx, bson.M{"_id": id.String()})
		if err != nil {
			return err
		}
		if res.DeletedCount == 0 {
			return accounts.ErrNotMember
		}
		theirs := bson.M{"organisationId": id.String()}
		if _, err := s.memberships.DeleteMany(ctx, theirs); err != nil {
			return err
		}
		if _, err := s.teamInvites.DeleteMany(ctx, theirs); err != nil {
			return err
		}
		if _, err := s.notices.DeleteMany(ctx, theirs); err != nil {
			return err
		}
		return s.record(ctx, a)
	})
}

// leaving goes through an account's organisations, locking each. It returns
// those only the account is in, and ErrLastOwner if another would be left
// without an owner.
func (s *Store) leaving(ctx context.Context, id string) (alone []uuid.UUID, err error) {
	ms, err := s.Memberships(ctx, id)
	if err != nil {
		return nil, err
	}
	for _, m := range ms {
		org := m.OrganisationID.String()
		if err := s.lockOrganisation(ctx, org); err != nil {
			return nil, err
		}
		others := bson.M{"organisationId": org, "accountId": bson.M{"$ne": id}}
		n, err := s.memberships.CountDocuments(ctx, others)
		if err != nil {
			return nil, err
		}
		if n == 0 {
			alone = append(alone, m.OrganisationID)
			continue
		}
		others["role"] = string(accounts.Owner)
		if n, err = s.memberships.CountDocuments(ctx, others); err != nil {
			return nil, err
		}
		if n == 0 {
			return nil, accounts.ErrLastOwner
		}
	}
	return alone, nil
}

func (s *Store) StartRemovingAccount(ctx context.Context, id string) ([]uuid.UUID, error) {
	var alone []uuid.UUID
	err := s.inTransaction(ctx, func(ctx context.Context) error {
		res, err := s.accounts.UpdateByID(ctx, id, removing)
		if err != nil {
			return err
		}
		if res.MatchedCount == 0 {
			return accounts.ErrNotJoined
		}
		if alone, err = s.leaving(ctx, id); err != nil {
			return err
		}
		for _, org := range alone {
			if _, err := s.organisations.UpdateByID(ctx, org.String(), removing); err != nil {
				return err
			}
		}
		return nil
	})
	return alone, err
}

func (s *Store) RemoveAccount(ctx context.Context, id string, a accounts.Action) error {
	return s.inTransaction(ctx, func(ctx context.Context) error {
		res, err := s.accounts.DeleteOne(ctx, bson.M{"_id": id})
		if err != nil {
			return err
		}
		if res.DeletedCount == 0 {
			return accounts.ErrNotJoined
		}
		if _, err := s.leaving(ctx, id); err != nil {
			return err
		}
		// They could have copied the codes of invites where they're an owner.
		cur, err := s.memberships.Find(ctx, bson.M{"accountId": id, "role": string(accounts.Owner)}, options.Find().SetProjection(bson.M{"organisationId": 1}))
		if err != nil {
			return err
		}
		var owned []membershipDoc
		if err := cur.All(ctx, &owned); err != nil {
			return err
		}
		for _, m := range owned {
			if _, err := s.teamInvites.DeleteMany(ctx, bson.M{"organisationId": m.OrganisationID}); err != nil {
				return err
			}
		}
		if _, err := s.memberships.DeleteMany(ctx, bson.M{"accountId": id}); err != nil {
			return err
		}
		if _, err := s.dismissals.DeleteMany(ctx, bson.M{"accountId": id}); err != nil {
			return err
		}
		// The note may say who the code was for. That it was used is kept.
		if _, err := s.codes.UpdateMany(ctx, bson.M{"usedBy": id}, bson.M{"$unset": bson.M{"usedBy": "", "note": ""}}); err != nil {
			return err
		}
		return s.record(ctx, a)
	})
}
