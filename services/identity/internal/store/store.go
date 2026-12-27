// Package store keeps accounts, organisations, memberships and invite codes
// in MongoDB (ADR 0003).
//
// Six collections:
//
//   - accounts: one per account, keyed by the caller's sub.
//   - organisations: one per organisation.
//   - memberships: one per account in an organisation, unique on the pair.
//   - inviteCodes: one per code, keyed by the normalised code.
//   - teamInvites: one per invite that's waiting, unique on its code. Used
//     ones are deleted, and so are expired ones, by a TTL index (ADR 0028).
//   - operatorActions: one per thing an operator did, only ever added to. A
//     TTL index deletes them after a year (ADR 0029).
//
// Joining writes to several in a transaction, which needs a replica set:
// Atlas always is one, and so is the local container (ADR 0003).
package store

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"github.com/davermorgan/togglenest/services/identity/internal/accounts"
)

// Store implements accounts.Store.
type Store struct {
	client        *mongo.Client
	accounts      *mongo.Collection
	organisations *mongo.Collection
	memberships   *mongo.Collection
	codes         *mongo.Collection
	teamInvites   *mongo.Collection
	actions       *mongo.Collection
}

var _ accounts.Store = (*Store)(nil)

// New uses database db on client. Call EnsureIndexes before serving.
func New(client *mongo.Client, db string) *Store {
	d := client.Database(db)
	return &Store{
		client:        client,
		accounts:      d.Collection("accounts"),
		organisations: d.Collection("organisations"),
		memberships:   d.Collection("memberships"),
		codes:         d.Collection("inviteCodes"),
		teamInvites:   d.Collection("teamInvites"),
		actions:       d.Collection("operatorActions"),
	}
}

// EnsureIndexes creates the indexes the queries need. It's safe to run on
// every start.
func (s *Store) EnsureIndexes(ctx context.Context) error {
	if _, err := s.memberships.Indexes().CreateMany(ctx, []mongo.IndexModel{
		{Keys: bson.D{{Key: "organisationId", Value: 1}, {Key: "accountId", Value: 1}}, Options: options.Index().SetName("organisation_account").SetUnique(true)},
		{Keys: bson.D{{Key: "accountId", Value: 1}, {Key: "createdAt", Value: 1}}, Options: options.Index().SetName("account_created")},
	}); err != nil {
		return fmt.Errorf("memberships indexes: %w", err)
	}
	if _, err := s.codes.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys: bson.D{{Key: "createdAt", Value: -1}, {Key: "_id", Value: -1}}, Options: options.Index().SetName("created"),
	}); err != nil {
		return fmt.Errorf("invite codes index: %w", err)
	}
	if _, err := s.teamInvites.Indexes().CreateMany(ctx, []mongo.IndexModel{
		{Keys: bson.D{{Key: "code", Value: 1}}, Options: options.Index().SetName("code").SetUnique(true)},
		{Keys: bson.D{{Key: "organisationId", Value: 1}, {Key: "createdAt", Value: -1}}, Options: options.Index().SetName("organisation_created")},
		{Keys: bson.D{{Key: "expiresAt", Value: 1}}, Options: options.Index().SetName("expired").SetExpireAfterSeconds(0)},
	}); err != nil {
		return fmt.Errorf("team invites indexes: %w", err)
	}
	if _, err := s.codes.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys: bson.D{{Key: "usedBy", Value: 1}}, Options: options.Index().SetName("used_by").SetSparse(true),
	}); err != nil {
		return fmt.Errorf("used invite codes index: %w", err)
	}
	for _, by := range []struct {
		of   *mongo.Collection
		name string
	}{{s.accounts, "displayName"}, {s.organisations, "name"}} {
		if _, err := by.of.Indexes().CreateOne(ctx, mongo.IndexModel{
			Keys: bson.D{{Key: by.name, Value: 1}, {Key: "_id", Value: 1}}, Options: options.Index().SetName("name").SetCollation(byName),
		}); err != nil {
			return fmt.Errorf("%s index: %w", by.name, err)
		}
	}
	if _, err := s.actions.Indexes().CreateMany(ctx, []mongo.IndexModel{
		{Keys: bson.D{{Key: "at", Value: -1}, {Key: "_id", Value: -1}}, Options: options.Index().SetName("newest")},
		{Keys: bson.D{{Key: "at", Value: 1}}, Options: options.Index().SetName("expired").SetExpireAfterSeconds(int32(accounts.ActionsKeptFor.Seconds()))},
	}); err != nil {
		return fmt.Errorf("operator actions indexes: %w", err)
	}
	return nil
}

type accountDoc struct {
	ID          string    `bson:"_id"`
	DisplayName string    `bson:"displayName"`
	CreatedAt   time.Time `bson:"createdAt"`
}

