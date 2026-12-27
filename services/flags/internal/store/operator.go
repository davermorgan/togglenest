package store

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"github.com/davermorgan/togglenest/services/flags/internal/flags"
)

// What operators do in the admin console, and the record of it (ADR 0029).

type actionDoc struct {
	ID         string    `bson:"_id"`
	OperatorID string    `bson:"operatorId"`
	Name       string    `bson:"action"`
	TargetType string    `bson:"targetType"`
	TargetID   string    `bson:"targetId"`
	Reason     string    `bson:"reason,omitempty"`
	At         time.Time `bson:"at"`
}

// revokedHash is what a revoked key's hash becomes.
func revokedHash(hash string) string { return "revoked:" + hash }

func (s *Store) FindSDKKey(ctx context.Context, hash string) (flags.SDKKey, error) {
	return s.oneKey(ctx, bson.M{"hash": bson.M{"$in": bson.A{hash, revokedHash(hash)}}})
}

func (s *Store) SDKKey(ctx context.Context, id uuid.UUID) (flags.SDKKey, error) {
	return s.oneKey(ctx, bson.M{"_id": id.String()})
}

func (s *Store) RevokeSDKKey(ctx context.Context, id uuid.UUID, a flags.Action) (flags.SDKKey, error) {
	sess, err := s.client.StartSession()
	if err != nil {
		return flags.SDKKey{}, err
	}
	defer sess.EndSession(ctx)
	k, err := sess.WithTransaction(ctx, func(ctx context.Context) (any, error) {
		k, err := s.SDKKey(ctx, id)
		if err != nil {
			return nil, err
		}
		if k.Revoked != nil {
			return nil, flags.ErrAlreadyRevoked
		}
		k.Hash, k.Revoked = revokedHash(k.Hash), &flags.Revocation{At: a.At, Reason: a.Reason}
		if _, err := s.keys.UpdateByID(ctx, id.String(), bson.M{"$set": bson.M{
			"hash": k.Hash, "revokedAt": a.At, "revokedReason": a.Reason,
		}}); err != nil {
			return nil, err
		}
		_, err = s.actions.InsertOne(ctx, actionDoc{
			ID: a.ID.String(), OperatorID: a.OperatorID, Name: string(a.Name),
			TargetType: a.Target.Type, TargetID: a.Target.ID, Reason: a.Reason, At: a.At,
		})
		return k, err
	})
	if err != nil {
		return flags.SDKKey{}, err
	}
	return k.(flags.SDKKey), nil
}

// Actions are in order of their IDs, which start with the time (UUIDv7).
func (s *Store) Actions(ctx context.Context, limit int, cursor string) (flags.Page[flags.Action], error) {
	none := flags.Page[flags.Action]{}
	filter := bson.M{}
	if cursor != "" {
		before, err := decodeCursor(cursor)
		if err != nil {
			return none, err
		}
		filter["_id"] = bson.M{"$lt": before}
	}
	cur, err := s.actions.Find(ctx, filter, options.Find().SetSort(bson.M{"_id": -1}).SetLimit(int64(limit)+1))
	if err != nil {
		return none, err
	}
	var docs []actionDoc
	if err := cur.All(ctx, &docs); err != nil {
		return none, err
	}
	page := flags.Page[flags.Action]{Items: []flags.Action{}}
	if len(docs) > limit {
		docs = docs[:limit]
		page.NextCursor = encodeCursor(docs[limit-1].ID)
	}
	for _, d := range docs {
		id, err := uuid.Parse(d.ID)
		if err != nil {
			return none, fmt.Errorf("operator action's ID %q: %w", d.ID, err)
		}
		page.Items = append(page.Items, flags.Action{
			ID: id, OperatorID: d.OperatorID, Name: flags.ActionName(d.Name),
			Target: flags.Target{Type: d.TargetType, ID: d.TargetID}, Reason: d.Reason, At: d.At,
		})
	}
	return page, nil
}
