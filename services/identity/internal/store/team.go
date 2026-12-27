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

// Who's in an organisation, and inviting people to it (ADR 0028).

type teamInviteDoc struct {
	ID             string    `bson:"_id"`
	OrganisationID string    `bson:"organisationId"`
	Code           string    `bson:"code"`
	Role           string    `bson:"role"`
	Note           string    `bson:"note,omitempty"`
	CreatedBy      string    `bson:"createdBy"`
	CreatedAt      time.Time `bson:"createdAt"`
	ExpiresAt      time.Time `bson:"expiresAt"`
}

// lockOrganisation makes a transaction conflict with any other that changes
// who's in the organisation, or who's invited, so the counts it then reads
// still hold when it commits. It returns ErrNotMember if there's no such
// organisation.
func (s *Store) lockOrganisation(ctx context.Context, id string) error {
	res, err := s.organisations.UpdateOne(ctx, bson.M{"_id": id}, bson.M{"$inc": bson.M{"memberChanges": 1}})
	if err != nil {
		return err
	}
	if res.MatchedCount == 0 {
		return accounts.ErrNotMember
	}
	return nil
}

func (s *Store) Members(ctx context.Context, organisationID uuid.UUID) ([]accounts.OrganisationMember, error) {
	cur, err := s.memberships.Find(ctx, bson.M{"organisationId": organisationID.String()},
		options.Find().SetSort(bson.D{{Key: "createdAt", Value: 1}, {Key: "_id", Value: 1}}))
	if err != nil {
		return nil, err
	}
	var docs []membershipDoc
	if err := cur.All(ctx, &docs); err != nil {
		return nil, err
	}
	return s.withNames(ctx, docs)
}