type organisationDoc struct {
	ID        string    `bson:"_id"`
	Name      string    `bson:"name"`
	CreatedAt time.Time `bson:"createdAt"`
}

type membershipDoc struct {
	ID             bson.ObjectID `bson:"_id"`
	OrganisationID string        `bson:"organisationId"`
	AccountID      string        `bson:"accountId"`
	Role           string        `bson:"role"`
	CreatedAt      time.Time     `bson:"createdAt"`
	// OperatorMadeOwnerAt goes when their role next changes.
	OperatorMadeOwnerAt *time.Time `bson:"operatorMadeOwnerAt,omitempty"`
}

type codeDoc struct {
	Code      string     `bson:"_id"`
	Note      string     `bson:"note,omitempty"`
	CreatedBy string     `bson:"createdBy"`
	CreatedAt time.Time  `bson:"createdAt"`
	ExpiresAt time.Time  `bson:"expiresAt"`
	UsedAt    *time.Time `bson:"usedAt,omitempty"`
	UsedBy    string     `bson:"usedBy,omitempty"`
}

func (s *Store) Account(ctx context.Context, id string) (accounts.Account, error) {
	var d accountDoc
	err := s.accounts.FindOne(ctx, bson.M{"_id": id}).Decode(&d)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return accounts.Account{}, accounts.ErrNotJoined
	}
	if err != nil {
		return accounts.Account{}, err
	}
	return accounts.Account{ID: d.ID, DisplayName: d.DisplayName, CreatedAt: d.CreatedAt}, nil
}

