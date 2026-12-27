package store

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/google/uuid"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"github.com/davermorgan/togglenest/services/identity/internal/accounts"
)

// Invite codes, as operators run them (ADR 0006, ADR 0029).

func toCodeDoc(c accounts.InviteCode) codeDoc {
	return codeDoc{Code: c.Code, Note: c.Note, CreatedBy: c.CreatedBy, CreatedAt: c.CreatedAt, ExpiresAt: c.ExpiresAt}
}

func toInviteCode(d codeDoc) accounts.InviteCode {
	return accounts.InviteCode{
		Code: d.Code, Note: d.Note, CreatedBy: d.CreatedBy, CreatedAt: d.CreatedAt,
		ExpiresAt: d.ExpiresAt, UsedAt: d.UsedAt, UsedBy: d.UsedBy, RevokedAt: d.RevokedAt,
	}
}

func (s *Store) CreateInviteCodes(ctx context.Context, codes []accounts.InviteCode, actions []accounts.Action) error {
	docs := make([]codeDoc, len(codes))
	for i, c := range codes {
		docs[i] = toCodeDoc(c)
	}
	err := s.inTransaction(ctx, func(ctx context.Context) error {
		if _, err := s.codes.InsertMany(ctx, docs); err != nil {
			return err
		}
		return s.record(ctx, actions...)
	})
	if mongo.IsDuplicateKeyError(err) {
		return accounts.ErrCodeTaken
	}
	return err
}

func (s *Store) RevokeInviteCode(ctx context.Context, code string, a accounts.Action) (accounts.InviteCode, error) {
	var d codeDoc
	err := s.inTransaction(ctx, func(ctx context.Context) error {
		filter := codesIn(accounts.InviteCodeFilter{State: accounts.CodeUnused, Now: a.At})
		filter["_id"] = code
		err := s.codes.FindOneAndUpdate(ctx, filter, bson.M{"$set": bson.M{"revokedAt": a.At}},
			options.FindOneAndUpdate().SetReturnDocument(options.After)).Decode(&d)
		if errors.Is(err, mongo.ErrNoDocuments) {
			n, err := s.codes.CountDocuments(ctx, bson.M{"_id": code})
			if err != nil {
				return err
			}
			if n == 0 {
				return accounts.ErrNoInviteCode
			}
			return accounts.ErrInviteSpent
		}
		if err != nil {
			return err
		}
		return s.record(ctx, a)
	})
	if err != nil {
		return accounts.InviteCode{}, err
	}
	return toInviteCode(d), nil
}

// codesIn is the query for a filter. Queries with a note need byName.
func codesIn(f accounts.InviteCodeFilter) bson.M {
	never := bson.M{"$exists": false}
	q := bson.M{}
	switch f.State {
	case accounts.CodeUsed:
		q["usedAt"] = bson.M{"$exists": true}
	case accounts.CodeRevoked:
		q["revokedAt"] = bson.M{"$exists": true}
	case accounts.CodeUnused:
		q["usedAt"], q["revokedAt"], q["expiresAt"] = never, never, bson.M{"$gt": f.Now}
	case accounts.CodeExpired:
		q["usedAt"], q["revokedAt"], q["expiresAt"] = never, never, bson.M{"$lte": f.Now}
	}
	if f.Note != "" {
		q["note"] = startsWith(f.Note)
	}
	return q
}

