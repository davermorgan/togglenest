package store

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/google/uuid"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"github.com/davermorgan/togglenest/services/identity/internal/accounts"
)

// What the admin console needs: the record of what operators did, and
// finding accounts and organisations (ADR 0029).

type actionDoc struct {
	ID         string    `bson:"_id"`
	OperatorID string    `bson:"operatorId"`
	Name       string    `bson:"action"`
	TargetType string    `bson:"targetType"`
	TargetID   string    `bson:"targetId"`
	Reason     string    `bson:"reason,omitempty"`
	At         time.Time `bson:"at"`
}

// record saves an action, in the transaction that makes the change.
func (s *Store) record(ctx context.Context, a accounts.Action) error {
	_, err := s.actions.InsertOne(ctx, actionDoc{
		ID: a.ID.String(), OperatorID: a.OperatorID, Name: string(a.Name),
		TargetType: a.Target.Type, TargetID: a.Target.ID, Reason: a.Reason, At: a.At,
	})
	return err
}

func (s *Store) Actions(ctx context.Context, limit int, cursor string) (accounts.Page[accounts.RecordedAction], error) {
	none := accounts.Page[accounts.RecordedAction]{}
	filter := bson.M{}
	if cursor != "" {
		at, id, err := decodeCursor(cursor)
		if err != nil {
			return none, accounts.ErrInvalidCursor
		}
		filter = bson.M{"$or": bson.A{
			bson.M{"at": bson.M{"$lt": at}},
			bson.M{"at": at, "_id": bson.M{"$lt": id}},
		}}
	}
	cur, err := s.actions.Find(ctx, filter, options.Find().
		SetSort(bson.D{{Key: "at", Value: -1}, {Key: "_id", Value: -1}}).
		SetLimit(int64(limit)+1))
	if err != nil {
		return none, err
	}
	var docs []actionDoc
	if err := cur.All(ctx, &docs); err != nil {
		return none, err
	}
	page := accounts.Page[accounts.RecordedAction]{Items: []accounts.RecordedAction{}}
	if len(docs) > limit {
		docs = docs[:limit]
		last := docs[limit-1]
		page.NextCursor = encodeCursor(last.At, last.ID)
	}
	ids := make([]string, len(docs))
	for i, d := range docs {
		ids[i] = d.OperatorID
	}
	names, err := s.displayNames(ctx, ids)
	if err != nil {
		return none, err
	}
	for _, d := range docs {
		id, err := uuid.Parse(d.ID)
		if err != nil {
			return none, fmt.Errorf("operator action's ID %q: %w", d.ID, err)
		}
		page.Items = append(page.Items, accounts.RecordedAction{
			Action: accounts.Action{
				ID: id, OperatorID: d.OperatorID, Name: accounts.ActionName(d.Name),
				Target: accounts.Target{Type: d.TargetType, ID: d.TargetID}, Reason: d.Reason, At: d.At,
			},
			OperatorName: names[d.OperatorID],
		})
	}
	return page, nil
}

// byName compares names the way people search for them: ignoring case and
// accents. The indexes on names use it too.
var byName = &options.Collation{Locale: "en", Strength: 1}

// maxSkip bounds how far a search can be paged: far past anyone looking.
const maxSkip = 10_000