// withNames adds members' display names.
func (s *Store) withNames(ctx context.Context, docs []membershipDoc) ([]accounts.OrganisationMember, error) {
	ids := make([]string, len(docs))
	for i, d := range docs {
		ids[i] = d.AccountID
	}
	names, err := s.displayNames(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make([]accounts.OrganisationMember, 0, len(docs))
	for _, d := range docs {
		m, err := toMembership(d, organisationDoc{})
		if err != nil {
			return nil, err
		}
		out = append(out, accounts.OrganisationMember{Membership: m, DisplayName: names[d.AccountID]})
	}
	return out, nil
}

// displayNames returns accounts' display names by ID.
func (s *Store) displayNames(ctx context.Context, ids []string) (map[string]string, error) {
	cur, err := s.accounts.Find(ctx, bson.M{"_id": bson.M{"$in": ids}})
	if err != nil {
		return nil, err
	}
	var people []accountDoc
	if err := cur.All(ctx, &people); err != nil {
		return nil, err
	}
	names := make(map[string]string, len(people))
	for _, p := range people {
		names[p.ID] = p.DisplayName
	}
	return names, nil
}

// changeMember locks the organisation, finds the member, and checks an owner
// is left if they stop being one. Then it calls change.
func (s *Store) changeMember(ctx context.Context, organisationID uuid.UUID, memberID string, staysOwner bool, change func(ctx context.Context, d *membershipDoc) error) error {
	id, err := bson.ObjectIDFromHex(memberID)
	if err != nil {
		return accounts.ErrNotMember
	}
	org := organisationID.String()
	return s.inTransaction(ctx, func(ctx context.Context) error {
		if err := s.lockOrganisation(ctx, org); err != nil {
			return err
		}
		var d membershipDoc
		err := s.memberships.FindOne(ctx, bson.M{"_id": id, "organisationId": org}).Decode(&d)
		if errors.Is(err, mongo.ErrNoDocuments) {
			return accounts.ErrNotMember
		}
		if err != nil {
			return err
		}
		if d.Role == string(accounts.Owner) && !staysOwner {
			owners, err := s.memberships.CountDocuments(ctx, bson.M{"organisationId": org, "role": string(accounts.Owner)})
			if err != nil {
				return err
			}
			if owners <= 1 {
				return accounts.ErrLastOwner
			}
			// They could have copied any waiting invite's code.
			if _, err := s.teamInvites.DeleteMany(ctx, bson.M{"organisationId": org}); err != nil {
				return err
			}
		}
		return change(ctx, &d)
	})
}

func (s *Store) ChangeRole(ctx context.Context, organisationID uuid.UUID, memberID string, role accounts.Role) (accounts.OrganisationMember, error) {
	var changed membershipDoc
	err := s.changeMember(ctx, organisationID, memberID, role == accounts.Owner, func(ctx context.Context, d *membershipDoc) error {
		d.Role, d.OperatorMadeOwnerAt = string(role), nil
		changed = *d
		_, err := s.memberships.UpdateOne(ctx, bson.M{"_id": d.ID}, bson.M{"$set": bson.M{"role": d.Role}, "$unset": bson.M{"operatorMadeOwnerAt": ""}})
		return err
	})
	if err != nil {
		return accounts.OrganisationMember{}, err
	}
	ms, err := s.withNames(ctx, []membershipDoc{changed})
	if err != nil {
		return accounts.OrganisationMember{}, err
	}
	return ms[0], nil
}

func (s *Store) RemoveMember(ctx context.Context, organisationID uuid.UUID, memberID string) error {
	return s.changeMember(ctx, organisationID, memberID, false, func(ctx context.Context, d *membershipDoc) error {
		_, err := s.memberships.DeleteOne(ctx, bson.M{"_id": d.ID})
		return err
	})
}

func (s *Store) CreateTeamInvite(ctx context.Context, i accounts.TeamInvite, maxMembers int) error {
	org := i.OrganisationID.String()
	err := s.inTransaction(ctx, func(ctx context.Context) error {
		if err := s.lockOrganisation(ctx, org); err != nil {
			return err
		}
		waiting, err := s.teamInvites.CountDocuments(ctx, bson.M{"organisationId": org, "expiresAt": bson.M{"$gt": i.CreatedAt}})
		if err != nil {
			return err
		}
		if waiting >= accounts.MaxTeamInvites {
			return accounts.ErrTooManyInvites
		}
		members, err := s.memberships.CountDocuments(ctx, bson.M{"organisationId": org})
		if err != nil {
			return err
		}
		if members+waiting >= int64(maxMembers) {
			return accounts.ErrOrganisationFull
		}
		_, err = s.teamInvites.InsertOne(ctx, teamInviteDoc{
			ID: i.ID.String(), OrganisationID: org, Code: i.Code, Role: string(i.Role), Note: i.Note,
			CreatedBy: i.CreatedBy, CreatedAt: i.CreatedAt, ExpiresAt: i.ExpiresAt,
		})
		return err
	})
	if mongo.IsDuplicateKeyError(err) {
		return accounts.ErrCodeTaken
	}
	return err
}

func (s *Store) TeamInvites(ctx context.Context, organisationID uuid.UUID, now time.Time) ([]accounts.TeamInvite, error) {
	cur, err := s.teamInvites.Find(ctx, bson.M{"organisationId": organisationID.String(), "expiresAt": bson.M{"$gt": now}},
		options.Find().SetSort(bson.D{{Key: "createdAt", Value: -1}, {Key: "_id", Value: -1}}))
	if err != nil {
		return nil, err
	}
	var docs []teamInviteDoc
	if err := cur.All(ctx, &docs); err != nil {
		return nil, err
	}
	out := make([]accounts.TeamInvite, 0, len(docs))
	for _, d := range docs {
		id, err := uuid.Parse(d.ID)
		if err != nil {
			return nil, fmt.Errorf("team invite's ID %q: %w", d.ID, err)
		}
		out = append(out, accounts.TeamInvite{
			ID: id, OrganisationID: organisationID, Code: d.Code, Role: accounts.Role(d.Role), Note: d.Note,
			CreatedBy: d.CreatedBy, CreatedAt: d.CreatedAt, ExpiresAt: d.ExpiresAt,
		})
	}
	return out, nil
}

func (s *Store) DeleteTeamInvite(ctx context.Context, organisationID, inviteID uuid.UUID) error {
	res, err := s.teamInvites.DeleteOne(ctx, bson.M{"_id": inviteID.String(), "organisationId": organisationID.String()})
	if err != nil {
		return err
	}
	if res.DeletedCount == 0 {
		return accounts.ErrNoTeamInvite
	}
	return nil
}

func (s *Store) AcceptTeamInvite(ctx context.Context, accountID, code string, at time.Time, maxMembers int) (accounts.Membership, error) {
	var m accounts.Membership
	err := s.inTransaction(ctx, func(ctx context.Context) error {
		var err error
		m, err = s.acceptTeamInvite(ctx, accountID, code, at, maxMembers)
		return err
	})
	return m, err
}

// acceptTeamInvite does the work of AcceptTeamInvite, in the caller's
// transaction. ErrInviteInvalid means nothing was written.
func (s *Store) acceptTeamInvite(ctx context.Context, accountID, code string, at time.Time, maxMembers int) (accounts.Membership, error) {
	var i teamInviteDoc
	err := s.teamInvites.FindOneAndDelete(ctx, bson.M{"code": code, "expiresAt": bson.M{"$gt": at}}).Decode(&i)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return accounts.Membership{}, accounts.ErrInviteInvalid
	}
	if err != nil {
		return accounts.Membership{}, err
	}
	if err := s.lockOrganisation(ctx, i.OrganisationID); err != nil {
		return accounts.Membership{}, err
	}
	orgs, err := s.organisationsByID(ctx, []string{i.OrganisationID})
	if err != nil {
		return accounts.Membership{}, err
	}
	org := orgs[i.OrganisationID]
	if org.Standing.standing().Stopped(at) {
		return accounts.Membership{}, accounts.ErrOrganisationSuspended
	}
	n, err := s.memberships.CountDocuments(ctx, bson.M{"organisationId": i.OrganisationID, "accountId": accountID})
	if err != nil {
		return accounts.Membership{}, err
	}
	if n > 0 {
		return accounts.Membership{}, accounts.ErrAlreadyMember
	}
	if n, err = s.memberships.CountDocuments(ctx, bson.M{"organisationId": i.OrganisationID}); err != nil {
		return accounts.Membership{}, err
	}
	if n >= int64(maxMembers) {
		return accounts.Membership{}, accounts.ErrOrganisationFull
	}
	d := membershipDoc{ID: bson.NewObjectID(), OrganisationID: i.OrganisationID, AccountID: accountID, Role: i.Role, CreatedAt: at}
	if _, err := s.memberships.InsertOne(ctx, d); err != nil {
		return accounts.Membership{}, err
	}
	return toMembership(d, org)
}