func (s *Store) InviteCodes(ctx context.Context, f accounts.InviteCodeFilter, limit int, cursor string) (accounts.Page[accounts.InviteCode], error) {
	none := accounts.Page[accounts.InviteCode]{}
	filter := codesIn(f)
	if cursor != "" {
		at, code, err := decodeCursor(cursor)
		if err != nil {
			return none, accounts.ErrInvalidCursor
		}
		filter["$or"] = bson.A{
			bson.M{"createdAt": bson.M{"$lt": at}},
			bson.M{"createdAt": at, "_id": bson.M{"$lt": code}},
		}
	}
	opts := options.Find().SetSort(bson.D{{Key: "createdAt", Value: -1}, {Key: "_id", Value: -1}}).SetLimit(int64(limit) + 1)
	if f.Note != "" {
		opts.SetCollation(byName)
	}
	cur, err := s.codes.Find(ctx, filter, opts)
	if err != nil {
		return none, err
	}
	var docs []codeDoc
	if err := cur.All(ctx, &docs); err != nil {
		return none, err
	}
	page := accounts.Page[accounts.InviteCode]{Items: []accounts.InviteCode{}}
	if len(docs) > limit {
		docs = docs[:limit]
		page.NextCursor = encodeCursor(docs[limit-1].CreatedAt, docs[limit-1].Code)
	}
	var users []string
	for _, d := range docs {
		if d.UsedBy != "" {
			users = append(users, d.UsedBy)
		}
	}
	names := map[string]string{}
	if len(users) > 0 {
		if names, err = s.displayNames(ctx, users); err != nil {
			return none, err
		}
	}
	for _, d := range docs {
		c := toInviteCode(d)
		c.UsedByName = names[d.UsedBy]
		page.Items = append(page.Items, c)
	}
	return page, nil
}

func (s *Store) CodeUsedBy(ctx context.Context, accountID string) (*accounts.InviteCode, error) {
	var d codeDoc
	err := s.codes.FindOne(ctx, bson.M{"usedBy": accountID}).Decode(&d)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	c := toInviteCode(d)
	return &c, nil
}

func (s *Store) Joined(ctx context.Context, note string) (accounts.Joined, error) {
	codes, err := s.codes.CountDocuments(ctx, codesIn(accounts.InviteCodeFilter{Note: note}), options.Count().SetCollation(byName))
	if err != nil {
		return accounts.Joined{}, err
	}
	used := codesIn(accounts.InviteCodeFilter{Note: note, State: accounts.CodeUsed})
	joined, err := s.codes.CountDocuments(ctx, used, options.Count().SetCollation(byName))
	if err != nil {
		return accounts.Joined{}, err
	}
	out := accounts.Joined{Codes: int(codes), Joined: int(joined), OrganisationIDs: []uuid.UUID{}}
	if joined == 0 {
		return out, nil
	}
	cur, err := s.codes.Find(ctx, used, options.Find().SetCollation(byName).
		SetSort(bson.D{{Key: "usedAt", Value: -1}}).SetLimit(accounts.MaxJoined))
	if err != nil {
		return accounts.Joined{}, err
	}
	var docs []codeDoc
	if err := cur.All(ctx, &docs); err != nil {
		return accounts.Joined{}, err
	}
	people := make([]string, len(docs))
	for i, d := range docs {
		people[i] = d.UsedBy
	}
	if cur, err = s.memberships.Find(ctx, bson.M{"accountId": bson.M{"$in": people}}); err != nil {
		return accounts.Joined{}, err
	}
	var ms []membershipDoc
	if err := cur.All(ctx, &ms); err != nil {
		return accounts.Joined{}, err
	}
	memberOf := make(map[string][]string, len(ms)) // organisation to accounts
	ids := make([]string, len(ms))
	for i, m := range ms {
		ids[i] = m.OrganisationID
		memberOf[m.OrganisationID] = append(memberOf[m.OrganisationID], m.AccountID)
	}
	if cur, err = s.organisations.Find(ctx, bson.M{"_id": bson.M{"$in": ids}}); err != nil {
		return accounts.Joined{}, err
	}
	var orgs []organisationDoc
	if err := cur.All(ctx, &orgs); err != nil {
		return accounts.Joined{}, err
	}
	at := make(map[string]time.Time, len(docs))
	for _, d := range docs {
		at[d.UsedBy] = *d.UsedAt
	}
	for _, o := range orgs {
		// The one made as they joined, not a team they've joined since.
		if !slices.ContainsFunc(memberOf[o.ID], func(who string) bool { return o.CreatedAt.Equal(at[who]) }) {
			continue
		}
		id, err := uuid.Parse(o.ID)
		if err != nil {
			return accounts.Joined{}, err
		}
		out.OrganisationIDs = append(out.OrganisationIDs, id)
	}
	return out, nil
}