// find lists documents by their name field, starting with search, or the one
// whose _id it is. The cursor is how many came before: names change rarely,
// and aren't unique, so there's nothing better to start after.
func find[T any](ctx context.Context, c *mongo.Collection, name, search string, limit int, cursor string) (accounts.Page[T], error) {
	skip := 0
	if cursor != "" {
		raw, err := base64.RawURLEncoding.DecodeString(cursor)
		if err == nil {
			skip, err = strconv.Atoi(string(raw))
		}
		if err != nil || skip < 1 || skip > maxSkip {
			return accounts.Page[T]{}, accounts.ErrInvalidCursor
		}
	}
	filter := bson.M{}
	if search != "" {
		var d T
		err := c.FindOne(ctx, bson.M{"_id": search}).Decode(&d)
		if err == nil {
			return accounts.Page[T]{Items: []T{d}}, nil
		}
		if !errors.Is(err, mongo.ErrNoDocuments) {
			return accounts.Page[T]{}, err
		}
		// U+FFFF sorts after every other character, in any collation.
		filter = bson.M{name: bson.M{"$gte": search, "$lt": search + "\uffff"}}
	}
	cur, err := c.Find(ctx, filter, options.Find().SetCollation(byName).
		SetSort(bson.D{{Key: name, Value: 1}, {Key: "_id", Value: 1}}).
		SetSkip(int64(skip)).SetLimit(int64(limit)+1))
	if err != nil {
		return accounts.Page[T]{}, err
	}
	var docs []T
	if err := cur.All(ctx, &docs); err != nil {
		return accounts.Page[T]{}, err
	}
	page := accounts.Page[T]{Items: docs}
	if len(docs) > limit {
		page.Items = docs[:limit]
		if skip+limit <= maxSkip {
			page.NextCursor = base64.RawURLEncoding.EncodeToString([]byte(strconv.Itoa(skip + limit)))
		}
	}
	return page, nil
}

func (s *Store) FindAccounts(ctx context.Context, search string, limit int, cursor string) (accounts.Page[accounts.Account], error) {
	found, err := find[accountDoc](ctx, s.accounts, "displayName", search, limit, cursor)
	if err != nil {
		return accounts.Page[accounts.Account]{}, err
	}
	page := accounts.Page[accounts.Account]{Items: make([]accounts.Account, 0, len(found.Items)), NextCursor: found.NextCursor}
	for _, d := range found.Items {
		page.Items = append(page.Items, accounts.Account{ID: d.ID, DisplayName: d.DisplayName, CreatedAt: d.CreatedAt})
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
	return &accounts.InviteCode{
		Code: d.Code, Note: d.Note, CreatedBy: d.CreatedBy, CreatedAt: d.CreatedAt,
		ExpiresAt: d.ExpiresAt, UsedAt: d.UsedAt, UsedBy: d.UsedBy,
	}, nil
}

func toOrganisation(d organisationDoc) (accounts.Organisation, error) {
	id, err := uuid.Parse(d.ID)
	if err != nil {
		return accounts.Organisation{}, fmt.Errorf("organisation's ID %q: %w", d.ID, err)
	}
	return accounts.Organisation{ID: id, Name: d.Name, CreatedAt: d.CreatedAt}, nil
}

func (s *Store) FindOrganisations(ctx context.Context, search string, limit int, cursor string) (accounts.Page[accounts.Organisation], error) {
	found, err := find[organisationDoc](ctx, s.organisations, "name", search, limit, cursor)
	if err != nil {
		return accounts.Page[accounts.Organisation]{}, err
	}
	page := accounts.Page[accounts.Organisation]{Items: make([]accounts.Organisation, 0, len(found.Items)), NextCursor: found.NextCursor}
	for _, d := range found.Items {
		o, err := toOrganisation(d)
		if err != nil {
			return accounts.Page[accounts.Organisation]{}, err
		}
		page.Items = append(page.Items, o)
	}
	return page, nil
}

func (s *Store) Organisation(ctx context.Context, id uuid.UUID) (accounts.Organisation, error) {
	var d organisationDoc
	err := s.organisations.FindOne(ctx, bson.M{"_id": id.String()}).Decode(&d)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return accounts.Organisation{}, accounts.ErrNotMember
	}
	if err != nil {
		return accounts.Organisation{}, err
	}
	return toOrganisation(d)
}

func (s *Store) MakeOwner(ctx context.Context, organisationID uuid.UUID, memberID string, a accounts.Action) error {
	return s.changeMember(ctx, organisationID, memberID, true, func(ctx context.Context, d *membershipDoc) error {
		if d.Role == string(accounts.Owner) {
			return accounts.ErrAlreadyOwner
		}
		if _, err := s.memberships.UpdateOne(ctx, bson.M{"_id": d.ID}, bson.M{"$set": bson.M{"role": string(accounts.Owner), "operatorMadeOwnerAt": a.At}}); err != nil {
			return err
		}
		return s.record(ctx, a)
	})
}