func (s *Store) Memberships(ctx context.Context, accountID string) ([]accounts.Membership, error) {
	cur, err := s.memberships.Find(ctx, bson.M{"accountId": accountID}, options.Find().SetSort(bson.D{{Key: "createdAt", Value: 1}}))
	if err != nil {
		return nil, err
	}
	var docs []membershipDoc
	if err := cur.All(ctx, &docs); err != nil {
		return nil, err
	}
	if len(docs) == 0 {
		return []accounts.Membership{}, nil
	}
	ids := make([]string, len(docs))
	for i, d := range docs {
		ids[i] = d.OrganisationID
	}
	names, err := s.organisationNames(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make([]accounts.Membership, 0, len(docs))
	for _, d := range docs {
		m, err := toMembership(d, names[d.OrganisationID])
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, nil
}

func (s *Store) organisationNames(ctx context.Context, ids []string) (map[string]string, error) {
	cur, err := s.organisations.Find(ctx, bson.M{"_id": bson.M{"$in": ids}})
	if err != nil {
		return nil, err
	}
	var docs []organisationDoc
	if err := cur.All(ctx, &docs); err != nil {
		return nil, err
	}
	names := make(map[string]string, len(docs))
	for _, d := range docs {
		names[d.ID] = d.Name
	}
	return names, nil
}

func (s *Store) Membership(ctx context.Context, organisationID uuid.UUID, accountID string) (accounts.Membership, error) {
	var d membershipDoc
	err := s.memberships.FindOne(ctx, bson.M{"organisationId": organisationID.String(), "accountId": accountID}).Decode(&d)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return accounts.Membership{}, accounts.ErrNotMember
	}
	if err != nil {
		return accounts.Membership{}, err
	}
	names, err := s.organisationNames(ctx, []string{d.OrganisationID})
	if err != nil {
		return accounts.Membership{}, err
	}
	return toMembership(d, names[d.OrganisationID])
}

func toMembership(d membershipDoc, orgName string) (accounts.Membership, error) {
	id, err := uuid.Parse(d.OrganisationID)
	if err != nil {
		return accounts.Membership{}, fmt.Errorf("membership's organisation ID %q: %w", d.OrganisationID, err)
	}
	return accounts.Membership{ID: d.ID.Hex(), OrganisationID: id, OrganisationName: orgName, AccountID: d.AccountID, Role: accounts.Role(d.Role), CreatedAt: d.CreatedAt, OperatorMadeOwnerAt: d.OperatorMadeOwnerAt}, nil
}

// inTransaction runs f, retried if it conflicts with another transaction.
func (s *Store) inTransaction(ctx context.Context, f func(ctx context.Context) error) error {
	sess, err := s.client.StartSession()
	if err != nil {
		return err
	}
	defer sess.EndSession(ctx)
	_, err = sess.WithTransaction(ctx, func(ctx context.Context) (any, error) { return nil, f(ctx) })
	return err
}

func (s *Store) Join(ctx context.Context, j accounts.Joining) (*accounts.Membership, error) {
	var team *accounts.Membership
	err := s.inTransaction(ctx, func(ctx context.Context) error {
		team = nil // from an attempt that was retried
		if _, err := s.accounts.InsertOne(ctx, accountDoc{ID: j.Account.ID, DisplayName: j.Account.DisplayName, CreatedAt: j.Account.CreatedAt}); err != nil {
			if mongo.IsDuplicateKeyError(err) {
				return accounts.ErrAlreadyJoined
			}
			return err
		}
		if j.InviteCode != "" {
			m, err := s.acceptTeamInvite(ctx, j.Account.ID, j.InviteCode, j.Account.CreatedAt, j.MaxMembers)
			switch {
			case err == nil:
				team = &m
			case errors.Is(err, accounts.ErrInviteInvalid):
				// Not a team invite: it should be an invite code.
				if err := s.useInviteCode(ctx, j); err != nil {
					return err
				}
			default:
				return err
			}
		}
		o := j.Organisation
		if _, err := s.organisations.InsertOne(ctx, organisationDoc{ID: o.ID.String(), Name: o.Name, CreatedAt: o.CreatedAt}); err != nil {
			return err
		}
		m := j.Membership
		_, err := s.memberships.InsertOne(ctx, membershipDoc{ID: bson.NewObjectID(), OrganisationID: m.OrganisationID.String(), AccountID: m.AccountID, Role: string(m.Role), CreatedAt: m.CreatedAt})
		return err
	})
	if err != nil {
		return nil, err
	}
	return team, nil
}

func (s *Store) useInviteCode(ctx context.Context, j accounts.Joining) error {
	res, err := s.codes.UpdateOne(ctx,
		bson.M{"_id": j.InviteCode, "usedAt": bson.M{"$exists": false}, "expiresAt": bson.M{"$gt": j.Account.CreatedAt}},
		bson.M{"$set": bson.M{"usedAt": j.Account.CreatedAt, "usedBy": j.Account.ID}})
	if err != nil {
		return err
	}
	if res.MatchedCount == 0 {
		return accounts.ErrInviteInvalid
	}
	return nil
}

func (s *Store) CreateInviteCode(ctx context.Context, c accounts.InviteCode, a accounts.Action) error {
	err := s.inTransaction(ctx, func(ctx context.Context) error {
		if _, err := s.codes.InsertOne(ctx, codeDoc{Code: c.Code, Note: c.Note, CreatedBy: c.CreatedBy, CreatedAt: c.CreatedAt, ExpiresAt: c.ExpiresAt}); err != nil {
			return err
		}
		return s.record(ctx, a)
	})
	if mongo.IsDuplicateKeyError(err) {
		return accounts.ErrCodeTaken
	}
	return err
}

func (s *Store) InviteCodes(ctx context.Context, limit int, cursor string) (accounts.Page[accounts.InviteCode], error) {
	filter := bson.M{}
	if cursor != "" {
		at, code, err := decodeCursor(cursor)
		if err != nil {
			return accounts.Page[accounts.InviteCode]{}, accounts.ErrInvalidCursor
		}
		filter = bson.M{"$or": bson.A{
			bson.M{"createdAt": bson.M{"$lt": at}},
			bson.M{"createdAt": at, "_id": bson.M{"$lt": code}},
		}}
	}
	cur, err := s.codes.Find(ctx, filter, options.Find().
		SetSort(bson.D{{Key: "createdAt", Value: -1}, {Key: "_id", Value: -1}}).
		SetLimit(int64(limit)+1))
	if err != nil {
		return accounts.Page[accounts.InviteCode]{}, err
	}
	var docs []codeDoc
	if err := cur.All(ctx, &docs); err != nil {
		return accounts.Page[accounts.InviteCode]{}, err
	}
	page := accounts.Page[accounts.InviteCode]{Items: []accounts.InviteCode{}}
	for i, d := range docs {
		if i == limit {
			last := docs[i-1]
			page.NextCursor = encodeCursor(last.CreatedAt, last.Code)
			break
		}
		page.Items = append(page.Items, accounts.InviteCode{
			Code: d.Code, Note: d.Note, CreatedBy: d.CreatedBy, CreatedAt: d.CreatedAt,
			ExpiresAt: d.ExpiresAt, UsedAt: d.UsedAt, UsedBy: d.UsedBy,
		})
	}
	return page, nil
}

// A cursor is the last item's creation time and code, so the next page
// starts after it even if codes were made in the meantime.
func encodeCursor(at time.Time, code string) string {
	return base64.RawURLEncoding.EncodeToString([]byte(strconv.FormatInt(at.UnixMilli(), 10) + "." + code))
}

func decodeCursor(c string) (time.Time, string, error) {
	raw, err := base64.RawURLEncoding.DecodeString(c)
	if err != nil {
		return time.Time{}, "", err
	}
	ms, code, ok := strings.Cut(string(raw), ".")
	n, err := strconv.ParseInt(ms, 10, 64)
	if !ok || err != nil || code == "" {
		return time.Time{}, "", errors.New("malformed cursor")
	}
	return time.UnixMilli(n).UTC(), code, nil
}
